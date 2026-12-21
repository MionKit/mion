package typefunctions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
// keyCheck makes the checkUnknowns / checkUnionUnknowns families (families.go).
type ParseEmitter struct {
	strategy parseStrategy
	baseOnly bool
	keyCheck keyCheckMode // read only by FamilyOptions, as ValidateEmitter's
}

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

func (ParseEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (ParseEmitter) ReturnName() string { return "v" }

// childCompiler compiles a child: through the walker, or inline through the base walk when baseOnly.
func (emitter ParseEmitter) childCompiler() parseChildCompiler {
	if emitter.baseOnly {
		return compileParseBaseChild(emitter.strategy)
	}
	return compileParseChild
}

// EmitConstraints appends the node's format, contains, patternProperties and propertyNames checks to base.
func (emitter ParseEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if rt == nil {
		return base
	}
	return applyParsePostConstraints(rt, ctx, base)
}

// emitFormatValidateCheck prints parseFormatCheck, for the union and typed walks still on text.
func emitFormatValidateCheck(rt *reflection.RunType, ctx *EmitContext, targetExpr string) string {
	return parseFormatCheck(rt, ctx, targetExpr).Src()
}

// parseFormatCheck is nil when the node has no format check.
func parseFormatCheck(rt *reflection.RunType, ctx *EmitContext, targetExpr string) *codenode.Node {
	if rt.FormatAnnotation == nil {
		return nil
	}
	emitter, ok := formats.LookupForRunType(rt)
	if !ok {
		return nil
	}
	if validator, ok := emitter.(formats.ParamValidator); ok {
		for _, msg := range validator.ValidateParams(rt.FormatAnnotation) {
			ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
		}
	}
	return ctx.formatValidateCheck(rt, emitter, targetExpr)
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

// applyParsePostConstraints glues each check after a full stop; a base with no check comes back as is.
func applyParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if base.Type != CodeS {
		return base
	}
	code := base
	after := func(check RTCode) { code = joinedCodes([]RTCode{fullStopCode(code), check}, "") }
	if check := parseFormatCheck(rt, ctx, ctx.Vλl); check != nil {
		after(wrapped("if (!(", RTCode{Node: check}, ")) "+throwInvalidAt(rt.FormatAnnotation.Name, ctx.Vλl), CodeS))
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
		for _, containsCheck := range rt.Contains {
			after(textStatements(emitParseContainsCheck(ctx, rt, containsCheck)))
		}
	}
	for _, patternProp := range rt.PatternProps {
		if check := emitParsePatternPropCheck(ctx, patternProp); check != "" {
			after(textStatements(check))
		}
	}
	for _, propNames := range rt.PropNames {
		if check := emitParsePropNamesCheck(ctx, propNames); check != "" {
			after(textStatements(check))
		}
	}
	return code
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
		return RTCode{Type: CodeNS}
	}
	v := ctx.Vλl
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeS}

	case reflection.KindString:
		return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v))

	case reflection.KindBoolean:
		return textStatements("if (typeof " + v + " !== 'boolean') " + throwInvalidAt("boolean", v))

	case reflection.KindNull:
		return textStatements("if (" + v + " !== null) " + throwInvalidAt("null", v))

	case reflection.KindUndefined, reflection.KindVoid:
		return textStatements(v + " = undefined;")

	case reflection.KindNumber:
		return emitNumberParse(ctx, v)

	case reflection.KindBigInt:
		return emitBigIntParse(ctx, v)

	case reflection.KindObjectLiteral:
		return emitObjectParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
		// Consumed inline by emitObjectParse.
		return RTCode{Type: CodeS}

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
		return RTCode{Type: CodeS}

	case reflection.KindObject:
		return textStatements("if (!" + objectGuard(v, "") + ") " + throwInvalidAt("object", v))

	case reflection.KindIntersection:
		// Intersections are resolved at the checker layer; defensive noop matches restore/validate.
		return RTCode{Type: CodeS}

	case reflection.KindUnion:
		return emitUnionParse(rt, ctx, v, emitter.strategy)

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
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
	return textStatements(code)
}

func emitBigIntParse(ctx *EmitContext, v string) RTCode {
	re := bigintWireRegexVar(ctx)
	return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
		"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("bigint", v) +
		v + " = BigInt(" + v + ");")
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			v + " = " + info.Builtin + ".from(" + v + ");")
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			"const " + dVar + " = new Date(" + v + ");" +
			"if (Number.isNaN(" + dVar + ".getTime())) " + throwInvalidAt("date", v) +
			v + " = " + dVar + ";")
	case reflection.SubKindUrl:
		return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			v + " = new URL(" + v + ");")
	case reflection.SubKindSet:
		return emitSetParse(rt, ctx, v, compileChild)
	case reflection.SubKindMap:
		return emitMapParse(rt, ctx, v, compileChild)
	case reflection.SubKindNone:
		return wrapParseWithClassSerializer(rt, ctx, v, emitObjectParse(rt, ctx, v, strategy, compileChild))
	case reflection.SubKindNonSerializable:
		return RTCode{Type: CodeNS}
	default:
		return RTCode{Type: CodeNS}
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
		return scriptcClassRestoreCode(rt, ctx, registration, v, structural)
	}
	validateOp := "validate"
	if ctx.ChecksUnknownKeys() {
		validateOp = "validateStrict"
	}
	validateHash := ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID
	ctx.registerRTLookup(validateHash)
	invalid := "!(" + validateHash + "?.fn(" + v + ") ?? true)"
	if scriptcReg {
		// The handler owns the wire: the structural decode is dropped.
		return wrapped("", scriptcClassRebuildCode(rt, registration, v, RTCode{}), ";if ("+invalid+") "+throwInvalidAt("object", v), CodeS)
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	rebuild := classRebuild(rt, ctx, csVar, v) + ";if (" + csVar + ".serialize && " + invalid + ") " + throwInvalidAt("object", v)
	return wrapped(decl+";", structuralUnlessSerializeCode(csVar, structural), "if ("+csVar+") {"+rebuild+"}", CodeS)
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
		return RTCode{Type: CodeNS}
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	var body, reqPrologue, optWrites codeBuilder
	body.text("if (!Array.isArray(", v, ") || ", v, ".length !== ", strconv.Itoa(len(slots)), ") ", throwInvalidAt("object", v))
	singlePass := canTypeRestoreObject(rt, ctx)
	if !singlePass {
		body.text("const ", rVar, " = {};")
	}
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
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			if childRT.IsEmpty() {
				optDst.text("const ", elVar, " = ", accessor, ";if (", elVar, " !== ", slot.placeholder, " && ", elVar, " !== undefined) {", dst, " = ", brandValue(slot.childRef, elVar, ctx), ";}")
			} else {
				optDst.text("let ", elVar, " = ", accessor, ";if (", elVar, " !== ", slot.placeholder, " && ", elVar, " !== undefined) {")
				optDst.code(fullStopCode(childRT))
				optDst.text(dst, " = ", brandValue(slot.childRef, elVar, ctx), ";}")
			}
			continue
		}
		if !singlePass {
			if childRT.IsEmpty() {
				body.text(dst, " = ", accessor, ";")
			} else {
				body.text("let ", elVar, " = ", accessor, ";")
				body.code(fullStopCode(childRT))
				body.text(dst, " = ", elVar, ";")
			}
			continue
		}
		if childRT.IsEmpty() {
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, accessor, ctx))
		} else {
			reqPrologue.text("let ", elVar, " = ", accessor, ";")
			reqPrologue.code(fullStopCode(childRT))
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, elVar, ctx))
		}
	}
	if singlePass {
		body.code(reqPrologue.done(CodeS))
		body.text("const ", rVar, restoreObjectTypeAnn(rt, ctx), " = {", strings.Join(reqEntries, ","), "}", restoreObjectInitCast(rt, ctx), ";")
		body.code(optWrites.done(CodeS))
	}
	body.text(v, " = ", rVar, ";")
	return body.done(CodeS)
}

func emitKeyedObjectParse(rt *reflection.RunType, ctx *EmitContext, v string, mutate bool, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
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
	var body, reqPrologue, optWrites codeBuilder

	guard := unknownKeysObjectGuard(v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard += " && Object.prototype.toString.call(" + v + ") === '[object Object]'"
	}
	body.text("if (!(", guard, ")) ", throwInvalidAt("object", v))

	singlePass := !mutate && canTypeRestoreObject(rt, ctx)
	if !singlePass {
		if !mutate {
			body.text("const ", rVar, " = {};")
		}
		if len(signatures) > 0 {
			keyVar := ctx.NextLocalVar("k")
			loop, ok := emitIndexSigParseLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar), mutate)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(loop)
		}
	}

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
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			if mutate && childRT.IsEmpty() {
				continue
			}
			if childRT.IsEmpty() {
				write := dst + " = " + brandValue(slot.childRef, accessor, ctx) + ";"
				optDst.text("if (", namedPropertyPresenceTest(slot.name, v, accessor), ") {", write, "}")
				continue
			}
			write := dst + " = " + brandValue(slot.childRef, elVar, ctx) + ";"
			optDst.text("if (", namedPropertyPresenceTest(slot.name, v, accessor), ") {let ", elVar, " = ", accessor, ";")
			optDst.code(fullStopCode(childRT))
			optDst.text(write, "}")
			continue
		}
		if childRT.IsEmpty() {
			read := requiredAnyRead(slot.name, v, accessor)
			switch {
			case singlePass:
				reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, read, ctx))
			case mutate:
				body.text("if (!(", namedPropertyInTest(slot.name, v), ")) ", dst, " = undefined;")
			default:
				body.text(dst, " = ", read, ";")
			}
			continue
		}
		if singlePass {
			reqPrologue.text("let ", elVar, " = ", accessor, ";")
			reqPrologue.code(fullStopCode(childRT))
			reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, elVar, ctx))
		} else {
			body.text("let ", elVar, " = ", accessor, ";")
			body.code(fullStopCode(childRT))
			body.text(dst, " = ", elVar, ";")
		}
	}

	if singlePass {
		body.code(reqPrologue.done(CodeS))
		body.text("const ", rVar, restoreObjectTypeAnn(rt, ctx), " = {", strings.Join(reqEntries, ","), "}", restoreObjectInitCast(rt, ctx), ";")
		body.code(optWrites.done(CodeS))
	}

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.text("if (!(", strictWireKeyAssertion(rt, ctx), ")) ", throwInvalidAt("never", v))
	}

	if !mutate {
		body.text(v, " = ", rVar, ";")
	}
	return body.done(CodeS)
}

func emitIndexSigParseLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string, mutate bool) (RTCode, bool) {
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
			return RTCode{}, false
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
	var body codeBuilder
	writeAssign := func(item compiledSig) {
		if item.childRT.IsEmpty() {
			if !mutate {
				body.text(dst, " = ", accessor, ";")
			}
			return
		}
		body.text("let ", item.elVar, " = ", accessor, ";")
		body.code(fullStopCode(item.childRT))
		body.text(dst, " = ", item.elVar, ";")
	}
	writeGuardedArm := func(item compiledSig) {
		body.text("if (", item.keyGuard, ") {")
		writeAssign(item)
		body.text(" continue;}")
	}

	body.text("for (const ", keyVar, " in ", v, ") {", unsafeKeyThrow(keyVar), skipCode)

	switch {
	case len(realUnpatterned) > 0:
		for _, item := range realGuarded {
			writeGuardedArm(item)
		}
		if realUnpatterned[0].childRT.IsEmpty() {
			for _, item := range syntheticPatterned {
				writeGuardedArm(item)
			}
		}
		writeAssign(realUnpatterned[0])
	case len(realGuarded) > 0:
		for _, item := range realGuarded {
			writeGuardedArm(item)
		}
		body.text(throwInvalidAt("never", v))
	default:
		for _, item := range syntheticPatterned {
			writeGuardedArm(item)
		}
		if !mutate {
			body.text(dst, " = ", accessor, ";")
		}
	}

	body.text("}")
	return body.done(CodeS), true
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
		return RTCode{Type: CodeNS}
	}
	mutate := strategy == parseStrategyMutate
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileChild(ctx, rt.Child, "el")
	if !ok {
		return RTCode{Type: CodeNS}
	}
	var body codeBuilder
	body.text("if (!Array.isArray(", v, ")) ", throwInvalidAt("array", v))
	if mutate {
		if !childRT.IsEmpty() {
			body.text("for (let ", iVar, " = 0; ", iVar, " < ", v, ".length; ", iVar, "++) {")
			body.text("let ", elVar, " = ", v, "[", iVar, "];")
			body.code(fullStopCode(childRT))
			body.text(v, "[", iVar, "] = ", elVar, ";}")
		}
		return body.done(CodeS)
	}
	rVar := ctx.NextLocalVar("r")
	body.text("const ", rVar, ctx.walker.tsAnn(": unknown[]"), " = new Array(", v, ".length);")
	body.text("for (let ", iVar, " = 0; ", iVar, " < ", v, ".length; ", iVar, "++) {")
	if childRT.IsEmpty() {
		body.text(rVar, "[", iVar, "] = ", v, "[", iVar, "];")
	} else {
		body.text("let ", elVar, " = ", v, "[", iVar, "];")
		body.code(fullStopCode(childRT))
		body.text(rVar, "[", iVar, "] = ", elVar, ";")
	}
	body.text("}", v, " = ", rVar, ";")
	return body.done(CodeS)
}

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	mutate := strategy == parseStrategyMutate
	if len(rt.Children) == 0 {
		code := "if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v) + "if (" + v + ".length !== 0) " + throwInvalidAt("tuple", v)
		if !mutate {
			code += v + " = [];"
		}
		return textStatements(code)
	}
	tuple := wireTupleOf(rt, ctx)
	restIndex := tuple.RestIndex
	reshaped := tuple.Reshaped()
	rVar := v
	if !mutate {
		rVar = ctx.NextLocalVar("r")
	}

	var body codeBuilder
	var restVar string
	if reshaped {
		body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
		refused := v + ".length !== " + strconv.Itoa(len(tuple.Slots))
		if restIndex >= 0 {
			refused += " || !Array.isArray(" + v + "[" + strconv.Itoa(restIndex) + "])"
		}
		body.text("if (" + refused + ") throw new Error(" + tupleWireErrorVar(ctx) + ");")
		if restIndex >= 0 {
			restVar = ctx.NextLocalVar("rest")
			body.text("const " + restVar + " = " + v + "[" + strconv.Itoa(restIndex) + "];")
			if !mutate {
				body.text("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + strconv.Itoa(len(tuple.Slots)-1) + " + " + restVar + ".length);")
			}
		} else if !mutate {
			body.text("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + strconv.Itoa(len(tuple.Slots)) + ");")
		}
	} else {
		body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
		if restIndex < 0 {
			// A short array of required members is a wrong tuple, as the typed body and scriptc report it.
			lengthCheck := v + ".length > " + strconv.Itoa(len(rt.Children))
			if tuple.AllRequired() {
				lengthCheck = v + ".length !== " + strconv.Itoa(len(tuple.Slots))
			}
			body.text("if (" + lengthCheck + ") " + throwInvalidAt("tuple", v))
		} else if lengthFails := tuple.LengthFails(v); lengthFails != "" {
			body.text("if (" + lengthFails + ") " + throwInvalidAt("tuple", v))
		}
		if !mutate {
			body.text("const " + rVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + v + ".length);")
		}
	}

	for _, slot := range tuple.Slots {
		slotCode, ok := emitTupleMemberSlotParseWith(tuple, slot, ctx, v, rVar, restVar, reshaped, mutate, compileChild)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.code(slotCode)
	}
	if mutate {
		if reshaped && restIndex >= 0 {
			iVar := ctx.NextLocalVar("i")
			body.text(v + ".pop();for (let " + iVar + " = 0; " + iVar + " < " + restVar + ".length; " + iVar + "++) " + v + ".push(" + restVar + "[" + iVar + "]);")
		}
	} else {
		body.text(v + " = " + rVar + ";")
	}
	return body.done(CodeS)
}

func emitTupleMemberSlotParseWith(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v, rVar, restVar string, reshaped, mutate bool, compileChild parseChildCompiler) (RTCode, bool) {
	member := slot.Member
	idxLit := tuple.Index(member, v)
	if member.Child == nil {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		if reshaped {
			return textStatements(rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];"), true
		}
		return textStatements("if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}"), true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := "if (" + v + "[" + idxLit + "] !== undefined) " + throwInvalidAt("undefined", v+"["+idxLit+"]")
		if mutate {
			return textStatements(check), true
		}
		if reshaped {
			return textStatements(check + rVar + "[" + idxLit + "] = undefined;"), true
		}
		return textStatements(check + "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = undefined;}"), true
	}
	if slot.Role == slotRest {
		iVar := ctx.NextLocalVar("i")
		elVar, childRT, ok := compileChild(ctx, member.Child, "el")
		if !ok {
			return RTCode{Type: CodeNS}, false
		}
		if mutate && childRT.IsEmpty() {
			return RTCode{Type: CodeS}, true
		}
		start, end, src, dst, dstIdx := idxLit, tuple.RestEnd(v), v, rVar, iVar
		if reshaped {
			if mutate {
				start, end, src, dst, dstIdx = "0", restVar+".length", restVar, restVar, iVar
			} else {
				start, end, src, dst, dstIdx = "0", restVar+".length", restVar, rVar, idxLit+" + "+iVar
			}
		}
		var loop codeBuilder
		loop.text("for (let ", iVar, " = ", start, "; ", iVar, " < ", end, "; ", iVar, "++) {")
		if childRT.IsEmpty() {
			loop.text(dst, "[", dstIdx, "] = ", src, "[", iVar, "];")
		} else {
			loop.text("let ", elVar, " = ", src, "[", iVar, "];")
			loop.code(fullStopCode(childRT))
			loop.text(dst, "[", dstIdx, "] = ", elVar, ";")
		}
		loop.text("}")
		return loop.done(CodeS), true
	}

	elVar, childRT, ok := compileChild(ctx, member.Child, "el")
	if !ok {
		return RTCode{Type: CodeNS}, false
	}
	if slot.Role == slotOptional {
		marker := slot.Absent
		var arm codeBuilder
		if !reshaped {
			arm.text("if (", idxLit, " < ", v, ".length) {")
		}
		switch {
		case !childRT.IsEmpty():
			arm.text("let ", elVar, " = ", v, "[", idxLit, "];",
				"if (", elVar, " === ", marker, " || ", elVar, " === undefined) {", rVar, "[", idxLit, "] = undefined;} else {")
			arm.code(fullStopCode(childRT))
			arm.text(rVar, "[", idxLit, "] = ", elVar, ";}")
		case mutate:
			arm.text("if (", v, "[", idxLit, "] === ", marker, ") {", v, "[", idxLit, "] = undefined;}")
		default:
			arm.text("const ", elVar, " = ", v, "[", idxLit, "];", rVar, "[", idxLit, "] = ", elVar, " === ", marker, " ? undefined : ", elVar, ";")
		}
		if !reshaped {
			arm.text("}")
		}
		return arm.done(CodeS), true
	}
	if childRT.IsEmpty() {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		if reshaped {
			return textStatements(rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];"), true
		}
		return textStatements("if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}"), true
	}
	var arm codeBuilder
	arm.text("let ", elVar, " = ", v, "[", idxLit, "];")
	arm.code(fullStopCode(childRT))
	arm.text(rVar, "[", idxLit, "] = ", elVar, ";")
	return arm.done(CodeS), true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v string, compileChild parseChildCompiler) RTCode {
	itemType := setItemType(rt, ctx)
	sVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	elVar, childRT, ok := compileChild(ctx, itemType, "el")
	if !ok {
		return RTCode{Type: CodeNS}
	}
	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.text("const " + sVar + " = new Set();")
	body.text("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childRT.IsEmpty() {
		body.text(sVar + ".add(" + v + "[" + iVar + "]);")
	} else {
		body.text("let " + elVar + " = " + v + "[" + iVar + "];")
		body.code(fullStopCode(childRT))
		body.text(sVar + ".add(" + elVar + ");")
	}
	body.text("}" + v + " = " + sVar + ";")
	return body.done(CodeS)
}

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v string, compileChild parseChildCompiler) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	mVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("e")
	kVar, keyRT, ok := compileChild(ctx, keyType, "k")
	if !ok {
		return RTCode{Type: CodeNS}
	}
	valVar, valRT, ok := compileChild(ctx, valueType, "val")
	if !ok {
		return RTCode{Type: CodeNS}
	}

	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ")) " + throwInvalidAt("array", v))
	body.text("const " + mVar + " = new Map();")
	body.text("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.text("const " + entryVar + " = " + v + "[" + iVar + "];")
	body.text("if (!Array.isArray(" + entryVar + ")) " + throwInvalidAt("array", entryVar) + "if (" + entryVar + ".length !== 2) " + throwInvalidAt("tuple", entryVar))
	keyExpr := entryVar + "[0]"
	if !keyRT.IsEmpty() {
		body.text("let " + kVar + " = " + entryVar + "[0];")
		body.code(fullStopCode(keyRT))
		keyExpr = kVar
	}
	valExpr := entryVar + "[1]"
	if !valRT.IsEmpty() {
		body.text("let " + valVar + " = " + entryVar + "[1];")
		body.code(fullStopCode(valRT))
		valExpr = valVar
	}
	body.text(mVar + ".set(" + keyExpr + ", " + valExpr + ");")
	body.text("}" + v + " = " + mVar + ";")
	return body.done(CodeS)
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
		return textStatements("if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v) +
			"if (!" + re + ".test(" + v + ")) " + throwInvalidAt("literal", v) +
			v + " = BigInt(" + v + ");" +
			"if (" + v + " !== " + decimal + "n) " + throwInvalidAt("literal", v))
	case litSymbol:
		return RTCode{Type: CodeNS}
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse literal emit: %v", err))
		}
		return textStatements("if (" + v + " !== " + lit + ") " + throwInvalidAt("literal", v))
	}
}

func emitEnumParse(rt *reflection.RunType, v string) RTCode {
	if len(rt.Values) == 0 {
		return textStatements(throwInvalidAt("enum", v))
	}
	parts := make([]string, 0, len(rt.Values))
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse enum emit: %v", err))
		}
		parts = append(parts, v+" === "+lit)
	}
	return textStatements("if (!(" + strings.Join(parts, " || ") + ")) " + throwInvalidAt("enum", v))
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'string') " + throwInvalidAt("string", v)
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return textStatements(code)
	}
	reVar := ctx.NextLocalVar("reTL")
	if !ctx.HasContextItem(reVar) {
		ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
	}
	return textStatements(code + "if (!" + reVar + ".test(" + v + ")) " + throwInvalidAt("templateLiteral", v))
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
