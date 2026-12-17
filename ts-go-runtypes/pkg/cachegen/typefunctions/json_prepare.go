package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// PrepareForJsonEmitter implements the `prepareForJson` rt function: it transforms a runtime value
// in place into a JSON-serializable form (a BigInt becomes a decimal string, …); the downstream
// JSON.stringify handles Dates via their built-in toJSON() contract.
// Paired with RestoreFromJsonEmitter — the round-trip
// `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))` must deep-equal v.
type PrepareForJsonEmitter struct{}

func (PrepareForJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

func (PrepareForJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (PrepareForJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType — external children whose prepare entry is the identity compose as empty code (no dep
// call, no import). See noop_types.go for the soundness contract.
func (PrepareForJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForPrepareJson(rt, ctx)
}

// ReturnName is `v`: prepareForJson mutates or rebinds the input value, then returns it.
func (PrepareForJsonEmitter) ReturnName() string {
	return "v"
}

// EmitVisitor dispatches the per-kind switch; most atomic kinds are noops.
// A non-noop atomic returns CodeE in the `v = <expression>` form rather than a bare expression, so
// the walker's expression-in-statement wrap appends `;` and v is really mutated before `return v`.
// Unsupported kinds emit CodeNS — the walker latches IsUnsupported and skips this entry's factory.
func (PrepareForJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// Finalize collapses these empty bodies to `return v` + the noop flag.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindNever:
		// Unsupported leaf — the walker latches, the renderer emits alwaysThrow keyed by json-prepare-never-root.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindBigInt:
		// Reassign so the mutated value is what gets returned.
		return RTCode{Code: v + " = " + v + ".toString()", Type: CodeE}

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not survive a JSON round-trip
		// (Symbol("x") !== Symbol("x")), so a description-only encoding is lossy by construction.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported — a RegExp is a pattern the receiver would run, not data;
		// it is dropped from the wire like a function (DataOnly strips it).
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// The root parameter is never read again, so the root returns the `null` itself.
		if ctx.IsRoot() {
			return RTCode{Code: "null", Type: CodeE}
		}
		return RTCode{Code: v + " = null", Type: CodeE}

	case reflection.KindClass:
		// Date needs no transform (it has its own toJSON()); Map / Set materialise their iterable
		// contents into an Array so JSON.stringify has a serializable form.
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Like Date: no-op — JSON.stringify invokes the type's toJSON().
			return RTCode{Code: "", Type: CodeS}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Code: "", Type: CodeS}
		case reflection.SubKindUrl:
			return RTCode{Code: "", Type: CodeS}
		case reflection.SubKindNone:
			structural := emitObjectJsonPrepare(rt, ctx, v)
			return wrapPrepareWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterablePrepareForJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindPromise:
		// Unsupported: the value is not available synchronously, so there is nothing to write.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectJsonPrepare(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyPrepareForJson(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturePrepareForJson(rt, ctx, v)

	case reflection.KindTuple:
		return emitTuplePrepareForJson(rt, ctx, v)

	case reflection.KindTupleMember:
		return emitTupleMemberPrepareForJson(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// Only a root, union-member or tuple-slot function gets here: the parent emit drops object / property ones.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUnion:
		// Flat-union wire shape (union_flat.go): object members merge so encode skips the per-member validate walk;
		// all members pair as `[index, value]` when two decode one JSON kind differently.
		return emitUnionPrepareForJsonFlat(rt, ctx, v)

	case reflection.KindIntersection:
		// Defensive noop — intersections are pre-resolved by the checker (see jsonWireSupports).
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindTemplateLiteral:
		// String-flavoured at runtime — noop.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindLiteral:
		// A literal defers to its underlying kind's transform; primitive literals are noops.
		return emitLiteralPrepareForJson(rt, v)

	case reflection.KindArray:
		// The child's emit owns the per-element mutation (a bigint child returns
		// `v[i0] = v[i0].toString()`); see emitElementLoop for the empty / CodeNS child rules.
		if rt.Child == nil {
			return RTCode{Code: "", Type: CodeS}
		}
		return emitElementLoop(rt.Child, ctx, v, "0", v+".length")

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

// EmitConstraints returns base: this family adds no checks after its switch.
func (PrepareForJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitLiteralPrepareForJson encodes bigint and symbol literals; a primitive literal is a noop.
func emitLiteralPrepareForJson(rt *reflection.RunType, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return RTCode{Code: v + " = " + v + ".toString()", Type: CodeE}
	case litSymbol:
		// A rebuilt Symbol() is never the symbol the literal type names, so it is unsupported like the bare kind.
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: "", Type: CodeS}
}

// emitObjectJsonPrepare is the object walk on a copy when the object has an accessor.
func emitObjectJsonPrepare(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	children := emitObjectJsonChildren(rt, ctx, false)
	members := hiddenAccessors(rt, ctx)
	if children.Type == CodeNS || len(members) == 0 {
		return children
	}
	return RTCode{Code: emitAccessorCopy(members, v) + ";" + children.Code, Type: CodeS}
}

// emitObjectJsonChildren is shared by prepare and restore; per-property differences live in child emits.
func emitObjectJsonChildren(rt *reflection.RunType, ctx *EmitContext, restore bool) RTCode {
	// A callable interface is DataOnly never: like a bare function, alwaysThrow at root and dropped at a property.
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	var parts []string
	var indexSigs []*reflection.RunType
	children := objectMembers(rt)
	for i, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		switch member.Role {
		case roleSkip:
			if member.Member == nil {
				continue
			}
		case roleIndex:
			indexSigs = append(indexSigs, member.Member)
			continue
		case roleStatic, roleMethod:
			reportMemberDrop(member, ctx)
			continue
		}
		// A stripped prop still compiles: the property emit reports it and deletes a value JSON.stringify would leak.
		childRT := ctx.CompileChild(children[i], CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code == "" {
			continue
		}
		parts = append(parts, childRT.Code)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesJsonMutate(rt, indexSigs, ctx, ctx.Vλl, restore)
		if idxRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if idxRT.Code != "" {
			parts = append(parts, idxRT.Code)
		}
	}
	if len(parts) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: strings.Join(parts, ";"), Type: CodeS}
}

// indexSigValueID returns the structural id of an index signature's VALUE type, the key the object
// walk dedups split index signatures by.
func indexSigValueID(rt *reflection.RunType, ctx *EmitContext) string {
	if rt.Child == nil {
		return ""
	}
	value := ctx.ResolveRef(rt.Child)
	if value == nil {
		return ""
	}
	return value.ID
}

// jsonStringifyLeaks: `JSON.stringify` omits functions and symbols but writes other dropped values as `{}` or `[null]`.
// Mutate stringifies the live object, so it must `delete` those to match the clone / direct data-only projection.
func jsonStringifyLeaks(resolved *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if resolved == nil {
		return false
	}
	if resolved.Kind == reflection.KindUnion {
		// A stripped union is all non-data: one leaking member is enough to need the delete.
		for _, member := range resolved.Children {
			if jsonStringifyLeaks(resolve(member), resolve) {
				return true
			}
		}
		return false
	}
	switch reflection.NonDataOf(resolved, resolve) {
	case reflection.NonDataFunction, reflection.NonDataSymbol, reflection.NonDataNever:
		return false
	}
	return true
}

// indexSignatureLeaks reports a skipped index signature whose values `JSON.stringify` would still write, so the
// mutate encoder must `delete` its keys.
func indexSignatureLeaks(signature *reflection.RunType, ctx *EmitContext) bool {
	if signature.Child == nil || isSymbolKeyedIndexSig(signature, ctx) || !wireIndexSkipped(signature, ctx) {
		return false
	}
	return jsonStringifyLeaks(ctx.ResolveRef(signature.Child), ctx.ResolveRef)
}

func emitPropertyPrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// A dropped value JSON.stringify would still write must be `delete`d; a name dropped as a symbol key or an
		// unsafe name never reaches the output.
		if !isStrippedPropertyName(rt.Name) && isStrippedUnionMember(resolved, ctx) && jsonStringifyLeaks(resolved, ctx.ResolveRef) {
			return RTCode{Code: "delete " + propertyAccessor(v, rt.Name, rt.IsSafeName), Type: CodeS}
		}
		return RTCode{Code: "", Type: CodeS}
	}
	accessor := propertyAccessor(v, rt.Name, rt.IsSafeName)
	// A property only holding `undefined` has no key on the wire (roleAbsent).
	if wireShapeOf(resolved, ctx) == wireAbsent {
		return RTCode{Code: "delete " + accessor, Type: CodeS}
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	if rt.Optional {
		return RTCode{
			Code: "if (" + propertyPresenceTest(rt, v, accessor) + ") {" + childRT.Code + "}",
			Type: CodeS,
		}
	}
	return childRT
}

func emitIndexSignaturePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitIndexSignaturesJsonMutate(nil, []*reflection.RunType{rt}, ctx, v, false)
}

// emitIndexSignaturesJsonMutate keeps the loop on restore even for noop values so prototype-named keys are refused.
func emitIndexSignaturesJsonMutate(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v string, restore bool) RTCode {
	var live []*reflection.RunType
	deleted := map[*reflection.RunType]bool{}
	for _, sig := range sigs {
		if sig == nil || sig.Child == nil {
			continue
		}
		if wireIndexSkipped(sig, ctx) {
			reportIndexDrop(sig, ctx)
			if !restore && indexSignatureLeaks(sig, ctx) {
				deleted[sig] = true
				live = append(live, sig)
			}
			continue
		}
		value := ctx.ResolveRef(sig.Child)
		if value == nil {
			continue
		}
		// A value only ever `undefined` has no key on the wire.
		if !restore && wireShapeOf(value, ctx) == wireAbsent {
			deleted[sig] = true
		}
		live = append(live, sig)
	}
	ordered := orderIndexSignatures(live, ctx)
	if len(ordered) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	type mutateArm struct {
		sig  *reflection.RunType
		code string
	}
	keyVar := ctx.NextLocalVar("k")
	arms := make([]mutateArm, 0, len(ordered))
	anyWork := false
	for _, sig := range ordered {
		if deleted[sig] {
			anyWork = true
			arms = append(arms, mutateArm{sig: sig, code: "delete " + v + "[" + keyVar + "];"})
			continue
		}
		ctx.SetChildAccessor(v + "[" + keyVar + "]")
		childRT := ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			anyWork = true
		}
		arms = append(arms, mutateArm{sig: sig, code: childRT.Code})
	}
	if !restore && !anyWork {
		return RTCode{Code: "", Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
	}
	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	if restore {
		body.WriteString(unsafeKeyThrow(keyVar))
	}
	body.WriteString(siblingNamedSkipCode(ordered[0], ctx, keyVar))
	if len(arms) == 1 && indexSignatureTier(arms[0].sig, ctx) == 2 {
		body.WriteString(arms[0].code)
	} else if anyWork {
		for i, arm := range arms {
			guard := indexSignatureKeyGuard(arm.sig, ctx, keyVar)
			if guard != "" {
				if i == 0 {
					body.WriteString("if (" + guard + ") {" + arm.code + "}")
				} else {
					body.WriteString(" else if (" + guard + ") {" + arm.code + "}")
				}
				continue
			}
			if arm.code != "" {
				if i == 0 {
					body.WriteString(arm.code)
				} else {
					body.WriteString(" else {" + arm.code + "}")
				}
			}
			break
		}
	}
	body.WriteString("}")
	return RTCode{Code: body.String(), Type: CodeS}
}

// emitTuplePrepareForJson, in the fixedTuples wire, folds the rest first so every member then sits at its JSON
// position. Not idempotent then: a second run nests the rest again.
func emitTuplePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	var parts []string
	if tuple := wireTupleOf(rt, ctx); tuple.Fixed && tuple.RestIndex >= 0 {
		parts = append(parts, foldTupleRest(v, tuple.RestIndex))
	}
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			parts = append(parts, childRT.Code)
		}
	}
	if len(parts) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: strings.Join(parts, ";"), Type: CodeS}
}

// foldTupleRest moves the rest items of the flat value into one array at restIndex. A trailing rest past a short
// value leaves holes before it, which the optional members' marker fill closes.
func foldTupleRest(v string, restIndex int) string {
	pos := strconv.Itoa(restIndex)
	return v + "[" + pos + "] = " + v + ".splice(" + pos + ")"
}

// emitTupleMemberPrepareForJson writes a missing optional inside the value as null, keeping the length. fixedTuples
// grows the array past the end with the absent marker, and a rest walks foldTupleRest's array.
func emitTupleMemberPrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	// Function-typed tuple slots fall through to CompileChild and latch as unsupported: tuple slots
	// are positional (no absorb), so dropping one silently would emit a lossy codec.
	idxLit := parentTuple(ctx).Index(rt, v)
	accessor := v + "[" + idxLit + "]"
	slot := wireTupleSlotOf(rt, ctx.FixedTuples(), ctx)
	placeholder := ctx.InRootTuple() && slot.BatchNull
	if slot.Role == slotRest {
		if slot.Short {
			return emitElementLoopSkipping(rt.Child, ctx, v, idxLit, parentTuple(ctx).RestEnd(v), placeholder)
		}
		return emitElementLoopSkipping(rt.Child, ctx, accessor, "0", accessor+".length", placeholder)
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if placeholder && childRT.Code != "" {
		childRT.Code = "if (" + accessor + " !== null) {" + childRT.Code + "}"
	}
	if slot.Role == slotOptional {
		optionalCode := "if (" + accessor + " === undefined) {if (" + v + ".length > " + idxLit + ") " + accessor + " = " + slot.Absent + "}"
		if slot.Reshaped {
			optionalCode = "if (" + accessor + " === undefined) {" + accessor + " = " + slot.Absent + "}"
		}
		if childRT.Code == "" {
			return RTCode{Code: optionalCode, Type: CodeS}
		}
		return RTCode{Code: optionalCode + " else {" + childRT.Code + "}", Type: CodeS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return childRT
}

// unionMemberValidateCheck returns a JS expression testing whether `v` satisfies `member`'s type,
// through a cross-fn lookup into the validate cache; the `?.fn(v) ?? true` fallback covers noop
// kinds (any / unknown) whose validate factory does not exist and which always pass.
// An all-optional object member (a TS weak type) has no required prop to fail on, so its bare
// validate would match ANY object (`{c: 1n}` dispatching to the `{d?: string}` arm); looseCheckGate
// adds the property-presence gate TypeScript's weak-type rule actually requires.
func unionMemberValidateCheck(member *reflection.RunType, ctx *EmitContext, v string) string {
	// Fast path: a SIMPLE leaf-atomic member inlines its check instead of calling the cross-family
	// `val_<member>` cache entry. The inlined expression comes from the same ValidateEmitter, so it
	// is byte-identical to that entry's `fn` body, but it costs no getRT lookup, no cross-family
	// SoftDep edge and no `?.fn(v) ?? true` call, and lets `val_<member>` be elided when nothing
	// else demands it. Leaf kinds are never object-like, so looseCheckGate never applies to them.
	if inlined, ok := tryInlineLeafValidateCheck(member, ctx, v); ok {
		return "(" + inlined + ")"
	}
	validateHash := operations.PlainHash("validate") + "_" + member.ID
	ctx.registerRTLookup(validateHash)
	base := "(" + validateHash + "?.fn(" + v + ") ?? true)"
	gate := looseCheckGate(member, ctx, v)
	if gate == "" {
		return base
	}
	return "(" + base + " && " + gate + ")"
}

// tryInlineLeafValidateCheck returns the inline isType expression for `member` against accessor `v`
// when member is a self-contained leaf whose validate emit is a single expression with no context
// vars and no recursion — the only case that can be spliced into an `if (…)` guard.
// It reuses ValidateEmitter.EmitVisitor (the switch, no EmitConstraints) under a throwaway EmitContext, which is safe ONLY
// because the gated leaf kinds read solely `ctx.Vλl` and never mutate the walker (no NextLocalVar,
// SetContextItem, CompileChild, registerRTLookup or EmitDiagnostic).
func tryInlineLeafValidateCheck(member *reflection.RunType, ctx *EmitContext, v string) (string, bool) {
	if !isInlinableLeafValidateKind(member) {
		return "", false
	}
	sub := &EmitContext{Vλl: v, walker: ctx.walker}
	rt := ValidateEmitter{}.EmitVisitor(member, sub, CodeE)
	// Empty / CodeNS means unsupported, and a bare `true` / `false` carries no discriminating
	// power: leave both to the cache path's `?? true` noop rather than baking in a constant.
	if rt.Type != CodeE || rt.Code == "" || rt.Code == "true" || rt.Code == "false" {
		return "", false
	}
	return rt.Code, true
}

// isInlinableLeafValidateKind reports whether member's validate emit is a self-contained
// single-expression LEAF, safe to inline into a union dispatch guard (tryInlineLeafValidateCheck).
// Excluded: format-branded members, members with contains / patternProperties / propertyNames checks
// and template literals (they hoist a context item), compound kinds and Map / Set (they recurse
// through CompileChild), NonSerializable (CodeNS), and any / unknown / never / symbol (a constant or
// diagnostic arm, no discriminating value).
func isInlinableLeafValidateKind(member *reflection.RunType) bool {
	if member == nil || member.FormatAnnotation != nil ||
		len(member.Contains) > 0 || len(member.PatternProps) > 0 || len(member.PropNames) > 0 {
		return false
	}
	switch member.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined,
		reflection.KindVoid, reflection.KindRegexp, reflection.KindObject,
		reflection.KindLiteral, reflection.KindEnum, reflection.KindPromise,
		reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		return true
	case reflection.KindClass:
		// Date, URL and the Temporal builtins emit a bare `instanceof` with no CompileChild; Map / Set
		// and a plain user class recurse through CompileChild, NonSerializable emits CodeNS.
		return member.SubKind == reflection.SubKindDate || member.SubKind == reflection.SubKindUrl ||
			reflection.IsTemporalSubKind(member.SubKind)
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindSymbol,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindInfer, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

// looseCheckGate returns the extra property-presence gate for an all-optional object-like union
// member, "" when none is needed. It encodes TS's weak-type rule: a value matches an all-optional
// shape only if one of its declared props is present OR the value is the empty object.
func looseCheckGate(member *reflection.RunType, ctx *EmitContext, v string) string {
	if member.Kind != reflection.KindObjectLiteral && member.Kind != reflection.KindClass {
		return ""
	}
	var propNames []string
	for _, childRef := range member.Children {
		child := ctx.ResolveRef(childRef)
		if child == nil {
			continue
		}
		// Index signatures absorb arbitrary keys — TS requires no specific prop to be present.
		if child.Kind == reflection.KindIndexSignature {
			return ""
		}
		if child.Kind != reflection.KindProperty && child.Kind != reflection.KindPropertySignature {
			continue
		}
		// One required prop means the bare validate already enforces presence.
		if !child.Optional {
			return ""
		}
		propNames = append(propNames, child.Name)
	}
	if len(propNames) == 0 {
		return ""
	}
	parts := make([]string, 0, len(propNames)+1)
	for _, name := range propNames {
		parts = append(parts, "("+namedPropertyInTest(name, v)+")")
	}
	parts = append(parts, "Object.keys("+v+").length === 0")
	return "(" + strings.Join(parts, " || ") + ")"
}

// emitNativeIterablePrepareForJson stages transformed Map / Set entries into a fresh array and
// rebinds v to it, so JSON.stringify sees an array form. Accessors: a Set's loop binding IS the
// element, a Map's is the [key, value] tuple, so its wrapped children read e0[0] and e0[1].
// When every wrapped child compiles to empty (Set<string>, Map<string, number>) the whole body
// collapses to `v = Array.from(v)`, keeping the no-loop fast path.
func emitNativeIterablePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)

	entryVar := ctx.NextLocalVar("e")
	var childCodes []string
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := entryVar
		if isMap {
			accessor = entryVar + "[" + strconv.Itoa(i) + "]"
		}
		ctx.SetChildAccessor(accessor)
		childRT := ctx.CompileChild(innerType, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			childCodes = append(childCodes, childRT.Code)
		}
	}

	if len(childCodes) == 0 {
		return RTCode{Code: v + " = Array.from(" + v + ")", Type: CodeS}
	}

	resVar := ctx.NextLocalVar("ml")
	body := "const " + resVar + " = []; for (let " + entryVar + " of " + v + ") {" +
		strings.Join(childCodes, ";") + ";" + resVar + ".push(" + entryVar + ")} " +
		v + " = " + resVar
	return RTCode{Code: body, Type: CodeS}
}

// EmitDependencyCall wraps the call as `<vλl> = <childHash>.fn(<vλl>)`: the child rebinds its own
// local, so the caller must capture the return to see the transform (`v[i0]` in the parent's frame
// does not auto-update). For a nested compound the child mutates in place and returns the same
// reference, making the assignment a same-ref no-op, but keeping ONE shape lets the array emit
// treat dep-call children exactly like inline atomic ones. Self-recursive calls drop the `.fn`.
func (PrepareForJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

// Finalize rewrites an empty / identity body to `return v` with isNoop true, but the factory is
// STILL emitted: a parent's `<childHash>.fn(v[i])` must hit a real fn even when that fn is the
// identity, at ~30 bytes per noop factory. The flag reaches consumers on the RTCompiledFn entry so
// they can short-circuit dispatch when round-tripping a noop value.
func (PrepareForJsonEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

// undefinedAssign clears accessor in place; at the root the value is the returned parameter itself, so a bare
// `undefined` returns the same thing without a write-only parameter.
func undefinedAssign(accessor string, ctx *EmitContext) string {
	if ctx.IsRoot() {
		return "undefined"
	}
	return accessor + " = undefined"
}
