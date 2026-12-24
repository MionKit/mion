package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_flat.go holds the three KindUnion emits of the JSON-serialiser family; the layout they iterate is
// built by buildFlatLayout (union_flat_layout.go). Object/class members MERGE into one object carrying the union of
// their properties, which skips the per-object `validate` walk on encode. When two members share a JSON kind but decode
// it differently (needsDiscriminator), every member is written `[memberIndex, value]`, the merged object
// `[-1, merged]`; otherwise all are bare. A prop's candidates follow the same rule with `[subIdx, value]`.
// Compact writes the merged object positionally.

// flatUnionEncodeError is one hoisted message shared by every union of the function.
func flatUnionEncodeError(ctx *EmitContext) *codenode.Node {
	return ctx.hoistOnce("fuEncErr", "'[mion] Can not json encode union: item does not belong to the union'")
}

// unionDecodeThrow reports the union envelope slot that matched no member.
func unionDecodeThrow(ctx *EmitContext, at *codenode.Accessor) *codenode.Node {
	return codenode.Wrap(" else {", throwInvalidAt(ctx, "union", at), "}")
}

// unionIndexThrow refuses an envelope's member index: `number` when it is not one, as scriptc's wire type reads it.
func unionIndexThrow(ctx *EmitContext, index *codenode.Accessor) *codenode.Node {
	return throwInvalid(ctx, codenode.Code("typeof ", index, " === 'number' ? 'union' : 'number'"), index)
}

// discCandidateGuard selects `cand` by the union discriminant, not by validate: the discriminant survives a round-trip,
// so the sub-index is stable even for a prop value that would re-classify once normalised.
func discCandidateGuard(discAccessor *codenode.Accessor, cand FlatPropCandidate) *codenode.Node {
	checks := codenode.List{Separator: " || "}
	for _, value := range cand.DiscValues {
		checks.Item("", discAccessor.Node(), " === "+value)
	}
	if len(cand.DiscValues) < 2 {
		return checks.Done()
	}
	return codenode.Wrap("(", checks.Done(), ")")
}

// mergedPropSurvivingGuard is true when the value matches a candidate that DataOnly did NOT strip.
// A stripped member's value still carries the key with a foreign type, so the encode drops the key otherwise (G3 / G4).
func mergedPropSurvivingGuard(mp FlatMergedProp, accessor *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	checks := codenode.List{Separator: " || "}
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		checks.Item("(", atomicStructuralGuard(cand.Resolved, ctx, accessor), ")")
	}
	if check := checks.Done(); check != nil {
		return check
	}
	return codenode.False()
}

// --- prepareForJson encode ---------------------------------------------------

// emitUnionPrepareForJsonFlat is the flat-union encode, mutating v.
func emitUnionPrepareForJsonFlat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	layout := wireUnionOf(rt, ctx, wireKeyed)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	// Broader than atomicOnlyJsonIdentity: mutate never strips, so a JSON-compatible object member passes through too.
	if layout.RoundTripsRaw {
		return RTCode{Type: CodeS}
	}

	// A class member appears in two arms (atomicEncodeDispatch), so compile each member's body once.
	prologue, arms := layout.atomicEncodeDispatch(v, ctx)
	bodyByIndex := make(map[int]RTCode, len(layout.AtomicMembers))
	for _, m := range layout.AtomicMembers {
		prepareRT := ctx.CompileChild(m.Ref, CodeS)
		if prepareRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		var body codeBuilder
		body.code(fullStopCode(prepareRT))
		if layout.NeedsDiscriminator {
			body.add(v, " = ["+strconv.Itoa(m.OriginalIndex)+", ", v, "]")
		}
		body.node(layout.classNullCheck(m, v.Node()))
		bodyByIndex[m.OriginalIndex] = body.done(CodeS)
	}
	var clauses []RTCode
	for _, arm := range arms {
		clauses = append(clauses, ifCode(arm.Guard, "{", bodyByIndex[arm.Member.OriginalIndex], "}"))
	}

	if len(layout.ObjectMembers) > 0 {
		discAccessor := layout.discAccessor(v)
		var propParts []RTCode
		for _, mp := range layout.MergedProps {
			accessor := v.Member(mp.Name, mp.IsSafeName)
			propCode, ok := emitMergedPropPrepare(mp, layout, accessor, discAccessor, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			if propCode.IsEmpty() {
				continue
			}
			// A Required prop is present once the outer object-type gate passes, so it skips the guard.
			switch {
			case mp.Required:
				propParts = append(propParts, propCode)
			case mp.EnumGuard:
				propParts = append(propParts, ifCode(propertyIsEnumerableGuard(v, mp.Name), "{", propCode, "}"))
			default:
				propParts = append(propParts, statements("if (", accessor, " !== undefined) {", propCode.Node, "}"))
			}
		}
		for _, stripped := range leakedStrippedProps(layout.ObjectMembers, layout.MergedProps, ctx) {
			propParts = append(propParts, statements("delete ", v.Member(stripped.Name, stripped.IsSafeName)))
		}
		accessorCopy := RTCode{Node: emitUnionAccessorCopy(layout, v, ctx), Type: CodeS}
		body := joinStatementCodes(append([]RTCode{accessorCopy}, propParts...)...)
		if !body.IsEmpty() {
			body = endStatementCode(body)
		}
		var object codeBuilder
		object.add("if ", objectGuard(v, nil), " {", body.Node)
		if layout.NeedsDiscriminator {
			object.add(v, " = [-1, ", v, "]")
		}
		object.text("}")
		clauses = append(clauses, object.done(CodeS))
	}

	var body codeBuilder
	body.code(prologue)
	body.code(joinedCodes(clauses, " else "))
	body.text(" else { throw new Error(")
	body.node(flatUnionEncodeError(ctx))
	body.text(") }")
	return body.done(CodeS)
}

// emitUnionAccessorCopy copies all members' accessors: one the taken arm lacks reads undefined, which props and JSON skip.
func emitUnionAccessorCopy(layout FlatLayout, v *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	var members []*reflection.RunType
	tests := codenode.List{Separator: " || "}
	seen := map[string]bool{}
	for _, member := range layout.ObjectMembers {
		for _, accessor := range hiddenAccessors(member.Resolved, ctx) {
			if !seen[accessor.Name] {
				seen[accessor.Name] = true
				members = append(members, accessor)
				tests.Item(quoteJS(accessor.Name)+" in ", v.Node(), "")
			}
		}
	}
	if len(members) == 0 {
		return nil
	}
	return codenode.Code("if (", tests.Done(), ") ", emitAccessorCopy(members, v))
}

// emitMergedPropPrepare returns empty code when no transform is required; ok is false for an unsupported candidate.
// Under mp.HasStrippedCandidate a stripped member's value is `delete`d, matching its DataOnly projection (G3 / G4).
func emitMergedPropPrepare(mp FlatMergedProp, layout FlatLayout, accessor, discAccessor *codenode.Accessor, ctx *EmitContext) (RTCode, bool) {
	base, ok := mergedPropPrepareBody(mp, accessor, discAccessor, ctx)
	if !ok {
		return RTCode{}, false
	}
	if mp.HasStrippedCandidate {
		// A foreign value may pass the surviving check: the discriminant tells its member first.
		guard := joinGuards(mergedPropDiscGuard(layout, mp, discAccessor), mergedPropSurvivingGuard(mp, accessor, ctx))
		return statements("if (", guard, ") {", base.Node, "} else { delete ", accessor, " }"), true
	}
	return base, true
}

func mergedPropPrepareBody(mp FlatMergedProp, accessor, discAccessor *codenode.Accessor, ctx *EmitContext) (RTCode, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		return jc, true
	}
	// The discriminant is stable across a round-trip, so it gates the arms instead of re-validating the prop value.
	useDisc := discAccessor != nil && mp.hasDiscDispatch()
	var arms []RTCode
	transforms := false
	for i, cand := range mp.Candidates {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		if cand.Resolved == nil {
			continue
		}
		var guard *codenode.Node
		if useDisc {
			guard = discCandidateGuard(discAccessor, cand)
		} else {
			guard = atomicStructuralGuard(cand.Resolved, ctx, accessor)
		}
		body := jc
		if mp.NeedsDiscriminator {
			body = statements(fullStopCode(body).Node, accessor, " = ["+strconv.Itoa(i)+", ", accessor, "]")
		}
		if name := mp.nullableClassCandidate(i); !body.IsEmpty() && name != "" {
			body = statements(fullStopCode(body).Node, classNullThrow(name, accessor.Node()))
		}
		transforms = transforms || !body.IsEmpty()
		// An empty arm still ships: it shadows the later candidates' guards for this candidate's value.
		arms = append(arms, ifCode(guard, "{", body, "}"))
	}
	if !transforms {
		return RTCode{Type: CodeS}, true
	}
	return joinedCodes(arms, " else "), true
}

// --- restoreFromJsonMutate decode --------------------------------------------------

// emitUnionRestoreFromJsonFlat is the decode side of the flat-union wire shape.
func emitUnionRestoreFromJsonFlat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitUnionRestoreFromJsonFlatLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionRestoreFromJsonFlatLayout is the decode body over a caller-built layout.
func emitUnionRestoreFromJsonFlatLayout(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	return unionRestoreCode(ctx, v, layout, emitMergedPropsInPlace, false)
}

// unionObjectArmCode builds a union decoder's object branch: rj in place (emitMergedPropsInPlace), rjs by rebuild
// (emitMergedPropsRebuild, or emitMergedPropsOpenRebuild with an index signature member).
type unionObjectArmCode func(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (RTCode, bool)

// emitMergedPropsInPlace skips the presence guard on Required props, matching emitUnionPrepareForJsonFlat.
func emitMergedPropsInPlace(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (RTCode, bool) {
	var propParts []RTCode
	// Dropped keys come back first: a member is told apart by its wire values, which the props below replace.
	for _, mp := range layout.MergedProps {
		guard, writes := layout.droppedKeyGuard(mp, v, ctx)
		if !writes {
			continue
		}
		accessor := v.Member(mp.Name, mp.IsSafeName)
		if guard == nil {
			propParts = append(propParts, statements(accessor, " = ", requiredAnyRead(mp.Name, v, accessor), ";"))
			continue
		}
		propParts = append(propParts, statements("if (!(", namedPropertyInTest(mp.Name, v), ") && ", guard, ") ", accessor, " = undefined;"))
	}
	for _, mp := range layout.MergedProps {
		accessor := v.Member(mp.Name, mp.IsSafeName)
		propCode, ok := mergedPropRestoreCode(mp, accessor, layout.wireDiscAccessor(v), ctx, false)
		if !ok {
			return RTCode{}, false
		}
		if propCode.IsEmpty() {
			continue
		}
		if mp.Required {
			propParts = append(propParts, propCode)
		} else {
			propParts = append(propParts, ifCode(namedPropertyPresenceTest(mp.Name, v, accessor), "{", propCode, "}"))
		}
	}
	return joinStatementCodes(propParts...), true
}

// unionRestoreCode decodes `[index, value]` pairs by index, or bare members by JSON kind, unique among them
// (needsDiscriminator). The wire is untrusted (reflection.MustValidateJson lists KindUnion for that reason): an unknown
// index throws, and a non-pair throws too, or validate would accept it through a member it never encoded as.
// A bare value no member writes is left for validate.
// rebuildRaw (rjs) rebuilds a raw merged object too, to drop undeclared keys, so a raw member sharing its JSON kind
// keeps its own clause ahead of it.
func unionRestoreCode(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout, objectArm unionObjectArmCode, rebuildRaw bool) RTCode {
	if layout.NeedsDiscriminator {
		return pairedUnionRestoreCode(ctx, v, layout, objectArm, rebuildRaw)
	}
	var bare []RTCode
	keyKinds := layout.droppedKeyKinds(ctx)
	if len(layout.ObjectMembers) > 0 && (rebuildRaw || layout.MergedArm.class != decodeRaw || keyKinds&layout.MergedArm.kinds != 0) {
		body, ok := objectArm(ctx, v, layout)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if !body.IsEmpty() {
			bare = append(bare, ifCode(layout.wireObjectGuard(v, rebuildRaw), "{", body, "}"))
		}
	}

	var shadows []RTCode
	for _, m := range layout.AtomicMembers {
		raw := m.Arm.class == decodeRaw
		if raw && !rebuildRaw && keyKinds&m.Arm.kinds == 0 {
			continue
		}
		code := ctx.CompileChild(m.Ref, CodeS)
		if code.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if raw {
			// rjs: a raw member still rebuilds inside, picked by the encoder's guard since raw members may share a JSON kind.
			// An empty one still ships beside a member of its kind, to keep the encoder's order (`unknown[]` before `{x}[]`).
			sharesObjectKind := len(layout.ObjectMembers) > 0 && m.Arm.kinds&layout.MergedArm.kinds != 0
			if !sharesObjectKind && !layout.rawAtomicKindShared(m) && restoresDroppedKey(m.Resolved, ctx) {
				// The encoder's guard refuses a member whose key JSON dropped, and the kind alone names it.
				bare = append(bare, ifCode(untypedKindsGuard(ctx, m.Arm.kinds, v), "{", fullStopCode(code), "}"))
				continue
			}
			if !code.IsEmpty() || sharesObjectKind || layout.rawAtomicKindShared(m) {
				shadows = append(shadows, ifCode(atomicStructuralGuard(m.Resolved, ctx, v), "{", fullStopCode(code), "}"))
			}
			continue
		}
		if code.IsEmpty() {
			continue
		}
		if isGuardedBy(ctx, code, jsonKindsGuard(m.Arm.kinds, v)) {
			// The member's restore already opens on its kind's guard (an array rebuild): no second copy.
			bare = append(bare, code)
		} else {
			bare = append(bare, ifCode(untypedKindsGuard(ctx, m.Arm.kinds, v), "{", fullStopCode(code), "}"))
		}
	}
	return joinedCodes(append(shadows, bare...), " else ")
}

// pairedUnionRestoreCode unwraps `v` in place and restores the member its index names.
// `dec` is named after every member compiled, as each arm's prefix reads it.
func pairedUnionRestoreCode(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout, objectArm unionObjectArmCode, rebuildRaw bool) RTCode {
	type pairedArm struct {
		index int
		body  RTCode
	}
	var arms []pairedArm
	inner := v.Unwrapped()
	if len(layout.ObjectMembers) > 0 {
		body, ok := objectArm(ctx, inner, layout)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		// Leave wrong-shaped payloads untouched for validation.
		if !body.IsEmpty() {
			body = ifCode(layout.wireObjectGuard(inner, rebuildRaw), "{", body, "}")
		}
		arms = append(arms, pairedArm{index: -1, body: body})
	}
	for _, m := range layout.AtomicMembers {
		ctx.SetChildAccessor(inner)
		restoreRT := ctx.CompileChild(m.Ref, CodeS)
		ctx.SetChildAccessor(nil)
		if restoreRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, pairedArm{index: m.OriginalIndex, body: fullStopCode(restoreRT)})
	}
	dec := ctx.element("dec", v.At(0))
	clauses := make([]RTCode, 0, len(arms))
	for _, arm := range arms {
		if arm.index < 0 {
			clauses = append(clauses, statements("if (-1 === ", dec, ") {", arm.body.Node, "}"))
			continue
		}
		clauses = append(clauses, statements("if (", dec, " === "+strconv.Itoa(arm.index)+") {", arm.body.Node, "}"))
	}
	return statements("if (Array.isArray(", v, ") && ", v, ".length === 2) {const ", dec, " = ", v.At(0), "; ", v, " = ", v.At(1), ";",
		joinedCodes(clauses, " else ").Node,
		" else {", unionIndexThrow(ctx, dec), "}}", unionDecodeThrow(ctx, v))
}

// wireObjectGuard tests that v is the merged object as the wire holds it.
func (layout FlatLayout) wireObjectGuard(v *codenode.Accessor, rebuildRaw bool) *codenode.Node {
	switch {
	case layout.PositionalMerged:
		return isArray(v)
	case rebuildRaw:
		return restoreObjectGuard(v)
	}
	return unknownKeysObjectGuard(v)
}

// wireDiscAccessor reads the discriminant off the wire object, a slot of the positional array in compact.
func (layout FlatLayout) wireDiscAccessor(v *codenode.Accessor) *codenode.Accessor {
	if !layout.HasDiscriminant || !layout.PositionalMerged {
		return layout.discAccessor(v)
	}
	for i, mp := range layout.MergedProps {
		if mp.Name == layout.DiscName {
			return v.At(i)
		}
	}
	return nil
}

// mergedPropRestoreCode mirrors emitMergedPropPrepare: `[subIdx, value]` candidates by index, bare ones by the
// discriminant, else by JSON kind, which only raw candidates share (needsDiscriminator).
// rebuildRaw (rjs) rebuilds a raw candidate too, to drop undeclared keys.
func mergedPropRestoreCode(mp FlatMergedProp, accessor, discAccessor *codenode.Accessor, ctx *EmitContext, rebuildRaw bool) (RTCode, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		return jc, true
	}
	if mp.NeedsDiscriminator {
		var sub *codenode.Accessor
		inner := accessor.Unwrapped()
		var tagged []RTCode
		for i, cand := range mp.Candidates {
			ctx.SetChildAccessor(inner)
			jc := ctx.CompileChild(cand.ChildRef, CodeS)
			ctx.SetChildAccessor(nil)
			if jc.Type == CodeNS {
				return RTCode{}, false
			}
			if sub == nil {
				sub = ctx.element("sub", accessor.At(0))
			}
			tagged = append(tagged, statements("if (", sub, " === "+strconv.Itoa(i)+") {", fullStopCode(jc).Node, "}"))
		}
		first := accessor.At(0)
		return statements("if (Array.isArray(", accessor, ") && ", accessor, ".length === 2 && typeof ", first, " === 'number') {const ", sub, " = ",
			first, "; ", accessor, " = ", accessor.At(1), ";", joinedCodes(tagged, " else ").Node,
			unionDecodeThrow(ctx, sub), "}", unionDecodeThrow(ctx, accessor)), true
	}
	useDisc := discAccessor != nil && mp.hasDiscDispatch()
	var keyKinds jsonKinds
	for _, cand := range mp.Candidates {
		if restoresDroppedKey(cand.Resolved, ctx) {
			keyKinds |= cand.Arm.kinds
		}
	}
	var bare []RTCode
	for i, cand := range mp.Candidates {
		if cand.Arm.class == decodeRaw && !rebuildRaw && keyKinds&cand.Arm.kinds == 0 {
			continue
		}
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		body := fullStopCode(jc)
		switch {
		case cand.Resolved == nil:
		case !useDisc && cand.Arm.class == decodeRaw && mp.rawKindShared(i):
			// Two raw candidates share a JSON kind: validate in the encoder's order, an empty body included
			// (`object` must win before `{x: string}` drops its extra keys); none passing keeps the value.
			bare = append(bare, ifCode(atomicStructuralGuard(cand.Resolved, ctx, accessor), "{", body, "}"))
		case body.IsEmpty():
		case useDisc:
			bare = append(bare, ifCode(discCandidateGuard(discAccessor, cand), "{", body, "}"))
		default:
			bare = append(bare, ifCode(jsonKindsGuard(cand.Arm.kinds, accessor), "{", body, "}"))
		}
	}
	return joinedCodes(bare, " else "), true
}

// restoresDroppedKey: the restore of rt, whose JSON is its value, writes back a required any key somewhere under it.
func restoresDroppedKey(rt *reflection.RunType, ctx *EmitContext) bool {
	return rt != nil && isJsonCompatible(rt, ctx) && !jsonNoopTopLevel(rt, ctx, noopModeRestore)
}

// droppedKeyKinds is the JSON kinds of the raw arms holding a member that restoresDroppedKey.
func (layout FlatLayout) droppedKeyKinds(ctx *EmitContext) (kinds jsonKinds) {
	for _, m := range layout.AtomicMembers {
		if restoresDroppedKey(m.Resolved, ctx) {
			kinds |= m.Arm.kinds
		}
	}
	for _, m := range layout.ObjectMembers {
		if restoresDroppedKey(m.Resolved, ctx) {
			kinds |= layout.MergedArm.kinds
		}
	}
	return kinds
}

// droppedKeyGuard says whether the restore writes mp's dropped key back as undefined, and the test that the wire
// object v is a member requiring it, nil when all do. A pair or a positional slot is never dropped.
func (layout FlatLayout) droppedKeyGuard(mp FlatMergedProp, v *codenode.Accessor, ctx *EmitContext) (guard *codenode.Node, writes bool) {
	if len(mp.RequiredAnyIn) == 0 || mp.NeedsDiscriminator || layout.PositionalMerged {
		return nil, false
	}
	if mp.Required {
		return nil, true
	}
	if layout.HasDiscriminant {
		var requiring FlatPropCandidate
		for _, member := range mp.RequiredAnyIn {
			requiring.DiscValues = append(requiring.DiscValues, layout.DiscValues[member])
		}
		return discCandidateGuard(layout.discAccessor(v), requiring), true
	}
	// No tag: the JSON kinds of the other required keys name the member; a wire that also fits one without the key
	// is left alone.
	var others []map[string]jsonKinds
	for member := range layout.ObjectMembers {
		if !slices.Contains(mp.RequiredAnyIn, member) {
			others = append(others, layout.requiredKeyKinds(member, ctx))
		}
	}
	requiring, anyFits := codenode.List{Separator: " || "}, false
	for _, member := range mp.RequiredAnyIn {
		own := layout.requiredKeyKinds(member, ctx)
		if !slices.ContainsFunc(others, func(other map[string]jsonKinds) bool { return fitsWheneverKindsFit(other, own) }) {
			requiring.Item("", layout.keyKindsGuard(own, v), "")
			anyFits = anyFits || len(own) == 0
			writes = true
		}
	}
	if !writes {
		return nil, false
	}
	checks := codenode.List{Separator: " && "}
	if !anyFits {
		checks.Item("(", requiring.Done(), ")")
	}
	for _, other := range others {
		checks.Item("!(", layout.keyKindsGuard(other, v), ")")
	}
	return checks.Done(), true
}

// requiredKeyKinds maps an object member's required keys JSON never drops to the JSON kinds they hold.
func (layout FlatLayout) requiredKeyKinds(member int, ctx *EmitContext) map[string]jsonKinds {
	kinds := map[string]jsonKinds{}
	for _, prop := range wireObjectOf(layout.ObjectMembers[member].Resolved, ctx, wireKeyed).Members {
		if prop.Role == roleProp && !prop.Member.Optional && !keyMayBeMissing(prop.Member.Child, ctx) {
			kinds[prop.Member.Name] = jsonKindsVisitor(prop.Member.Child, ctx, ctx.wireForm())
		}
	}
	for _, mp := range layout.MergedProps {
		if mp.NeedsDiscriminator {
			delete(kinds, mp.Name)
		}
	}
	return kinds
}

// fitsWheneverKindsFit: every wire that fits own fits other too.
func fitsWheneverKindsFit(other, own map[string]jsonKinds) bool {
	for name, kinds := range other {
		if ownKinds, ok := own[name]; !ok || ownKinds&^kinds != 0 {
			return false
		}
	}
	return true
}

// keyKindsGuard tests the wire object v against requiredKeyKinds, in merged prop order.
func (layout FlatLayout) keyKindsGuard(kinds map[string]jsonKinds, v *codenode.Accessor) *codenode.Node {
	checks := codenode.List{Separator: " && "}
	for _, mp := range layout.MergedProps {
		if keyKinds, ok := kinds[mp.Name]; ok {
			checks.Item("", jsonKindsGuard(keyKinds, v.Member(mp.Name, mp.IsSafeName)), "")
		}
	}
	return checks.Done()
}

// rawAtomicKindShared: atomic member m reads back raw and another raw atomic member writes one of its JSON kinds.
func (layout FlatLayout) rawAtomicKindShared(m FlatAtomic) bool {
	for _, other := range layout.AtomicMembers {
		if other.OriginalIndex != m.OriginalIndex && other.Arm.class == decodeRaw && other.Arm.kinds&m.Arm.kinds != 0 {
			return true
		}
	}
	return false
}

// rawKindShared: candidate i reads back raw and another raw candidate writes one of its JSON kinds.
func (mp FlatMergedProp) rawKindShared(i int) bool {
	for j, other := range mp.Candidates {
		if j != i && other.Arm.class == decodeRaw && other.Arm.kinds&mp.Candidates[i].Arm.kinds != 0 {
			return true
		}
	}
	return false
}
