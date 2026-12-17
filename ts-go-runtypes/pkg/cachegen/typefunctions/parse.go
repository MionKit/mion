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

type parseStrategy int

const (
	parseStrategyClone parseStrategy = iota
	parseStrategyMutate
	parseStrategyCompact
)

// ParseEmitter emits fused wire decode + validate bodies across clone, mutate, and compact strategies.
// baseOnly is a union group's base parse: no post-constraints, constrained children parsed inline (emitParseBase).
type ParseEmitter struct {
	strategy parseStrategy
	baseOnly bool
}

// ParseStrictEmitter enforces `checkUnknowns: true`.
type ParseStrictEmitter struct{ ParseEmitter }

func (ParseStrictEmitter) ChecksUnknownKeys() {}

// ParseUnionKeysEmitter enforces `checkUnionUnknowns: true`.
type ParseUnionKeysEmitter struct{ ParseEmitter }

func (ParseUnionKeysEmitter) ChecksUnionMemberKeys() {}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports lets unsupported kinds reach EmitVisitor's CodeNS so they compile to alwaysThrow.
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
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Vλl, "")
	}
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (ParseEmitter) EmitCircularGuard(fcpAlias, skeletonConst string) string {
	return "const cyR=" + fcpAlias + "(v," + skeletonConst + ");if(cyR)throw utl.circularError(cyR);"
}

func (emitter ParseEmitter) usesWireCircularSkeleton() bool {
	return emitter.strategy == parseStrategyCompact
}

func (ParseEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (ParseEmitter) ReturnName() string { return "v" }

// typedWire reports a typed-input parse, which takes the typed-wire walk and applies its own post-checks.
func (emitter ParseEmitter) typedWire(ctx *EmitContext) bool {
	return !emitter.baseOnly && ctx.TypedInput() && emitter.strategy != parseStrategyMutate
}

// childCompiler compiles a child: through the walker, or inline through the base walk when baseOnly.
func (emitter ParseEmitter) childCompiler() parseChildCompiler {
	if emitter.baseOnly {
		return compileParseBaseChild(emitter.strategy)
	}
	return compileParseChild
}

// EmitConstraints appends the node's format, contains, patternProperties and propertyNames checks to base.
func (emitter ParseEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if rt == nil || emitter.typedWire(ctx) {
		return base
	}
	return applyParsePostConstraints(rt, ctx, base)
}

func emitFormatValidateCheck(rt *reflection.RunType, ctx *EmitContext, targetExpr string) string {
	if rt.FormatAnnotation == nil {
		return ""
	}
	emitter, ok := formats.LookupForRunType(rt)
	if !ok {
		return ""
	}
	if validator, ok := emitter.(formats.ParamValidator); ok {
		for _, msg := range validator.ValidateParams(rt.FormatAnnotation) {
			ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
		}
	}
	return ctx.emitFormat(rt, func() string { return emitter.EmitValidateCheck(rt.FormatAnnotation, targetExpr, ctx) })
}

func emitContainsContradictions(rt *reflection.RunType, ctx *EmitContext) {
	for _, msg := range containsContradictions(rt) {
		ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
	}
}

func resolveParseContainsChild(ctx *EmitContext, containsCheck *reflection.ContainsCheck) *reflection.RunType {
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("parse: unresolvable contains child — dropping it would silently weaken validation")
	}
	return resolved
}

func resolveParsePropNamesChild(ctx *EmitContext, propNames *reflection.RunType) *reflection.RunType {
	resolved := ctx.ResolveRef(propNames)
	if resolved == nil {
		panic("parse: unresolvable propertyNames child — dropping it would silently weaken validation")
	}
	return resolved
}

func applyParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if base.Type == CodeS && rt.FormatAnnotation != nil {
		if valCheck := emitFormatValidateCheck(rt, ctx, ctx.Vλl); valCheck != "" {
			base.Code = terminated(base.Code) + "if (!(" + valCheck + ")) " + throwInvalidAt(rt.FormatAnnotation.Name, ctx.Vλl)
		}
	}
	if base.Type == CodeS && len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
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
	resolved := resolveParseContainsChild(ctx, containsCheck)
	loop := containsLoop(ctx, rt)
	boundsFail := func(countExpr string) string {
		cond := countExpr + " < " + formats.FormatNumber(containsCheck.Min)
		if containsCheck.Max >= 0 {
			cond += " || " + countExpr + " > " + formats.FormatNumber(containsCheck.Max)
		}
		return "if (" + cond + ") " + throwInvalidAt(loop.expected, ctx.Vλl)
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
		return "for (const " + kVar + " in " + ctx.Vλl + ") {if (" + reVar + ".test(" + kVar + ")) " + throwInvalidAt("object", ctx.Vλl+"["+kVar+"]") + "}"
	}
	return "for (const " + kVar + " in " + ctx.Vλl + ") {if (" + reVar + ".test(" + kVar + ") && !(" + matchExpr + ")) " + throwInvalidAt("object", ctx.Vλl+"["+kVar+"]") + "}"
}

func emitParsePropNamesCheck(ctx *EmitContext, propNames *reflection.RunType) string {
	resolved := resolveParsePropNamesChild(ctx, propNames)
	kVar := ctx.NextLocalVar("pk")
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, kVar)
	if noop {
		return ""
	}
	throwBadKey := throwBadKeyAt(resolved, ctx.Vλl+"["+kVar+"]")
	if !supported {
		return "for (const " + kVar + " in " + ctx.Vλl + ") {" + throwBadKey + "}"
	}
	return "for (const " + kVar + " in " + ctx.Vλl + ") {if (!(" + matchExpr + ")) " + throwBadKey + "}"
}

// throwBadKeyAt reports a key refused by propertyNames at that key: the key is always a string, never its value.
func throwBadKeyAt(keyType *reflection.RunType, accessor string) string {
	expected := "string"
	if keyType.FormatAnnotation != nil {
		expected = keyType.FormatAnnotation.Name
	}
	return "throw utl.invalid(" + jsquote.Single(expected) + "," + pathPlaceholder(accessor) + ",'string');"
}

func (emitter ParseEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	if emitter.typedWire(ctx) {
		return emitTypedWireParse(rt, ctx)
	}
	v := ctx.Vλl
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindString:
		return RTCode{Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v), Type: CodeS}

	case reflection.KindBoolean:
		return RTCode{Code: "if (typeof " + v + " !== 'boolean') " + throwInvalidAt("boolean", v), Type: CodeS}

	case reflection.KindNull:
		return RTCode{Code: "if (" + v + " !== null) " + throwInvalidAt("null", v), Type: CodeS}

	case reflection.KindUndefined, reflection.KindVoid:
		return RTCode{Code: v + " = undefined;", Type: CodeS}

	case reflection.KindNumber:
		return emitNumberParse(ctx, v)

	case reflection.KindBigInt:
		return emitBigIntParse(ctx, v)

	case reflection.KindObjectLiteral:
		return emitObjectParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
		// Consumed inline by emitObjectParse.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindClass:
		return emitClassParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindLiteral:
		return emitLiteralParse(rt, ctx, v)

	case reflection.KindEnum:
		return emitEnumParse(rt, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralParse(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindTuple:
		return emitTupleParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindTupleMember:
		// Consumed inline by emitTupleParse.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindObject:
		return RTCode{Code: "if (!" + objectGuard(v, "") + ") " + throwInvalidAt("object", v), Type: CodeS}

	case reflection.KindIntersection:
		// Intersections are resolved at the checker layer; defensive noop matches restore/validate.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindUnion:
		return emitUnionParse(rt, ctx, v, emitter.strategy)

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

func emitNumberParse(ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'number') " + throwInvalidAt("number", v)
	switch ctx.NumberMode() {
	case constants.NumberModeTypeof:
		// typeof accepts NaN and ±Infinity.
	case constants.NumberModeNotNaN:
		code += "if (Number.isNaN(" + v + ")) " + throwInvalidAt("number", v)
	default:
		code += "if (!Number.isFinite(" + v + ")) " + throwInvalidAt("number", v)
	}
	return RTCode{Code: code, Type: CodeS}
}

func emitBigIntParse(ctx *EmitContext, v string) RTCode {
	re := bigintWireRegexVar(ctx)
	return RTCode{
		Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("bigint", v) +
			v + " = BigInt(" + v + ");",
		Type: CodeS,
	}
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
				v + " = " + info.Builtin + ".from(" + v + ");",
			Type: CodeS,
		}
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
				"const " + dVar + " = new Date(" + v + ");" +
				"if (Number.isNaN(" + dVar + ".getTime())) " + throwInvalidAt("date", v) +
				v + " = " + dVar + ";",
			Type: CodeS,
		}
	case reflection.SubKindUrl:
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
				v + " = new URL(" + v + ");",
			Type: CodeS,
		}
	case reflection.SubKindSet:
		return emitSetParse(rt, ctx, v, compileChild)
	case reflection.SubKindMap:
		return emitMapParse(rt, ctx, v, compileChild)
	case reflection.SubKindNone:
		return wrapParseWithClassSerializer(rt, ctx, v, emitObjectParse(rt, ctx, v, strategy, compileChild))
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
	registration, scriptcReg := scriptcClassReg(rt, ctx)
	className := registryClassName(rt, ctx)
	if !scriptcReg && className == "" {
		return structural
	}
	if scriptcReg && !registration.HasSerialize {
		return scriptcClassRestore(rt, ctx, registration, v, structural.Code)
	}
	validateOp := "validate"
	if ctx.ChecksUnknownKeys() {
		validateOp = "validateStrict"
	}
	validateHash := ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID
	ctx.registerRTLookup(validateHash)
	invalid := "!(" + validateHash + "?.fn(" + v + ") ?? true)"
	if scriptcReg {
		return RTCode{Code: scriptcClassRebuild(rt, registration, v, "") + ";if (" + invalid + ") " + throwInvalidAt("object", v), Type: CodeS}
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	rebuild := classRebuild(rt, ctx, csVar, v) + ";if (" + csVar + ".serialize && " + invalid + ") " + throwInvalidAt("object", v)
	return RTCode{Code: decl + ";" + structuralUnlessSerialize(csVar, structural.Code) + "if (" + csVar + ") {" + rebuild + "}", Type: CodeS}
}

func isSyntheticPatternPropSig(sig *reflection.RunType) bool {
	for _, flag := range sig.Flags {
		if strings.HasPrefix(flag, patternKeyFlag) {
			return true
		}
	}
	return false
}

type parseChildCompiler func(ctx *EmitContext, child *reflection.RunType, prefix string) (string, RTCode, bool)

func emitObjectParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if strategy == parseStrategyCompact && !wireCompactKeyed(rt, ctx) {
		return emitCompactObjectParse(rt, ctx, v, compileChild)
	}
	return emitKeyedObjectParse(rt, ctx, v, strategy == parseStrategyMutate, compileChild)
}

func emitCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v string, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(slots)) + ") " + throwInvalidAt("object", v))
	singlePass := canTypeRestoreObject(rt, ctx)
	if !singlePass {
		body.WriteString("const " + rVar + " = {};")
	}
	var reqPrologue, optWrites strings.Builder
	var reqEntries []string
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		elVar, childRT, ok := compileChild(ctx, slot.childRef, "el")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if slot.optional {
			if childRT.Code == "" {
				optDst.WriteString("const " + elVar + " = " + accessor + ";if (" + elVar + " !== " + slot.placeholder + " && " + elVar + " !== undefined) {" + dst + " = " + brandValue(slot.childRef, elVar, ctx) + ";}")
			} else {
				optDst.WriteString("let " + elVar + " = " + accessor + ";if (" + elVar + " !== " + slot.placeholder + " && " + elVar + " !== undefined) {" + terminated(childRT.Code) + dst + " = " + brandValue(slot.childRef, elVar, ctx) + ";}")
			}
			continue
		}
		if !singlePass {
			if childRT.Code == "" {
				body.WriteString(dst + " = " + accessor + ";")
			} else {
				body.WriteString("let " + elVar + " = " + accessor + ";" + terminated(childRT.Code) + dst + " = " + elVar + ";")
			}
			continue
		}
		if childRT.Code == "" {
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, accessor, ctx))
		} else {
			reqPrologue.WriteString("let " + elVar + " = " + accessor + ";" + terminated(childRT.Code))
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, elVar, ctx))
		}
	}
	if singlePass {
		body.WriteString(reqPrologue.String())
		body.WriteString("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreObjectInitCast(rt, ctx) + ";")
		body.WriteString(optWrites.String())
	}
	body.WriteString(v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitKeyedObjectParse(rt *reflection.RunType, ctx *EmitContext, v string, mutate bool, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}

	reportIndexDrops(rt, ctx)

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

	rVar := v
	if !mutate {
		rVar = ctx.NextLocalVar("r")
	}
	var body strings.Builder

	guard := unknownKeysObjectGuard(v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard += " && Object.prototype.toString.call(" + v + ") === '[object Object]'"
	}
	body.WriteString("if (!(" + guard + ")) " + throwInvalidAt("object", v))

	singlePass := !mutate && canTypeRestoreObject(rt, ctx)
	if !singlePass {
		if !mutate {
			body.WriteString("const " + rVar + " = {};")
		}
		if len(signatures) > 0 {
			keyVar := ctx.NextLocalVar("k")
			loop, ok := emitIndexSigParseLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), mutate)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			body.WriteString(loop)
		}
	}

	var reqPrologue, optWrites strings.Builder
	var reqEntries []string
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for _, slot := range slots {
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
		elVar, childRT, ok := compileChild(ctx, slot.childRef, "el")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if slot.optional {
			if mutate && childRT.Code == "" {
				continue
			}
			var inner string
			if childRT.Code == "" {
				inner = dst + " = " + brandValue(slot.childRef, accessor, ctx) + ";"
			} else {
				inner = "let " + elVar + " = " + accessor + ";" + terminated(childRT.Code) + dst + " = " + brandValue(slot.childRef, elVar, ctx) + ";"
			}
			optDst.WriteString("if (" + namedPropertyPresenceTest(slot.name, v, accessor) + ") {" + inner + "}")
			continue
		}
		if childRT.Code == "" {
			read := requiredAnyRead(slot.name, v, accessor)
			switch {
			case singlePass:
				reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, read, ctx))
			case mutate:
				body.WriteString("if (!(" + namedPropertyInTest(slot.name, v) + ")) " + dst + " = undefined;")
			default:
				body.WriteString(dst + " = " + read + ";")
			}
			continue
		}
		if singlePass {
			reqPrologue.WriteString("let " + elVar + " = " + accessor + ";" + terminated(childRT.Code))
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, elVar, ctx))
		} else {
			body.WriteString("let " + elVar + " = " + accessor + ";" + terminated(childRT.Code) + dst + " = " + elVar + ";")
		}
	}

	if singlePass {
		body.WriteString(reqPrologue.String())
		body.WriteString("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreObjectInitCast(rt, ctx) + ";")
		body.WriteString(optWrites.String())
	}

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.WriteString("if (!(" + strictWireKeyAssertion(rt, ctx) + ")) " + throwInvalidAt("never", v))
	}

	if !mutate {
		body.WriteString(v + " = " + rVar + ";")
	}
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitIndexSigParseLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string, mutate bool) (string, bool) {
	type compiledSig struct {
		keyGuard  string
		elVar     string
		childRT   RTCode
		synthetic bool
	}
	var realGuarded []compiledSig
	var realUnpatterned []compiledSig
	var syntheticPatterned []compiledSig

	for _, sig := range signatures {
		synthetic := isSyntheticPatternPropSig(sig)
		keyGuard := indexSignatureKeyGuard(sig, ctx, keyVar)
		elVar, childRT, ok := compileParseChild(ctx, sig.Child, "el")
		if !ok {
			return "", false
		}
		item := compiledSig{keyGuard: keyGuard, elVar: elVar, childRT: childRT, synthetic: synthetic}
		switch {
		case synthetic:
			syntheticPatterned = append(syntheticPatterned, item)
		case keyGuard == "":
			realUnpatterned = append(realUnpatterned, item)
		default:
			realGuarded = append(realGuarded, item)
		}
	}

	accessor := v + "[" + keyVar + "]"
	dst := rVar + "[" + keyVar + "]"
	emitAssign := func(item compiledSig) string {
		if item.childRT.Code == "" {
			if mutate {
				return ""
			}
			return dst + " = " + accessor + ";"
		}
		return "let " + item.elVar + " = " + accessor + ";" + terminated(item.childRT.Code) + dst + " = " + item.elVar + ";"
	}
	emitGuardedArm := func(item compiledSig) string {
		return "if (" + item.keyGuard + ") {" + emitAssign(item) + " continue;}"
	}

	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	body.WriteString(unsafeKeyThrow(keyVar))
	body.WriteString(skipCode)

	switch {
	case len(realUnpatterned) > 0:
		for _, item := range realGuarded {
			body.WriteString(emitGuardedArm(item))
		}
		if realUnpatterned[0].childRT.Code == "" {
			for _, item := range syntheticPatterned {
				body.WriteString(emitGuardedArm(item))
			}
		}
		body.WriteString(emitAssign(realUnpatterned[0]))
	case len(realGuarded) > 0:
		for _, item := range realGuarded {
			body.WriteString(emitGuardedArm(item))
		}
		body.WriteString(throwInvalidAt("never", v))
	default:
		for _, item := range syntheticPatterned {
			body.WriteString(emitGuardedArm(item))
		}
		if !mutate {
			body.WriteString(dst + " = " + accessor + ";")
		}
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

func emitArrayParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	mutate := strategy == parseStrategyMutate
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileChild(ctx, rt.Child, "el")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	if mutate {
		if childRT.Code != "" {
			body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
			body.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
			body.WriteString(terminated(childRT.Code))
			body.WriteString(v + "[" + iVar + "] = " + elVar + ";}")
		}
		return RTCode{Code: body.String(), Type: CodeS}
	}
	rVar := ctx.NextLocalVar("r")
	body.WriteString("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + v + ".length);")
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

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	mutate := strategy == parseStrategyMutate
	if len(rt.Children) == 0 {
		code := "if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v) + "if (" + v + ".length !== 0) " + throwInvalidAt("tuple", v)
		if !mutate {
			code += v + " = [];"
		}
		return RTCode{Code: code, Type: CodeS}
	}
	tuple := wireTupleOf(rt, ctx)
	restIndex := tuple.RestIndex
	reshaped := tuple.Reshaped()
	rVar := v
	if !mutate {
		rVar = ctx.NextLocalVar("r")
	}

	var body strings.Builder
	var restVar string
	if reshaped {
		body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
		refused := v + ".length !== " + strconv.Itoa(len(tuple.Slots))
		if restIndex >= 0 {
			refused += " || !Array.isArray(" + v + "[" + strconv.Itoa(restIndex) + "])"
		}
		body.WriteString("if (" + refused + ") throw new Error(" + tupleWireErrorVar(ctx) + ");")
		if restIndex >= 0 {
			restVar = ctx.NextLocalVar("rest")
			body.WriteString("const " + restVar + " = " + v + "[" + strconv.Itoa(restIndex) + "];")
			if !mutate {
				body.WriteString("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + strconv.Itoa(len(tuple.Slots)-1) + " + " + restVar + ".length);")
			}
		} else if !mutate {
			body.WriteString("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + strconv.Itoa(len(tuple.Slots)) + ");")
		}
	} else {
		body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
		if restIndex < 0 {
			// A short array of required members is a wrong tuple, as the typed body and scriptc report it.
			lengthCheck := v + ".length > " + strconv.Itoa(len(rt.Children))
			if tuple.AllRequired() {
				lengthCheck = v + ".length !== " + strconv.Itoa(len(tuple.Slots))
			}
			body.WriteString("if (" + lengthCheck + ") " + throwInvalidAt("tuple", v))
		} else if lengthFails := tuple.LengthFails(v); lengthFails != "" {
			body.WriteString("if (" + lengthFails + ") " + throwInvalidAt("tuple", v))
		}
		if !mutate {
			body.WriteString("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + v + ".length);")
		}
	}

	for _, slot := range tuple.Slots {
		slotCode, ok := emitTupleMemberSlotParseWith(tuple, slot, ctx, v, rVar, restVar, reshaped, mutate, compileChild)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString(slotCode)
	}
	if mutate {
		if reshaped && restIndex >= 0 {
			iVar := ctx.NextLocalVar("i")
			body.WriteString(v + ".pop();for (let " + iVar + " = 0; " + iVar + " < " + restVar + ".length; " + iVar + "++) " + v + ".push(" + restVar + "[" + iVar + "]);")
		}
	} else {
		body.WriteString(v + " = " + rVar + ";")
	}
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitTupleMemberSlotParseWith(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v, rVar, restVar string, reshaped, mutate bool, compileChild parseChildCompiler) (string, bool) {
	member := slot.Member
	idxLit := tuple.Index(member, v)
	if member.Child == nil {
		if mutate {
			return "", true
		}
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := "if (" + v + "[" + idxLit + "] !== undefined) " + throwInvalidAt("undefined", v+"["+idxLit+"]")
		if mutate {
			return check, true
		}
		if reshaped {
			return check + rVar + "[" + idxLit + "] = undefined;", true
		}
		return check + "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = undefined;}", true
	}
	if slot.Role == slotRest {
		iVar := ctx.NextLocalVar("i")
		elVar, childRT, ok := compileChild(ctx, member.Child, "el")
		if !ok {
			return "", false
		}
		if mutate && childRT.Code == "" {
			return "", true
		}
		start, end, src, dst, dstIdx := idxLit, tuple.RestEnd(v), v, rVar, iVar
		if reshaped {
			if mutate {
				start, end, src, dst, dstIdx = "0", restVar+".length", restVar, restVar, iVar
			} else {
				start, end, src, dst, dstIdx = "0", restVar+".length", restVar, rVar, idxLit+" + "+iVar
			}
		}
		var loop strings.Builder
		loop.WriteString("for (let " + iVar + " = " + start + "; " + iVar + " < " + end + "; " + iVar + "++) {")
		if childRT.Code == "" {
			loop.WriteString(dst + "[" + dstIdx + "] = " + src + "[" + iVar + "];")
		} else {
			loop.WriteString("let " + elVar + " = " + src + "[" + iVar + "];")
			loop.WriteString(terminated(childRT.Code))
			loop.WriteString(dst + "[" + dstIdx + "] = " + elVar + ";")
		}
		loop.WriteString("}")
		return loop.String(), true
	}

	elVar, childRT, ok := compileChild(ctx, member.Child, "el")
	if !ok {
		return "", false
	}
	if slot.Role == slotOptional {
		marker := slot.Absent
		var inner string
		if childRT.Code == "" {
			if mutate {
				inner = "if (" + v + "[" + idxLit + "] === " + marker + ") {" + v + "[" + idxLit + "] = undefined;}"
			} else {
				inner = "const " + elVar + " = " + v + "[" + idxLit + "];" + rVar + "[" + idxLit + "] = " + elVar + " === " + marker + " ? undefined : " + elVar + ";"
			}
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
		if mutate {
			return "", true
		}
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	return "let " + elVar + " = " + v + "[" + idxLit + "];" + terminated(childRT.Code) + rVar + "[" + idxLit + "] = " + elVar + ";", true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v string, compileChild parseChildCompiler) RTCode {
	itemType := setItemType(rt, ctx)
	sVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileChild(ctx, itemType, "el")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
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

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v string, compileChild parseChildCompiler) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	mVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("e")
	kVar, keyRT, ok := compileChild(ctx, keyType, "k")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	valVar, valRT, ok := compileChild(ctx, valueType, "val")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}

	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.WriteString("const " + mVar + " = new Map();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.WriteString("const " + entryVar + " = " + v + "[" + iVar + "];")
	body.WriteString("if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) + "if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar))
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
			Code: "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
				"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("literal", v) +
				v + " = BigInt(" + v + ");" +
				"if (" + v + " !== " + decimal + "n) " + throwInvalidAt("literal", v),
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
			Code: "if (" + v + " !== " + lit + ") " + throwInvalidAt("literal", v),
			Type: CodeS,
		}
	}
}

func emitEnumParse(rt *reflection.RunType, v string) RTCode {
	if len(rt.Values) == 0 {
		return RTCode{Code: throwInvalidAt("enum", v), Type: CodeS}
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
		Code: "if (!(" + strings.Join(parts, " || ") + ")) " + throwInvalidAt("enum", v),
		Type: CodeS,
	}
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v)
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return RTCode{Code: code, Type: CodeS}
	}
	reVar := ctx.NextLocalVar("reTL")
	if !ctx.HasContextItem(reVar) {
		ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
	}
	return RTCode{
		Code: code + "if (!" + reVar + ".test(" + v + ")) " + throwInvalidAt("templateLiteral", v),
		Type: CodeS,
	}
}

// strictWireKeyAssertion skips the key count when JSON may have dropped a required key, leaving the count short.
func strictWireKeyAssertion(rt *reflection.RunType, ctx *EmitContext) string {
	if hasDroppableRequiredKey(rt, ctx) {
		return "!(" + callCheckUnknownPropertiesForHas(rt, ctx, false) + ")"
	}
	return strictObjectKeyAssertion(rt, ctx)
}

func hasDroppableRequiredKey(rt *reflection.RunType, ctx *EmitContext) bool {
	for _, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.Optional || member.Child == nil {
			continue
		}
		if (member.Kind == reflection.KindProperty || member.Kind == reflection.KindPropertySignature) && keyMayBeMissing(member.Child, ctx) {
			return true
		}
	}
	return false
}
