package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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

// Emitter.IsNoopType owns the verdict; Finalize's shape result is only the renderer's tripwire: a predicate
// claiming noop over a body that disagrees ships the live body and logs (renderEntryWithDeps).
//
// Each predicate mirrors ITS OWN emitter arm by arm, and where an emitter arm delegates to another family's
// helpers the predicate arm delegates to that family's predicate the same way (compactForJson reuses
// prepareForJsonClone's wholesale, their diverging object arms agreeing on never-noop; compactFromJson
// delegates restoreFromJsonMutate's shared arms but answers false at its own object arms, where the raw
// round-trip does NOT hold for the positional rebuild). Where an emitter decides a slot through a helper
// (isStrippedUnionMember, objectHasIndexSignature, iterableInnerTypes, literalFlavour, …), the predicate
// calls the SAME helper so that arm cannot drift.

// jsonNoopMode selects the encode (prepareForJson) or decode (restoreFromJsonMutate) arm table of the shared
// JSON-transform predicate. The two diverge exactly where the emitters do: Date / Temporal are noop on encode
// (native toJSON) but rebuild on decode, `undefined` is noop on encode but force-rebinds on decode, and a
// union always emits the guard chain + mismatch throw on encode but rides raw on decode when nothing wraps.
type jsonNoopMode int

const (
	noopModePrepare jsonNoopMode = iota
	noopModeRestore
	// noopModeDroppedKey asks only for the keys and absent tuple slots the restore writes back, see restoresDroppedKey.
	noopModeDroppedKey
)

func (mode jsonNoopMode) factKind() factKind {
	switch mode {
	case noopModePrepare:
		return factNoopPrepareJson
	case noopModeDroppedKey:
		return factNoDroppedKey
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

//mion:visitor TestNoopPredicates_EveryKindHasARow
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

// restoresKey: the restore writes back the key JSON dropped with an undefined value.
// Without it, an inherited name would read the Object.prototype member.
func restoresKey(rt *reflection.RunType, ctx *EmitContext) bool {
	isProp := rt.Kind == reflection.KindProperty || rt.Kind == reflection.KindPropertySignature
	return isProp && (!rt.Optional && holdsAnyValue(rt.Child, ctx) || restoresInheritedName(rt, ctx))
}

func restoresInheritedName(rt *reflection.RunType, ctx *EmitContext) bool {
	if !isInheritedPropertyName(rt.Name) {
		return false
	}
	child := ctx.ResolveRef(rt.Child)
	return child != nil && !isStrippedUnionMember(child, ctx) && (rt.Optional || acceptsUndefined(child, ctx))
}

// UnsetNames implements formats.UnsetNames for the object whose format is checked.
func (ctx *EmitContext) UnsetNames() []string { return unsetNames(ctx.formatNode, ctx) }

func unsetNames(rt *reflection.RunType, ctx *EmitContext) []string {
	var names []string
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && prop.Optional && restoresKey(prop, ctx) {
			names = append(names, prop.Name)
		}
	}
	return names
}

// skipUnset goes between a key loop's head and body to skip an own `undefined` a restore wrote; nil with no such name.
func skipUnset(rt *reflection.RunType, ctx *EmitContext, key, object *codenode.Accessor) *codenode.Node {
	unset := codenode.List{Separator: "||"}
	for _, name := range unsetNames(rt, ctx) {
		unset.Add(key, "==="+quoteJS(name)+"&&", object.Member(name, true), "===undefined")
	}
	test := unset.Done()
	if test == nil {
		return nil
	}
	return codenode.Wrap("if(", test, ")continue;else ")
}

func acceptsUndefined(rt *reflection.RunType, ctx *EmitContext) bool {
	shape := wireShapeOf(rt, ctx)
	return shape == wireAbsent || shape == wireAnyValue || shape == wireUnion && anyUnionMember(rt, ctx, acceptsUndefined)
}

// jsonNoopWalk: a nil / dangling child emits no code, as in the walker; a re-entry is assumed noop (greatest fixpoint).
type jsonNoopWalk struct {
	ctx   *EmitContext
	mode  jsonNoopMode
	check reflection.CheckWalk[bool]
	// dropped is the noopModeDroppedKey walk of a union's members.
	dropped *jsonNoopWalk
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
	return strippedOrMemo(walk.ctx, walk.mode.factKind(), rt)
}

//mion:visitor TestNoopPredicates_EveryKindHasARow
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
		// A missing optional slot is written null (fixedTuples: its absent marker, and the rest nests) and read back.
		// An optional object property can stay noop: JSON.stringify drops an absent one.
		slot := wireTupleSlotOf(rt, ctx.FixedTuples(), ctx)
		if slot.Reshaped || slot.RestoresAbsent || mode == noopModePrepare && rt.Optional {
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
		if mode != noopModePrepare && restoresKey(rt, ctx) {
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
			if registration, ok := scriptcClassReg(rt, ctx); ok && (mode != noopModePrepare || registration.HasSerialize) {
				return false
			}
			return walk.jsonNoopObjectChildren(rt)
		}
		// SubKindNonSerializable and any future subkind: CodeNS arms.
		return false

	case reflection.KindUnion:
		return unionJsonNoop(rt, ctx) && (mode == noopModePrepare || !anyUnionMember(rt, ctx, walk.writesBackKey))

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

// writesBackKey: the restore writes a dropped key back into this union member (droppedKeyGuard).
func (walk *jsonNoopWalk) writesBackKey(member *reflection.RunType, _ *EmitContext) bool {
	if walk.mode == noopModeDroppedKey {
		return !walk.check.Visit(member)
	}
	if walk.dropped == nil {
		walk.dropped = newJsonNoopWalk(walk.ctx, noopModeDroppedKey)
	}
	return !walk.dropped.check.Visit(member)
}

// restoresDroppedKey: rt's JSON is its value, but for a dropped key or an absent tuple slot the restore writes back at some depth.
func restoresDroppedKey(rt *reflection.RunType, ctx *EmitContext) bool {
	return isJsonCompatible(rt, ctx) && !jsonNoopTopLevel(rt, ctx, noopModeDroppedKey)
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

// unionJsonNoop mirrors the flat layout's RoundTripsRaw (union_flat_layout.go), dropped keys aside (writesBackKey).
// Every member must be JSON-compatible once stripped and none a named class, so neither half transforms or pairs one.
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
// Mirrors PrepareForJsonCloneEmitter.EmitVisitor's noop arms. Undefined is not noop: the clone writes it as null.
// An extra-proof array / tuple passes through: the subtree is shared by reference.
// An object or class ALWAYS clones, even when JSON-compatible: the clone is what strips undeclared keys.
// A union keeps its guard chain + throw like pj. No memo: the arms are O(1) apart from the memoized isExtraProof.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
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
// Mirrors FormatTransformEmitter.EmitVisitor exactly: unlike the JSON predicates, a kind with no transform is TRUE.
// When an emit arm learns a new transform position, add the mirror arm here.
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

// formatNoopWalk: a nil / dangling child emits no code, as in the walker; a re-entry is assumed noop (greatest fixpoint).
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

// known: an fmt-overridden node redirects to the user's cfn, real code on any path reaching it.
// Asking it before the seen mark is safe: the walk is a pure AND that stops at the first false.
func (walk *formatNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	if verdict, known := walk.ctx.walker.factsKnown(factNoopFormatTransform, rt); known {
		return verdict, true
	}
	if overrideHashForTag(rt, "fmt") != "" {
		return false, true
	}
	return false, false
}

//mion:visitor TestNoopPredicates_EveryKindHasARow
func (walk *formatNoopWalk) formatNoopVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	case reflection.KindString:
		return rt.FormatAnnotation == nil || formatTransformExpr(rt, codenode.Argument("v"), ctx) == nil

	case reflection.KindObjectLiteral:
		return walk.formatNoopObjectChildren(rt)

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindNone {
			// User classes recurse like objects (emitObjectFormat).
			return walk.formatNoopObjectChildren(rt)
		}
		if rt.SubKind == reflection.SubKindMap || rt.SubKind == reflection.SubKindSet {
			for _, inner := range iterableInnerTypes(rt, ctx) {
				if inner != nil && !walk.check.Visit(inner) {
					return false
				}
			}
		}
		// Date / URL / Temporal / builtins: identity arm.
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

	case reflection.KindUnion:
		for _, member := range unionSurvivors(rt, ctx) {
			if resolved := ctx.ResolveRef(member); resolved != nil && !isStrippedUnionMember(resolved, ctx) && !walk.check.Visit(resolved) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember, reflection.KindIndexSignature:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(rt.Child)

	// The emitter's identity default arm: no transform.
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature,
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
// Mirrors ValidateEmitter.EmitVisitor: only a root any / unknown emits the bare `true`, every other kind emitting a
// load-bearing check. Identical for every ValidateOptions variant: options cannot make any/unknown check more.
// No non-data guard: only any / unknown answer yes, and neither is non-data.
func isNoopForValidate(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	return rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown
}

/** isNoopForValidationErrors reports whether the verr entry for rt is the
 *  error-list passthrough. **/
// Mirrors ValidationErrorsEmitter.EmitVisitor: only root any/unknown emit nothing.
// No non-data guard: only any / unknown answer yes, and neither is non-data.
func isNoopForValidationErrors(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	return rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown
}

// Mirrors ParseEmitter.EmitVisitor.
func isNoopForParse(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForValidate(rt, ctx)
}

/** isNoopForCompactFromJson reports whether the cjr entry for rt is the
 *  identity. **/
// Mirrors CompactFromJsonEmitter.EmitVisitor, which reuses restoreFromJsonMutate's arms EXCEPT at object positions,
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
	// A lone property node restores through propertyRestoreFromJsonCode, which writes back a dropped key.
	// Only at the root: a union member's props must not move its envelope decision.
	result := !restoresKey(rt, ctx) && newCompactFromJsonNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopCompactFromJson, rt.ID, result)
	}
	// compactUnionMemberTransforms reads the shape verdict above for the envelope decision; the key guard only
	// decides whether THIS entry is a real function.
	return result && !restoreKeyGuardReachable(rt, ctx)
}

// compactFromJsonNoopWalk: a nil / dangling child emits no code; a re-entry is assumed noop (greatest fixpoint).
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
	return strippedOrMemo(walk.ctx, factNoopCompactFromJson, rt)
}

//mion:visitor TestNoopPredicates_EveryKindHasARow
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
// Mirrors RestoreFromJsonCloneEmitter.EmitVisitor, which reuses restoreFromJsonMutate's arms EXCEPT where it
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
	result := !restoresKey(rt, ctx) && newRestoreJsonSafeNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopRestoreJsonSafe, rt.ID, result)
	}
	return result
}

// restoreJsonSafeNoopWalk: a nil / dangling child emits no code; a re-entry is assumed noop (greatest fixpoint).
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
	return strippedOrMemo(walk.ctx, factNoopRestoreJsonSafe, rt)
}

//mion:visitor TestNoopPredicates_EveryKindHasARow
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
		// to rebuild, none is paired, none writes back what JSON dropped, and none can hide an undeclared key.
		// Miss the last conjunct and the dispatch gate replaces the child call with empty code, so the rebuild
		// never runs, the false positive the contract at the top of this file calls data corruption.
		return unionJsonNoop(rt, ctx) && !restoresDroppedKey(rt, ctx) && !anyUnionMember(rt, ctx, unionMemberMerges) &&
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

// unionMemberHidesKey negates atomicOnlyJsonIdentity's extra-proof half, asked of EVERY member, not only the atomic ones:
// predicate-true still implies emit-noop, the safe direction.
func unionMemberHidesKey(resolved *reflection.RunType, ctx *EmitContext) bool {
	return !atomicMemberExtraProof(resolved, ctx)
}

// NoopPredicateAgreement is for the corpus test only; callers assert verdict ⇒ groundTruth.
// groundTruth is a compile with the noop gate off and all but true cycles inlined, so Finalize sees the whole body.
// An unsupported compile is groundTruth=false, as an alwaysThrow entry is not the identity.
func NoopPredicateAgreement(emitter Emitter, rt *reflection.RunType, refTable map[string]*reflection.RunType, facts *FactsTable, fixedTuples bool) (verdict bool, groundTruth bool, comparable bool) {
	if rt == nil || !emitter.Supports(rt) {
		return false, false, false
	}
	predicateWalker := NewWalker(rt, "agreement", emitter)
	predicateWalker.RefTable = refTable
	predicateWalker.facts = facts
	predicateWalker.FixedTuples = fixedTuples
	predicateCtx := predicateWalker.getEmitContext(predicateWalker.accessor)
	verdict = emitter.IsNoopType(rt, predicateCtx)
	predicateWalker.putEmitContext(predicateCtx)

	groundTruthWalker := NewWalker(rt, "agreement", emitter)
	groundTruthWalker.RefTable = refTable
	groundTruthWalker.facts = facts
	groundTruthWalker.FixedTuples = fixedTuples
	groundTruthWalker.disableNoopElision = true
	groundTruthWalker.inlineCtx.InlineAllInternal = true
	compiled := groundTruthWalker.Compile()
	return verdict, compiled.isNoop && !compiled.isUnsupported, true
}
