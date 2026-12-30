package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The walker's own limits (mockType.ts): with others the two would draw different values.
const (
	mockFittingDraws = 16
	mockFillers      = 64
	mockEntryDraws   = 32
	mockNameDraws    = 8
)

const mockNeedsValues = " Supply its values with the `values` option."

// mockRules are a node's rules whose types only its own mock reads.
type mockRules struct {
	contains []*reflection.ContainsCheck
	patterns []*reflection.PatternPropCheck
	names    []*reflection.RunType
}

func mockRulesOf(rt *reflection.RunType) mockRules {
	return mockRules{contains: rt.Contains, patterns: rt.PatternProps, names: rt.PropNames}
}

func (rules mockRules) contradict() bool {
	return slices.ContainsFunc(rules.contains, func(check *reflection.ContainsCheck) bool {
		return check.Max >= 0 && check.Min > check.Max
	})
}

func (rules mockRules) needsMatches() bool {
	return slices.ContainsFunc(rules.contains, func(check *reflection.ContainsCheck) bool { return check.Min > 0 })
}

func mockPatternTest(pattern *reflection.PatternPropCheck, key *codenode.Node, ctx *EmitContext) *codenode.Node {
	return codenode.Atom(ctx.hoistRegex(pattern.Source), ".test(", key, ")")
}

func (rules mockRules) matches(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	tests := codenode.List{Separator: "||"}
	for _, pattern := range rules.patterns {
		tests.Add(mockPatternTest(pattern, key, ctx))
	}
	return tests.Done()
}

// accept tests value, drawn from the type `of`, by the rule types of key; nil when every value fits.
func (rules mockRules) accept(key, value *codenode.Node, of *reflection.RunType, ctx *EmitContext) *codenode.Node {
	var tests mockTests
	for _, pattern := range rules.patterns {
		tests.add(mockPatternTest(pattern, key, ctx), mockFits(pattern.Value, of, value, ctx))
	}
	return tests.done()
}

// mockRoom holds what is in a collection so far: a filler that `values` name may match a rule, up to its maximum.
type mockRoom struct {
	named []mockNamed
	held  *codenode.Node
	// entry is the local that stands for one of held.
	entry     *codenode.Accessor
	entryType *codenode.TSType
}

func (room mockRoom) isUnnamed() *codenode.Node {
	tests := codenode.List{Separator: "&&"}
	for _, named := range room.named {
		if named.isSet() {
			tests.Add(named.isUnnamed())
		}
	}
	return tests.Done()
}

// mockNoGuard: TypeScript reads the arrow as a type guard, whose narrowed list scriptc cannot hold.
func mockNoGuard(ctx *EmitContext) *codenode.Node {
	return codenode.Annotation(ctx.walker.ts().only(typeBoolean), false)
}

// refuses is what else must hold when a filler matches check; nil: nothing.
func (room mockRoom) refuses(check *reflection.ContainsCheck, of *reflection.RunType, ctx *EmitContext) *codenode.Node {
	isUnnamed := room.isUnnamed()
	if isUnnamed == nil || check.Max < 0 {
		return isUnnamed
	}
	count := codenode.Code(room.held)
	if fits := mockFits(check.Child, of, room.entry, ctx); fits.Value() != codenode.ValueTrue {
		count = codenode.Code(room.held, ".filter((", room.entry, codenode.Annotation(ctx.walker.ts().only(room.entryType), false), ")", mockNoGuard(ctx), "=>", fits, ")")
	}
	return codenode.Group(isUnnamed, "||", count, ".length>="+formats.FormatNumber(check.Max))
}

// contained tests that a `contains` type takes value, drawn from the type `of`, and has no room for it.
func (rules mockRules) contained(value *codenode.Node, of *reflection.RunType, room mockRoom, ctx *EmitContext) *codenode.Node {
	var tests []*codenode.Node
	for _, check := range rules.contains {
		fits := mockFits(check.Child, of, value, ctx)
		if fits.Value() == codenode.ValueFalse {
			continue
		}
		switch refuses := room.refuses(check, of, ctx); {
		case refuses != nil && fits.Value() == codenode.ValueTrue:
			fits = refuses
		case refuses != nil:
			fits = codenode.Code(fits, "&&", refuses)
		case fits.Value() == codenode.ValueTrue:
			return fits
		}
		tests = append(tests, fits)
	}
	if len(tests) == 0 {
		return codenode.False()
	}
	return codenode.Join(tests, "||")
}

// mockFits never inlines child's `validate`: the call types the value, and a validator of the user's own counts.
// `of` is the type value was drawn from, nil when not known.
func mockFits(child, of *reflection.RunType, value any, ctx *EmitContext) *codenode.Node {
	if known := mockKnownFit(child, of, ctx); known != nil {
		return known
	}
	return codenode.Atom(mockValidator(child, ctx), "(", value, ")")
}

// mockKnownFit is nil when only the value can tell.
func mockKnownFit(child, of *reflection.RunType, ctx *EmitContext) *codenode.Node {
	resolved := ctx.ResolveRef(child)
	// scriptc refuses to use a value as a type it can never have.
	if of != nil && overrideHashForTag(resolved, "val") == "" && mockNeverBoth(resolved, ctx.ResolveRef(of)) {
		return codenode.False()
	}
	switch checkedMatchOf(ctx, resolved) {
	case matchesAll:
		return codenode.True()
	case matchesNone:
		return codenode.False()
	}
	return nil
}

func mockValidator(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return codenode.Atom(ctx.registerRTLookup(ctx.CrossFamilyVariantHash("validate")+"_"+ctx.ResolveRef(rt).ID), ".fn")
}

// mockConversion turns a value drawn from one type into another, once the validator of that type took it.
type mockConversion struct {
	from, to *reflection.RunType
	// isKey: the value becomes a member of a Set or a key of a Map.
	isKey bool
}

// narrows: a plain test of the value is not enough to use it as `to`. from is nil when not known.
func (conversion mockConversion) narrows(ctx *EmitContext) bool {
	if from := conversion.from; from != nil && mockHoldsType(ctx.ResolveRef(conversion.to), ctx.ResolveRef(from), ctx) {
		return false
	}
	// value-of-another-object-type
	return ctx.Profile().NarrowsMockedValues()
}

// isGap: the value would have to be narrowed, and no native program can.
func (conversion mockConversion) isGap(ctx *EmitContext) bool {
	// value-of-another-collection-type
	if !ctx.Profile().RefusesMockedCollections() || !conversion.narrows(ctx) || mockKnownFit(conversion.to, conversion.from, ctx) != nil {
		return false
	}
	return conversion.from == nil || conversion.isKey || reflection.MockReaches(ctx.ResolveRef(conversion.from), ctx.walker.resolveRef, isSetOrMap)
}

// narrow declares found: the drawn value as `{value}` of the type `to`, undefined when its validator refuses it.
func (conversion mockConversion) narrow(draw *codenode.Node, found *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	drawn := ctx.element("drawn", nil)
	return codenode.Code("const ", drawn, "=", draw, ",", found, "=", ctx.UsePureFn(purefnids.MockNarrow), "(", drawn, ",", mockValidator(conversion.to, ctx), ")")
}

// mockHoldsType: every value of from has the type to, or of an arm of it, up to what only a validator tests.
func mockHoldsType(to, from *reflection.RunType, ctx *EmitContext) bool {
	switch {
	case from.ID == to.ID:
		return true
	case from.Kind == reflection.KindUnion:
		return !slices.ContainsFunc(from.Children, func(arm *reflection.RunType) bool { return !mockHoldsType(to, ctx.ResolveRef(arm), ctx) })
	case to.Kind == reflection.KindUnion:
		return slices.ContainsFunc(to.Children, func(arm *reflection.RunType) bool { return mockHoldsType(ctx.ResolveRef(arm), from, ctx) })
	case from.SubKind != reflection.SubKindNone:
		return from.SubKind == to.SubKind && !isSetOrMap(from)
	}
	kind := mockTypeof(from)
	return (from.Kind == reflection.KindEnum || kind != "" && kind != "object") && mockTypeof(to) != "object"
}

func mockNeverBoth(left, right *reflection.RunType) bool {
	one, other := mockTypeof(left), mockTypeof(right)
	return one != "" && other != "" && one != other
}

// mockTypeof is the one JavaScript type that every value of the node has, "" when it depends on the value.
//
//mion:every-kind TestMockTypeof
func mockTypeof(rt *reflection.RunType) string {
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindBigInt:
		return "bigint"
	case reflection.KindNull:
		return "null"
	case reflection.KindArray, reflection.KindTuple, reflection.KindObjectLiteral, reflection.KindClass:
		return "object"
	case reflection.KindLiteral:
		return mockLiteralTypeof(rt)
	case reflection.KindRef, reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindUndefined, reflection.KindRegexp, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature:
		return ""
	}
	panic("unreachable")
}

func mockLiteralTypeof(rt *reflection.RunType) string {
	switch literalFlavour(rt) {
	case litBigInt:
		return "bigint"
	case litSymbol:
		return ""
	}
	switch rt.Literal.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64, int64:
		return "number"
	}
	return ""
}

// mockTests joins tests that each count under a condition, nil for always.
type mockTests struct {
	list []*codenode.Node
	// refuses: one of them never holds.
	refuses bool
}

func (tests *mockTests) add(when, fits *codenode.Node) {
	switch {
	case fits.Value() == codenode.ValueTrue:
		return
	case when == nil:
		tests.refuses = tests.refuses || fits.Value() == codenode.ValueFalse
	case fits.Value() == codenode.ValueFalse:
		fits = codenode.Not(when)
	default:
		fits = codenode.Group(codenode.Not(when), "||", fits)
	}
	tests.list = append(tests.list, fits)
}

func (tests *mockTests) done() *codenode.Node { return codenode.Join(tests.list, "&&") }

// The walker's keyRuleError, its reason between the two.
const (
	mockConstrained      = "Cannot mock a constrained child ("
	mockConstrainedNeeds = "). Supply its values with the `values` option, so that they satisfy it."
	// No value helps where a rule refuses the key itself.
	mockKeyRefused = "closed or propertyNames refuses "
	mockUnfit      = " that fits patternProperties and its own type"
)

// mockIndexThrow throws for the item that index must hold.
type mockIndexThrow func(index any, ctx *EmitContext) *codenode.Node

func mockUnfitIndex(index any, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, codenode.Code("'"+mockConstrained+"no value found for index '+", index, "+'"+mockUnfit+mockConstrainedNeeds+"'"))
}

func mockConstrainedThrow(reason string, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, textNode(quoteJS(mockConstrained+reason)))
}

// fit hoists a function that draws `{value}` for a key, accepted by base and the key's pattern types, else undefined.
// base is nil for a key with no type of its own. Nil: no code.
func (rules mockRules) fit(base *reflection.RunType, ctx *EmitContext) *codenode.Node {
	types, key := ctx.walker.ts(), ""
	if base != nil {
		key = base.ID
	}
	for _, pattern := range rules.patterns {
		key += "," + strconv.Quote(pattern.Source) + pattern.Value.ID
	}
	return ctx.Hoist("fit", key, func() *codenode.Node {
		name, call := codenode.Argument("k"), mockContext(ctx, "call")
		body, hasCode := rules.fitBody(base, name, call, ctx)
		if !hasCode {
			return nil
		}
		return codenode.Function(codenode.FunctionCode{
			Params: []codenode.Param{{Local: name, Type: types.only(typeString)}, {Local: call, Type: types.name(codenode.MockCall)}},
			Result: types.only(mockFound(rules.valueType(base, ctx))),
			Body:   body,
		})
	})
}

// fitNamed is fit for a key that `values` name: only its own type is drawn, held first when there is one.
// place is an item's type, or the member whose value it is.
func (rules mockRules) fitNamed(place *reflection.RunType, ctx *EmitContext) *codenode.Node {
	types, own := ctx.walker.ts(), ctx.ResolveRef(mockOwnType(place))
	key, valueType, isOptional := own.ID, ctx.valueType(own), mockIsOptional(place)
	if isOptional {
		key += "?"
		if ctx.EmitsTypes() {
			valueType = codenode.UnionType(valueType, typeUndefined)
		}
	}
	for _, pattern := range rules.patterns {
		key += "," + strconv.Quote(pattern.Source) + pattern.Value.ID
	}
	return ctx.Hoist("fitNamed", key, func() *codenode.Node {
		name, call, held, value := codenode.Argument("k"), mockContext(ctx, "call"), ctx.element("held", nil), ctx.element("value", nil)
		part := mockNamed{at: ctx.element("part", nil)}
		partType := mockPartType(place, false, ctx)
		ctx.walker.setLocalType(part.at.Text(), partType)
		outer := ctx.accessor
		ctx.accessor = call
		defer func() { ctx.accessor = outer }()
		asksFirst := isOptional && !mockIsImpossible(own, ctx)
		if asksFirst {
			part = part.answered()
		}
		drawn := mockChild(own, call, part, ctx)
		if drawn.Type == CodeNS {
			return nil
		}
		if asksFirst {
			drawn = expr(codenode.Group(mockIsFunction(part.at), "?", mockAnswer(own, part.at, true, ctx), ":", drawn.Node))
		}
		var body codeBuilder
		for _, pattern := range rules.patterns {
			if ctx.ResolveRef(pattern.Value).Kind == reflection.KindNever {
				body.add("if(", mockPatternTest(pattern, name.Node(), ctx), ")return undefined;")
			}
		}
		attempt := ctx.NextLocalVar("attempt")
		// A function that gave held is not asked again.
		body.add("for(let "+attempt+"=0;"+attempt+"<(", held, "&&", mockIsFunction(part.at), "?1:"+strconv.Itoa(mockFittingDraws)+");"+attempt+"++){")
		body.add("const ", value, "=", held, "&&"+attempt+"<1?", held, ".value:", drawn.Node, ";")
		if fits := rules.accept(name.Node(), value.Node(), own, ctx); fits != nil {
			body.add("if(", fits.Ungrouped(), ")")
		}
		body.add("return{value:", value, "}}return undefined")
		return codenode.Function(codenode.FunctionCode{
			Params: []codenode.Param{{Local: name, Type: types.only(typeString)}, {Local: call, Type: types.name(codenode.MockCall)},
				{Local: part.at, Type: partType}, {Local: held, Type: types.only(mockValueBox(valueType)), Optional: true}},
			Result: types.only(mockFound(valueType)),
			Body:   body.done(CodeRB).Node,
		})
	})
}

// mockOwnType is the type of a member's value, nil for a method, or the item's type itself.
func mockOwnType(place *reflection.RunType) *reflection.RunType {
	if isMockWrapper(place) || place.Kind == reflection.KindMethod || place.Kind == reflection.KindMethodSignature {
		return place.Child
	}
	return place
}

func mockIsOptional(place *reflection.RunType) bool { return isMockWrapper(place) && place.Optional }

// mockFit draws for the value of a key. Nil: no code.
type mockFit func(key, call any) *codenode.Node

// fitOf is the call of fit, or of fitNamed when `values` name the key; held is the value it has now, nil for none.
func (rules mockRules) fitOf(place *reflection.RunType, named mockNamed, held *codenode.Node, ctx *EmitContext) mockFit {
	fit := rules.fit(mockOwnType(place), ctx)
	if fit == nil {
		return nil
	}
	if !named.isSet() {
		return func(key, call any) *codenode.Node { return codenode.Atom(fit, "(", key, ",", call, ")") }
	}
	fitNamed := rules.fitNamed(place, ctx)
	if fitNamed == nil {
		return nil
	}
	return func(key, call any) *codenode.Node {
		args := codenode.List{Separator: ","}
		args.Add(key)
		args.Add(call)
		args.Add(named.at)
		if held != nil {
			args.Add("{value:", held, "}")
		}
		return codenode.Code(named.isUnnamed(), "?", fit, "(", key, ",", call, "):", fitNamed, "(", args.Done(), ")")
	}
}

func mockValueBox(value *codenode.TSType) *codenode.TSType {
	return codenode.ObjectType(codenode.TSItem{Name: "value", Type: value})
}

func mockFound(value *codenode.TSType) *codenode.TSType {
	return codenode.UnionType(mockValueBox(value), typeUndefined)
}

func (rules mockRules) valueType(base *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if base != nil {
		return ctx.valueType(ctx.ResolveRef(base))
	}
	var values []*codenode.TSType
	for _, pattern := range rules.patterns {
		values = append(values, ctx.valueType(ctx.ResolveRef(pattern.Value)))
	}
	return codenode.UnionType(values...)
}

// mockFitType is a type a key's value must fit, when its pattern matches; when is nil for the key's own type.
type mockFitType struct {
	rt   *reflection.RunType
	when *codenode.Node
}

// fitBody is the walker's drawFitting (mockType.ts).
func (rules mockRules) fitBody(base *reflection.RunType, key, call *codenode.Accessor, ctx *EmitContext) (*codenode.Node, bool) {
	var body codeBuilder
	var order []mockFitType
	for _, pattern := range rules.patterns {
		value := ctx.ResolveRef(pattern.Value)
		switch {
		case value.Kind == reflection.KindNever:
			body.add("if(", mockPatternTest(pattern, key.Node(), ctx), ")return undefined;")
		// The base's own type draws once more only beside another pattern, as in the walker.
		case base == nil || len(rules.patterns) > 1 || value.ID != ctx.ResolveRef(base).ID:
			is := ctx.NextLocalVar("is")
			body.add("const "+is+"=", mockPatternTest(pattern, key.Node(), ctx), ";")
			order = append(order, mockFitType{rt: value, when: codenode.Atom(is)})
		}
	}
	if base != nil {
		order = append(order, mockFitType{rt: ctx.ResolveRef(base)})
	}
	slices.SortStableFunc(order, func(left, right mockFitType) int {
		return mockDrawRank(left.rt) - mockDrawRank(right.rt)
	})
	for _, drawn := range order {
		if !mockFitDraws(&body, drawn, order, call, ctx) {
			return nil, false
		}
	}
	if len(order) == 1 && base != nil {
		return body.done(CodeRB).Node, true
	}
	body.add("return undefined")
	return body.done(CodeRB).Node, true
}

// mockDrawRank puts types with a format first: other types take their values more often than the reverse.
func mockDrawRank(rt *reflection.RunType) int {
	if rt.FormatAnnotation != nil {
		return 0
	}
	return 1
}

// mockFitDraws keeps the first draw that the others accept; with none in force one draw counts, its throw too.
func mockFitDraws(body *codeBuilder, drawn mockFitType, order []mockFitType, call *codenode.Accessor, ctx *EmitContext) bool {
	draw := mockChild(drawn.rt, call, mockNamed{}, ctx)
	if draw.Type == CodeNS {
		return false
	}
	value := ctx.element("value", nil)
	var tests mockTests
	var narrowed mockConversion
	others := codenode.List{Separator: "||"}
	hasOthers, isAlone := false, true
	for _, other := range order {
		if other.rt.ID == drawn.rt.ID {
			continue
		}
		hasOthers = true
		conversion := mockConversion{from: drawn.rt, to: other.rt}
		if other.when == nil && conversion.isGap(ctx) {
			isAlone, tests.refuses = false, true
			continue
		}
		fits := mockFits(other.rt, drawn.rt, value, ctx)
		if other.when != nil {
			others.Add(other.when)
			tests.add(other.when, fits)
			continue
		}
		isAlone = false
		if fits.Value() == codenode.ValueTrue || fits.Value() == codenode.ValueFalse || !conversion.narrows(ctx) {
			tests.add(nil, fits)
		} else {
			narrowed = conversion
		}
	}
	if drawn.when != nil {
		body.add("if(", drawn.when, ")")
	}
	if !hasOthers {
		body.add("return{value:", draw.Node, "};")
		return true
	}
	attempt := ctx.NextLocalVar("attempt")
	body.add("for(let " + attempt + "=0;" + attempt + "<" + strconv.Itoa(mockFittingDraws) + ";" + attempt + "++)try{")
	if tests.refuses {
		body.add("void(", draw.Node, ")")
	} else {
		if narrowed.to == nil {
			body.add("const ", value, "=", draw.Node, ";")
		} else {
			found := ctx.element("found", nil)
			body.add(narrowed.narrow(draw.Node, found, ctx), ";if(!", found, ")continue;const ", value, "=", found.Member("value", true), ";")
		}
		if fits := tests.done(); fits != nil {
			body.add("if(", fits.Ungrouped(), ")")
		}
		body.add("return{value:", value, "}")
	}
	body.add("}catch(e){")
	if isAlone {
		body.add("if(", codenode.Not(others.Done()), ")throw e;")
	}
	body.add(ctx.UsePureFn(purefnids.MockTryOther), "(e);break}")
	return true
}

// mockItemStep writes the tests of the item at index, which may end the list, and answers its value.
type mockItemStep func(body *codeBuilder, index *codenode.Node) *codenode.Node

// itemStep reads draw only without fit, which draws for the patterns; call is the items' context.
func (bounds mockBounds) itemStep(draw *codenode.Node, fit mockFit, call *codenode.Accessor, ctx *EmitContext) mockItemStep {
	return func(body *codeBuilder, index *codenode.Node) *codenode.Node {
		if fit == nil {
			return draw
		}
		found := ctx.element("found", nil)
		body.add("const ", found, "=", fit(codenode.Atom("String(", index, ")"), call), ";")
		bounds.endItems(body, codenode.Code(found, "===undefined"), index, mockUnfitIndex, ctx)
		return found.Member("value", true).Node()
	}
}

func (bounds mockBounds) endItems(body *codeBuilder, when, index *codenode.Node, throws mockIndexThrow, ctx *EmitContext) {
	body.add("if(", when, "){")
	if bounds.needsItems() {
		body.add("if(", index, "<"+bounds.least+")", throws(index, ctx), ";")
	}
	body.add("break}")
}

// mockRuledArray enters item at each draw, as the rule types draw from the same items' context.
func mockRuledArray(rt *reflection.RunType, list *codenode.Accessor, count *codenode.Node, named mockNamed, bounds mockBounds, ctx *EmitContext) RTCode {
	var body, fill codeBuilder
	itemCall, length := mockContext(ctx, "item"), textNode(ctx.NextLocalVar("n"))
	count, hasNone := mockCountOf(rt.Child, named, count, ctx)
	if hasNone {
		body.add(count, ";")
		if len(bounds.rules.contains) == 0 {
			mockReached(&body, list, ctx)
			body.add("return ", list)
			return body.done(CodeRB)
		}
		length = textNode("0")
	} else {
		body.add("const ", length, "=", count, ";")
	}
	var draw RTCode
	var fit mockFit
	if len(bounds.rules.patterns) == 0 {
		if draw = mockChild(rt.Child, itemCall, named, ctx); draw.Type == CodeNS {
			return draw
		}
	} else if fit = bounds.rules.fitOf(ctx.ResolveRef(rt.Child), named, nil, ctx); fit == nil {
		return RTCode{Type: CodeNS}
	}
	step := bounds.itemStep(draw.Node, fit, itemCall, ctx)
	if len(bounds.rules.contains) == 0 {
		fill.code(mockBoundedItems(list, bounds, step, ctx)(ctx.counter("i"), length, draw.Node))
	} else if !mockContainsItems(&fill, rt, list, length, itemCall, named, bounds, step, ctx) {
		return RTCode{Type: CodeNS}
	}
	filled := fill.done(CodeS)
	if codenode.ReadsLocal(filled.Node, itemCall) {
		body.add("const ", itemCall, "=", ctx.UsePureFn(purefnids.MockItemContext), "(", ctx.Accessor(), ");")
	}
	body.code(filled)
	if !bounds.unique || len(bounds.rules.contains) > 0 {
		mockReached(&body, list, ctx)
	}
	body.add("return ", list)
	return body.done(CodeRB)
}

// mockContainsItems draws the matches first, then puts one at each index, or a filler that `contained` lets through.
func mockContainsItems(body *codeBuilder, rt *reflection.RunType, list *codenode.Accessor, length *codenode.Node, call *codenode.Accessor, named mockNamed, bounds mockBounds, step mockItemStep, ctx *EmitContext) bool {
	rules, needsMatches := bounds.rules, bounds.rules.needsMatches()
	matched, match := ctx.element("matched", nil), ctx.element("match", nil)
	itemType := ctx.valueType(ctx.ResolveRef(rt.Child))
	if needsMatches {
		body.add("const ", matched, codenode.Annotation(itemType.Array(), false), "=[];")
	}
	for _, check := range rules.contains {
		if check.Min <= 0 {
			continue
		}
		draw := mockChild(check.Child, call, mockNamed{}, ctx)
		if draw.Type == CodeNS {
			return false
		}
		put := codenode.Code(matched, ".push(", match, ")")
		body.code(mockTimes(check.Min, ctx, mockMatch(mockConversion{from: check.Child, to: rt.Child}, draw.Node, match, "the items type are contradictory.", put, ctx)))
		body.add(";")
	}
	var isNew *codenode.Accessor
	if bounds.unique {
		isNew = ctx.element("isNew", nil)
		body.add("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
		if needsMatches {
			body.add("for(const ", match, " of ", matched, ")if(!", isNew, "(", match, "))", mockSamplingThrow(ctx, textNode(quoteJS(
				"Cannot mock contains with uniqueItems: the contains child cannot produce enough distinct values."+mockNeedsValues))), ";")
		}
	}
	tries, size := ctx.NextLocalVar("tries"), list.Member("length", true).Node()
	goes := codenode.Code(size, "<", length)
	if needsMatches {
		goes = codenode.Group(matched, ".length>0||", goes)
	}
	most := textNode(strconv.Itoa(mockFillers))
	if part := ctx.mockPart(); part.isSet() {
		most = codenode.Atom("Math.max(", most, ",(", part.at.OptionalMember("length", true), "??0)*"+strconv.Itoa(mockEntryDraws)+")")
	}
	body.add("let "+tries+"=0;while(", goes, "&&"+tries+"<", most, "){")
	waits := false
	key := codenode.Atom("String(", size, ")")
	if bounds.refusesKeys() {
		waits = needsMatches
		body.add("if(!", bounds.allows(key, ctx), ")break;")
	}
	if needsMatches {
		put := func(at any) *codenode.Node {
			return codenode.Code(list, ".push(...", matched, ".splice(", at, ",1));continue}")
		}
		if fits := rules.accept(key, match.Node(), rt.Child, ctx); fits == nil {
			body.add("if(", matched, ".length>0){", put("0"))
		} else {
			waits = true
			at := ctx.NextLocalVar("at")
			body.add("const "+at+"=", matched, ".findIndex((", match, codenode.Annotation(itemType, false), ")=>", fits, ");if("+at+">=0){", put(at))
		}
	}
	body.add(tries + "++;")
	value, filler := step(body, size), ctx.element("filler", nil)
	room := mockRoom{named: []mockNamed{named}, held: list.Node(), entry: ctx.element("held", nil), entryType: itemType}
	if needsMatches {
		room.held = codenode.Atom(list, ".concat(", matched, ")")
	}
	switch contained := rules.contained(filler.Node(), rt.Child, room, ctx); {
	case contained.Value() == codenode.ValueTrue:
		body.add("void(", value, ")}")
	default:
		body.add("const ", filler, "=", value, ";")
		if contained.Value() != codenode.ValueFalse {
			body.add("if(", contained, ")continue;")
		}
		if isNew != nil {
			body.add("if(", isNew, "(", filler, "))")
		}
		body.add(list, ".push(", filler, ")}")
	}
	if waits {
		body.add("if(", matched, ".length>0)", mockConstrainedThrow("the key rules leave no index for a value `contains` needs"+mockConstrainedNeeds, ctx), ";")
	}
	return true
}

func mockTimes(times float64, ctx *EmitContext, body *codenode.Node) RTCode {
	return countLoop(ctx.counter("i"), textNode(formats.FormatNumber(times)), RTCode{Node: body, Type: CodeS})
}

// mockMatch throws when the collection's own type refuses the drawn match, else runs next.
func mockMatch(conversion mockConversion, draw *codenode.Node, match *codenode.Accessor, clash string, next *codenode.Node, ctx *EmitContext) *codenode.Node {
	throws := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: the contains child and "+clash+mockNeedsValues)))
	}
	if conversion.isGap(ctx) {
		return codenode.Code("void(", draw, ");", mockGapConversion.throw(ctx).Node)
	}
	switch fits := mockFits(conversion.to, conversion.from, match, ctx); fits.Value() {
	case codenode.ValueTrue:
		return codenode.Code("const ", match, "=", draw, ";", next)
	case codenode.ValueFalse:
		return codenode.Code("void(", draw, ");", throws())
	default:
		if !conversion.narrows(ctx) {
			return codenode.Code("const ", match, "=", draw, ";if(!", fits, ")", throws(), ";", next)
		}
		found := ctx.element("found", nil)
		return codenode.Code(conversion.narrow(draw, found, ctx), ";if(!", found, ")", throws(), ";const ", match, "=", found.Member("value", true), ";", next)
	}
}

// mockMatches adds the `contains` matches of a Set or Map, each drawn again while the collection has it already.
func mockMatches(body *codeBuilder, rt *reflection.RunType, entries mockCollection, ctx *EmitContext) bool {
	for _, check := range rt.Contains {
		if check.Min <= 0 {
			continue
		}
		draw := mockChild(check.Child, entries.call, mockNamed{}, ctx)
		if draw.Type == CodeNS {
			return false
		}
		placed, attempt := ctx.NextLocalVar("placed"), ctx.NextLocalVar("attempt")
		var once codeBuilder
		once.add("let " + placed + "=false;for(let " + attempt + "=0;" + attempt + "<" + strconv.Itoa(mockEntryDraws) + "&&!" + placed + ";" + attempt + "++){")
		collapse := "a Set holds one copy of a member, so the drawn matches collapsed and minContains cannot be reached."
		if entries.isMap {
			collapse = "a Map holds one entry per key, so the drawn matches collapsed and minContains cannot be reached."
			pair := mockPairMatch(check.Child, draw.Node, entries, placed, ctx)
			if pair == nil {
				return false
			}
			once.add(pair)
		} else {
			match := ctx.element("match", nil)
			put := codenode.Code("if(", entries.isNew(match), "){", entries.add(match), ";"+placed+"=true}")
			conversion := mockConversion{from: check.Child, to: entries.inner[0], isKey: true}
			once.add(mockMatch(conversion, draw.Node, match, "the Set member type are contradictory.", put, ctx))
		}
		once.add("}if(!"+placed+")", mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: "+collapse+mockNeedsValues))))
		body.code(mockTimes(check.Min, ctx, once.done(CodeS).Node))
		body.add(";")
	}
	return true
}

// mockCollection is a Set or Map being filled.
type mockCollection struct {
	isMap  bool
	result *codenode.Accessor
	// inner is the item type, or the key and value types; call is their context.
	inner []*reflection.RunType
	call  *codenode.Accessor
	// named is what `values` hold for each of inner.
	named []mockNamed
	// tracker finds repeats by value, nil when `has` finds them all.
	tracker *codenode.Accessor
}

func (entries mockCollection) isNew(parts ...*codenode.Accessor) *codenode.Node {
	isNew := codenode.Code("!", entries.result, ".has(", parts[0], ")")
	if entries.tracker == nil {
		return isNew
	}
	return codenode.Code(isNew, "&&", entries.tracker, "(", entries.entry(parts...), ")")
}

// entry is what `contains` and `uniqueItems` compare: a Map's is the pair.
func (entries mockCollection) entry(parts ...*codenode.Accessor) *codenode.Node {
	if entries.isMap {
		return codenode.Atom("[", parts[0], ",", parts[1], "]")
	}
	return parts[0].Node()
}

func (entries mockCollection) room(ctx *EmitContext) mockRoom {
	entryType := ctx.valueType(ctx.ResolveRef(entries.inner[0]))
	if entries.isMap {
		entryType = codenode.TupleType(codenode.TSItem{Type: entryType}, codenode.TSItem{Type: ctx.valueType(ctx.ResolveRef(entries.inner[1]))})
	}
	return mockRoom{named: entries.named, held: codenode.Atom("[...", entries.result, "]"), entry: ctx.element("held", nil), entryType: entryType}
}

func (entries mockCollection) add(parts ...*codenode.Accessor) *codenode.Node {
	if entries.isMap {
		return codenode.Code(entries.result, ".set(", parts[0], ",", parts[1], ")")
	}
	return codenode.Code(entries.result, ".add(", parts[0], ")")
}

// mockPairMatch keeps each half of the drawn pair that the Map's own type takes, and draws the other from that type.
func mockPairMatch(child *reflection.RunType, draw *codenode.Node, entries mockCollection, placed string, ctx *EmitContext) *codenode.Node {
	var body codeBuilder
	drawn := ctx.element("drawn", nil)
	holdsPair := mockPairTest(child, drawn, ctx)
	switch holdsPair.Value() {
	case codenode.ValueFalse:
		body.add("void(", draw, ");")
	default:
		body.add("const ", drawn, "=", draw, ";")
	}
	parts := []*codenode.Accessor{ctx.element("key", nil), ctx.element("value", nil)}
	for i, part := range parts {
		half, read := ctx.element("half", nil), codenode.Atom(drawn, "["+strconv.Itoa(i)+"]")
		switch holdsPair.Value() {
		case codenode.ValueTrue:
		case codenode.ValueFalse:
			read = textNode("undefined")
		default:
			read = codenode.Code(holdsPair, "?", read, ":undefined")
		}
		drawnHalf := mockHalf(child, i, ctx)
		conversion, named, choice := mockConversion{from: drawnHalf, to: entries.inner[i], isKey: i == 0}, entries.named[i], codenode.Code("")
		isAsked := named.isSet() && mockIsOpenHalf(child, i, ctx)
		if conversion.isGap(ctx) {
			refused := mockGapConversion.throw(ctx).Node
			if !isAsked {
				body.add(refused)
				return body.done(CodeS).Node
			}
			value := mockChild(entries.inner[i], entries.call, named, ctx)
			if value.Type == CodeNS {
				return nil
			}
			body.add("if(", named.isUnnamed(), ")", refused, ";const ", part, "=", value.Node, ";")
			continue
		}
		fits := mockFits(conversion.to, drawnHalf, half, ctx)
		if isAsked {
			value := mockChild(entries.inner[i], entries.call, named, ctx)
			if value.Type == CodeNS {
				return nil
			}
			if fits.Value() == codenode.ValueFalse {
				body.add("const ", part, "=", value.Node, ";")
				continue
			}
			choice = codenode.Code(named.isNamed(), "?", value.Node, ":")
		}
		if fits.Value() == codenode.ValueTrue {
			body.add("const ", part, "=", choice, read, ";")
			continue
		}
		own := mockChild(entries.inner[i], entries.call, mockNamed{}, ctx)
		switch {
		case own.Type == CodeNS:
			return nil
		case fits.Value() == codenode.ValueFalse:
			body.add("const ", part, "=", own.Node, ";")
		default:
			if !conversion.narrows(ctx) {
				body.add("const ", half, "=", read, ",", part, "=", choice, fits, "?", half, ":", own.Node, ";")
				continue
			}
			found := ctx.element("found", nil)
			body.add(conversion.narrow(read, found, ctx), ",", part, "=", choice, found, "?", found.Member("value", true), ":", own.Node, ";")
		}
	}
	throws := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: the contains child and the Map entry type are contradictory "+
			"(a Map entry is its [key, value] pair)."+mockNeedsValues)))
	}
	switch fits := mockFits(child, nil, entries.entry(parts...), ctx); fits.Value() {
	case codenode.ValueTrue:
	case codenode.ValueFalse:
		body.add(throws())
		return body.done(CodeS).Node
	default:
		body.add("if(!", fits, ")", throws(), ";")
	}
	body.add("if(", entries.isNew(parts...), "){", entries.add(parts...), ";"+placed+"=true}")
	return body.done(CodeS).Node
}

// mockHalf is the type of a fixed slot of the drawn pair, nil for any other.
func mockHalf(pair *reflection.RunType, slot int, ctx *EmitContext) *reflection.RunType {
	resolved := ctx.ResolveRef(pair)
	if resolved.Kind != reflection.KindTuple {
		return nil
	}
	members := tupleMembers(resolved, ctx)
	if slot >= len(members) || members[slot].Optional || tupleRestIndex(members) >= 0 {
		return nil
	}
	return members[slot].Child
}

// mockIsOpenHalf: the rule takes any value there, so `values` may name it.
func mockIsOpenHalf(pair *reflection.RunType, slot int, ctx *EmitContext) bool {
	of := ctx.ResolveRef(pair)
	if slot < len(of.Children) {
		of = ctx.ResolveRef(of.Children[slot])
	}
	if of.Child != nil {
		of = ctx.ResolveRef(of.Child)
	}
	return of.Kind == reflection.KindAny || of.Kind == reflection.KindUnknown
}

// mockPairTest tests for a list of two; False where it cannot be one, as TypeScript refuses `length===2` there.
//
//mion:kind-subset
func mockPairTest(child *reflection.RunType, drawn *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	resolved, isTwo := ctx.ResolveRef(child), codenode.Code(drawn, ".length===2")
	switch resolved.Kind {
	case reflection.KindArray:
		return isTwo
	case reflection.KindTuple:
		members := tupleMembers(resolved, ctx)
		required, hasRest := 0, tupleRestIndex(members) >= 0
		for _, member := range members {
			if !member.Optional && !isRestTupleMember(member) {
				required++
			}
		}
		switch {
		case required > 2 || !hasRest && len(members) < 2:
			return codenode.False()
		case required == 2 && len(members) == 2:
			return codenode.True()
		}
		return isTwo
	}
	return codenode.Code("Array.isArray(", drawn, ")&&", isTwo)
}

// mockKeyed is an object in parts, whose keys the rules may drop, rename and add.
type mockKeyed struct {
	bounds mockBounds
	// record holds the declared members, open every other key; one of them can be nil.
	record, open *codenode.Accessor
	members      []*reflection.RunType
	// openValue is the type of open's values.
	openValue *codenode.TSType
	// base is the type of a key that is not declared, nil for none.
	base *reflection.RunType
	// count is the number of keys now.
	count *codenode.Node
	// named is what `values` hold for each of members, by its name.
	named map[string]mockNamed
}

// mockKeyedMembers are the declared members that can hold a key, the last of each name.
func mockKeyedMembers(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var members []*reflection.RunType
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		if member.IsStatic || member.Kind == reflection.KindIndexSignature || member.Kind == reflection.KindCallSignature || mockHasNoKey(member.Name) {
			continue
		}
		members = slices.DeleteFunc(members, func(other *reflection.RunType) bool { return other.Name == member.Name })
		members = append(members, member)
	}
	return members
}

// keys lists the keys as JavaScript orders them: the draws follow that order.
func (object *mockKeyed) keys(ctx *EmitContext) *codenode.Node {
	switch {
	case object.record == nil:
		return codenode.Code("Object.keys(", object.open, ")")
	case object.open == nil:
		return codenode.Code(ctx.UsePureFn(purefnids.MockKeyOrder), "(Object.keys(", object.record, "),[])")
	}
	return codenode.Code(ctx.UsePureFn(purefnids.MockKeyOrder), "(Object.keys(", object.record, "),Object.keys(", object.open, "))")
}

// shape keeps the walker's order: names, pattern values, then a key per pattern. False: a type has no code.
func (object *mockKeyed) shape(body *codeBuilder, ctx *EmitContext) bool {
	if len(object.bounds.rules.names) > 0 && !object.rename(body, ctx) {
		return false
	}
	return len(object.bounds.rules.patterns) == 0 || object.redraw(body, ctx)
}

// drop is the statement that deletes a member's key, or throws when the member must stay.
func (object *mockKeyed) drop(member *reflection.RunType, reason string, ctx *EmitContext) *codenode.Node {
	if !member.Optional {
		return codenode.Code(mockConstrainedThrow(reason, ctx), ";")
	}
	return mockDropNamed(mockHeldMember(object.record, member, ctx), object.named[member.Name], reason, ctx)
}

func mockDropNamed(held *codenode.Accessor, named mockNamed, reason string, ctx *EmitContext) *codenode.Node {
	if !named.isSet() {
		return codenode.Code("delete ", held, ";")
	}
	return codenode.Code("{if(", named.isNamed(), "&&", held, "!==undefined)", mockConstrainedThrow(reason, ctx), ";delete ", held, "}")
}

func mockRefusedProperty(name string) string { return mockKeyRefused + "property '" + name + "')." }

// newKey hands next a drawn key, and the test that neither the object nor its type has it.
func (object *mockKeyed) newKey(from *reflection.RunType, ctx *EmitContext, next func(key *codenode.Accessor, isFree *codenode.Node) *codenode.Node) *codenode.Node {
	draw := mockChild(from, ctx.Accessor(), mockNamed{}, ctx)
	if draw.Type == CodeNS {
		return nil
	}
	drawn, key := ctx.element("drawn", nil), ctx.element("key", nil)
	isFree := codenode.List{Separator: "&&"}
	if len(object.members) > 0 {
		var declared []string
		for _, member := range object.members {
			declared = append(declared, member.Name)
		}
		list := stringSliceJS(declared)
		names := ctx.Hoist("declared", list, func() *codenode.Node {
			return codenode.Cast(textNode(list), ctx.walker.ts().only(typeString.Array()), 0)
		})
		isFree.Add("!", names, ".includes(", key, ")")
	}
	isFree.Add("!(", key, " in ", object.open, ")")
	// A second local, as a drawn literal type would not compare with the names.
	return codenode.Code("const ", drawn, "=", draw.Node, ";if(typeof ", drawn, "==='string'){const ", key,
		codenode.Annotation(ctx.walker.ts().only(typeString), false), "=", drawn, ";", next(key, isFree.Done()), "}")
}

// rename draws a new name for every key that is not declared, as the walker does, also for one that fits.
func (object *mockKeyed) rename(body *codeBuilder, ctx *EmitContext) bool {
	key := ctx.element("key", nil)
	body.add("for(const ", key, " of ", object.keys(ctx), "){")
	if len(object.members) > 0 {
		body.add("switch(", key, "){")
		for _, member := range object.members {
			name := quoteJS(member.Name)
			refused := mockRefusedProperty(member.Name)
			switch allowed := object.bounds.rules.nameFits(textNode(name), ctx); allowed.Value() {
			case codenode.ValueTrue:
				body.add("case ", name, ":continue;")
			case codenode.ValueFalse:
				body.add("case ", name, ":", object.drop(member, refused, ctx), "continue;")
			default:
				body.add("case ", name, ":if(!", allowed, ")", object.drop(member, refused, ctx), "continue;")
			}
		}
		body.add("}")
	}
	if object.open == nil {
		body.add("}")
		return true
	}
	fits := func(name *codenode.Accessor) *codenode.Node { return object.bounds.rules.nameFits(name.Node(), ctx) }
	if slices.ContainsFunc(object.bounds.rules.names, func(name *reflection.RunType) bool { return ctx.ResolveRef(name).Kind == reflection.KindNever }) {
		body.add("delete ", object.open.Index(key), "}")
		return true
	}
	held, attempt := ctx.element("held", nil), ctx.NextLocalVar("attempt")
	body.add("const ", held, "=", codenode.Cast(object.open.Index(key).Node(), ctx.walker.ts().only(object.openValue), 0), ";delete ", object.open.Index(key), ";")
	body.add("for(let " + attempt + "=0;" + attempt + "<" + strconv.Itoa(mockNameDraws) + ";" + attempt + "++){")
	renamed := object.newKey(object.bounds.rules.names[0], ctx, func(name *codenode.Accessor, isFree *codenode.Node) *codenode.Node {
		if allowed := fits(name); allowed.Value() != codenode.ValueTrue {
			isFree = codenode.Code(isFree, "&&", allowed)
		}
		return codenode.Code("if(", isFree, "){", object.open.Index(name), "=", held, ";break}")
	})
	if renamed == nil {
		return false
	}
	body.add(renamed, "}}")
	return true
}

func (rules mockRules) nameFits(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	tests := mockTests{}
	for _, name := range rules.names {
		tests.add(nil, mockFits(name, nil, key, ctx))
	}
	switch fits := tests.done(); {
	case tests.refuses:
		return codenode.False()
	case fits == nil:
		return codenode.True()
	case len(tests.list) > 1:
		return codenode.Group(fits)
	default:
		return fits
	}
}

// mockRedrawContext shrinks the lists of a value drawn again once more, as the walker does, at call's own itemLevel.
func mockRedrawContext(from any, call *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	return codenode.Atom(ctx.UsePureFn(purefnids.MockItemContext), "({...", from, ",itemLevel:", call.Member("itemLevel", true), "-1})")
}

func (object *mockKeyed) redraw(body *codeBuilder, ctx *EmitContext) bool {
	rules, call := object.bounds.rules, mockContext(ctx, "redraw")
	body.add("const ", call, "=", mockRedrawContext(ctx.Accessor(), ctx.Accessor(), ctx), ";")
	key, found := ctx.element("key", nil), ctx.element("found", nil)
	body.add("for(const ", key, " of ", object.keys(ctx), "){if(!", codenode.Group(rules.matches(key.Node(), ctx)), ")continue;")
	if len(object.members) > 0 {
		body.add("switch(", key, "){")
		for _, member := range object.members {
			held := mockHeldMember(object.record, member, ctx)
			fit := rules.fitOf(member, object.named[member.Name], held.Node(), ctx)
			if fit == nil {
				return false
			}
			body.add("case ", quoteJS(member.Name), ":{")
			if member.Optional {
				body.add("if(", held, "===undefined){delete ", held, ";continue}")
			}
			unfit := "no value found for property '" + member.Name + "'" + mockUnfit
			body.add("const ", found, "=", fit(key, call), ";if(", found, "===undefined)", object.drop(member, unfit+mockConstrainedNeeds, ctx), "else ", held, "=", found, ".value;continue}")
		}
		body.add("}")
	}
	fit := rules.fit(object.base, ctx)
	if fit == nil {
		return false
	}
	body.add("const ", found, "=", fit, "(", key, ",", call, ");if(", found, "===undefined)delete ", object.open.Index(key), ";else ", object.open.Index(key), "=", found, ".value}")
	for _, pattern := range rules.patterns {
		if pattern.Key == nil {
			continue
		}
		added := object.newKey(pattern.Key, ctx, func(name *codenode.Accessor, isFree *codenode.Node) *codenode.Node {
			tests := codenode.List{Separator: "&&"}
			tests.Add(isFree)
			if object.bounds.refusesKeys() {
				tests.Add(object.bounds.allows(name.Node(), ctx))
			}
			tests.Add(codenode.Group(rules.matches(name.Node(), ctx)))
			return codenode.Code("if(", tests.Done(), "){const ", found, "=", fit, "(", name, ",", call, ");if(", found, "!==undefined)", object.open.Index(name), "=", found, ".value}")
		})
		if added == nil {
			return false
		}
		if object.bounds.most != "" {
			body.add("if(", object.count, "<"+object.bounds.most+")")
		}
		body.add("{", added, "}")
	}
	return true
}

// refit hoists the function that draws the value of a slot again, for the rules of the index it stands at.
func (rules mockRules) refit(rt *reflection.RunType, members []*reflection.RunType, items *codenode.TSType, ctx *EmitContext) (*codenode.Node, bool) {
	types, slot, key, call := ctx.walker.ts(), codenode.Argument("slot"), codenode.Argument("k"), mockContext(ctx, "call")
	tuple, item := ctx.mockPart(), ctx.element("item", nil)
	var body codeBuilder
	body.add("switch(", slot, "){")
	for i, member := range members {
		named := mockNamed{}
		if tuple.isSet() && !isRestTupleMember(member) {
			named.at = ctx.element("part", nil)
			ctx.walker.setLocalType(named.at.Text(), mockPartType(member, false, ctx))
		}
		held := codenode.Cast(item.Node(), ctx.walker.ts().only(ctx.valueType(ctx.ResolveRef(member.Child))), 0)
		fit := rules.fitOf(member, named, held, ctx)
		if fit == nil {
			return nil, false
		}
		at := codenode.Atom(ctx.UsePureFn(purefnids.MockSlotContext), "(", call, ","+strconv.Itoa(i)+")")
		if isRestTupleMember(member) {
			at = mockRedrawContext(at, call, ctx)
		}
		label := "case " + strconv.Itoa(i) + ":"
		if i == len(members)-1 {
			label = "default:"
		}
		if named.isSet() {
			body.add(label+"{const ", named.at, "=", tuple.at, "?", tuple.at.At(i), ":undefined;return ", fit(key, at), "}")
		} else {
			body.add(label+"return ", fit(key, at), ";")
		}
	}
	body.add("}")
	shared := rt.ID
	if tuple.isSet() {
		shared += "v"
	}
	return ctx.Hoist("refit", shared, func() *codenode.Node {
		params := []codenode.Param{{Local: slot, Type: types.only(typeNumber)}, {Local: key, Type: types.only(typeString)}, {Local: call, Type: types.name(codenode.MockCall)}}
		if tuple.isSet() {
			params = append(params, codenode.Param{Local: tuple.at, Type: tuple.own}, codenode.Param{Local: item, Type: types.only(items)})
		}
		return codenode.Function(codenode.FunctionCode{
			Params: params,
			Result: types.only(mockFound(items)),
			Body:   body.done(CodeRB).Node,
		})
	}), true
}

// tupleContains answers nil when it always throws: a slot cannot be given to a match, so none may be needed.
func (rules mockRules) tupleContains(body *codeBuilder, drawn *codenode.Node, items *codenode.TSType, ctx *EmitContext) *codenode.Node {
	refused := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains over a tuple (prefixItems) base."+mockNeedsValues)))
	}
	if rules.needsMatches() {
		body.add(refused())
		return nil
	}
	filled, item := ctx.element("filled", nil), ctx.element("item", nil)
	body.add("const ", filled, "=", drawn, ";")
	for _, check := range rules.contains {
		if check.Max < 0 {
			continue
		}
		most := ">" + formats.FormatNumber(check.Max)
		switch fits := mockFits(check.Child, nil, item, ctx); fits.Value() {
		case codenode.ValueFalse:
		case codenode.ValueTrue:
			body.add("if(", filled, ".length"+most+")", refused(), ";")
		default:
			body.add("if(", filled, ".filter((", item, codenode.Annotation(ctx.walker.ts().only(items), false), ")", mockNoGuard(ctx), "=>", fits, ").length"+most+")", refused(), ";")
		}
	}
	return filled.Node()
}

// openType is the record of the keys that are not declared.
func (rules mockRules) openType(signatures []*reflection.RunType, ctx *EmitContext) *codenode.TSType {
	var keys []*codenode.TSType
	// `Object.keys` reads a record of symbols too.
	if len(rules.patterns) > 0 || slices.ContainsFunc(signatures, func(signature *reflection.RunType) bool { return isSymbolKeyedIndexSig(signature, ctx) }) {
		keys = append(keys, typeString)
	}
	for _, signature := range signatures {
		key := typeString
		if isSymbolKeyedIndexSig(signature, ctx) {
			key = codenode.WordType("symbol")
		}
		keys = append(keys, key)
	}
	return codenode.GenericType("Record", codenode.UnionType(keys...), rules.openValue(signatures, ctx))
}

func (rules mockRules) openValue(signatures []*reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if len(signatures) == 0 {
		return rules.valueType(nil, ctx)
	}
	var values []*codenode.TSType
	for _, signature := range signatures {
		values = append(values, ctx.valueType(ctx.ResolveRef(signature.Child)))
	}
	return codenode.UnionType(values...)
}
