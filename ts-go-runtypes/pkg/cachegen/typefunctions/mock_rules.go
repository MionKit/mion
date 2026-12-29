package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The walker's limits (mockType.ts): draws per type for one key, fillers beside `contains`, tries per entry of a Set or Map.
const (
	mockFittingDraws = 16
	mockFillers      = 64
	mockEntryDraws   = 32
	mockNameDraws    = 8
)

const mockNeedsHook = " Supply its values with a mock hook."

// mockRules are a node's rules whose types only its own mock reads.
type mockRules struct {
	contains []*reflection.ContainsCheck
	patterns []*reflection.PatternPropCheck
	names    []*reflection.RunType
}

func mockRulesOf(rt *reflection.RunType) mockRules {
	return mockRules{contains: rt.Contains, patterns: rt.PatternProps, names: rt.PropNames}
}

// haveCode: counts that no value meets stay on the walker, as a structural format's do.
func (rules mockRules) haveCode() bool {
	return !slices.ContainsFunc(rules.contains, func(check *reflection.ContainsCheck) bool {
		return check.Max >= 0 && check.Min > check.Max
	})
}

func (rules mockRules) needsMatches() bool {
	return slices.ContainsFunc(rules.contains, func(check *reflection.ContainsCheck) bool { return check.Min > 0 })
}

func mockPatternTest(pattern *reflection.PatternPropCheck, key *codenode.Node, ctx *EmitContext) *codenode.Node {
	return codenode.Atom(ctx.hoistRegex(pattern.Source), ".test(", key, ")")
}

// matches is the test that a pattern has a rule for key.
func (rules mockRules) matches(key *codenode.Node, ctx *EmitContext) *codenode.Node {
	tests := codenode.List{Separator: "||"}
	for _, pattern := range rules.patterns {
		tests.Add(mockPatternTest(pattern, key, ctx))
	}
	return tests.Done()
}

// accept is the test that value, of the type `of`, fits the rule types of key, nil when every value does.
func (rules mockRules) accept(key, value *codenode.Node, of *reflection.RunType, ctx *EmitContext) *codenode.Node {
	var tests mockTests
	for _, pattern := range rules.patterns {
		tests.add(mockPatternTest(pattern, key, ctx), mockFits(pattern.Value, of, value, ctx))
	}
	return tests.done()
}

// contained is the test that a `contains` type takes value, of the type `of`: such a value is no filler.
func (rules mockRules) contained(value *codenode.Node, of *reflection.RunType, ctx *EmitContext) *codenode.Node {
	var tests []*codenode.Node
	for _, check := range rules.contains {
		switch fits := mockFits(check.Child, of, value, ctx); fits.Value() {
		case codenode.ValueTrue:
			return fits
		case codenode.ValueFalse:
		default:
			tests = append(tests, fits)
		}
	}
	if len(tests) == 0 {
		return codenode.False()
	}
	return codenode.Join(tests, "||")
}

// mockFits asks the `validate` of child: always a call, so the value is typed by it and a validator of the user's own counts.
// `of` is the type value was drawn from, nil for one not known.
func mockFits(child, of *reflection.RunType, value any, ctx *EmitContext) *codenode.Node {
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
	return codenode.Atom(mockValidator(resolved, ctx), "(", value, ")")
}

func mockValidator(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return codenode.Atom(ctx.registerRTLookup(ctx.CrossFamilyVariantHash("validate")+"_"+ctx.ResolveRef(rt).ID), ".fn")
}

// mockConversion is how a value drawn from one type becomes one of another, once the validator of that type took it.
type mockConversion struct {
	from, to *reflection.RunType
	// isKey: the value becomes a member of a Set or a key of a Map.
	isKey bool
}

// narrows: a plain test of the value does not do. False second: no code. from is nil for a type not known.
func (conversion mockConversion) narrows(ctx *EmitContext) (narrows, hasCode bool) {
	from, to := conversion.from, ctx.ResolveRef(conversion.to)
	if from != nil {
		from = ctx.ResolveRef(from)
		if mockHoldsType(to, from, ctx) {
			return false, true
		}
	}
	// value-of-another-object-type
	if !ctx.Profile().NarrowsMockedValues() {
		return false, true
	}
	// value-of-another-collection-type
	return true, !ctx.Profile().RefusesMockedCollections() || from != nil && !conversion.isKey && !reflection.MockReaches(from, ctx.walker.resolveRef, isSetOrMap)
}

// narrow declares found: the value draw gives as `{value}` of the type `to`, undefined when its validator refuses it.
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
	mockConstrainedNeeds = "). Supply its values with a mock hook that satisfies the constraint."
	mockUnfit            = " that fits patternProperties and its own type"
)

// mockIndexThrow throws for the item that index must hold.
type mockIndexThrow func(index any, ctx *EmitContext) *codenode.Node

func mockUnfitIndex(index any, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, codenode.Code("'"+mockConstrained+"no value found for index '+", index, "+'"+mockUnfit+mockConstrainedNeeds+"'"))
}

func mockConstrainedThrow(reason string, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, textNode(quoteJS(mockConstrained+reason+mockConstrainedNeeds)))
}

// fit hoists the function of a key and a context that draws a value for the key: one that every pattern type of it and base
// accept, as `{value}`, or undefined when no draw does. base is nil for a key with no type of its own. Nil: no code.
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

func mockFound(value *codenode.TSType) *codenode.TSType {
	return codenode.UnionType(codenode.ObjectType(codenode.TSItem{Name: "value", Type: value}), typeUndefined)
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

// fitBody is the walker's drawFitting: each type draws in turn, until a draw fits the others.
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

// mockDrawRank puts the types with a format first: another type takes their values more often than the other way round.
func mockDrawRank(rt *reflection.RunType) int {
	if rt.FormatAnnotation != nil {
		return 0
	}
	return 1
}

// mockFitDraws keeps the first of drawn's values that the others accept. With no other in force its one draw counts, a throw too.
func mockFitDraws(body *codeBuilder, drawn mockFitType, order []mockFitType, call *codenode.Accessor, ctx *EmitContext) bool {
	draw := mockChild(drawn.rt, call, ctx)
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
		fits := mockFits(other.rt, drawn.rt, value, ctx)
		if other.when != nil {
			others.Add(other.when)
			tests.add(other.when, fits)
			continue
		}
		isAlone = false
		conversion := mockConversion{from: drawn.rt, to: other.rt}
		if narrows, hasCode := conversion.narrows(ctx); fits.Value() == codenode.ValueTrue || fits.Value() == codenode.ValueFalse || !narrows {
			tests.add(nil, fits)
		} else if !hasCode {
			return false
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

// itemStep: draw is an item's value, read without fit; fit draws for the patterns, with call, the items' context.
func (bounds mockBounds) itemStep(draw, fit *codenode.Node, call *codenode.Accessor, ctx *EmitContext) mockItemStep {
	return func(body *codeBuilder, index *codenode.Node) *codenode.Node {
		if fit == nil {
			return draw
		}
		found := ctx.element("found", nil)
		body.add("const ", found, "=", fit, "(String(", index, "),", call, ");")
		bounds.endItems(body, codenode.Code(found, "===undefined"), index, mockUnfitIndex, ctx)
		return found.Member("value", true).Node()
	}
}

// endItems ends the list at index, and throws for an item it must hold.
func (bounds mockBounds) endItems(body *codeBuilder, when, index *codenode.Node, throws mockIndexThrow, ctx *EmitContext) {
	body.add("if(", when, "){")
	if bounds.needsItems() {
		body.add("if(", index, "<"+bounds.least+")", throws(index, ctx), ";")
	}
	body.add("break}")
}

// mockRuledArray draws a list with `contains` or patterns: item is entered at each draw, so the items' context stands apart.
func mockRuledArray(rt *reflection.RunType, list *codenode.Accessor, count *codenode.Node, bounds mockBounds, ctx *EmitContext) RTCode {
	var body, fill codeBuilder
	itemCall, length := mockContext(ctx, "item"), textNode(ctx.NextLocalVar("n"))
	hasNoItems := mockHasNoValue(rt.Child, ctx)
	if hasNoItems {
		body.add(count, ";")
		if len(bounds.rules.contains) == 0 {
			body.add("return ", list)
			return body.done(CodeRB)
		}
		length = textNode("0")
	} else {
		body.add("const ", length, "=", count, ";")
	}
	var draw RTCode
	var fit *codenode.Node
	if len(bounds.rules.patterns) == 0 {
		if draw = mockChild(rt.Child, itemCall, ctx); draw.Type == CodeNS {
			return draw
		}
	} else if fit = bounds.rules.fit(rt.Child, ctx); fit == nil {
		return RTCode{Type: CodeNS}
	}
	step := bounds.itemStep(draw.Node, fit, itemCall, ctx)
	if len(bounds.rules.contains) == 0 {
		fill.code(mockBoundedItems(list, bounds, step, ctx)(ctx.counter("i"), length, draw.Node))
	} else if !mockContainsItems(&fill, rt, list, length, itemCall, bounds, step, ctx) {
		return RTCode{Type: CodeNS}
	}
	filled := fill.done(CodeS)
	if codenode.ReadsLocal(filled.Node, itemCall) {
		body.add("const ", itemCall, "=", ctx.UsePureFn(purefnids.MockItemContext), "(", ctx.Accessor(), ");")
	}
	body.code(filled)
	body.add("return ", list)
	return body.done(CodeRB)
}

// mockContainsItems draws the matches first, then puts one at each index, or a filler that no `contains` type takes.
func mockContainsItems(body *codeBuilder, rt *reflection.RunType, list *codenode.Accessor, length *codenode.Node, call *codenode.Accessor, bounds mockBounds, step mockItemStep, ctx *EmitContext) bool {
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
		draw := mockChild(check.Child, call, ctx)
		if draw.Type == CodeNS {
			return false
		}
		put := codenode.Code(matched, ".push(", match, ")")
		once := mockMatch(mockConversion{from: check.Child, to: rt.Child}, draw.Node, match, "the items type are contradictory.", put, ctx)
		if once == nil {
			return false
		}
		body.code(mockTimes(check.Min, ctx, once))
		body.add(";")
	}
	var isNew *codenode.Accessor
	if bounds.unique {
		isNew = ctx.element("isNew", nil)
		body.add("const ", isNew, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
		if needsMatches {
			body.add("for(const ", match, " of ", matched, ")if(!", isNew, "(", match, "))", mockSamplingThrow(ctx, textNode(quoteJS(
				"Cannot mock contains with uniqueItems: the contains child cannot produce enough distinct values."+mockNeedsHook))), ";")
		}
	}
	tries, size := ctx.NextLocalVar("tries"), list.Member("length", true).Node()
	goes := codenode.Code(size, "<", length)
	if needsMatches {
		goes = codenode.Group(matched, ".length>0||", goes)
	}
	body.add("let "+tries+"=0;while(", goes, "&&"+tries+"<"+strconv.Itoa(mockFillers)+"){")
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
	switch contained := rules.contained(filler.Node(), rt.Child, ctx); {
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
		body.add("if(", matched, ".length>0)", mockConstrainedThrow("the key rules leave no index for a value `contains` needs", ctx), ";")
	}
	return true
}

func mockTimes(times float64, ctx *EmitContext, body *codenode.Node) RTCode {
	return countLoop(ctx.counter("i"), textNode(formats.FormatNumber(times)), RTCode{Node: body, Type: CodeS})
}

// mockMatch draws match, and throws when the collection's own type for it refuses it; then it runs next. Nil: no code.
func mockMatch(conversion mockConversion, draw *codenode.Node, match *codenode.Accessor, clash string, next *codenode.Node, ctx *EmitContext) *codenode.Node {
	throws := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: the contains child and "+clash+mockNeedsHook)))
	}
	switch fits := mockFits(conversion.to, conversion.from, match, ctx); fits.Value() {
	case codenode.ValueTrue:
		return codenode.Code("const ", match, "=", draw, ";", next)
	case codenode.ValueFalse:
		return codenode.Code("void(", draw, ");", throws())
	default:
		narrows, hasCode := conversion.narrows(ctx)
		if !hasCode {
			return nil
		}
		if !narrows {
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
		draw := mockChild(check.Child, entries.call, ctx)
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
			found := mockMatch(conversion, draw.Node, match, "the Set member type are contradictory.", put, ctx)
			if found == nil {
				return false
			}
			once.add(found)
		}
		once.add("}if(!"+placed+")", mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: "+collapse+mockNeedsHook))))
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
		fits := mockFits(entries.inner[i], drawnHalf, half, ctx)
		if fits.Value() == codenode.ValueTrue {
			body.add("const ", part, "=", read, ";")
			continue
		}
		own := mockChild(entries.inner[i], entries.call, ctx)
		switch {
		case own.Type == CodeNS:
			return nil
		case fits.Value() == codenode.ValueFalse:
			body.add("const ", part, "=", own.Node, ";")
		default:
			conversion := mockConversion{from: drawnHalf, to: entries.inner[i], isKey: i == 0}
			narrows, hasCode := conversion.narrows(ctx)
			if !hasCode {
				return nil
			}
			if !narrows {
				body.add("const ", half, "=", read, ",", part, "=", fits, "?", half, ":", own.Node, ";")
				continue
			}
			found := ctx.element("found", nil)
			body.add(conversion.narrow(read, found, ctx), ",", part, "=", found, "?", found.Member("value", true), ":", own.Node, ";")
		}
	}
	throws := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains: the contains child and the Map entry type are contradictory "+
			"(a Map entry is its [key, value] pair)."+mockNeedsHook)))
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

// mockPairTest is the test that a value of child is a list of two. TypeScript refuses `length===2` where it cannot hold.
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

// shape writes the walker's three steps: names, the values of the patterns, then a key per pattern. False: a type has no code.
func (object *mockKeyed) shape(body *codeBuilder, ctx *EmitContext) bool {
	if len(object.bounds.rules.names) > 0 && !object.rename(body, ctx) {
		return false
	}
	return len(object.bounds.rules.patterns) == 0 || object.redraw(body, ctx)
}

// drop deletes an optional member and throws for a required one.
func (object *mockKeyed) drop(member *reflection.RunType, reason string, ctx *EmitContext) *codenode.Node {
	if !member.Optional {
		return mockConstrainedThrow(reason, ctx)
	}
	return codenode.Code("delete ", object.record.Member(member.Name, member.IsSafeName))
}

// newKey draws a key and runs next with it, unless the object or its type has that key already.
func (object *mockKeyed) newKey(from *reflection.RunType, ctx *EmitContext, next func(key *codenode.Accessor, isFree *codenode.Node) *codenode.Node) *codenode.Node {
	draw := mockChild(from, ctx.Accessor(), ctx)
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
			refused := "closed or propertyNames refuses property '" + member.Name + "'"
			switch allowed := object.bounds.rules.nameFits(textNode(name), ctx); allowed.Value() {
			case codenode.ValueTrue:
				body.add("case ", name, ":continue;")
			case codenode.ValueFalse:
				body.add("case ", name, ":", object.drop(member, refused, ctx), ";continue;")
			default:
				body.add("case ", name, ":if(!", allowed, ")", object.drop(member, refused, ctx), ";continue;")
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

// nameFits is the test that every `propertyNames` type takes key.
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

// mockRedrawContext is the context of a value drawn again for a key: its lists are shorter, but it is in no list more than call.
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
			fit := rules.fit(member.Child, ctx)
			if fit == nil {
				return false
			}
			held := object.record.Member(member.Name, member.IsSafeName)
			body.add("case ", quoteJS(member.Name), ":{")
			if member.Optional {
				body.add("if(", held, "===undefined){delete ", held, ";continue}")
			}
			unfit := "no value found for property '" + member.Name + "'" + mockUnfit
			body.add("const ", found, "=", fit, "(", key, ",", call, ");if(", found, "===undefined)", object.drop(member, unfit, ctx), ";else ", held, "=", found, ".value;continue}")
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
func (rules mockRules) refit(members []*reflection.RunType, items *codenode.TSType, ctx *EmitContext) (*codenode.Node, bool) {
	types, slot, key, call := ctx.walker.ts(), codenode.Argument("slot"), codenode.Argument("k"), mockContext(ctx, "call")
	var body codeBuilder
	body.add("switch(", slot, "){")
	for i, member := range members {
		fit := rules.fit(member.Child, ctx)
		if fit == nil {
			return nil, false
		}
		at := codenode.Atom(ctx.UsePureFn(purefnids.MockSlotContext), "(", call, ","+strconv.Itoa(i)+")")
		if isRestTupleMember(member) {
			at = mockRedrawContext(at, call, ctx)
		}
		label := "case " + strconv.Itoa(i) + ":return "
		if i == len(members)-1 {
			label = "default:return "
		}
		body.add(label, fit, "(", key, ",", at, ");")
	}
	body.add("}")
	return ctx.Hoist("refit", "", func() *codenode.Node {
		return codenode.Function(codenode.FunctionCode{
			Params: []codenode.Param{{Local: slot, Type: types.only(typeNumber)}, {Local: key, Type: types.only(typeString)}, {Local: call, Type: types.name(codenode.MockCall)}},
			Result: types.only(mockFound(items)),
			Body:   body.done(CodeRB).Node,
		})
	}), true
}

// tupleContains checks a finished tuple: a slot cannot be given to a match, so a needed match always throws: nil.
func (rules mockRules) tupleContains(body *codeBuilder, drawn *codenode.Node, items *codenode.TSType, ctx *EmitContext) *codenode.Node {
	refused := func() *codenode.Node {
		return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock contains over a tuple (prefixItems) base."+mockNeedsHook)))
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
			body.add("if(", filled, ".filter((", item, codenode.Annotation(ctx.walker.ts().only(items), false), ")=>", fits, ").length"+most+")", refused(), ";")
		}
	}
	return filled.Node()
}

// openType is the record of the keys that are not declared.
func (rules mockRules) openType(signatures []*reflection.RunType, ctx *EmitContext) *codenode.TSType {
	var keys []*codenode.TSType
	if len(rules.patterns) > 0 {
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
