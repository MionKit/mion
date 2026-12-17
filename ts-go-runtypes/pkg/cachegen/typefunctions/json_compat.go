package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// isJsonCompatible reports whether values of `rt` round-trip identically through native `JSON.parse(JSON.stringify(v))`
// AND get no encode/decode transform from any JSON emit family. Both halves matter: Date needs no encode work (toJSON is
// enough), but the decode MUST call `new Date(...)`, so the round-trip is not identity-preserving and Date is false.
// In a union it says whether a member reads back raw (decodeClassOf), the input to the needsDiscriminator rule.
// Cycles: a re-entry on a visited `rt.ID` counts as compatible; a non-cycle leaf that is not makes the outer call false.
func isJsonCompatible(rt *reflection.RunType, ctx *EmitContext) bool {
	// Resolve first, so the memo reads and stores the target's verdict under its own id: Map/Set inner types reach here
	// as refs.
	rt = ctx.ResolveRef(rt)
	if rt != nil && rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factJsonCompat, rt.ID); known {
			return verdict
		}
	}
	result := newJsonCompatWalk(ctx).check.Visit(rt)
	// Only COMPLETED top-level walks are stored: an intermediate node's in-walk value can depend on the cycle-back
	// assumption for an ancestor still on the stack, so it is not context-free. The top-level result is.
	if rt != nil && rt.ID != "" {
		ctx.walker.factsStore(factJsonCompat, rt.ID, result)
	}
	return result
}

// jsonCompatWalk is isJsonCompatible's walk: a nil node is not compatible, a re-entry is.
type jsonCompatWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newJsonCompatWalk(ctx *EmitContext) *jsonCompatWalk {
	walk := &jsonCompatWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.jsonCompatVisitor, Known: walk.known,
		OnNil: false, OnReentry: true, KeepSeen: true,
	}
	return walk
}

// known: non-data renders a CodeNS throw, which any shortcut verdict would hide; then the memo, a completed top-level
// verdict being context-free, so reusable at any depth.
func (walk *jsonCompatWalk) known(rt *reflection.RunType) (bool, bool) {
	if isStrippedUnionMember(rt, walk.ctx) {
		return false, true
	}
	return walk.ctx.walker.factsKnown(factJsonCompat, rt)
}

func (walk *jsonCompatWalk) jsonCompatVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	case reflection.KindString,
		reflection.KindNumber,
		reflection.KindBoolean,
		reflection.KindNull,
		reflection.KindAny,
		reflection.KindUnknown,
		reflection.KindObject,
		reflection.KindEnum,
		reflection.KindTemplateLiteral:
		return true

	case reflection.KindLiteral:
		// A bigint / symbol literal has an encode-side transform; a primitive literal is a noop.
		for _, flag := range rt.Flags {
			if flag == "bigint" || flag == "symbol" {
				return false
			}
		}
		return true

	case reflection.KindBigInt, reflection.KindUndefined, reflection.KindVoid:
		return false

	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))

	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(ctx.ResolveRef(child)) {
				return false
			}
		}
		return true

	case reflection.KindTupleMember:
		// Its JSON form is not its value, so it does not read back raw in a union.
		if isReshapedTupleMember(rt, ctx) {
			return false
		}
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		resolved := ctx.ResolveRef(rt.Child)
		// The per-prop emit skips a function-like property (a callable interface too), so it adds no transform.
		if resolved != nil && isCallableValue(resolved, ctx) {
			return true
		}
		return walk.check.Visit(resolved)

	case reflection.KindIndexSignature:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))

	case reflection.KindObjectLiteral:
		return walk.objectChildrenCompat(rt)

	case reflection.KindIntersection:
		// Defensive: the checker usually pre-resolves intersections; one that slips through is compatible iff its parts are.
		for _, child := range rt.Children {
			if !walk.check.Visit(ctx.ResolveRef(child)) {
				return false
			}
		}
		return true

	case reflection.KindUnion:
		children := rt.SafeUnionChildren
		if len(children) == 0 {
			children = rt.Children
		}
		for _, child := range children {
			resolved := ctx.ResolveRef(child)
			if !walk.check.Visit(resolved) {
				return false
			}
			// A named class is rebuilt on decode (decodeClassOf), so the union does not ride raw even with props that do.
			if resolved != nil && isNamedUserClass(resolved) {
				return false
			}
		}
		return !mergedPropHoldsClass(children, ctx)

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// A Temporal serializes via toJSON() to a string, like Date, so a union containing one wraps.
			return false
		}
		switch rt.SubKind {
		case reflection.SubKindDate,
			reflection.SubKindUrl,
			reflection.SubKindMap,
			reflection.SubKindSet,
			reflection.SubKindNonSerializable:
			return false
		case reflection.SubKindNone:
			// A named class may have a serializer, so even nested in a union member it does not round-trip raw.
			// Decided by the type alone, never by registration or target: the wire never depends on the target.
			if isNamedUserClass(rt) {
				return false
			}
			return walk.objectChildrenCompat(rt)
		}
		return false

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// mergedPropHoldsClass: two object members declare one prop with different types, one a named class, which can
// write any JSON kind, so the merged prop is paired (needsDiscriminator) and the union does not ride raw.
func mergedPropHoldsClass(children []*reflection.RunType, ctx *EmitContext) bool {
	types := map[string]map[string]bool{}
	classProps := map[string]bool{}
	for _, child := range children {
		resolved := ctx.ResolveRef(child)
		if !unionMemberMerges(resolved, ctx) {
			continue
		}
		for _, member := range wireObjectOf(resolved, ctx, wireKeyed).Members {
			if member.Role != roleProp || member.Member == nil || member.Member.Child == nil {
				continue
			}
			name := member.Member.Name
			if types[name] == nil {
				types[name] = map[string]bool{}
			}
			types[name][member.Member.Child.ID] = true
			if value := ctx.ResolveRef(member.Member.Child); value != nil && isNamedUserClass(value) {
				classProps[name] = true
			}
		}
	}
	for name := range classProps {
		if len(types[name]) > 1 {
			return true
		}
	}
	return false
}

// unionMemberMerges reports whether a resolved union member buckets into the flat-union merged object, which the
// clone decode rebuilds from its declared props. Mirrors buildFlatLayout's ObjectMembers bucketing
// (union_flat_layout.go): an object-like member with an index signature stays in the atomic bucket.
func unionMemberMerges(resolved *reflection.RunType, ctx *EmitContext) bool {
	if resolved == nil {
		return false
	}
	if isObjectLikeKind(resolved.Kind) && objectHasIndexSignature(resolved, ctx) {
		return false
	}
	if resolved.Kind == reflection.KindObjectLiteral {
		return true
	}
	return resolved.Kind == reflection.KindClass && resolved.SubKind == reflection.SubKindNone
}

// objectChildrenCompat is the shared body for ObjectLiteral and plain Class; it skips static and function-like members
// the same way the per-kind dispatch does.
func (walk *jsonCompatWalk) objectChildrenCompat(rt *reflection.RunType) bool {
	for _, resolved := range wireWalkedMembers(rt, walk.ctx) {
		if isHiddenAccessor(resolved, walk.ctx) {
			return false
		}
		if !walk.check.Visit(resolved) {
			return false
		}
	}
	return true
}

// litFlavour classifies a KindLiteral's serialization flavour, shared by the JSON emit families, which differ only in
// the per-family leaf op: a bigint or symbol literal carries a value transform, a primitive literal is a noop.
type litFlavour int

const (
	litPrimitive litFlavour = iota
	litBigInt
	litSymbol
)

// literalFlavour returns the litFlavour for a KindLiteral RunType; bigint takes priority over symbol, matching the
// set-membership order the emitters used. Linear scan: Flags holds a couple of entries, a map per call was churn.
func literalFlavour(rt *reflection.RunType) litFlavour {
	hasSymbol := false
	for _, flag := range rt.Flags {
		if flag == "bigint" {
			return litBigInt
		}
		if flag == "symbol" {
			hasSymbol = true
		}
	}
	if hasSymbol {
		return litSymbol
	}
	return litPrimitive
}
