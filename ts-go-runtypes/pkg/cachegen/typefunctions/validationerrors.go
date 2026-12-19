package typefunctions

import (
	"fmt"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ValidationErrorsEmitter implements the `validationErrors` rt function: it accumulates RTValidationError entries into the
// third arg `er` instead of returning a boolean, and finalizes by returning `er`.
// Mirrors ValidateEmitter in validate.go; each arm of the kind switch mirrors the reference's `emitTypeErrors` for that node.
type ValidationErrorsEmitter struct {
	keyCheck keyCheckMode // read only by FamilyOptions, as ValidateEmitter's
}

// Args returns the three parameters: v (current value), pth (path accumulator, default []), er (error accumulator, default []).
func (ValidationErrorsEmitter) Args() []ArgSpec {
	return []ArgSpec{
		{Key: "vλl", Name: "v", Default: ""},
		{Key: "pλth", Name: "pth", Default: "[]"},
		{Key: "εrr", Name: "er", Default: "[]"},
	}
}

// EmitCircularGuard renders the inline cycle guard: a detected cycle records a `{expected:'circular'}` entry at the current
// path (prefixed by the incoming `pth`) and returns early, since descending would recurse forever on the cyclic value.
func (ValidationErrorsEmitter) EmitCircularGuard(fcpAlias, skeletonConst string) string {
	return "const cyR=" + fcpAlias + "(v," + skeletonConst + ");" +
		"if(cyR){er.push({path:pth.length?pth.concat(cyR):cyR,expected:'circular'});return er;}"
}

// Supports — the shared validate / validationErrors kind set (validationSupports in validate.go).
func (ValidationErrorsEmitter) Supports(rt *reflection.RunType) bool {
	return validationSupports(rt)
}

// IsRTInlined delegates to DefaultIsRTInlined: the reference shares the predicate across every rt fn.
func (ValidationErrorsEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType — the verr entry is the error-list passthrough exactly for any/unknown roots.
func (ValidationErrorsEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForValidationErrors(rt, ctx)
}

// ReturnName is `er`: this family accumulates into the third arg and returns it, where validate returns the first arg (`v`).
func (ValidationErrorsEmitter) ReturnName() string {
	return "er"
}

// EmitConstraints appends the node's format, contains, patternProperties and propertyNames checks to base.
func (ValidationErrorsEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	// A format check is appended after the base-kind check and runs only behind the base's POSITIVE predicate, so format errors
	// surface only for values of the right underlying kind.
	// `pth` is the runtime path argument this validator receives; format errors push relative to it.
	if base.Type == CodeS && rt != nil && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			check := ctx.emitFormat(rt, func() string {
				return emitter.EmitValidationErrorsCheck(rt.FormatAnnotation, ctx.formatValExpr(rt), "pth", "er", ctx)
			})
			if check != "" {
				check = wrapFormatCheckPath(ctx, check)
				guard := baseKindGuard(rt, ctx.Vλl, ctx.NumberMode())
				if guard == "" {
					base.Code = joinStatements(base.Code, check)
				} else {
					base.Code = joinStatements(base.Code, "if ("+guard+") {"+check+"}")
				}
			}
		}
	}
	// patternProperties / propertyNames: per-key probes with a scratch error array (er / pth shadowed in an IIFE), one canonical
	// error per violated entry, gated on the base-kind guard like every splice here.
	if base.Type == CodeS && rt != nil && (len(rt.PatternProps) > 0 || len(rt.PropNames) > 0) {
		appendCheck := func(check string) {
			check = wrapFormatCheckPath(ctx, check)
			guard := baseKindGuard(rt, ctx.Vλl, ctx.NumberMode())
			switch {
			case base.Code == "":
				base.Code = check
			case guard == "":
				base.Code = joinStatements(base.Code, check)
			default:
				base.Code = joinStatements(base.Code, "if ("+guard+") {"+check+"}")
			}
		}
		for _, patternProp := range rt.PatternProps {
			if ctx.ResolveRef(patternProp.Value) == nil {
				panic("validationErrors: unresolvable patternProperties value child")
			}
			reVar := ctx.NextLocalVar("reKey")
			if !ctx.HasContextItem(reVar) {
				ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+jsquote.Double(patternProp.Source)+")")
			}
			kVar := ctx.NextLocalVar("pk")
			ctx.SetChildAccessor(ctx.Vλl + "[" + kVar + "]")
			childRT := ctx.CompileChild(patternProp.Value, CodeS)
			ctx.SetChildAccessor("")
			if childRT.Type == CodeNS || childRT.Code == "" {
				continue
			}
			okVar := ctx.NextLocalVar("pok")
			markVar := ctx.NextLocalVar("em")
			errArg := ctx.ArgName("εrr")
			check := "let " + okVar + " = true;for (const " + kVar + " in " + ctx.Vλl + ") {" +
				"if (!" + reVar + ".test(" + kVar + ")) continue;" +
				"const " + markVar + " = " + errArg + ".length;{" + childRT.Code + "}" +
				"if (" + errArg + ".length > " + markVar + ") {" + errArg + ".length = " + markVar + ";" + okVar + " = false;}}" +
				"if (!" + okVar + ") " + formats.FormatErrCall("pth", errArg, "object", "patternProperties", "pattern", jsquote.Single(patternProp.Source))
			appendCheck(check)
		}
		for _, propNames := range rt.PropNames {
			if ctx.ResolveRef(propNames) == nil {
				panic("validationErrors: unresolvable propertyNames child")
			}
			kVar := ctx.NextLocalVar("pk")
			ctx.SetChildAccessor(kVar)
			childRT := ctx.CompileChild(propNames, CodeS)
			ctx.SetChildAccessor("")
			if childRT.Type != CodeNS && childRT.Code != "" {
				okVar := ctx.NextLocalVar("pok")
				markVar := ctx.NextLocalVar("em")
				errArg := ctx.ArgName("εrr")
				check := "let " + okVar + " = true;for (const " + kVar + " in " + ctx.Vλl + ") {" +
					"const " + markVar + " = " + errArg + ".length;{" + childRT.Code + "}" +
					"if (" + errArg + ".length > " + markVar + ") {" + errArg + ".length = " + markVar + ";" + okVar + " = false;}}" +
					"if (!" + okVar + ") " + formats.FormatErrCall("pth", errArg, "object", "propertyNames", "propertyNames", "true")
				appendCheck(check)
			}
		}
	}
	// Contains check is gated on the base-kind guard so a non-array value reports only the base error.
	if base.Type == CodeS && rt != nil && len(rt.Contains) > 0 {
		for _, containsCheck := range rt.Contains {
			if ctx.ResolveRef(containsCheck.Child) == nil {
				panic("validationErrors: unresolvable contains child — dropping it would silently weaken validation")
			}
			loop := containsLoop(ctx, rt)
			ctx.SetChildAccessor(loop.itemExpr)
			childRT := ctx.CompileChild(containsCheck.Child, CodeS)
			ctx.SetChildAccessor("")
			nVar := ctx.NextLocalVar("cn")
			var count string
			switch {
			case childRT.Type == CodeNS:
				// CodeNS (never-like) child matches nothing.
				count = "const " + nVar + " = 0;"
			case childRT.Code == "":
				// any/unknown child matches every item.
				count = "const " + nVar + " = " + loop.countExpr + ";"
			default:
				markVar := ctx.NextLocalVar("em")
				errArg := ctx.ArgName("εrr")
				count = "let " + nVar + " = 0;" + loop.head + "{" +
					"const " + markVar + " = " + errArg + ".length;{" + childRT.Code + "}" +
					"if (" + errArg + ".length === " + markVar + ") " + nVar + "++;else " + errArg + ".length = " + markVar + ";}"
			}
			check := count +
				"if (" + nVar + " < " + formats.FormatNumber(containsCheck.Min) + ") " +
				formats.FormatErrCall("pth", "er", loop.expected, "contains", "minContains", formats.FormatNumber(containsCheck.Min))
			if containsCheck.Max >= 0 {
				check += ";if (" + nVar + " > " + formats.FormatNumber(containsCheck.Max) + ") " +
					formats.FormatErrCall("pth", "er", loop.expected, "contains", "maxContains", formats.FormatNumber(containsCheck.Max))
			}
			check = wrapFormatCheckPath(ctx, check)
			guard := baseKindGuard(rt, ctx.Vλl, ctx.NumberMode())
			switch {
			case base.Code == "":
				base.Code = check
			case guard == "":
				base.Code = joinStatements(base.Code, check)
			default:
				base.Code = joinStatements(base.Code, "if ("+guard+") {"+check+"}")
			}
		}
	}
	return base
}

// wrapFormatCheckPath pushes this node's static access-path segments onto the runtime `pth` around the check, then pops
// them off. Format errors snapshot the path as `pth.slice()` (formats.FormatErrCall), so without this a failure at a property,
// array element or map entry would report `path: []`. An empty access path (a root-position format) is left unchanged.
func wrapFormatCheckPath(ctx *EmitContext, check string) string {
	pathLen := ctx.AccessPathLength("")
	if pathLen == 0 {
		return check
	}
	pathLit := ctx.AccessPathLiteral("")
	pthArg := ctx.ArgName("pλth")
	pushArgs := pathLit[1 : len(pathLit)-1] // strip the surrounding `[` … `]`
	return pthArg + ".push(" + pushArgs + ");" + joinStatements(check, popPath(pthArg, pathLen, ";"))
}

// baseKindGuard returns an expression that is true when vλl matches the base kind, gating format-specific error checks so
// they don't run on type-mismatched values. Returns "" when no guard applies, which no format emitter should ever hit.
func baseKindGuard(rt *reflection.RunType, vλl, numberMode string) string {
	if rt == nil {
		return ""
	}
	switch rt.Kind {
	case reflection.KindString:
		return "typeof " + vλl + " === 'string'"
	case reflection.KindNumber:
		return numberBaseCheck(numberMode, vλl)
	case reflection.KindBigInt:
		return "typeof " + vλl + " === 'bigint'"
	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// A Temporal compare() throws on a non-Temporal value: gate on instanceof so a wrong-type value yields a clean base-kind error.
			return vλl + " instanceof " + info.Builtin
		}
		// The Map / Set structural formats read `.size`: guard on the collection
		// class so a wrong-kind value reports only the base error.
		if rt.SubKind == reflection.SubKindMap {
			return vλl + " instanceof Map"
		}
		if rt.SubKind == reflection.SubKindSet {
			return vλl + " instanceof Set"
		}
		if rt.SubKind == reflection.SubKindUrl {
			return vλl + " instanceof URL"
		}
		// Native Date format: guard the min/max bound check so it runs only on a valid Date — `.getTime()` on a non-Date would throw.
		return vλl + " instanceof Date && !isNaN(" + vλl + ".getTime())"
	case reflection.KindArray, reflection.KindTuple:
		// Structural array formats read `.length` — guard so a wrong-kind value (null!) reports only the base error instead of throwing.
		return "Array.isArray(" + vλl + ")"
	case reflection.KindObjectLiteral, reflection.KindObject:
		// Structural object formats read Object.keys — same throw guard.
		return "typeof " + vλl + " === 'object' && " + vλl + " !== null"
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindNull, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return ""
	}
	panic("unreachable")
}

// EmitVisitor arms emit CodeS statements appending errors via callRTErr, or recurse with the path set by SetChildPathLiteral.
// An unsupported kind emits CodeNS: the walker latches it and the renderer drops the factory, as in ValidateEmitter.
func (ValidationErrorsEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindString:
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') " + callRTErr(ctx, "string", ""),
			Type: CodeS,
		}

	case reflection.KindNumber:
		// Default Number.isFinite rejects NaN / Infinity / -Infinity along with non-numbers; the numberMode ValidateOption swaps in
		// the looser typeof / notNaN base check, kept in lockstep with the validate emitter via numberBaseCheck.
		return RTCode{
			Code: "if (!(" + numberBaseCheck(ctx.NumberMode(), v) + ")) " + callRTErr(ctx, "number", ""),
			Type: CodeS,
		}

	case reflection.KindBoolean:
		return RTCode{
			Code: "if (typeof " + v + " !== 'boolean') " + callRTErr(ctx, "boolean", ""),
			Type: CodeS,
		}

	case reflection.KindBigInt:
		return RTCode{
			Code: "if (typeof " + v + " !== 'bigint') " + callRTErr(ctx, "bigint", ""),
			Type: CodeS,
		}

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not round-trip.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindNull:
		return RTCode{
			Code: "if (" + v + " !== null) " + callRTErr(ctx, "null", ""),
			Type: CodeS,
		}

	case reflection.KindUndefined:
		// `typeof` so a `var v` reference that has not been assigned yet still passes.
		return RTCode{
			Code: "if (typeof " + v + " !== 'undefined') " + callRTErr(ctx, "undefined", ""),
			Type: CodeS,
		}

	case reflection.KindVoid:
		// void accepts only undefined; null is rejected (matches validate).
		return RTCode{
			Code: "if (" + v + " !== undefined) " + callRTErr(ctx, "void", ""),
			Type: CodeS,
		}

	case reflection.KindAny, reflection.KindUnknown:
		// The reference returns a noop here: Finalize collapses the empty body to `return er` and flags the factory as a noop, so
		// the renderer skips it and consumers fall through to `() => []`.
		if ctx.IsRoot() {
			ctx.EmitDiagnosticSlot(SlotRootAnyUnknown)
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindNever:
		// Every value is an error against `never`: no type check, just record unconditionally.
		return RTCode{
			Code: callRTErr(ctx, "never", "") + ";",
			Type: CodeS,
		}

	case reflection.KindObject:
		// Strict TS `object` type: non-null and not a primitive. Same gate as validate.
		return RTCode{
			Code: "if (!(typeof " + v + " === 'object' && " + v + " !== null)) " + callRTErr(ctx, "objectLiteral", ""),
			Type: CodeS,
		}

	case reflection.KindRegexp:
		// Refused like validate: DataOnly strips RegExp.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindLiteral:
		return emitLiteralValidationErrors(rt, ctx)

	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return RTCode{
				Code: callRTErr(ctx, "enum", "") + ";",
				Type: CodeS,
			}
		}
		parts := make([]string, 0, len(rt.Values))
		for _, item := range rt.Values {
			lit, err := jsLiteralFromAny(item)
			if err != nil {
				panic(fmt.Sprintf("typefns: validationErrors emit for KindEnum: %v", err))
			}
			parts = append(parts, v+" === "+lit)
		}
		return RTCode{
			Code: "if (!(" + strings.Join(parts, " || ") + ")) " + callRTErr(ctx, "enum", ""),
			Type: CodeS,
		}

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindDate {
			// Date instance AND a valid date (rejects `new Date('not a date')`).
			return RTCode{
				Code: "if (!(" + v + " instanceof Date) || isNaN(" + ctx.depValExpr(v) + ".getTime())) " + callRTErr(ctx, "date", ""),
				Type: CodeS,
			}
		}
		if rt.SubKind == reflection.SubKindUrl {
			return RTCode{Code: "if (!(" + v + " instanceof URL)) " + callRTErr(ctx, "URL", ""), Type: CodeS}
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Temporal types have no invalid state, so instanceof suffices; the expected-name carries the qualified type.
			return RTCode{
				Code: "if (!(" + v + " instanceof " + info.Builtin + ")) " + callRTErr(ctx, info.Builtin, ""),
				Type: CodeS,
			}
		}
		if rt.SubKind == reflection.SubKindNone {
			// Non-Date user classes share the KindObjectLiteral emit (class extends interface in the reference).
			return emitObjectValidationErrors(rt, ctx, v)
		}
		if rt.SubKind == reflection.SubKindMap {
			return emitMapValidationErrors(rt, ctx, v)
		}
		if rt.SubKind == reflection.SubKindSet {
			return emitSetValidationErrors(rt, ctx, v)
		}
		if rt.SubKind == reflection.SubKindNonSerializable {
			// The reference throws from emitTypeErrors; CodeNS makes the renderer emit a throw-factory instead.
			return RTCode{Code: "", Type: CodeNS}
		}
		// Future subkinds — silent skip.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindPromise:
		// Refused like validate: DataOnly strips a thenable.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectValidationErrors(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyValidationErrors(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignatureValidationErrors(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// Refused like validate: DataOnly strips every callable.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindTuple:
		return emitTupleValidationErrors(rt, ctx, v)

	case reflection.KindTupleMember:
		return emitTupleMemberValidationErrors(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionValidationErrors(rt, ctx, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralValidationErrors(rt, ctx, v)

	case reflection.KindArray:
		// The child path literal is the loop counter var, so element errors carry [..., i0] in their access path.
		if rt.Child == nil {
			return RTCode{Code: "", Type: CodeS}
		}
		// A symbol / function element comes back CodeNS: alwaysThrow at the root, absorbed at a property (T3, as in validate.go).
		iVar := ctx.NextLocalVar("i")
		ctx.SetChildAccessor(v + "[" + iVar + "]")
		ctx.SetChildPathLiteral(iVar)
		childRT := ctx.CompileChild(rt.Child, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		// A child with no body (a KindAny element) reduces to the bare array guard.
		if childRT.Code == "" {
			return RTCode{
				Code: "if (!Array.isArray(" + v + ")) " + callRTErr(ctx, "array", ""),
				Type: CodeS,
			}
		}
		itemsCode := "for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {" + childRT.Code + "}"
		return RTCode{
			Code: "if (!Array.isArray(" + v + ")) {" + callRTErr(ctx, "array", "") + "} else {" + itemsCode + "}",
			Type: CodeS,
		}

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

// EmitDependencyCall returns the call into a pre-rendered child validationErrors entry, wrapped in a
// `pth.push(...) , <call> , pth.pop()…` envelope so the child's errors carry the right access-path prefix.
// An override child gets its own copy of the path instead: user code may keep the array, and the live one is reused.
func (ValidationErrorsEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	if ctx.walker.OverrideOpKey != "" && rt.Overrides[ctx.walker.OverrideOpKey] != "" {
		pthArg := ctx.ArgName("pλth")
		ownPath := pthArg + ".slice()"
		if pathLit := ctx.AccessPathLiteral(""); pathLit != "" {
			ownPath = pthArg + ".concat(" + pathLit + ")"
		}
		return ctx.emitDepCall(childID, ctx.depValExpr(ctx.Vλl)+","+ownPath+","+ctx.ArgName("εrr"), "")
	}
	return ctx.emitPathTrackedDepCall(childID)
}

// Finalize marks an empty body as the noop `return er`; otherwise the walker has already appended `return er`.
func (ValidationErrorsEmitter) Finalize(rawCode string) (string, bool) {
	code := normaliseWhitespace(rawCode)
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return "return er", true
	}
	return code, false
}

// callRTErr builds the newRunTypeErr call that appends one RTValidationError entry to the `er` array.
// Args: pth (runtime path), er (accumulator), expected (kindname literal), and the static access path when non-empty.
// `extra` adds a trailing segment to the static path, for "unknown key" / "map key" markers that are not part of the runtime path.
func callRTErr(ctx *EmitContext, expected string, extra string) string {
	// UsePureFn records the dep, hoists the deduped `const nRT = utl.getPureFn('<id>')` prologue line and returns the alias.
	// The id literal is fully spelled out because the body is also evaluated through `new Function('utl', code)`, where
	// module-level consts are not in scope.
	key := ctx.UsePureFn(purefnids.NewRunTypeErr)
	pthArg := ctx.ArgName("pλth")
	errArg := ctx.ArgName("εrr")
	args := []string{pthArg, errArg, quoteJS(expected)}
	if path := ctx.AccessPathLiteral(extra); path != "" {
		args = append(args, path)
	}
	return key + "(" + strings.Join(args, ",") + ")"
}

// emitLiteralValidationErrors wraps emitLiteral's boolean expression in `if (!(<expr>)) <error>`.
func emitLiteralValidationErrors(rt *reflection.RunType, ctx *EmitContext) RTCode {
	validateExpr := emitLiteral(rt, ctx.Vλl)
	if validateExpr.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if validateExpr.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{
		Code: "if (!(" + validateExpr.Code + ")) " + callRTErr(ctx, "literal", ""),
		Type: CodeS,
	}
}

// emitObjectValidationErrors records one error when the object guard fails, else each child's own error statements.
// Children are filtered as in emitObjectValidate: static and method-shaped kinds dropped, a function-typed property dropped
// through its own empty emit.
func emitObjectValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	// Refused like validate: a callable interface is function-like at every position.
	if objectCallSignatureChild(rt, ctx) != nil {
		return RTCode{Code: "", Type: CodeNS}
	}

	var childrenParts []string
	allOptional := true
	hasContributingChild := false
	// See objectNeedsBrandGuard in validate.go.
	hasArrayProofRequiredProp := false
	hasIndexSig := false
	var indexSigs []*reflection.RunType
	for _, child := range rt.Children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil {
			continue
		}
		if resolved.IsStatic {
			ctx.EmitDiagnosticSlot(SlotStaticDropped, memberLabel(resolved))
			continue
		}
		if resolved.Kind == reflection.KindIndexSignature {
			hasIndexSig = true
			indexSigs = append(indexSigs, resolved)
			continue
		}
		if isMethodMember(resolved.Kind) {
			// Method-shaped members on the shape are skipped; the callable case is covered by the typeof guard below.
			ctx.EmitDiagnosticSlot(SlotMethodDropped, memberLabel(resolved))
			continue
		}
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code == "" {
			continue
		}
		hasContributingChild = true
		if !memberIsOptional(resolved) {
			allOptional = false
			if !arrayCarriesName(resolved.Name) {
				hasArrayProofRequiredProp = true
			}
		}
		childrenParts = append(childrenParts, childRT.Code)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesValidationErrors(rt, indexSigs, ctx, v)
		if idxRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if idxRT.Code != "" {
			hasContributingChild = true
			allOptional = false
			childrenParts = append(childrenParts, idxRT.Code)
		}
	}
	childrenCode := joinStatements(childrenParts...)

	objectCheck := "typeof " + v + " === 'object' && " + v + " !== null"
	// Same guard, same condition as emitObjectValidate: without it a `{}` validator accepts `[]`, `new Date()` or `new Map()`,
	// and an index-signature object accepts them too (a for-in enumerates nothing, so the per-key check is vacuous).
	// The two families must answer alike or the createValidateFn / createGetValidationErrorsFn agreement breaks (fuzz oracle O4).
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasIndexSig, hasArrayProofRequiredProp) {
		objectCheck = objectCheck + " && !Array.isArray(" + v + ") && Object.prototype.toString.call(" + v + ") === '[object Object]'"
	}

	expected := "objectLiteral"
	if rt.Kind == reflection.KindClass {
		expected = "class"
	}

	// Runs AFTER the property errors, inside the `else` where `v` is a non-null object, so entries interleave per node.
	// emitsUnknownKeyCheck decides, the same call emitObjectValidate makes.
	unknownKeyPrologue, unknownKeyErrors := "", ""
	if emitsUnknownKeyCheck(rt, ctx, nil) {
		// No array skip: an array with every declared prop passes the property checks and the validator rejects its indices,
		// so skipping it here would leave a rejected value with no errors.
		unknownKeyPrologue, unknownKeyErrors = emitParentUnknownKeyErrors(rt, ctx, expected)
	}
	bodyCode := joinSemicolons(unknownKeyPrologue, childrenCode, unknownKeyErrors)

	if bodyCode == "" {
		// No contributing children — emit only the shape guard.
		return RTCode{
			Code: "if (!(" + objectCheck + ")) " + callRTErr(ctx, expected, ""),
			Type: CodeS,
		}
	}
	return RTCode{
		Code: "if (!(" + objectCheck + ")) {" + callRTErr(ctx, expected, "") + "} else {" + bodyCode + "}",
		Type: CodeS,
	}
}

// emitPropertyValidationErrors handles KindProperty / KindPropertySignature, setting the accessor and the property name as
// the child path literal before recursing, then wrapping an optional property in a presence guard.
func emitPropertyValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// Directly DataOnly-stripped value — drop the property, matching `DataOnly<{a: symbol}>` = `{}`.
		return RTCode{Code: "", Type: CodeS}
	}
	accessor := propertyAccessor(v, rt.Name, rt.IsSafeName)
	ctx.SetChildAccessor(accessor)
	ctx.SetChildPathLiteral(quoteJS(rt.Name))
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	ctx.SetChildPathLiteral("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	// Presence twin of emitPropertyValidate's: a REQUIRED member whose type imposes no VALUE check (`unknown` / `any`) must
	// still REPORT a missing key, or validate rejects `{}` against `{foo: unknown}` while this family returns no errors.
	// The label is the child's own kind, and the property name rides the trailing path segment, since the child frame that
	// would carry it is never pushed.
	if childRT.Code == "" || isNoopForValidationErrors(rt.Child, ctx) {
		if rt.Optional {
			return RTCode{Code: "", Type: CodeS}
		}
		expected := "unknown"
		if resolved.Kind == reflection.KindAny {
			expected = "any"
		}
		return RTCode{
			Code: "if (!(" + namedPropertyInTest(rt.Name, v) + ")) " + callRTErr(ctx, expected, quoteJS(rt.Name)) + ";",
			Type: CodeS,
		}
	}
	if rt.Optional {
		return RTCode{
			Code: "if (" + propertyPresenceTest(rt, v, accessor) + ") {" + childRT.Code + "}",
			Type: CodeS,
		}
	}
	return childRT
}

func emitIndexSignatureValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitIndexSignaturesValidationErrors(nil, []*reflection.RunType{rt}, ctx, v)
}

// emitIndexSignaturesValidationErrors emits one narrowest-first loop; single catch-all records stay flat.
func emitIndexSignaturesValidationErrors(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v string) RTCode {
	var live []*reflection.RunType
	for _, sig := range sigs {
		if sig == nil || sig.Child == nil || symbolKeyedIndexSignatureDrop(sig, ctx) {
			continue
		}
		resolved := ctx.ResolveRef(sig.Child)
		if resolved == nil || indexSignatureValueDrop(sig, resolved, ctx) {
			continue
		}
		live = append(live, sig)
	}
	ordered := orderIndexSignatures(live, ctx)
	if len(ordered) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	type errorArm struct {
		guard string
		code  string
	}
	keyVar := ctx.NextLocalVar("k")
	arms := make([]errorArm, 0, len(ordered))
	for _, sig := range ordered {
		guard := indexSignatureKeyGuard(sig, ctx, keyVar)
		ctx.SetChildAccessor(v + "[" + keyVar + "]")
		ctx.SetChildPathLiteral(keyVar)
		childRT := ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		arms = append(arms, errorArm{guard: guard, code: childRT.Code})
	}
	if len(arms) == 1 && arms[0].guard == "" && arms[0].code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
		publishSiblingPatternsForIndexSig(parent, ordered[0], ctx)
	}
	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	body.WriteString("if (" + unsafeKeyCheck(keyVar) + ") { " + callRTErr(ctx, "safe property name", keyVar) + "; continue; } ")
	if skip := siblingNamedSkipCode(ordered[0], ctx, keyVar); skip != "" {
		body.WriteString(skip + " ")
	}
	if skip := siblingPatternSkipCode(ordered[0], ctx, keyVar); skip != "" {
		body.WriteString(skip + " ")
	}
	if len(arms) == 1 && arms[0].guard == "" {
		body.WriteString("{" + arms[0].code + "}")
	} else {
		hasCatchAll := false
		for i, arm := range arms {
			if arm.guard != "" {
				if i == 0 {
					body.WriteString("if (" + arm.guard + ") {" + arm.code + "}")
				} else {
					body.WriteString(" else if (" + arm.guard + ") {" + arm.code + "}")
				}
				continue
			}
			hasCatchAll = true
			if arm.code != "" {
				if i == 0 {
					body.WriteString("{" + arm.code + "}")
				} else {
					body.WriteString(" else {" + arm.code + "}")
				}
			}
			break
		}
		if !hasCatchAll {
			body.WriteString(" else " + callRTErr(ctx, "never", keyVar) + ";")
		}
	}
	body.WriteString("}")
	return RTCode{Code: body.String(), Type: CodeS}
}

// rtTypeNameForKind returns the kindname used for the `expected` field of an RTValidationError, for the callers that hold
// no RunType: a function-flavoured kind maps to its concrete name.
func rtTypeNameForKind(kind reflection.ReflectionKind) string {
	switch kind {
	case reflection.KindFunction:
		return "function"
	case reflection.KindMethod:
		return "method"
	case reflection.KindMethodSignature:
		return "methodSignature"
	case reflection.KindCallSignature:
		return "callSignature"
	}
	return ""
}

// emitTupleValidationErrors records one 'tuple' error on a shape mismatch, else runs each member's own error code.
// An empty tuple accepts only the empty array; a rest-bearing tuple skips the upper-length bound, and the rest member's own
// emit loops the elements with the loop counter as the path.
func emitTupleValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		// Empty tuple — only the empty array passes.
		return RTCode{
			Code: "if (!(Array.isArray(" + v + ") && " + v + ".length === 0)) " + callRTErr(ctx, "tuple", ""),
			Type: CodeS,
		}
	}
	var bodyParts []string
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			bodyParts = append(bodyParts, childRT.Code)
		}
	}
	body := joinStatements(bodyParts...)

	lengthCheck := ""
	if lengthFails := wireTupleOf(rt, ctx).LengthFails(v); lengthFails != "" {
		lengthCheck = " || " + lengthFails
	}
	if body == "" {
		return RTCode{
			Code: "if (!Array.isArray(" + v + ")" + lengthCheck + ") " + callRTErr(ctx, "tuple", ""),
			Type: CodeS,
		}
	}
	return RTCode{
		Code: "if (!Array.isArray(" + v + ")" + lengthCheck + ") {" + callRTErr(ctx, "tuple", "") + "} else {" + body + "}",
		Type: CodeS,
	}
}

// emitMapValidationErrors records one 'map' error on a mismatch, else walks `v.entries()` checking each key and value.
// A path segment is `{key: <iteration index>, failed: 'mapKey'|'mapValue'}`: the index is the only pointer that survives a
// non-PropertyKey Map key (object / symbol / null) and the one value Standard Schema's getDotPath can read.
func emitMapValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	entryVar := ctx.NextLocalVar("entry")
	idxVar := ctx.NextLocalVar("i")
	var inner strings.Builder
	inner.WriteString("let ")
	inner.WriteString(idxVar)
	inner.WriteString(" = 0; for (const ")
	inner.WriteString(entryVar)
	inner.WriteString(" of ")
	inner.WriteString(v)
	inner.WriteString(".entries()) {")
	if keyType != nil {
		keyVar := ctx.NextLocalVar("k")
		ctx.SetChildAccessor(keyVar)
		ctx.SetChildPathLiteral("{key:" + idxVar + ",failed:'mapKey'}")
		keyRT := ctx.CompileChild(keyType, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if keyRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		// A check that never reads the key (a `never` key reports without looking) leaves no dead binding.
		if spellsIdentifier(keyRT.Code, keyVar) {
			inner.WriteString("const " + keyVar + " = " + entryVar + "[0];")
		}
		if keyRT.Code != "" {
			inner.WriteString(keyRT.Code)
			// A dep-call envelope ends in `(pth.push(...), <call>, pth.pop())`, a parenthesised comma expression with no trailing
			// semicolon, so the next `const val0 = …` would lex as `(expr)const`. Append `;` for any non-terminator-ending key code.
			if last := keyRT.Code[len(keyRT.Code)-1]; last != ';' && last != '}' {
				inner.WriteString(";")
			}
		}
	}
	if valueType != nil {
		valVar := ctx.NextLocalVar("val")
		ctx.SetChildAccessor(valVar)
		ctx.SetChildPathLiteral("{key:" + idxVar + ",failed:'mapValue'}")
		valRT := ctx.CompileChild(valueType, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if valRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if spellsIdentifier(valRT.Code, valVar) {
			inner.WriteString("const " + valVar + " = " + entryVar + "[1];")
		}
		if valRT.Code != "" {
			inner.WriteString(valRT.Code)
			// Same statement-separator concern as the key half, this time before the loop's `i0++`.
			if last := valRT.Code[len(valRT.Code)-1]; last != ';' && last != '}' {
				inner.WriteString(";")
			}
		}
	}
	inner.WriteString(idxVar)
	inner.WriteString("++;}")
	body := inner.String()
	return RTCode{
		Code: "if (!(" + v + " instanceof Map)) {" + callRTErr(ctx, "map", "") + "} else {" + body + "}",
		Type: CodeS,
	}
}

// emitTemplateLiteralValidationErrors wraps emitTemplateLiteralValidate's boolean expression in an error push.
func emitTemplateLiteralValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	validateExpr := emitTemplateLiteralValidate(rt, ctx, v)
	if validateExpr.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{
		Code: "if (!(" + validateExpr.Code + ")) " + callRTErr(ctx, "templateLiteral", ""),
		Type: CodeS,
	}
}

// emitUnionValidationErrors delegates to the union's boolean validator: a union failure is ONE error, never a per-arm breakdown.
// The delegate takes THIS WALKER'S variant, else a `{numberMode}` error function rejects a value its own validator accepts.
// A union the walker does NOT inline is dep-called and resolves the plain hash.
// registerRTLookup records a CROSS-family edge: module.go's per-fn dangling-dep cascade cannot satisfy a validate dep ref.
// dispatch.go's cross-family fixpoint renders the entry, variant included, so no demand plumbing is needed here.
func emitUnionValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	// DataOnly = never: compile one member so the walker latches its leaf and this family throws like validate.
	if members := dataOnlyUnionMembers(rt, ctx); len(members) > 0 && isStrippedUnionMember(ctx.ResolveRef(members[0]), ctx) {
		return ctx.CompileChild(members[0], CodeS)
	}
	// Under checkUnknowns the plain validator accepts an undeclared key, so the strict error function must ask validateStrict.
	// CrossFamilyVariantHash keys it under the walker's variant, so a strict `numberMode` site reaches the matching entry.
	checkOp := "validate"
	switch {
	case ctx.ChecksUnknownKeys():
		checkOp = "validateStrict"
	case ctx.ChecksUnionMemberKeys():
		// Same reason as the strict case: the plain validator accepts a value this family's own validator rejects.
		checkOp = "validateUnionKeys"
	}
	validateHash := ctx.CrossFamilyVariantHash(checkOp) + "_" + rt.ID
	ctx.registerRTLookup(validateHash)
	return RTCode{
		Code: "if (!" + validateHash + ".fn(" + v + ")) " + callRTErr(ctx, "union", ""),
		Type: CodeS,
	}
}

// emitSetValidationErrors mirrors the Map emit with a single item type and `.values()` iteration.
// An item's path segment is {key: <iteration index>, failed: 'setKey'}: a Set item is data, not an address, and the marker
// parallels Map's key/value ones.
func emitSetValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	itemType := setItemType(rt, ctx)
	itemVar := ctx.NextLocalVar("item")
	idxVar := ctx.NextLocalVar("i")
	var inner strings.Builder
	inner.WriteString("let ")
	inner.WriteString(idxVar)
	inner.WriteString(" = 0; for (const ")
	inner.WriteString(itemVar)
	inner.WriteString(" of ")
	inner.WriteString(v)
	inner.WriteString(".values()) {")
	if itemType != nil {
		ctx.SetChildAccessor(itemVar)
		ctx.SetChildPathLiteral("{key:" + idxVar + ",failed:'setKey'}")
		itemRT := ctx.CompileChild(itemType, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if itemRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if itemRT.Code != "" {
			inner.WriteString(itemRT.Code)
			// Same statement-separator concern as the Map emitter: a dep-call envelope has no trailing `;`, so the following `i0++`
			// would lex as `(expr)i0++`.
			if last := itemRT.Code[len(itemRT.Code)-1]; last != ';' && last != '}' {
				inner.WriteString(";")
			}
		}
	}
	inner.WriteString(idxVar)
	inner.WriteString("++;}")
	body := inner.String()
	return RTCode{
		Code: "if (!(" + v + " instanceof Set)) {" + callRTErr(ctx, "set", "") + "} else {" + body + "}",
		Type: CodeS,
	}
}

// emitTupleMemberValidationErrors sets the element accessor (`v[i]`) and the position as the path literal before recursing.
// A rest member produces a for-loop in its own emit; an optional member gets the undefined-guard wrap.
func emitTupleMemberValidationErrors(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		// Non-serializable element — the slot must be undefined.
		idxLit := parentTuple(ctx).Index(rt, v)
		accessor := v + "[" + idxLit + "]"
		// The extra path literal threads the index through the access path.
		return RTCode{
			Code: "if (" + accessor + " !== undefined) " + callRTErr(ctx, "undefined", idxLit),
			Type: CodeS,
		}
	}
	if isRestTupleMember(rt) {
		iVar := ctx.NextLocalVar("i")
		// A typed tuple read at a counter is any member's type, so the item is cast to its own.
		item := v + "[" + iVar + "]"
		if ctx.TypedInput() {
			item = castTS(resolved, "", item, ctx)
		}
		ctx.SetChildAccessor(item)
		ctx.SetChildPathLiteral(iVar)
		childRT := ctx.CompileChild(rt.Child, CodeS)
		ctx.SetChildAccessor("")
		ctx.SetChildPathLiteral("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code == "" {
			return RTCode{Code: "", Type: CodeS}
		}
		return RTCode{
			Code: "for (let " + iVar + " = " + positionStr(rt) + "; " + iVar + " < " + parentTuple(ctx).RestEnd(v) + "; " + iVar + "++) {" + childRT.Code + "}",
			Type: CodeS,
		}
	}
	idxLit := parentTuple(ctx).Index(rt, v)
	accessor := v + "[" + idxLit + "]"
	ctx.SetChildAccessor(accessor)
	ctx.SetChildPathLiteral(idxLit)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	ctx.SetChildPathLiteral("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	if rt.Optional {
		return RTCode{
			Code: "if (" + accessor + " !== undefined) {" + childRT.Code + "}",
			Type: CodeS,
		}
	}
	return childRT
}
