package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_dropped_key.go finds the union member a wire came from when JSON dropped its required any key: the encoders write
// no mark for it. The value is never handed to the union's parser, which keeps the first member that fits and drops the
// keys of a later one.

// restoresDroppedKey: some member's restore writes back a required any key JSON dropped.
func (layout FlatLayout) restoresDroppedKey(ctx *EmitContext) bool {
	return layout.mergedDropsKey(ctx) ||
		slices.ContainsFunc(layout.AtomicMembers, func(m FlatAtomic) bool { return restoresDroppedKey(m.Resolved, ctx) })
}

// mergedDropsKey is restoresDroppedKey for the object members alone.
func (layout FlatLayout) mergedDropsKey(ctx *EmitContext) bool {
	return slices.ContainsFunc(layout.ObjectMembers, func(m FlatObject) bool { return restoresDroppedKey(m.Resolved, ctx) })
}

// droppedKeyGuard says whether the restore writes mp's dropped key back as undefined, and the test that the wire
// object v comes from a member requiring it, nil when all do.
// Without a tag that is a wire fitting no other member; one that does is valid for it as is, and is left alone.
func (layout FlatLayout) droppedKeyGuard(mp FlatMergedProp, v *codenode.Accessor, ctx *EmitContext) (guard *codenode.Node, writes bool) {
	if len(mp.RequiredAnyIn) == 0 {
		return nil, false
	}
	if mp.Required {
		return nil, !mp.NeedsDiscriminator && !layout.PositionalMerged
	}
	if layout.HasDiscriminant {
		var values []string
		for _, member := range mp.RequiredAnyIn {
			values = append(values, layout.DiscValues[member])
		}
		return discCandidateGuard(layout.wireDiscAccessor(v), values), true
	}
	checks, bothDrop := codenode.List{Separator: " && "}, false
	for member := range layout.ObjectMembers {
		if slices.Contains(mp.RequiredAnyIn, member) {
			continue
		}
		exact, always := false, true
		for _, requiring := range mp.RequiredAnyIn {
			mayFit, fitsAll := layout.fitsWireOf(member, requiring, ctx)
			exact, always = exact || mayFit, always && fitsAll
		}
		fits := layout.memberFits(member, exact, v, ctx)
		if own := layout.requiredAnyPresent(member, v); own != nil && exact && member > mp.RequiredAnyIn[0] {
			// Both members lost a key: the first that fits takes the wire, as in the parser.
			fits, bothDrop = allOf(fits, own), true
		} else if always {
			// Valid without the key.
			return nil, false
		}
		checks.Item("!(", fits, ")")
	}
	if !bothDrop {
		return checks.Done(), true
	}
	requiring := codenode.List{Separator: " || "}
	for _, member := range mp.RequiredAnyIn {
		fits := layout.memberFits(member, true, v, ctx)
		if fits == nil {
			return checks.Done(), true
		}
		requiring.Item("", fits, "")
	}
	return codenode.Code("(", requiring.Done(), ") && ", checks.Done()), true
}

// memberProps is object member index's written props by name.
func (layout FlatLayout) memberProps(member int, ctx *EmitContext) map[string]*reflection.RunType {
	props := map[string]*reflection.RunType{}
	for _, prop := range wireObjectOf(layout.ObjectMembers[member].Resolved, ctx, wireKeyed).Props() {
		props[prop.Member.Name] = prop.Member
	}
	return props
}

// fitsWireOf says whether a wire object that requiring wrote may fit object member index too, as far as the JSON kinds
// of its required keys tell, and whether each one does.
func (layout FlatLayout) fitsWireOf(member, requiring int, ctx *EmitContext) (mayFit, always bool) {
	own, others := layout.memberProps(member, ctx), layout.memberProps(requiring, ctx)
	always = looseCheckGate(layout.ObjectMembers[member].Resolved, ctx, codenode.Argument("v")) == nil
	for _, mp := range layout.MergedProps {
		prop, other := own[mp.Name], others[mp.Name]
		if prop == nil || holdsAnyValue(prop.Child, ctx) {
			continue
		}
		mayMiss := prop.Optional || keyMayBeMissing(prop.Child, ctx)
		if other == nil {
			if !mayMiss {
				return false, false
			}
			continue
		}
		at, otherAt := mp.candidateOf(prop), mp.candidateOf(other)
		shareKind := mp.Candidates[at].Arm.kinds&mp.Candidates[otherAt].Arm.kinds != 0 && !(mp.NeedsDiscriminator && at != otherAt)
		if !mayMiss && !shareKind {
			return false, false
		}
		always = always && at == otherAt && (mayMiss || !other.Optional && !keyMayBeMissing(other.Child, ctx))
	}
	return true, always
}

// memberFits tests the wire object v against object member index: the JSON kinds of its required keys, and with
// exact every key's value. Nil when any wire object fits.
func (layout FlatLayout) memberFits(member int, exact bool, v *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	props := layout.memberProps(member, ctx)
	checks := codenode.List{Separator: " && "}
	for i, mp := range layout.MergedProps {
		prop := props[mp.Name]
		if prop == nil || holdsAnyValue(prop.Child, ctx) {
			continue
		}
		mayMiss := prop.Optional || keyMayBeMissing(prop.Child, ctx)
		if mayMiss && !exact {
			continue
		}
		accessor, present := layout.slot(i, v)
		at := mp.candidateOf(prop)
		cand := mp.Candidates[at]
		var fits *codenode.Node
		switch {
		case mp.NeedsDiscriminator:
			fits = codenode.Code(isArray(accessor), " && ", accessor.At(0), " === "+strconv.Itoa(at))
		case exact && cand.Arm.class == decodeRaw && mp.rawKindShared(at):
			fits = rawValueFits(cand.Resolved, ctx, accessor)
		default:
			fits = jsonKindsGuard(cand.Arm.kinds, accessor)
		}
		if mayMiss {
			checks.Add("(!(", present, ") || ", fits, ")")
		} else {
			checks.Item("", fits, "")
		}
	}
	if exact && !layout.PositionalMerged {
		checks.Item("", looseCheckGate(layout.ObjectMembers[member].Resolved, ctx, v), "")
	}
	return checks.Done()
}

// requiredAnyPresent tests that the wire object v holds every required any key of object member index, nil without one.
func (layout FlatLayout) requiredAnyPresent(member int, v *codenode.Accessor) *codenode.Node {
	checks := codenode.List{Separator: " && "}
	for i, mp := range layout.MergedProps {
		if slices.Contains(mp.RequiredAnyIn, member) {
			_, present := layout.slot(i, v)
			checks.Item("", present, "")
		}
	}
	return checks.Done()
}

// rawValueFits tests a value that reads back raw against rt: by its validator, or by its parser when JSON may have
// dropped a key the validator asks for.
func rawValueFits(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !restoresDroppedKey(rt, ctx) {
		return atomicStructuralGuard(rt, ctx, v)
	}
	operation := "parseClone"
	if ctx.wireForm() == wireCompact {
		operation = "parseCompact"
	}
	parse := ctx.registerRTLookup(ctx.CrossFamilyVariantHash(operation) + "_" + rt.ID)
	wire, err := ctx.NextLocalVar("w"), ctx.NextLocalVar("e")
	return codenode.Code("(("+wire, codenode.Annotation(ctx.AnyType(), false), ") => {try {", parse, "?.fn("+wire+");return true;} catch ("+err+") {",
		"if (!", ctx.utl(), ".isInvalid("+err+")) throw "+err+";return false;}})(", v, ")")
}

// rawArmGuard picks raw member rt by its validator, or by its parser once others, of its JSON kind, refuse the value.
func rawArmGuard(rt *reflection.RunType, others []*codenode.Node, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	guard := atomicStructuralGuard(rt, ctx, v)
	if !restoresDroppedKey(rt, ctx) {
		return guard
	}
	refused := codenode.List{Separator: " && "}
	for _, other := range others {
		refused.Item("!(", other, ")")
	}
	return codenode.Code("(", guard, ") || (", allOf(refused.Done(), rawValueFits(rt, ctx, v)), ")")
}

// rawArmGuard is rawArmGuard for atomic member m, beside the object members when they share its kind.
func (layout FlatLayout) rawArmGuard(m FlatAtomic, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !restoresDroppedKey(m.Resolved, ctx) {
		return atomicStructuralGuard(m.Resolved, ctx, v)
	}
	var others []*codenode.Node
	for _, other := range layout.AtomicMembers {
		if other.OriginalIndex != m.OriginalIndex && other.Arm.kinds&m.Arm.kinds != 0 {
			others = append(others, atomicStructuralGuard(other.Resolved, ctx, v))
		}
	}
	if m.Arm.kinds&layout.MergedArm.kinds != 0 {
		for member := range layout.ObjectMembers {
			fits := layout.memberFits(member, true, v, ctx)
			if fits == nil {
				return atomicStructuralGuard(m.Resolved, ctx, v)
			}
			others = append(others, fits)
		}
	}
	return rawArmGuard(m.Resolved, others, ctx, v)
}

// rawArmGuard is rawArmGuard for candidate i, which shares its kind.
func (mp FlatMergedProp) rawArmGuard(i int, ctx *EmitContext, accessor *codenode.Accessor) *codenode.Node {
	if !restoresDroppedKey(mp.Candidates[i].Resolved, ctx) {
		return atomicStructuralGuard(mp.Candidates[i].Resolved, ctx, accessor)
	}
	var others []*codenode.Node
	for j, other := range mp.Candidates {
		if j != i && other.Arm.kinds&mp.Candidates[i].Arm.kinds != 0 {
			others = append(others, atomicStructuralGuard(other.Resolved, ctx, accessor))
		}
	}
	return rawArmGuard(mp.Candidates[i].Resolved, others, ctx, accessor)
}

// candidateOf is the index of the candidate holding prop's type.
func (mp FlatMergedProp) candidateOf(prop *reflection.RunType) int {
	return slices.IndexFunc(mp.Candidates, func(cand FlatPropCandidate) bool {
		return cand.ChildRef != nil && prop.Child != nil && cand.ChildRef.ID == prop.Child.ID
	})
}
