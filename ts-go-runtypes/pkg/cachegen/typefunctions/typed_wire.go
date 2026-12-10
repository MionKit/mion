package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedTargetAnn annotates a typed-wire output local with `: T_<id>` when safe for strict TS.
func typedTargetAnn(rt *reflection.RunType, ctx *EmitContext) string {
	if rt == nil || rt.ID == "" || ctx.walker == nil {
		return ""
	}
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID))
}

// typedWireRestoreChild compiles a child under typed-wire restoreFromJsonClone into (prologue, expr, ok).
func typedWireRestoreChild(childRef *reflection.RunType, accessor string, ctx *EmitContext) (string, string, bool) {
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(childRef, CodeE)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return "", "", false
	}
	code := strings.TrimSpace(childRT.Code)
	if code == "" {
		return "", accessor, true
	}
	if childRT.Type == CodeS || childRT.Type == CodeRB {
		params := ctx.CtxFnParams(accessor)
		return "", ctx.CreateFnInContext(code, childRT.Type, params, params), true
	}
	return "", code, true
}

// emitTypedWireRestore emits non-mutating W_<id> -> T_<id> restoreFromJsonClone bodies so v stays statically typed.
func emitTypedWireRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull, reflection.KindUndefined,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum, reflection.KindTemplateLiteral,
		reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindTupleMember:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindVoid:
		return RTCode{Code: "undefined", Type: CodeE}

	case reflection.KindBigInt:
		re := bigintWireRegexVar(ctx)
		return RTCode{Code: "if (typeof " + v + " === 'string' && " + re + ".test(" + v + ")) return BigInt(" + v + ");throw new TypeError();", Type: CodeRB}

	case reflection.KindLiteral:
		switch literalFlavour(rt) {
		case litBigInt:
			re := bigintWireRegexVar(ctx)
			cast := ""
			if rt.ID != "" && ctx != nil && ctx.walker != nil {
				cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
			}
			return RTCode{Code: "if (typeof " + v + " === 'string' && " + re + ".test(" + v + ")) return BigInt(" + v + ")" + cast + ";throw new TypeError();", Type: CodeRB}
		case litSymbol:
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectRestore(rt, ctx, v)

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return RTCode{Code: "if (typeof " + v + " === 'string') return " + info.Builtin + ".from(" + v + ");throw new TypeError();", Type: CodeRB}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Code: "if (typeof " + v + " === 'string') return new Date(" + v + ");throw new TypeError();", Type: CodeRB}
		case reflection.SubKindUrl:
			return RTCode{Code: "if (typeof " + v + " === 'string') return new URL(" + v + ");throw new TypeError();", Type: CodeRB}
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
		return emitTypedWireUnionFallback(v, ctx, func(tmp string) RTCode {
			return emitUnionRestoreFromJsonClone(rt, ctx, tmp)
		})

	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}

func emitTypedWireUnionFallback(v string, ctx *EmitContext, emit func(tmp string) RTCode) RTCode {
	uVar := ctx.NextLocalVar("u")
	prevCtx := ctx.Vλl
	var prevWalker, prevStack string
	var prevTypedInput bool
	hasStack := ctx.walker != nil && len(ctx.walker.Stack) > 0
	if ctx.walker != nil {
		prevWalker = ctx.walker.Vλl
		ctx.walker.Vλl = uVar
		if hasStack {
			prevStack = ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl
			ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl = uVar
		}
		prevTypedInput = ctx.walker.VariantOptions[constants.TypedInputOption]
		if prevTypedInput {
			ctx.walker.VariantOptions[constants.TypedInputOption] = false
		}
	}
	ctx.Vλl = uVar
	rtCode := emit(uVar)
	ctx.Vλl = prevCtx
	if ctx.walker != nil {
		ctx.walker.Vλl = prevWalker
		if hasStack {
			ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl = prevStack
		}
		if prevTypedInput {
			ctx.walker.VariantOptions[constants.TypedInputOption] = true
		}
	}
	if rtCode.Type == CodeNS {
		return rtCode
	}
	code := strings.TrimSpace(rtCode.Code)
	if code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + terminated(code) + "return " + uVar + ";", Type: CodeRB}
}

func emitTypedWireClassObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if userClassName(rt) == "" {
		return emitTypedWireObjectRestore(rt, ctx, v)
	}
	return emitTypedWireUnionFallback(v, ctx, func(tmp string) RTCode {
		return wrapRestoreWithClassSerializer(rt, ctx, tmp, emitObjectRestoreFromJsonClone(rt, ctx, tmp))
	})
}

func emitTypedWireObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	for _, child := range objectMembers(rt) {
		if signature := ctx.ResolveRef(child); signature != nil && signature.Kind == reflection.KindIndexSignature && signature.Child != nil && !symbolKeyedIndexSignatureDrop(signature, ctx) {
			indexSignatureValueDrop(signature, ctx.ResolveRef(signature.Child), ctx)
		}
	}
	if len(liveIndexSignatures(rt, ctx)) > 0 {
		return emitTypedWireUnionFallback(v, ctx, func(tmp string) RTCode {
			return emitObjectRebuildFromJson(rt, ctx, tmp)
		})
	}
	rVar := ctx.NextLocalVar("r")
	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqPrologue strings.Builder
	var reqEntries []string
	var optWrites strings.Builder
	for _, slot := range slots {
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			if resolvedChild := ctx.ResolveRef(slot.childRef); resolvedChild != nil && resolvedChild.ID != "" && ctx.walker != nil {
				ctx.walker.setLocalVarType(elVar, WireTypeRef(resolvedChild.ID))
			}
			prologue, expr, ok := typedWireRestoreChild(slot.childRef, elVar, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			if isInheritedPropertyName(slot.name) {
				optWrites.WriteString("if (" + propertyIsEnumerableGuard(v, slot.name) + ") {const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + prologue + dst + " = " + expr + ";}}")
			} else {
				optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + prologue + dst + " = " + expr + ";}}")
			}
			continue
		}
		prologue, expr, ok := typedWireRestoreChild(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		reqPrologue.WriteString(prologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+expr)
	}
	var body strings.Builder
	body.WriteString("if (" + restoreObjectGuard(v) + ") {")
	body.WriteString(reqPrologue.String())
	body.WriteString("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {" + strings.Join(reqEntries, ",") + "};")
	body.WriteString(optWrites.String())
	body.WriteString("return " + rVar + ";}")
	body.WriteString("throw new TypeError();")
	return RTCode{Code: body.String(), Type: CodeRB}
}

func emitTypedWireArrayRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("el")
	resolvedChild := ctx.ResolveRef(rt.Child)
	elemCast := ""
	if resolvedChild != nil && resolvedChild.ID != "" && ctx.walker != nil {
		ctx.walker.setLocalVarType(elemVar, WireTypeRef(resolvedChild.ID))
		elemCast = ctx.walker.tsAnn(" as " + WireTypeRef(resolvedChild.ID))
	}
	prologue, expr, ok := typedWireRestoreChild(rt.Child, elemVar, ctx)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if prologue == "" && expr == elemVar {
		return RTCode{Code: "", Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	idxVar := ctx.NextLocalVar("i")
	bindElem := ""
	if strings.Contains(prologue+expr, elemVar) {
		bindElem = "const " + elemVar + " = " + v + "[" + idxVar + "]" + elemCast + ";"
	}
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + arrVar + typedTargetAnn(rt, ctx) + " = new Array(" + v + ".length);" +
		"for (let " + idxVar + " = 0; " + idxVar + " < " + v + ".length; " + idxVar + "++) {" +
		bindElem + prologue + arrVar + "[" + idxVar + "] = " + expr + ";}" +
		"return " + arrVar + ";}" +
		"throw new TypeError();"
	return RTCode{Code: body, Type: CodeRB}
}

func emitTypedWireNativeIterableRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	indexVar := ctx.NextLocalVar("e")
	if isMap {
		entryVar := ctx.NextLocalVar("me")
		var keyPrologue, valPrologue string
		keyExpr := entryVar + "[0]"
		valExpr := entryVar + "[1]"
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			keyPrologue, keyExpr, ok = typedWireRestoreChild(innerTypes[0], keyExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			valPrologue, valExpr, ok = typedWireRestoreChild(innerTypes[1], valExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		okVar := ctx.NextLocalVar("ok")
		mapVar := ctx.NextLocalVar("m")
		body := "if (Array.isArray(" + v + ")) {" +
			"let " + okVar + " = true;const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();" +
			"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"const " + entryVar + " = " + v + "[" + indexVar + "]" + ctx.walker.tsAnn("!") + ";" +
			"if (!Array.isArray(" + entryVar + ") || " + entryVar + ".length !== 2) {" + okVar + " = false; break;}" +
			keyPrologue + valPrologue + mapVar + ".set(" + keyExpr + "," + valExpr + ");}" +
			"if (" + okVar + ") return " + mapVar + ";}" +
			"throw new TypeError();"
		return RTCode{Code: body, Type: CodeRB}
	}
	var itemPrologue string
	itemVar := ctx.NextLocalVar("el")
	itemCast := ""
	itemExpr := itemVar
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		if resolved := ctx.ResolveRef(innerTypes[0]); resolved != nil && resolved.ID != "" && ctx.walker != nil {
			ctx.walker.setLocalVarType(itemVar, WireTypeRef(resolved.ID))
			itemCast = ctx.walker.tsAnn(" as " + WireTypeRef(resolved.ID))
		}
		var ok bool
		itemPrologue, itemExpr, ok = typedWireRestoreChild(innerTypes[0], itemVar, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	if itemPrologue == "" && itemExpr == itemVar {
		return RTCode{Code: "if (Array.isArray(" + v + ")) return new Set(" + v + ");throw new TypeError();", Type: CodeRB}
	}
	setVar := ctx.NextLocalVar("s")
	bindItem := ""
	if strings.Contains(itemPrologue+itemExpr, itemVar) {
		bindItem = "const " + itemVar + " = " + v + "[" + indexVar + "]" + itemCast + ";"
	}
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();" +
		"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
		bindItem + itemPrologue + setVar + ".add(" + itemExpr + ");}" +
		"return " + setVar + ";}" +
		"throw new TypeError();"
	return RTCode{Code: body, Type: CodeRB}
}

func emitTypedWireTupleRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitTypedWireUnionFallback(v, ctx, func(tmp string) RTCode {
		return emitTupleRestoreClone(rt, ctx, tmp)
	})
}

// emitTypedWireParse emits non-mutating W_<id> -> T_<id> parseClone bodies so v stays statically typed.
func emitTypedWireParse(rt *reflection.RunType, ctx *EmitContext, strategy parseStrategy) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	prologue, expr, ok := emitTypedWireParseExpr(rt, ctx, ctx.Vλl, strategy)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if prologue == "" && expr == ctx.Vλl {
		return RTCode{Code: "", Type: CodeS}
	}
	if prologue == "" {
		return RTCode{Code: expr, Type: CodeE}
	}
	return RTCode{Code: prologue + "return " + expr + ";", Type: CodeRB}
}

func compileTypedWireParseChild(ctx *EmitContext, child *reflection.RunType, accessor string, strategy parseStrategy) (string, string, bool) {
	if child == nil {
		return "", accessor, true
	}
	resolved := ctx.ResolveRef(child)
	if resolved == nil {
		return "", accessor, true
	}
	// External (non-inlined) children dispatch via CompileChild -> childKey.fn(accessor).
	if ctx.walker != nil && !ctx.walker.shouldInlineChild(child, resolved) {
		ctx.SetChildAccessor(accessor)
		childRT := ctx.CompileChild(child, CodeE)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return "", "", false
		}
		code := strings.TrimSpace(childRT.Code)
		if code == "" {
			return "", accessor, true
		}
		if childRT.Type == CodeS || childRT.Type == CodeRB {
			params := ctx.CtxFnParams(accessor)
			return "", ctx.CreateFnInContext(code, childRT.Type, params, params), true
		}
		return "", code, true
	}
	return emitTypedWireParseExpr(resolved, ctx, accessor, strategy)
}

func emitTypedWireParseExpr(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	prologue, expr, ok := emitTypedWireParseKind(rt, ctx, v, strategy)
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
			post.WriteString("if (!(" + valCheck + ")) throw utl.invalid(" + jsquote.Single(rt.FormatAnnotation.Name) + ");")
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

func isSimpleIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}

func emitTypedWireParseKind(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return "", "", false
		}
		return "", v, true

	case reflection.KindString:
		return "if (typeof " + v + " !== 'string') throw utl.invalid('string');", v, true

	case reflection.KindBoolean:
		return "if (typeof " + v + " !== 'boolean') throw utl.invalid('boolean');", v, true

	case reflection.KindNull:
		return "if (" + v + " !== null) throw utl.invalid('null');", v, true

	case reflection.KindUndefined, reflection.KindVoid:
		return "", "undefined", true

	case reflection.KindNumber:
		return emitNumberParse(ctx, v).Code, v, true

	case reflection.KindBigInt:
		re := bigintWireRegexVar(ctx)
		return "if (typeof " + v + " !== 'string') throw utl.invalid('bigint');" +
			"if (!" + re + ".test(" + v + ")) throw utl.invalid('bigint');", "BigInt(" + v + ")", true

	case reflection.KindLiteral:
		if literalFlavour(rt) == litBigInt {
			re := bigintWireRegexVar(ctx)
			biVar := ctx.NextLocalVar("bi")
			lit := literalBigIntCheck(rt, biVar)
			return "if (typeof " + v + " !== 'string') throw utl.invalid('bigint');" +
				"if (!" + re + ".test(" + v + ")) throw utl.invalid('bigint');" +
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
		return "if (!" + objectGuard(v, "") + ") throw utl.invalid('object');", v, true

	case reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindIndexSignature, reflection.KindTupleMember:
		return "", v, true

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectParse(rt, ctx, v, strategy)

	case reflection.KindClass:
		return emitTypedWireClassParse(rt, ctx, v, strategy)

	case reflection.KindArray:
		return emitTypedWireArrayParse(rt, ctx, v, strategy)

	case reflection.KindTuple:
		return emitTypedWireTupleParse(rt, ctx, v, strategy)

	case reflection.KindUnion:
		return emitTypedWireUnionParse(rt, ctx, v, strategy)

	default:
		return "", "", false
	}
}

func emitTypedWireTupleParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	members := tupleMembers(rt, ctx)
	allFixedRequired := len(members) > 0 && !hasReshapedTupleMember(members, ctx)
	for _, m := range members {
		if m == nil || m.Child == nil || isRestTupleMember(m) || m.Optional {
			allFixedRequired = false
			break
		}
	}
	if allFixedRequired {
		var body strings.Builder
		body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(members)) + ") throw utl.invalid('tuple');")
		elems := make([]string, len(members))
		for i, m := range members {
			elVar := ctx.NextLocalVar("el")
			if resolved := ctx.ResolveRef(m.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
				ctx.walker.setLocalVarType(elVar, WireTypeRef(resolved.ID))
			}
			body.WriteString("const " + elVar + " = " + v + "[" + strconv.Itoa(i) + "];")
			prologue, expr, ok := compileTypedWireParseChild(ctx, m.Child, elVar, strategy)
			if !ok {
				return "", "", false
			}
			body.WriteString(prologue)
			elems[i] = expr
		}
		tupVar := ctx.NextLocalVar("t")
		body.WriteString("const " + tupVar + typedTargetAnn(rt, ctx) + " = [" + strings.Join(elems, ",") + "];")
		return body.String(), tupVar, true
	}
	uVar := ctx.NextLocalVar("u")
	prev := ctx.Vλl
	ctx.Vλl = uVar
	code := emitTupleParse(rt, ctx, uVar, strategy, compileParseChild)
	ctx.Vλl = prev
	if code.Type == CodeNS {
		return "", "", false
	}
	return "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + terminated(code.Code), uVar, true
}

func typedWireScalarGuard(member *reflection.RunType, v string) (string, bool) {
	if member == nil || member.FormatAnnotation != nil {
		return "", false
	}
	switch member.Kind {
	case reflection.KindNull:
		return v + " === null", true
	case reflection.KindUndefined:
		return v + " === undefined", true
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
	}
	return "", false
}

func emitTypedWireUnionParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	guards := make([]string, 0, len(rt.Children))
	allScalar := len(rt.Children) > 0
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
		for _, g := range guards {
			body.WriteString("if (" + g + ") break " + label + ";")
		}
		body.WriteString("throw utl.invalid('union');}")
		return body.String(), v, true
	}
	uVar := ctx.NextLocalVar("u")
	prev := ctx.Vλl
	ctx.Vλl = uVar
	code := emitUnionParse(rt, ctx, uVar, strategy)
	ctx.Vλl = prev
	if code.Type == CodeNS {
		return "", "", false
	}
	return "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + terminated(code.Code), uVar, true
}

func literalBigIntCheck(rt *reflection.RunType, biVar string) string {
	decimal, ok := rt.Literal.(string)
	if !ok || !IsDecimalInteger(decimal) {
		return ""
	}
	return "if (" + biVar + " !== " + decimal + "n) throw utl.invalid('literal');"
}

func emitTypedWireClassParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		expected := jsquote.Single(info.Builtin)
		return "if (typeof " + v + " !== 'string') throw utl.invalid(" + expected + ");", info.Builtin + ".from(" + v + ")", true
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		return "if (typeof " + v + " !== 'string') throw utl.invalid('date');" +
			"const " + dVar + " = new Date(" + v + ");" +
			"if (Number.isNaN(" + dVar + ".getTime())) throw utl.invalid('date');", dVar, true
	case reflection.SubKindUrl:
		return "if (typeof " + v + " !== 'string') throw utl.invalid('URL');", "new URL(" + v + ")", true
	case reflection.SubKindSet:
		return emitTypedWireSetParse(rt, ctx, v, strategy)
	case reflection.SubKindMap:
		return emitTypedWireMapParse(rt, ctx, v, strategy)
	case reflection.SubKindNone:
		if userClassName(rt) != "" {
			uVar := ctx.NextLocalVar("u")
			prev := ctx.Vλl
			ctx.Vλl = uVar
			code := wrapParseWithClassSerializer(rt, ctx, uVar, emitObjectParse(rt, ctx, uVar, strategy, compileParseChild))
			ctx.Vλl = prev
			if code.Type == CodeNS {
				return "", "", false
			}
			return "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + terminated(code.Code), uVar, true
		}
		return emitTypedWireObjectParse(rt, ctx, v, strategy)
	default:
		return "", "", false
	}
}

func emitTypedWireObjectParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	if isCallableValue(rt, ctx) {
		return "", "", false
	}
	for _, child := range objectMembers(rt) {
		if signature := ctx.ResolveRef(child); signature != nil && signature.Kind == reflection.KindIndexSignature && signature.Child != nil && !symbolKeyedIndexSignatureDrop(signature, ctx) {
			indexSignatureValueDrop(signature, ctx.ResolveRef(signature.Child), ctx)
		}
	}
	signatures := liveIndexSignatures(rt, ctx)
	if len(signatures) > 0 {
		uVar := ctx.NextLocalVar("u")
		prevCtx := ctx.Vλl
		var prevWalker, prevStack string
		var prevTypedInput bool
		hasStack := ctx.walker != nil && len(ctx.walker.Stack) > 0
		if ctx.walker != nil {
			prevWalker = ctx.walker.Vλl
			ctx.walker.Vλl = uVar
			if hasStack {
				prevStack = ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl
				ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl = uVar
			}
			prevTypedInput = ctx.walker.VariantOptions[constants.TypedInputOption]
			if prevTypedInput {
				ctx.walker.VariantOptions[constants.TypedInputOption] = false
			}
		}
		ctx.Vλl = uVar
		code := emitKeyedObjectParse(rt, ctx, uVar, false, compileParseChild)
		ctx.Vλl = prevCtx
		if ctx.walker != nil {
			ctx.walker.Vλl = prevWalker
			if hasStack {
				ctx.walker.Stack[len(ctx.walker.Stack)-1].Vλl = prevStack
			}
			if prevTypedInput {
				ctx.walker.VariantOptions[constants.TypedInputOption] = true
			}
		}
		if code.Type == CodeNS {
			return "", "", false
		}
		return "let " + uVar + ctx.walker.tsAnn(": any") + " = " + v + ";" + terminated(code.Code), uVar, true
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	hasContributingChild := false
	allOptional := true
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
	if objectNeedsBrandGuard(hasContributingChild, allOptional, false, hasArrayProofRequiredProp) {
		guard += " && Object.prototype.toString.call(" + v + ") === '[object Object]'"
	}
	body.WriteString("if (!(" + guard + ")) throw utl.invalid('object');")

	var reqPrologue, optWrites strings.Builder
	var reqEntries []string
	for _, slot := range slots {
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			if resolvedChild := ctx.ResolveRef(slot.childRef); resolvedChild != nil && resolvedChild.ID != "" && ctx.walker != nil {
				ctx.walker.setLocalVarType(elVar, WireTypeRef(resolvedChild.ID))
			}
			childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, elVar, strategy)
			if !ok {
				return "", "", false
			}
			if isInheritedPropertyName(slot.name) {
				optWrites.WriteString("if (" + propertyIsEnumerableGuard(v, slot.name) + ") {const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + childPrologue + dst + " = " + childExpr + ";}}")
			} else {
				optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined) {" + childPrologue + dst + " = " + childExpr + ";}}")
			}
			continue
		}
		childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, accessor, strategy)
		if !ok {
			return "", "", false
		}
		if childPrologue == "" && childExpr == accessor {
			expected := "unknown"
			if resolved := ctx.ResolveRef(slot.childRef); resolved != nil && resolved.Kind == reflection.KindAny {
				expected = "any"
			}
			reqPrologue.WriteString("if (!(" + namedPropertyInTest(slot.name, v) + ")) throw utl.invalid(" + jsquote.Single(expected) + ");")
		} else {
			reqPrologue.WriteString(childPrologue)
		}
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+childExpr)
	}

	body.WriteString(reqPrologue.String())
	body.WriteString("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {" + strings.Join(reqEntries, ",") + "};")
	body.WriteString(optWrites.String())

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		prev := ctx.Vλl
		ctx.Vλl = v
		body.WriteString("if (!(" + strictObjectKeyAssertion(rt, ctx) + ")) throw utl.invalid('never');")
		ctx.Vλl = prev
	}
	return body.String(), rVar, true
}

func emitTypedWireArrayParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	if rt.Child == nil {
		return "", "", false
	}
	arrVar := ctx.NextLocalVar("a")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	resolvedChild := ctx.ResolveRef(rt.Child)
	elemCast := ""
	if resolvedChild != nil && resolvedChild.ID != "" && ctx.walker != nil {
		ctx.walker.setLocalVarType(elVar, WireTypeRef(resolvedChild.ID))
		elemCast = ctx.walker.tsAnn(" as " + WireTypeRef(resolvedChild.ID))
	}
	childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, rt.Child, elVar, strategy)
	if !ok {
		return "", "", false
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.invalid('array');")
	body.WriteString("const " + arrVar + typedTargetAnn(rt, ctx) + " = new Array(" + v + ".length);")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childPrologue == "" && childExpr == elVar {
		body.WriteString(arrVar + "[" + iVar + "] = " + v + "[" + iVar + "]" + elemCast + ";}")
	} else {
		if strings.Contains(childPrologue+childExpr, elVar) {
			body.WriteString("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
		}
		body.WriteString(childPrologue)
		body.WriteString(arrVar + "[" + iVar + "] = " + childExpr + ";}")
	}
	return body.String(), arrVar, true
}

func emitTypedWireSetParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	setVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	elemCast := ""
	var childPrologue, childExpr string
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		if resolved := ctx.ResolveRef(innerTypes[0]); resolved != nil && resolved.ID != "" && ctx.walker != nil {
			ctx.walker.setLocalVarType(elVar, WireTypeRef(resolved.ID))
			elemCast = ctx.walker.tsAnn(" as " + WireTypeRef(resolved.ID))
		}
		var ok bool
		childPrologue, childExpr, ok = compileTypedWireParseChild(ctx, innerTypes[0], elVar, strategy)
		if !ok {
			return "", "", false
		}
	} else {
		childExpr = elVar
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.invalid('Set');")
	body.WriteString("const " + setVar + typedTargetAnn(rt, ctx) + " = new Set();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if strings.Contains(childPrologue+childExpr, elVar) {
		body.WriteString("const " + elVar + " = " + v + "[" + iVar + "]" + elemCast + ";")
	}
	body.WriteString(childPrologue)
	body.WriteString(setVar + ".add(" + childExpr + ");}")
	return body.String(), setVar, true
}

func emitTypedWireMapParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) (string, string, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	mapVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("me")
	keyVar := ctx.NextLocalVar("mk")
	valVar := ctx.NextLocalVar("mv")
	var keyPrologue, keyExpr, valPrologue, valExpr string
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		keyPrologue, keyExpr, ok = compileTypedWireParseChild(ctx, innerTypes[0], keyVar, strategy)
		if !ok {
			return "", "", false
		}
	} else {
		keyExpr = keyVar
	}
	if len(innerTypes) > 1 && innerTypes[1] != nil {
		var ok bool
		valPrologue, valExpr, ok = compileTypedWireParseChild(ctx, innerTypes[1], valVar, strategy)
		if !ok {
			return "", "", false
		}
	} else {
		valExpr = valVar
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.invalid('Map');")
	body.WriteString("const " + mapVar + typedTargetAnn(rt, ctx) + " = new Map();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.WriteString("const " + entryVar + " = " + v + "[" + iVar + "]" + ctx.walker.tsAnn("!") + ";")
	body.WriteString("if (!Array.isArray(" + entryVar + ") || " + entryVar + ".length !== 2) throw utl.invalid('Map');")
	if strings.Contains(keyPrologue+keyExpr, keyVar) {
		body.WriteString("const " + keyVar + " = " + entryVar + "[0];")
	}
	body.WriteString(keyPrologue)
	if strings.Contains(valPrologue+valExpr, valVar) {
		body.WriteString("const " + valVar + " = " + entryVar + "[1];")
	}
	body.WriteString(valPrologue)
	body.WriteString(mapVar + ".set(" + keyExpr + "," + valExpr + ");}")
	return body.String(), mapVar, true
}

// shouldInlineChild mirrors Walker's inline decision so typed-wire parse dispatches external named children via CompileChild.
func (w *Walker) shouldInlineChild(childRef, resolved *reflection.RunType) bool {
	if resolved == nil || resolved.ID == "" {
		return true
	}
	if childRef != nil && childRef.Kind != reflection.KindRef {
		return true
	}
	if w.RootType != nil && resolved.ID == w.RootType.ID {
		return false
	}
	w.inlineCtx.RT = resolved
	return w.Emitter.IsRTInlined(&w.inlineCtx)
}

var _ = strconv.Itoa
