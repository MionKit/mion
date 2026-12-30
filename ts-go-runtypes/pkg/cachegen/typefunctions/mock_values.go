package typefunctions

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The user's `values` name parts of a mock: a function answers for a whole value, settings say something about its inside.

// mockNamed is where the code reads the part for one node; the zero value: `values` cannot name the node.
type mockNamed struct {
	at *codenode.Accessor
	// isAnswered: the parent took the answer of a function already, so at holds settings or nothing.
	isAnswered bool
}

func (named mockNamed) isSet() bool { return named.at != nil }

func (named mockNamed) isNamed() *codenode.Node { return codenode.Code(named.at, "!==undefined") }

func (named mockNamed) isUnnamed() *codenode.Node { return codenode.Code(named.at, "===undefined") }

func (named mockNamed) answered() mockNamed {
	named.isAnswered = true
	return named
}

// mockPart is the walk's own part; own types `v` in the function being built, where only settings are left.
type mockPart struct {
	mockNamed
	own *codenode.TSType
	// passed is what the caller hands over as `v`, when the node has a function of its own.
	passed *mockPart
	// whole is `v` with the function still in it, when at is a constant that holds what is left of it.
	whole *codenode.Accessor
}

func (ctx *EmitContext) mockPart() mockPart {
	if ctx.walker.mock == nil {
		return mockPart{}
	}
	return *ctx.walker.mock
}

// enterMockPart gives a root, and a node whose settings name parts of it, a `v` of its own.
func (ctx *EmitContext) enterMockPart(rt *reflection.RunType) {
	v := ctx.walker.argument(1)
	if ctx.IsRoot() {
		ctx.walker.mock = &mockPart{mockNamed: mockNamed{at: v}, own: mockPartType(rt, true, ctx)}
		ctx.walker.mock.settle(rt, ctx)
		return
	}
	part := ctx.walker.mock
	if part == nil || !part.isSet() || mockSettingsOf(rt, ctx) != mockTakesParts {
		return
	}
	ctx.walker.mock = &mockPart{mockNamed: mockNamed{at: v, isAnswered: part.isAnswered}, own: mockPartType(rt, true, ctx), passed: part}
	ctx.walker.mock.settle(rt, ctx)
}

// settle keeps the settings in a constant of their own type (narrowed-union-keeps-its-type).
func (part *mockPart) settle(rt *reflection.RunType, ctx *EmitContext) {
	if part.isAnswered || !ctx.Profile().SettlesAnswersFirst() || !mockNamesParts(rt, ctx) {
		return
	}
	part.whole, part.at = part.at, ctx.element("s", nil)
	ctx.walker.setLocalType(part.at.Text(), part.own)
}

// mockAnswerFirst asks a function of `values` before base draws.
func mockAnswerFirst(rt *reflection.RunType, base RTCode, ctx *EmitContext) RTCode {
	part := ctx.mockPart()
	if !part.isSet() || isMockWrapper(rt) || readsMockPart(rt) {
		return base
	}
	hasFunction := part.passed != nil && codenode.ReadsLocal(base.Node, part.at)
	if part.passed != nil && !hasFunction {
		ctx.walker.mock = part.passed
		part = *part.passed
	}
	param := part.at
	if part.whole != nil {
		param = part.whole
	}
	if !part.isAnswered {
		isFunction, answer := mockIsFunction(param), mockAnswer(rt, param, false, ctx)
		if !ctx.IsRoot() && !hasFunction {
			base = ctx.AsExpression(base)
		} else if ctx.Profile().SettlesAnswersFirst() {
			base = mockWithSettings(base, part, ctx)
		}
		if base.Type == CodeE {
			base = expr(isFunction, "?", answer, ":", base.Node)
		} else {
			base = RTCode{Type: CodeRB, Node: codenode.Code("if(", isFunction, ")return ", answer, ";", base.Node)}
		}
	}
	if !hasFunction {
		return base
	}
	return ctx.walker.hoistMock(rt, base, param, *part.passed, ctx)
}

// mockWithSettings is base as statements, which read the settings from their constant.
func mockWithSettings(base RTCode, part mockPart, ctx *EmitContext) RTCode {
	var body codeBuilder
	if part.whole != nil && codenode.ReadsLocal(base.Node, part.at) {
		body.add("const ", part.at, codenode.Annotation(part.own, false), "=", part.whole, ";")
	}
	if base.Type == CodeE {
		body.add("return ")
	}
	body.add(base.Node)
	return body.done(CodeRB)
}

// hoistMock hoists body as the function of rt, which reads its own part as local.
func (w *Walker) hoistMock(rt *reflection.RunType, body RTCode, local *codenode.Accessor, passed mockPart, ctx *EmitContext) RTCode {
	return w.hoistPart(body, ctx.Accessor(), local, passed.at, codenode.FunctionCode{
		Params: []codenode.Param{{Local: ctx.Accessor()}, {Local: local, Type: mockPartType(rt, passed.isAnswered, ctx)}},
		Result: ctx.valueType(rt),
	})
}

func (w *Walker) hoistPart(body RTCode, call, local, passed *codenode.Accessor, function codenode.FunctionCode) RTCode {
	function.Body, function.Returns = body.Node, body.Type != CodeRB
	args := []*codenode.Accessor{call, passed}
	read := codenode.LocalsRead(body.Node, []*codenode.Accessor{call, local})
	for i := len(args) - 1; i >= 0; i-- {
		if !slices.Contains(read, function.Params[i].Local) {
			args, function.Params = slices.Delete(args, i, i+1), slices.Delete(function.Params, i, i+1)
		}
	}
	return RTCode{Node: w.hoistFunction("", function, args), Type: CodeE}
}

// isMockWrapper: these kinds only forward to their child, so a function answers for the child.
//
//mion:kind-subset
func isMockWrapper(rt *reflection.RunType) bool {
	switch rt.Kind {
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember:
		return true
	}
	return false
}

// readsMockPart: the draw of these takes its part itself.
//
//mion:kind-subset
func readsMockPart(rt *reflection.RunType) bool {
	if rt.FormatAnnotation != nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt:
		return true
	case reflection.KindClass:
		return rt.SubKind == reflection.SubKindDate
	}
	return false
}

// mockPlain is a plain value: the answer of its part, or a draw within its settings.
func mockPlain(rt *reflection.RunType, id string, ctx *EmitContext) RTCode {
	args := codenode.List{Separator: ","}
	args.Add(ctx.Accessor())
	if part := ctx.mockPart(); part.isSet() && (!part.isAnswered || mockSettingsOf(rt, ctx) == mockTakesLimits) {
		args.Add(part.at)
	}
	return expr(codenode.Atom(ctx.UsePureFn(id), "(", args.Done(), ")"))
}

func mockIsFunction(part *codenode.Accessor) *codenode.Node {
	return codenode.Code("typeof ", part, "==='function'")
}

func mockAsk(part *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	call := ctx.Accessor()
	return codenode.Atom(part.Present(), "(", call.Member("f", true).Member("context", true), "(", call.Member("r", true), "))")
}

// mockAnswer is what the function in part answers for rt, in the form its format gives a value.
// takesUndefined: the place may be left out.
func mockAnswer(rt *reflection.RunType, part *codenode.Accessor, takesUndefined bool, ctx *EmitContext) *codenode.Node {
	if reflection.FamilyOf(rt.Kind) == reflection.FamilyFunction {
		// mockPartArms types the answer `unknown`.
		return codenode.Cast(mockAsk(part, ctx), ctx.valueType(rt), 0)
	}
	if rt.FormatAnnotation == nil {
		return mockAsk(part, ctx)
	}
	if bounds := mockBoundsOf(rt); bounds.format != "" {
		return mockAnswerInBounds(rt, part, bounds, takesUndefined, ctx)
	}
	if isNoopForFormatTransform(rt, ctx) {
		return mockAsk(part, ctx)
	}
	given := mockGiven(rt, ctx.valueType(rt), ctx)
	return codenode.Code("(", given, "=", mockAsk(part, ctx), ")===undefined?", mockNoAnswer(takesUndefined, ctx), ":", mockRewritten(rt, given, ctx))
}

func mockNoAnswer(takesUndefined bool, ctx *EmitContext) *codenode.Node {
	if takesUndefined {
		return textNode("undefined")
	}
	return ctx.walker.ts().nonNull(textNode("undefined"))
}

func mockAnswerInBounds(rt *reflection.RunType, part *codenode.Accessor, bounds mockBounds, takesUndefined bool, ctx *EmitContext) *codenode.Node {
	call, valueType := ctx.Accessor(), ctx.valueType(rt)
	key := rt.ID
	if takesUndefined {
		key += "?"
		if ctx.EmitsTypes() {
			valueType = codenode.UnionType(valueType, typeUndefined)
		}
	}
	answer := ctx.Hoist("answer", key, func() *codenode.Node {
		ask, inner, value, attempt := ctx.element("ask", nil), mockContext(ctx, "call"), ctx.element("value", nil), ctx.NextLocalVar("attempt")
		outer := ctx.accessor
		ctx.accessor = inner
		defer func() { ctx.accessor = outer }()
		var body codeBuilder
		body.add("for(let "+attempt+"=0;"+attempt+"<"+strconv.Itoa(mockAttempts)+";"+attempt+"++){const ", value, "=", mockAsk(ask, ctx), ";if(", value, "===undefined)return ", mockNoAnswer(takesUndefined, ctx), ";")
		body.add("if(", mockMeets(rt, bounds, value, nil, ctx), ")return ")
		body.add(mockRewritten(rt, value.Node(), ctx), "}", mockBoundsFailed(bounds, ctx))
		types := ctx.walker.ts()
		return codenode.Function(codenode.FunctionCode{
			Params: []codenode.Param{
				{Local: ask, Type: types.only(codenode.GenericNameType(codenode.MockAnswer, valueType))},
				{Local: inner, Type: types.name(codenode.MockCall)},
			},
			Result: valueType,
			Body:   body.done(CodeRB).Node,
		})
	})
	return codenode.Atom(answer, "(", part.Present(), ",", call, ")")
}

func mockBoundsFailed(bounds mockBounds, ctx *EmitContext) *codenode.Node {
	return mockSamplingThrow(ctx, textNode(quoteJS("Cannot mock a structural format: "+strconv.Itoa(mockAttempts)+" candidates all failed the "+
		bounds.format+" constraints. Supply its values with the `values` option, so that they satisfy them.")))
}

// mockRewrite is in a function: a rewrite can name its value twice, and a draw must run once.
func mockRewrite(rt *reflection.RunType, value *codenode.Node, ctx *EmitContext) *codenode.Node {
	text := codenode.Argument("text")
	key := formatTransformExpr(rt, text, formats.NewScratchEmitContext()).Src()
	return formats.HoistCall(ctx, "rewrite", key, formats.Param(ctx, text, "string"), value, func() *codenode.Node {
		return codenode.Code("return ", formatTransformExpr(rt, text, ctx).Ungrouped())
	})
}

// mockRefusal calls one of the functions that throw for a part no value goes with.
func mockRefusal(name string, ctx *EmitContext, args ...any) *codenode.Node {
	return codenode.Atom(ctx.Accessor().Member("f", true).Member(name, true), "(", codenode.Code(args...), ")")
}

// mockUnlessNamed throws when `values` name something in a type that no value can satisfy.
func mockUnlessNamed(rt *reflection.RunType, named mockNamed, code *codenode.Node, ctx *EmitContext) RTCode {
	kind := strconv.Itoa(int(ctx.ResolveRef(rt).Kind))
	return expr(named.isUnnamed(), "?", code, ":", mockRefusal("impossible", ctx, kind))
}

// mockIsImpossible asks what the walker reads from the node's `impossible` flag.
func mockIsImpossible(rt *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.ResolveRef(rt)
	if resolved == nil || resolved.ID == "" {
		return false
	}
	if isImpossible, known := ctx.walker.factsLookup(factMockImpossible, resolved.ID); known {
		return isImpossible
	}
	nodes := mockReachable(resolved, ctx)
	answers := MockImpossibleIDs(nodes)
	for id := range nodes {
		ctx.walker.factsStore(factMockImpossible, id, answers[id])
	}
	return answers[resolved.ID]
}

// mockSettings says which settings a type takes beside a function.
type mockSettings int

const (
	mockTakesNone mockSettings = iota
	// mockTakesLimits is `{min, max}`.
	mockTakesLimits
	// mockTakesParts names what is inside the value.
	mockTakesParts
)

//mion:kind-subset
func mockSettingsOf(rt *reflection.RunType, ctx *EmitContext) mockSettings {
	switch rt.Kind {
	case reflection.KindNumber:
		if rt.FormatAnnotation == nil && rt.Literal == nil {
			return mockTakesLimits
		}
	case reflection.KindArray, reflection.KindTuple:
		return mockTakesParts
	case reflection.KindObjectLiteral:
		if slices.ContainsFunc(rt.Children, func(ref *reflection.RunType) bool { return isMockField(ctx.ResolveRef(ref)) }) {
			return mockTakesParts
		}
	case reflection.KindUnion:
		if mockNamedArm(rt, ctx) != nil {
			return mockTakesParts
		}
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindDate:
			if rt.FormatAnnotation == nil {
				return mockTakesLimits
			}
		case reflection.SubKindNone, reflection.SubKindMap, reflection.SubKindSet:
			return mockTakesParts
		}
	}
	return mockTakesNone
}

// mockNamesParts: V_<id> is an object type. It is `undefined` for `string | null`, whose arm takes a function only.
func mockNamesParts(rt *reflection.RunType, ctx *EmitContext) bool {
	if rt.Kind == reflection.KindUnion {
		arm := ctx.ResolveRef(mockNamedArm(rt, ctx))
		return arm != nil && mockSettingsOf(arm, ctx) != mockTakesNone
	}
	return mockSettingsOf(rt, ctx) == mockTakesParts
}

// isMockField: a member that `values` can name.
//
//mion:kind-subset
func isMockField(member *reflection.RunType) bool {
	if member == nil || member.IsStatic || member.Child == nil || mockHasNoKey(member.Name) || mockIsMisread(member.Name) {
		return false
	}
	switch member.Kind {
	case reflection.KindProperty, reflection.KindPropertySignature:
		return true
	}
	return false
}

// mockNamedArm is the arm that settings of a union go to: they name `X` in `X | null`. Nil when more than one is present.
func mockNamedArm(rt *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if mockHasBrokenArm(rt, ctx) {
		return nil
	}
	var named *reflection.RunType
	// The settings' type is the same on every target, so an arm that a native program leaves out counts here.
	for _, arm := range reflection.MockArms(rt, reflection.NoValueIDs(mockReachable(rt, ctx)), ctx.ResolveRef, false) {
		resolved := ctx.ResolveRef(arm)
		if resolved.Kind == reflection.KindNull || resolved.Kind == reflection.KindUndefined || resolved.Kind == reflection.KindVoid {
			continue
		}
		if named != nil {
			return nil
		}
		named = arm
	}
	return named
}

// mockPartType is what `values` can hold for rt; isAnswered leaves the function out.
func mockPartType(rt *reflection.RunType, isAnswered bool, ctx *EmitContext) *codenode.TSType {
	if !ctx.EmitsTypes() {
		return nil
	}
	return codenode.UnionType(append(mockPartArms(rt, isAnswered, ctx), typeUndefined)...)
}

func mockPartArms(rt *reflection.RunType, isAnswered bool, ctx *EmitContext) []*codenode.TSType {
	takesUndefined := false
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return []*codenode.TSType{codenode.GenericNameType(codenode.MockAnswer, typeUnknown)}
	}
	if isMockWrapper(rt) {
		takesUndefined = rt.Optional
		rt = ctx.ResolveRef(rt.Child)
	}
	var arms []*codenode.TSType
	if !isAnswered {
		answer := codenode.NameType(valueName(rt.ID))
		if reflection.FamilyOf(rt.Kind) == reflection.FamilyFunction {
			// Its default values have no type text.
			answer = typeUnknown
		} else if takesUndefined {
			answer = codenode.UnionType(answer, typeUndefined)
		}
		arms = append(arms, codenode.GenericNameType(codenode.MockAnswer, answer))
	}
	switch mockSettingsOf(rt, ctx) {
	case mockTakesLimits:
		limit := typeNumber
		if rt.Kind == reflection.KindClass {
			limit = codenode.WordType("Date")
		}
		arms = append(arms, codenode.ObjectType(codenode.TSItem{Name: "min", Type: limit, Optional: true}, codenode.TSItem{Name: "max", Type: limit, Optional: true}))
	case mockTakesParts:
		arms = append(arms, codenode.NameType(codenode.TypeName{Module: codenode.MockValues, ID: rt.ID}))
	}
	return arms
}

// MockValuesPrinter prints `V_<id>`: the settings `values` can hold for a type, functions for the whole value left out.
type MockValuesPrinter struct{ ctx *EmitContext }

func NewMockValuesPrinter(resolve func(id string) *reflection.RunType) *MockValuesPrinter {
	walker := &Walker{Typed: true, derefFn: func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		return resolve(rt.ID)
	}}
	return &MockValuesPrinter{ctx: &EmitContext{walker: walker}}
}

// Text is `undefined` for a type that takes no settings; the names are those the text spells.
func (printer *MockValuesPrinter) Text(rt *reflection.RunType) (string, []codenode.TypeName) {
	printed := typeUndefined
	switch arms := mockPartArms(rt, true, printer.ctx); mockSettingsOf(rt, printer.ctx) {
	case mockTakesLimits:
		printed = arms[0]
	case mockTakesParts:
		printed = printer.parts(rt)
	}
	text, names := codenode.PrintAs(codenode.Annotation(printed, false), codenode.TS)
	return strings.TrimPrefix(text, ":"), names
}

//mion:kind-subset
func (printer *MockValuesPrinter) parts(rt *reflection.RunType) *codenode.TSType {
	ctx := printer.ctx
	part := func(name string, of *reflection.RunType) codenode.TSItem {
		return codenode.TSItem{Name: name, Type: codenode.UnionType(mockPartArms(of, false, ctx)...), Optional: true}
	}
	switch rt.Kind {
	case reflection.KindArray:
		return codenode.ObjectType(part("items", rt.Child), codenode.TSItem{Name: "length", Type: typeNumber, Optional: true})
	case reflection.KindTuple:
		var slots []codenode.TSItem
		for i, member := range tupleMembers(rt, ctx) {
			if !isRestTupleMember(member) {
				slots = append(slots, part(strconv.Itoa(i), member))
			}
		}
		// `readValues` turns a list into an object with these keys.
		return codenode.ObjectType(slots...)
	case reflection.KindUnion:
		if arm := ctx.ResolveRef(mockNamedArm(rt, ctx)); mockSettingsOf(arm, ctx) != mockTakesNone {
			return mockPartArms(arm, true, ctx)[0]
		}
		return typeUndefined
	case reflection.KindClass:
		switch inner := iterableInnerTypes(rt, ctx); rt.SubKind {
		case reflection.SubKindMap:
			return codenode.ObjectType(part("keys", inner[0]), part("values", inner[1]))
		case reflection.SubKindSet:
			return codenode.ObjectType(part("items", inner[0]))
		}
	}
	var fields []codenode.TSItem
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		if !isMockField(member) {
			continue
		}
		name := jsonObjectKeyLiteral(member.Name, member.IsSafeName)
		fields = slices.DeleteFunc(fields, func(field codenode.TSItem) bool { return field.Name == name })
		fields = append(fields, part(name, member))
	}
	return codenode.ObjectType(fields...)
}

func mockSlotPart(member *reflection.RunType, index int, ctx *EmitContext) mockNamed {
	part := ctx.mockPart()
	if !part.isSet() || isRestTupleMember(member) {
		return mockNamed{}
	}
	return mockNamed{at: part.at.OptionalMember(strconv.Itoa(index), false)}
}

func mockLocalPart(body *codeBuilder, member *reflection.RunType, read *codenode.Node, ctx *EmitContext) mockNamed {
	local := ctx.element("part", nil)
	ctx.walker.setLocalType(local.Text(), mockPartType(member, false, ctx))
	body.add("const ", local, "=", read, ";")
	return mockNamed{at: local}
}

// mockFieldPart reads a member's part, a name that every object inherits only when it is the user's own key.
func mockFieldPart(body *codeBuilder, member *reflection.RunType, ctx *EmitContext) mockNamed {
	part := ctx.mockPart()
	if !part.isSet() || !isMockField(member) {
		return mockNamed{}
	}
	if !isInheritedPropertyName(member.Name) {
		return mockNamed{at: part.at.OptionalMember(member.Name, member.IsSafeName)}
	}
	read := part.at.Member(member.Name, member.IsSafeName)
	return mockLocalPart(body, member, codenode.Code(part.at, "&&Object.keys(", part.at, ").includes("+quoteJS(member.Name)+")?", read, ":undefined"), ctx)
}

// mockItemPart is the part under one of the settings of a list, Map or Set.
func mockItemPart(name string, ctx *EmitContext) mockNamed {
	part := ctx.mockPart()
	if !part.isSet() {
		return mockNamed{}
	}
	return mockNamed{at: part.at.OptionalMember(name, true)}
}

// mockListCount is a list's item count: the asked length, which must be within the bounds, or a draw.
func mockListCount(bounds mockBounds, ctx *EmitContext) *codenode.Node {
	drawn := codenode.Code(mockOption(ctx, "arrayLength"), "??", mockItemCount(ctx, ctx.Accessor()))
	part := ctx.mockPart()
	if !part.isSet() {
		return bounds.clamp(drawn)
	}
	asked := part.at.OptionalMember("length", true)
	if bounds.least == "" && bounds.most == "" {
		return codenode.Code(asked, "??", drawn)
	}
	least, most := "0", "Infinity"
	if bounds.least != "" {
		least = bounds.least
	}
	if bounds.most != "" {
		most = bounds.most
	}
	return codenode.Code(asked, "===undefined?", bounds.clamp(drawn), ":", mockRefusal("length", ctx, part.at, ",", part.at.Member("length", true), ","+least+","+most))
}

// mockReached throws when the rules ended a list before its asked length.
func mockReached(body *codeBuilder, list *codenode.Accessor, ctx *EmitContext) {
	if part := ctx.mockPart(); part.isSet() {
		body.add("if(", part.at, ")", mockRefusal("reached", ctx, part.at, ",", part.at.Member("length", true), ",", list, ".length"), ";")
	}
}

func mockAbsent(rt *reflection.RunType, named mockNamed, ctx *EmitContext) *codenode.Node {
	isAbsent := codenode.Atom(ctx.UsePureFn(purefnids.MockIsAbsent), "(", ctx.Accessor().Member("o", true), ",", ctx.Accessor().Member("r", true).Member("float", true), "(),"+quoteJS(rt.Name)+")")
	if !named.isSet() {
		return isAbsent
	}
	return codenode.Code(named.isUnnamed(), "&&", isAbsent)
}
