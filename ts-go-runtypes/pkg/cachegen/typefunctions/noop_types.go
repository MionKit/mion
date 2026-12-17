package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Semantic noop predicates, "would this family's entry for T be the family identity fn?", decided over the
// TYPE GRAPH rather than the emitted code shape: Finalize's shape check only sees what the walker INLINED,
// never through a call boundary (an external dep call, a circular type, a JSON composite binding its
// primitives). The walker's dispatch gate consults these predicates before emitting a dep call, and the
// composite collector keys binding elision on the rendered entries' IsNoop flags.
//
// SOUNDNESS CONTRACT, one-directional: predicate true ⇒ the family's emitted body for T is the family
// identity. A false negative only costs bytes, the dep call stays; a false positive silently skips a real
// transform, which is data corruption. Every arm below therefore MIRRORS its emitter's per-kind dispatch
// (json_prepare.go / json_restore.go / json_prepare_clone.go / union_flat.go), and answers false when in
// doubt. The mirror is pinned by the resolver's corpus test (noop_predicate_test.go), which asserts
// verdict=true ⇒ the gate-disabled fully-inlined compile collapses to a noop body, over every fixture type.
//
// Cycles: re-entry on an in-walk id is assumed noop (greatest fixpoint, the isJsonCompatible rule), a cycle
// being identity unless some node demands a transform, which falsifies the walk on its own path. Memoization
// stores only COMPLETED top-level verdicts, since an intermediate node's in-walk value can depend on the
// cycle-back assumption for an ancestor still on the stack.

// NoopTypePredicate is the Emitter capability deciding "is this family's entry for T the family identity?"
// over the TYPE GRAPH. EVERY family implements it: the noop VERDICT is the predicate's, never the emitted
// text's. Finalize's shape result survives only as the renderer's tripwire, a predicate claiming noop while
// the compiled body disagrees ships the live body and logs (renderEntryWithDeps).
//
// Each predicate mirrors ITS OWN emitter arm by arm, and where an emitter arm delegates to another family's
// helpers the predicate arm delegates to that family's predicate the same way (compactForJson reuses
// prepareForJsonClone's wholesale, their diverging object arms agreeing on never-noop; compactFromJson
// delegates restoreFromJsonMutate's shared arms but answers false at its own object arms, where the raw
// round-trip does NOT hold for the positional rebuild). Where an emitter decides a slot through a helper
// (isStrippedUnionMember, objectHasIndexSignature, iterableInnerTypes, literalFlavour, …), the predicate
// calls the SAME helper so that arm cannot drift.
type NoopTypePredicate interface {
	IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool
}

// jsonNoopMode selects the encode (prepareForJson) or decode (restoreFromJsonMutate) arm table of the shared
// JSON-transform predicate. The two diverge exactly where the emitters do: Date / Temporal are noop on encode
// (native toJSON) but rebuild on decode, `undefined` is noop on encode but force-rebinds on decode, and a
// union always emits the guard chain + mismatch throw on encode but rides raw on decode when nothing wraps.
type jsonNoopMode int

const (
	noopModePrepare jsonNoopMode = iota
	noopModeRestore
)

func (mode jsonNoopMode) factKind() factKind {
	if mode == noopModePrepare {
		return factNoopPrepareJson
	}
	return factNoopRestoreJson
}

/** isNoopForPrepareJson reports whether the pj (mutate-encode) entry for rt is the identity. **/
func isNoopForPrepareJson(rt *reflection.RunType, ctx *EmitContext) bool {
	return jsonNoopTopLevel(rt, ctx, noopModePrepare)
}

/** isNoopForRestoreJson reports whether the rj (decode) entry for rt is the identity. **/
// Two halves: the SHAPE half (does any value need rebuilding) and the KEY-GUARD half (does the decoder ship
// the prototype-name refusal loop). A decoder over `Record<string, string>` rebuilds nothing but still
// refuses `__proto__` as a wire key, and an entry claiming noop while carrying that guard would be elided by
// the composite and the guard lost. The shape half alone keeps deciding the flat-union envelope, so the wire
// format does not move.
func isNoopForRestoreJson(rt *reflection.RunType, ctx *EmitContext) bool {
	return jsonNoopTopLevel(rt, ctx, noopModeRestore) && !restoreKeyGuardReachable(rt, ctx)
}

// restoreKeyGuardReachable reports whether the decoders' key loop (the prototype-name refusal in
// emitIndexSignatureRestoreFromJson, shared by the compact road) is compiled somewhere under rt, mirroring
// the decoders' OWN descent to an index signature. It stops at a union: one that round-trips raw emits no
// member code at all (its keys reach validate, which refuses them), and one carrying an envelope is already
// non-noop through the shape half.
func restoreKeyGuardReachable(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factRestoreKeyGuard, rt.ID); known {
			return verdict
		}
	}
	result := newRestoreKeyGuardWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factRestoreKeyGuard, rt.ID, result)
	}
	return result
}

// restoreKeyGuardWalk is restoreKeyGuardReachable's walk: a node already visited answers false.
type restoreKeyGuardWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newRestoreKeyGuardWalk(ctx *EmitContext) *restoreKeyGuardWalk {
	walk := &restoreKeyGuardWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.restoreKeyGuardVisitor, Known: walk.known,
		OnNil: false, OnReentry: false, KeepSeen: true,
	}
	return walk
}

func (walk *restoreKeyGuardWalk) known(rt *reflection.RunType) (bool, bool) {
	return walk.ctx.walker.factsKnown(factRestoreKeyGuard, rt)
}

func (walk *restoreKeyGuardWalk) restoreKeyGuardVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {
	case reflection.KindIndexSignature:
		if rt.Child == nil || wireIndexSkipped(rt, ctx) {
			return false
		}
		return ctx.ResolveRef(rt.Child) != nil
	case reflection.KindObjectLiteral:
		return walk.restoreKeyGuardInMembers(rt)
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			return walk.restoreKeyGuardInMembers(rt)
		case reflection.SubKindMap, reflection.SubKindSet:
			for _, argument := range rt.Arguments {
				if wrapper := ctx.ResolveRef(argument); wrapper != nil && walk.check.Visit(wrapper.Child) {
					return true
				}
			}
		}
		return false
	case reflection.KindProperty, reflection.KindPropertySignature:
		if child := ctx.ResolveRef(rt.Child); child == nil || isStrippedPropertyName(rt.Name) || isStrippedUnionMember(child, ctx) {
			return false
		}
		return walk.check.Visit(rt.Child)
	case reflection.KindTupleMember, reflection.KindRest, reflection.KindArray:
		return walk.check.Visit(rt.Child)
	case reflection.KindTuple:
		for _, child := range rt.Children {
			if walk.check.Visit(child) {
				return true
			}
		}
		return false
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion,
		reflection.KindIntersection, reflection.KindEnumMember, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// restoreKeyGuardInMembers is the object arm: a static or function-like member never compiles.
func (walk *restoreKeyGuardWalk) restoreKeyGuardInMembers(rt *reflection.RunType) bool {
	for _, member := range wireWalkedMembers(rt, walk.ctx) {
		if walk.check.Visit(member) {
			return true
		}
	}
	return false
}

// jsonNoopTopLevel is the memo wrapper, storing completed walks only, like isJsonCompatible.
func jsonNoopTopLevel(rt *reflection.RunType, ctx *EmitContext, mode jsonNoopMode) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(mode.factKind(), rt.ID); known {
			return verdict
		}
	}
	result := newJsonNoopWalk(ctx, mode).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(mode.factKind(), rt.ID, result)
	}
	return result
}

// requiredAnyProp: a required property whose value can be undefined, so JSON drops its key and the restore writes it back.
func requiredAnyProp(rt *reflection.RunType, ctx *EmitContext) bool {
	isProp := rt.Kind == reflection.KindProperty || rt.Kind == reflection.KindPropertySignature
	return isProp && !rt.Optional && holdsAnyValue(rt.Child, ctx)
}

// jsonNoopWalk is jsonNoopTopLevel's walk. A nil / dangling child contributes no code, as in the walker, and a
// re-entry is assumed noop (greatest fixpoint).
type jsonNoopWalk struct {
	ctx   *EmitContext
	mode  jsonNoopMode
	check reflection.CheckWalk[bool]
}

func newJsonNoopWalk(ctx *EmitContext, mode jsonNoopMode) *jsonNoopWalk {
	walk := &jsonNoopWalk{ctx: ctx, mode: mode}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.jsonNoopVisitor, Known: walk.known,
		OnNil: true, OnReentry: true, KeepSeen: true,
	}
	return walk
}

// known: non-data renders a CodeNS throw, which any shortcut verdict would hide; then the memo.
func (walk *jsonNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	if isStrippedUnionMember(rt, walk.ctx) {
		return false, true
	}
	return walk.ctx.walker.factsKnown(walk.mode.factKind(), rt)
}

func (walk *jsonNoopWalk) jsonNoopVisitor(rt *reflection.RunType) bool {
	ctx, mode := walk.ctx, walk.mode
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// Atomic JSON-compatible kinds: both emitters' "" arms.
		return true

	case reflection.KindTemplateLiteral, reflection.KindIntersection:
		// String-flavoured at runtime, the defensive-noop arm in both emitters.
		return true

	case reflection.KindUndefined:
		// Both write real code: pj the `null` JSON holds, rj a `v = undefined` force-rebind.
		return false

	case reflection.KindLiteral:
		// bigint / symbol literals carry value transforms, primitive ones do not.
		return literalFlavour(rt) == litPrimitive

	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(child) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember:
		// A missing optional slot is written null (fixedTuples: its absent marker, and the rest nests). An optional
		// object property can stay noop: JSON.stringify drops an absent one.
		if rt.Optional || isReshapedTupleMember(rt, ctx) {
			return false
		}
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		resolved := ctx.ResolveRef(rt.Child)
		if resolved == nil {
			return true
		}
		// The restore writes back a required any / unknown key JSON dropped (emitPropertyRestoreFromJson).
		if mode == noopModeRestore && requiredAnyProp(rt, ctx) {
			return false
		}
		// A stripped value drops with empty code, as in strippedPropertyDrop, except one JSON.stringify would serialize
		// (a Promise, a typed array): prepare (mutate) must `delete` it from the live object, and that is real code.
		if isStrippedUnionMember(resolved, ctx) {
			if mode == noopModePrepare && !isStrippedPropertyName(rt.Name) && jsonStringifyLeaks(resolved, ctx.ResolveRef) {
				return false
			}
			return true
		}
		return walk.check.Visit(resolved)

	case reflection.KindIndexSignature:
		if rt.Child == nil {
			return true
		}
		// A skipped signature emits nothing, except a `delete` loop in prepare (mutate) when JSON.stringify would
		// still write its values, as in emitIndexSignaturesJsonMutate.
		if wireIndexSkipped(rt, ctx) {
			return mode != noopModePrepare || !indexSignatureLeaks(rt, ctx)
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindObjectLiteral:
		return walk.jsonNoopObjectChildren(rt)

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Encode uses the builtin toJSON(), decode rebuilds via Temporal.<T>.from(v).
			return mode == noopModePrepare
		}
		switch rt.SubKind {
		case reflection.SubKindDate, reflection.SubKindUrl:
			// Encode uses the builtin toJSON(), decode rebuilds via new Date(v) / new URL(v).
			return mode == noopModePrepare
		case reflection.SubKindMap, reflection.SubKindSet:
			// Iterable ↔ array-of-entries transforms on both halves.
			return false
		case reflection.SubKindNone:
			// A named class's registry branch is never identity; under scriptc only a registered class's handler call is.
			if registryClassName(rt, ctx) != "" {
				return false
			}
			if registration, ok := scriptcClassReg(rt, ctx); ok && (mode == noopModeRestore || registration.HasSerialize) {
				return false
			}
			return walk.jsonNoopObjectChildren(rt)
		}
		// SubKindNonSerializable and any future subkind: CodeNS arms.
		return false

	case reflection.KindUnion:
		return unionJsonNoop(rt, ctx)

	// Void (`v = undefined` on both halves), BigInt / Symbol / Regexp (value transforms), Never / Promise /
	// function kinds (CodeNS): not noop.
	case reflection.KindNever, reflection.KindVoid, reflection.KindSymbol, reflection.KindBigInt, reflection.KindRegexp,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// jsonNoopObjectChildren mirrors the object emits' member walk: a static or function-like member is a
// skipped slot, every surviving property must be noop. Same skip set as objectChildrenCompat (json_compat.go).
func (walk *jsonNoopWalk) jsonNoopObjectChildren(rt *reflection.RunType) bool {
	for _, resolved := range wireWalkedMembers(rt, walk.ctx) {
		if walk.mode == noopModePrepare && isHiddenAccessor(resolved, walk.ctx) {
			return false
		}
		if !walk.check.Visit(resolved) {
			return false
		}
	}
	return true
}

// unionJsonNoop mirrors the flat layout's RoundTripsRaw (union_flat_layout.go): BOTH halves are identity exactly when
// every member is JSON-compatible after DataOnly-stripping and none is a named class, so nothing transforms and no
// member is paired. The degenerate all-dangling / empty layout emits nothing on either half; the all-stripped case does
// NOT, see the guard.
func unionJsonNoop(rt *reflection.RunType, ctx *EmitContext) bool {
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	// As in dataOnlyUnionMembers: an all-stripped union is `never` and renders an alwaysThrow, not the identity.
	// An all-dangling / empty union has no stripped member here and stays noop via the loop.
	strippedCount := 0
	for _, ref := range children {
		if isStrippedUnionMember(ctx.ResolveRef(ref), ctx) {
			strippedCount++
		}
	}
	if len(children) > 0 && strippedCount == len(children) {
		return false
	}
	for _, ref := range children {
		resolved := ctx.ResolveRef(ref)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			// dataOnlyUnionMembers drops stripped members before bucketing.
			continue
		}
		// buildFlatLayout bucketing: an object-like member with an index signature falls into the ATOMIC bucket,
		// dynamic keys being unmergeable.
		if isObjectLikeKind(resolved.Kind) && objectHasIndexSignature(resolved, ctx) {
			if !isJsonCompatible(resolved, ctx) {
				return false
			}
			continue
		}
		if resolved.Kind == reflection.KindObjectLiteral || resolved.Kind == reflection.KindClass {
			if resolved.Kind == reflection.KindClass && resolved.SubKind != reflection.SubKindNone {
				if !isJsonCompatible(resolved, ctx) {
					return false
				}
				continue
			}
			// A named plain user class routes as an atomic member that reconstructs the instance on decode, real code
			// even though its props are JSON-compatible.
			if resolved.Kind == reflection.KindClass && userClassName(resolved) != "" {
				return false
			}
			// Object bucket: a fully JSON-compatible object / record member round-trips raw.
			if !isJsonCompatible(resolved, ctx) {
				return false
			}
			continue
		}
		if !isJsonCompatible(resolved, ctx) {
			return false
		}
	}
	return !mergedPropHoldsClass(children, ctx)
}

/** isNoopForPrepareJsonSafe reports whether the pjs (clone-encode) entry for rt is the identity. **/
// Mirrors PrepareForJsonCloneEmitter.Emit's noop arms: atomic JSON kinds (not undefined, which the clone writes as
// null), primitive literals, the defensive intersection / template-literal arms, and the
// extra-proof pass-through gates on arrays and tuples, an extra-proof subtree being shared by reference.
// An object or class ALWAYS clones, the clone being what strips undeclared keys, so it is never noop here
// even when JSON-compatible; a union keeps its guard chain + throw like pj. No memo: the arms are O(1) apart
// from the already-memoized isExtraProof.
func isNoopForPrepareJsonSafe(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum,
		reflection.KindTemplateLiteral, reflection.KindIntersection:
		return true
	case reflection.KindLiteral:
		return literalFlavour(rt) == litPrimitive
	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return isExtraProof(ctx.ResolveRef(rt.Child), ctx)
	case reflection.KindTuple:
		if len(rt.Children) == 0 {
			return true
		}
		return isExtraProof(rt, ctx)
	case reflection.KindNever, reflection.KindVoid, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindClass,
		reflection.KindTypeParameter, reflection.KindUnion, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindObjectLiteral, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

/** isNoopForFormatTransform reports whether the fmt entry for rt is the identity. **/
// Mirrors FormatTransformEmitter.Emit exactly: the ONLY non-identity leaf is a string whose FormatAnnotation
// carries a value transform, objects / user classes / properties / arrays / tuples recurse to reach one, and
// every other kind, unions included, is the emitter's identity default arm. Unlike the JSON predicates the
// default arm is therefore TRUE; when an emit arm learns a new transform position, add the mirror arm here.
// fmt is publicly overridable, so a node carrying Overrides["fmt"] is never identity, the walker dep-calling
// its cfn redirect. The dispatch gate skips the predicate for the DIRECT override child, but a deeper
// descendant's override must falsify the walk here, or the gate would elide the subtree reaching the redirect.
// No non-data guard: fmt never throws, it leaves a value it does not format as it is, so identity is its real answer.
func isNoopForFormatTransform(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factNoopFormatTransform, rt.ID); known {
			return verdict
		}
	}
	result := newFormatNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopFormatTransform, rt.ID, result)
	}
	return result
}

// formatNoopWalk is isNoopForFormatTransform's walk. A nil / dangling child contributes no code, as in the walker,
// and a re-entry is assumed noop (greatest fixpoint).
type formatNoopWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newFormatNoopWalk(ctx *EmitContext) *formatNoopWalk {
	walk := &formatNoopWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.formatNoopVisitor, Known: walk.known,
		OnNil: true, OnReentry: true, KeepSeen: true,
	}
	return walk
}

// known: the memo, then an fmt-overridden node, which redirects to the user's cfn, real code on any path reaching it.
// The override test runs before the seen mark; same answers, as the walk is a pure AND that ends on the first false.
func (walk *formatNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	if verdict, known := walk.ctx.walker.factsKnown(factNoopFormatTransform, rt); known {
		return verdict, true
	}
	if overrideHashForTag(rt, "fmt") != "" {
		return false, true
	}
	return false, false
}

func (walk *formatNoopWalk) formatNoopVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	case reflection.KindString:
		return nodeFormatTransform(rt, "v") == ""

	case reflection.KindObjectLiteral:
		return walk.formatNoopObjectChildren(rt)

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindNone {
			// User classes recurse like objects (emitObjectFormat).
			return walk.formatNoopObjectChildren(rt)
		}
		// Date / Map / Set / Temporal / builtins: identity arm.
		return true

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		resolved := ctx.ResolveRef(rt.Child)
		if resolved == nil || isCallableValue(resolved, ctx) {
			// Skipped slots in emitPropertyFormat.
			return true
		}
		return walk.check.Visit(resolved)

	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(child) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	// Everything else mirrors the emitter's identity default arm (number / boolean / union / intersection /
	// enum / literal / index signature / function kinds / …), which emits no transform.
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature:
		return true
	}
	panic("unreachable")
}

// formatNoopObjectChildren mirrors emitObjectFormat's member walk: a static or function-like member is a
// skipped slot, every surviving property must be noop.
func (walk *formatNoopWalk) formatNoopObjectChildren(rt *reflection.RunType) bool {
	for _, childRef := range objectMembers(rt) {
		resolved := walk.ctx.ResolveRef(childRef)
		if resolved == nil {
			continue
		}
		if resolved.IsStatic {
			continue
		}
		if isMethodMember(resolved.Kind) {
			continue
		}
		if skipsFormat(rt, resolved) {
			continue
		}
		if !walk.check.Visit(resolved) {
			return false
		}
	}
	return true
}

/** isNoopForValidate reports whether the val entry for rt is `() => true`. **/
// Mirrors ValidateEmitter.Emit: only a root any / unknown emits the bare `true`, every other kind emitting a
// load-bearing check. Identical for every ValidateOptions variant: options cannot make any/unknown check more.
// No non-data guard: only any / unknown answer yes, and neither is non-data.
func isNoopForValidate(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	// A contains-bearing unknown is a REAL check (the occurrence count), never the trivial `() => true`.
	if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
		return false
	}
	return rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown
}

/** isNoopForValidationErrors reports whether the verr entry for rt is the
 *  error-list passthrough. **/
// Mirrors ValidationErrorsEmitter.Emit: only root any/unknown emit nothing.
// No non-data guard: only any / unknown answer yes, and neither is non-data.
func isNoopForValidationErrors(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	// Contains-bearing nodes push real errors.
	if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
		return false
	}
	return rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown
}

// Mirrors ParseEmitter.Emit.
func isNoopForParse(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForValidate(rt, ctx)
}

/** isNoopForCompactFromJson reports whether the cjr entry for rt is the
 *  identity. **/
// Mirrors CompactFromJsonEmitter.Emit, which reuses restoreFromJsonMutate's arms EXCEPT at object positions,
// where the positional-to-keyed rebuild is real work for every object shape rj would let round-trip raw. The
// union arm IS emitUnionRestoreFromJsonFlat, so its noop condition delegates to the shared restore-side rule.
func isNoopForCompactFromJson(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factNoopCompactFromJson, rt.ID); known {
			return verdict
		}
	}
	// A lone property node restores through emitPropertyRestoreFromJson, which writes back a required any key.
	// Only at the root: a union member's props must not move its envelope decision.
	result := !requiredAnyProp(rt, ctx) && newCompactFromJsonNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopCompactFromJson, rt.ID, result)
	}
	// compactUnionMemberTransforms reads the shape verdict above for the envelope decision; the key guard only
	// decides whether THIS entry is a real function.
	return result && !restoreKeyGuardReachable(rt, ctx)
}

// compactFromJsonNoopWalk is isNoopForCompactFromJson's walk. A nil / dangling child contributes no code, and a re-entry is assumed
// noop (greatest fixpoint).
type compactFromJsonNoopWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newCompactFromJsonNoopWalk(ctx *EmitContext) *compactFromJsonNoopWalk {
	walk := &compactFromJsonNoopWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.compactFromJsonNoopVisitor, Known: walk.known,
		OnNil: true, OnReentry: true, KeepSeen: true,
	}
	return walk
}

// known: non-data renders a CodeNS throw, which any shortcut verdict would hide; then the memo.
func (walk *compactFromJsonNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	if isStrippedUnionMember(rt, walk.ctx) {
		return false, true
	}
	return walk.ctx.walker.factsKnown(factNoopCompactFromJson, rt)
}

func (walk *compactFromJsonNoopWalk) compactFromJsonNoopVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		return true

	case reflection.KindIntersection, reflection.KindTemplateLiteral:
		return true

	case reflection.KindLiteral:
		return literalFlavour(rt) == litPrimitive

	case reflection.KindObjectLiteral, reflection.KindClass:
		// Every object shape does real decode work under compact, every class subkind too: Date / Temporal /
		// Map / Set rebuild, a plain class takes the positional rebuild plus the serializer wrap.
		return false

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		resolved := ctx.ResolveRef(rt.Child)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			return true
		}
		return walk.check.Visit(resolved)

	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(child) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember:
		// Same rule as restoreFromJsonMutate: an optional or rest slot reshapes, a required one follows its child.
		if rt.Optional || isReshapedTupleMember(rt, ctx) {
			return false
		}
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindIndexSignature:
		if rt.Child == nil || isSymbolKeyedIndexSig(rt, ctx) {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindUnion:
		// The compact union arm is the SAFE restore, rebuilding each object from its declared shape, so a member that can
		// hide an undeclared key (any object member, rebuilt from positions) rules out the identity.
		return unionJsonNoop(rt, ctx) && !walk.compactUnionMembersTransform(rt) &&
			!anyUnionMember(rt, ctx, unionMemberHidesKey)

	// undefined / void (force-rebind), bigint / symbol / regexp (value transforms), never / promise / function
	// kinds (unsupported): not noop.
	case reflection.KindNever, reflection.KindVoid, reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

/** isNoopForRestoreJsonSafe reports whether the rjs entry for rt is the
 *  identity. **/
// Mirrors RestoreFromJsonCloneEmitter.Emit, which reuses restoreFromJsonMutate's arms EXCEPT where it
// rebuilds, and a rebuild is real work at every object shape rj would let round-trip raw. Unlike cjr this
// returns ONE verdict with no separate key-guard conjunct, cjr's shape half feeding the compact envelope
// decision while rjs has no second reader. Never route this predicate into a wire-shape decision: the wire
// is pjs's, and this must not be able to move it.
func isNoopForRestoreJsonSafe(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factNoopRestoreJsonSafe, rt.ID); known {
			return verdict
		}
	}
	result := !requiredAnyProp(rt, ctx) && newRestoreJsonSafeNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopRestoreJsonSafe, rt.ID, result)
	}
	return result
}

// restoreJsonSafeNoopWalk is isNoopForRestoreJsonSafe's walk. A nil / dangling child contributes no code, and a re-entry is assumed
// noop (greatest fixpoint).
type restoreJsonSafeNoopWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newRestoreJsonSafeNoopWalk(ctx *EmitContext) *restoreJsonSafeNoopWalk {
	walk := &restoreJsonSafeNoopWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.restoreJsonSafeNoopVisitor, Known: walk.known,
		OnNil: true, OnReentry: true, KeepSeen: true,
	}
	return walk
}

// known: non-data renders a CodeNS throw, which any shortcut verdict would hide; then the memo.
func (walk *restoreJsonSafeNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	if isStrippedUnionMember(rt, walk.ctx) {
		return false, true
	}
	return walk.ctx.walker.factsKnown(factNoopRestoreJsonSafe, rt)
}

func (walk *restoreJsonSafeNoopWalk) restoreJsonSafeNoopVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		return true

	case reflection.KindIntersection, reflection.KindTemplateLiteral:
		return true

	case reflection.KindLiteral:
		return literalFlavour(rt) == litPrimitive

	case reflection.KindObjectLiteral, reflection.KindClass:
		// Every object shape rebuilds (a zero-prop object to `{}`, which is how it strips), every class subkind
		// rebuilds or is unsupported, and the delegated index-signature path still ships the key-refusal loop.
		return false

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		resolved := ctx.ResolveRef(rt.Child)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			return true
		}
		return walk.check.Visit(resolved)

	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		// Deliberately NOT isExtraProof, the shortcut prepareForJsonClone takes: extraProofVisitor answers true
		// for a bigint or symbol literal, both of which this emitter transforms, and that would be corruption.
		return walk.check.Visit(rt.Child)

	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(child) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember:
		if rt.Optional || isReshapedTupleMember(rt, ctx) {
			return false
		}
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	case reflection.KindIndexSignature:
		// A skipped or child-less signature emits nothing; everything else ships the rebuild or rj's
		// key-refusal loop, both real code.
		return rt.Child == nil || wireIndexSkipped(rt, ctx)

	case reflection.KindUnion:
		// Mirrors the emit's atomicOnlyJsonIdentity() gate: identity only when no member carries an object shape
		// to rebuild, none is paired, and none can hide an undeclared key. Miss the last conjunct and the
		// dispatch gate replaces the child call with empty code, so the rebuild never runs, the false positive
		// the contract at the top of this file calls data corruption.
		return unionJsonNoop(rt, ctx) && !anyUnionMember(rt, ctx, unionMemberMerges) && !anyUnionMember(rt, ctx, unionMemberHidesKey)

	// undefined / void (force-rebind), bigint / symbol / regexp (value transforms), never / promise / function
	// kinds (unsupported): not noop.
	case reflection.KindNever, reflection.KindVoid, reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined,
		reflection.KindRegexp, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// anyUnionMember reports whether pred holds for a surviving member. Hand-rolled rather than read off
// buildFlatLayout, which emits drop diagnostics a predicate must not duplicate (the reason
// compactUnionMembersTransform avoids it too); stripping mirrors dataOnlyUnionMembers via isStrippedUnionMember.
func anyUnionMember(rt *reflection.RunType, ctx *EmitContext, pred func(*reflection.RunType, *EmitContext) bool) bool {
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	for _, child := range children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			continue
		}
		if pred(resolved, ctx) {
			return true
		}
	}
	return false
}

// unionMemberHidesKey negates the emit's AtomicsExtraProof conjunct, asked of EVERY member rather than the
// atomic bucket alone, so predicate-true still implies emit-noop, the safe direction.
func unionMemberHidesKey(resolved *reflection.RunType, ctx *EmitContext) bool {
	return !atomicMemberExtraProof(resolved, ctx)
}

// NoopPredicateAgreement is the corpus-test surface, not part of the render pipeline: it returns the emitter
// predicate's verdict for rt beside the GROUND TRUTH from compiling rt with the dispatch gate disabled and
// allInternal inlining, so nothing externalizes but true cycles and Finalize's shape check sees the whole
// body. comparable is false when the emitter has no predicate or does not support rt, and an unsupported
// compile reports groundTruth=false, an alwaysThrow entry not being the identity. Callers assert the
// soundness direction: verdict ⇒ groundTruth.
func NoopPredicateAgreement(emitter Emitter, rt *reflection.RunType, refTable map[string]*reflection.RunType, facts *FactsTable, fixedTuples bool) (verdict bool, groundTruth bool, comparable bool) {
	predicate, hasPredicate := emitter.(NoopTypePredicate)
	if !hasPredicate || rt == nil || !emitter.Supports(rt) {
		return false, false, false
	}
	predicateWalker := NewWalker(rt, "agreement", emitter)
	predicateWalker.RefTable = refTable
	predicateWalker.facts = facts
	predicateWalker.FixedTuples = fixedTuples
	predicateCtx := predicateWalker.getEmitContext(predicateWalker.Vλl)
	verdict = predicate.IsNoopType(rt, predicateCtx)
	predicateWalker.putEmitContext(predicateCtx)

	groundTruthWalker := NewWalker(rt, "agreement", emitter)
	groundTruthWalker.RefTable = refTable
	groundTruthWalker.facts = facts
	groundTruthWalker.FixedTuples = fixedTuples
	groundTruthWalker.disableNoopElision = true
	groundTruthWalker.inlineCtx.InlineAllInternal = true
	_, groundTruth, isUnsupported := groundTruthWalker.Compile()
	if isUnsupported {
		groundTruth = false
	}
	return verdict, groundTruth, true
}
