package typefunctions

import (
	"strings"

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

// Args: the current value, the path accumulator and the error accumulator.
func (ValidationErrorsEmitter) Args() []ArgSpec {
	return []ArgSpec{
		{Name: "v", Default: ""},
		{Name: "pth", Default: "[]"},
		{Name: "er", Default: "[]"},
	}
}

// EmitCircularGuard returns early on a cycle: descending would recurse forever on the cyclic value.
func (ValidationErrorsEmitter) EmitCircularGuard(ctx *EmitContext, findCycle, skeleton *codenode.Node) *codenode.Node {
	pth, errs := ctx.pathArgument(), ctx.errorsArgument()
	cycle, line := declareCycle(ctx.Accessor(), findCycle, skeleton)
	return codenode.Code(line, "if(", cycle, "){", errs, ".push({path:", pth, ".length?", pth, ".concat(", cycle, "):", cycle,
		",expected:'circular'});return ", errs, "}")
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
	reportInvalidParams(rt, ctx)
	// Guarded so a splice reports errors only for values of the right kind.
	appendCheck := func(check RTCode) {
		check = wrapFormatCheckPath(ctx, check)
		if guard := baseKindGuard(rt, ctx.Accessor(), ctx.formatValExpr(rt), ctx.NumberMode()); guard != nil {
			check = statements("if(", guard.Ungrouped(), "){", check.Node, "}")
		}
		base = joinStatementCodes(base, check)
	}
	if base.Type == CodeS && rt != nil && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			if check := ctx.formatValidationErrorsCheck(rt, emitter, ctx.pathArgument(), ctx.errorsArgument()); check != nil {
				appendCheck(RTCode{Node: check, Type: CodeS})
			}
		}
	}
	// patternProperties / propertyNames report one error per failed check, never a failed key's own errors.
	if base.Type == CodeS && rt != nil && (len(rt.PatternProps) > 0 || len(rt.PropNames) > 0) {
		for _, patternProp := range rt.PatternProps {
			resolved := ctx.ResolveRef(patternProp.Value)
			if resolved == nil {
				panic("validationErrors: unresolvable patternProperties value child")
			}
			key := ctx.key("pk", ctx.Accessor())
			skip := skipUnset(rt, ctx, key, ctx.Accessor())
			refusesAll := checkedMatchOf(ctx, resolved) == matchesNone
			var childRT RTCode
			if !refusesAll {
				ctx.SetChildAccessor(ctx.Accessor().Index(key))
				childRT = ctx.CompileChild(patternProp.Value, CodeS)
				ctx.SetChildAccessor(nil)
				if childRT.Type == CodeNS || childRT.IsEmpty() {
					continue
				}
			}
			keyRegex := ctx.hoistRegex(patternProp.Source)
			refused := formatErrCall(ctx, "object", "patternProperties", "pattern", jsquote.Single(patternProp.Source))
			if refusesAll {
				appendCheck(statements("for(const ", key, " in ", ctx.Accessor(), ")", skip, "{if(", keyRegex, ".test(", key, ")){", refused, ";break}}"))
				continue
			}
			okVar := ctx.element("pok", nil)
			var check codeBuilder
			check.add("let ", okVar, "=true;{", droppedErrors(ctx), "for(const ", key, " in ", ctx.Accessor(), ")", skip, "{if(!", keyRegex,
				".test(", key, "))continue;{", childRT.Node)
			check.add("}if(", ctx.errorsArgument(), ".length>1){", okVar, "=false;break}}}if(!", okVar, ")", refused)
			appendCheck(check.done(CodeS))
		}
		for _, propNames := range rt.PropNames {
			resolved := ctx.ResolveRef(propNames)
			if resolved == nil {
				panic("validationErrors: unresolvable propertyNames child")
			}
			key := ctx.key("pk", ctx.Accessor())
			skip := skipUnset(rt, ctx, key, ctx.Accessor())
			if checkedMatchOf(ctx, resolved) == matchesNone {
				appendCheck(statements("for(const ", ctx.declared(key, skip), " in ", ctx.Accessor(), ")", skip, "{",
					formatErrCall(ctx, "object", "propertyNames", "propertyNames", "true"), ";break}"))
				continue
			}
			ctx.SetChildAccessor(key)
			childRT := ctx.CompileChild(propNames, CodeS)
			ctx.SetChildAccessor(nil)
			if childRT.Type != CodeNS && !childRT.IsEmpty() {
				var check codeBuilder
				okVar := ctx.element("pok", nil)
				check.add("let ", okVar, "=true;{", droppedErrors(ctx), "for(const ", ctx.declared(key, codenode.Code(skip, childRT.Node)), " in ", ctx.Accessor(),
					")", skip, "{{", childRT.Node)
				check.add("}if(", ctx.errorsArgument(), ".length>1){", okVar, "=false;break}}}if(!", okVar, ")",
					formatErrCall(ctx, "object", "propertyNames", "propertyNames", "true"))
				appendCheck(check.done(CodeS))
			}
		}
	}
	if base.Type == CodeS && rt != nil && len(rt.Contains) > 0 {
		for _, containsCheck := range rt.Contains {
			resolved := ctx.ResolveRef(containsCheck.Child)
			if resolved == nil {
				panic("validationErrors: unresolvable contains child — dropping it would silently weaken validation")
			}
			if checkedMatchOf(ctx, resolved) == matchesNone {
				if !noneFits(containsCheck) {
					appendCheck(RTCode{Node: formatErrCall(ctx, containsExpected(rt), "contains", "minContains", formats.FormatNumber(containsCheck.Min)), Type: CodeS})
				}
				continue
			}
			loop := containsLoop(ctx, rt, ctx.Accessor())
			ctx.SetChildAccessor(loop.item)
			childRT := ctx.CompileChild(containsCheck.Child, CodeS)
			ctx.SetChildAccessor(nil)
			if childRT.Type == CodeNS {
				panic("validationErrors: contains child did not compile — dropping it would silently weaken validation")
			}
			nVar := ctx.NextLocalVar("cn")
			var check codeBuilder
			switch {
			case childRT.IsEmpty():
				// any/unknown child matches every item.
				check.add("const "+nVar+"=", containsCount(rt, ctx.Accessor()), ";")
			default:
				check.add("let "+nVar+"=0;{", droppedErrors(ctx), loop.head(childRT.Node), "{{", childRT.Node)
				check.add("}if(", ctx.errorsArgument(), ".length===1)"+nVar+"++;else ", ctx.errorsArgument(), ".length=1}}")
			}
			check.add("if("+nVar+"<"+formats.FormatNumber(containsCheck.Min)+")",
				formatErrCall(ctx, containsExpected(rt), "contains", "minContains", formats.FormatNumber(containsCheck.Min)))
			if containsCheck.Max >= 0 {
				check.add(";if("+nVar+">"+formats.FormatNumber(containsCheck.Max)+")",
					formatErrCall(ctx, containsExpected(rt), "contains", "maxContains", formats.FormatNumber(containsCheck.Max)))
			}
			appendCheck(check.done(CodeS))
		}
	}
	return base
}

// droppedErrors shadows the error list in its block; its nameless first error tells newRunTypeErr to keep only one more.
// A valid value may drop any number of errors, so none may count toward the limit.
// Typed: scriptc passes on a copy of an untyped array, losing its errors.
func droppedErrors(ctx *EmitContext) *codenode.Node {
	typed := codenode.Annotation(ctx.walker.ts().only(rowErrorList.fixed), false)
	return codenode.Code("const ", ctx.errorsArgument(), typed, "=[{path:[],expected:''}];")
}

// wrapFormatCheckPath: a format error's path is `pth` alone (formats.FormatErrCall), so an unpushed segment is lost.
func wrapFormatCheckPath(ctx *EmitContext, check RTCode) RTCode {
	path, length := ctx.AccessPath(nil)
	if length == 0 {
		return check
	}
	pth := ctx.pathArgument()
	return statements(pth, ".push(", path, ");", check.Node.FullStop(), popPath(pth, length, ";"))
}

// baseKindGuard gates format checks to values of the base kind; nil when no guard applies, which no format should hit.
//
//mion:every-kind TestBaseKindGuard_EveryKindHasARow
func baseKindGuard(rt *reflection.RunType, v, date *codenode.Accessor, numberMode string) *codenode.Node {
	if rt == nil {
		return nil
	}
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return typeofCheck(v, "string")
	case reflection.KindNumber:
		return numberBaseCheck(numberMode, v)
	case reflection.KindBigInt:
		return typeofCheck(v, "bigint")
	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// A Temporal compare() throws on a non-Temporal value.
			return instanceOf(v, info.Builtin)
		}
		// The Map / Set formats read `.size`, so a wrong-kind value must stop at the base error.
		if rt.SubKind == reflection.SubKindMap {
			return instanceOf(v, "Map")
		}
		if rt.SubKind == reflection.SubKindSet {
			return instanceOf(v, "Set")
		}
		if rt.SubKind == reflection.SubKindUrl {
			return instanceOf(v, "URL")
		}
		if rt.SubKind == reflection.SubKindNone {
			return objectGuard(v, nil)
		}
		// `.getTime()` on a non-Date would throw.
		return codenode.Code(v, " instanceof Date&&!isNaN(", date, ".getTime())")
	case reflection.KindArray, reflection.KindTuple:
		// Array formats read `.length`, which throws on null.
		return isArray(v)
	case reflection.KindObjectLiteral, reflection.KindObject:
		// Structural object formats read Object.keys — same throw guard.
		return codenode.Code("typeof ", v, "==='object'&&", v, "!==null")
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindNull, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (ValidationErrorsEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindString:
		return ifErr(ctx, "string", "typeof ", v, "!=='string'")

	case reflection.KindNumber:
		// numberBaseCheck keeps this in lockstep with the validate emitter.
		return ifErr(ctx, "number", codenode.Not(numberBaseCheck(ctx.NumberMode(), v)))

	case reflection.KindBoolean:
		return ifErr(ctx, "boolean", "typeof ", v, "!=='boolean'")

	case reflection.KindBigInt:
		return ifErr(ctx, "bigint", "typeof ", v, "!=='bigint'")

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not round-trip.
		return RTCode{Type: CodeNS}

	case reflection.KindNull:
		return ifErr(ctx, "null", v, "!==null")

	case reflection.KindUndefined:
		// `typeof` so a `var v` reference that has not been assigned yet still passes.
		return ifErr(ctx, "undefined", "typeof ", v, "!=='undefined'")

	case reflection.KindVoid:
		// void accepts only undefined; null is rejected (matches validate).
		return ifErr(ctx, "void", v, "!==undefined")

	case reflection.KindAny, reflection.KindUnknown:
		// Finalize collapses the empty body to a noop: the renderer skips the factory and consumers fall back to `() => []`.
		if ctx.IsRoot() {
			ctx.EmitDiagnosticSlot(SlotRootAnyUnknown)
		}
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		// Every value is an error against `never`: no type check, just record unconditionally.
		return statements(callRTErr(ctx, "never", nil), ";")

	case reflection.KindObject:
		// Strict TS `object` type: non-null and not a primitive. Same gate as validate.
		return ifErr(ctx, "objectLiteral", "!(typeof ", v, "==='object'&&", v, "!==null)")

	case reflection.KindRegexp:
		// Refused like validate: DataOnly strips RegExp.
		return RTCode{Type: CodeNS}

	case reflection.KindLiteral:
		return emitLiteralValidationErrors(rt, ctx)

	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return statements(callRTErr(ctx, "enum", nil), ";")
		}
		return ifErr(ctx, "enum", codenode.Not(enumCheck(rt, v)))

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindDate {
			// Date instance AND a valid date (rejects `new Date('not a date')`).
			return ifErr(ctx, "date", codenode.Not(v, " instanceof Date"), "||isNaN(", ctx.methodOwner(ctx.depValExpr(v), typeDate), ".getTime())")
		}
		if rt.SubKind == reflection.SubKindUrl {
			return ifErr(ctx, "URL", codenode.Not(v, " instanceof URL"))
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Temporal types have no invalid state, so instanceof suffices; the expected-name carries the qualified type.
			return ifErr(ctx, info.Builtin, codenode.Not(v, " instanceof "+info.Builtin))
		}
		if rt.SubKind == reflection.SubKindNone {
			return emitObjectValidationErrors(rt, ctx, v)
		}
		if rt.SubKind == reflection.SubKindMap {
			return entriesErrors(ctx, v, mapEntries(rt, ctx))
		}
		if rt.SubKind == reflection.SubKindSet {
			return entriesErrors(ctx, v, setEntries(rt, ctx))
		}
		if rt.SubKind == reflection.SubKindNonSerializable {
			// CodeNS makes the renderer emit a throw-factory.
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
			childRT = countLoop(index, lengthOf(v), childRT)
		}
		return errElse(ctx, codenode.Code("!Array.isArray(", v, ")"), "array", childRT)

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

// EmitDependencyCall pushes the access path around the call, so the child's errors carry it.
// An override child gets its own copy of the path: user code may keep the array, and the live one is reused.
func (ValidationErrorsEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.walker.OverrideOpKey != "" && rt.Overrides[ctx.walker.OverrideOpKey] != "" {
		ownPath := codenode.Code(ctx.pathArgument(), ".slice()")
		if path, _ := ctx.AccessPath(nil); path != nil {
			ownPath = codenode.Code(ctx.pathArgument(), ".concat([", path, "])")
		}
		return ctx.emitDepCall(childID, ctx.depValExpr(ctx.Accessor()), ",", ownPath, ",", ctx.errorsArgument())
	}
	return ctx.emitPathTrackedDepCall(childID)
}

// Finalize marks an empty body as the noop `return er`; otherwise the walker has already appended `return er`.
func (ValidationErrorsEmitter) Finalize(root codenode.Value, returned *codenode.Accessor) (*codenode.Node, bool) {
	if root == codenode.ValueEmpty {
		return codenode.Code("return ", returned), true
	}
	return nil, false
}

// formatErrCall is formats.FormatErrCall on the walk's own path and list.
func formatErrCall(ctx *EmitContext, expected, fmtName, paramName, paramValLiteral string) *codenode.Node {
	return formats.FormatErrCall(ctx, ctx.pathArgument(), ctx.errorsArgument(), expected, fmtName, paramName, paramValLiteral)
}

// callRTErr records an error at the node's path; extra is a trailing segment the runtime path does not hold.
func callRTErr(ctx *EmitContext, expected string, extra *codenode.Node) *codenode.Node {
	var call codenode.Builder
	call.Node(ctx.UsePureFn(purefnids.NewRunTypeErr))
	call.Add("(", ctx.pathArgument(), ",", ctx.errorsArgument(), ",", quoteJS(expected))
	if path, length := ctx.AccessPath(extra); length > 0 {
		call.Add(",[", path, "]")
	}
	call.Text(")")
	return call.Done()
}

// ifErr is `if (failed) <error>`, failed given as codenode parts.
func ifErr(ctx *EmitContext, expected string, failed ...any) RTCode {
	var statement codeBuilder
	statement.text("if(")
	statement.add(failed...)
	statement.text(")")
	statement.node(callRTErr(ctx, expected, nil))
	return statement.done(CodeS)
}

func checkOrErr(ctx *EmitContext, check RTCode, expected string) RTCode {
	return ifErr(ctx, expected, codenode.Not(check.Node))
}

func errElse(ctx *EmitContext, failed *codenode.Node, expected string, body RTCode) RTCode {
	if body.IsEmpty() {
		return ifErr(ctx, expected, failed)
	}
	return statements("if(", failed.Ungrouped(), "){", callRTErr(ctx, expected, nil), "}else{", body.Node, "}")
}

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
	notObject.Add("!(typeof ", v, "==='object'&&", v, "!==null")
	// Same guard as emitObjectValidate, or the createValidateFn / createGetValidationErrorsFn agreement breaks (oracle O4).
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasIndexSig, hasArrayProofRequiredProp) {
		notObject.Add("&&!Array.isArray(", v, ")&&Object.prototype.toString.call(", v, ")==='[object Object]'")
	}
	notObject.Text(")")

	expected := "objectLiteral"
	if rt.Kind == reflection.KindClass {
		expected = "class"
	}

	// Runs AFTER the property errors, inside the `else` where `v` is a non-null object, so entries interleave per node.
	var unknownKeyPrologue, unknownKeyErrors *codenode.Node
	if emitsUnknownKeyCheck(rt, ctx, nil) {
		// No array skip: an array with every declared prop passes the property checks and the validator rejects its indices,
		// so skipping it here would leave a rejected value with no errors.
		unknownKeyPrologue, unknownKeyErrors = emitParentUnknownKeyErrors(rt, ctx, expected)
	}
	body := joinStatementCodes(RTCode{Node: unknownKeyPrologue}, childrenCode, RTCode{Node: unknownKeyErrors})

	return errElse(ctx, notObject.Done(), expected, body)
}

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
	// Twin of emitPropertyValidate's presence test, or validate rejects `{}` against `{foo: unknown}` with no error here.
	// The property name is passed as an extra segment, as the child frame that would carry it is never pushed.
	if childRT.IsEmpty() || isNoopForValidationErrors(rt.Child, ctx) {
		if rt.Optional {
			return RTCode{Type: CodeS}
		}
		expected := "unknown"
		if resolved.Kind == reflection.KindAny {
			expected = "any"
		}
		return statements("if(", codenode.Not(namedPropertyInTest(rt.Name, v)), ")", callRTErr(ctx, expected, textNode(quoteJS(rt.Name))), ";")
	}
	if rt.Optional {
		// The `!` on an element is the own-key-test-on-element workaround.
		return statements("if(", propertyPresenceTest(rt, ctx.depValExpr(v), accessor), "){", childRT.Node, "}")
	}
	return childRT
}

// badKeyErrors reports a key no signature takes: as its format would, when that is the only one, else `never`.
func badKeyErrors(sigs []*reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Node {
	never := codenode.Code(callRTErr(ctx, "never", key.Node()), ";")
	index := checkedKeyFormat(sigs[0], ctx)
	if index == nil {
		index = keyWithErrorsOverride(sigs[0], ctx)
	}
	if index == nil || len(sigs) > 1 {
		return never
	}
	rest := never
	errors := compileKeyErrors(index, ctx, key)
	if errors.Type == CodeNS {
		return never
	}
	transforms := formatTransformExpr(index, key, ctx) != nil
	if transforms && len(index.Overrides) == 0 {
		path, _ := ctx.AccessPath(key.Node())
		rest = codenode.Code(ctx.UsePureFn(purefnids.NewRunTypeErr), "(", ctx.pathArgument(), ",", ctx.errorsArgument(), ",'string',[", path, "],{name:",
			quoteJS(index.FormatAnnotation.Name), ",formatPath:['", formats.TransformParamsKey, "'],val:true});")
	}
	// A transform, or a user's override, can refuse a key the format's own errors take.
	if transforms || len(index.Overrides) > 0 {
		count, list := ctx.element("n", nil), ctx.errorsArgument()
		errors = statements("const ", count, "=", list, ".length;", errors.Node, "if(", list, ".length===", count, ")", rest)
	}
	if index.Kind == reflection.KindNumber {
		return codenode.Code("if(", isNumberText(key).Ungrouped(), "){", errors.Node, "}else ", never)
	}
	return codenode.Code("{", errors.Node, "}")
}

// keyWithErrorsOverride is a signature's key type when the user lists its errors, else nil.
func keyWithErrorsOverride(sig *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if index := ctx.ResolveRef(sig.Index); overrideHashForTag(index, "verr") != "" {
		return index
	}
	return nil
}

func compileKeyErrors(index *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) RTCode {
	read := key
	if index.Kind == reflection.KindNumber {
		read = key.AsNumber()
	}
	ctx.SetChildAccessor(read)
	ctx.SetChildSegment(key.Node())
	errors := ctx.CompileChild(index, CodeS)
	ctx.SetChildAccessor(nil)
	ctx.SetChildSegment(nil)
	return fullStopCode(errors)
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
	// Over live: ordered drops a rule that changes no answer, yet its override still lists errors.
	var keyErrors codeBuilder
	for _, sig := range live {
		index := keyWithErrorsOverride(sig, ctx)
		if index == nil {
			continue
		}
		errors := compileKeyErrors(index, ctx, key)
		if errors.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if guard := indexSignatureKeyGuard(sig, ctx, key); guard != nil {
			keyErrors.ifNode(guard)
		}
		keyErrors.add("{", errors.Node, "}")
	}
	listed := keyErrors.done(CodeS)
	if len(arms) == 1 && arms[0].guard == nil && arms[0].code.IsEmpty() && listed.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
		publishSiblingPatternsForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	body.add("for(const ", key, " in ", v, "){if(", unsafeKeyCheck(key), "){",
		callRTErr(ctx, "safe property name", key.Node()), ";continue}")
	if skip := siblingNamedSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
	}
	if skip := siblingPatternSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
	}
	body.code(listed)
	if len(arms) == 1 && arms[0].guard == nil {
		body.text("{")
		body.code(arms[0].code)
		body.text("}")
	} else {
		hasCatchAll := false
		for i, arm := range arms {
			if arm.guard != nil {
				if i > 0 {
					body.text("else ")
				}
				body.ifNode(arm.guard)
				body.text("{")
				body.code(arm.code)
				body.text("}")
				continue
			}
			hasCatchAll = true
			if !arm.code.IsEmpty() {
				if i == 0 {
					body.text("{")
				} else {
					body.text("else{")
				}
				body.code(arm.code)
				body.text("}")
			}
			break
		}
		if !hasCatchAll {
			body.add("else ", badKeyErrors(ordered, ctx, key))
		}
	}
	body.text("}")
	return body.done(CodeS)
}

func emitTupleValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		return ifErr(ctx, "tuple", "!(Array.isArray(", v, ")&&", v, ".length===0)")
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
		notTuple.Add("||", lengthFails)
	}
	return errElse(ctx, notTuple.Done(), "tuple", body)
}

// entriesErrors' path segment is `{key: <iteration index>, failed: 'mapKey'|'mapValue'|'setKey'}`: the index is the only
// pointer that survives a non-PropertyKey Map key, and the one value Standard Schema's getDotPath can read.
func entriesErrors(ctx *EmitContext, v *codenode.Accessor, of collection) RTCode {
	expected := strings.ToLower(of.class)
	index := ctx.counter("i")
	// The guard's error call is written after the children compile, so its pure fn registers after theirs.
	var inner codeBuilder
	for _, check := range of.checks {
		ctx.SetChildSegment(codenode.Wrap("{key:", index.Node(), ",failed:'"+check.failed+"'}"))
		childRT := check.compile(ctx, CodeS)
		ctx.SetChildSegment(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		check.bind(&inner, childRT.Node)
		// A dep-call envelope `pth.push(…),<call>,pth.pop()` has no `;`, which the next statement needs.
		inner.code(fullStopCode(childRT))
	}
	body := inner.done(CodeS).Node
	if body == nil {
		return ifErr(ctx, expected, codenode.Not(realCollection(v, of.class)))
	}
	return errElse(ctx, codenode.Not(instanceOf(v, of.class)), expected,
		statements("let ", index, "=0;for(const ", ctx.declared(of.entry, body), " of ", v, of.iterator+"){", body, index, "++}"))
}

// emitTemplateLiteralValidationErrors wraps emitTemplateLiteralValidate's boolean expression in an error push.
func emitTemplateLiteralValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	validateExpr := emitTemplateLiteralValidate(rt, ctx, v)
	if validateExpr.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return checkOrErr(ctx, validateExpr, "templateLiteral")
}

// emitUnionValidationErrors asks the union's boolean validator: ONE error, never a per-arm breakdown.
// It takes THIS WALKER'S variant, else a `{numberMode}` error function rejects a value its own validator accepts.
// That is a cross-family edge: dispatch.go's fixpoint renders the entry, module.go's dangling-dep cascade cannot.
func emitUnionValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	// DataOnly = never: compile one member so the walker latches its leaf and this family throws like validate.
	if members := dataOnlyUnionMembers(rt, ctx); len(members) > 0 && isStrippedUnionMember(ctx.ResolveRef(members[0]), ctx) {
		return ctx.CompileChild(members[0], CodeS)
	}
	// The plain validator accepts an undeclared key, so the strict error function must ask validateStrict.
	checkOp := "validate"
	switch {
	case ctx.ChecksUnknownKeys():
		checkOp = "validateStrict"
	case ctx.ChecksUnionMemberKeys():
		// Same reason: the plain validator accepts a value this family's own validator rejects.
		checkOp = "validateUnionKeys"
	}
	validateHash := ctx.CrossFamilyVariantHash(checkOp) + "_" + rt.ID
	return ifErr(ctx, "union", "!", ctx.registerRTLookup(validateHash), ".fn(", v, ")")
}

func emitTupleMemberValidationErrors(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		// A non-serializable element's slot must be undefined; the extra segment adds the index to the access path.
		tuple := parentTuple(ctx)
		return statements("if(", tuple.Read(rt, v), "!==undefined)", callRTErr(ctx, "undefined", tuple.Index(rt, v)))
	}
	if isRestTupleMember(rt) {
		index := ctx.counterFrom("i", positionOf(rt))
		// A typed tuple read at a counter is any member's type, so the item is cast to its own.
		item := v.Index(index)
		if ctx.TypedInput() {
			item = castTS(resolved, item, ctx)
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
		return countLoop(index, parentTuple(ctx).RestEnd(v), childRT)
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
		return statements("if(", accessor, "!==undefined){", childRT.Node, "}")
	}
	return childRT
}
