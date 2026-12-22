package typefunctions

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireRead: prologue statements (nil: none) run before value, an expression.
// value is text mion wrote, or a dependency child's call node: the walker's frame result.
type wireRead struct {
	prologue *codenode.Node
	value    RTCode
}

func (builder *codeBuilder) writeRead(read wireRead, before string, ref *reflection.RunType, after string, ctx *EmitContext) {
	builder.node(read.prologue)
	builder.text(before)
	builder.code(brandValue(ref, read.value, ctx))
	builder.text(after)
}

func checkedRead(check, value string) (wireRead, bool) {
	return wireRead{prologue: textNode(check), value: identityExpr(value)}, true
}

// identityRead is a read that takes accessor as it is.
func identityRead(accessor string) wireRead {
	return wireRead{value: identityExpr(accessor)}
}

// leafRead takes a parse.go leaf check as the prologue.
func leafRead(check RTCode, v string) (wireRead, bool) {
	if check.Type == CodeNS {
		return wireRead{}, false
	}
	return wireRead{prologue: check.Node, value: identityExpr(v)}, true
}

func typedTargetAnn(rt *reflection.RunType, ctx *EmitContext) string {
	if rt == nil || rt.ID == "" || ctx.walker == nil {
		return ""
	}
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID))
}

// typedArrayTargetAnn types the array a restore fills: a readonly T_<id> takes no writes, so it gets `T_<id>[number][]`.
func typedArrayTargetAnn(rt *reflection.RunType, ctx *EmitContext) string {
	if rt == nil || !rt.Readonly || rt.ID == "" || ctx.walker == nil {
		return typedTargetAnn(rt, ctx)
	}
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID) + "[number][]")
}

func bindWireLocal(ref *reflection.RunType, varName string, ctx *EmitContext) string {
	typeRef := wireTypeRefOf(ref, ctx)
	if typeRef == "" {
		return ""
	}
	ctx.walker.setLocalVarType(varName, typeRef)
	return ctx.walker.tsAnn(" as " + typeRef)
}

// setWireLocalType types varName, a possible hoisted context fn param, as ref's wire type put in position's `%s`.
// A ref with no wire name leaves the param to ctxFnLocalParamType.
func setWireLocalType(ref *reflection.RunType, varName, position string, ctx *EmitContext) {
	if typeRef := wireTypeRefOf(ref, ctx); typeRef != "" {
		ctx.walker.setLocalVarType(varName, strings.Replace(position, "%s", typeRef, 1))
	}
}

// setTypeLocal types varName, a local a hoisted context fn may take as a param, as ref's T_<id>.
func setTypeLocal(ref *reflection.RunType, varName string, ctx *EmitContext) {
	if resolved := ctx.ResolveRef(ref); resolved != nil && resolved.ID != "" {
		ctx.walker.setLocalVarType(varName, TypeRef(resolved.ID))
	}
}

// wireTypeRefOf names ref's JSON wire type, "" outside a typed walk.
func wireTypeRefOf(ref *reflection.RunType, ctx *EmitContext) string {
	resolved := ctx.ResolveRef(ref)
	if resolved == nil || resolved.ID == "" || ctx.walker == nil {
		return ""
	}
	if isBrandedPrimitive(resolved) {
		return TypeRef(resolved.ID)
	}
	// A plain compact decode reads an untyped wire, so it has no C_<id> to cast to.
	if ctx.wireForm() == wireCompact && ctx.walker.options.typedWire != 0 && !ctx.TypedInput() {
		return ""
	}
	return ctx.wireTypeRef(resolved.ID)
}

// wireIndexRead reads a wire value the for-in walk yielded. A value that may be `null` is cast to its wire type, as
// scriptc throws on a non-null assertion past a `null`.
func wireIndexRead(obj string, sig *reflection.RunType, ctx *EmitContext, keyVar string) string {
	if jsonKindsVisitor(sig.Child, ctx, ctx.wireForm())&jsonNull != 0 {
		if ref := wireTypeRefOf(sig.Child, ctx); ref != "" {
			return obj + "[" + indexKey(sig, ctx, keyVar) + "]" + ctx.walker.tsAnn(" as "+ref)
		}
	}
	return indexRead(obj, sig, ctx, keyVar)
}

// wireForm is the wire this walk reads or writes: compact for the compact families, keyed otherwise.
func (ctx *EmitContext) wireForm() wireForm {
	if ctx.walker == nil {
		return wireKeyed
	}
	return familyWireForm(ctx.walker.FamilyTag)
}

// wireTypeRef names typeID's wire type in this walk's wire form: W_<id> or C_<id>.
func (ctx *EmitContext) wireTypeRef(typeID string) string {
	if ctx.walker == nil {
		return WireTypeRef(typeID)
	}
	return familyWireTypeRef(ctx.walker.FamilyTag, typeID)
}

// asWire casts expr to ref's wire type in TS only; JS keeps expr byte for byte.
func asWire(ref *reflection.RunType, expr string, ctx *EmitContext) string {
	typeRef := wireTypeRefOf(ref, ctx)
	if typeRef == "" {
		return expr
	}
	return expr + ctx.walker.tsAnn(" as "+typeRef)
}

// isBrandedPrimitive is a collapsed `string & {brand}`: its wire form is the bare primitive, not its T_<id>.
func isBrandedPrimitive(rt *reflection.RunType) bool {
	return rt != nil && rt.ID != "" && len(rt.TypeMeta) > 0
}

func innerTypeAt(types []*reflection.RunType, index int) *reflection.RunType {
	if index < len(types) {
		return types[index]
	}
	return nil
}

var plainPath = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*|\[[^\[\]]*\])*$`)

// brandValue casts a branded primitive child's value to its T_<id> in TS, where it lands in a typed slot.
func brandValue(ref *reflection.RunType, value RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || ref == nil {
		return value
	}
	resolved := ctx.ResolveRef(ref)
	if !isBrandedPrimitive(resolved) {
		return value
	}
	cast := " as " + TypeRef(resolved.ID)
	if plainPath.MatchString(value.Src()) {
		return withEnd(value, ctx.walker.tsAnn(cast))
	}
	if ctx.walker.Typed {
		return wrapped(ctx.walker.tsAnn("("), value, ctx.walker.tsAnn(cast+")"), value.Type)
	}
	return value
}

// emitTypedWireLooseFallbackCode routes walker/stack Vλl to a temporary any local so child dep calls assign back to u.
func emitTypedWireLooseFallbackCode(v string, ctx *EmitContext, emit func(tmp string) RTCode) (wireRead, bool) {
	uVar := ctx.NextLocalVar("u")
	previous := ctx.currentAccessor
	ctx.currentAccessor = atText(uVar)
	rtCode := ctx.walker.looseFrame(uVar, func() RTCode { return emit(uVar) })
	ctx.currentAccessor = previous
	if rtCode.Type == CodeNS {
		return wireRead{}, false
	}
	if rtCode.IsEmpty() {
		return identityRead(v), true
	}
	var prologue codeBuilder
	prologue.text("let ", uVar, ctx.walker.tsAnn(": any"), " = ", v, ";")
	prologue.code(fullStopCode(rtCode))
	return wireRead{prologue: prologue.nodes.Done(), value: textExpr(uVar)}, true
}

func emitTypedWireRestoreFallback(v string, ctx *EmitContext, emit func(tmp string) RTCode) RTCode {
	read, ok := emitTypedWireLooseFallbackCode(v, ctx, emit)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if read.prologue == nil {
		return RTCode{Type: CodeS}
	}
	var block codeBuilder
	block.writeRead(read, "return ", nil, ";", ctx)
	return block.done(CodeRB)
}

func typedBigintRestore(ctx *EmitContext, v, cast string) RTCode {
	return around("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v)+"if (", bigintWireRegex(ctx),
		".test("+v+")) return BigInt("+v+")"+cast+";"+throwInvalidAt("bigint", v), CodeRB)
}

// typedWireRestoreVisitor emits non-mutating W_<id> -> T_<id> restore bodies so v stays statically typed.
func typedWireRestoreVisitor(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum, reflection.KindTemplateLiteral,
		reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindTupleMember:
		return RTCode{Type: CodeS}

	case reflection.KindUndefined, reflection.KindVoid:
		return textExpr("undefined")

	case reflection.KindBigInt:
		cast := ""
		if isBrandedPrimitive(rt) {
			cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
		}
		return typedBigintRestore(ctx, v, cast)

	case reflection.KindLiteral:
		switch literalFlavour(rt) {
		case litBigInt:
			cast := ""
			if rt.ID != "" && ctx != nil && ctx.walker != nil {
				cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
			}
			return typedBigintRestore(ctx, v, cast)
		case litSymbol:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectRestore(rt, ctx, v)

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return textBlock("if (typeof " + v + " === 'string') return " + info.Builtin + ".from(" + v + ");" + throwInvalidAt("string", v))
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return textBlock("if (typeof " + v + " === 'string') return new Date(" + v + ");" + throwInvalidAt("string", v))
		case reflection.SubKindUrl:
			return textBlock("if (typeof " + v + " === 'string') return new URL(" + v + ");" + throwInvalidAt("string", v))
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitTypedWireNativeIterableRestore(rt, ctx, v)
		case reflection.SubKindNone:
			return emitTypedWireClassObjectRestore(rt, ctx, v)
		}
		return RTCode{Type: CodeNS}

	case reflection.KindArray:
		return emitTypedWireArrayRestore(rt, ctx, v)

	case reflection.KindTuple:
		return emitTypedWireTupleRestore(rt, ctx, v)

	case reflection.KindUnion:
		if layout, ok := typedWireUnionLayout(rt, ctx); ok {
			return emitTypedWireUnionRestoreArms(rt, ctx, v, layout)
		}
		return emitTypedWireRestoreFallback(v, ctx, func(tmp string) RTCode {
			return emitUnionRestoreFromJsonCloneLayout(rt, ctx, tmp, wireUnionOf(rt, ctx, ctx.wireForm()))
		})

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func emitTypedWireClassObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if registration, ok := scriptcClassReg(rt, ctx); ok && registration.HasSerialize {
		return wrapped("return ", classDeserializeExpr(rt, textExpr(v)), ";", CodeRB)
	}
	if registryClassName(rt, ctx) == "" {
		return emitTypedWireObjectRestore(rt, ctx, v)
	}
	return emitTypedWireRestoreFallback(v, ctx, func(tmp string) RTCode {
		if ctx.wireForm() == wireCompact {
			return classRestoreCode(rt, ctx, codenode.Raw(tmp), emitObjectCompactFromJson(rt, ctx, codenode.Raw(tmp)))
		}
		return classRestoreCode(rt, ctx, codenode.Raw(tmp), emitObjectRestoreFromJsonClone(rt, ctx, tmp))
	})
}

func typedClassResultCode(rt *reflection.RunType, ctx *EmitContext, value RTCode) RTCode {
	if _, ok := scriptcClassReg(rt, ctx); ok {
		return classDeserializeExpr(rt, value)
	}
	return value
}

func emitTypedWireObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		return emitTypedCompactObjectRestore(rt, ctx, v)
	}
	reportIndexDrops(rt, ctx)
	signatures := liveIndexSignatures(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqEntries []RTCode
	var restore, optWrites codeBuilder
	restore.add("if (", restoreObjectGuard(ctx.accessorOf(v)), ") {")
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			value, ok := safeChildCode(slot.childRef, elVar, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			if isInheritedPropertyName(slot.name) {
				optWrites.add("if (", propertyIsEnumerableGuard(ctx.accessorOf(v), slot.name), ") ")
			}
			optWrites.writeRead(wireRead{value: value}, "{const "+elVar+" = "+accessor+";if ("+elVar+" !== undefined) {"+dst+" = ", slot.childRef, ";}}", ctx)
			continue
		}
		read := accessor
		if ctx.walker != nil && ctx.walker.mergedViews[v] {
			// A hoisted child fn takes the read as a param: a typed local gives it the prop's own wire type.
			read = ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, read, ctx)
			restore.text("const " + read + " = " + requiredReadAccessor(v, accessor, slot.childRef, ctx) + ";")
		}
		value, ok := safeChildCode(slot.childRef, read, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, value, ctx), "", CodeE))
	}
	restore.text("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {")
	restore.code(joinedCodes(reqEntries, ","))
	restore.text("}" + restoreShapeInitCast(rt, ctx, true) + ";")
	if len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), false)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}
	restore.code(optWrites.done(CodeS))
	restore.text("return ")
	restore.code(typedClassResultCode(rt, ctx, textExpr(rVar)))
	restore.text(";}" + throwInvalidAt("object", v))
	return restore.done(CodeRB)
}

func emitTypedWireArrayRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("el")
	elemCast := bindWireLocal(rt.Child, elemVar, ctx)
	value, ok := safeChildCode(rt.Child, elemVar, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if isIdentityOf(ctx, value, elemVar) {
		return RTCode{Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	idxVar := ctx.NextLocalVar("i")
	var restore codeBuilder
	restore.text("if (Array.isArray(" + v + ")) {" +
		"const " + arrVar + typedArrayTargetAnn(rt, ctx) + " = new Array(" + v + ".length);" +
		"for (let " + idxVar + " = 0; " + idxVar + " < " + v + ".length; " + idxVar + "++) {")
	if strings.Contains(value.Src(), elemVar) {
		restore.text("const " + elemVar + " = " + v + "[" + idxVar + "]" + elemCast + ";")
	}
	restore.writeRead(wireRead{value: value}, arrVar+"["+idxVar+"] = ", rt.Child, ";}", ctx)
	restore.text("return " + arrVar + ";}" + throwInvalidAt("array", v))
	return restore.done(CodeRB)
}

func emitTypedWireNativeIterableRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	indexVar := ctx.NextLocalVar("e")
	if isMap {
		entryVar := ctx.NextLocalVar("me")
		setWireLocalType(rt, entryVar, "%s[number]", ctx)
		key := identityExpr(entryVar + "[0]")
		value := identityExpr(entryVar + "[1]")
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			key, ok = safeChildCode(innerTypes[0], entryVar+"[0]", ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			value, ok = safeChildCode(innerTypes[1], entryVar+"[1]", ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		mapVar := ctx.NextLocalVar("m")
		var restore codeBuilder
		restore.text("if (Array.isArray(" + v + ")) {" +
			"const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();" +
			"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"const " + entryVar + " = " + v + "[" + indexVar + "]" + ctx.walker.tsAnn("!") + ";" +
			"if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) +
			"if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar))
		restore.writeRead(wireRead{value: key}, mapVar+".set(", innerTypeAt(innerTypes, 0), ",", ctx)
		restore.writeRead(wireRead{value: value}, "", innerTypeAt(innerTypes, 1), ");}", ctx)
		restore.text("return " + mapVar + ";}" + throwInvalidAt("array", v))
		return restore.done(CodeRB)
	}
	itemVar := ctx.NextLocalVar("el")
	itemCast := ""
	item := identityExpr(itemVar)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemCast = bindWireLocal(innerTypes[0], itemVar, ctx)
		var ok bool
		item, ok = safeChildCode(innerTypes[0], itemVar, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	// A branded item needs its T_<id> cast in TS, which `new Set(v)` has no slot for.
	if isIdentityOf(ctx, item, itemVar) && !isBrandedPrimitive(ctx.ResolveRef(innerTypeAt(innerTypes, 0))) {
		return textBlock("if (Array.isArray(" + v + ")) return new Set(" + v + ");" + throwInvalidAt("array", v))
	}
	setVar := ctx.NextLocalVar("s")
	var restore codeBuilder
	restore.text("if (Array.isArray(" + v + ")) {" +
		"const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();" +
		"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {")
	if strings.Contains(item.Src(), itemVar) {
		restore.text("const " + itemVar + " = " + v + "[" + indexVar + "]" + itemCast + ";")
	}
	restore.writeRead(wireRead{value: item}, setVar+".add(", innerTypeAt(innerTypes, 0), ");}", ctx)
	restore.text("return " + setVar + ";}" + throwInvalidAt("array", v))
	return restore.done(CodeRB)
}

// emitTypedWireParse emits non-mutating W_<id> -> T_<id> parseClone bodies so v stays statically typed.
func emitTypedWireParse(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt == nil {
		return RTCode{Type: CodeNS}
	}
	read, ok := emitTypedWireParseExpr(rt, ctx, ctx.Vλl)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if read.prologue == nil && isIdentityOf(ctx, read.value, ctx.Vλl) {
		return RTCode{Type: CodeS}
	}
	if read.prologue == nil {
		return read.value
	}
	value := read.value
	// A branded primitive's guarded wire value is still bare: name it T_<id> in TS only.
	if isBrandedPrimitive(rt) {
		value = withEnd(value, ctx.walker.tsAnn(" as "+TypeRef(rt.ID)))
	}
	var body codeBuilder
	body.node(read.prologue)
	body.text("return ")
	body.code(value)
	body.text(";")
	return body.done(CodeRB)
}

func compileTypedWireParseChild(ctx *EmitContext, child *reflection.RunType, accessor string) (wireRead, bool) {
	if child == nil {
		return identityRead(accessor), true
	}
	resolved := ctx.ResolveRef(child)
	if resolved == nil {
		return identityRead(accessor), true
	}
	if ctx.walker == nil {
		return emitTypedWireParseExpr(resolved, ctx, accessor)
	}
	var read wireRead
	ok, depend := true, false
	ctx.walker.inlineFrame(resolved, func() {
		if depend, _ = ctx.walker.shouldDependOnChild(resolved); !depend {
			read, ok = emitTypedWireParseExpr(resolved, ctx, accessor)
		}
	})
	if depend {
		read.value, ok = safeChildCode(child, accessor, ctx)
	}
	return read, ok
}

func emitTypedWireParseExpr(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	read, ok := typedWireParseVisitor(rt, ctx, v)
	if !ok {
		return wireRead{}, false
	}
	return applyTypedWireParsePostConstraints(rt, ctx, read)
}

func applyTypedWireParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, read wireRead) (wireRead, bool) {
	needsPost := rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
	if !needsPost {
		return read, true
	}
	var post codeBuilder
	post.node(read.prologue)
	target := read.value.Src()
	if !isSimpleIdentifier(target) {
		resVar := ctx.NextLocalVar("res")
		post.text("const ", resVar, " = ")
		post.code(read.value)
		post.text(";")
		target = resVar
		read.value = textExpr(resVar)
	}
	previous := ctx.currentAccessor
	ctx.currentAccessor = atText(target)
	if rt.FormatAnnotation != nil {
		if check := parseFormatCheck(rt, ctx, target); check != nil {
			post.text("if (!(")
			post.node(check)
			post.text(")) " + throwInvalidAt(rt.FormatAnnotation.Name, target))
		}
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
		for _, containsCheck := range rt.Contains {
			post.code(emitParseContainsCheck(ctx, rt, containsCheck))
		}
	}
	for _, patternProp := range rt.PatternProps {
		post.code(emitParsePatternPropCheck(ctx, patternProp))
	}
	for _, propNames := range rt.PropNames {
		post.code(emitParsePropNamesCheck(ctx, propNames))
	}
	ctx.currentAccessor = previous
	return wireRead{prologue: post.nodes.Done(), value: read.value}, true
}

func isSimpleIdentifier(expr string) bool {
	if expr == "" {
		return false
	}
	for i := 0; i < len(expr); i++ {
		if !isIdentPart(expr[i]) {
			return false
		}
	}
	return true
}

func typedWireParseVisitor(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return wireRead{}, false
		}
		return identityRead(v), true

	case reflection.KindString:
		return checkedRead("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v), v)

	case reflection.KindBoolean:
		return checkedRead("if (typeof "+v+" !== 'boolean') "+throwInvalidAt("boolean", v), v)

	case reflection.KindNull:
		return checkedRead("if ("+v+" !== null) "+throwInvalidAt("null", v), v)

	case reflection.KindUndefined, reflection.KindVoid:
		return wireRead{value: textExpr("undefined")}, true

	case reflection.KindNumber:
		return leafRead(emitNumberParse(ctx, v), v)

	case reflection.KindBigInt:
		check := around("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v)+"if (!", bigintWireRegex(ctx),
			".test("+v+")) "+throwInvalidAt("bigint", v), CodeS)
		return leafRead(check, "BigInt("+v+")")

	case reflection.KindLiteral:
		if literalFlavour(rt) == litBigInt {
			biVar := ctx.NextLocalVar("bi")
			lit := literalBigIntCheck(rt, biVar, v)
			check := around("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v)+"if (!", bigintWireRegex(ctx),
				".test("+v+")) "+throwInvalidAt("literal", v)+"const "+biVar+" = BigInt("+v+");"+lit, CodeS)
			return leafRead(check, biVar)
		}
		return leafRead(emitLiteralParse(rt, ctx, v), v)

	case reflection.KindEnum:
		return leafRead(emitEnumParse(rt, v), v)

	case reflection.KindTemplateLiteral:
		return leafRead(emitTemplateLiteralParse(rt, ctx, v), v)

	case reflection.KindObject:
		return leafRead(around("if (!", objectGuard(ctx.accessorOf(v), nil), ") "+throwInvalidAt("object", v), CodeS), v)

	case reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindIndexSignature, reflection.KindTupleMember:
		return identityRead(v), true

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectParse(rt, ctx, v)

	case reflection.KindClass:
		return emitTypedWireClassParse(rt, ctx, v)

	case reflection.KindArray:
		return emitTypedWireArrayParse(rt, ctx, v)

	case reflection.KindTuple:
		return emitTypedWireTupleParse(rt, ctx, v)

	case reflection.KindUnion:
		return emitTypedWireUnionParse(rt, ctx, v)

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return wireRead{}, false
	}
	panic("unreachable")
}

func emitTypedWireTupleParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	build, _, ok := emitTypedWireTupleBuildCode(rt, ctx, v, func(child *reflection.RunType, accessor string) (wireRead, bool) {
		return compileTypedWireParseChild(ctx, child, accessor)
	})
	if !ok {
		return wireRead{}, false
	}
	return wireRead{prologue: codenode.Wrap("if (!Array.isArray("+v+")) "+throwInvalidAt("array", v), build.prologue, ""), value: build.value}, true
}

// safeChildRead reads a typed restore child through safeChildCode, which needs no prologue.
func safeChildRead(ctx *EmitContext) func(*reflection.RunType, string) (wireRead, bool) {
	return func(child *reflection.RunType, accessor string) (wireRead, bool) {
		value, ok := safeChildCode(child, accessor, ctx)
		return wireRead{value: value}, ok
	}
}

func arrayRestoreBlock(v, expected string, build wireRead, ctx *EmitContext) RTCode {
	var restore codeBuilder
	restore.text("if (Array.isArray(" + v + ")) {")
	restore.writeRead(build, "return ", nil, ";}", ctx)
	restore.text(throwInvalidAt(expected, v))
	return restore.done(CodeRB)
}

func emitTypedWireTupleRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	build, changed, ok := emitTypedWireTupleBuildCode(rt, ctx, v, safeChildRead(ctx))
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if !changed {
		return RTCode{Type: CodeS}
	}
	return arrayRestoreBlock(v, "array", build, ctx)
}

// emitTypedWireTupleBuildCode builds a typed T_<id> tuple literal from the W_<id> slots; v is already known to be an array.
func emitTypedWireTupleBuildCode(rt *reflection.RunType, ctx *EmitContext, v string, child func(*reflection.RunType, string) (wireRead, bool)) (wireRead, bool, bool) {
	tuple := wireTupleOf(rt, ctx)
	slots := tuple.Slots
	restIndex := tuple.RestIndex
	fixed := tuple.Reshaped()
	changed := fixed
	count := strconv.Itoa(len(slots))
	var body codeBuilder
	switch {
	case fixed:
		body.throwTupleWireError(textNode(v+".length !== "+count), ctx)
	case restIndex >= 0:
		body.text("if (" + v + ".length < " + strconv.Itoa(len(slots)-1) + ") " + throwInvalidAt("tuple", v))
	case tuple.AllRequired() || len(slots) == 0:
		body.text("if (" + v + ".length !== " + count + ") " + throwInvalidAt("tuple", v))
	default:
		body.text("if (" + v + ".length > " + count + ") " + throwInvalidAt("tuple", v))
	}
	elems := make([]RTCode, 0, len(slots))
	for j, slot := range slots {
		member := slot.Member
		pos := tuple.Index(member, ctx.accessorOf(v)).Src()
		accessor := v + "[" + pos + "]"
		if member.Child == nil {
			elems = append(elems, identityExpr(accessor))
			continue
		}
		switch slot.Role {
		case slotRest:
			rest, arrVar, childChanged, ok := emitTypedWireTupleRest(member, ctx, v, pos, fixed, len(slots)-1-j, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(rest)
			elems = append(elems, textExpr("..."+arrVar))
			changed = changed || childChanged
		case slotOptional:
			optional, optVar, childChanged, ok := emitTypedWireTupleOptional(slot, ctx, v, pos, fixed, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(optional)
			elems = append(elems, textExpr(optVar))
			changed = changed || childChanged
		default:
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(member.Child, elVar, ctx)
			read, ok := child(member.Child, elVar)
			if !ok {
				return wireRead{}, false, false
			}
			if strings.Contains(read.prologue.Src()+read.value.Src(), elVar) {
				body.text("const " + elVar + " = " + accessor + ";")
			}
			body.node(read.prologue)
			elems = append(elems, brandValue(member.Child, read.value, ctx))
			changed = changed || read.prologue != nil || !isIdentityOf(ctx, read.value, elVar)
		}
	}
	tupVar := ctx.NextLocalVar("t")
	literal := wrapped("[", joinedCodes(elems, ","), "]", CodeE)
	if tuple.HasOptional() {
		// A plain-wire short tuple stays short: absent trailing optionals stay absent.
		if !fixed && restIndex < 0 {
			literal = withEnd(literal, ".slice(0, "+v+".length)")
		}
	}
	switch {
	case ctx.Profile().UntypedOptionalRestTuples() && (tuple.HasOptional() || restIndex >= 0) && ctx.walker != nil && ctx.walker.useLooseInner():
		// optional-rest-tuple-value: no value of an optional or rest tuple type, so a loose walk keeps it untyped, even nested.
		body.text("const " + tupVar + ctx.walker.tsAnn(": any") + " = ")
	case tuple.HasOptional():
		// exactOptionalPropertyTypes refuses an explicit undefined in an optional slot, so the literal is cast instead.
		body.text("const " + tupVar + " = ")
		literal = asTypeOfCode(rt, literal, ctx)
	default:
		body.text("const " + tupVar + typedTargetAnn(rt, ctx) + " = ")
	}
	body.code(literal)
	body.text(";")
	return wireRead{prologue: body.nodes.Done(), value: textExpr(tupVar)}, changed, true
}

// emitTypedWireTupleOptional: the absent marker (fixed wire) or a missing or null item (plain wire) reads as undefined.
func emitTypedWireTupleOptional(slot wireTupleSlot, ctx *EmitContext, v, pos string, fixed bool, child func(*reflection.RunType, string) (wireRead, bool)) (*codenode.Node, string, bool, bool) {
	member := slot.Member
	rawVar := ctx.NextLocalVar("el")
	elVar := ctx.NextLocalVar("el")
	elCast := bindWireLocal(member.Child, elVar, ctx)
	read, ok := child(member.Child, elVar)
	if !ok {
		return nil, "", false, false
	}
	optVar := ctx.NextLocalVar("o")
	optAnn := ""
	if resolved := ctx.ResolveRef(member.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
		optAnn = ctx.walker.tsAnn(": " + TypeRef(resolved.ID) + " | undefined")
	}
	present := rawVar + " !== " + slot.Absent
	if !fixed {
		present = pos + " < " + v + ".length && " + rawVar + " !== null"
	}
	var body codeBuilder
	body.text("const " + rawVar + " = " + v + "[" + pos + "];")
	body.text("let " + optVar + optAnn + " = undefined;")
	body.text("if (" + present + ") {")
	if strings.Contains(read.prologue.Src()+read.value.Src(), elVar) {
		body.text("const " + elVar + " = " + rawVar + elCast + ";")
	}
	body.writeRead(read, optVar+" = ", member.Child, ";}", ctx)
	return body.nodes.Done(), optVar, read.prologue != nil || !isIdentityOf(ctx, read.value, elVar), true
}

// emitTypedWireTupleRest: the fixed wire nests rest items in its last slot; the plain wire inlines them.
func emitTypedWireTupleRest(member *reflection.RunType, ctx *EmitContext, v, pos string, fixed bool, trailing int, child func(*reflection.RunType, string) (wireRead, bool)) (*codenode.Node, string, bool, bool) {
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elCast := bindWireLocal(member.Child, elVar, ctx)
	read, ok := child(member.Child, elVar)
	if !ok {
		return nil, "", false, false
	}
	arrVar := ctx.NextLocalVar("a")
	arrAnn := ""
	if resolved := ctx.ResolveRef(member.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
		arrAnn = ctx.walker.tsAnn(": " + TypeRef(resolved.ID) + "[]")
	}
	var body codeBuilder
	src, start, end := v, pos, v+".length"
	if trailing > 0 {
		end += " - " + strconv.Itoa(trailing)
	}
	if fixed {
		src = ctx.NextLocalVar("rest")
		body.text("const " + src + " = " + v + "[" + pos + "];")
		body.throwTupleWireError(textNode("!Array.isArray("+src+")"), ctx)
		start, end = "0", src+".length"
	}
	body.text("const " + arrVar + arrAnn + " = [];")
	body.text("for (let " + iVar + " = " + start + "; " + iVar + " < " + end + "; " + iVar + "++) {")
	if strings.Contains(read.prologue.Src()+read.value.Src(), elVar) {
		body.text("const " + elVar + " = " + src + "[" + iVar + "]" + elCast + ";")
	}
	body.writeRead(read, arrVar+".push(", member.Child, ");}", ctx)
	return body.nodes.Done(), arrVar, read.prologue != nil || !isIdentityOf(ctx, read.value, elVar), true
}

func typedWireScalarGuard(member *reflection.RunType, v string) (string, bool) {
	if member == nil || member.FormatAnnotation != nil {
		return "", false
	}
	switch member.Kind {
	case reflection.KindNull:
		return v + " === null", true
	case reflection.KindString:
		return "typeof " + v + " === 'string'", true
	case reflection.KindNumber:
		return "typeof " + v + " === 'number' && Number.isFinite(" + v + ")", true
	case reflection.KindBoolean:
		return "typeof " + v + " === 'boolean'", true
	case reflection.KindLiteral:
		if literalFlavour(member) != litPrimitive {
			return "", false
		}
		switch lit := member.Literal.(type) {
		case string:
			return v + " === " + jsquote.Single(lit), true
		case float64:
			return v + " === " + strconv.FormatFloat(lit, 'g', -1, 64), true
		case int:
			return v + " === " + strconv.Itoa(lit), true
		case int64:
			return v + " === " + strconv.FormatInt(lit, 10), true
		case bool:
			if lit {
				return v + " === true", true
			}
			return v + " === false", true
		}
		return "", false
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return "", false
	}
	panic("unreachable")
}

func emitTypedWireUnionParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	guards := make([]string, 0, len(rt.Children))
	// Only a union whose JSON is its value: a member written another way (or as `[index, value]`) needs its decoder.
	allScalar := len(rt.Children) > 0 && wireUnionOf(rt, ctx, ctx.wireForm()).RoundTripsRaw
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		guard, ok := typedWireScalarGuard(member, v)
		if !ok {
			allScalar = false
			break
		}
		guards = append(guards, guard)
	}
	if allScalar {
		label := ctx.NextLocalVar("u")
		var body strings.Builder
		body.WriteString(label + ": {")
		for _, guard := range guards {
			body.WriteString("if (" + guard + ") break " + label + ";")
		}
		body.WriteString(throwInvalidAt("union", v) + "}")
		return checkedRead(body.String(), v)
	}
	if layout, ok := typedWireUnionLayout(rt, ctx); ok {
		return emitTypedWireUnionParseArms(rt, ctx, v, layout)
	}
	return emitTypedWireLooseFallbackCode(v, ctx, func(tmp string) RTCode {
		return emitUnionParse(rt, ctx, tmp, ctx.typedParseStrategy())
	})
}

// typedParseStrategy is the plain parse a typed-input parse falls back to: the one over its own wire.
func (ctx *EmitContext) typedParseStrategy() parseStrategy {
	if ctx.wireForm() == wireCompact {
		return parseStrategyCompact
	}
	return parseStrategyClone
}

// wireVar names the wire string the error reports, since biVar holds the converted bigint.
func literalBigIntCheck(rt *reflection.RunType, biVar, wireVar string) string {
	decimal, ok := rt.Literal.(string)
	if !ok || !IsDecimalInteger(decimal) {
		return ""
	}
	return "if (" + biVar + " !== " + decimal + "n) " + throwInvalidAt("literal", wireVar)
}

func emitTypedWireClassParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return checkedRead("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v), info.Builtin+".from("+v+")")
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		arg := v
		if ctx.Profile().CastsDateConstructorArg() {
			// date-from-narrowed-union: a compact slot's `string | 0` narrowed to string still builds a dynamic Date.
			arg += ctx.walker.tsAnn(" as string")
		}
		return checkedRead("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v)+
			"const "+dVar+" = new Date("+arg+");"+
			"if (Number.isNaN("+dVar+".getTime())) "+throwInvalidAt("date", v), dVar)
	case reflection.SubKindUrl:
		return checkedRead("if (typeof "+v+" !== 'string') "+throwInvalidAt("string", v), "new URL("+v+")")
	case reflection.SubKindSet:
		return emitTypedWireSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitTypedWireMapParse(rt, ctx, v)
	case reflection.SubKindNone:
		registration, registered := scriptcClassReg(rt, ctx)
		if registered && !registration.HasSerialize {
			read, ok := emitTypedWireObjectParse(rt, ctx, v)
			if !ok {
				return wireRead{}, false
			}
			read.value = typedClassResultCode(rt, ctx, read.value)
			return read, true
		}
		if registered {
			// The handler builds the instance from its own wire form; the validator then checks it, as off-typed.
			instVar := ctx.NextLocalVar("c")
			validateOp := "validate"
			if ctx.ChecksUnknownKeys() {
				validateOp = "validateStrict"
			}
			var check codeBuilder
			check.text("const ", instVar, " = ")
			check.code(classDeserializeExpr(rt, textExpr(v)))
			check.text(";if (!(")
			check.node(ctx.registerRTLookup(ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID))
			check.text("?.fn(", instVar, ") ?? true)) ", throwInvalidAt("object", v))
			return wireRead{prologue: check.done(CodeS).Node, value: textExpr(instVar)}, true
		}
		if registryClassName(rt, ctx) != "" {
			return emitTypedWireLooseFallbackCode(v, ctx, func(tmp string) RTCode {
				return wrapParseWithClassSerializer(rt, ctx, tmp, emitObjectParse(rt, ctx, tmp, ctx.typedParseStrategy(), compileParseChild))
			})
		}
		return emitTypedWireObjectParse(rt, ctx, v)
	default:
		return wireRead{}, false
	}
}

func emitTypedWireObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	if isCallableValue(rt, ctx) {
		return wireRead{}, false
	}
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		return emitTypedCompactObjectParse(rt, ctx, v)
	}
	reportIndexDrops(rt, ctx)
	signatures := liveIndexSignatures(rt, ctx)
	hasRealIndexSig := false
	for _, sig := range signatures {
		if !isSyntheticPatternPropSig(sig) {
			hasRealIndexSig = true
			break
		}
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	hasContributingChild := hasRealIndexSig
	allOptional := !hasRealIndexSig
	hasArrayProofRequiredProp := false
	for _, slot := range slots {
		if slot.optional && isNoopForParse(slot.childRef, ctx) {
			continue
		}
		hasContributingChild = true
		if !slot.optional {
			allOptional = false
			if !arrayCarriesName(slot.name) {
				hasArrayProofRequiredProp = true
			}
		}
	}

	rVar := ctx.NextLocalVar("r")
	var body codeBuilder
	guard := unknownKeysObjectGuard(ctx.accessorOf(v))
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard = codenode.Wrap("", guard, " && Object.prototype.toString.call("+v+") === '[object Object]'")
	}
	body.add("if (!(", guard, ")) "+throwInvalidAt("object", v))

	var optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			read, ok := compileTypedWireParseChild(ctx, slot.childRef, elVar)
			if !ok {
				return wireRead{}, false
			}
			if isInheritedPropertyName(slot.name) {
				optWrites.add("if (", propertyIsEnumerableGuard(ctx.accessorOf(v), slot.name), ") {const "+elVar+" = "+accessor+";if ("+elVar+" !== undefined) {")
			} else {
				optWrites.text("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {")
			}
			optWrites.writeRead(read, dst+" = ", slot.childRef, ";}}", ctx)
			continue
		}
		readAccessor := requiredReadAccessor(v, accessor, slot.childRef, ctx)
		read, ok := compileTypedWireParseChild(ctx, slot.childRef, readAccessor)
		if !ok {
			return wireRead{}, false
		}
		if read.prologue == nil && isIdentityOf(ctx, read.value, readAccessor) {
			read.value = expr(requiredAnyRead(slot.name, ctx.accessorOf(v), codenode.Raw(readAccessor)))
		}
		body.node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, read.value, ctx), "", CodeE))
	}

	body.text("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {")
	body.code(joinedCodes(reqEntries, ","))
	body.text("}" + restoreShapeInitCast(rt, ctx, true) + ";")
	if len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), true)
		if !ok {
			return wireRead{}, false
		}
		body.code(loop)
	}
	body.code(optWrites.done(CodeS))

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		previous := ctx.currentAccessor
		ctx.currentAccessor = atText(v)
		body.code(around("if (!(", strictWireKeyAssertion(rt, ctx), ")) "+throwInvalidAt("never", v), CodeS))
		ctx.currentAccessor = previous
	}
	return wireRead{prologue: body.nodes.Done(), value: textExpr(rVar)}, true
}

func emitTypedWireArrayParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	if rt.Child == nil {
		return wireRead{}, false
	}
	arrVar := ctx.NextLocalVar("a")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elemCast := bindWireLocal(rt.Child, elVar, ctx)
	read, ok := compileTypedWireParseChild(ctx, rt.Child, elVar)
	if !ok {
		return wireRead{}, false
	}
	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.text("const " + arrVar + typedArrayTargetAnn(rt, ctx) + " = new Array(" + v + ".length);")
	body.text("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if read.prologue == nil && isIdentityOf(ctx, read.value, elVar) {
		body.text(arrVar + "[" + iVar + "] = " + v + "[" + iVar + "]" + elemCast + ";}")
	} else {
		if strings.Contains(read.prologue.Src()+read.value.Src(), elVar) {
			body.text("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
		}
		body.writeRead(read, arrVar+"["+iVar+"] = ", rt.Child, ";}", ctx)
	}
	return wireRead{prologue: body.nodes.Done(), value: textExpr(arrVar)}, true
}

func emitTypedWireSetParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	setVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elemCast := ""
	read := identityRead(elVar)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		elemCast = bindWireLocal(innerTypes[0], elVar, ctx)
		var ok bool
		read, ok = compileTypedWireParseChild(ctx, innerTypes[0], elVar)
		if !ok {
			return wireRead{}, false
		}
	}
	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.text("const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();")
	body.text("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if strings.Contains(read.prologue.Src()+read.value.Src(), elVar) {
		body.text("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
	}
	body.writeRead(read, setVar+".add(", innerTypeAt(innerTypes, 0), ");}", ctx)
	return wireRead{prologue: body.nodes.Done(), value: textExpr(setVar)}, true
}

func emitTypedWireMapParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	mapVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("me")
	keyVar := ctx.NextLocalVar("mk")
	valVar := ctx.NextLocalVar("mv")
	setWireLocalType(rt, entryVar, "%s[number]", ctx)
	setWireLocalType(rt, keyVar, "%s[number][0]", ctx)
	setWireLocalType(rt, valVar, "%s[number][1]", ctx)
	key := identityRead(keyVar)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		key, ok = compileTypedWireParseChild(ctx, innerTypes[0], keyVar)
		if !ok {
			return wireRead{}, false
		}
	}
	val := identityRead(valVar)
	if len(innerTypes) > 1 && innerTypes[1] != nil {
		var ok bool
		val, ok = compileTypedWireParseChild(ctx, innerTypes[1], valVar)
		if !ok {
			return wireRead{}, false
		}
	}
	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.text("const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();")
	body.text("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.text("const " + entryVar + " = " + v + "[" + iVar + "]" + ctx.walker.tsAnn("!") + ";")
	body.text("if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) + "if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar))
	if strings.Contains(key.prologue.Src()+key.value.Src(), keyVar) {
		body.text("const " + keyVar + " = " + entryVar + "[0];")
	}
	body.node(key.prologue)
	if strings.Contains(val.prologue.Src()+val.value.Src(), valVar) {
		body.text("const " + valVar + " = " + entryVar + "[1];")
	}
	body.node(val.prologue)
	body.text(mapVar + ".set(")
	body.code(brandValue(innerTypeAt(innerTypes, 0), key.value, ctx))
	body.text(",")
	body.code(brandValue(innerTypeAt(innerTypes, 1), val.value, ctx))
	body.text(");}")
	return wireRead{prologue: body.nodes.Done(), value: textExpr(mapVar)}, true
}

// asTypeOfCode casts a whole value expr to rt's T_<id> in TS only, with no parens: JS keeps expr byte for byte.
func asTypeOfCode(rt *reflection.RunType, expr RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || rt == nil || rt.ID == "" {
		return expr
	}
	return withEnd(expr, ctx.walker.tsAnn(" as "+TypeRef(rt.ID)))
}

func castTS(target *reflection.RunType, suffix string, value *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	if ctx.walker == nil || target == nil || target.ID == "" {
		return value
	}
	return value.View(ctx.walker.tsAnn("("), ctx.walker.tsAnn(" as "+TypeRef(target.ID)+suffix+")"))
}

// emitTypedWireIndexLoopCode mirrors emitIndexSigRebuildLoop and emitIndexSigParseLoop.
// A wire key named after the prototype is refused, a declared key skipped.
func emitTypedWireIndexLoopCode(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string, parse bool) (RTCode, bool) {
	type arm struct {
		guard           *codenode.Node
		key             string
		code            RTCode
		noop, synthetic bool
	}
	var guarded, catchAll, synthetic []arm
	for _, sig := range signatures {
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(sig.Child, elVar, ctx)
		var read wireRead
		var ok bool
		if parse {
			read, ok = compileTypedWireParseChild(ctx, sig.Child, elVar)
		} else {
			read.value, ok = safeChildCode(sig.Child, elVar, ctx)
		}
		if !ok {
			return RTCode{}, false
		}
		key := indexKey(sig, ctx, keyVar)
		var write codeBuilder
		write.writeRead(read, rVar+"["+key+"] = ", sig.Child, ";", ctx)
		code := write.done(CodeS)
		if strings.Contains(code.Src(), elVar) {
			code = wrapped("const "+elVar+" = "+wireIndexRead(v, sig, ctx, keyVar)+";", code, "", CodeS)
		}
		item := arm{guard: indexSignatureKeyGuard(sig, ctx, codenode.Raw(keyVar)), key: key, code: code, noop: read.prologue == nil && isIdentityOf(ctx, read.value, elVar)}
		switch {
		case parse && isSyntheticPatternPropSig(sig):
			item.synthetic = true
			synthetic = append(synthetic, item)
		case item.guard == nil:
			catchAll = append(catchAll, item)
		default:
			guarded = append(guarded, item)
		}
	}
	var body codeBuilder
	writeGuarded := func(items []arm) {
		for _, item := range items {
			body.ifNode(item.guard)
			body.text("{")
			body.code(item.code)
			body.text(" continue;}")
		}
	}
	body.text("for (const " + keyVar + " in " + v + ") {")
	body.node(unsafeKeyThrow(codenode.Raw(keyVar)))
	body.text(skipCode)
	switch {
	case len(catchAll) > 0:
		writeGuarded(guarded)
		if catchAll[0].noop {
			writeGuarded(synthetic)
		}
		body.code(catchAll[0].code)
	case len(guarded) > 0 && (parse || ctx.Profile().DataOnlyValues()):
		// A data-only record has no slot for the key, and dropping it would hide it from validation.
		writeGuarded(guarded)
		body.text(throwInvalidAt("never", v))
	default:
		writeGuarded(guarded)
		writeGuarded(synthetic)
		body.text(rawKeyCopy(rVar, v, keyVar, ctx))
	}
	body.text("}")
	return body.done(CodeS), true
}
