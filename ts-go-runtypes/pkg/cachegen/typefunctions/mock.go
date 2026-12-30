package typefunctions

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// MockEmitter writes the function that draws a value. The order of its draws sets the seeded values.
// Its arguments: the mock call (`MockCall`), never a value, and what the user's `values` hold for the type.
// Only a kind no mock starts from, a missing child or an index key TypeScript refuses answers CodeNS.
type MockEmitter struct{}

func (MockEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "c", Default: ""}, {Name: "v", Default: ""}}
}

// Supports is true for every node: a child with no code must reach EmitVisitor to drop its parents' entry too.
func (MockEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (MockEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType is false: a mock never returns its argument.
func (MockEmitter) IsNoopType(*reflection.RunType, *EmitContext) bool {
	return false
}

func (MockEmitter) Finalize(codenode.Value, *codenode.Accessor) (*codenode.Node, bool) {
	return nil, false
}

func (MockEmitter) ReturnName() string {
	return "c"
}

// EmitDependencyCall is an expression: the child returns its value.
func (MockEmitter) EmitDependencyCall(_ *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if part := ctx.mockPart(); part.isSet() {
		return ctx.emitDepCall(childID, ctx.Accessor(), ",", part.at)
	}
	return ctx.emitDepCall(childID, ctx.Accessor())
}

// EmitConstraints makes a root on a loop count its own visit; for any other caller the parent did.
func (MockEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if base.Type == CodeNS {
		return base
	}
	if rt.FormatAnnotation != nil {
		base = mockFormatLayers(rt, base, ctx)
	}
	base = mockAnswerFirst(rt, base, ctx)
	if !ctx.IsRoot() || !mockOnLoop(rt, ctx) {
		return base
	}
	call := ctx.Accessor()
	var body codeBuilder
	body.add(call, "=", call.Member("visit", true), "?", call, ":", mockEntered(rt, call.Node(), ctx), ";")
	if base.Type == CodeE {
		body.add("return ")
	}
	body.add(base.Node)
	return body.done(CodeRB)
}

// EmitVisitor returns CodeE or a self-returning CodeRB: after a CodeS body the walker returns the argument, the mock call.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (MockEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	ctx.enterMockPart(rt)
	if gap := mockGapOf(rt, ctx); gap.what != "" {
		return gap.throw(ctx)
	}
	if draw, ok := mockFormat(rt, ctx); !ok {
		return mockThrow(mockWrongRules)
	} else if draw != nil {
		return RTCode{Node: draw, Type: CodeE}
	}
	if mockRulesOf(rt).contradict() {
		return mockThrow(mockWrongRules)
	}
	switch rt.Kind {
	case reflection.KindString:
		return mockPlain(rt, purefnids.MockStringOf, ctx)

	case reflection.KindNumber:
		return mockPlain(rt, purefnids.MockNumberOf, ctx)

	case reflection.KindBigInt:
		return mockPlain(rt, purefnids.MockBigintOf, ctx)

	case reflection.KindBoolean:
		return mockPlain(rt, purefnids.MockBooleanOf, ctx)

	case reflection.KindSymbol:
		return RTCode{Node: mockDraw(ctx, purefnids.MockSymbol, mockOption(ctx, "symbolName"), mockOption(ctx, "symbolLength"),
			codenode.Code(mockOption(ctx, "symbolCharSet"), "??", mockDefault(ctx, "stringCharSet"))), Type: CodeE}

	case reflection.KindAny, reflection.KindUnknown:
		pool := ctx.NextLocalVar("pool")
		return RTCode{Type: CodeRB, Node: codenode.Code("const "+pool+"=", mockOption(ctx, "anyValuesList"), "??", mockDefault(ctx, "anyValuesList"),
			";return "+pool+"[", mockDraw(ctx, purefnids.MockInt, textNode("0"), textNode(pool+".length-1")), "]")}

	case reflection.KindEnum:
		return mockEnum(rt, ctx)

	case reflection.KindLiteral:
		return mockLiteral(rt, ctx)

	case reflection.KindTemplateLiteral:
		return mockTemplateLiteral(rt, ctx)

	case reflection.KindNull:
		return expr("null")

	case reflection.KindUndefined, reflection.KindVoid:
		return expr("undefined")

	case reflection.KindNever:
		return mockThrow("Cannot mock never type.")

	case reflection.KindArray:
		return mockArray(rt, ctx)

	case reflection.KindTuple:
		return mockTuple(rt, ctx)

	case reflection.KindTupleMember:
		return mockTupleMember(rt, ctx)

	case reflection.KindObjectLiteral:
		return mockObject(rt, ctx)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return mockProperty(rt, ctx)

	case reflection.KindUnion:
		return mockUnion(rt, ctx)

	case reflection.KindClass:
		return mockClass(rt, ctx)

	case reflection.KindObject:
		pool := mockOption(ctx, "objectList")
		picked := ctx.walker.ts().nonNull(codenode.Atom(pool, "[",
			mockDraw(ctx, purefnids.MockInt, textNode("0"), codenode.Code(pool, ".length-1")), "]"))
		if bounds := mockBoundsOf(rt); bounds.format != "" || bounds.hasKeyRules() {
			return mockBoundedAnyKeys(rt, codenode.Code("{...", picked, "}"), bounds, ctx)
		}
		return RTCode{Type: CodeE, Node: picked}

	case reflection.KindPromise:
		return mockPromise(rt, ctx)

	case reflection.KindRegexp:
		return RTCode{Type: CodeE, Node: mockHeldNonData(rt, mockNonData(rt, ctx), ctx)}

	case reflection.KindFunction, reflection.KindCallSignature:
		// scriptc takes no other function in the cast around it.
		empty := codenode.Cast(mockNonDataValue(rt, ctx), ctx.walker.ts().only(codenode.WordType("object")), 0)
		drawn := codenode.Code(mockOption(ctx, "nonDataTypes"), "?", codenode.Cast(empty, ctx.valueType(rt), 0), ":undefined")
		return RTCode{Type: CodeE, Node: mockHeldNonData(rt, drawn, ctx)}

	// No mock starts from these or steps into one.
	case reflection.KindMethod, reflection.KindParameter, reflection.KindTypeParameter,
		reflection.KindIntersection, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindIndexSignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

// mockHeldNonData casts through `object`: TypeScript refuses a direct cast of `() => undefined` to a function that returns text.
func mockHeldNonData(rt *reflection.RunType, drawn *codenode.Node, ctx *EmitContext) *codenode.Node {
	held := codenode.Cast(drawn, ctx.walker.ts().only(codenode.UnionType(codenode.WordType("object"), typeUndefined)), codenode.GroupsChild)
	return codenode.Cast(held, ctx.valueType(rt), 0)
}

// mockFormat is the draw of rt's own format. nil and true: the kind draws. false: its rules are wrong.
func mockFormat(rt *reflection.RunType, ctx *EmitContext) (*codenode.Node, bool) {
	annotation := rt.FormatAnnotation
	if annotation == nil {
		return nil, true
	}
	if mockIsWrong(rt) {
		return nil, false
	}
	if mockBoundsOf(rt).format != "" {
		return nil, true
	}
	emitter, _ := formats.Lookup(rt.Kind, annotation.Name)
	if mocker, ok := emitter.(formats.Mocker); ok {
		return ctx.formatMock(rt, mocker)
	}
	return nil, !formats.Knows(annotation.Name)
}

func mockIsWrong(rt *reflection.RunType) bool {
	annotation, bounds := rt.FormatAnnotation, mockBoundsOf(rt)
	// Nothing reads the params of a brand of the user's own.
	return annotation.Refused() != "" || formats.Knows(annotation.Name) && !formats.MockReads(annotation.Name, annotation.Params) ||
		bounds.format != "" && (bounds.contradict() || !bounds.fitsKind(rt))
}

// mockFormatLayers wraps the draw: a function the user registered answers first, and the format's rewrite comes last.
func mockFormatLayers(rt *reflection.RunType, draw RTCode, ctx *EmitContext) RTCode {
	if bounds := mockBoundsOf(rt); bounds.format != "" {
		if mockIsWrong(rt) {
			return draw
		}
		return mockBounded(rt, draw, bounds, ctx)
	}
	valueType := ctx.valueType(rt)
	asked := mockAsked(rt, valueType, ctx.Accessor())
	if draw.Type != CodeE && TransformsByOverride(rt, ctx.ResolveRef) {
		draw = ctx.AsExpression(draw)
	}
	if draw.Type != CodeE {
		given := ctx.element("given", nil)
		var body codeBuilder
		body.add("const ", given, "=", asked, ";if(", given, "!==undefined)return ", mockRewritten(rt, given.Node(), ctx), ";", draw.Node)
		return body.done(CodeRB)
	}
	given := mockGiven(rt, valueType, ctx)
	isAsked := codenode.Code("(", given, "=", asked, ")===undefined?")
	if rt.Kind == reflection.KindString || TransformsByOverride(rt, ctx.ResolveRef) {
		return expr(mockRewritten(rt, codenode.Code(isAsked, draw.Node, ":", given), ctx))
	}
	// A drawn value's parts are rewritten already.
	return expr(isAsked, draw.Node, ":", mockRewritten(rt, given, ctx))
}

// mockRewritten is value in the form its format gives it.
func mockRewritten(rt *reflection.RunType, value *codenode.Node, ctx *EmitContext) *codenode.Node {
	if isNoopForFormatTransform(rt, ctx) {
		return value
	}
	if rt.Kind == reflection.KindString && !TransformsByOverride(rt, ctx.ResolveRef) {
		return mockRewrite(rt, value, ctx)
	}
	// Only the run time knows whether the user's function is there: its call may never have run.
	// The user's call loads its function: loaded here, one that never ran would apply too.
	if overrideHashForTag(rt, "fmt") == "" {
		ctx.walker.recordCrossFamilyDep(operations.PlainHash("formatTransform") + "_" + rt.ID)
	}
	return codenode.Atom(ctx.Accessor().Member("f", true).Member("rewrite", true), codenode.TypeArguments(ctx.valueType(rt)), "(", value, ",", quoteJS(rt.ID), ")")
}

// mockAsked is the registered function's answer for rt, undefined to draw.
func mockAsked(rt *reflection.RunType, as *codenode.TSType, call *codenode.Accessor) *codenode.Node {
	return codenode.Atom(call.Member("f", true).Member("format", true), "?.", codenode.TypeArguments(as), "(", call, ",", quoteJS(rt.ID), ")")
}

// mockGiven is a hoisted slot for a user function's answer, read right after it is set, so nodes can share it.
//
//mion:kind-subset
func mockGiven(rt *reflection.RunType, valueType *codenode.TSType, ctx *EmitContext) *codenode.Node {
	key := rt.ID
	switch rt.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBigInt:
		key = strconv.Itoa(int(rt.Kind))
	}
	declared, lineKey := &ctx.walker.declarations, shareKey("given", key)
	if known := declared.shared(lineKey); known != nil {
		return known.Reference()
	}
	slot := codenode.Let(ctx.NextLocalVar("given"), nil).Typed(ctx.walker.ts().only(codenode.UnionType(valueType, typeUndefined)))
	return declared.addShared(lineKey, slot).Reference()
}

// mockOnLoop: a mock of rt can reach rt again, so generated code counts its visits.
func mockOnLoop(rt *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.walker.resolveRef(rt)
	if resolved == nil || resolved.ID == "" {
		return false
	}
	if onLoop, known := ctx.walker.factsLookup(factMockLoop, resolved.ID); known {
		return onLoop
	}
	answers := reflection.MockLoopIDs(resolved, ctx.walker.resolveRef)
	for id, onLoop := range answers {
		ctx.walker.factsStore(factMockLoop, id, onLoop)
	}
	return answers[resolved.ID]
}

// mockEntered is the context rt's own mock reads; call is the one its parent hands over.
func mockEntered(rt *reflection.RunType, call *codenode.Node, ctx *EmitContext) *codenode.Node {
	if !mockOnLoop(rt, ctx) {
		return call
	}
	return codenode.Atom(ctx.UsePureFn(purefnids.MockEnter), "(", call, ",", quoteJS(ctx.ResolveRef(rt).ID), ")")
}

// mockChild is a child's value; call is the context its parent hands over, named what `values` hold for it.
func mockChild(child *reflection.RunType, call *codenode.Accessor, named mockNamed, ctx *EmitContext) RTCode {
	if !mockOnLoop(child, ctx) {
		return mockInside(child, call, named, ctx)
	}
	entered, own := mockContext(ctx, "call"), named
	if named.isSet() {
		// A parameter of its own: TypeScript drops the outer name's narrowing in a nested function.
		own.at = ctx.element("part", nil)
		ctx.walker.setLocalType(own.at.Text(), mockPartType(child, named.isAnswered, ctx))
	}
	value := mockInside(child, entered, own, ctx)
	if value.Type == CodeNS {
		return value
	}
	var body codeBuilder
	body.add("const ", entered, "=", mockEntered(child, call.Node(), ctx), ";return ", value.Node)
	if !named.isSet() {
		return ctx.walker.hoistOver(body.done(CodeRB), call)
	}
	return ctx.walker.hoistPart(body.done(CodeRB), call, own.at, named.at, codenode.FunctionCode{Params: []codenode.Param{{Local: call}, {Local: own.at}}})
}

// mockInside is the one way to a child's value; call is already mockEntered for it.
func mockInside(child *reflection.RunType, call *codenode.Accessor, named mockNamed, ctx *EmitContext) RTCode {
	resolved, outer := ctx.ResolveRef(child), ctx.walker.mock
	if resolved == nil {
		return RTCode{Type: CodeNS}
	}
	// No answer helps: code that asked for one would only grow the text.
	isRefused, passed := named.isSet() && !isMockWrapper(resolved) && mockIsImpossible(resolved, ctx), named
	if isRefused {
		passed = mockNamed{}
	}
	ctx.walker.mock = &mockPart{mockNamed: passed, own: ctx.mockPart().own}
	ctx.SetChildAccessor(call)
	code := ctx.CompileChild(child, CodeE)
	ctx.walker.mock = outer
	if code.IsEmpty() {
		return RTCode{Type: CodeNS}
	}
	// Without a part a property needs no test: it reads its owner's options and is never visited more often.
	isProperty := resolved.Kind == reflection.KindProperty || resolved.Kind == reflection.KindPropertySignature
	if mockOnLoop(resolved, ctx) && (named.isSet() || !isProperty) {
		isPast := codenode.Code(call.Member("pastLimit", true))
		if named.isSet() {
			isPast = codenode.Code(isPast, "&&", named.isUnnamed())
		}
		code = expr(isPast, "?", mockPastLimit(ctx.walker.peekStack().RT, resolved, call, ctx), ":", code.Node)
	}
	if isRefused {
		return mockUnlessNamed(resolved, named, code.Node, ctx)
	}
	return code
}

// mockPastLimit is `undefined` where the type takes it, else a throw. call is child's own context.
func mockPastLimit(parent, child *reflection.RunType, call *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	takesUndefined := func(rt *reflection.RunType) bool {
		return rt != nil && (rt.Optional || acceptsUndefined(rt, ctx))
	}
	if takesUndefined(parent) || takesUndefined(child) || child.Kind == reflection.KindTupleMember && takesUndefined(ctx.ResolveRef(child.Child)) {
		// Typed `undefined` alone, the member would not cast to its own type.
		return mockNoAnswer(!mockIsImpossible(mockOwnType(child), ctx), ctx)
	}
	return codenode.Atom(ctx.UsePureFn(purefnids.MockPastLimit), "(", call.Member("o", true), ")")
}

// mockHasNoValue: no value of rt can exist, its rules aside.
func mockHasNoValue(rt *reflection.RunType, ctx *EmitContext) bool {
	resolved := ctx.ResolveRef(rt)
	if resolved == nil {
		return false
	}
	return mockNoValues(resolved, ctx)[resolved.ID]
}

// mockNoValues are the ids no value fits, among all that rt reaches.
func mockNoValues(rt *reflection.RunType, ctx *EmitContext) map[string]bool {
	isFree := func(node *reflection.RunType) bool { return mockIsBare(node, ctx) }
	return reflection.NoValueUnderRules(mockReachable(rt, ctx), isFree, func(node *reflection.RunType, _ func(*reflection.RunType) bool) bool {
		return mockGapOf(node, ctx).what != ""
	})
}

func mockReachable(rt *reflection.RunType, ctx *EmitContext) map[string]*reflection.RunType {
	nodes := map[string]*reflection.RunType{}
	reflection.WalkGraphResolved(rt, ctx.walker.resolveRef, func(node *reflection.RunType) reflection.WalkAction {
		nodes[node.ID] = node
		return reflection.WalkContinue
	})
	return nodes
}

// mockContext allocates the local of a child's context.
func mockContext(ctx *EmitContext, prefix string) *codenode.Accessor {
	local := ctx.element(prefix, ctx.Accessor())
	ctx.walker.setLocalType(local.Text(), ctx.walker.ts().name(codenode.MockCall))
	return local
}

func mockItemCount(ctx *EmitContext, call *codenode.Accessor) *codenode.Node {
	return codenode.Atom(ctx.UsePureFn(purefnids.MockInt), "(", call.Member("r", true), ",0,",
		call.Member("o", true).Member("maxRandomItemsLength", true), ")")
}

// mockLoop writes the loop over index that draws value; CodeNS when it has no code.
type mockLoop func(index *codenode.Accessor, length, value *codenode.Node) RTCode

// mockItems takes the collection's own context as call; named is what `values` hold for each item.
// False: item or loop has no code.
func mockItems(body *codeBuilder, item *reflection.RunType, named mockNamed, count *codenode.Node, call *codenode.Accessor, ctx *EmitContext, loop mockLoop) bool {
	count, hasNone := mockCountOf(item, named, count, ctx)
	if hasNone {
		body.add(count, ";")
		return true
	}
	itemCall, length := mockContext(ctx, "item"), textNode(ctx.NextLocalVar("n"))
	value := mockInside(item, itemCall, named, ctx)
	if value.Type == CodeNS {
		return false
	}
	body.add("const ", length, "=", count, ";")
	if codenode.ReadsLocal(value.Node, itemCall) {
		nested := codenode.Atom(ctx.UsePureFn(purefnids.MockItemContext), "(", call, ")")
		body.add("const ", itemCall, "=", mockEntered(item, nested, ctx), ";")
	}
	written := loop(ctx.counter("i"), length, value.Node)
	if written.Type == CodeNS {
		return false
	}
	body.code(written)
	return true
}

func mockArray(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeNS}
	}
	var body codeBuilder
	list := ctx.element("items", nil)
	body.add("const ", list, codenode.Annotation(ctx.valueType(ctx.ResolveRef(rt.Child)).Array(), false), "=[];")
	bounds := mockBoundsOf(rt)
	count, named := mockListCount(bounds, ctx), mockItemPart("items", ctx)
	if len(bounds.rules.contains) > 0 || len(bounds.rules.patterns) > 0 {
		filled := mockRuledArray(rt, list, count, named, bounds, ctx)
		body.add(filled.Node)
		return RTCode{Node: body.done(CodeRB).Node, Type: filled.Type}
	}
	if !mockItems(&body, rt.Child, named, count, ctx.Accessor(), ctx, mockBoundedItems(list, bounds, nil, ctx)) {
		return RTCode{Type: CodeNS}
	}
	if mockHasNoValue(rt.Child, ctx) || bounds.refusesKeys() && !bounds.unique {
		mockReached(&body, list, ctx)
	}
	filled := list.Node()
	if stack := ctx.walker.Stack; len(stack) > 1 && stack[len(stack)-2].RT.Kind == reflection.KindUnion && valueNonData(rt, ctx) != reflection.Data {
		// scriptc refuses the cast from a list to a union that has no such arm.
		filled = codenode.Cast(filled, ctx.walker.ts().only(codenode.WordType("object")), 0)
	}
	body.add("return ", filled)
	return body.done(CodeRB)
}

// mockTuple fills a list, not a literal, for a rest: scriptc refuses the spread (optional-rest-tuple-value).
// An optional slot with no value needs one too: TypeScript refuses the cast.
func mockTuple(rt *reflection.RunType, ctx *EmitContext) RTCode {
	members := tupleMembers(rt, ctx)
	values, calls, named := make([]RTCode, len(members)), make([]*codenode.Accessor, len(members)), make([]mockNamed, len(members))
	restIndex := tupleRestIndex(members)
	bounds := mockBoundsOf(rt)
	fillsList := restIndex >= 0 || bounds.shapesTuple()
	var body, rest codeBuilder
	list := ctx.element("items", nil)
	restList := list
	if restIndex >= 0 && bounds.shapesTuple() {
		restList = ctx.element("rest", nil)
	}
	for i, member := range members {
		calls[i] = mockContext(ctx, "slot")
		reads := i == restIndex
		if reads {
			onLoop := mockOnLoop(member, ctx)
			if onLoop {
				rest.add("if(", calls[i].Member("pastLimit", true), ")", restList, ".push(", mockPastLimit(rt, member, calls[i], ctx), ");else{")
			}
			if !mockItems(&rest, member.Child, mockNamed{}, mockItemCount(ctx, calls[i]), calls[i], ctx, mockBoundedItems(restList, mockBounds{}, nil, ctx)) {
				return RTCode{Type: CodeNS}
			}
			if onLoop {
				rest.add("}")
			}
		} else {
			named[i] = mockSlotPart(member, i, ctx)
			values[i] = mockInside(member, calls[i], named[i], ctx)
			if values[i].Type == CodeNS {
				return values[i]
			}
			reads = codenode.ReadsLocal(values[i].Node, calls[i])
			fillsList = fillsList || member.Optional && mockHasNoItem(member.Child, ctx)
		}
		if reads {
			slot := codenode.Atom(ctx.UsePureFn(purefnids.MockSlotContext), "(", ctx.Accessor(), ","+strconv.Itoa(i)+")")
			body.add("const ", calls[i], "=", mockEntered(member, slot, ctx), ";")
		}
	}
	tuple := ctx.valueType(rt)
	if !fillsList {
		body.add("return ", codenode.Cast(codenode.Code("[", commaCodes(values).Node, "]"), tuple, 0))
		return body.done(CodeRB)
	}
	beforeRest, afterRest := values, []RTCode(nil)
	if restIndex >= 0 {
		beforeRest, afterRest = values[:restIndex], values[restIndex+1:]
	}
	listType := codenode.Annotation(tuple.Items().Array(), false)
	filled := list.Node()
	if bounds.shapesTuple() {
		parts := boundedTuple{slots: list, count: len(beforeRest), lastCount: len(afterRest)}
		for parts.required < parts.count && !members[parts.required].Optional {
			parts.required++
		}
		parts.held = strconv.Itoa(parts.required)
		body.add("let ", list, listType, "=[", commaCodes(beforeRest).Node, "];")
		if bounds.unique || bounds.most != "" || bounds.refusesKeys() || len(bounds.rules.patterns) > 0 {
			parts.holdNamed(&body, named, ctx)
		}
		if restIndex >= 0 {
			parts.rest = restList
			body.add("let ", restList, listType, "=[];")
			body.code(rest.done(CodeS))
		}
		if len(afterRest) > 0 {
			parts.last = ctx.element("last", nil)
			body.add("const ", parts.last, listType, "=[", commaCodes(afterRest).Node, "];")
		}
		if len(bounds.rules.patterns) > 0 {
			hasCode := false
			if parts.refit, hasCode = bounds.rules.refit(rt, members, tuple.Items(), ctx); !hasCode {
				return RTCode{Type: CodeNS}
			}
		}
		filled = parts.shape(&body, tuple.Items(), bounds, ctx)
		if len(bounds.rules.contains) > 0 {
			if filled = bounds.rules.tupleContains(&body, filled, tuple.Items(), ctx); filled == nil {
				return body.done(CodeRB)
			}
		}
	} else {
		body.add("const ", list, listType, "=[", commaCodes(beforeRest).Node, "];")
		body.code(rest.done(CodeS))
		for _, value := range afterRest {
			body.add(list, ".push(", value.Node, ");")
		}
	}
	if rt.Readonly {
		// TypeScript refuses the direct cast from a list to a readonly tuple.
		filled = codenode.Cast(filled, codenode.GenericType("ReadonlyArray", tuple.Items()), 0)
	}
	body.add("return ", codenode.Cast(filled, tuple, 0))
	return body.done(CodeRB)
}

// mockTupleMember is a slot that holds one value; the tuple's arm writes a rest.
func mockTupleMember(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt.Child == nil || isRestTupleMember(rt) {
		return RTCode{Type: CodeNS}
	}
	named := ctx.mockPart().mockNamed
	if !rt.Optional {
		return mockChild(rt.Child, ctx.Accessor(), named, ctx)
	}
	drawFloat := ctx.Accessor().Member("r", true).Member("float", true)
	isAbsent := codenode.Code(drawFloat, "()>", mockOption(ctx, "optionalProbability"))
	if named.isSet() {
		isAbsent = codenode.Code(named.isUnnamed(), "&&", isAbsent)
	}
	return mockOptional(rt, named, isAbsent, textNode("undefined"), func(named mockNamed) RTCode {
		return mockChild(rt.Child, ctx.Accessor(), named, ctx)
	}, ctx)
}

// mockOptional is an optional member's value. A function of `values` can leave it out, whatever its type.
func mockOptional(rt *reflection.RunType, named mockNamed, isAbsent, none *codenode.Node, value func(mockNamed) RTCode, ctx *EmitContext) RTCode {
	if named.isSet() && mockIsImpossible(rt.Child, ctx) {
		drawn := mockOptional(rt, mockNamed{}, isAbsent, none, value, ctx)
		if drawn.Type == CodeNS {
			return drawn
		}
		return mockUnlessNamed(rt.Child, named, drawn.Node, ctx)
	}
	drawn := codenode.Code("(void(", isAbsent, "),", none, ")")
	if !mockHasNoValue(rt.Child, ctx) && (rt.Kind != reflection.KindTupleMember || !mockIsBare(rt.Child, ctx)) {
		present := value(named.answered())
		if present.Type == CodeNS {
			return present
		}
		drawn = codenode.Code(isAbsent, "?undefined:", present.Node)
	}
	if !named.isSet() {
		return expr(drawn)
	}
	return expr(mockIsFunction(named.at), "?", mockAnswer(ctx.ResolveRef(rt.Child), named.at, true, ctx), ":", drawn)
}

// mockProperty is the value alone, `undefined` when absent; the object's arm writes the key.
func mockProperty(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeNS}
	}
	named := ctx.mockPart().mockNamed
	if !rt.Optional {
		return mockPropertyValue(rt.Child, named, ctx)
	}
	isAbsent := mockAbsent(rt, named, ctx)
	needsNonData := mockNeedsNonDataTypes(rt.Child, ctx)
	if needsNonData {
		isAbsent = codenode.Code(isAbsent, "||!", mockOption(ctx, "nonDataTypes"))
	}
	// TypeScript refuses a plain undefined for a type with no value.
	return mockOptional(rt, named, isAbsent, ctx.walker.ts().nonNull(textNode("undefined")), func(named mockNamed) RTCode {
		return mockPropertyValue(rt.Child, named, ctx)
	}, ctx)
}

// mockPropertyValue writes a RegExp or function uncast (undefined-cast-to-a-member-type): `T_<id>` drops the member.
func mockPropertyValue(child *reflection.RunType, named mockNamed, ctx *EmitContext) RTCode {
	resolved := ctx.ResolveRef(child)
	isWritten := resolved != nil && (resolved.Kind == reflection.KindRegexp || resolved.Kind == reflection.KindFunction)
	if !isWritten && mockIsBare(resolved, ctx) {
		return expr("undefined")
	}
	if isWritten {
		value := mockNonData(resolved, ctx)
		if resolved.FormatAnnotation != nil {
			given := mockGiven(resolved, codenode.WordType("object"), ctx)
			value = codenode.Code("(", given, "=", mockAsked(resolved, ctx.walker.ts().only(codenode.WordType("object")), ctx.Accessor()), ")===undefined?", codenode.Group(value), ":", given)
		}
		if named.isSet() && !named.isAnswered {
			return expr(mockIsFunction(named.at), "?", mockAsk(named.at, ctx), ":", codenode.Group(value))
		}
		return expr(codenode.Group(value))
	}
	gap := mockGapOf(resolved, ctx)
	if gap.what == "" {
		return mockChild(child, ctx.Accessor(), named, ctx)
	}
	// Thrown here too: a type with a function of its own cannot name the member that holds it.
	thrown := ctx.AsExpression(gap.throw(ctx)).Node
	if !named.isSet() {
		return expr(thrown)
	}
	value := mockChild(child, ctx.Accessor(), named, ctx)
	if value.Type == CodeNS {
		return value
	}
	return expr(named.isUnnamed(), "?", thrown, ":", value.Node)
}

// objectMock is an object's literal, and what is written after it.
type objectMock struct {
	literal codenode.List
	// drawn: values of members with no key, still drawn or every later value would move.
	drawn []*codenode.Node
	// asType: an absent optional member holds `undefined`, which TypeScript refuses without a cast.
	asType     bool
	signatures []*reflection.RunType
	// named is what `values` hold, by member name; reads declares the locals that hold some of it.
	named map[string]mockNamed
	reads codeBuilder
}

// mockObject keeps the graph's order in one literal: JavaScript draws and lists the members in that order.
func mockObject(rt *reflection.RunType, ctx *EmitContext) RTCode {
	object := objectMock{literal: codenode.List{Separator: ","}, named: map[string]mockNamed{}}
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		if member != nil && member.IsStatic {
			continue
		}
		if member == nil || !object.addMember(member, ctx) {
			return RTCode{Type: CodeNS}
		}
	}
	literal := codenode.Code("{", object.literal.Done(), "}")
	if object.asType {
		literal = codenode.Cast(literal, dataShapeType(rt, ctx), 0)
	}
	drawn := RTCode{Node: codenode.Group(literal), Type: CodeE}
	if bounds := mockBoundsOf(rt); bounds.hasKeyRules() {
		if len(rt.Children) == 0 {
			return mockBoundedAnyKeys(rt, literal, bounds, ctx)
		}
		drawn = mockBoundedObject(rt, literal, object, bounds, ctx)
	} else if len(object.signatures) > 0 || len(object.drawn) > 0 {
		drawn = mockRecord(rt, literal, object, ctx)
	}
	reads := object.reads.done(CodeS)
	switch {
	case reads.IsEmpty() || drawn.Type == CodeNS:
		return drawn
	case drawn.Type == CodeE:
		return RTCode{Type: CodeRB, Node: codenode.Code(reads.Node, "return ", drawn.Node)}
	}
	return RTCode{Type: CodeRB, Node: codenode.Code(reads.Node, drawn.Node)}
}

// addMember answers false when the member has no code.
//
//mion:kind-subset
func (object *objectMock) addMember(member *reflection.RunType, ctx *EmitContext) bool {
	switch member.Kind {
	case reflection.KindIndexSignature:
		object.signatures = append(object.signatures, member)
		return true
	case reflection.KindCallSignature:
		return true
	case reflection.KindMethod, reflection.KindMethodSignature:
		if !mockHasNoKey(member.Name) && !ctx.Profile().DataOnlyValues() {
			key := jsonObjectKeyLiteral(member.Name, member.IsSafeName)
			object.spreadHidden(codenode.Code("(", mockOption(ctx, "nonDataTypes"), "?{", key, ":", codenode.Atom(ctx.UsePureFn(purefnids.MockFunction), "()"), "}:{})"), ctx)
		}
		return true
	default:
		return object.addProperty(member, ctx)
	}
}

func (object *objectMock) addProperty(member *reflection.RunType, ctx *EmitContext) bool {
	hasNoKey := mockHasNoKey(member.Name)
	if hasNoKey && mockHasNoValue(member.Child, ctx) {
		return true
	}
	named := mockFieldPart(&object.reads, member, ctx)
	object.named[member.Name] = named
	code := mockChild(member, ctx.Accessor(), named, ctx)
	if code.Type == CodeNS {
		return false
	}
	isData := !reflection.IsSymbolKeyedName(member.Name) &&
		reflection.ValueNonData(ctx.ResolveRef(member.Child), ctx.ResolveRef) == reflection.Data
	needsNonData := mockNeedsNonDataTypes(member.Child, ctx)
	leftOut := !member.Optional && needsNonData
	if needsNonData && named.isSet() {
		refused := mockRefusal("noData", ctx, ctx.mockPart().at, ","+quoteJS(member.Name))
		code = expr(named.isNamed(), "&&!", mockOption(ctx, "nonDataTypes"), "?", refused, ":", code.Node)
	}
	if leftOut && (hasNoKey || ctx.Profile().DataOnlyValues()) {
		code = expr(mockOption(ctx, "nonDataTypes"), "?", code.Node, ":undefined")
	}
	if hasNoKey || !isData && ctx.Profile().DataOnlyValues() {
		object.drawn = append(object.drawn, code.Node)
		return true
	}
	key := jsonObjectKeyLiteral(member.Name, member.IsSafeName)
	if leftOut {
		// The waiting draws run even when the member is left out.
		isIn := mockOption(ctx, "nonDataTypes")
		if named.isSet() {
			isIn = codenode.Code(isIn, "||", named.isNamed())
		}
		object.spreadHidden(object.afterDrawn(codenode.Code("(", isIn, "?{", key, ":", code.Node, "}:{})")), ctx)
		return true
	}
	value := object.afterDrawn(code.Node)
	var spread *codenode.Node
	if leavesNoKey(member) {
		own := ctx.element("own", nil)
		spread = ctx.AsExpression(RTCode{Type: CodeRB, Node: codenode.Code("const ", own, "=", value,
			";return ", own, "===undefined?{}:{", key, ":", own, "}")}).Node
	}
	switch {
	case !isData && leavesNoKey(member):
		object.spreadHidden(spread, ctx)
	case !isData:
		object.spreadHidden(codenode.Code("{", key, ":", value, "}"), ctx)
	case leavesNoKey(member):
		object.literal.Add("...", spread)
		object.asType = true
	default:
		object.literal.Add(key, ":", value)
		object.asType = object.asType || member.Optional
	}
	return true
}

// leavesNoKey: `validate` reads an own `undefined` key as present there.
func leavesNoKey(member *reflection.RunType) bool {
	return member.Optional && member.NonEnumerable && !isInheritedPropertyName(member.Name)
}

// afterDrawn draws the values with no key before value.
func (object *objectMock) afterDrawn(value *codenode.Node) *codenode.Node {
	if len(object.drawn) == 0 {
		return value
	}
	list := codenode.List{Separator: ","}
	for _, drawn := range object.drawn {
		list.Add("void(", drawn, ")")
	}
	object.drawn = nil
	return codenode.Code("(", list.Done(), ",", codenode.Group(value), ")")
}

// spreadHidden adds a key the value type does not have, which TypeScript refuses in a literal and next to an index.
func (object *objectMock) spreadHidden(hidden *codenode.Node, ctx *EmitContext) {
	object.literal.Add("...(", codenode.Cast(hidden, ctx.walker.ts().only(codenode.WordType("object")), 0), ")")
}

// mockHasNoKey: `validate` skips a symbol key, and `__proto__` would swap the mock's prototype.
func mockHasNoKey(name string) bool {
	return reflection.IsUnsafePropertyName(name) || strings.HasPrefix(name, "\xFE@")
}

// setIndexKeys moves the index keys into record. record-union-literal-as-unknown: a spread of them can crash.
func (rules mockRules) setIndexKeys(body *codeBuilder, record, indexed *codenode.Accessor, signatures []*reflection.RunType, ctx *EmitContext) {
	isSymbol := func(signature *reflection.RunType) bool { return isSymbolKeyedIndexSig(signature, ctx) }
	isText := func(signature *reflection.RunType) bool { return !isSymbol(signature) }
	move := func(keysOf string) {
		key := ctx.element("key", nil)
		body.add("for(const ", key, " of Object."+keysOf+"(", indexed, "))Reflect.set(", record, ",", key, ",", indexed.Index(key), ");")
	}
	if len(rules.patterns) > 0 || slices.ContainsFunc(signatures, isText) {
		move("keys")
	}
	if slices.ContainsFunc(signatures, isSymbol) {
		move("getOwnPropertySymbols")
	}
}

// mockRecord draws after the literal: the last values with no key, then the index keys.
func mockRecord(rt *reflection.RunType, literal *codenode.Node, object objectMock, ctx *EmitContext) RTCode {
	var body codeBuilder
	types := ctx.walker.ts()
	record := ctx.element("record", nil)
	recordType := dataShapeType(rt, ctx)
	// mixed-index-signature-write: the keys go to a record of their own.
	apart := looseIndexSig(ctx.Profile(), rt, ctx.ResolveRef)
	isReadonly := func(signature *reflection.RunType) bool { return signature.Readonly }
	if !apart && slices.ContainsFunc(object.signatures, isReadonly) {
		recordType = types.only(codenode.GenericNameType(codenode.MockMutable, recordType))
	}
	body.add("const ", record, codenode.Annotation(recordType, false), "=", literal, ";")
	for _, drawn := range object.drawn {
		body.add(drawn, ";")
	}
	target := record
	if apart {
		target = ctx.element("indexed", nil)
		body.add("const ", target, codenode.Annotation(types.only(mockRules{}.openType(object.signatures, ctx)), false), "={};")
	}
	names := collectSiblingNamedKeys(rt, ctx)
	for _, signature := range object.signatures {
		if !mockIndexSignature(&body, target, signature, names, nil, ctx) {
			return RTCode{Type: CodeNS}
		}
	}
	if apart {
		mockRules{}.setIndexKeys(&body, record, target, object.signatures, ctx)
	}
	body.add("return ", record)
	return body.done(CodeRB)
}

// mockIndexSignature answers false when the signature's key or value has no code.
func mockIndexSignature(body *codeBuilder, record *codenode.Accessor, signature *reflection.RunType, names []string, raised *raisedCap, ctx *EmitContext) bool {
	index := ctx.ResolveRef(signature.Index)
	if index == nil || signature.Child == nil {
		return false
	}
	call := ctx.Accessor()
	if mockOnLoop(signature, ctx) {
		call = mockContext(ctx, "call")
		body.add("const ", call, "=", mockEntered(signature, ctx.Accessor().Node(), ctx), ";")
	}
	var template RTCode
	var used *codenode.Accessor
	if index.Kind == reflection.KindTemplateLiteral && !mockHasNoValue(signature.Child, ctx) {
		if template = mockIndexText(index, call, ctx); template.Type == CodeNS {
			return false
		}
		used = ctx.element("used", nil)
		body.add("const ", used, "=new Set", codenode.TypeArguments(ctx.walker.ts().only(typeString)), "();")
	}
	count := mockItemCount(ctx, call)
	if raised != nil {
		cap := call.Member("o", true).Member("maxRandomItemsLength", true)
		count = codenode.Atom(ctx.UsePureFn(purefnids.MockInt), "(", call.Member("r", true), ",0,"+raised.when+"?Math.max(", cap, "??0,"+raised.least+"):", cap, ")")
	}
	return mockItems(body, signature.Child, mockNamed{}, count, call, ctx, func(counter *codenode.Accessor, length, value *codenode.Node) RTCode {
		var loop codeBuilder
		key := mockCountedKey(index, counter)
		if used != nil {
			drawn, attempt := ctx.element("key", nil), ctx.NextLocalVar("attempt")
			loop.add("let ", drawn, codenode.Annotation(ctx.walker.ts().only(typeString), false), ","+attempt+"=0;")
			loop.add("do ", drawn, "=", template.Node, ";while("+attempt+"++<5&&", used, ".has(", drawn, "));")
			loop.add(used, ".add(", drawn, ");")
			key = drawn.Node()
		}
		if key == nil {
			return RTCode{Type: CodeNS}
		}
		if taken := mockTakenNames(index, names); len(taken) > 0 {
			drawn, isFree := ctx.element("value", nil), codenode.List{Separator: "&&"}
			for _, name := range taken {
				isFree.Add(key, "!==", name)
			}
			loop.add("const ", drawn, "=", value, ";if(", isFree.Done(), ")")
			value = drawn.Node()
		}
		loop.add(record, "[", key, "]=", value)
		return countLoop(counter, length, loop.done(CodeS))
	})
}

// mockIndexText is one key of a template literal signature. A format on it counts for nothing.
func mockIndexText(index *reflection.RunType, call *codenode.Accessor, ctx *EmitContext) RTCode {
	if index.FormatAnnotation == nil {
		return mockChild(index, call, mockNamed{}, ctx)
	}
	outer := ctx.accessor
	ctx.accessor = call
	defer func() { ctx.accessor = outer }()
	return mockTemplateLiteral(index, ctx)
}

// mockCountedKey is the key of a signature that numbers its keys, nil for another kind.
//
//mion:kind-subset
func mockCountedKey(index *reflection.RunType, counter *codenode.Accessor) *codenode.Node {
	switch index.Kind {
	case reflection.KindString:
		return codenode.Code("'key'+", counter)
	case reflection.KindNumber:
		return counter.Node()
	case reflection.KindSymbol:
		return codenode.Code("Symbol.for('key'+", counter, ")")
	}
	return nil
}

// mockTakenNames are the declared names a key may equal, as literals. A name too many only costs a compare.
//
//mion:kind-subset
func mockTakenNames(index *reflection.RunType, names []string) []string {
	var taken []string
	if index.Kind == reflection.KindTemplateLiteral {
		// Its write would swap the mock's prototype.
		names = append(slices.Clip(names), reflection.UnsafePropertyNames...)
	}
	for _, name := range names {
		switch index.Kind {
		case reflection.KindString:
			if count, ok := strings.CutPrefix(name, "key"); ok && isLoopCount(count) {
				taken = append(taken, quoteJS(name))
			}
		case reflection.KindNumber:
			if isLoopCount(name) {
				taken = append(taken, name)
			}
		case reflection.KindTemplateLiteral:
			texts, _, ok := schemadoc.TemplateParts(index)
			if !ok || strings.HasPrefix(name, texts[0]) && strings.HasSuffix(name, texts[len(texts)-1]) {
				taken = append(taken, quoteJS(name))
			}
		}
	}
	return taken
}

// isLoopCount reports a whole number as JavaScript writes it.
func isLoopCount(text string) bool {
	count, err := strconv.ParseUint(text, 10, 32)
	return err == nil && strconv.FormatUint(count, 10) == text
}

// mockUnion makes the last arm the default, so every path returns.
func mockUnion(rt *reflection.RunType, ctx *EmitContext) RTCode {
	arms := mockUnionArms(rt, ctx)
	if len(arms.all) == 0 {
		return RTCode{Type: CodeNS}
	}
	var body codeBuilder
	picksFrom := ""
	countNode := textNode(strconv.Itoa(len(arms.data)))
	if arms.differ() {
		picksFrom = ctx.NextLocalVar("arms")
		body.add("const "+picksFrom+"=", mockOption(ctx, "nonDataTypes"), "?"+arms.positions(arms.nonData)+":"+arms.positions(arms.data)+";")
		countNode = textNode(picksFrom + ".length")
	}
	last, part, namedArm := len(arms.all)-1, ctx.mockPart().mockNamed, -1
	if part.isSet() {
		namedArm = slices.Index(arms.all, mockNamedArm(rt, ctx))
	}
	hasNamed := namedArm >= 0
	call, soonest, at := ctx.Accessor(), textNode("-1"), ""
	loops := last > 0 && mockReachesLoop(rt, ctx)
	if loops {
		call = mockContext(ctx, "call")
		ofData, ofNonData := mockSoonestArm(rt, arms.data, ctx), mockSoonestArm(rt, arms.nonData, ctx)
		soonest = textNode(ofData)
		if arms.differ() && ofData != ofNonData {
			soonest = codenode.Group(mockOption(ctx, "nonDataTypes"), "?"+ofNonData+":"+ofData)
		}
	}
	var pick *codenode.Node
	if last > 0 {
		at = ctx.NextLocalVar("at")
		pick = textNode(at + ".arm")
	} else {
		pick = mockDraw(ctx, purefnids.MockUnionArm, mockOption(ctx, "unionIndex"), countNode)
	}
	if arms.differ() {
		pick = codenode.Atom(picksFrom+"[", pick, "]")
	}
	open, label, end := codenode.Code("switch(", pick, "){"), "default:", "}"
	if last == 0 {
		open, label, end = codenode.Code(pick, ";"), "", ""
		if hasNamed {
			open = codenode.Code("if(", part.isUnnamed(), ")", open)
		}
	} else {
		if hasNamed {
			at := codenode.Code(strconv.Itoa(namedArm))
			if arms.differ() {
				at = codenode.Code(picksFrom + ".indexOf(" + strconv.Itoa(namedArm) + ")")
			}
			soonest = codenode.Code(soonest, ",", part.isUnnamed(), "?-1:", at)
		}
		// Any arm can fail to find a value, a registered generator's too, so every union can try the next.
		body.add("let "+at+"=", ctx.UsePureFn(purefnids.MockUnionStart), "(", ctx.Accessor(), ",", countNode, ",", soonest, ");for(;;){")
		if loops {
			body.add("const ", call, "="+at+".call;")
		}
		body.add("try{")
	}
	body.add(open)
	for i, arm := range arms.all {
		armPart := mockNamed{}
		if i == namedArm {
			armPart = part.answered()
		}
		value := mockChild(arm, call, armPart, ctx)
		if value.Type == CodeNS {
			return value
		}
		if reflection.ValueNonData(arm, ctx.ResolveRef) != reflection.Data {
			// The value type has no such arm, so TypeScript refuses a direct cast.
			value.Node = codenode.Cast(codenode.Cast(value.Node, ctx.walker.ts().only(typeUnknown), codenode.GroupsChild), ctx.valueType(rt), 0)
		}
		if i < last {
			body.add("case "+strconv.Itoa(i)+":return ", value.Node, ";")
		} else {
			body.add(label+"return ", value.Node, end)
		}
	}
	if last > 0 {
		body.add("}catch(e){"+at+"=", ctx.UsePureFn(purefnids.MockUnionNext), "("+at+",e)}}")
	}
	return body.done(CodeRB)
}

// mockReachesLoop: a mock of rt can meet `maxMockRecursion`.
func mockReachesLoop(rt *reflection.RunType, ctx *EmitContext) bool {
	return reflection.MockReaches(rt, ctx.walker.resolveRef, func(node *reflection.RunType) bool {
		return mockOnLoop(node, ctx)
	})
}

// mockSoonestArm is the arm with the shortest way to an end, the first of equals, "-1" for none or no choice.
func mockSoonestArm(rt *reflection.RunType, arms []*reflection.RunType, ctx *EmitContext) string {
	if len(arms) < 2 {
		return "-1"
	}
	steps, soonest, least := reflection.MockSteps(mockReachable(rt, ctx)), -1, reflection.MockNeverEnds
	for i, arm := range arms {
		if of := steps[ctx.ResolveRef(arm).ID]; of < least {
			soonest, least = i, of
		}
	}
	return strconv.Itoa(soonest)
}

// unionArms keep the declared order, which sets the seeded values, so never SafeUnionChildren.
type unionArms struct {
	// data is picked from by default, nonData with nonDataTypes; all holds both.
	data, nonData, all []*reflection.RunType
}

func (arms unionArms) differ() bool { return !slices.Equal(arms.data, arms.nonData) }

func (arms unionArms) positions(of []*reflection.RunType) string {
	list := make([]string, len(of))
	for i, arm := range of {
		list[i] = strconv.Itoa(slices.Index(arms.all, arm))
	}
	return "[" + strings.Join(list, ",") + "]"
}

func mockUnionArms(rt *reflection.RunType, ctx *EmitContext) (arms unionArms) {
	if slices.ContainsFunc(rt.Children, func(ref *reflection.RunType) bool { return ctx.ResolveRef(ref) == nil }) {
		return arms
	}
	noValue := mockNoValues(rt, ctx)
	arms.data = reflection.MockArms(rt, noValue, ctx.ResolveRef, false)
	// mock-arm-its-type-lacks
	arms.nonData = reflection.MockArms(rt, noValue, ctx.ResolveRef, !ctx.Profile().RefusesMockArmsTheTypeLacks())
	// One holds the other.
	if arms.all = arms.nonData; len(arms.data) > len(arms.all) {
		arms.all = arms.data
	}
	return arms
}

// mockOption reads one option as it is, unset included.
func mockOption(ctx *EmitContext, name string) *codenode.Node {
	return ctx.Accessor().Member("o", true).Member(name, true).Node()
}

func mockDefault(ctx *EmitContext, name string) *codenode.Node {
	return ctx.Accessor().Member("d", true).Member(name, true).Node()
}

func mockDraw(ctx *EmitContext, id string, args ...*codenode.Node) *codenode.Node {
	return formats.MockDraw(ctx, ctx.Accessor(), id, args...)
}

func mockStringDraw(ctx *EmitContext) *codenode.Node {
	length := mockDraw(ctx, purefnids.MockInt, textNode("1"), mockOption(ctx, "maxRandomStringLength"))
	return mockDraw(ctx, purefnids.MockString,
		codenode.Code(mockOption(ctx, "stringLength"), "??", length),
		codenode.Code(mockOption(ctx, "stringCharSet"), "||", mockDefault(ctx, "stringCharSet")))
}

func mockBoundedDraw(ctx *EmitContext, id string) *codenode.Node {
	return mockDraw(ctx, id, mockOption(ctx, "minNumber"), mockOption(ctx, "maxNumber"))
}

// mockWrongRules is the one error for rules with a silenced build error, or of a type that no build error names.
const mockWrongRules = "Cannot mock this type: its rules cannot be read, or no value meets them."

func mockThrow(message string) RTCode {
	return RTCode{Node: textNode("throw new Error(" + quoteJS(message) + ")"), Type: CodeRB}
}

// mockEnum casts each value: TypeScript refuses a plain string where a string enum is asked for.
func mockEnum(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if len(rt.Values) == 0 {
		return mockThrow("Cannot mock enum without values.")
	}
	enumType := ctx.valueType(rt)
	values := ctx.Hoist("enumValues", rt.ID, func() *codenode.Node {
		list := codenode.List{Separator: ","}
		for _, value := range rt.Values {
			literal, err := jsLiteralFromAny(value)
			if err != nil {
				panic(fmt.Sprintf("typefns: mock enum: %v", err))
			}
			list.Add(codenode.Cast(textNode(literal), enumType, 0))
		}
		return codenode.Code("[", list.Done(), "]")
	})
	count := textNode(strconv.Itoa(len(rt.Values)))
	return expr(ctx.walker.ts().nonNull(codenode.Code(values, "[", mockDraw(ctx, purefnids.MockEnumIndex, mockOption(ctx, "enumIndex"), count), "]")))
}

// mockLiteral casts the value: TypeScript refuses a plain string where a string enum member is asked for.
func mockLiteral(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if hasFlag(rt.Flags, "symbol") {
		return expr(mockUniqueSymbol(rt, ctx))
	}
	return RTCode{Node: codenode.Cast(textNode(literalText(rt)), ctx.valueType(rt), 0), Type: CodeE}
}

// mockTemplateLiteral joins texts and placeholders left to right.
func mockTemplateLiteral(rt *reflection.RunType, ctx *EmitContext) RTCode {
	texts, placeholders, ok := schemadoc.TemplateParts(rt)
	if !ok {
		texts = []string{""}
	}
	// It always starts with a text, so every `+` joins strings.
	joined := codenode.List{Separator: "+"}
	joined.Add(textNode(quoteJS(texts[0])))
	for i, placeholder := range placeholders {
		if value := mockPlaceholder(placeholder, ctx); value != nil {
			joined.Add(value)
		}
		if text := texts[i+1]; text != "" {
			joined.Add(textNode(quoteJS(text)))
		}
	}
	return RTCode{Node: codenode.Cast(joined.Done(), ctx.valueType(rt), codenode.GroupsChild), Type: CodeE}
}

// mockPlaceholder is one placeholder's value, nil for a kind that adds no text.
//
//mion:every-kind TestMock_PlaceholderKinds
func mockPlaceholder(span map[string]any, ctx *EmitContext) *codenode.Node {
	kind, _ := schemadoc.SpanKind(span["kind"])
	switch kind {
	case reflection.KindLiteral:
		if span["literal"] == nil {
			return nil
		}
		// A number stays a number in the code: JavaScript, not Go, turns it into text.
		literal, err := jsLiteralFromAny(span["literal"])
		if err != nil {
			panic(fmt.Sprintf("typefns: mock template literal: %v", err))
		}
		return textNode(literal)
	case reflection.KindNumber:
		return mockBoundedDraw(ctx, purefnids.MockNumber)
	case reflection.KindBigInt:
		return mockBoundedDraw(ctx, purefnids.MockBigint)
	case reflection.KindString, reflection.KindAny, reflection.KindUnknown:
		return mockStringDraw(ctx)
	case reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}
