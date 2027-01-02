package typefunctions

import (
	"cmp"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_flat_layout.go holds the structural decisions every flat-union emitter shares: bucketing members
// into atomic vs object, the merged-property list, and the wrap flags. Layout lives ONLY here, never on
// reflection.RunType: the merged-prop view is an encoding-side dispatch fiction no canonical RunType
// represents, and the protocol describes types, not chosen wire formats.

// FlatLayout is the pre-computed flat-union layout; iterating it should be the only structural work an emitter does.
type FlatLayout struct {
	// AtomicMembers are the members on per-member dispatch: atomics, indexed objects, classes with a non-default SubKind.
	// In the order they are tried, not by number.
	AtomicMembers []FlatAtomic
	// ObjectMembers are the mergeable object/class members, in the order they are tried.
	ObjectMembers []FlatObject
	// MergedProps is the deduplicated property list of ObjectMembers, by first appearance in WireIndex order.
	MergedProps []FlatMergedProp
	// NeedsDiscriminator: every arm is written `[index, value]`, the merged object as `[-1, merged]`, as two arms
	// decode one JSON kind differently (needsDiscriminator).
	NeedsDiscriminator bool
	// MergedArm is the merged object's JSON kind and read-back class, valid with ObjectMembers.
	MergedArm unionArm
	// RoundTripsRaw: every arm's JSON is its value, so the decoders only write dropped keys back (restoresDroppedKey).
	RoundTripsRaw bool
	// WireKinds: the JSON kinds the union writes, an index pair being an array.
	WireKinds jsonKinds
	// HasDiscriminant: the object members share one required, plain-literal property, whose VALUE picks a prop's candidate.
	// It survives a round-trip, where a prop's own shape may not (`Record<string, undefined>` → `{}`).
	HasDiscriminant bool
	// DiscName is the discriminant property name (valid only with HasDiscriminant); DiscIsSafeName is its safe-name flag.
	DiscName       string
	DiscIsSafeName bool
	// DiscValues holds rendered JS discriminant literals, parallel to ObjectMembers.
	DiscValues []string
	// PositionalMerged (compact only) sends the merged object as ONE array, each of MergedProps at its Place.
	PositionalMerged bool
}

// slot is merged prop i on the wire object v, and the test that the wire holds it.
func (layout FlatLayout) slot(i int, v *codenode.Accessor) (accessor *codenode.Accessor, present *codenode.Node) {
	mp := layout.MergedProps[i]
	if layout.PositionalMerged {
		accessor = v.At(mp.Place)
		return accessor, codenode.Code(accessor, "!==undefined&&", accessor, "!=="+mp.Placeholder)
	}
	accessor = v.Member(mp.Name, mp.IsSafeName)
	return accessor, namedPropertyPresenceTest(mp.Name, v, accessor)
}

// discAccessor is the union discriminant on `v`, nil when there is no usable discriminant.
func (layout FlatLayout) discAccessor(v *codenode.Accessor) *codenode.Accessor {
	if !layout.HasDiscriminant {
		return nil
	}
	return v.Member(layout.DiscName, layout.DiscIsSafeName)
}

type FlatAtomic struct {
	Ref      *reflection.RunType
	Resolved *reflection.RunType
	// WireIndex is the member's number in `[index, value]`.
	WireIndex int
	// ClassName is the class name when this member is a named plain user class (KindClass + SubKindNone).
	// Set means per-member index dispatch, so its class-serializer wrapper reconstructs the instance on decode.
	// Its arm guards by EXACT constructor ahead of the structural fallback, never `instanceof`, which a
	// subclass instance would also satisfy (see atomicEncodeDispatch).
	ClassName string
	// Arm is the member's JSON kinds and read-back class (decodeClassOf).
	Arm unionArm
}

type FlatObject struct {
	Ref      *reflection.RunType
	Resolved *reflection.RunType
	// WireIndex orders the merged props and candidates; the merged object itself is sent as -1.
	WireIndex int
}

type FlatMergedProp struct {
	Name       string
	IsSafeName bool
	// Required is true iff every ObjectMember declared the property AND no declaration is `?:` optional.
	// Lets the emit skip the per-prop `=== undefined` guard for these slots.
	Required bool
	// HasStrippedCandidate is true iff an object member declared this name with a DataOnly-stripped type,
	// dropped from Candidates.
	// A value from that STRIPPED member still carries the key (`f2: Uint8Array` where a sibling declares `f2: Date`),
	// so the encode must guard the surviving codec with a value check and DROP the key when it matches none.
	// Always implies !Required (the stripped member never marks the prop present).
	HasStrippedCandidate bool
	Candidates           []FlatPropCandidate
	// Place is its index in the positional array (compactPlaces), 0 when keyed.
	Place int
	// Placeholder is the positional slot's absent marker (mergedSlotAbsentMarker), empty when Required or keyed.
	Placeholder string
	// EnumGuard: some member guards the key (wireMemberInfo.EnumGuard), so it is written only when own-enumerable.
	EnumGuard bool
	// OnlyProp: the object members declare no other.
	OnlyProp bool
	// NeedsDiscriminator: every candidate is `[WireIndex, value]`, as two decode one JSON kind differently.
	NeedsDiscriminator bool
	// RestoresKeyIn lists the ObjectMembers whose restore writes its key back when JSON dropped it (restoresKey).
	RestoresKeyIn []int
}

type FlatPropCandidate struct {
	ChildRef *reflection.RunType
	Resolved *reflection.RunType
	// Optional is true iff every member declaring this candidate declared it `?:` optional.
	Optional bool
	// DiscValues lists the discriminant JS literals of the object members that declared THIS candidate for the prop.
	// Populated only with a usable discriminant; a candidate shared by two members carries both their values.
	// The encoders dispatch to this candidate on a discriminant match instead of re-validating.
	DiscValues []string
	// Arm is the candidate's JSON kinds and read-back class (decodeClassOf).
	Arm unionArm
	// Members lists the ObjectMembers declaring it.
	Members []int
	// WireIndex is the candidate's number in `[index, value]`; Candidates is in the order they are tried.
	WireIndex int
}

// hasDiscDispatch reports whether the prop can select candidates by discriminant: every candidate must
// carry at least one value, or it would be unreachable.
func (mp FlatMergedProp) hasDiscDispatch() bool {
	if len(mp.Candidates) < 2 {
		return false
	}
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		if len(cand.DiscValues) == 0 {
			return false
		}
	}
	return true
}

// buildFlatLayout is the keyed layout, its drop diagnostics reported.
func buildFlatLayout(rt *reflection.RunType, ctx *EmitContext) FlatLayout {
	return buildFlatLayoutForm(rt, ctx, wireKeyed, true)
}

// buildFlatLayoutForm recomputes on each call: the work is bounded and shared state would complicate the emitter pipeline.
// report=false keeps a predicate from repeating the drop diagnostics.
func buildFlatLayoutForm(rt *reflection.RunType, ctx *EmitContext, form wireForm, report bool) FlatLayout {
	return layoutUnion(rt, ctx, form, report, false)
}

// layoutUnion builds the layout; kindsOnly leaves out what WireKinds does not depend on.
func layoutUnion(rt *reflection.RunType, ctx *EmitContext, form wireForm, report, kindsOnly bool) FlatLayout {
	layout := FlatLayout{}
	// `Date | symbol` lays out as `Date`; an all-stripped union keeps its members, to alwaysThrow (union_strip.go).
	children := unionSurvivors(rt, ctx)
	if report {
		children = dataOnlyUnionMembers(rt, ctx)
	}
	children = rewritingMembersLast(children, ctx)
	wireIndexes, seen := wireIndexesOf(rt, children), make(map[string]bool, len(children))
	for _, ref := range children {
		// Two spellings of one type are one member.
		if seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		resolved := ctx.ResolveRef(ref)
		if resolved == nil {
			continue
		}
		// Dynamic keys can't be expressed in the merged property set, so an indexed member keeps per-member dispatch.
		if isObjectLikeKind(resolved.Kind) && objectHasIndexSignature(resolved, ctx) {
			layout.AtomicMembers = append(layout.AtomicMembers, FlatAtomic{Ref: ref, Resolved: resolved, WireIndex: wireIndexes[ref.ID]})
			continue
		}
		// Other object-like kinds (Array, Tuple, Date, Map, Set …) expose no stable per-name property
		// surface, so only ObjectLiteral / Class with SubKindNone participate in the merge.
		if resolved.Kind == reflection.KindObjectLiteral || resolved.Kind == reflection.KindClass {
			if resolved.Kind == reflection.KindClass && resolved.SubKind != reflection.SubKindNone {
				layout.AtomicMembers = append(layout.AtomicMembers, FlatAtomic{Ref: ref, Resolved: resolved, WireIndex: wireIndexes[ref.ID]})
				continue
			}
			// A named plain user class routes through the atomic bucket, NOT the merge: it compiles via
			// CompileChild into the KindClass arms, so decode reconstructs the instance and the member
			// index says which class. An anonymous class (never registrable) or an object literal stays in the merge.
			if resolved.Kind == reflection.KindClass {
				if name := userClassName(resolved); name != "" {
					layout.AtomicMembers = append(layout.AtomicMembers, FlatAtomic{Ref: ref, Resolved: resolved, WireIndex: wireIndexes[ref.ID], ClassName: name})
					continue
				}
			}
			layout.ObjectMembers = append(layout.ObjectMembers, FlatObject{Ref: ref, Resolved: resolved, WireIndex: wireIndexes[ref.ID]})
			continue
		}
		layout.AtomicMembers = append(layout.AtomicMembers, FlatAtomic{Ref: ref, Resolved: resolved, WireIndex: wireIndexes[ref.ID]})
	}

	// discValueByMember is parallel to layout.ObjectMembers and feeds per-candidate DiscValues into buildMergedProps.
	discName, discIsSafe, discValueByMember, discOK := detectFlatDiscriminant(layout.ObjectMembers, ctx)
	if discOK {
		layout.HasDiscriminant = true
		layout.DiscName = discName
		layout.DiscIsSafeName = discIsSafe
		layout.DiscValues = discValueByMember
	}

	layout.MergedProps = buildMergedProps(layout.ObjectMembers, ctx, discValueByMember, report)

	// A prop's candidates take the union rule among themselves; the discriminant already names each one's member.
	for i := range layout.MergedProps {
		mp := &layout.MergedProps[i]
		takesUnionRule := len(mp.Candidates) > 1 && !layout.HasDiscriminant
		if kindsOnly && !takesUnionRule {
			continue
		}
		arms := make([]unionArm, len(mp.Candidates))
		for k, cand := range mp.Candidates {
			arms[k] = unionArm{kinds: jsonKindsVisitor(cand.ChildRef, ctx, form), class: decodeClassOf(cand.ChildRef, ctx, form)}
			mp.Candidates[k].Arm = arms[k]
		}
		mp.NeedsDiscriminator = takesUnionRule && needsDiscriminator(arms)
	}

	if form == wireCompact {
		layout.PositionalMerged = len(layout.ObjectMembers) > 0 && !layout.hasIndexSignatureMember(ctx)
		for i := 0; layout.PositionalMerged && i < len(layout.MergedProps); i++ {
			layout.MergedProps[i].Placeholder, layout.PositionalMerged = mergedSlotAbsentMarker(layout.MergedProps[i], ctx)
		}
		if layout.PositionalMerged {
			keys := make([]compactKey, len(layout.MergedProps))
			for i, mp := range layout.MergedProps {
				keys[i] = compactKey{mp.Name, !mp.Required}
			}
			for i, place := range compactPlaces(keys) {
				layout.MergedProps[i].Place = place
			}
		} else {
			for i := range layout.MergedProps {
				layout.MergedProps[i].Placeholder = ""
			}
		}
	}

	arms := make([]unionArm, 0, len(layout.AtomicMembers)+1)
	layout.RoundTripsRaw = true
	for i, m := range layout.AtomicMembers {
		arm := unionArm{kinds: jsonKindsVisitor(m.Resolved, ctx, form), class: decodeClassOf(m.Resolved, ctx, form)}
		// A compact union keeps an index-signature member keyed (compactUnionMemberTransforms), so only its values decide.
		if form == wireCompact && arm.class != decodeRaw && !isNamedUserClass(m.Resolved) && isJsonCompatible(m.Resolved, ctx) &&
			!newCompactFromJsonNoopWalk(ctx).compactUnionMemberTransforms(m.Resolved) {
			arm.class = decodeRaw
		}
		layout.AtomicMembers[i].Arm = arm
		layout.RoundTripsRaw = layout.RoundTripsRaw && arm.class == decodeRaw
		arms = append(arms, arm)
	}
	if len(layout.ObjectMembers) > 0 {
		arm := unionArm{kinds: jsonObject, class: layout.mergedDecodeClass(ctx, form)}
		if layout.PositionalMerged {
			arm.kinds = jsonArray
		}
		layout.MergedArm = arm
		layout.RoundTripsRaw = layout.RoundTripsRaw && arm.class == decodeRaw
		arms = append(arms, arm)
	}
	layout.NeedsDiscriminator = needsDiscriminator(arms)
	for _, arm := range arms {
		layout.WireKinds |= arm.kinds
	}
	if layout.NeedsDiscriminator {
		layout.WireKinds = jsonArray
	}
	return layout
}

// rewritingMembersLast: what a fitting plain member declares stays as written. Moves the try order, no wire number.
// A named class keeps its place: its plain base class would take its values.
func rewritingMembersLast(members []*reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var first, last []*reflection.RunType
	for _, ref := range members {
		member := ctx.ResolveRef(ref)
		if member != nil && !isNamedUserClass(member) && holdsNoNestedKeys(member, ctx) && !isNoopForFormatTransform(member, ctx) {
			last = append(last, ref)
		} else {
			first = append(first, ref)
		}
	}
	return append(first, last...)
}

// holdsNoNestedKeys: behind a smaller member, parse adds back the keys of rt itself, never those of an object inside it.
func holdsNoNestedKeys(rt *reflection.RunType, ctx *EmitContext) bool {
	nests := func(child *reflection.RunType) bool { return valueKinds(child, ctx)&(jsonObject|jsonArray) != 0 }
	if rt.Kind == reflection.KindArray {
		return !nests(rt.Child)
	}
	if isPlainObject(rt, ctx) {
		return !slices.ContainsFunc(wireObjectOf(rt, ctx, wireKeyed).Props(), func(prop wireMemberInfo) bool { return nests(prop.Member.Child) })
	}
	return !nests(rt)
}

// mergedDecodeClass reads the merged object back raw only when every object member's JSON is its value.
func (layout FlatLayout) mergedDecodeClass(ctx *EmitContext, form wireForm) string {
	if layout.PositionalMerged {
		return "merged"
	}
	for _, m := range layout.ObjectMembers {
		if !isJsonCompatible(m.Resolved, ctx) {
			return "merged"
		}
		if form == wireCompact && newCompactFromJsonNoopWalk(ctx).compactUnionMemberTransforms(m.Resolved) {
			return "merged"
		}
	}
	for _, mp := range layout.MergedProps {
		if mp.NeedsDiscriminator {
			return "merged"
		}
	}
	return decodeRaw
}

// atomicStructuralGuard selects an atomic member by its STRUCTURAL shape; a class tries its exact constructor first.
func atomicStructuralGuard(resolved *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	validateExpr := unionMemberValidateCheck(resolved, ctx, v)
	if isObjectLikeKind(resolved.Kind) {
		return objectGuard(v, validateExpr)
	}
	return validateExpr
}

// atomicDispatchArm is one encode arm: the member it selects and the JS boolean that routes a value to it.
type atomicDispatchArm struct {
	Member FlatAtomic
	Guard  *codenode.Node
}

// atomicEncodeDispatch returns the class lookup prologue and the atomic arms every flat JSON encoder shares, in this order:
//
//  1. Registered classes by EXACT constructor: tells two same-shape classes apart, whatever the member order.
//     Under scriptc, only when an arm before the class's own could take the instance.
//  2. Non-class members by structural guard.
//  3. Classes by structural guard: an unregistered class, a subclass instance or a plain object of that shape.
//     Two same-shape classes fall to the first, harmless as a structural decode rebuilds the declared class.
//
// NO `instanceof` arm: a subclass instance is not the declared class, and unknown-keys code owns its undeclared keys.
// A class member's TWO arms share one WireIndex, so encoders compile its body once.
func (layout FlatLayout) atomicEncodeDispatch(v *codenode.Accessor, ctx *EmitContext) (prologue RTCode, arms []atomicDispatchArm) {
	var lookups []RTCode
	seen := make(map[*codenode.Node]bool)
	for _, m := range layout.AtomicMembers {
		if m.ClassName == "" {
			continue
		}
		if ctx.Profile().StaticClassHandlers() {
			// Plain JS output, the bundled routes' client, imports no handler module.
			if _, registered := scriptcClassReg(m.Resolved, ctx); registered && ctx.walker.Typed && layout.claimedBefore(m, ctx) {
				arms = append(arms, atomicDispatchArm{Member: m, Guard: classCheckExpr(m.Resolved, v)})
			}
			continue
		}
		// Keyed by TYPE ID (the registry key) in a distinct `cix_` var: never collides with classSerializerLookup's `cs_`.
		slot, refresh := epochSlotLookup(ctx, "cix_", m.Resolved.ID, m.ClassName)
		if !seen[slot] {
			seen[slot] = true
			lookups = append(lookups, RTCode{Node: refresh, Type: CodeS})
		}
		arms = append(arms, atomicDispatchArm{Member: m, Guard: codenode.Code(slot, "&&", v, "?.constructor===", slot, ".cls")})
	}
	for i, m := range layout.AtomicMembers {
		if m.ClassName != "" {
			continue
		}
		guard := keepsKeysFirst(atomicStructuralGuard(m.Resolved, ctx, v), m.Resolved, layout.laterStructural(i), ctx, v)
		guard = layout.leavesToObject(guard, m, ctx, v)
		arms = append(arms, atomicDispatchArm{Member: m, Guard: guard})
	}
	for _, m := range layout.AtomicMembers {
		if m.ClassName == "" {
			continue
		}
		arms = append(arms, atomicDispatchArm{Member: m, Guard: atomicStructuralGuard(m.Resolved, ctx, v)})
	}
	return joinStatementCodes(lookups...), arms
}

func (layout FlatLayout) laterStructural(at int) []*reflection.RunType {
	var later []*reflection.RunType
	for _, other := range layout.AtomicMembers[at+1:] {
		if other.ClassName == "" {
			later = append(later, other.Resolved)
		}
	}
	return later
}

// leavesToObject: an open type, tried first, leaves the value to a narrower object member that drops no key of it.
func (layout FlatLayout) leavesToObject(guard *codenode.Node, m FlatAtomic, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	isOpen := m.Resolved.Kind == reflection.KindObject || isObjectLikeKind(m.Resolved.Kind) && objectHasIndexSignature(m.Resolved, ctx)
	if !layout.NeedsDiscriminator || !isOpen {
		return guard
	}
	tests := []*codenode.Node{guard}
	for _, object := range layout.ObjectMembers {
		if holdsAllOf(object.Resolved, m.Resolved, ctx) && !holdsAllOf(m.Resolved, object.Resolved, ctx) {
			takes := allOf(codenode.Not(dropsKeyOf(object.Resolved, m.Resolved, ctx, v)), unionMemberValidateCheck(object.Resolved, ctx, v))
			tests = append(tests, codenode.Not(takes))
		}
	}
	return codenode.Group(allOf(tests...))
}

// claimedBefore: a structural arm tried before the class's own could accept an instance of it.
func (layout FlatLayout) claimedBefore(class FlatAtomic, ctx *EmitContext) bool {
	beforeClass := true
	return slices.ContainsFunc(layout.AtomicMembers, func(member FlatAtomic) bool {
		beforeClass = beforeClass && member.WireIndex != class.WireIndex
		triedFirst := member.ClassName == "" || beforeClass
		return triedFirst && writesObject(member.Resolved, ctx) && mayHoldKeysOf(class.Resolved, member.Resolved, ctx)
	})
}

// takesPlainValues: a plain value of another member could reach the class's structural arm.
func takesPlainValues(class *reflection.RunType, members []*reflection.RunType, ctx *EmitContext) bool {
	// A class's own `serialize` takes only an instance.
	if !ctx.Profile().CopiesClassAsData() || !isNamedUserClass(class) || handlerOwnsWire(class, ctx) {
		return false
	}
	return slices.ContainsFunc(members, func(member *reflection.RunType) bool {
		return member != nil && member.ID != class.ID && writesObject(member, ctx) && mayHoldKeysOf(member, class, ctx)
	})
}

func (layout FlatLayout) memberTypes() []*reflection.RunType {
	var types []*reflection.RunType
	for _, member := range layout.AtomicMembers {
		types = append(types, member.Resolved)
	}
	for _, member := range layout.ObjectMembers {
		types = append(types, member.Resolved)
	}
	return types
}

func (mp FlatMergedProp) candidateTypes() []*reflection.RunType {
	var types []*reflection.RunType
	for _, candidate := range mp.Candidates {
		types = append(types, candidate.Resolved)
	}
	return types
}

// writesObject: some value of rt is a keyed object, in either wire form.
func writesObject(rt *reflection.RunType, ctx *EmitContext) bool {
	return jsonKindsVisitor(rt, ctx, wireKeyed)&jsonObject != 0
}

// mayHoldKeysOf: a value of rt can hold every key shape's guard asks for. True when unsure.
// Not mayAccept: that one is unsure of every shape with an index signature.
func mayHoldKeysOf(rt, shape *reflection.RunType, ctx *EmitContext) bool {
	if !isPlainObject(rt, ctx) || wireShapeOf(shape, ctx) != wireObject {
		return true
	}
	_, declared := collectObjectChildNames(rt, ctx)
	return !slices.ContainsFunc(wireObjectOf(shape, ctx, wireKeyed).Props(), func(prop wireMemberInfo) bool {
		needed := !prop.Member.Optional && !acceptsUndefined(ctx.ResolveRef(prop.Member.Child), ctx)
		return needed && !slices.Contains(declared, prop.Member.Name)
	})
}

// classNullCheck throws on a class serializer's null in a bare union, where it would read back as the null member.
func (layout FlatLayout) classNullCheck(m FlatAtomic, result *codenode.Node) *codenode.Node {
	if !layout.classMayWriteNull(m) {
		return nil
	}
	return classNullThrow(m.ClassName, result)
}

func classNullThrow(className string, result *codenode.Node) *codenode.Node {
	return codenode.Wrap("if(", result, "===null)throw new Error("+quoteJS("The serializer registered for class "+className+
		" returned null in a union that also holds null or undefined, where it would read back as that member: return a non-null value.")+");")
}

// nullableClassCandidate is candidate i's class name when it is a named class beside a candidate that writes null in
// a bare merged prop, so its serializer's null must throw (classNullCheck's rule); "" otherwise.
func (mp FlatMergedProp) nullableClassCandidate(i int) string {
	cand := mp.Candidates[i]
	if mp.NeedsDiscriminator || cand.Resolved == nil || !isNamedUserClass(cand.Resolved) {
		return ""
	}
	name := userClassName(cand.Resolved)
	for j, other := range mp.Candidates {
		if j != i && other.Arm.kinds&jsonNull != 0 {
			return name
		}
	}
	return ""
}

func (layout FlatLayout) classMayWriteNull(m FlatAtomic) bool {
	if layout.NeedsDiscriminator || m.ClassName == "" {
		return false
	}
	for _, other := range layout.AtomicMembers {
		if other.WireIndex != m.WireIndex && other.Arm.kinds&jsonNull != 0 {
			return true
		}
	}
	return false
}

// atomicOnlyJsonIdentity reports an all-atomic union that JSON round-trips as is, so encode and decode pass it through.
// An array is atomic: without the extra-proof half, undeclared keys inside `{a: string}[] | number` ride straight through.
func (layout FlatLayout) atomicOnlyJsonIdentity(ctx *EmitContext) bool {
	if len(layout.ObjectMembers) > 0 || !layout.RoundTripsRaw {
		return false
	}
	for _, member := range layout.AtomicMembers {
		if !atomicMemberExtraProof(member.Resolved, ctx) {
			return false
		}
	}
	return true
}

// atomicMemberExtraProof is isExtraProof plus `any`, `unknown` and bare `object`, reached through any array
// or tuple nesting. Nothing in them is declared, so a strip walk has nothing to remove and the arm would
// compile a dispatch chain that does no work (`any[] | number` emitted a `.map` that strips nothing).
// isExtraProof answers false for those three because it also decides whether a value may be SHARED by
// reference, so widening it would start sharing `any[]` somewhere unrelated: this gate stays local.
func atomicMemberExtraProof(resolved *reflection.RunType, ctx *EmitContext) bool {
	return newAtomicExtraProofWalk(ctx).check.Visit(resolved)
}

// atomicExtraProofWalk answers false on a cycle like `type T = T[]`, which keeps the dispatch: the safe answer.
// The guard is path-scoped, so a repeated sibling (`[string[], string[]]`) still answers true.
// Any false ends the walk, so a node read to its end is proven.
type atomicExtraProofWalk struct {
	ctx    *EmitContext
	check  reflection.CheckWalk[bool]
	proven map[*reflection.RunType]bool
}

func newAtomicExtraProofWalk(ctx *EmitContext) *atomicExtraProofWalk {
	walk := &atomicExtraProofWalk{ctx: ctx, proven: map[*reflection.RunType]bool{}}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.prove, Known: walk.known,
		OnNil: false, OnReentry: false, KeepSeen: false,
	}
	return walk
}

func (walk *atomicExtraProofWalk) known(resolved *reflection.RunType) (bool, bool) {
	return true, walk.proven[resolved]
}

func (walk *atomicExtraProofWalk) prove(resolved *reflection.RunType) bool {
	extraProof := walk.atomicExtraProofVisitor(resolved)
	walk.proven[resolved] = extraProof
	return extraProof
}

//mion:visitor TestAtomicExtraProof_EveryKindHasARow
func (walk *atomicExtraProofWalk) atomicExtraProofVisitor(resolved *reflection.RunType) bool {
	ctx := walk.ctx
	switch resolved.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject:
		return true
	case reflection.KindArray, reflection.KindTupleMember:
		if isReshapedTupleMember(resolved, ctx) {
			return false
		}
		if resolved.Child == nil {
			return true
		}
		leaf := ctx.ResolveRef(resolved.Child)
		return leaf != nil && walk.check.Visit(leaf)
	case reflection.KindTuple:
		for _, child := range resolved.Children {
			if member := ctx.ResolveRef(child); member != nil && !walk.check.Visit(member) {
				return false
			}
		}
		return true
	// Every other kind answers as isExtraProof, a fresh walk of its own.
	case reflection.KindNever, reflection.KindVoid, reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindClass,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return isExtraProof(resolved, ctx)
	}
	panic("unreachable")
}

// hasIndexSignatureMember reports whether an atomic member carries an index signature.
// Such a member declares every key from the union's point of view, so the unknown-keys families answer
// clean for the whole union and the safe decode keeps every key on its object branch.
func (layout FlatLayout) hasIndexSignatureMember(ctx *EmitContext) bool {
	for _, member := range layout.AtomicMembers {
		if member.Resolved != nil && isObjectLikeKind(member.Resolved.Kind) && objectHasIndexSignature(member.Resolved, ctx) {
			return true
		}
	}
	return false
}

// buildMergedProps groups the object members' properties by name, in WireIndex order; one child id is one candidate.
// discValueByMember is nil or parallel to objectMembers.
func buildMergedProps(objectMembers []FlatObject, ctx *EmitContext, discValueByMember []string, report bool) []FlatMergedProp {
	indexByName := make(map[string]int)
	presentInMember := make(map[string][]bool)
	hasOptionalDecl := make(map[string]bool)
	restoresKeyIn := make(map[string][]int)
	strippedByName := make(map[string]bool)
	var merged []FlatMergedProp
	// WireIndex lists the props and numbers the candidates, which are then sorted back to the order they are tried in.
	wireOrder := make([]int, len(objectMembers))
	for i := range wireOrder {
		wireOrder[i] = i
	}
	slices.SortFunc(wireOrder, func(left, right int) int {
		return cmp.Compare(objectMembers[left].WireIndex, objectMembers[right].WireIndex)
	})
	for _, memberIdx := range wireOrder {
		m := objectMembers[memberIdx]
		discValue := ""
		if memberIdx < len(discValueByMember) {
			discValue = discValueByMember[memberIdx]
		}
		for _, member := range wireObjectOf(m.Resolved, ctx, wireKeyed).Members {
			prop := member.Member
			switch member.Role {
			case roleProp:
			case roleMethod:
				// The stripped-child branch below never sees a method, yet its key holds a function, so guard a same-name survivor.
				reportMemberDropIf(report, member, ctx)
				if prop.Name != "" {
					strippedByName[prop.Name] = true
				}
				continue
			case roleStripped:
				// Drop it as emitProperty* does for a standalone object: keeping it alwaysThrows the WHOLE union (K2).
				reportMemberDropIf(report, member, ctx)
				if !isStrippedPropertyName(prop.Name) {
					// Guard the surviving codec: a value from THIS member still carries the key with a foreign type (G3 / G4).
					strippedByName[prop.Name] = true
				}
				continue
			default:
				reportMemberDropIf(report, member, ctx)
				continue
			}
			childResolved := ctx.ResolveRef(prop.Child)
			candidate := FlatPropCandidate{ChildRef: prop.Child, Resolved: childResolved, Optional: prop.Optional, Members: []int{memberIdx}}
			if discValue != "" {
				candidate.DiscValues = []string{discValue}
			}
			if prop.Optional {
				hasOptionalDecl[prop.Name] = true
			}
			if restoresKey(prop, ctx) {
				restoresKeyIn[prop.Name] = append(restoresKeyIn[prop.Name], memberIdx)
			}
			idx, exists := indexByName[prop.Name]
			if !exists {
				indexByName[prop.Name] = len(merged)
				merged = append(merged, FlatMergedProp{
					Name:       prop.Name,
					IsSafeName: prop.IsSafeName,
					Candidates: []FlatPropCandidate{candidate},
					EnumGuard:  member.EnumGuard,
				})
				presentInMember[prop.Name] = make([]bool, len(objectMembers))
				presentInMember[prop.Name][memberIdx] = true
				continue
			}
			presentInMember[prop.Name][memberIdx] = true
			merged[idx].EnumGuard = merged[idx].EnumGuard || member.EnumGuard
			candidates := merged[idx].Candidates
			skip := false
			for k, existing := range candidates {
				if existing.ChildRef != nil && candidate.ChildRef != nil && existing.ChildRef.ID == candidate.ChildRef.ID {
					candidates[k].Optional = existing.Optional && candidate.Optional
					candidates[k].Members = append(candidates[k].Members, memberIdx)
					if discValue != "" {
						candidates[k].DiscValues = append(candidates[k].DiscValues, discValue)
					}
					skip = true
					break
				}
			}
			if !skip {
				candidate.WireIndex = len(candidates)
				merged[idx].Candidates = append(candidates, candidate)
			}
		}
	}
	for i := range merged {
		presence := presentInMember[merged[i].Name]
		allPresent := len(presence) == len(objectMembers)
		if allPresent {
			for _, ok := range presence {
				if !ok {
					allPresent = false
					break
				}
			}
		}
		slices.Sort(restoresKeyIn[merged[i].Name])
		merged[i].RestoresKeyIn = restoresKeyIn[merged[i].Name]
		merged[i].HasStrippedCandidate = strippedByName[merged[i].Name]
		// Absent from a stripped sibling's projection, so never Required, or the emit mis-drops the `=== undefined` check.
		merged[i].Required = allPresent && !hasOptionalDecl[merged[i].Name] && !merged[i].HasStrippedCandidate
		merged[i].OnlyProp = len(merged) == 1
		for _, candidate := range merged[i].Candidates {
			slices.Sort(candidate.Members)
		}
		merged[i].Candidates = reflection.NarrowFirst(merged[i].Candidates,
			func(one, other FlatPropCandidate) int { return cmp.Compare(one.Members[0], other.Members[0]) },
			func(one, other FlatPropCandidate) bool { return holdsAllOf(one.ChildRef, other.ChildRef, ctx) })
	}
	if propsDisagree(merged) {
		sortByNarrowMember(merged, len(objectMembers), ctx)
	}
	return merged
}

// propsDisagree: two props try two members in opposite orders. Each could take its own, and no parser accepts the mix.
func propsDisagree(merged []FlatMergedProp) bool {
	byID := func(one, other FlatPropCandidate) int { return cmp.Compare(one.Members[0], other.Members[0]) }
	if !slices.ContainsFunc(merged, func(mp FlatMergedProp) bool { return !slices.IsSortedFunc(mp.Candidates, byID) }) {
		return false
	}
	before := map[[2]int]bool{}
	for _, mp := range merged {
		var tried []int
		for _, cand := range mp.Candidates {
			for _, member := range cand.Members {
				for _, earlier := range tried {
					if before[[2]int{member, earlier}] {
						return true
					}
					before[[2]int{earlier, member}] = true
				}
			}
			tried = append(tried, cand.Members...)
		}
	}
	return false
}

// sortByNarrowMember gives every prop one order: first the member with narrower types under the keys both declare.
func sortByNarrowMember(merged []FlatMergedProp, count int, ctx *EmitContext) {
	members := make([]int, count)
	for i := range members {
		members[i] = i
	}
	members = reflection.NarrowFirst(members, cmp.Compare[int], func(one, other int) bool {
		return !slices.ContainsFunc(merged, func(mp FlatMergedProp) bool {
			mine, theirs := mp.candidateOf(one), mp.candidateOf(other)
			return mine >= 0 && theirs >= 0 && !holdsAllOf(mp.Candidates[mine].ChildRef, mp.Candidates[theirs].ChildRef, ctx)
		})
	})
	for _, mp := range merged {
		first := func(cand FlatPropCandidate) int {
			return slices.IndexFunc(members, func(member int) bool { return slices.Contains(cand.Members, member) })
		}
		slices.SortFunc(mp.Candidates, func(one, other FlatPropCandidate) int { return cmp.Compare(first(one), first(other)) })
	}
}

// wireIndexesOf numbers the members that reach the JSON, gap-free, in the order of the union's children.
func wireIndexesOf(rt *reflection.RunType, survivors []*reflection.RunType) map[string]int {
	unnumbered := make(map[string]bool, len(survivors))
	for _, ref := range survivors {
		unnumbered[ref.ID] = true
	}
	indexes := make(map[string]int, len(survivors))
	for _, member := range rt.Children {
		if unnumbered[member.ID] {
			indexes[member.ID] = len(indexes)
			delete(unnumbered, member.ID)
		}
	}
	return indexes
}

// leakedStrippedProps: union twin of emitPropertyPrepareForJson's `delete`. Merged names use HasStrippedCandidate instead.
func leakedStrippedProps(objectMembers []FlatObject, merged []FlatMergedProp, ctx *EmitContext) []*reflection.RunType {
	seen := make(map[string]bool, len(merged))
	for _, mp := range merged {
		seen[mp.Name] = true
	}
	var leaked []*reflection.RunType
	for _, object := range objectMembers {
		for _, member := range wireObjectOf(object.Resolved, ctx, wireKeyed).Members {
			prop := member.Member
			if member.Role != roleStripped || seen[prop.Name] || isStrippedPropertyName(prop.Name) {
				continue
			}
			if !jsonStringifyLeaks(ctx.ResolveRef(prop.Child), ctx.ResolveRef) {
				continue
			}
			seen[prop.Name] = true
			leaked = append(leaked, prop)
		}
	}
	return leaked
}

// detectFlatDiscriminant looks for one property name every object member declares as a REQUIRED,
// plain-literal value unique across the members, returning that name, its safe-name flag and a slice
// parallel to objectMembers holding each member's discriminant JS literal.
// Self-contained on the resolved layout rather than rt.UnionDiscriminators: it accepts only the
// strictly-usable case and yields the rendered JS literal the encoders compare against directly.
// The discriminant survives a round-trip, so a sub-dispatch picking candidates by it stays byte-stable even
// when a prop normalises to an ambiguous shape (`Record<string, undefined>` collapsing to `{}` under JSON).
func detectFlatDiscriminant(objectMembers []FlatObject, ctx *EmitContext) (string, bool, []string, bool) {
	if len(objectMembers) < 2 {
		return "", false, nil, false
	}
	// Per member: the plain-literal JS value of each required literal prop.
	litByMember := make([]map[string]string, len(objectMembers))
	safeByName := make(map[string]bool)
	for memberIdx, m := range objectMembers {
		lits := make(map[string]string)
		for _, propRef := range m.Resolved.Children {
			prop := ctx.ResolveRef(propRef)
			literal, ok := requiredLiteral(prop, ctx)
			if !ok {
				continue
			}
			lits[prop.Name] = literal
			safeByName[prop.Name] = prop.IsSafeName
		}
		litByMember[memberIdx] = lits
	}
	// Pick the lowest usable name so codegen is deterministic.
	best := ""
	for name := range litByMember[0] {
		seen := make(map[string]bool, len(objectMembers))
		usable := true
		for memberIdx := range objectMembers {
			value, present := litByMember[memberIdx][name]
			if !present || seen[value] {
				usable = false
				break
			}
			seen[value] = true
		}
		if usable && (best == "" || name < best) {
			best = name
		}
	}
	if best == "" {
		return "", false, nil, false
	}
	discValueByMember := make([]string, len(objectMembers))
	for memberIdx := range objectMembers {
		discValueByMember[memberIdx] = litByMember[memberIdx][best]
	}
	return best, safeByName[best], discValueByMember, true
}

// requiredLiteral is the JS text of the one plain literal a required property takes.
func requiredLiteral(prop *reflection.RunType, ctx *EmitContext) (string, bool) {
	if prop == nil || prop.IsStatic || prop.Optional || prop.Child == nil || prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature {
		return "", false
	}
	value := ctx.ResolveRef(prop.Child)
	if value == nil || value.Kind != reflection.KindLiteral {
		return "", false
	}
	return plainLiteralJS(value)
}

// plainLiteralJS renders a KindLiteral's value as the JS literal used in an equality comparison.
// False for bigint / symbol literals, whose payload isn't directly comparable, so they are never chosen
// as a flat discriminant.
func plainLiteralJS(rt *reflection.RunType) (string, bool) {
	for _, flag := range rt.Flags {
		if flag == "bigint" || flag == "symbol" {
			return "", false
		}
	}
	literal, err := jsLiteralFromAny(rt.Literal)
	if err != nil {
		return "", false
	}
	return literal, true
}

// typedObjectArms reports whether scriptc can encode each object member through its own type.
func (layout FlatLayout) typedObjectArms(ctx *EmitContext) bool {
	if layout.PositionalMerged || layout.hasIndexSignatureMember(ctx) {
		return false
	}
	if len(layout.ObjectMembers) > 1 && !layout.HasDiscriminant {
		return false
	}
	// Without its own test, a member's `(v as T_m)` cast throws under scriptc on a sibling.
	if layout.HasDiscriminant && slices.ContainsFunc(layout.AtomicMembers, func(atomic FlatAtomic) bool { _, ok := atomic.objectTest(); return !ok }) {
		return false
	}
	for _, mp := range layout.MergedProps {
		if mp.NeedsDiscriminator || mp.HasStrippedCandidate {
			return false
		}
	}
	return true
}

// memberDiscTest reads the uncast union: scriptc checks casts at run time, so an early member cast throws on a sibling.
func (layout FlatLayout) memberDiscTest(v *codenode.Accessor, i int) *codenode.Node {
	if !layout.HasDiscriminant || i >= len(layout.DiscValues) {
		return nil
	}
	return codenode.Wrap("", layout.discAccessor(v).Node(), "==="+layout.DiscValues[i])
}

// objectTest tells an atomic member from an object one: nil and ok when the object guard already refuses its value.
func (atomic FlatAtomic) objectTest() (test wireGuard, ok bool) {
	rt := atomic.Resolved
	switch {
	case rt == nil || !isObjectLikeKind(rt.Kind):
		return nil, true
	case rt.Kind == reflection.KindArray || rt.Kind == reflection.KindTuple:
		return func(_ *EmitContext, v *codenode.Accessor) *codenode.Node { return isArray(v) }, true
	case rt.ClassRef != nil && rt.ClassRef.Builtin != "":
		return func(_ *EmitContext, v *codenode.Accessor) *codenode.Node {
			return codenode.Group(v, " instanceof "+rt.ClassRef.Builtin)
		}, true
	}
	return nil, false
}

// atomicExclusion rules out atomic members passing the object guard, since TS refuses `v.kind` on `Date | {kind}`.
// Nil when there is none; typedObjectArms refuses a layout with a member that has no test.
func (layout FlatLayout) atomicExclusion(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !layout.HasDiscriminant {
		return nil
	}
	terms := codenode.List{Separator: "&&"}
	for _, atomic := range layout.AtomicMembers {
		if test, _ := atomic.objectTest(); test != nil {
			terms.Add("!", test(ctx, v))
		}
	}
	return terms.Done()
}

func memberRequiresProp(rt *reflection.RunType, name string, ctx *EmitContext) bool {
	for _, propRef := range rt.Children {
		prop := ctx.ResolveRef(propRef)
		if prop == nil || prop.IsStatic || prop.Name != name {
			continue
		}
		if prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature {
			continue
		}
		return !prop.Optional
	}
	return false
}

// reportUndiscriminatedScriptcUnion: no member type fits an undiscriminated merged record, so JSON fns stay untyped.
func (layout FlatLayout) reportUndiscriminatedScriptcUnion(rt *reflection.RunType, ctx *EmitContext) {
	if !ctx.Profile().TypedUnionArms() || len(layout.ObjectMembers) < 2 || layout.HasDiscriminant {
		return
	}
	ctx.EmitDiagnostic(diagnostics.CodeScriptcUnionNotDiscriminated, unionLabel(rt, layout))
}

// unionLabel is the union's name, or its object members' names joined.
func unionLabel(rt *reflection.RunType, layout FlatLayout) string {
	if rt.TypeName != "" {
		return rt.TypeName
	}
	names := make([]string, 0, len(layout.ObjectMembers))
	for _, member := range layout.ObjectMembers {
		name := member.Resolved.TypeName
		if name == "" {
			name = "{…}"
		}
		names = append(names, name)
	}
	return strings.Join(names, " | ")
}
