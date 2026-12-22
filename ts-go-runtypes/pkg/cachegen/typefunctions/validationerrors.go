package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
func (ValidationErrorsEmitter) EmitCircularGuard(findCycle, skeleton *codenode.Node) *codenode.Node {
	return findCycleGuard("const cyR=", findCycle, skeleton,
		";if(cyR){er.push({path:pth.length?pth.concat(cyR):cyR,expected:'circular'});return er;}")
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
	// Guarded so a splice reports errors only for values of the right kind.
	appendCheck := func(check RTCode) {
		check = wrapFormatCheckPath(ctx, check)
		if guard := baseKindGuard(rt, ctx.Accessor(), ctx.NumberMode()); guard != nil {
			check = statements("if (", guard, ") {", check.Node, "}")
		}
		base = joinStatementCodes(base, check)
	}
	// `pth` is this validator's runtime path argument; format errors push relative to it.
	if base.Type == CodeS && rt != nil && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			if check := ctx.formatValidationErrorsCheck(rt, emitter, "pth", "er"); check != nil {
				appendCheck(RTCode{Node: check, Type: CodeS})
			}
		}
	}
	// patternProperties / propertyNames roll back each key's child errors, then add one canonical error if any key failed.
	if base.Type == CodeS && rt != nil && (len(rt.PatternProps) > 0 || len(rt.PropNames) > 0) {
		for _, patternProp := range rt.PatternProps {
			if ctx.ResolveRef(patternProp.Value) == nil {
				panic("validationErrors: unresolvable patternProperties value child")
			}
			keyRegex := ctx.hoistRegex("reKey", jsquote.Double(patternProp.Source))
			key := ctx.key("pk", ctx.Accessor())
			ctx.SetChildAccessor(ctx.Accessor().Index(key))
			childRT := ctx.CompileChild(patternProp.Value, CodeS)
			ctx.SetChildAccessor(nil)
			if childRT.Type == CodeNS || childRT.IsEmpty() {
				continue
			}
			okVar := ctx.NextLocalVar("pok")
			markVar := ctx.NextLocalVar("em")
			errArg := ctx.ArgName("εrr")
			var check codeBuilder
			check.add("let "+okVar+" = true;for (const ", key, " in ", ctx.Accessor(), ") {if (!", keyRegex,
				".test(", key, ")) continue;const "+markVar+" = "+errArg+".length;{", childRT.Node)
			check.text("}if (", errArg, ".length > ", markVar, ") {", errArg, ".length = ", markVar, ";", okVar, " = false;}}",
				"if (!", okVar, ") ", formats.FormatErrCall("pth", errArg, "object", "patternProperties", "pattern", jsquote.Single(patternProp.Source)))
			appendCheck(check.done(CodeS))
		}
		for _, propNames := range rt.PropNames {
			if ctx.ResolveRef(propNames) == nil {
				panic("validationErrors: unresolvable propertyNames child")
			}
			key := ctx.key("pk", ctx.Accessor())
			ctx.SetChildAccessor(key)
			childRT := ctx.CompileChild(propNames, CodeS)
			ctx.SetChildAccessor(nil)
			if childRT.Type != CodeNS && !childRT.IsEmpty() {
				okVar := ctx.NextLocalVar("pok")
				markVar := ctx.NextLocalVar("em")
				errArg := ctx.ArgName("εrr")
				var check codeBuilder
				check.add("let "+okVar+" = true;for (const ", key, " in ", ctx.Accessor(),
					") {const "+markVar+" = "+errArg+".length;{", childRT.Node)
				check.text("}if (", errArg, ".length > ", markVar, ") {", errArg, ".length = ", markVar, ";", okVar, " = false;}}",
					"if (!", okVar, ") ", formats.FormatErrCall("pth", errArg, "object", "propertyNames", "propertyNames", "true"))
				appendCheck(check.done(CodeS))
			}
		}
	}
	// A non-array value reports only the base error.
	if base.Type == CodeS && rt != nil && len(rt.Contains) > 0 {
		for _, containsCheck := range rt.Contains {
			if ctx.ResolveRef(containsCheck.Child) == nil {
				panic("validationErrors: unresolvable contains child — dropping it would silently weaken validation")
			}
			loop := containsLoop(ctx, rt)
			ctx.SetChildAccessor(loop.item)
			childRT := ctx.CompileChild(containsCheck.Child, CodeS)
			ctx.SetChildAccessor(nil)
			nVar := ctx.NextLocalVar("cn")
			var check codeBuilder
			switch {
			case childRT.Type == CodeNS:
				// CodeNS (never-like) child matches nothing.
				check.text("const ", nVar, " = 0;")
			case childRT.IsEmpty():
				// any/unknown child matches every item.
				check.add("const "+nVar+" = ", loop.count, ";")
			default:
				markVar := ctx.NextLocalVar("em")
				errArg := ctx.ArgName("εrr")
				check.add("let "+nVar+" = 0;", loop.head, "{const "+markVar+" = "+errArg+".length;{", childRT.Node)
				check.text("}if (", errArg, ".length === ", markVar, ") ", nVar, "++;else ", errArg, ".length = ", markVar, ";}")
			}
			check.text("if (", nVar, " < ", formats.FormatNumber(containsCheck.Min), ") ",
				formats.FormatErrCall("pth", "er", loop.expected, "contains", "minContains", formats.FormatNumber(containsCheck.Min)))
			if containsCheck.Max >= 0 {
				check.text(";if (", nVar, " > ", formats.FormatNumber(containsCheck.Max), ") ",
					formats.FormatErrCall("pth", "er", loop.expected, "contains", "maxContains", formats.FormatNumber(containsCheck.Max)))
			}
			appendCheck(check.done(CodeS))
		}
	}
	return base
}

// wrapFormatCheckPath: format errors snapshot `pth.slice()` (formats.FormatErrCall), so without the node's segments
// pushed a failure at a property, array element or map entry reports `path: []`.
func wrapFormatCheckPath(ctx *EmitContext, check RTCode) RTCode {
	path, length := ctx.AccessPath(nil)
	if length == 0 {
		return check
	}
	pthArg := ctx.ArgName("pλth")
	var tracked codeBuilder
	tracked.text(pthArg, ".push(")
	tracked.nodes.Inline(path)
	tracked.text(");")
	tracked.code(check)
	tracked.text(missingEnd(check), popPath(pthArg, length, ";"))
	return tracked.done(CodeS)
}

// baseKindGuard returns an expression that is true when v matches the base kind, gating format-specific error checks so
// they don't run on type-mismatched values. Returns nil when no guard applies, which no format emitter should ever hit.
func baseKindGuard(rt *reflection.RunType, v *codenode.Accessor, numberMode string) *codenode.Node {
	if rt == nil {
		return nil
	}
	switch rt.Kind {
	case reflection.KindString:
		return typeofCheck(v, "string")
	case reflection.KindNumber:
		return numberBaseCheck(numberMode, v)
	case reflection.KindBigInt:
		return typeofCheck(v, "bigint")
	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// A Temporal compare() throws on a non-Temporal value: gate on instanceof so a wrong-type value yields a clean base-kind error.
			return instanceOf(v, info.Builtin)
		}
		// The Map / Set structural formats read `.size`: guard on the collection
		// class so a wrong-kind value reports only the base error.
		if rt.SubKind == reflection.SubKindMap {
			return instanceOf(v, "Map")
		}
		if rt.SubKind == reflection.SubKindSet {
			return instanceOf(v, "Set")
		}
		if rt.SubKind == reflection.SubKindUrl {
			return instanceOf(v, "URL")
		}
		// Native Date format: guard the min/max bound check so it runs only on a valid Date — `.getTime()` on a non-Date would throw.
		return codenode.Code(v, " instanceof Date && !isNaN(", v, ".getTime())")
	case reflection.KindArray, reflection.KindTuple:
		// Structural array formats read `.length` — guard so a wrong-kind value (null!) reports only the base error instead of throwing.
		return isArray(v)
	case reflection.KindObjectLiteral, reflection.KindObject:
		// Structural object formats read Object.keys — same throw guard.
		return codenode.Code("typeof ", v, " === 'object' && ", v, " !== null")
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindNull, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

// EmitVisitor arms emit CodeS statements appending errors via callRTErr, or recurse with the path set by SetChildSegment.
// An unsupported kind emits CodeNS: the walker latches it and the renderer drops the factory, as in ValidateEmitter.
func (ValidationErrorsEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindString:
		return ifErr(ctx, "string", "typeof ", v, " !== 'string'")

	case reflection.KindNumber:
		// Default Number.isFinite rejects NaN / Infinity / -Infinity along with non-numbers; the numberMode ValidateOption swaps in
		// the looser typeof / notNaN base check, kept in lockstep with the validate emitter via numberBaseCheck.
		return ifErr(ctx, "number", "!(", numberBaseCheck(ctx.NumberMode(), v), ")")

	case reflection.KindBoolean:
		return ifErr(ctx, "boolean", "typeof ", v, " !== 'boolean'")

	case reflection.KindBigInt:
		return ifErr(ctx, "bigint", "typeof ", v, " !== 'bigint'")

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not round-trip.
		return RTCode{Type: CodeNS}

	case reflection.KindNull:
		return ifErr(ctx, "null", v, " !== null")

	case reflection.KindUndefined:
		// `typeof` so a `var v` reference that has not been assigned yet still passes.
		return ifErr(ctx, "undefined", "typeof ", v, " !== 'undefined'")

	case reflection.KindVoid:
		// void accepts only undefined; null is rejected (matches validate).
		return ifErr(ctx, "void", v, " !== undefined")

	case reflection.KindAny, reflection.KindUnknown:
		// The reference returns a noop here: Finalize collapses the empty body to `return er` and flags the factory as a noop, so
		// the renderer skips it and consumers fall through to `() => []`.
		if ctx.IsRoot() {
			ctx.EmitDiagnosticSlot(SlotRootAnyUnknown)
		}
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		// Every value is an error against `never`: no type check, just record unconditionally.
		return statements(callRTErr(ctx, "never", nil), ";")

	case reflection.KindObject:
		// Strict TS `object` type: non-null and not a primitive. Same gate as validate.
		return ifErr(ctx, "objectLiteral", "!(typeof ", v, " === 'object' && ", v, " !== null)")

	case reflection.KindRegexp:
		// Refused like validate: DataOnly strips RegExp.
		return RTCode{Type: CodeNS}

	case reflection.KindLiteral:
		return emitLiteralValidationErrors(rt, ctx)

	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return statements(callRTErr(ctx, "enum", nil), ";")
		}
		return ifErr(ctx, "enum", "!(", enumCheck(rt, v), ")")

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindDate {
			// Date instance AND a valid date (rejects `new Date('not a date')`).
			return ifErr(ctx, "date", "!(", v, " instanceof Date) || isNaN(", ctx.depValExpr(v), ".getTime())")
		}
		if rt.SubKind == reflection.SubKindUrl {
			return ifErr(ctx, "URL", "!(", v, " instanceof URL)")
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Temporal types have no invalid state, so instanceof suffices; the expected-name carries the qualified type.
			return ifErr(ctx, info.Builtin, "!(", v, " instanceof "+info.Builtin+")")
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
			return RTCode{Type: CodeNS}
		}
		// Future subkinds — silent skip.
		return RTCode{Type: CodeNS}

	case reflection.KindPromise:
		// Refused like validate: DataOnly strips a thenable.
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectValidationErrors(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyValidationErrors(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignatureValidationErrors(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// Refused like validate: DataOnly strips every callable.
		return RTCode{Type: CodeNS}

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
			return RTCode{Type: CodeS}
		}
		// A symbol / function element comes back CodeNS: alwaysThrow at the root, absorbed at a property (T3, as in validate.go).
		index := ctx.counter("i")
		ctx.SetChildAccessor(v.Index(index))
		ctx.SetChildSegment(index.Node())
		childRT := ctx.CompileChild(rt.Child, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		// A child with no body (a KindAny element) reduces to the bare array guard.
		if !childRT.IsEmpty() {
			childRT = statements("for (let ", index, " = 0; ", index, " < ", v, ".length; ", index, "++) {", childRT.Node, "}")
		}
		return errElse(ctx, codenode.Code("!Array.isArray(", v, ")"), "array", childRT)

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

// EmitDependencyCall returns the call into a pre-rendered child validationErrors entry, wrapped in a
// `pth.push(...) , <call> , pth.pop()…` envelope so the child's errors carry the right access-path prefix.
// An override child gets its own copy of the path instead: user code may keep the array, and the live one is reused.
func (ValidationErrorsEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.walker.OverrideOpKey != "" && rt.Overrides[ctx.walker.OverrideOpKey] != "" {
		pthArg := ctx.ArgName("pλth")
		ownPath := textNode(pthArg + ".slice()")
		if path, _ := ctx.AccessPath(nil); path != nil {
			ownPath = codenode.Wrap(pthArg+".concat([", path, "])")
		}
		return ctx.emitDepCall(childID, ctx.depValExpr(ctx.Accessor()), ",", ownPath, ","+ctx.ArgName("εrr"))
	}
	return ctx.emitPathTrackedDepCall(childID)
}

// Finalize marks an empty body as the noop `return er`; otherwise the walker has already appended `return er`.
func (ValidationErrorsEmitter) Finalize(root codenode.Value) (*codenode.Node, bool) {
	if root == codenode.ValueEmpty {
		return textNode("return er"), true
	}
	return nil, false
}

// callRTErr records an error at the node's path; extra is a trailing segment the runtime path does not hold.
func callRTErr(ctx *EmitContext, expected string, extra *codenode.Node) *codenode.Node {
	var call codenode.Builder
	call.Node(ctx.UsePureFn(purefnids.NewRunTypeErr))
	call.Text("(", ctx.ArgName("pλth"), ",", ctx.ArgName("εrr"), ",", quoteJS(expected))
	if path, length := ctx.AccessPath(extra); length > 0 {
		call.Text(",[")
		call.Inline(path)
		call.Text("]")
	}
	call.Text(")")
	return call.Done()
}

// ifErr is `if (failed) <error>`, failed given as codenode parts.
func ifErr(ctx *EmitContext, expected string, failed ...any) RTCode {
	var statement codeBuilder
	statement.text("if (")
	statement.add(failed...)
	statement.text(") ")
	statement.node(callRTErr(ctx, expected, nil))
	return statement.done(CodeS)
}

func checkOrErr(ctx *EmitContext, check RTCode, expected string) RTCode {
	return ifErr(ctx, expected, "!(", check.Node, ")")
}

func errElse(ctx *EmitContext, failed *codenode.Node, expected string, body RTCode) RTCode {
	if body.IsEmpty() {
		return ifErr(ctx, expected, failed)
	}
	return statements("if (", failed, ") {", callRTErr(ctx, expected, nil), "} else {", body.Node, "}")
}

// emitLiteralValidationErrors wraps emitLiteral's boolean expression in `if (!(<expr>)) <error>`.
func emitLiteralValidationErrors(rt *reflection.RunType, ctx *EmitContext) RTCode {
	validateExpr := emitLiteral(rt, ctx.Accessor())
	if validateExpr.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if validateExpr.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return checkOrErr(ctx, validateExpr, "literal")
}

// emitObjectValidationErrors records one error when the object guard fails, else each child's own error statements.
// Children are filtered as in emitObjectValidate: static and method-shaped kinds dropped, a function-typed property dropped
// through its own empty emit.
func emitObjectValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	// Refused like validate: a callable interface is function-like at every position.
	if objectCallSignatureChild(rt, ctx) != nil {
		return RTCode{Type: CodeNS}
	}

	var childrenParts []RTCode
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
			return RTCode{Type: CodeNS}
		}
		if childRT.IsEmpty() {
			continue
		}
		hasContributingChild = true
		if !memberIsOptional(resolved) {
			allOptional = false
			if !arrayCarriesName(resolved.Name) {
				hasArrayProofRequiredProp = true
			}
		}
		childrenParts = append(childrenParts, childRT)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesValidationErrors(rt, indexSigs, ctx, v)
		if idxRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !idxRT.IsEmpty() {
			hasContributingChild = true
			allOptional = false
			childrenParts = append(childrenParts, idxRT)
		}
	}
	childrenCode := joinStatementCodes(childrenParts...)

	var notObject codenode.Builder
	notObject.Add("!(typeof ", v, " === 'object' && ", v, " !== null")
	// Same guard, same condition as emitObjectValidate: without it a `{}` validator accepts `[]`, `new Date()` or `new Map()`,
	// and an index-signature object accepts them too (a for-in enumerates nothing, so the per-key check is vacuous).
	// The two families must answer alike or the createValidateFn / createGetValidationErrorsFn agreement breaks (fuzz oracle O4).
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasIndexSig, hasArrayProofRequiredProp) {
		notObject.Add(" && !Array.isArray(", v, ") && Object.prototype.toString.call(", v, ") === '[object Object]'")
	}
	notObject.Text(")")

	expected := "objectLiteral"
	if rt.Kind == reflection.KindClass {
		expected = "class"
	}

	// Runs AFTER the property errors, inside the `else` where `v` is a non-null object, so entries interleave per node.
	// emitsUnknownKeyCheck decides, the same call emitObjectValidate makes.
	unknownKeyPrologue := ""
	var unknownKeyErrors *codenode.Node
	if emitsUnknownKeyCheck(rt, ctx, nil) {
		// No array skip: an array with every declared prop passes the property checks and the validator rejects its indices,
		// so skipping it here would leave a rejected value with no errors.
		unknownKeyPrologue, unknownKeyErrors = emitParentUnknownKeyErrors(rt, ctx, expected)
	}
	body := joinStatementCodes(RTCode{Node: textNode(unknownKeyPrologue)}, childrenCode, RTCode{Node: unknownKeyErrors})

	return errElse(ctx, notObject.Done(), expected, body)
}

// emitPropertyValidationErrors handles KindProperty / KindPropertySignature, setting the accessor and the property name as
// the child path literal before recursing, then wrapping an optional property in a presence guard.
func emitPropertyValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// Directly DataOnly-stripped value — drop the property, matching `DataOnly<{a: symbol}>` = `{}`.
		return RTCode{Type: CodeS}
	}
	accessor := v.Member(rt.Name, rt.IsSafeName)
	ctx.SetChildAccessor(accessor)
	ctx.SetChildSegment(textNode(quoteJS(rt.Name)))
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	ctx.SetChildSegment(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	// Presence twin of emitPropertyValidate's: a REQUIRED member whose type imposes no VALUE check (`unknown` / `any`) must
	// still REPORT a missing key, or validate rejects `{}` against `{foo: unknown}` while this family returns no errors.
	// The label is the child's own kind, and the property name rides the trailing path segment, since the child frame that
	// would carry it is never pushed.
	if childRT.IsEmpty() || isNoopForValidationErrors(rt.Child, ctx) {
		if rt.Optional {
			return RTCode{Type: CodeS}
		}
		expected := "unknown"
		if resolved.Kind == reflection.KindAny {
			expected = "any"
		}
		return statements("if (!(", namedPropertyInTest(rt.Name, v), ")) ", callRTErr(ctx, expected, textNode(quoteJS(rt.Name))), ";")
	}
	if rt.Optional {
		return statements("if (", propertyPresenceTest(rt, v, accessor), ") {", childRT.Node, "}")
	}
	return childRT
}

func emitIndexSignatureValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitIndexSignaturesValidationErrors(nil, []*reflection.RunType{rt}, ctx, v)
}

// emitIndexSignaturesValidationErrors emits one narrowest-first loop; single catch-all records stay flat.
func emitIndexSignaturesValidationErrors(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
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
		return RTCode{Type: CodeS}
	}
	type errorArm struct {
		guard *codenode.Node
		code  RTCode
	}
	key := ctx.key("k", v)
	arms := make([]errorArm, 0, len(ordered))
	for _, sig := range ordered {
		guard := indexSignatureKeyGuard(sig, ctx, key)
		ctx.SetChildAccessor(v.Index(key))
		ctx.SetChildSegment(key.Node())
		childRT := ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, errorArm{guard: guard, code: childRT})
	}
	if len(arms) == 1 && arms[0].guard == nil && arms[0].code.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
		publishSiblingPatternsForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	body.add("for (const ", key, " in ", v, ") {if (", unsafeKeyCheck(key), ") { ",
		callRTErr(ctx, "safe property name", key.Node()), "; continue; } ")
	if skip := siblingNamedSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
		body.text(" ")
	}
	if skip := siblingPatternSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
		body.text(" ")
	}
	if len(arms) == 1 && arms[0].guard == nil {
		body.text("{")
		body.code(arms[0].code)
		body.text("}")
	} else {
		hasCatchAll := false
		for i, arm := range arms {
			if arm.guard != nil {
				if i > 0 {
					body.text(" else ")
				}
				body.text("if (")
				body.node(arm.guard)
				body.text(") {")
				body.code(arm.code)
				body.text("}")
				continue
			}
			hasCatchAll = true
			if !arm.code.IsEmpty() {
				if i == 0 {
					body.text("{")
				} else {
					body.text(" else {")
				}
				body.code(arm.code)
				body.text("}")
			}
			break
		}
		if !hasCatchAll {
			body.add(" else ", callRTErr(ctx, "never", key.Node()), ";")
		}
	}
	body.text("}")
	return body.done(CodeS)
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
func emitTupleValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		return ifErr(ctx, "tuple", "!(Array.isArray(", v, ") && ", v, ".length === 0)")
	}
	var bodyParts []RTCode
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		bodyParts = append(bodyParts, childRT)
	}
	body := joinStatementCodes(bodyParts...)

	var notTuple codenode.Builder
	notTuple.Add("!Array.isArray(", v, ")")
	if lengthFails := wireTupleOf(rt, ctx).LengthFails(v); lengthFails != nil {
		notTuple.Add(" || ", lengthFails)
	}
	return errElse(ctx, notTuple.Done(), "tuple", body)
}

// emitMapValidationErrors records one 'map' error on a mismatch, else walks `v.entries()` checking each key and value.
// A path segment is `{key: <iteration index>, failed: 'mapKey'|'mapValue'}`: the index is the only pointer that survives a
// non-PropertyKey Map key (object / symbol / null) and the one value Standard Schema's getDotPath can read.
func emitMapValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	entry := ctx.element("entry", v)
	index := ctx.counter("i")
	// The guard's error call is written after the children compile, so its pure fn registers after theirs.
	var inner codeBuilder
	inner.add("let ", index, " = 0; for (const ", entry, " of ", v, ".entries()) {")
	if keyType != nil {
		key := ctx.element("k", entry)
		ctx.SetChildAccessor(key)
		ctx.SetChildSegment(codenode.Wrap("{key:", index.Node(), ",failed:'mapKey'}"))
		keyRT := ctx.CompileChild(keyType, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if keyRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		// A check that never reads the key (a `never` key reports without looking) leaves no dead binding.
		if spellsIdentifier(keyRT.Src(), key.Text()) {
			inner.add("const ", key, " = ", entry.At(0), ";")
		}
		// A dep-call envelope `(pth.push(...), <call>, pth.pop())` has no `;`: without one the next `const` lexes as a call.
		inner.code(fullStopCode(keyRT))
	}
	if valueType != nil {
		value := ctx.element("val", entry)
		ctx.SetChildAccessor(value)
		ctx.SetChildSegment(codenode.Wrap("{key:", index.Node(), ",failed:'mapValue'}"))
		valRT := ctx.CompileChild(valueType, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if valRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if spellsIdentifier(valRT.Src(), value.Text()) {
			inner.add("const ", value, " = ", entry.At(1), ";")
		}
		inner.code(fullStopCode(valRT))
	}
	inner.add(index, "++;}")
	return errElse(ctx, codenode.Code("!(", v, " instanceof Map)"), "map", inner.done(CodeS))
}

// emitTemplateLiteralValidationErrors wraps emitTemplateLiteralValidate's boolean expression in an error push.
func emitTemplateLiteralValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	validateExpr := emitTemplateLiteralValidate(rt, ctx, v)
	if validateExpr.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return checkOrErr(ctx, validateExpr, "templateLiteral")
}

// emitUnionValidationErrors delegates to the union's boolean validator: a union failure is ONE error, never a per-arm breakdown.
// The delegate takes THIS WALKER'S variant, else a `{numberMode}` error function rejects a value its own validator accepts.
// A union the walker does NOT inline is dep-called and resolves the plain hash.
// registerRTLookup records a CROSS-family edge: module.go's per-fn dangling-dep cascade cannot satisfy a validate dep ref.
// dispatch.go's cross-family fixpoint renders the entry, variant included, so no demand plumbing is needed here.
func emitUnionValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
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
	return ifErr(ctx, "union", "!", ctx.registerRTLookup(validateHash), ".fn(", v, ")")
}

// emitSetValidationErrors mirrors the Map emit with a single item type and `.values()` iteration.
// An item's path segment is {key: <iteration index>, failed: 'setKey'}: a Set item is data, not an address, and the marker
// parallels Map's key/value ones.
func emitSetValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	itemType := setItemType(rt, ctx)
	item := ctx.element("item", v)
	index := ctx.counter("i")
	// The guard's error call is written after the item compiles, as in the Map arm.
	var inner codeBuilder
	inner.add("let ", index, " = 0; for (const ", item, " of ", v, ".values()) {")
	if itemType != nil {
		ctx.SetChildAccessor(item)
		ctx.SetChildSegment(codenode.Wrap("{key:", index.Node(), ",failed:'setKey'}"))
		itemRT := ctx.CompileChild(itemType, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if itemRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		inner.code(fullStopCode(itemRT))
	}
	inner.add(index, "++;}")
	return errElse(ctx, codenode.Code("!(", v, " instanceof Set)"), "set", inner.done(CodeS))
}

// emitTupleMemberValidationErrors sets the element accessor (`v[i]`) and the position as the path literal before recursing.
// A rest member produces a for-loop in its own emit; an optional member gets the undefined-guard wrap.
func emitTupleMemberValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		// Non-serializable element — the slot must be undefined.
		// The extra segment threads the index through the access path.
		tuple := parentTuple(ctx)
		return statements("if (", tuple.Read(rt, v), " !== undefined) ", callRTErr(ctx, "undefined", tuple.Index(rt, v)))
	}
	if isRestTupleMember(rt) {
		index := ctx.counter("i")
		// A typed tuple read at a counter is any member's type, so the item is cast to its own.
		item := v.Index(index)
		if ctx.TypedInput() {
			item = castTS(resolved, "", item, ctx)
		}
		ctx.SetChildAccessor(item)
		ctx.SetChildSegment(index.Node())
		childRT := ctx.CompileChild(rt.Child, CodeS)
		ctx.SetChildAccessor(nil)
		ctx.SetChildSegment(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if childRT.IsEmpty() {
			return RTCode{Type: CodeS}
		}
		return statements("for (let ", index, " = "+positionStr(rt)+"; ", index, " < ", parentTuple(ctx).RestEnd(v), "; ", index, "++) {",
			childRT.Node, "}")
	}
	tuple := parentTuple(ctx)
	accessor := tuple.Read(rt, v)
	ctx.SetChildAccessor(accessor)
	ctx.SetChildSegment(tuple.Index(rt, v))
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	ctx.SetChildSegment(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if rt.Optional {
		return statements("if (", accessor, " !== undefined) {", childRT.Node, "}")
	}
	return childRT
}
