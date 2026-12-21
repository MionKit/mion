package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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

// EmitVisitor: a non-noop atomic returns CodeE as `v = <expr>`, so the statement wrap really mutates v before `return v`.
// Unsupported kinds emit CodeNS: the walker latches IsUnsupported and skips this entry's factory.
func (PrepareForJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// Finalize collapses these empty bodies to `return v` + the noop flag.
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		// Unsupported leaf — the walker latches, the renderer emits alwaysThrow keyed by json-prepare-never-root.
		return RTCode{Type: CodeNS}

	case reflection.KindBigInt:
		// Reassign so the mutated value is what gets returned.
		return RTCode{Node: textNode(v + " = " + v + ".toString()"), Type: CodeE}

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not survive a JSON round-trip
		// (Symbol("x") !== Symbol("x")), so a description-only encoding is lossy by construction.
		return RTCode{Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported — a RegExp is a pattern the receiver would run, not data;
		// it is dropped from the wire like a function (DataOnly strips it).
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// The root parameter is never read again, so the root returns the `null` itself.
		if ctx.IsRoot() {
			return RTCode{Node: textNode("null"), Type: CodeE}
		}
		return RTCode{Node: textNode(v + " = null"), Type: CodeE}

	case reflection.KindClass:
		// Date needs no transform (it has its own toJSON()); Map / Set materialise their iterable
		// contents into an Array so JSON.stringify has a serializable form.
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Like Date: no-op — JSON.stringify invokes the type's toJSON().
			return RTCode{Type: CodeS}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Type: CodeS}
		case reflection.SubKindUrl:
			return RTCode{Type: CodeS}
		case reflection.SubKindNone:
			structural := emitObjectJsonPrepare(rt, ctx, v)
			return wrapPrepareWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterablePrepareForJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindPromise:
		// Unsupported: the value is not available synchronously, so there is nothing to write.
		return RTCode{Type: CodeNS}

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
		return RTCode{Type: CodeNS}

	case reflection.KindUnion:
		// Flat-union wire shape (union_flat.go): object members merge so encode skips the per-member validate walk;
		// all members pair as `[index, value]` when two decode one JSON kind differently.
		return emitUnionPrepareForJsonFlat(rt, ctx, v)

	case reflection.KindIntersection:
		// Defensive noop — intersections are pre-resolved by the checker (see jsonWireSupports).
		return RTCode{Type: CodeS}

	case reflection.KindTemplateLiteral:
		// String-flavoured at runtime — noop.
		return RTCode{Type: CodeS}

	case reflection.KindLiteral:
		// A literal defers to its underlying kind's transform; primitive literals are noops.
		return emitLiteralPrepareForJson(rt, v)

	case reflection.KindArray:
		// The child's emit owns the per-element mutation (a bigint child returns
		// `v[i0] = v[i0].toString()`); see emitElementLoop for the empty / CodeNS child rules.
		if rt.Child == nil {
			return RTCode{Type: CodeS}
		}
		return emitElementLoop(rt.Child, ctx, v, "0", v+".length")

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func (PrepareForJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitLiteralPrepareForJson encodes bigint and symbol literals; a primitive literal is a noop.
func emitLiteralPrepareForJson(rt *reflection.RunType, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return RTCode{Node: textNode(v + " = " + v + ".toString()"), Type: CodeE}
	case litSymbol:
		// A rebuilt Symbol() is never the symbol the literal type names, so it is unsupported like the bare kind.
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}

// emitObjectJsonPrepare is the object walk on a copy when the object has an accessor.
func emitObjectJsonPrepare(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	children := emitObjectJsonChildren(rt, ctx, false)
	members := hiddenAccessors(rt, ctx)
	if children.Type == CodeNS || len(members) == 0 {
		return children
	}
	return joinStatementCodes(endStatementCode(RTCode{Node: textNode(emitAccessorCopy(members, v)), Type: CodeS}), children)
}

// emitObjectJsonChildren is shared by prepare and restore; per-property differences live in child emits.
func emitObjectJsonChildren(rt *reflection.RunType, ctx *EmitContext, restore bool) RTCode {
	// A callable interface is DataOnly never: like a bare function, alwaysThrow at root and dropped at a property.
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	var parts []RTCode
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
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, childRT)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesJsonMutate(rt, indexSigs, ctx, ctx.Vλl, restore)
		if idxRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, idxRT)
	}
	return joinStatementCodes(parts...)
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
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// A dropped value JSON.stringify would still write must be `delete`d; a name dropped as a symbol key or an
		// unsafe name never reaches the output.
		if !isStrippedPropertyName(rt.Name) && isStrippedUnionMember(resolved, ctx) && jsonStringifyLeaks(resolved, ctx.ResolveRef) {
			return RTCode{Node: textNode("delete " + propertyAccessor(v, rt.Name, rt.IsSafeName)), Type: CodeS}
		}
		return RTCode{Type: CodeS}
	}
	accessor := propertyAccessor(v, rt.Name, rt.IsSafeName)
	// A property only holding `undefined` has no key on the wire (roleAbsent).
	if wireShapeOf(resolved, ctx) == wireAbsent {
		return RTCode{Node: textNode("delete " + accessor), Type: CodeS}
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if rt.Optional {
		return wrapped("if ("+propertyPresenceTest(rt, v, accessor)+") {", childRT, "}", CodeS)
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
		return RTCode{Type: CodeS}
	}
	type mutateArm struct {
		sig  *reflection.RunType
		code RTCode
	}
	keyVar := ctx.NextLocalVar("k")
	arms := make([]mutateArm, 0, len(ordered))
	anyWork := false
	for _, sig := range ordered {
		if deleted[sig] {
			anyWork = true
			arms = append(arms, mutateArm{sig: sig, code: RTCode{Node: textNode("delete " + v + "[" + keyVar + "];"), Type: CodeS}})
			continue
		}
		ctx.SetChildAccessor(v + "[" + keyVar + "]")
		childRT := ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			anyWork = true
		}
		arms = append(arms, mutateArm{sig: sig, code: childRT})
	}
	if !restore && !anyWork {
		return RTCode{Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	body.text("for (const " + keyVar + " in " + v + ") {")
	if restore {
		body.text(unsafeKeyThrow(keyVar))
	}
	body.node(siblingNamedSkipCode(ordered[0], ctx, keyVar))
	if len(arms) == 1 && indexSignatureTier(arms[0].sig, ctx) == 2 {
		body.code(arms[0].code)
	} else if anyWork {
		for i, arm := range arms {
			guard := indexSignatureKeyGuard(arm.sig, ctx, keyVar)
			if guard != nil {
				if i > 0 {
					body.text(" else ")
				}
				body.ifNode(guard)
				body.text("{")
				body.code(arm.code)
				body.text("}")
				continue
			}
			if !arm.code.IsEmpty() {
				if i == 0 {
					body.code(arm.code)
				} else {
					body.text(" else {")
					body.code(arm.code)
					body.text("}")
				}
			}
			break
		}
	}
	body.text("}")
	return body.done(CodeS)
}

// emitTuplePrepareForJson, in the fixedTuples wire, folds the rest first so every member then sits at its JSON
// position. Not idempotent then: a second run nests the rest again.
func emitTuplePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{Type: CodeS}
	}
	var parts []RTCode
	if tuple := wireTupleOf(rt, ctx); tuple.Fixed && tuple.RestIndex >= 0 {
		parts = append(parts, RTCode{Node: textNode(foldTupleRest(v, tuple.RestIndex)), Type: CodeS})
	}
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, childRT)
	}
	return joinStatementCodes(parts...)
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
		return RTCode{Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Type: CodeS}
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
		return RTCode{Type: CodeNS}
	}
	if placeholder && !childRT.IsEmpty() {
		childRT = wrapped("if ("+accessor+" !== null) {", childRT, "}", childRT.Type)
	}
	if slot.Role == slotOptional {
		optionalCode := "if (" + accessor + " === undefined) {if (" + v + ".length > " + idxLit + ") " + accessor + " = " + slot.Absent + "}"
		if slot.Reshaped {
			optionalCode = "if (" + accessor + " === undefined) {" + accessor + " = " + slot.Absent + "}"
		}
		if childRT.IsEmpty() {
			return RTCode{Node: textNode(optionalCode), Type: CodeS}
		}
		return wrapped(optionalCode+" else {", childRT, "}", CodeS)
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return childRT
}

// unionMemberValidateCheck returns a JS expression testing whether `v` satisfies `member`'s type,
// through a cross-fn lookup into the validate cache; the `?.fn(v) ?? true` fallback covers noop
// kinds (any / unknown) whose validate factory does not exist and which always pass.
// An all-optional object member (a TS weak type) has no required prop to fail on, so its bare
// validate would match ANY object (`{c: 1n}` dispatching to the `{d?: string}` arm); looseCheckGate
// adds the property-presence gate TypeScript's weak-type rule actually requires.
func unionMemberValidateCheck(member *reflection.RunType, ctx *EmitContext, v string) *codenode.Node {
	// Fast path: a SIMPLE leaf-atomic member inlines its check instead of calling the cross-family
	// `val_<member>` cache entry. The inlined expression comes from the same ValidateEmitter, so it
	// is byte-identical to that entry's `fn` body, but it costs no getRT lookup, no cross-family
	// SoftDep edge and no `?.fn(v) ?? true` call, and lets `val_<member>` be elided when nothing
	// else demands it. Leaf kinds are never object-like, so looseCheckGate never applies to them.
	if inlined := tryInlineLeafValidateCheck(member, ctx, v); inlined != nil {
		return codenode.Wrap("(", inlined, ")")
	}
	lookup := ctx.registerRTLookup(operations.PlainHash("validate") + "_" + member.ID)
	gate := looseCheckGate(member, ctx, v)
	if gate == "" {
		return codenode.Wrap("(", lookup, "?.fn("+v+") ?? true)")
	}
	return codenode.Wrap("((", lookup, "?.fn("+v+") ?? true) && "+gate+")")
}

// tryInlineLeafValidateCheck returns member's validate as one context-free, non-recursive expression for an `if (…)`.
// Calling ValidateEmitter.EmitVisitor alone (no EmitConstraints) on a throwaway context is safe ONLY because gated leaves
// read only `ctx.Vλl` and never mutate the walker: no NextLocalVar, hoisted line, CompileChild, registerRTLookup, EmitDiagnostic.
// nil sends the caller to the cache path.
func tryInlineLeafValidateCheck(member *reflection.RunType, ctx *EmitContext, v string) *codenode.Node {
	if !isInlinableLeafValidateKind(member) {
		return nil
	}
	sub := &EmitContext{Vλl: v, walker: ctx.walker}
	rt := ValidateEmitter{}.EmitVisitor(member, sub, CodeE)
	// Empty / CodeNS is unsupported, a constant `true` / `false` discriminates nothing: both go to the cache path's `?? true` noop.
	switch rt.Node.Value() {
	case codenode.ValueEmpty, codenode.ValueTrue, codenode.ValueFalse:
		return nil
	}
	if rt.Type != CodeE {
		return nil
	}
	return rt.Node
}

// isInlinableLeafValidateKind reports whether member's validate is a single-expression LEAF for tryInlineLeafValidateCheck.
// Excluded: format, contains, patternProperties or propertyNames checks and template literals (they hoist a context item),
// compound kinds and Map / Set (they recurse), NonSerializable (CodeNS), and any / unknown / never / symbol
// (a constant or diagnostic arm, no discriminating value).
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

// emitNativeIterablePrepareForJson rebinds v to a fresh array so JSON.stringify sees the Map / Set as an array.
// A Set's loop binding is the element, a Map's the [key, value] tuple, so its children read e0[0] and e0[1].
func emitNativeIterablePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)

	entryVar := ctx.NextLocalVar("e")
	var childCodes []RTCode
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
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			childCodes = append(childCodes, childRT)
		}
	}

	if len(childCodes) == 0 {
		return RTCode{Node: textNode(v + " = Array.from(" + v + ")"), Type: CodeS}
	}

	resVar := ctx.NextLocalVar("ml")
	return wrapped("const "+resVar+" = []; for (let "+entryVar+" of "+v+") {", endStatementCode(joinStatementCodes(childCodes...)),
		resVar+".push("+entryVar+")} "+v+" = "+resVar, CodeS)
}

// EmitDependencyCall wraps the call as `<vλl> = <childHash>.fn(<vλl>)`: the child rebinds its own
// local, so the caller must capture the return to see the transform (`v[i0]` in the parent's frame
// does not auto-update). For a nested compound the child mutates in place and returns the same
// reference, making the assignment a same-ref no-op, but keeping ONE shape lets the array emit
// treat dep-call children exactly like inline atomic ones. Self-recursive calls drop the `.fn`.
func (PrepareForJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

// Finalize still emits a noop factory (~30 bytes): a parent's `<childHash>.fn(v[i])` must hit a real fn.
// isNoop reaches consumers on the RTCompiledFn entry, so they short-circuit dispatch on a noop value.
func (PrepareForJsonEmitter) Finalize(root codenode.Value) (*codenode.Node, bool) {
	return returnsInputNoop(root)
}

// undefinedAssign clears accessor in place; at the root the value is the returned parameter itself, so a bare
// `undefined` returns the same thing without a write-only parameter.
func undefinedAssign(accessor string, ctx *EmitContext) string {
	if ctx.IsRoot() {
		return "undefined"
	}
	return accessor + " = undefined"
}
