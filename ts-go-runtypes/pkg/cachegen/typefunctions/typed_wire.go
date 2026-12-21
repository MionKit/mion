package typefunctions

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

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
func brandValue(ref *reflection.RunType, expr string, ctx *EmitContext) string {
	if ctx.walker == nil || ref == nil {
		return expr
	}
	resolved := ctx.ResolveRef(ref)
	if !isBrandedPrimitive(resolved) {
		return expr
	}
	cast := " as " + TypeRef(resolved.ID)
	if plainPath.MatchString(expr) {
		return expr + ctx.walker.tsAnn(cast)
	}
	return ctx.walker.tsAnn("(") + expr + ctx.walker.tsAnn(cast+")")
}

// emitTypedWireLooseFallback routes walker/stack Vλl to a temporary any local so child dep calls assign back to u.
func emitTypedWireLooseFallback(v string, ctx *EmitContext, emit func(tmp string) RTCode) (string, string, bool) {
	uVar := ctx.NextLocalVar("u")
	prevCtx := ctx.Vλl
	ctx.Vλl = uVar
	rtCode := ctx.walker.looseFrame(uVar, func() RTCode { return emit(uVar) })
	ctx.Vλl = prevCtx
	if rtCode.Type == CodeNS {
		return "", "", false
	}
	code := strings.TrimSpace(rtCode.Code)
	if code == "" {
		return "", v, true
	}
	return "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + addFullStop(code), uVar, true
}

func emitTypedWireRestoreFallback(v string, ctx *EmitContext, emit func(tmp string) RTCode) RTCode {
	prologue, expr, ok := emitTypedWireLooseFallback(v, ctx, emit)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if prologue == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: prologue + "return " + expr + ";", Type: CodeRB}
}

// typedWireRestoreVisitor emits non-mutating W_<id> -> T_<id> restore bodies so v stays statically typed.
func typedWireRestoreVisitor(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum, reflection.KindTemplateLiteral,
		reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindTupleMember:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindUndefined, reflection.KindVoid:
		return RTCode{Code: "undefined", Type: CodeE}

	case reflection.KindBigInt:
		re := bigintWireRegexVar(ctx)
		cast := ""
		if isBrandedPrimitive(rt) {
			cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
		}
		return RTCode{Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) + "if (" + re + ".test(" + v + ")) return BigInt(" + v + ")" + cast + ";" + throwInvalidAt("bigint", v), Type: CodeRB}

	case reflection.KindLiteral:
		switch literalFlavour(rt) {
		case litBigInt:
			re := bigintWireRegexVar(ctx)
			cast := ""
			if rt.ID != "" && ctx != nil && ctx.walker != nil {
				cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
			}
			return RTCode{Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) + "if (" + re + ".test(" + v + ")) return BigInt(" + v + ")" + cast + ";" + throwInvalidAt("bigint", v), Type: CodeRB}
		case litSymbol:
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectRestore(rt, ctx, v)

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return RTCode{Code: "if (typeof " + v + " === 'string') return " + info.Builtin + ".from(" + v + ");" + throwInvalidAt("string", v), Type: CodeRB}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Code: "if (typeof " + v + " === 'string') return new Date(" + v + ");" + throwInvalidAt("string", v), Type: CodeRB}
		case reflection.SubKindUrl:
			return RTCode{Code: "if (typeof " + v + " === 'string') return new URL(" + v + ");" + throwInvalidAt("string", v), Type: CodeRB}
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitTypedWireNativeIterableRestore(rt, ctx, v)
		case reflection.SubKindNone:
			return emitTypedWireClassObjectRestore(rt, ctx, v)
		}
		return RTCode{Code: "", Type: CodeNS}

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
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

func emitTypedWireClassObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if registration, ok := scriptcClassReg(rt, ctx); ok && registration.HasSerialize {
		return RTCode{Code: "return " + classDeserializeExpr(rt, v) + ";", Type: CodeRB}
	}
	if registryClassName(rt, ctx) == "" {
		return emitTypedWireObjectRestore(rt, ctx, v)
	}
	return emitTypedWireRestoreFallback(v, ctx, func(tmp string) RTCode {
		if ctx.wireForm() == wireCompact {
			return wrapRestoreWithClassSerializer(rt, ctx, tmp, emitObjectCompactFromJson(rt, ctx, tmp))
		}
		return wrapRestoreWithClassSerializer(rt, ctx, tmp, emitObjectRestoreFromJsonClone(rt, ctx, tmp))
	})
}

func typedClassResult(rt *reflection.RunType, ctx *EmitContext, rVar string) string {
	if _, ok := scriptcClassReg(rt, ctx); ok {
		return classDeserializeExpr(rt, rVar)
	}
	return rVar
}

func emitTypedWireObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		return emitTypedCompactObjectRestore(rt, ctx, v)
	}
	reportIndexDrops(rt, ctx)
	signatures := liveIndexSignatures(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqEntries []string
	var optWrites, reqBinds strings.Builder
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			expr, ok := safeChildExpr(slot.childRef, elVar, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			if isInheritedPropertyName(slot.name) {
				optWrites.WriteString("if (" + propertyIsEnumerableGuard(v, slot.name) + ") {const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + dst + " = " + brandValue(slot.childRef, expr, ctx) + ";}}")
			} else {
				optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + dst + " = " + brandValue(slot.childRef, expr, ctx) + ";}}")
			}
			continue
		}
		read := accessor
		if ctx.walker != nil && ctx.walker.mergedViews[v] {
			// A hoisted child fn takes the read as a param: a typed local gives it the prop's own wire type.
			read = ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, read, ctx)
			reqBinds.WriteString("const " + read + " = " + requiredReadAccessor(v, accessor, slot.childRef, ctx) + ";")
		}
		expr, ok := safeChildExpr(slot.childRef, read, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, expr, ctx))
	}
	var body strings.Builder
	body.WriteString("if (" + restoreObjectGuard(v) + ") {")
	body.WriteString(reqBinds.String())
	body.WriteString("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreShapeInitCast(rt, ctx, true) + ";")
	if len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitTypedWireIndexLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), false)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString(loop)
	}
	body.WriteString(optWrites.String())
	body.WriteString("return " + typedClassResult(rt, ctx, rVar) + ";}")
	body.WriteString(throwInvalidAt("object", v))
	return RTCode{Code: body.String(), Type: CodeRB}
}

func emitTypedWireArrayRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("el")
	elemCast := bindWireLocal(rt.Child, elemVar, ctx)
	expr, ok := safeChildExpr(rt.Child, elemVar, ctx)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if expr == elemVar {
		return RTCode{Code: "", Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	idxVar := ctx.NextLocalVar("i")
	bindElem := ""
	if strings.Contains(expr, elemVar) {
		bindElem = "const " + elemVar + " = " + v + "[" + idxVar + "]" + elemCast + ";"
	}
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + arrVar + typedArrayTargetAnn(rt, ctx) + " = new Array(" + v + ".length);" +
		"for (let " + idxVar + " = 0; " + idxVar + " < " + v + ".length; " + idxVar + "++) {" +
		bindElem + arrVar + "[" + idxVar + "] = " + brandValue(rt.Child, expr, ctx) + ";}" +
		"return " + arrVar + ";}" +
		throwInvalidAt("array", v)
	return RTCode{Code: body, Type: CodeRB}
}

func emitTypedWireNativeIterableRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	indexVar := ctx.NextLocalVar("e")
	if isMap {
		entryVar := ctx.NextLocalVar("me")
		setWireLocalType(rt, entryVar, "%s[number]", ctx)
		keyExpr := entryVar + "[0]"
		valExpr := entryVar + "[1]"
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			keyExpr, ok = safeChildExpr(innerTypes[0], keyExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			valExpr, ok = safeChildExpr(innerTypes[1], valExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		mapVar := ctx.NextLocalVar("m")
		body := "if (Array.isArray(" + v + ")) {" +
			"const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();" +
			"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"const " + entryVar + " = " + v + "[" + indexVar + "]" + ctx.walker.tsAnn("!") + ";" +
			"if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) +
			"if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar) +
			mapVar + ".set(" + brandValue(innerTypeAt(innerTypes, 0), keyExpr, ctx) + "," + brandValue(innerTypeAt(innerTypes, 1), valExpr, ctx) + ");}" +
			"return " + mapVar + ";}" +
			throwInvalidAt("array", v)
		return RTCode{Code: body, Type: CodeRB}
	}
	itemVar := ctx.NextLocalVar("el")
	itemCast := ""
	itemExpr := itemVar
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemCast = bindWireLocal(innerTypes[0], itemVar, ctx)
		var ok bool
		itemExpr, ok = safeChildExpr(innerTypes[0], itemVar, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	// A branded item needs its T_<id> cast in TS, which `new Set(v)` has no slot for.
	if itemExpr == itemVar && !isBrandedPrimitive(ctx.ResolveRef(innerTypeAt(innerTypes, 0))) {
		return RTCode{Code: "if (Array.isArray(" + v + ")) return new Set(" + v + ");" + throwInvalidAt("array", v), Type: CodeRB}
	}
	setVar := ctx.NextLocalVar("s")
	bindItem := ""
	if strings.Contains(itemExpr, itemVar) {
		bindItem = "const " + itemVar + " = " + v + "[" + indexVar + "]" + itemCast + ";"
	}
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();" +
		"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
		bindItem + setVar + ".add(" + brandValue(innerTypeAt(innerTypes, 0), itemExpr, ctx) + ");}" +
		"return " + setVar + ";}" +
		throwInvalidAt("array", v)
	return RTCode{Code: body, Type: CodeRB}
}

// emitTypedWireParse emits non-mutating W_<id> -> T_<id> parseClone bodies so v stays statically typed.
func emitTypedWireParse(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	prologue, expr, ok := emitTypedWireParseExpr(rt, ctx, ctx.Vλl)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if prologue == "" && expr == ctx.Vλl {
		return RTCode{Code: "", Type: CodeS}
	}
	if prologue == "" {
		return RTCode{Code: expr, Type: CodeE}
	}
	// A branded primitive's guarded wire value is still bare: name it T_<id> in TS only.
	if isBrandedPrimitive(rt) {
		expr += ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
	}
	return RTCode{Code: prologue + "return " + expr + ";", Type: CodeRB}
}

func compileTypedWireParseChild(ctx *EmitContext, child *reflection.RunType, accessor string) (string, string, bool) {
	if child == nil {
		return "", accessor, true
	}
	resolved := ctx.ResolveRef(child)
	if resolved == nil {
		return "", accessor, true
	}
	if ctx.walker == nil {
		return emitTypedWireParseExpr(resolved, ctx, accessor)
	}
	var prologue, expr string
	ok, depend := true, false
	ctx.walker.inlineFrame(resolved, func() {
		if depend, _ = ctx.walker.shouldDependOnChild(resolved); !depend {
			prologue, expr, ok = emitTypedWireParseExpr(resolved, ctx, accessor)
		}
	})
	if depend {
		expr, ok = safeChildExpr(child, accessor, ctx)
	}
	return prologue, expr, ok
}

func emitTypedWireParseExpr(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	prologue, expr, ok := typedWireParseVisitor(rt, ctx, v)
	if !ok {
		return "", "", false
	}
	return applyTypedWireParsePostConstraints(rt, ctx, prologue, expr)
}

func applyTypedWireParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, prologue, expr string) (string, string, bool) {
	needsPost := rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
	if !needsPost {
		return prologue, expr, true
	}
	target := expr
	var post strings.Builder
	post.WriteString(prologue)
	if !isSimpleIdentifier(target) {
		resVar := ctx.NextLocalVar("res")
		post.WriteString("const " + resVar + " = " + target + ";")
		target = resVar
	}
	prev := ctx.Vλl
	ctx.Vλl = target
	if rt.FormatAnnotation != nil {
		if valCheck := emitFormatValidateCheck(rt, ctx, target); valCheck != "" {
			post.WriteString("if (!(" + valCheck + ")) " + throwInvalidAt(rt.FormatAnnotation.Name, target))
		}
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
		for _, containsCheck := range rt.Contains {
			post.WriteString(emitParseContainsCheck(ctx, rt, containsCheck))
		}
	}
	if len(rt.PatternProps) > 0 {
		for _, patternProp := range rt.PatternProps {
			if check := emitParsePatternPropCheck(ctx, patternProp); check != "" {
				post.WriteString(check)
			}
		}
	}
	if len(rt.PropNames) > 0 {
		for _, propNames := range rt.PropNames {
			if check := emitParsePropNamesCheck(ctx, propNames); check != "" {
				post.WriteString(check)
			}
		}
	}
	ctx.Vλl = prev
	return post.String(), target, true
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

func typedWireParseVisitor(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return "", "", false
		}
		return "", v, true

	case reflection.KindString:
		return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v), v, true

	case reflection.KindBoolean:
		return "if (typeof " + v + " !== 'boolean') " + throwInvalidAt("boolean", v), v, true

	case reflection.KindNull:
		return "if (" + v + " !== null) " + throwInvalidAt("null", v), v, true

	case reflection.KindUndefined, reflection.KindVoid:
		return "", "undefined", true

	case reflection.KindNumber:
		return emitNumberParse(ctx, v).Code, v, true

	case reflection.KindBigInt:
		re := bigintWireRegexVar(ctx)
		return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("bigint", v), "BigInt(" + v + ")", true

	case reflection.KindLiteral:
		if literalFlavour(rt) == litBigInt {
			re := bigintWireRegexVar(ctx)
			biVar := ctx.NextLocalVar("bi")
			lit := literalBigIntCheck(rt, biVar, v)
			return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
				"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("literal", v) +
				"const " + biVar + " = BigInt(" + v + ");" + lit, biVar, true
		}
		code := emitLiteralParse(rt, ctx, v)
		if code.Type == CodeNS {
			return "", "", false
		}
		return code.Code, v, true

	case reflection.KindEnum:
		code := emitEnumParse(rt, v)
		if code.Type == CodeNS {
			return "", "", false
		}
		return code.Code, v, true

	case reflection.KindTemplateLiteral:
		code := emitTemplateLiteralParse(rt, ctx, v)
		if code.Type == CodeNS {
			return "", "", false
		}
		return code.Code, v, true

	case reflection.KindObject:
		return "if (!" + objectGuard(v, "") + ") " + throwInvalidAt("object", v), v, true

	case reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindIndexSignature, reflection.KindTupleMember:
		return "", v, true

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
		return "", "", false
	}
	panic("unreachable")
}

func emitTypedWireTupleParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	prologue, tupVar, _, ok := emitTypedWireTupleBuild(rt, ctx, v, func(child *reflection.RunType, accessor string) (string, string, bool) {
		return compileTypedWireParseChild(ctx, child, accessor)
	})
	if !ok {
		return "", "", false
	}
	return "if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v) + prologue, tupVar, true
}

func emitTypedWireTupleRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	prologue, tupVar, changed, ok := emitTypedWireTupleBuild(rt, ctx, v, func(child *reflection.RunType, accessor string) (string, string, bool) {
		expr, ok := safeChildExpr(child, accessor, ctx)
		return "", expr, ok
	})
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if !changed {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: "if (Array.isArray(" + v + ")) {" + prologue + "return " + tupVar + ";}" + throwInvalidAt("array", v), Type: CodeRB}
}

// emitTypedWireTupleBuild builds a typed T_<id> tuple literal from the W_<id> slots; v is already known to be an array.
func emitTypedWireTupleBuild(rt *reflection.RunType, ctx *EmitContext, v string, child func(*reflection.RunType, string) (string, string, bool)) (string, string, bool, bool) {
	tuple := wireTupleOf(rt, ctx)
	slots := tuple.Slots
	restIndex := tuple.RestIndex
	fixed := tuple.Reshaped()
	changed := fixed
	count := strconv.Itoa(len(slots))
	var body strings.Builder
	switch {
	case fixed:
		body.WriteString("if (" + v + ".length !== " + count + ") throw new Error(" + tupleWireErrorVar(ctx) + ");")
	case restIndex >= 0:
		body.WriteString("if (" + v + ".length < " + strconv.Itoa(len(slots)-1) + ") " + throwInvalidAt("tuple", v))
	case tuple.AllRequired() || len(slots) == 0:
		body.WriteString("if (" + v + ".length !== " + count + ") " + throwInvalidAt("tuple", v))
	default:
		body.WriteString("if (" + v + ".length > " + count + ") " + throwInvalidAt("tuple", v))
	}
	elems := make([]string, 0, len(slots))
	for j, slot := range slots {
		member := slot.Member
		pos := tuple.Index(member, v)
		accessor := v + "[" + pos + "]"
		if member.Child == nil {
			elems = append(elems, accessor)
			continue
		}
		switch slot.Role {
		case slotRest:
			code, arrVar, childChanged, ok := emitTypedWireTupleRest(member, ctx, v, pos, fixed, len(slots)-1-j, child)
			if !ok {
				return "", "", false, false
			}
			body.WriteString(code)
			elems = append(elems, "..."+arrVar)
			changed = changed || childChanged
		case slotOptional:
			code, optVar, childChanged, ok := emitTypedWireTupleOptional(slot, ctx, v, pos, fixed, child)
			if !ok {
				return "", "", false, false
			}
			body.WriteString(code)
			elems = append(elems, optVar)
			changed = changed || childChanged
		default:
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(member.Child, elVar, ctx)
			prologue, expr, ok := child(member.Child, elVar)
			if !ok {
				return "", "", false, false
			}
			if strings.Contains(prologue+expr, elVar) {
				body.WriteString("const " + elVar + " = " + accessor + ";")
			}
			body.WriteString(prologue)
			elems = append(elems, brandValue(member.Child, expr, ctx))
			changed = changed || prologue != "" || expr != elVar
		}
	}
	tupVar := ctx.NextLocalVar("t")
	literal := "[" + strings.Join(elems, ",") + "]"
	if tuple.HasOptional() {
		// A plain-wire short tuple stays short: absent trailing optionals stay absent.
		if !fixed && restIndex < 0 {
			literal += ".slice(0, " + v + ".length)"
		}
	}
	switch {
	case ctx.Profile().UntypedOptionalRestTuples() && (tuple.HasOptional() || restIndex >= 0) && ctx.walker != nil && ctx.walker.useLooseInner():
		// optional-rest-tuple-value: no value of an optional or rest tuple type, so a loose walk keeps it untyped, even nested.
		body.WriteString("const " + tupVar + ctx.walker.tsAnn(": any") + " = " + literal + ";")
	case tuple.HasOptional():
		// exactOptionalPropertyTypes refuses an explicit undefined in an optional slot, so the literal is cast instead.
		body.WriteString("const " + tupVar + " = " + asTypeOf(rt, literal, ctx) + ";")
	default:
		body.WriteString("const " + tupVar + typedTargetAnn(rt, ctx) + " = " + literal + ";")
	}
	return body.String(), tupVar, changed, true
}

// emitTypedWireTupleOptional: the absent marker (fixed wire) or a missing or null item (plain wire) reads as undefined.
func emitTypedWireTupleOptional(slot wireTupleSlot, ctx *EmitContext, v, pos string, fixed bool, child func(*reflection.RunType, string) (string, string, bool)) (string, string, bool, bool) {
	member := slot.Member
	rawVar := ctx.NextLocalVar("el")
	elVar := ctx.NextLocalVar("el")
	elCast := bindWireLocal(member.Child, elVar, ctx)
	prologue, expr, ok := child(member.Child, elVar)
	if !ok {
		return "", "", false, false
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
	var body strings.Builder
	body.WriteString("const " + rawVar + " = " + v + "[" + pos + "];")
	body.WriteString("let " + optVar + optAnn + " = undefined;")
	body.WriteString("if (" + present + ") {")
	if strings.Contains(prologue+expr, elVar) {
		body.WriteString("const " + elVar + " = " + rawVar + elCast + ";")
	}
	body.WriteString(prologue + optVar + " = " + brandValue(member.Child, expr, ctx) + ";}")
	return body.String(), optVar, prologue != "" || expr != elVar, true
}

// emitTypedWireTupleRest: the fixed wire nests rest items in its last slot; the plain wire inlines them.
func emitTypedWireTupleRest(member *reflection.RunType, ctx *EmitContext, v, pos string, fixed bool, trailing int, child func(*reflection.RunType, string) (string, string, bool)) (string, string, bool, bool) {
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elCast := bindWireLocal(member.Child, elVar, ctx)
	prologue, expr, ok := child(member.Child, elVar)
	if !ok {
		return "", "", false, false
	}
	arrVar := ctx.NextLocalVar("a")
	arrAnn := ""
	if resolved := ctx.ResolveRef(member.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
		arrAnn = ctx.walker.tsAnn(": " + TypeRef(resolved.ID) + "[]")
	}
	var body strings.Builder
	src, start, end := v, pos, v+".length"
	if trailing > 0 {
		end += " - " + strconv.Itoa(trailing)
	}
	if fixed {
		src = ctx.NextLocalVar("rest")
		body.WriteString("const " + src + " = " + v + "[" + pos + "];")
		body.WriteString("if (!Array.isArray(" + src + ")) throw new Error(" + tupleWireErrorVar(ctx) + ");")
		start, end = "0", src+".length"
	}
	body.WriteString("const " + arrVar + arrAnn + " = [];")
	body.WriteString("for (let " + iVar + " = " + start + "; " + iVar + " < " + end + "; " + iVar + "++) {")
	if strings.Contains(prologue+expr, elVar) {
		body.WriteString("const " + elVar + " = " + src + "[" + iVar + "]" + elCast + ";")
	}
	body.WriteString(prologue + arrVar + ".push(" + brandValue(member.Child, expr, ctx) + ");}")
	return body.String(), arrVar, prologue != "" || expr != elVar, true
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

func emitTypedWireUnionParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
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
		return body.String(), v, true
	}
	if layout, ok := typedWireUnionLayout(rt, ctx); ok {
		return emitTypedWireUnionParseArms(rt, ctx, v, layout)
	}
	return emitTypedWireLooseFallback(v, ctx, func(tmp string) RTCode {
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

func emitTypedWireClassParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v), info.Builtin + ".from(" + v + ")", true
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		arg := v
		if ctx.Profile().CastsDateConstructorArg() {
			// date-from-narrowed-union: a compact slot's `string | 0` narrowed to string still builds a dynamic Date.
			arg += ctx.walker.tsAnn(" as string")
		}
		return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			"const " + dVar + " = new Date(" + arg + ");" +
			"if (Number.isNaN(" + dVar + ".getTime())) " + throwInvalidAt("date", v), dVar, true
	case reflection.SubKindUrl:
		return "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v), "new URL(" + v + ")", true
	case reflection.SubKindSet:
		return emitTypedWireSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitTypedWireMapParse(rt, ctx, v)
	case reflection.SubKindNone:
		registration, registered := scriptcClassReg(rt, ctx)
		if registered && !registration.HasSerialize {
			prologue, expr, ok := emitTypedWireObjectParse(rt, ctx, v)
			if !ok {
				return "", "", false
			}
			return prologue, typedClassResult(rt, ctx, expr), true
		}
		if registered {
			// The handler builds the instance from its own wire form; the validator then checks it, as off-typed.
			instVar := ctx.NextLocalVar("c")
			validateOp := "validate"
			if ctx.ChecksUnknownKeys() {
				validateOp = "validateStrict"
			}
			validateHash := ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID
			ctx.registerRTLookup(validateHash)
			return "const " + instVar + " = " + classDeserializeExpr(rt, v) + ";" +
				"if (!(" + validateHash + "?.fn(" + instVar + ") ?? true)) " + throwInvalidAt("object", v), instVar, true
		}
		if registryClassName(rt, ctx) != "" {
			return emitTypedWireLooseFallback(v, ctx, func(tmp string) RTCode {
				return wrapParseWithClassSerializer(rt, ctx, tmp, emitObjectParse(rt, ctx, tmp, ctx.typedParseStrategy(), compileParseChild))
			})
		}
		return emitTypedWireObjectParse(rt, ctx, v)
	default:
		return "", "", false
	}
}

func emitTypedWireObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	if isCallableValue(rt, ctx) {
		return "", "", false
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
	var body strings.Builder
	guard := unknownKeysObjectGuard(v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard += " && Object.prototype.toString.call(" + v + ") === '[object Object]'"
	}
	body.WriteString("if (!(" + guard + ")) " + throwInvalidAt("object", v))

	var reqPrologue, optWrites strings.Builder
	var reqEntries []string
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, elVar)
			if !ok {
				return "", "", false
			}
			if isInheritedPropertyName(slot.name) {
				optWrites.WriteString("if (" + propertyIsEnumerableGuard(v, slot.name) + ") {const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + childPrologue + dst + " = " + brandValue(slot.childRef, childExpr, ctx) + ";}}")
			} else {
				optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + childPrologue + dst + " = " + brandValue(slot.childRef, childExpr, ctx) + ";}}")
			}
			continue
		}
		read := requiredReadAccessor(v, accessor, slot.childRef, ctx)
		childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, read)
		if !ok {
			return "", "", false
		}
		if childPrologue == "" && childExpr == read {
			childExpr = requiredAnyRead(slot.name, v, read)
		}
		reqPrologue.WriteString(childPrologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, childExpr, ctx))
	}

	body.WriteString(reqPrologue.String())
	body.WriteString("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreShapeInitCast(rt, ctx, true) + ";")
	if len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitTypedWireIndexLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), true)
		if !ok {
			return "", "", false
		}
		body.WriteString(loop)
	}
	body.WriteString(optWrites.String())

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		prev := ctx.Vλl
		ctx.Vλl = v
		body.WriteString("if (!(" + strictWireKeyAssertion(rt, ctx) + ")) " + throwInvalidAt("never", v))
		ctx.Vλl = prev
	}
	return body.String(), rVar, true
}

func emitTypedWireArrayParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	if rt.Child == nil {
		return "", "", false
	}
	arrVar := ctx.NextLocalVar("a")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elemCast := bindWireLocal(rt.Child, elVar, ctx)
	childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, rt.Child, elVar)
	if !ok {
		return "", "", false
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.WriteString("const " + arrVar + typedArrayTargetAnn(rt, ctx) + " = new Array(" + v + ".length);")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childPrologue == "" && childExpr == elVar {
		body.WriteString(arrVar + "[" + iVar + "] = " + v + "[" + iVar + "]" + elemCast + ";}")
	} else {
		if strings.Contains(childPrologue+childExpr, elVar) {
			body.WriteString("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
		}
		body.WriteString(childPrologue)
		body.WriteString(arrVar + "[" + iVar + "] = " + brandValue(rt.Child, childExpr, ctx) + ";}")
	}
	return body.String(), arrVar, true
}

func emitTypedWireSetParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	setVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elemCast := ""
	var childPrologue, childExpr string
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		elemCast = bindWireLocal(innerTypes[0], elVar, ctx)
		var ok bool
		childPrologue, childExpr, ok = compileTypedWireParseChild(ctx, innerTypes[0], elVar)
		if !ok {
			return "", "", false
		}
	} else {
		childExpr = elVar
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.WriteString("const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if strings.Contains(childPrologue+childExpr, elVar) {
		body.WriteString("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
	}
	body.WriteString(childPrologue)
	body.WriteString(setVar + ".add(" + brandValue(innerTypeAt(innerTypes, 0), childExpr, ctx) + ");}")
	return body.String(), setVar, true
}

func emitTypedWireMapParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	mapVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("me")
	keyVar := ctx.NextLocalVar("mk")
	valVar := ctx.NextLocalVar("mv")
	setWireLocalType(rt, entryVar, "%s[number]", ctx)
	setWireLocalType(rt, keyVar, "%s[number][0]", ctx)
	setWireLocalType(rt, valVar, "%s[number][1]", ctx)
	var keyPrologue, keyExpr, valPrologue, valExpr string
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		keyPrologue, keyExpr, ok = compileTypedWireParseChild(ctx, innerTypes[0], keyVar)
		if !ok {
			return "", "", false
		}
	} else {
		keyExpr = keyVar
	}
	if len(innerTypes) > 1 && innerTypes[1] != nil {
		var ok bool
		valPrologue, valExpr, ok = compileTypedWireParseChild(ctx, innerTypes[1], valVar)
		if !ok {
			return "", "", false
		}
	} else {
		valExpr = valVar
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.WriteString("const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.WriteString("const " + entryVar + " = " + v + "[" + iVar + "]" + ctx.walker.tsAnn("!") + ";")
	body.WriteString("if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) + "if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar))
	if strings.Contains(keyPrologue+keyExpr, keyVar) {
		body.WriteString("const " + keyVar + " = " + entryVar + "[0];")
	}
	body.WriteString(keyPrologue)
	if strings.Contains(valPrologue+valExpr, valVar) {
		body.WriteString("const " + valVar + " = " + entryVar + "[1];")
	}
	body.WriteString(valPrologue)
	body.WriteString(mapVar + ".set(" + brandValue(innerTypeAt(innerTypes, 0), keyExpr, ctx) + "," + brandValue(innerTypeAt(innerTypes, 1), valExpr, ctx) + ");}")
	return body.String(), mapVar, true
}

// asTypeOf casts a whole value expr to rt's T_<id> in TS only, with no parens: JS keeps expr byte for byte.
func asTypeOf(rt *reflection.RunType, expr string, ctx *EmitContext) string {
	return asTypeOfCode(rt, RTCode{Node: textNode(expr), Type: CodeE}, ctx).Src()
}

func asTypeOfCode(rt *reflection.RunType, expr RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || rt == nil || rt.ID == "" {
		return expr
	}
	return withEnd(expr, ctx.walker.tsAnn(" as "+TypeRef(rt.ID)))
}

func castTS(target *reflection.RunType, suffix, expr string, ctx *EmitContext) string {
	if ctx.walker == nil || target == nil || target.ID == "" {
		return expr
	}
	return ctx.walker.tsAnn("(") + expr + ctx.walker.tsAnn(" as "+TypeRef(target.ID)+suffix+")")
}

// emitTypedWireIndexLoop mirrors emitIndexSigRebuildLoop and emitIndexSigParseLoop.
// A wire key named after the prototype is refused, a declared key skipped.
func emitTypedWireIndexLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string, parse bool) (string, bool) {
	type arm struct {
		guard, key, code string
		noop, synthetic  bool
	}
	var guarded, catchAll, synthetic []arm
	for _, sig := range signatures {
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(sig.Child, elVar, ctx)
		var prologue, expr string
		if parse {
			var ok bool
			prologue, expr, ok = compileTypedWireParseChild(ctx, sig.Child, elVar)
			if !ok {
				return "", false
			}
		} else {
			var ok bool
			expr, ok = safeChildExpr(sig.Child, elVar, ctx)
			if !ok {
				return "", false
			}
		}
		key := indexKey(sig, ctx, keyVar)
		code := prologue + rVar + "[" + key + "] = " + brandValue(sig.Child, expr, ctx) + ";"
		if strings.Contains(code, elVar) {
			code = "const " + elVar + " = " + wireIndexRead(v, sig, ctx, keyVar) + ";" + code
		}
		item := arm{guard: indexSignatureKeyGuard(sig, ctx, keyVar), key: key, code: code, noop: prologue == "" && expr == elVar}
		switch {
		case parse && isSyntheticPatternPropSig(sig):
			item.synthetic = true
			synthetic = append(synthetic, item)
		case item.guard == "":
			catchAll = append(catchAll, item)
		default:
			guarded = append(guarded, item)
		}
	}
	writeGuarded := func(body *strings.Builder, items []arm) {
		for _, item := range items {
			body.WriteString("if (" + item.guard + ") {" + item.code + " continue;}")
		}
	}
	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	body.WriteString(unsafeKeyThrow(keyVar))
	body.WriteString(skipCode)
	switch {
	case len(catchAll) > 0:
		writeGuarded(&body, guarded)
		if catchAll[0].noop {
			writeGuarded(&body, synthetic)
		}
		body.WriteString(catchAll[0].code)
	case len(guarded) > 0 && (parse || ctx.Profile().DataOnlyValues()):
		// A data-only record has no slot for the key, and dropping it would hide it from validation.
		writeGuarded(&body, guarded)
		body.WriteString(throwInvalidAt("never", v))
	default:
		writeGuarded(&body, guarded)
		writeGuarded(&body, synthetic)
		body.WriteString(rawKeyCopy(rVar, v, keyVar, ctx))
	}
	body.WriteString("}")
	return body.String(), true
}
