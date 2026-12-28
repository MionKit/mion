package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// mockClass mocks a class by what the graph knows it as.
//
//mion:every-kind TestMock_EveryClassSubKindHasARow
func mockClass(rt *reflection.RunType, ctx *EmitContext) RTCode {
	switch rt.SubKind {
	case reflection.SubKindNone:
		return mockUserClass(rt, ctx)
	case reflection.SubKindDate:
		return expr(mockDraw(ctx, purefnids.MockDate, mockOption(ctx, "minDate"), mockOption(ctx, "maxDate")))
	case reflection.SubKindUrl:
		return expr("new URL('https://example.com')")
	case reflection.SubKindMap, reflection.SubKindSet:
		return mockIterable(rt, ctx)
	case reflection.SubKindNonSerializable:
		if ctx.Profile().BuildsNative() {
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

// mockTemporal checks first that the runtime has Temporal.
func mockTemporal(rt *reflection.RunType, build string, value *codenode.Node, ctx *EmitContext) RTCode {
	info, _ := reflection.TemporalInfoBySubKind(rt.SubKind)
	var body codeBuilder
	body.add(ctx.UsePureFn(purefnids.MockNeedsTemporal), "(globalThis.Temporal);return globalThis."+info.Builtin+build, value, ")")
	return body.done(CodeRB)
}

// mockIterable draws the entries of a Map or Set. A repeated key costs its draws and is not kept.
func mockIterable(rt *reflection.RunType, ctx *EmitContext) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	ctor, add := "Set", ".add("
	if isMap {
		ctor, add = "Map", ".set("
	}
	inner := iterableInnerTypes(rt, ctx)
	if ctx.EmitsTypes() && mockNotNative(rt, inner[0], ctx) {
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
	count := codenode.Code(mockOption(ctx, "arrayLength"), "??", mockItemCount(ctx, ctx.Accessor()))
	var body, loop codeBuilder
	if hasNoItems {
		body.add(count, ";return ", fresh)
		return body.done(CodeRB)
	}
	result, length, itemCall := ctx.element("entries", nil), ctx.NextLocalVar("n"), mockContext(ctx, "item")
	drawn := codenode.List{Separator: ","}
	var key *codenode.Accessor
	needsCall := false
	for i, of := range inner {
		value := mockChild(of, itemCall, ctx)
		if value.Type == CodeNS {
			return value
		}
		local := ctx.element([]string{"key", "value"}[i], nil)
		if i == 0 {
			key = local
		}
		loop.add("const ", local, "=", value.Node, ";")
		drawn.Add(local)
		needsCall = needsCall || codenode.ReadsLocal(value.Node, itemCall)
	}
	loop.add("if(!", result, ".has(", key, "))", result, add, drawn.Done(), ")")
	body.add("const "+length+"=", count, ",", result, "=", fresh, ";")
	if needsCall {
		body.add("const ", itemCall, "=", codenode.Atom(ctx.UsePureFn(purefnids.MockItemContext), "(", ctx.Accessor(), ")"), ";")
	}
	index := ctx.NextLocalVar("i")
	body.add("for(let "+index+"=0;", result, ".size<"+length+"&&"+index+"<Math.max("+length+",1)*32;"+index+"++){")
	body.code(loop.done(CodeS))
	body.add("}return ", result)
	return body.done(CodeRB)
}

// mockNotNative: scriptc 0.5.1 hands no Map or Set on a loop to typed code, and has no undefined or RegExp item.
// Asked of any typed output: a native build of the plain one looks the same from here.
func mockNotNative(rt, key *reflection.RunType, ctx *EmitContext) bool {
	key = ctx.ResolveRef(key)
	return mockOnLoop(rt, ctx) || key != nil && (key.Kind == reflection.KindUndefined || key.Kind == reflection.KindVoid || key.Kind == reflection.KindRegexp)
}

// mockUserClass is the plain object of its members, then an instance when the class is registered.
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
		isMethod := member.Kind == reflection.KindMethod || member.Kind == reflection.KindMethodSignature
		if isMethod && !member.IsStatic && !mockHasNoKey(member.Name) {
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

// mockHandledClass goes through scriptc's typed handler; a custom deserialize may change a value, so the drawn ones are set again.
func mockHandledClass(rt *reflection.RunType, data *codenode.Node, registration ClassRegistration, ctx *EmitContext) RTCode {
	if !registration.HasDeserialize {
		return classDeserializeExpr(rt, expr(data))
	}
	drawn, instance := ctx.element("data", nil), ctx.element("ci", nil)
	var body codeBuilder
	body.add("const ", drawn, codenode.Annotation(mockObjectType(rt, ctx), false), "=", data, ",", instance, "=", classDeserializeExpr(rt, expr(drawn)).Node, ";")
	for _, name := range rebuildKeyNames(rt, ctx) {
		if !isPublicWritable(rt, name, ctx) {
			continue
		}
		safe := reflection.IsSafeName(name)
		value := drawn.Member(name, safe)
		body.add("if(", value, "!==undefined)", instance.Member(name, safe), "=", value, ";")
	}
	body.add("return ", instance)
	return body.done(CodeRB)
}

func isPublicWritable(rt *reflection.RunType, name string, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		if member := ctx.ResolveRef(child); member != nil && member.Name == name {
			return !member.Readonly && (member.Visibility == nil || *member.Visibility == reflection.VisibilityPublic)
		}
	}
	return false
}

// mockObjectType is what the object arm builds: a registered class's data under scriptc, else the type itself.
func mockObjectType(rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if _, isRegistered := scriptcClassReg(rt, ctx); isRegistered {
		return ctx.walker.ts().name(codenode.TypeName{Module: codenode.ClassData, ID: rt.ID})
	}
	return ctx.valueType(rt)
}

// mockNonData is a RegExp or a function with nonDataTypes, else undefined.
func mockNonData(rt *reflection.RunType, ctx *EmitContext) RTCode {
	object := codenode.WordType("object")
	return expr(mockOption(ctx, "nonDataTypes"), "?", mockAs(mockNonDataValue(rt, ctx), rt, object, ctx),
		":", mockAs(textNode("undefined"), rt, codenode.UnionType(object, typeUndefined), ctx))
}

func mockNonDataValue(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if rt.Kind != reflection.KindRegexp {
		return codenode.Group("()=>undefined")
	}
	return mockDraw(ctx, purefnids.MockRegExp, codenode.Code(mockOption(ctx, "regexpList"), "??", mockDefault(ctx, "regexpList")))
}

// mockAs casts a value that is not a T_<id>, through a type both can be.
func mockAs(value *codenode.Node, rt *reflection.RunType, through *codenode.TSType, ctx *EmitContext) *codenode.Node {
	if rt.Kind == reflection.KindCallSignature {
		return codenode.Group(value)
	}
	return codenode.Cast(codenode.Cast(value, ctx.walker.ts().only(through), codenode.GroupsChild), ctx.valueType(rt), 0)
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
	body.add("return ", mockAs(textNode(value), rt, codenode.WordType("object"), ctx))
	return body.done(CodeRB)
}

// mockNeedsNonDataTypes: a native with no data form, or a union with one and no data arm, is left out as a member.
func mockNeedsNonDataTypes(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.Kind == reflection.KindUnion {
		for _, arm := range rt.Children {
			if rt.NotSupported && mockNeedsNonDataTypes(arm, ctx) {
				return true
			}
		}
		return false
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
		if value = mockChild(rt.Child, inner, ctx); value.Type == CodeNS {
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
	// Of unknown: a native build rejects a Promise of a type with an Error only.
	body.add("const ", promise, "=new Promise", codenode.TypeArguments(types.only(typeUnknown)), "((resolve,reject)=>{const settle=()=>{")
	body.add("if(", promiseReject, ")return reject(", promiseReject, ");try{resolve(", value.Node, ")}catch(e){"+failed+"}};")
	body.add("if(" + wait + ">0)setTimeout(settle," + wait + ");else settle()});")
	if canPassLimit {
		body.add("if(" + pastLimit + ")throw " + pastLimit + ";")
	}
	body.add("return ", codenode.Cast(codenode.Code(promise), ctx.valueType(rt), 0))
	return body.done(CodeRB)
}
