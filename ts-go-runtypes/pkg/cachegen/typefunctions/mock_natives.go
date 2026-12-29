package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// mockClass mocks a class by what the graph knows it as.
//
//mion:every-kind TestMock_EveryClassSubKindHasARow
func mockClass(rt *reflection.RunType, ctx *EmitContext) RTCode {
	switch rt.SubKind {
	case reflection.SubKindNone:
		return mockUserClass(rt, ctx)
	case reflection.SubKindDate:
		return mockPlain(rt, purefnids.MockDateOf, ctx)
	case reflection.SubKindUrl:
		return expr("new URL('https://example.com')")
	case reflection.SubKindMap, reflection.SubKindSet:
		return mockIterable(rt, ctx)
	case reflection.SubKindNonSerializable:
		if ctx.Profile().DataOnlyValues() {
			return RTCode{Type: CodeNS}
		}
		return mockNonSerializable(rt, ctx)
	case reflection.SubKindTemporalInstant:
		return mockTemporal(rt, ".fromEpochMilliseconds(", mockDraw(ctx, purefnids.MockInt, textNode("0"), textNode("4102444800000")), ctx)
	case reflection.SubKindTemporalPlainDate:
		return mockTemporal(rt, ".from(", mockDraw(ctx, purefnids.MockDateText), ctx)
	case reflection.SubKindTemporalPlainTime:
		return mockTemporal(rt, ".from(", mockDraw(ctx, purefnids.MockTimeText), ctx)
	case reflection.SubKindTemporalPlainDateTime:
		return mockTemporal(rt, ".from(", codenode.Code(mockDraw(ctx, purefnids.MockDateText), "+'T'+", mockDraw(ctx, purefnids.MockTimeText)), ctx)
	case reflection.SubKindTemporalZonedDateTime:
		return mockTemporal(rt, ".from(", codenode.Code(mockDraw(ctx, purefnids.MockDateText), "+'T'+", mockDraw(ctx, purefnids.MockTimeText), "+'[UTC]'"), ctx)
	case reflection.SubKindTemporalPlainYearMonth:
		return mockTemporal(rt, ".from(", codenode.Code(mockDraw(ctx, purefnids.MockDateText), ".slice(0,7)"), ctx)
	case reflection.SubKindTemporalPlainMonthDay:
		return mockTemporal(rt, ".from(", codenode.Code(mockDraw(ctx, purefnids.MockDateText), ".slice(5)"), ctx)
	case reflection.SubKindTemporalDuration:
		return mockTemporal(rt, ".from(", mockDraw(ctx, purefnids.MockDurationText), ctx)
	case reflection.SubKindMapKey, reflection.SubKindMapValue, reflection.SubKindSetItem:
		// Never a class: a parameter around a Map's or Set's type.
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func mockTemporal(rt *reflection.RunType, build string, value *codenode.Node, ctx *EmitContext) RTCode {
	info, _ := reflection.TemporalInfoBySubKind(rt.SubKind)
	var body codeBuilder
	body.add(ctx.UsePureFn(purefnids.MockNeedsTemporal), "(globalThis.Temporal);return globalThis."+info.Builtin+build, value, ")")
	return body.done(CodeRB)
}

// mockIterable: a repeated key still costs its draws.
func mockIterable(rt *reflection.RunType, ctx *EmitContext) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	ctor := "Set"
	if isMap {
		ctor = "Map"
	}
	inner := iterableInnerTypes(rt, ctx)
	// collection-behind-two-types, undefined-or-regexp-collection-key
	if ctx.Profile().RefusesMockCollectionsBehindTwoTypes() && (mockOnLoop(rt, ctx) || mockReachesHiddenMember(rt, ctx)) ||
		ctx.Profile().RefusesMockUndefinedOrRegExpKeys() && mockIsUndefinedOrRegExp(ctx.ResolveRef(inner[0])) {
		return RTCode{Type: CodeNS}
	}
	fresh := codenode.Code("new "+ctor, codenode.TypeArguments(iterableTypeArgs(inner, ctx)...), "()")
	hasNoItems := false
	for _, of := range inner {
		if of == nil {
			return expr(fresh)
		}
		hasNoItems = hasNoItems || mockHasNoValue(of, ctx)
	}
	bounds := mockBoundsOf(rt)
	count := bounds.clamp(codenode.Code(mockOption(ctx, "arrayLength"), "??", mockItemCount(ctx, ctx.Accessor())))
	var body, fill codeBuilder
	if hasNoItems && len(rt.Contains) == 0 {
		body.add(count, ";return ", fresh)
		return body.done(CodeRB)
	}
	entries := mockCollection{isMap: isMap, result: ctx.element("entries", nil), inner: inner, call: mockContext(ctx, "item")}
	if hasNoItems {
		body.add(count, ";const ", entries.result, "=", fresh, ";")
	}
	// Two different primitives are never equal by value, so `has` finds their repeats.
	tracks := bounds.unique && !schemadoc.HoldsOnlyPrimitives(inner[0], ctx.ResolveRef)
	if tracks && len(rt.Contains) > 0 {
		entries.tracker = ctx.element("isNew", nil)
	}
	entries.named = []mockNamed{mockItemPart("items", ctx)}
	if isMap {
		entries.named = []mockNamed{mockItemPart("keys", ctx), mockItemPart("values", ctx)}
	}
	if !mockMatches(&fill, rt, entries, ctx) {
		return RTCode{Type: CodeNS}
	}
	if !hasNoItems {
		length := ctx.NextLocalVar("n")
		body.add("const "+length+"=", count, ",", entries.result, "=", fresh, ";")
		filler := mockEntryFiller(rt, &entries, tracks, ctx)
		if filler.Type == CodeNS {
			return filler
		}
		index := ctx.NextLocalVar("i")
		fill.add("for(let "+index+"=0;", entries.result, ".size<"+length+"&&"+index+"<Math.max("+length+",1)*"+strconv.Itoa(mockEntryDraws)+";"+index+"++){", filler.Node, "}")
	}
	if entries.tracker != nil {
		body.add("const ", entries.tracker, "=", ctx.UsePureFn(purefnids.MockIsNew), "();")
	}
	filled := fill.done(CodeS)
	if codenode.ReadsLocal(filled.Node, entries.call) {
		body.add("const ", entries.call, "=", codenode.Atom(ctx.UsePureFn(purefnids.MockItemContext), "(", ctx.Accessor(), ")"), ";")
	}
	body.code(filled)
	body.add("return ", entries.result)
	return body.done(CodeRB)
}

// mockEntryFiller adds a drawn entry that is new and that `contained` lets through.
func mockEntryFiller(rt *reflection.RunType, entries *mockCollection, tracks bool, ctx *EmitContext) RTCode {
	var body codeBuilder
	parts, draws := make([]*codenode.Accessor, len(entries.inner)), make([]*codenode.Node, len(entries.inner))
	for i, of := range entries.inner {
		value := mockChild(of, entries.call, entries.named[i], ctx)
		if value.Type == CodeNS {
			return value
		}
		parts[i], draws[i] = ctx.element([]string{"key", "value"}[i], nil), value.Node
	}
	if tracks && entries.tracker == nil {
		entries.tracker = ctx.element("isNew", nil)
	}
	var item *reflection.RunType
	if !entries.isMap {
		item = entries.inner[0]
	}
	contained := mockRulesOf(rt).contained(entries.entry(parts...), item, entries.room(ctx), ctx)
	for i, part := range parts {
		if contained.Value() == codenode.ValueTrue {
			body.add("void(", draws[i], ");")
		} else {
			body.add("const ", part, "=", draws[i], ";")
		}
	}
	switch contained.Value() {
	case codenode.ValueTrue:
		return body.done(CodeS)
	case codenode.ValueFalse:
	default:
		body.add("if(", contained, ")continue;")
	}
	body.add("if(", entries.isNew(parts...), ")", entries.add(parts...))
	return body.done(CodeS)
}

func mockReachesHiddenMember(rt *reflection.RunType, ctx *EmitContext) bool {
	return reflection.MockReaches(rt, ctx.walker.resolveRef, isHiddenMember)
}

func mockIsUndefinedOrRegExp(key *reflection.RunType) bool {
	return key != nil && (key.Kind == reflection.KindUndefined || key.Kind == reflection.KindVoid || key.Kind == reflection.KindRegexp)
}

// mockUserClass is an instance only when the class is registered.
func mockUserClass(rt *reflection.RunType, ctx *EmitContext) RTCode {
	registration, isRegistered := scriptcClassReg(rt, ctx)
	if isRegistered && registration.HasSerialize {
		// Its deserialize reads the wire, which a mock does not have.
		return RTCode{Type: CodeNS}
	}
	data := mockObject(rt, ctx)
	className := registryClassName(rt, ctx)
	switch {
	case data.Type == CodeNS, !isRegistered && className == "":
		return data
	case isRegistered:
		return mockHandledClass(rt, ctx.AsExpression(data).Node, registration, ctx)
	}
	methods := codenode.List{Separator: ","}
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		if isMethodMember(member.Kind) && !member.IsStatic && !mockHasNoKey(member.Name) {
			methods.Add(quoteJS(member.Name))
		}
	}
	entry, drawn := ctx.element("cls", nil), ctx.element("data", nil)
	var body codeBuilder
	body.add("const ", entry, "=", ctx.utl(), ".getClassSerializer("+quoteJS(rt.ID)+","+quoteJS(className)+"),",
		drawn, codenode.Annotation(ctx.valueType(rt), false), "=", ctx.AsExpression(data).Node, ";")
	instance := codenode.Atom(ctx.UsePureFn(purefnids.MockInstance), "(", entry, ",", drawn, ",[", methods.Done(), "],Reflect.set)")
	body.add("return ", entry, "?", codenode.Cast(instance, ctx.valueType(rt), 0), ":", drawn)
	return body.done(CodeRB)
}

// mockHandledClass uses scriptc's typed handler; a custom deserialize may change values, so drawn ones are set again.
func mockHandledClass(rt *reflection.RunType, data *codenode.Node, registration ClassRegistration, ctx *EmitContext) RTCode {
	if !registration.HasDeserialize {
		return classDeserializeExpr(rt, expr(data))
	}
	drawn, instance := ctx.element("data", nil), ctx.element("ci", nil)
	var body codeBuilder
	body.add("const ", drawn, codenode.Annotation(dataShapeType(rt, ctx), false), "=", data, ",", instance, "=", classDeserializeExpr(rt, expr(drawn)).Node, ";")
	names := rebuildKeyNames(rt, ctx)
	for _, child := range objectMembers(rt) {
		member := ctx.ResolveRef(child)
		if member == nil || !slices.Contains(names, member.Name) || isUnwritable(member) {
			continue
		}
		safe := reflection.IsSafeName(member.Name)
		value := drawn.Member(member.Name, safe)
		body.add("if(", value, "!==undefined)", instance.Member(member.Name, safe), "=", value, ";")
	}
	body.add("return ", instance)
	return body.done(CodeRB)
}

func mockNonData(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return codenode.Code(mockOption(ctx, "nonDataTypes"), "?", mockNonDataValue(rt, ctx), ":undefined")
}

//mion:kind-subset
func mockNonDataValue(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	switch rt.Kind {
	case reflection.KindRegexp:
		return mockDraw(ctx, purefnids.MockRegExp, codenode.Code(mockOption(ctx, "regexpList"), "??", mockDefault(ctx, "regexpList")))
	case reflection.KindFunction, reflection.KindCallSignature:
		return codenode.Group("()=>undefined")
	}
	panic("unreachable")
}

// mockNonSerializable: mirrors mockNonSerializableNative (mockType.ts).
func mockNonSerializable(rt *reflection.RunType, ctx *EmitContext) RTCode {
	name := rt.TypeName
	if name == "" {
		name = rt.Name
	}
	value := "new Uint8Array([1,2,3])"
	switch name {
	case "ArrayBuffer":
		value = "new ArrayBuffer(8)"
	case "SharedArrayBuffer":
		value = "typeof SharedArrayBuffer!=='undefined'?new SharedArrayBuffer(8):new ArrayBuffer(8)"
	case "DataView":
		value = "new DataView(new ArrayBuffer(8))"
	case "Int8Array", "Int32Array":
		value = "new " + name + "([1,2,3])"
	case "Float64Array":
		value = "new Float64Array([1.5,2.5])"
	}
	var body codeBuilder
	body.add("if(!", mockOption(ctx, "nonDataTypes"), ")throw new Error("+quoteJS("Mock is disabled for non-serializable types.")+");")
	// Through `object`: a T_<id> of a buffer is another type.
	asObject := codenode.Cast(textNode(value), ctx.walker.ts().only(codenode.WordType("object")), codenode.GroupsChild)
	body.add("return ", codenode.Cast(asObject, ctx.valueType(rt), 0))
	return body.done(CodeRB)
}

// mockNeedsNonDataTypes: a native with no data form, or a union with one and no data arm, is left out as a member.
func mockNeedsNonDataTypes(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.Kind == reflection.KindUnion {
		return rt.NotSupported && slices.ContainsFunc(rt.Children, func(arm *reflection.RunType) bool { return mockNeedsNonDataTypes(arm, ctx) })
	}
	return rt.Kind == reflection.KindClass && rt.SubKind == reflection.SubKindNonSerializable
}

// mockUniqueSymbol is one symbol per function, so every call gives the same.
func mockUniqueSymbol(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return ctx.Hoist("uniqueSymbol", rt.ID, func() *codenode.Node {
		literal, _ := rt.Literal.(map[string]any)
		description, _ := literal["symbol"].(string)
		return textNode("Symbol(" + quoteJS(description) + ")")
	})
}

// mockPromise draws its value when it settles: on a timer, after the rest of the mock.
func mockPromise(rt *reflection.RunType, ctx *EmitContext) RTCode {
	call, promiseReject := ctx.Accessor(), mockOption(ctx, "promiseReject")
	wait := ctx.NextLocalVar("wait")
	inner := mockContext(ctx, "inner")
	value := expr("undefined")
	if rt.Child != nil {
		if value = mockChild(rt.Child, inner, mockNamed{}, ctx); value.Type == CodeNS {
			return value
		}
	}
	var body codeBuilder
	body.add("const "+wait+"=", mockOption(ctx, "promiseTimeOut"), "||0;")
	if mockOnLoop(rt, ctx) && reflection.MockSteps(mockReachable(rt, ctx))[rt.ID] == reflection.MockNeverEnds {
		// After the delay no caller is left to catch it.
		body.add("if("+wait+">0&&!", promiseReject, ")", ctx.UsePureFn(purefnids.MockPastLimit), "(", call.Member("o", true), ");")
	}
	if codenode.ReadsLocal(value.Node, inner) {
		body.add("const ", inner, "="+wait+">0?{...", call, ",itemLevel:0}:", call, ";")
	}
	canPassLimit := rt.Child != nil && mockReachesLoop(rt, ctx)
	pastLimit, types := ctx.NextLocalVar("pastLimit"), ctx.walker.ts()
	failed := "reject(e)"
	if canPassLimit {
		body.add("let "+pastLimit, codenode.Annotation(types.only(codenode.UnionType(codenode.WordType("Error"), typeUndefined)), false), ";")
		failed = "if(" + wait + "<=0&&e instanceof Error&&e.name==='MockRecursionError')" + pastLimit + "=e;else reject(e)"
	}
	promise := ctx.element("promise", nil)
	// Of unknown: promise-rejects-an-error-only.
	body.add("const ", promise, "=new Promise", codenode.TypeArguments(types.only(typeUnknown)), "((resolve,reject)=>{const settle=()=>{")
	body.add("if(", promiseReject, ")return reject(", promiseReject, ");try{resolve(", value.Node, ")}catch(e){"+failed+"}};")
	body.add("if(" + wait + ">0)setTimeout(settle," + wait + ");else settle()});")
	if canPassLimit {
		body.add("if(" + pastLimit + ")throw " + pastLimit + ";")
	}
	body.add("return ", codenode.Cast(codenode.Code(promise), ctx.valueType(rt), 0))
	return body.done(CodeRB)
}
