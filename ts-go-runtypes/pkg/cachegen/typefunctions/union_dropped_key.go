package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_dropped_key.go finds the union member a wire came from when JSON dropped a key its restore writes back
// (restoresKey): encoders leave no mark. A parser only tests fit here: its result drops the keys that fit no member,
// which a restore keeps.

// restoresDroppedKey: some member's restore writes back a key JSON dropped.
func (layout FlatLayout) restoresDroppedKey(ctx *EmitContext) bool {
	return layout.mergedDropsKey(ctx) ||
		slices.ContainsFunc(layout.AtomicMembers, func(m FlatAtomic) bool { return restoresDroppedKey(m.Resolved, ctx) })
}

func (layout FlatLayout) mergedDropsKey(ctx *EmitContext) bool {
	return slices.ContainsFunc(layout.ObjectMembers, func(m FlatObject) bool { return restoresDroppedKey(m.Resolved, ctx) })
}

// testsBeforeWrites: a test run after a write would count an inherited name's own `undefined` as present.
func (layout FlatLayout) testsBeforeWrites() bool {
	guarded := 0
	for _, mp := range layout.MergedProps {
		if len(mp.RestoresKeyIn) > 0 && !mp.Required {
			guarded++
		}
	}
	return guarded > 1 && layout.restoresInheritedName()
}

func (layout FlatLayout) restoresInheritedName() bool {
	return slices.ContainsFunc(layout.MergedProps, func(mp FlatMergedProp) bool {
		return len(mp.RestoresKeyIn) > 0 && !mp.Required && isInheritedPropertyName(mp.Name)
	})
}

// droppedKeyGuard tests that v comes from a member restoring mp's dropped key, nil when all require or restore it.
// Without a tag, a wire that fits another member is valid for it as is, and is left alone.
// An inherited name reads a function there: its own member must fit, and a key the other lacks rules that one out.
func (layout FlatLayout) droppedKeyGuard(mp FlatMergedProp, v *codenode.Accessor, ctx *EmitContext) (guard *codenode.Node, writes bool) {
	if len(mp.RestoresKeyIn) == 0 {
		return nil, false
	}
	if mp.Required {
		return nil, !mp.NeedsDiscriminator && !layout.PositionalMerged
	}
	if len(mp.RestoresKeyIn) == len(layout.ObjectMembers) {
		return nil, true
	}
	if layout.HasDiscriminant {
		var values []string
		for _, member := range mp.RestoresKeyIn {
			values = append(values, layout.DiscValues[member])
		}
		return discCandidateGuard(layout.wireDiscAccessor(v), values), true
	}
	inherited := isInheritedPropertyName(mp.Name)
	checks, testOwn := codenode.List{Separator: "&&"}, inherited
	for member := range layout.ObjectMembers {
		if slices.Contains(mp.RestoresKeyIn, member) {
			continue
		}
		exact, always := false, true
		for _, requiring := range mp.RestoresKeyIn {
			mayFit, fitsAll := layout.fitsWireOf(member, requiring, ctx)
			exact, always = exact || mayFit, always && fitsAll
		}
		fits := layout.memberFits(member, exact, v, ctx)
		if own := layout.restoredKeysPresent(member, v); own != nil && exact && member > mp.RestoresKeyIn[0] {
			// Both members lost a key: the first that fits takes the wire, as in the parser.
			if layout.restoresInheritedName() {
				if foreign := layout.foreignKeyPresent([]int{member}, mp.RestoresKeyIn, mp, v); foreign != nil {
					own = codenode.Group(own, "||", foreign)
				}
			}
			fits, testOwn, always = allOf(fits, own), true, false
		}
		if inherited && exact {
			if foreign := layout.foreignKeyPresent(mp.RestoresKeyIn, []int{member}, mp, v); foreign != nil {
				fits, always = allOf(fits, codenode.Not(codenode.Group(foreign))), false
			}
		}
		if always || fits == nil {
			// Valid without the key.
			return nil, false
		}
		checks.Add(codenode.Not(fits))
	}
	if !testOwn {
		return checks.Done(), true
	}
	requiring := codenode.List{Separator: "||"}
	for _, member := range mp.RestoresKeyIn {
		fits := layout.memberFits(member, true, v, ctx)
		if fits == nil {
			return checks.Done(), true
		}
		if layout.restoresInheritedName() {
			// A member in between takes the wire when it fits. Tested first, for the narrowing below.
			for between := mp.RestoresKeyIn[0] + 1; between < member; between++ {
				if !slices.Contains(mp.RestoresKeyIn, between) {
					fits = allOf(layout.leavesWireTo(member, between, mp, v, ctx), fits)
				}
			}
		}
		requiring.Item("", fits, "")
	}
	if layout.restoresInheritedName() {
		// The others first: a typeof test narrows a slot, whose marker TypeScript then refuses to compare.
		return codenode.Code(checks.Done(), "&&", codenode.Group(requiring.Done())), true
	}
	return codenode.Code(codenode.Group(requiring.Done()), "&&", checks.Done()), true
}

// leavesWireTo tests that earlier does not fit v, or lacks a key of v that member declares; nil when always.
func (layout FlatLayout) leavesWireTo(member, earlier int, mp FlatMergedProp, v *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	if mayFit, _ := layout.fitsWireOf(earlier, member, ctx); !mayFit {
		return nil
	}
	takes := layout.memberFits(earlier, true, v, ctx)
	if foreign := layout.foreignKeyPresent([]int{member}, []int{earlier}, mp, v); foreign != nil {
		takes = allOf(takes, codenode.Not(codenode.Group(foreign)))
	}
	if takes == nil {
		return codenode.False()
	}
	return codenode.Not(codenode.Group(takes))
}

// foreignKeyPresent tests that v holds a key, mp aside, that one of from declares and none of members does.
func (layout FlatLayout) foreignKeyPresent(from, members []int, mp FlatMergedProp, v *codenode.Accessor) *codenode.Node {
	checks := codenode.List{Separator: "||"}
	for i, key := range layout.MergedProps {
		declaredIn := func(member int) bool { return key.candidateOf(member) >= 0 }
		if key.Name == mp.Name || key.HasStrippedCandidate || !slices.ContainsFunc(from, declaredIn) || slices.ContainsFunc(members, declaredIn) {
			continue
		}
		_, present := layout.slot(i, v)
		checks.Item("", present, "")
	}
	return checks.Done()
}

// foreignSlotPresent rules out an all-optional member: an array wire has slots for every member's keys.
func (layout FlatLayout) foreignSlotPresent(member int, v *codenode.Accessor) *codenode.Node {
	if !layout.restoresInheritedName() {
		return nil
	}
	var all []int
	for other := range layout.ObjectMembers {
		all = append(all, other)
	}
	return layout.foreignKeyPresent(all, []int{member}, FlatMergedProp{}, v)
}

func (layout FlatLayout) memberProps(member int, ctx *EmitContext) map[string]*reflection.RunType {
	props := map[string]*reflection.RunType{}
	for _, prop := range wireObjectOf(layout.ObjectMembers[member].Resolved, ctx, wireKeyed).Props() {
		props[prop.Member.Name] = prop.Member
	}
	return props
}

// fitsWireOf: may a wire object requiring wrote also fit member, as far as its JSON kinds tell, and does every one?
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
		at, otherAt := mp.candidateOf(member), mp.candidateOf(requiring)
		if !mayMiss && !mp.shareWire(at, otherAt) {
			return false, false
		}
		always = always && at == otherAt && (mayMiss || !other.Optional && !keyMayBeMissing(other.Child, ctx))
	}
	return true, always
}

// memberFits tests v by the JSON kinds of member's required keys, with exact by every key's value; nil: any fits.
func (layout FlatLayout) memberFits(member int, exact bool, v *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	props := layout.memberProps(member, ctx)
	checks := codenode.List{Separator: "&&"}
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
		at := mp.candidateOf(member)
		cand := mp.Candidates[at]
		var fits *codenode.Node
		switch {
		case mp.NeedsDiscriminator:
			fits = codenode.Code(isArray(accessor), "&&", accessor.At(0), "==="+strconv.Itoa(cand.WireIndex))
		case exact && cand.Arm.class == decodeRaw && mp.rawKindShared(at):
			fits = rawValueFits(cand.Resolved, ctx, accessor)
		default:
			fits = jsonKindsGuard(cand.Arm.kinds, accessor)
		}
		if mayMiss {
			checks.Add(codenode.Group(codenode.Not(present), "||", fits))
		} else {
			checks.Item("", fits, "")
		}
	}
	if gate := looseCheckGate(layout.ObjectMembers[member].Resolved, ctx, v); exact && gate != nil {
		if !layout.PositionalMerged {
			checks.Item("", gate, "")
		} else if foreign := layout.foreignSlotPresent(member, v); foreign != nil {
			checks.Add(codenode.Not(codenode.Group(foreign)))
		}
	}
	return checks.Done()
}

// restoredKeysPresent tests that the wire object v holds every key member's restore writes back, nil without one.
func (layout FlatLayout) restoredKeysPresent(member int, v *codenode.Accessor) *codenode.Node {
	checks := codenode.List{Separator: "&&"}
	for i, mp := range layout.MergedProps {
		// A required positional slot always holds a value.
		if slices.Contains(mp.RestoresKeyIn, member) && !(mp.Required && layout.PositionalMerged) {
			_, present := layout.slot(i, v)
			checks.Item("", present, "")
		}
	}
	return checks.Done()
}

// rawValueFits uses rt's parser where JSON may have dropped a required key, as its validator would refuse the value.
func rawValueFits(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !restoresDroppedKey(rt, ctx) {
		return atomicStructuralGuard(rt, ctx, v)
	}
	operation := "parseClone"
	if ctx.wireForm() == wireCompact {
		operation = "parseCompact"
	}
	parser, wire := ctx.CrossFamilyVariantHash(operation)+"_"+rt.ID, codenode.Argument("w")
	return formats.HoistCall(ctx, "fits", parser, codenode.Param{Local: wire, Type: ctx.AnyType()}, v, func() *codenode.Node {
		return codenode.Code("try{", ctx.registerRTLookup(parser), "?.fn(", wire, ");return true}catch(e){if(!", ctx.utl(), ".isInvalid(e))throw e;return false}")
	})
}

// rawArmGuard picks raw member rt by its validator, or by its parser once others, of its JSON kind, refuse the value.
func rawArmGuard(rt *reflection.RunType, others []*codenode.Node, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	guard := atomicStructuralGuard(rt, ctx, v)
	if !restoresDroppedKey(rt, ctx) {
		return guard
	}
	refused := codenode.List{Separator: "&&"}
	for _, other := range others {
		refused.Add(codenode.Not(other))
	}
	return codenode.Code(codenode.Group(guard), "||", codenode.Group(allOf(refused.Done(), rawValueFits(rt, ctx, v))))
}

// rawArmGuard is rawArmGuard for atomic member m, beside the object members when they share its kind.
func (layout FlatLayout) rawArmGuard(m FlatAtomic, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !restoresDroppedKey(m.Resolved, ctx) {
		return atomicStructuralGuard(m.Resolved, ctx, v)
	}
	var others []*codenode.Node
	for _, other := range layout.AtomicMembers {
		if other.WireIndex != m.WireIndex && other.Arm.kinds&m.Arm.kinds != 0 {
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

// shareWire: candidates i and j may write the same JSON.
func (mp FlatMergedProp) shareWire(i, j int) bool {
	return mp.Candidates[i].Arm.kinds&mp.Candidates[j].Arm.kinds != 0 && (i == j || !mp.NeedsDiscriminator)
}

func (mp FlatMergedProp) candidateOf(member int) int {
	return slices.IndexFunc(mp.Candidates, func(cand FlatPropCandidate) bool { return slices.Contains(cand.Members, member) })
}
