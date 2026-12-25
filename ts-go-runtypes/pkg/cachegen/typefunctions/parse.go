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

func (ParseEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Accessor())
	}
	return ctx.emitDepAssign(childID)
}

func (ParseEmitter) EmitCircularGuard(ctx *EmitContext, findCycle, skeleton *codenode.Node) *codenode.Node {
	return findCycleGuard(ctx, "const cyR=", findCycle, skeleton, ";if(cyR)throw ", ctx.utl(), ".circularError(cyR);")
}

func (ParseEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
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

func parseFormatCheck(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) *codenode.Node {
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
	return ctx.formatValidateCheck(rt, emitter, target)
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
	if check := parseFormatCheck(rt, ctx, ctx.Accessor()); check != nil {
		after(statements("if (!(", check, ")) ", throwInvalidAt(ctx, rt.FormatAnnotation.Name, ctx.Accessor())))
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
		for _, containsCheck := range rt.Contains {
			if check := emitParseContainsCheck(ctx, rt, containsCheck); !check.IsEmpty() {
				after(check)
			}
		}
	}
	for _, patternProp := range rt.PatternProps {
		if check := emitParsePatternPropCheck(ctx, patternProp); !check.IsEmpty() {
			after(check)
		}
	}
	for _, propNames := range rt.PropNames {
		if check := emitParsePropNamesCheck(ctx, propNames); !check.IsEmpty() {
			after(check)
		}
	}
	return code
}

func parseValidateMatchExpr(ctx *EmitContext, resolved *reflection.RunType, item *codenode.Accessor) (expr *codenode.Node, noop bool, supported bool) {
	if isNoopForValidate(resolved, ctx) {
		return nil, true, true
	}
	if !(ValidateEmitter{}).Supports(resolved) || isStrippedUnionMember(resolved, ctx) {
		return nil, false, false
	}
	if inlined := tryInlineLeafValidateCheck(resolved, ctx, item); inlined != nil {
		return inlined, false, true
	}
	lookup := ctx.registerRTLookup(ctx.CrossFamilyVariantHash("validate") + "_" + resolved.ID)
	return codenode.Code("(", lookup, "?.fn(", item, ") ?? true)"), false, true
}

func emitParseContainsCheck(ctx *EmitContext, rt *reflection.RunType, containsCheck *reflection.ContainsCheck) RTCode {
	resolved := resolveParseContainsChild(ctx, containsCheck)
	loop := containsLoop(ctx, rt)
	boundsFail := func(count *codenode.Node) *codenode.Node {
		var fail codenode.Builder
		fail.Add("if (", count, " < "+formats.FormatNumber(containsCheck.Min))
		if containsCheck.Max >= 0 {
			fail.Add(" || ", count, " > "+formats.FormatNumber(containsCheck.Max))
		}
		fail.Add(") ", throwInvalidAt(ctx, loop.expected, ctx.Accessor()))
		return fail.Done()
	}
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, loop.item)
	if noop {
		return statements(boundsFail(loop.count))
	}
	if !supported {
		if noneFits(containsCheck) {
			return RTCode{Type: CodeS}
		}
		return statements(boundsFail(textNode("0")))
	}
	nVar := ctx.NextLocalVar("cn")
	return statements("let "+nVar+" = 0;", loop.head(matchExpr), "{if (", matchExpr, ") "+nVar+"++;}", boundsFail(textNode(nVar)))
}

func emitParsePatternPropCheck(ctx *EmitContext, patternProp *reflection.PatternPropCheck) RTCode {
	resolved := ctx.ResolveRef(patternProp.Value)
	if resolved == nil {
		panic("parse: unresolvable patternProperties value child — dropping it would silently weaken validation")
	}
	keyRegex := ctx.hoistRegex("reKey", jsquote.Double(patternProp.Source))
	v := ctx.Accessor()
	key := ctx.key("pk", v)
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, v.Index(key))
	if noop {
		return RTCode{Type: CodeS}
	}
	var sweep codeBuilder
	sweep.add("for (const ", key, " in ", v, ") {if (", keyRegex, ".test(", key, ")")
	if supported {
		sweep.add(" && !(", matchExpr, ")")
	}
	sweep.add(") ", throwInvalidAt(ctx, "object", v.Index(key)), "}")
	return sweep.done(CodeS)
}

func emitParsePropNamesCheck(ctx *EmitContext, propNames *reflection.RunType) RTCode {
	resolved := resolveParsePropNamesChild(ctx, propNames)
	v := ctx.Accessor()
	key := ctx.key("pk", v)
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, key)
	if noop {
		return RTCode{Type: CodeS}
	}
	throwBadKey := throwBadKeyAt(ctx, resolved, v.Index(key))
	if !supported {
		return statements("for (const ", key, " in ", v, ") {", throwBadKey, "}")
	}
	return statements("for (const ", key, " in ", v, ") {if (!(", matchExpr, ")) ", throwBadKey, "}")
}

// throwBadKeyAt reports a key refused by propertyNames at that key: the key is always a string, never its value.
func throwBadKeyAt(ctx *EmitContext, keyType *reflection.RunType, at *codenode.Accessor) *codenode.Node {
	expected := "string"
	if keyType.FormatAnnotation != nil {
		expected = keyType.FormatAnnotation.Name
	}
	return codenode.Code("throw ", ctx.utl(), ".invalid("+jsquote.Single(expected)+",", codenode.Path(at), ",'string');")
}

func throwUnlessType(ctx *EmitContext, typeName string, v *codenode.Accessor) *codenode.Node {
	return codenode.Code("if (typeof ", v, " !== '"+typeName+"') ", throwInvalidAt(ctx, typeName, v))
}

// throwUnlessKind is throwUnlessType, nil when v's kind is known; never for a constructor's argument.
func throwUnlessKind(ctx *EmitContext, typeName string, kind jsonKinds, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, kind) {
		return nil
	}
	return throwUnlessType(ctx, typeName, v)
}

func throwUnlessArray(ctx *EmitContext, expected string, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, jsonArray) {
		return nil
	}
	return codenode.Code("if (!", isArray(v), ") ", throwInvalidAt(ctx, expected, v))
}

func (emitter ParseEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeNS}
	}
	v := ctx.Accessor()
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeS}

	case reflection.KindString:
		return statements(throwUnlessKind(ctx, "string", jsonString, v))

	case reflection.KindBoolean:
		return statements(throwUnlessKind(ctx, "boolean", jsonBoolean, v))

	case reflection.KindNull:
		return statements("if (", v, " !== null) ", throwInvalidAt(ctx, "null", v))

	case reflection.KindUndefined, reflection.KindVoid:
		return statements(v, " = undefined;")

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
		return emitEnumParse(ctx, rt, v)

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
		return statements("if (!", objectGuard(v, nil), ") ", throwInvalidAt(ctx, "object", v))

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

func emitNumberParse(ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch ctx.NumberMode() {
	case constants.NumberModeTypeof:
		// typeof accepts NaN and ±Infinity.
		return statements(throwUnlessKind(ctx, "number", jsonNumber, v))
	case constants.NumberModeNotNaN:
		return statements(throwUnlessKind(ctx, "number", jsonNumber, v), "if (Number.isNaN(", v, ")) ", throwInvalidAt(ctx, "number", v))
	}
	// isFinite is false for every non-number, and the error is the same.
	return statements("if (!Number.isFinite(", v, ")) ", throwInvalidAt(ctx, "number", v))
}

func emitBigIntParse(ctx *EmitContext, v *codenode.Accessor) RTCode {
	return statements(throwUnlessType(ctx, "string", v), "if (!", bigintWireRegex(ctx), ".test(", v, ")) ", throwInvalidAt(ctx, "bigint", v),
		v, " = BigInt(", v, ");")
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return statements(throwUnlessType(ctx, "string", v), v, " = "+info.Builtin+".from(", v, ");")
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		date := ctx.element("d", v)
		return statements(throwUnlessType(ctx, "string", v), "const ", date, " = new Date(", v, ");if (Number.isNaN(", date, ".getTime())) ",
			throwInvalidAt(ctx, "date", v), v, " = ", date, ";")
	case reflection.SubKindUrl:
		return statements(throwUnlessType(ctx, "string", v), v, " = new URL(", v, ");")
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

// Mirrors classRestoreCode; custom serialize branch also validates.
func wrapParseWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, structural RTCode) RTCode {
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
	lookup := ctx.registerRTLookup(ctx.CrossFamilyVariantHash(validateOp) + "_" + rt.ID)
	var body codeBuilder
	throwUnlessValid := func() {
		body.add("!(", lookup, "?.fn(", v, ") ?? true)) ", throwInvalidAt(ctx, "object", v))
	}
	if scriptcReg {
		// The handler owns the wire: the structural decode is dropped.
		body.code(scriptcClassRebuildCode(rt, registration, v, RTCode{}))
		body.text(";if (")
		throwUnlessValid()
		return body.done(CodeS)
	}
	slot, refresh := classSerializerLookup(ctx, rt.ID, className)
	body.node(refresh)
	body.text(";")
	body.structuralUnlessSerialize(slot, structural)
	body.ifNode(slot)
	body.text("{")
	body.classRebuild(rt, ctx, slot, v)
	body.text(";if (")
	body.node(slot)
	body.text(".serialize && ")
	throwUnlessValid()
	body.text("}")
	return body.done(CodeS)
}

func isSyntheticPatternPropSig(sig *reflection.RunType) bool {
	for _, flag := range sig.Flags {
		if strings.HasPrefix(flag, patternKeyFlag) {
			return true
		}
	}
	return false
}

// parseChildCompiler compiles child on a new local, which the caller fills from read.
type parseChildCompiler func(ctx *EmitContext, child *reflection.RunType, prefix string, read *codenode.Accessor) (*codenode.Accessor, RTCode, bool)

func emitObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if strategy == parseStrategyCompact && !wireCompactKeyed(rt, ctx) {
		return emitCompactObjectParse(rt, ctx, v, compileChild)
	}
	return emitKeyedObjectParse(rt, ctx, v, strategy == parseStrategyMutate, compileChild)
}

func emitCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	result := ctx.element("r", v)
	var body, reqPrologue, optWrites codeBuilder
	body.add("if (!Array.isArray(", v, ") || ", v, ".length !== "+strconv.Itoa(len(slots))+") ", throwInvalidAt(ctx, "object", v))
	singlePass := canTypeRestoreObject(rt, ctx)
	if !singlePass {
		body.add("const ", result, emptyCopy(ctx), ";")
	}
	var reqEntries []RTCode
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for pos, slot := range slots {
		accessor := v.At(pos)
		target := result.Member(slot.name, slot.isSafeName)
		item, childRT, ok := compileChild(ctx, slot.childRef, "el", accessor)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			keyword := "let "
			if childRT.IsEmpty() {
				keyword = "const "
			}
			optDst.add(keyword, item, " = ", accessor, ";if (", item, " !== "+slot.placeholder+" && ", item, " !== undefined) {",
				fullStopCode(childRT).Node, target, " = ", brandValue(slot.childRef, expr(item), ctx).Node, ";}")
			continue
		}
		if !singlePass {
			if childRT.IsEmpty() {
				body.add(target, " = ", accessor, ";")
			} else {
				body.letChild(item, accessor, childRT)
				body.add(target, " = ", item, ";")
			}
			continue
		}
		value := accessor
		if !childRT.IsEmpty() {
			reqPrologue.letChild(item, accessor, childRT)
			value = item
		}
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, expr(value), ctx), "", CodeE))
	}
	if singlePass {
		body.add(reqPrologue.done(CodeS).Node, restoredObject(result, reqEntries, rt, ctx, false), optWrites.done(CodeS).Node)
	}
	body.add(v, " = ", result, ";")
	return body.done(CodeS)
}

func emitKeyedObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, mutate bool, compileChild parseChildCompiler) RTCode {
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

	result := v
	if !mutate {
		result = ctx.element("r", v)
	}
	var body, reqPrologue, optWrites codeBuilder

	guard := objectUnproven(ctx, v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard = allOf(guard, codenode.Code("Object.prototype.toString.call(", v, ") === '[object Object]'"))
	}
	if guard != nil {
		body.add("if (!(", guard, ")) ", throwInvalidAt(ctx, "object", v))
	}

	singlePass := !mutate && canTypeRestoreObject(rt, ctx)
	if !singlePass {
		if !mutate {
			body.add("const ", result, emptyCopy(ctx), ";")
		}
		if len(signatures) > 0 {
			key := ctx.key("k", v)
			loop, ok := emitIndexSigParseLoop(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), mutate)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(loop)
		}
	}

	var reqEntries []RTCode
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for _, slot := range slots {
		accessor := v.Member(slot.name, slot.isSafeName)
		target := result.Member(slot.name, slot.isSafeName)
		if tag := ctx.provenTag(v, slot.name, slot.childRef); tag != nil && !slot.optional {
			if singlePass {
				reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", expr(tag), "", CodeE))
			} else {
				// Kept in mutate: it makes an inherited key its own.
				body.add(target, " = ", tag, ";")
			}
			continue
		}
		item, childRT, ok := compileChild(ctx, slot.childRef, "el", accessor)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			if mutate && childRT.IsEmpty() {
				continue
			}
			optDst.add("if (", namedPropertyPresenceTest(slot.name, v, accessor), ") {")
			value := accessor
			if !childRT.IsEmpty() {
				optDst.letChild(item, accessor, childRT)
				value = item
			}
			optDst.add(target, " = ", brandValue(slot.childRef, expr(value), ctx).Node, ";}")
			continue
		}
		if childRT.IsEmpty() {
			read := requiredAnyRead(slot.name, v, accessor)
			switch {
			case singlePass:
				reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, expr(read), ctx), "", CodeE))
			case mutate:
				body.add("if (!(", namedPropertyInTest(slot.name, v), ")) ", target, " = undefined;")
			default:
				body.add(target, " = ", read, ";")
			}
			continue
		}
		if singlePass {
			reqPrologue.letChild(item, accessor, childRT)
			reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, expr(item), ctx), "", CodeE))
		} else {
			body.letChild(item, accessor, childRT)
			body.add(target, " = ", item, ";")
		}
	}

	if singlePass {
		body.add(reqPrologue.done(CodeS).Node, restoredObject(result, reqEntries, rt, ctx, false), optWrites.done(CodeS).Node)
	}

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.add("if (!(", strictWireKeyAssertion(rt, ctx), ")) ", throwInvalidAt(ctx, "never", v))
	}

	if !mutate {
		body.add(v, " = ", result, ";")
	}
	return body.done(CodeS)
}

func emitIndexSigParseLoop(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node, mutate bool) (RTCode, bool) {
	type compiledSig struct {
		keyGuard  *codenode.Node
		local     *codenode.Accessor
		childRT   RTCode
		synthetic bool
	}
	var realGuarded []compiledSig
	var realUnpatterned []compiledSig
	var syntheticPatterned []compiledSig

	accessor, target := v.Index(key), result.Index(key)
	for _, sig := range signatures {
		synthetic := isSyntheticPatternPropSig(sig)
		keyGuard := indexSignatureKeyGuard(sig, ctx, key)
		local, childRT, ok := compileParseChild(ctx, sig.Child, "el", accessor)
		if !ok {
			return RTCode{}, false
		}
		item := compiledSig{keyGuard: keyGuard, local: local, childRT: childRT, synthetic: synthetic}
		switch {
		case synthetic:
			syntheticPatterned = append(syntheticPatterned, item)
		case keyGuard == nil:
			realUnpatterned = append(realUnpatterned, item)
		default:
			realGuarded = append(realGuarded, item)
		}
	}

	var body codeBuilder
	writeAssign := func(item compiledSig) {
		if item.childRT.IsEmpty() {
			if !mutate {
				body.add(target, " = ", accessor, ";")
			}
			return
		}
		body.letChild(item.local, accessor, item.childRT)
		body.add(target, " = ", item.local, ";")
	}
	writeGuardedArm := func(item compiledSig) {
		body.ifNode(item.keyGuard)
		body.text("{")
		writeAssign(item)
		body.text(" continue;}")
	}

	body.add("for (const ", key, " in ", v, ") {", unsafeKeyThrow(key), skip)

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
		body.node(throwInvalidAt(ctx, "never", v))
	default:
		for _, item := range syntheticPatterned {
			writeGuardedArm(item)
		}
		if !mutate {
			body.add(target, " = ", accessor, ";")
		}
	}

	body.text("}")
	return body.done(CodeS), true
}

func compileParseChild(ctx *EmitContext, child *reflection.RunType, prefix string, read *codenode.Accessor) (*codenode.Accessor, RTCode, bool) {
	if child == nil {
		return nil, RTCode{}, true
	}
	local := ctx.element(prefix, read)
	defer ctx.provingCopy(local, read)()
	ctx.SetChildAccessor(local)
	rtCode := ctx.CompileChild(child, CodeS)
	ctx.SetChildAccessor(nil)
	return local, rtCode, rtCode.Type != CodeNS
}

func emitArrayParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeNS}
	}
	mutate := strategy == parseStrategyMutate
	index := ctx.counter("i")
	item, childRT, ok := compileChild(ctx, rt.Child, "el", v.Index(index))
	if !ok {
		return RTCode{Type: CodeNS}
	}
	result := v
	if !mutate {
		result = ctx.element("r", v)
	}
	var write codeBuilder
	if childRT.IsEmpty() {
		if mutate {
			return statements(throwUnlessArray(ctx, "array", v))
		}
		write.add(result.Index(index), " = ", v.Index(index), ";")
	} else {
		write.letChild(item, v.Index(index), childRT)
		write.add(result.Index(index), " = ", item, ";")
	}
	loop := countLoop(index, lengthOf(v), write.done(CodeS)).Node
	if mutate {
		return statements(throwUnlessArray(ctx, "array", v), loop)
	}
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, codenode.Annotation(ctx.walker.ts().only(typeUnknownList), false), " = ", newListLike(ctx, v), ";", loop, v, " = ", result, ";")
}

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	mutate := strategy == parseStrategyMutate
	var body codeBuilder
	body.node(throwUnlessArray(ctx, "array", v))
	if len(rt.Children) == 0 {
		body.add("if (", v, ".length !== 0) ", throwInvalidAt(ctx, "tuple", v))
		if !mutate {
			body.add(v, " = [];")
		}
		return body.done(CodeS)
	}
	tuple := wireTupleOf(rt, ctx)
	restIndex := tuple.RestIndex
	reshaped := tuple.Reshaped()
	result := v
	if !mutate {
		result = ctx.element("r", v)
	}

	var rest *codenode.Accessor
	length := lengthOf(v)
	switch {
	case reshaped:
		body.throwTupleWireError(tuple.FixedLengthFails(v), ctx)
		length = textNode(strconv.Itoa(len(tuple.Slots)))
		if restIndex >= 0 {
			rest = ctx.element("rest", v.At(restIndex))
			body.add("const ", rest, " = ", v.At(restIndex), ";")
			length = codenode.Wrap(strconv.Itoa(len(tuple.Slots)-1)+" + ", rest.Node(), ".length")
		}
	case restIndex < 0:
		// A short array of required members is a wrong tuple, as the typed body and scriptc report it.
		badLength := ".length > " + strconv.Itoa(len(rt.Children))
		if tuple.AllRequired() {
			badLength = ".length !== " + strconv.Itoa(len(tuple.Slots))
		}
		body.add("if (", v, badLength+") ", throwInvalidAt(ctx, "tuple", v))
	default:
		if lengthFails := tuple.LengthFails(v); lengthFails != nil {
			body.add("if (", lengthFails, ") ", throwInvalidAt(ctx, "tuple", v))
		}
	}
	if !mutate {
		body.add("const ", result, codenode.Annotation(ctx.walker.ts().only(typeUnknownList), false), " = ", newListOf(ctx, length), ";")
	}

	for _, slot := range tuple.Slots {
		slotCode, ok := emitTupleMemberSlotParseWith(tuple, slot, ctx, v, result, rest, reshaped, mutate, compileChild)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.code(slotCode)
	}
	if mutate {
		if reshaped && restIndex >= 0 {
			index := ctx.counter("i")
			body.add(v, ".pop();for (let ", index, " = 0; ", index, " < ", rest, ".length; ", index, "++) ", v, ".push(", rest.Index(index), ");")
		}
	} else {
		body.add(v, " = ", result, ";")
	}
	return body.done(CodeS)
}

func emitTupleMemberSlotParseWith(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v, result, rest *codenode.Accessor, reshaped, mutate bool, compileChild parseChildCompiler) (RTCode, bool) {
	member := slot.Member
	position, read := tuple.Index(member, v), tuple.Read(member, v)
	// target is written at the position read: result has v's length.
	target := codenode.Code(result, "[", position, "]")
	ifInLength := func(body ...any) RTCode {
		if reshaped {
			return statements(body...)
		}
		return statements("if (", position, " < ", v, ".length) {", codenode.Code(body...), "}")
	}
	if member.Child == nil {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		return ifInLength(target, " = ", read, ";"), true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := codenode.Code("if (", read, " !== undefined) ", throwInvalidAt(ctx, "undefined", read))
		if mutate {
			return statements(check), true
		}
		return statements(check, ifInLength(target, " = undefined;").Node), true
	}
	if slot.Role == slotRest {
		src, start, end := v, positionOf(member), tuple.RestEnd(v)
		if reshaped {
			src, start, end = rest, 0, lengthOf(rest)
		}
		index := ctx.counterFrom("i", start)
		restTarget := result.Index(index).Node()
		if reshaped {
			restTarget = rest.Index(index).Node()
			if !mutate {
				restTarget = codenode.Code(result, "[", position, " + ", index, "]")
			}
		}
		item, childRT, ok := compileChild(ctx, member.Child, "el", src.Index(index))
		if !ok {
			return RTCode{Type: CodeNS}, false
		}
		if mutate && childRT.IsEmpty() {
			return RTCode{Type: CodeS}, true
		}
		var write codeBuilder
		if childRT.IsEmpty() {
			write.add(restTarget, " = ", src.Index(index), ";")
		} else {
			write.letChild(item, src.Index(index), childRT)
			write.add(restTarget, " = ", item, ";")
		}
		return countLoop(index, end, write.done(CodeS)), true
	}

	item, childRT, ok := compileChild(ctx, member.Child, "el", read)
	if !ok {
		return RTCode{Type: CodeNS}, false
	}
	if slot.Role == slotOptional {
		marker := slot.Absent
		switch {
		case !childRT.IsEmpty():
			return ifInLength("let ", item, " = ", read, ";if (", item, " === "+marker+" || ", item, " === undefined) {", target, " = undefined;} else {",
				fullStopCode(childRT).Node, target, " = ", item, ";}"), true
		case mutate:
			return ifInLength("if (", read, " === "+marker+") {", read, " = undefined;}"), true
		}
		return ifInLength("const ", item, " = ", read, ";", target, " = ", item, " === "+marker+" ? undefined : ", item, ";"), true
	}
	if childRT.IsEmpty() {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		return ifInLength(target, " = ", read, ";"), true
	}
	var arm codeBuilder
	arm.letChild(item, read, childRT)
	arm.add(target, " = ", item, ";")
	return arm.done(CodeS), true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	itemType := setItemType(rt, ctx)
	result := ctx.element("s", v)
	index := ctx.counter("i")
	item, childRT, ok := compileChild(ctx, itemType, "el", v.Index(index))
	if !ok {
		return RTCode{Type: CodeNS}
	}
	var fill codeBuilder
	if childRT.IsEmpty() {
		fill.add(result, ".add(", v.Index(index), ");")
	} else {
		fill.letChild(item, v.Index(index), childRT)
		fill.add(result, ".add(", item, ");")
	}
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, " = new Set();", countLoop(index, lengthOf(v), fill.done(CodeS)).Node, v, " = ", result, ";")
}

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	result := ctx.element("m", v)
	index := ctx.counter("i")
	entry := ctx.element("e", v.Index(index))
	key, value := entry.At(0), entry.At(1)
	keyLocal, keyRT, ok := compileChild(ctx, keyType, "k", key)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	valueLocal, valRT, ok := compileChild(ctx, valueType, "val", value)
	if !ok {
		return RTCode{Type: CodeNS}
	}

	var fill codeBuilder
	fill.add("const ", entry, " = ", v.Index(index), ";", throwUnlessArray(ctx, "array", entry), "if (", entry, ".length !== 2) ", throwInvalidAt(ctx, "tuple", entry))
	if !keyRT.IsEmpty() {
		fill.letChild(keyLocal, key, keyRT)
		key = keyLocal
	}
	if !valRT.IsEmpty() {
		fill.letChild(valueLocal, value, valRT)
		value = valueLocal
	}
	fill.add(result, ".set(", key, ", ", value, ");")
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, " = new Map();", countLoop(index, lengthOf(v), fill.done(CodeS)).Node, v, " = ", result, ";")
}

func emitLiteralParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok {
			panic(fmt.Sprintf("typefns: parse bigint literal expected decimal string, got %T", rt.Literal))
		}
		if !IsDecimalInteger(decimal) {
			panic(fmt.Sprintf("typefns: parse bigint literal %q is not a decimal integer", decimal))
		}
		return statements(throwUnlessType(ctx, "string", v), "if (!", bigintWireRegex(ctx), ".test(", v, ")) ", throwInvalidAt(ctx, "literal", v),
			v, " = BigInt(", v, ");if (", v, " !== "+decimal+"n) ", throwInvalidAt(ctx, "literal", v))
	case litSymbol:
		return RTCode{Type: CodeNS}
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse literal emit: %v", err))
		}
		return statements("if (", v, " !== "+lit+") ", throwInvalidAt(ctx, "literal", v))
	}
}

func emitEnumParse(ctx *EmitContext, rt *reflection.RunType, v *codenode.Accessor) RTCode {
	if len(rt.Values) == 0 {
		return statements(throwInvalidAt(ctx, "enum", v))
	}
	return statements("if (!(", enumCheck(rt, v), ")) ", throwInvalidAt(ctx, "enum", v))
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return statements(throwUnlessKind(ctx, "string", jsonString, v))
	}
	return statements(throwUnlessKind(ctx, "string", jsonString, v), "if (!", ctx.hoistRegex("reTL", quoteJSDouble(regex)), ".test(", v, ")) ", throwInvalidAt(ctx, "templateLiteral", v))
}

// strictWireKeyAssertion skips the key count when JSON may have dropped a required key, leaving the count short.
func strictWireKeyAssertion(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if hasDroppableRequiredKey(rt, ctx) {
		return noUnknownKeyScan(rt, ctx)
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
