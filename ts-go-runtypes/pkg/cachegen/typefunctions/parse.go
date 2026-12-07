package typefunctions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ParseEmitter emits fused wire decode + validate bodies (`clone` strategy).
type ParseEmitter struct{}

// ParseStrictEmitter enforces `checkUnknowns: true`.
type ParseStrictEmitter struct{ ParseEmitter }

func (ParseStrictEmitter) ChecksUnknownKeys() {}

// ParseUnionKeysEmitter enforces `checkUnionUnknowns: true`.
type ParseUnionKeysEmitter struct{ ParseEmitter }

func (ParseUnionKeysEmitter) ChecksUnionMemberKeys() {}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports lets unsupported kinds reach Emit's CodeNS so they compile to alwaysThrow.
func (ParseEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (ParseEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

func (ParseEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForParse(rt, ctx)
}

func (ParseEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (ParseEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (ParseEmitter) ReturnName() string { return "v" }

func (ParseEmitter) Emit(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	base := emitParseKindDefault(rt, ctx)
	if base.Type == CodeS && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			if validator, ok := emitter.(formats.ParamValidator); ok {
				for _, msg := range validator.ValidateParams(rt.FormatAnnotation) {
					ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
				}
			}
			if valCheck := emitter.EmitValidateCheck(rt.FormatAnnotation, ctx.Vλl, ctx); valCheck != "" {
				base.Code = terminated(base.Code) + "if (!(" + valCheck + ")) throw utl.validationError(" + jsquote.Single(rt.FormatAnnotation.Name) + ");"
			}
		}
	}
	if base.Type == CodeS && len(rt.Contains) > 0 {
		for _, msg := range containsContradictions(rt) {
			ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
		}
		for _, containsCheck := range rt.Contains {
			base.Code = terminated(base.Code) + emitParseContainsCheck(ctx, rt, containsCheck)
		}
	}
	if base.Type == CodeS && len(rt.PatternProps) > 0 {
		for _, patternProp := range rt.PatternProps {
			if check := emitParsePatternPropCheck(ctx, patternProp); check != "" {
				base.Code = terminated(base.Code) + check
			}
		}
	}
	if base.Type == CodeS && len(rt.PropNames) > 0 {
		for _, propNames := range rt.PropNames {
			if check := emitParsePropNamesCheck(ctx, propNames); check != "" {
				base.Code = terminated(base.Code) + check
			}
		}
	}
	return base
}

func parseValidateMatchExpr(ctx *EmitContext, resolved *reflection.RunType, itemExpr string) (expr string, noop bool, supported bool) {
	if isNoopForValidate(resolved, ctx) {
		return "", true, true
	}
	if !(ValidateEmitter{}).Supports(resolved) || isStrippedUnionMember(resolved, ctx) {
		return "", false, false
	}
	if inlined, ok := tryInlineLeafValidateCheck(resolved, ctx, itemExpr); ok {
		return inlined, false, true
	}
	validateHash := ctx.CrossFamilyVariantHash("validate") + "_" + resolved.ID
	ctx.registerRTLookup(validateHash)
	return "(" + validateHash + "?.fn(" + itemExpr + ") ?? true)", false, true
}

func emitParseContainsCheck(ctx *EmitContext, rt *reflection.RunType, containsCheck *reflection.ContainsCheck) string {
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("parse: unresolvable contains child — dropping it would silently weaken validation")
	}
	loop := containsLoop(ctx, rt)
	boundsFail := func(countExpr string) string {
		cond := countExpr + " < " + formats.FormatNumber(containsCheck.Min)
		if containsCheck.Max >= 0 {
			cond += " || " + countExpr + " > " + formats.FormatNumber(containsCheck.Max)
		}
		return "if (" + cond + ") throw utl.validationError(" + jsquote.Single(loop.expected) + ");"
	}
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, loop.itemExpr)
	if noop {
		return boundsFail(loop.countExpr)
	}
	if !supported {
		return boundsFail("0")
	}
	nVar := ctx.NextLocalVar("cn")
	return "let " + nVar + " = 0;" + loop.head + "{if (" + matchExpr + ") " + nVar + "++;}" + boundsFail(nVar)
}

func emitParsePatternPropCheck(ctx *EmitContext, patternProp *reflection.PatternPropCheck) string {
	resolved := ctx.ResolveRef(patternProp.Value)
	if resolved == nil {
		panic("parse: unresolvable patternProperties value child — dropping it would silently weaken validation")
	}
	reVar := ctx.NextLocalVar("reKey")
	if !ctx.HasContextItem(reVar) {
		ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+jsquote.Double(patternProp.Source)+")")
	}
	kVar := ctx.NextLocalVar("pk")
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, ctx.Vλl+"["+kVar+"]")
	if noop {
		return ""
	}
	if !supported {
		return "for (const " + kVar + " in " + ctx.Vλl + ") {if (" + reVar + ".test(" + kVar + ")) throw utl.validationError('object');}"
	}
	return "for (const " + kVar + " in " + ctx.Vλl + ") {if (" + reVar + ".test(" + kVar + ") && !(" + matchExpr + ")) throw utl.validationError('object');}"
}

func emitParsePropNamesCheck(ctx *EmitContext, propNames *reflection.RunType) string {
	resolved := ctx.ResolveRef(propNames)
	if resolved == nil {
		panic("parse: unresolvable propertyNames child — dropping it would silently weaken validation")
	}
	kVar := ctx.NextLocalVar("pk")
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, kVar)
	if noop {
		return ""
	}
	if !supported {
		return "for (const " + kVar + " in " + ctx.Vλl + ") {throw utl.validationError('object');}"
	}
	return "for (const " + kVar + " in " + ctx.Vλl + ") {if (!(" + matchExpr + ")) throw utl.validationError('object');}"
}

func emitParseKindDefault(rt *reflection.RunType, ctx *EmitContext) RTCode {
	v := ctx.Vλl
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindString:
		return RTCode{Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('string');", Type: CodeS}

	case reflection.KindBoolean:
		return RTCode{Code: "if (typeof " + v + " !== 'boolean') throw utl.serializationError('boolean');", Type: CodeS}

	case reflection.KindNull:
		return RTCode{Code: "if (" + v + " !== null) throw utl.serializationError('null');", Type: CodeS}

	case reflection.KindUndefined:
		return RTCode{
			Code: "if (" + v + " !== undefined && " + v + " !== null) throw utl.serializationError('undefined');" + v + " = undefined;",
			Type: CodeS,
		}

	case reflection.KindVoid:
		return RTCode{
			Code: "if (" + v + " !== undefined && " + v + " !== null) throw utl.serializationError('void');" + v + " = undefined;",
			Type: CodeS,
		}

	case reflection.KindNumber:
		return emitNumberParse(ctx, v)

	case reflection.KindBigInt:
		return emitBigIntParse(ctx, v)

	case reflection.KindObjectLiteral:
		return emitObjectParse(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
		// Consumed inline by emitObjectParse.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindClass:
		return emitClassParse(rt, ctx, v)

	case reflection.KindLiteral:
		return emitLiteralParse(rt, ctx, v)

	case reflection.KindEnum:
		return emitEnumParse(rt, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralParse(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayParse(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleParse(rt, ctx, v)

	case reflection.KindTupleMember:
		// Consumed inline by emitTupleParse.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindUnion:
		return emitUnionParse(rt, ctx, v)

	case reflection.KindNever,
		reflection.KindSymbol, reflection.KindRegexp,
		reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindPromise:
		return RTCode{Code: "", Type: CodeNS}

	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}

func emitNumberParse(ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'number') throw utl.serializationError('number');"
	switch ctx.NumberMode() {
	case constants.NumberModeTypeof:
		// typeof accepts NaN and ±Infinity.
	case constants.NumberModeNotNaN:
		code += "if (Number.isNaN(" + v + ")) throw utl.validationError('number');"
	default:
		code += "if (!Number.isFinite(" + v + ")) throw utl.validationError('number');"
	}
	return RTCode{Code: code, Type: CodeS}
}

func emitBigIntParse(ctx *EmitContext, v string) RTCode {
	re := bigintWireRegexVar(ctx)
	return RTCode{
		Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('bigint');" +
			"if (!" + re + ".test(" + v + ")) throw utl.validationError('bigint');" +
			v + " = BigInt(" + v + ");",
		Type: CodeS,
	}
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		expected := jsquote.Single(info.Builtin)
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError(" + expected + ");" +
				"try {" + v + " = " + info.Builtin + ".from(" + v + ");} catch {throw utl.validationError(" + expected + ");}",
			Type: CodeS,
		}
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('date');" +
				"const " + dVar + " = new Date(" + v + ");" +
				"if (Number.isNaN(" + dVar + ".getTime())) throw utl.validationError('date');" +
				v + " = " + dVar + ";",
			Type: CodeS,
		}
	case reflection.SubKindUrl:
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('URL');" +
				"try {" + v + " = new URL(" + v + ");} catch {throw utl.validationError('URL');}",
			Type: CodeS,
		}
	case reflection.SubKindSet:
		return emitSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitMapParse(rt, ctx, v)
	case reflection.SubKindNone:
		return wrapParseWithClassSerializer(rt, ctx, v, emitObjectParse(rt, ctx, v))
	case reflection.SubKindNonSerializable:
		return RTCode{Code: "", Type: CodeNS}
	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}

// Mirrors wrapRestoreWithClassSerializer; custom serialize branch also validates.
func wrapParseWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	className := userClassName(rt)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	keys := addWritableKeysToContext(rt, ctx)
	custom := v + " = utl.deserializeClass(" + csVar + ", " + v + ", " + keys + ")"
	validateOp := "validate"
	if ctx.ChecksUnknownKeys() {
		validateOp = "validateStrict"
	}
	validateHash := ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID
	ctx.registerRTLookup(validateHash)
	customChecked := custom + ";if (!(" + validateHash + "?.fn(" + v + ") ?? true)) throw utl.validationError('object');"
	structuralThenRebuild := structural.Code
	if structuralThenRebuild != "" {
		structuralThenRebuild += ";"
	}
	structuralThenRebuild += "if (" + csVar + ") " + custom
	branch := decl + ";if (" + csVar + " && " + csVar + ".serialize) {" + customChecked + "} else {" + structuralThenRebuild + "}"
	return RTCode{Code: branch, Type: CodeS}
}

func isSyntheticPatternPropSig(sig *reflection.RunType) bool {
	for _, flag := range sig.Flags {
		if strings.HasPrefix(flag, patternKeyFlag) {
			return true
		}
	}
	return false
}

func emitObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}

	for _, child := range objectMembers(rt) {
		if signature := ctx.ResolveRef(child); signature != nil && signature.Kind == reflection.KindIndexSignature && signature.Child != nil && !symbolKeyedIndexSignatureDrop(signature, ctx) {
			indexSignatureValueDrop(signature, ctx.ResolveRef(signature.Child), ctx)
		}
	}

	signatures := liveIndexSignatures(rt, ctx)
	slots := collectCompactDeclaredSlots(rt, ctx)

	hasRealIndexSig := false
	for _, sig := range signatures {
		if !isSyntheticPatternPropSig(sig) {
			hasRealIndexSig = true
			break
		}
	}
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
	body.WriteString("if (!(" + guard + ")) throw utl.serializationError('object');")
	body.WriteString("const " + rVar + " = {};")

	if len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitIndexSigParseLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar))
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString(loop)
	}

	for _, slot := range slots {
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		elVar, childRT, ok := compileParseChild(ctx, slot.childRef, "el")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if slot.optional {
			var inner string
			if childRT.Code == "" {
				inner = dst + " = " + accessor + ";"
			} else {
				inner = "let " + elVar + " = " + accessor + ";" + terminated(childRT.Code) + dst + " = " + elVar + ";"
			}
			body.WriteString("if (" + namedPropertyPresenceTest(slot.name, v, accessor) + ") {" + inner + "}")
			continue
		}
		if childRT.Code == "" {
			expected := "unknown"
			if resolved := ctx.ResolveRef(slot.childRef); resolved != nil && resolved.Kind == reflection.KindAny {
				expected = "any"
			}
			body.WriteString("if (!(" + namedPropertyInTest(slot.name, v) + ")) throw utl.serializationError(" + jsquote.Single(expected) + ");")
			body.WriteString(dst + " = " + accessor + ";")
		} else {
			body.WriteString("let " + elVar + " = " + accessor + ";" + terminated(childRT.Code) + dst + " = " + elVar + ";")
		}
	}

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.WriteString("if (!(" + strictObjectKeyAssertion(rt, ctx) + ")) throw utl.validationError('never');")
	}

	body.WriteString(v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitIndexSigParseLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string) (string, bool) {
	type compiledSig struct {
		keyRegexVar string
		elVar       string
		childRT     RTCode
		synthetic   bool
	}
	var realPatterned []compiledSig
	var realUnpatterned []compiledSig
	var syntheticPatterned []compiledSig

	for _, sig := range signatures {
		synthetic := isSyntheticPatternPropSig(sig)
		keyRegexVar := indexSignatureKeyRegexVar(sig, ctx)
		elVar, childRT, ok := compileParseChild(ctx, sig.Child, "el")
		if !ok {
			return "", false
		}
		item := compiledSig{keyRegexVar: keyRegexVar, elVar: elVar, childRT: childRT, synthetic: synthetic}
		switch {
		case synthetic:
			syntheticPatterned = append(syntheticPatterned, item)
		case keyRegexVar == "":
			realUnpatterned = append(realUnpatterned, item)
		default:
			realPatterned = append(realPatterned, item)
		}
	}

	accessor := v + "[" + keyVar + "]"
	dst := rVar + "[" + keyVar + "]"
	emitAssign := func(item compiledSig) string {
		if item.childRT.Code == "" {
			return dst + " = " + accessor + ";"
		}
		return "let " + item.elVar + " = " + accessor + ";" + terminated(item.childRT.Code) + dst + " = " + item.elVar + ";"
	}
	emitSyntheticArm := func(item compiledSig) string {
		assign := emitAssign(item)
		if item.childRT.Code != "" {
			errVar := ctx.NextLocalVar("e")
			assign = "try {" + assign + "} catch (" + errVar + ") {if (" + errVar + " && " + errVar + ".name === 'SerializationError' && " + errVar + ".expected === 'safe property name') throw " + errVar + "; throw utl.validationError('object');}"
		}
		return "if (" + item.keyRegexVar + ".test(" + keyVar + ")) {" + assign + " continue;}"
	}

	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	body.WriteString("if (" + unsafeKeyCheck(keyVar) + ") throw utl.serializationError('safe property name');")
	body.WriteString(skipCode)

	switch {
	case len(realUnpatterned) > 0:
		for _, item := range realPatterned {
			body.WriteString("if (" + item.keyRegexVar + ".test(" + keyVar + ")) {" + emitAssign(item) + " continue;}")
		}
		if realUnpatterned[0].childRT.Code == "" {
			for _, item := range syntheticPatterned {
				body.WriteString(emitSyntheticArm(item))
			}
		}
		body.WriteString(emitAssign(realUnpatterned[0]))
	case len(realPatterned) > 0:
		for _, item := range realPatterned {
			body.WriteString("if (" + item.keyRegexVar + ".test(" + keyVar + ")) {" + emitAssign(item) + " continue;}")
		}
		body.WriteString("throw utl.validationError('never');")
	default:
		for _, item := range syntheticPatterned {
			body.WriteString(emitSyntheticArm(item))
		}
		body.WriteString(dst + " = " + accessor + ";")
	}

	body.WriteString("}")
	return body.String(), true
}

func compileParseChild(ctx *EmitContext, child *reflection.RunType, prefix string) (string, RTCode, bool) {
	if child == nil {
		return "", RTCode{}, true
	}
	varName := ctx.NextLocalVar(prefix)
	ctx.SetChildAccessor(varName)
	rtCode := ctx.CompileChild(child, CodeS)
	ctx.SetChildAccessor("")
	return varName, rtCode, rtCode.Type != CodeNS
}

func emitArrayParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	rVar := ctx.NextLocalVar("r")
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileParseChild(ctx, rt.Child, "el")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('array');")
	body.WriteString("const " + rVar + " = new Array(" + v + ".length);")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childRT.Code == "" {
		body.WriteString(rVar + "[" + iVar + "] = " + v + "[" + iVar + "];")
	} else {
		body.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
		body.WriteString(terminated(childRT.Code))
		body.WriteString(rVar + "[" + iVar + "] = " + elVar + ";")
	}
	body.WriteString("}" + v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{
			Code: "if (!Array.isArray(" + v + ") || " + v + ".length !== 0) throw utl.serializationError('tuple');" + v + " = [];",
			Type: CodeS,
		}
	}
	members := tupleMembers(rt, ctx)
	restIndex := tupleRestIndex(members)
	reshaped := hasReshapedTupleMember(members, ctx)
	rVar := ctx.NextLocalVar("r")

	var body strings.Builder
	var restVar string
	if reshaped {
		guard := "!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(members))
		if restIndex >= 0 {
			guard += " || !Array.isArray(" + v + "[" + strconv.Itoa(restIndex) + "])"
		}
		body.WriteString("if (" + guard + ") throw utl.serializationError('tuple');")
		if restIndex >= 0 {
			restVar = ctx.NextLocalVar("rest")
			body.WriteString("const " + restVar + " = " + v + "[" + strconv.Itoa(restIndex) + "];")
			body.WriteString("const " + rVar + " = new Array(" + strconv.Itoa(len(members)-1) + " + " + restVar + ".length);")
		} else {
			body.WriteString("const " + rVar + " = new Array(" + strconv.Itoa(len(members)) + ");")
		}
	} else {
		body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('tuple');")
		if restIndex < 0 {
			body.WriteString("if (" + v + ".length > " + strconv.Itoa(len(rt.Children)) + ") throw utl.serializationError('tuple');")
		}
		body.WriteString("const " + rVar + " = new Array(" + v + ".length);")
	}

	for _, member := range members {
		slotCode, ok := emitTupleMemberSlotParse(member, ctx, v, rVar, restVar, reshaped)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString(slotCode)
	}
	body.WriteString(v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitTupleMemberSlotParse(member *reflection.RunType, ctx *EmitContext, v, rVar, restVar string, reshaped bool) (string, bool) {
	idxLit := positionStr(member)
	if member.Child == nil {
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := "if (" + v + "[" + idxLit + "] !== undefined) throw utl.serializationError('undefined');"
		if reshaped {
			return check + rVar + "[" + idxLit + "] = undefined;", true
		}
		return check + "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = undefined;}", true
	}
	if isRestTupleMember(member) {
		iVar := ctx.NextLocalVar("i")
		elVar, childRT, ok := compileParseChild(ctx, member.Child, "el")
		if !ok {
			return "", false
		}
		start, src, dstIdx := idxLit, v, iVar
		if reshaped {
			start, src, dstIdx = "0", restVar, idxLit+" + "+iVar
		}
		var loop strings.Builder
		loop.WriteString("for (let " + iVar + " = " + start + "; " + iVar + " < " + src + ".length; " + iVar + "++) {")
		if childRT.Code == "" {
			loop.WriteString(rVar + "[" + dstIdx + "] = " + src + "[" + iVar + "];")
		} else {
			loop.WriteString("let " + elVar + " = " + src + "[" + iVar + "];")
			loop.WriteString(terminated(childRT.Code))
			loop.WriteString(rVar + "[" + dstIdx + "] = " + elVar + ";")
		}
		loop.WriteString("}")
		return loop.String(), true
	}

	elVar, childRT, ok := compileParseChild(ctx, member.Child, "el")
	if !ok {
		return "", false
	}
	if member.Optional {
		marker := "null"
		if ctx.FixedTuples() {
			marker = absentMarkerOf(member.Child, ctx)
		}
		var inner string
		if childRT.Code == "" {
			inner = "const " + elVar + " = " + v + "[" + idxLit + "];" + rVar + "[" + idxLit + "] = " + elVar + " === " + marker + " ? undefined : " + elVar + ";"
		} else {
			inner = "let " + elVar + " = " + v + "[" + idxLit + "];" +
				"if (" + elVar + " === " + marker + " || " + elVar + " === undefined) {" + rVar + "[" + idxLit + "] = undefined;} else {" +
				terminated(childRT.Code) + rVar + "[" + idxLit + "] = " + elVar + ";}"
		}
		if reshaped {
			return inner, true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + inner + "}", true
	}
	if childRT.Code == "" {
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	return "let " + elVar + " = " + v + "[" + idxLit + "];" + terminated(childRT.Code) + rVar + "[" + idxLit + "] = " + elVar + ";", true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	itemType := setItemType(rt, ctx)
	sVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileParseChild(ctx, itemType, "el")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('set');")
	body.WriteString("const " + sVar + " = new Set();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childRT.Code == "" {
		body.WriteString(sVar + ".add(" + v + "[" + iVar + "]);")
	} else {
		body.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
		body.WriteString(terminated(childRT.Code))
		body.WriteString(sVar + ".add(" + elVar + ");")
	}
	body.WriteString("}" + v + " = " + sVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	mVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("e")
	kVar, keyRT, ok := compileParseChild(ctx, keyType, "k")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	valVar, valRT, ok := compileParseChild(ctx, valueType, "val")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}

	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('map');")
	body.WriteString("const " + mVar + " = new Map();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.WriteString("const " + entryVar + " = " + v + "[" + iVar + "];")
	body.WriteString("if (!Array.isArray(" + entryVar + ") || " + entryVar + ".length !== 2) throw utl.serializationError('tuple');")
	keyExpr := entryVar + "[0]"
	if keyRT.Code != "" {
		body.WriteString("let " + kVar + " = " + entryVar + "[0];")
		body.WriteString(terminated(keyRT.Code))
		keyExpr = kVar
	}
	valExpr := entryVar + "[1]"
	if valRT.Code != "" {
		body.WriteString("let " + valVar + " = " + entryVar + "[1];")
		body.WriteString(terminated(valRT.Code))
		valExpr = valVar
	}
	body.WriteString(mVar + ".set(" + keyExpr + ", " + valExpr + ");")
	body.WriteString("}" + v + " = " + mVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok {
			panic(fmt.Sprintf("typefns: parse bigint literal expected decimal string, got %T", rt.Literal))
		}
		if !IsDecimalInteger(decimal) {
			panic(fmt.Sprintf("typefns: parse bigint literal %q is not a decimal integer", decimal))
		}
		re := bigintWireRegexVar(ctx)
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('literal');" +
				"if (!" + re + ".test(" + v + ")) throw utl.validationError('literal');" +
				v + " = BigInt(" + v + ");" +
				"if (" + v + " !== " + decimal + "n) throw utl.serializationError('literal');",
			Type: CodeS,
		}
	case litSymbol:
		return RTCode{Code: "", Type: CodeNS}
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse literal emit: %v", err))
		}
		return RTCode{
			Code: "if (" + v + " !== " + lit + ") throw utl.serializationError('literal');",
			Type: CodeS,
		}
	}
}

func emitEnumParse(rt *reflection.RunType, v string) RTCode {
	if len(rt.Values) == 0 {
		return RTCode{Code: "throw utl.serializationError('enum');", Type: CodeS}
	}
	parts := make([]string, 0, len(rt.Values))
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse enum emit: %v", err))
		}
		parts = append(parts, v+" === "+lit)
	}
	return RTCode{
		Code: "if (!(" + strings.Join(parts, " || ") + ")) throw utl.serializationError('enum');",
		Type: CodeS,
	}
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'string') throw utl.serializationError('templateLiteral');"
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return RTCode{Code: code, Type: CodeS}
	}
	reVar := ctx.NextLocalVar("reTL")
	if !ctx.HasContextItem(reVar) {
		ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
	}
	return RTCode{
		Code: code + "if (!" + reVar + ".test(" + v + ")) throw utl.validationError('templateLiteral');",
		Type: CodeS,
	}
}
