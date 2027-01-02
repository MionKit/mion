package typefunctions

import (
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
	return codenode.Wrap("else{", throwInvalidAt(ctx, "union", at), "}")
}

// unionIndexThrow refuses an envelope's member index: `number` when it is not one, as scriptc's wire type reads it.
func unionIndexThrow(ctx *EmitContext, index *codenode.Accessor) *codenode.Node {
	return throwInvalid(ctx, codenode.Code("typeof ", index, "==='number'?'union':'number'"), index)
}

// discCandidateGuard tests the discriminant: validate could pick another sub-index once a prop value is normalised.
func discCandidateGuard(discAccessor *codenode.Accessor, values []string) *codenode.Node {
	checks := codenode.List{Separator: "||"}
	for _, value := range values {
		checks.Item("", discAccessor.Node(), "==="+value)
	}
	if len(values) < 2 {
		return checks.Done()
	}
	return codenode.Group(checks.Done())
}

// mergedPropSurvivingGuard is true when the value matches a candidate that DataOnly did NOT strip.
// A stripped member's value still carries the key with a foreign type, so the encode drops the key otherwise (G3 / G4).
func mergedPropSurvivingGuard(mp FlatMergedProp, accessor *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	checks := codenode.List{Separator: "||"}
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		checks.Add(codenode.Group(atomicStructuralGuard(cand.Resolved, ctx, accessor)))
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
			body.add(v, "=["+strconv.Itoa(m.WireIndex)+",", v, "]")
		}
		body.node(layout.classNullCheck(m, v.Node()))
		bodyByIndex[m.WireIndex] = body.done(CodeS)
	}
	var clauses []RTCode
	for _, arm := range arms {
		clauses = append(clauses, ifCode(arm.Guard, "{", bodyByIndex[arm.Member.WireIndex], "}"))
	}

	if len(layout.ObjectMembers) > 0 {
		discAccessor := layout.discAccessor(v)
		// Tested before any prop is rewritten.
		var memberTests codeBuilder
		tested := map[string]*codenode.Node{}
		testedFirst := func(name, key string, test *codenode.Node) *codenode.Node {
			if _, known := tested[key]; !known && test != nil {
				local := ctx.NextLocalVar(name)
				memberTests.add("const "+local+"=", test.Ungrouped(), ";")
				tested[key] = codenode.Atom(local)
			}
			return tested[key]
		}
		fits := func(member int) *codenode.Node {
			return testedFirst("fit", strconv.Itoa(member), layout.valueTest(v, ctx)(member))
		}
		loses := func(one, other int) *codenode.Node {
			return testedFirst("loses", strconv.Itoa(one)+":"+strconv.Itoa(other), layout.losesTest(v, ctx)(one, other))
		}
		var propParts []RTCode
		for _, mp := range layout.MergedProps {
			accessor := v.Member(mp.Name, mp.IsSafeName)
			propCode, ok := emitMergedPropPrepare(mp, layout, accessor, discAccessor, fits, loses, ctx)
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
			case mp.EnumGuard && isInheritedPropertyName(mp.Name):
				propParts = append(propParts, ifCode(ownValueTest(mp.Name, v, accessor), "{", propCode, "}"))
			case mp.EnumGuard:
				propParts = append(propParts, ifCode(propertyIsEnumerableGuard(v, mp.Name), "{", propCode, "}"))
			default:
				propParts = append(propParts, statements("if(", accessor, "!==undefined){", propCode.Node, "}"))
			}
		}
		for _, stripped := range leakedStrippedProps(layout.ObjectMembers, layout.MergedProps, ctx) {
			propParts = append(propParts, statements("delete ", v.Member(stripped.Name, stripped.IsSafeName)))
		}
		accessorCopy := RTCode{Node: emitUnionAccessorCopy(layout, v, ctx), Type: CodeS}
		body := joinStatementCodes(append([]RTCode{accessorCopy, memberTests.done(CodeS)}, propParts...)...)
		var object codeBuilder
		object.add("if", objectGuard(v, nil), "{", fullStopCode(body).Node)
		if layout.NeedsDiscriminator {
			object.add(v, "=[-1,", v, "]")
		}
		object.text("}")
		clauses = append(clauses, object.done(CodeS))
	}

	var body codeBuilder
	body.code(prologue)
	body.code(joinedCodes(clauses, "else "))
	body.text("else{throw new Error(")
	body.node(flatUnionEncodeError(ctx))
	body.text(")}")
	return body.done(CodeS)
}

// emitUnionAccessorCopy copies all members' accessors: one the taken arm lacks reads undefined, which props and JSON skip.
func emitUnionAccessorCopy(layout FlatLayout, v *codenode.Accessor, ctx *EmitContext) *codenode.Node {
	var members []*reflection.RunType
	tests := codenode.List{Separator: "||"}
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
	return codenode.Code("if(", tests.Done(), ")", emitAccessorCopy(members, v))
}

// emitMergedPropPrepare returns empty code when no transform is required; ok is false for an unsupported candidate.
// Under mp.HasStrippedCandidate a stripped member's value is `delete`d, matching its DataOnly projection (G3 / G4).
func emitMergedPropPrepare(mp FlatMergedProp, layout FlatLayout, accessor, discAccessor *codenode.Accessor, fits memberTest, loses pairTest, ctx *EmitContext) (RTCode, bool) {
	base, ok := mergedPropPrepareBody(mp, accessor, discAccessor, fits, loses, ctx)
	if !ok {
		return RTCode{}, false
	}
	if mp.HasStrippedCandidate {
		// A foreign value may pass the surviving check: the discriminant tells its member first.
		guard := joinGuards(mergedPropDiscGuard(layout, mp, discAccessor), mergedPropSurvivingGuard(mp, accessor, ctx))
		return statements("if(", guard.Ungrouped(), "){", base.Node, "}else{delete ", accessor, "}"), true
	}
	return base, true
}

func mergedPropPrepareBody(mp FlatMergedProp, accessor, discAccessor *codenode.Accessor, fits memberTest, loses pairTest, ctx *EmitContext) (RTCode, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		return jc, true
	}
	bodies := make([]RTCode, len(mp.Candidates))
	transforms := false
	for i, cand := range mp.Candidates {
		ctx.SetChildAccessor(accessor)
		body := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		if body.Type == CodeNS {
			return RTCode{}, false
		}
		if cand.Resolved == nil {
			continue
		}
		if mp.NeedsDiscriminator {
			body = statements(fullStopCode(body).Node, accessor, "=["+strconv.Itoa(cand.WireIndex)+",", accessor, "]")
		}
		if name := mp.nullableClassCandidate(i); !body.IsEmpty() && name != "" {
			body = statements(fullStopCode(body).Node, classNullThrow(name, accessor.Node()))
		}
		transforms = transforms || !body.IsEmpty()
		bodies[i] = body
	}
	if !transforms {
		return RTCode{Type: CodeS}, true
	}
	// The discriminant is stable across a round-trip, so it gates the arms instead of re-validating the prop value.
	useDisc := discAccessor != nil && mp.hasDiscDispatch()
	var arms []RTCode
	for i, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		var guard *codenode.Node
		if useDisc {
			guard = discCandidateGuard(discAccessor, cand.DiscValues)
		} else {
			guard = mp.pickGuard(i, atomicStructuralGuard(cand.Resolved, ctx, accessor), fits, loses, ctx)
		}
		// An empty arm still ships: it shadows the later candidates' guards for this candidate's value.
		arms = append(arms, ifCode(guard, "{", bodies[i], "}"))
	}
	return joinedCodes(arms, "else "), true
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
	var tests, propParts []RTCode
	testsFirst := layout.testsBeforeWrites()
	// Dropped keys come back first: a member is told apart by its wire values, which the props below replace.
	for _, mp := range layout.MergedProps {
		guard, writes := layout.droppedKeyGuard(mp, v, ctx)
		if !writes {
			continue
		}
		accessor := v.Member(mp.Name, mp.IsSafeName)
		if guard == nil {
			propParts = append(propParts, statements(accessor, "=", ownRead(mp.Name, v, accessor).Ungrouped(), ";"))
			continue
		}
		test := codenode.Code(codenode.Not(namedPropertyInTest(mp.Name, v)), "&&", guard)
		if testsFirst {
			name := ctx.NextLocalVar("d")
			tests = append(tests, statements("const "+name+"=", test, ";"))
			test = codenode.Atom(name)
		}
		propParts = append(propParts, statements("if(", test, ")", accessor, "=undefined;"))
	}
	propParts = append(tests, propParts...)
	for _, mp := range layout.MergedProps {
		accessor := v.Member(mp.Name, mp.IsSafeName)
		propCode, ok := mergedPropRestoreCode(mp, accessor, v, layout, ctx, false)
		if !ok {
			return RTCode{}, false
		}
		if propCode.IsEmpty() {
			continue
		}
		switch {
		case mp.Required:
			propParts = append(propParts, propCode)
		case len(mp.RestoresKeyIn) > 0:
			propParts = append(propParts, ifCode(ownValueTest(mp.Name, v, accessor), "{", propCode, "}"))
		default:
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
	hasObjectArm := len(layout.ObjectMembers) > 0 && (rebuildRaw || layout.MergedArm.class != decodeRaw || layout.mergedDropsKey(ctx))
	if hasObjectArm {
		body, ok := objectArm(ctx, v, layout)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if !body.IsEmpty() {
			bare = append(bare, ifCode(layout.wireObjectGuard(ctx, v, rebuildRaw), "{", body, "}"))
		}
	}

	var shadows []RTCode
	for at, m := range layout.AtomicMembers {
		raw := m.Arm.class == decodeRaw
		sharesObjectKind := len(layout.ObjectMembers) > 0 && m.Arm.kinds&layout.MergedArm.kinds != 0
		dropsKey := raw && restoresDroppedKey(m.Resolved, ctx)
		if raw && !rebuildRaw && !dropsKey && !(hasObjectArm && sharesObjectKind) {
			continue
		}
		// The encoder's guard refuses a member whose key JSON dropped, so its kind picks it.
		// Any other raw member sits under that guard, which proves nothing.
		byKind := !raw || dropsKey && !sharesObjectKind && !layout.rawAtomicKindShared(m)
		end := func() {}
		if byKind {
			end = ctx.proving(proven{at: v, kinds: m.Arm.kinds})
		}
		code := ctx.CompileChild(m.Ref, CodeS)
		end()
		if code.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !byKind {
			// rjs: a raw member still rebuilds inside, picked by the encoder's guard since raw members may share a JSON kind.
			// An empty one still ships beside a member of its kind, to keep the encoder's order (`unknown[]` before `{x}[]`).
			if !code.IsEmpty() || sharesObjectKind || layout.rawAtomicKindShared(m) {
				guard := layout.rawArmGuard(m, ctx, v)
				if rebuildRaw {
					guard = keepsKeysFirst(guard, m.Resolved, layout.laterStructural(at), ctx, v)
				}
				shadows = append(shadows, ifCode(guard, "{", fullStopCode(code), "}"))
			}
			continue
		}
		if code.IsEmpty() {
			continue
		}
		bare = append(bare, ifCode(untypedKindsGuard(ctx, m.Arm.kinds, v), "{", fullStopCode(code), "}"))
	}
	return joinedCodes(append(shadows, bare...), "else ")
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
			body = ifCode(layout.wireObjectGuard(ctx, inner, rebuildRaw), "{", body, "}")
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
		arms = append(arms, pairedArm{index: m.WireIndex, body: fullStopCode(restoreRT)})
	}
	dec := ctx.element("dec", v.At(0))
	clauses := make([]RTCode, 0, len(arms))
	for _, arm := range arms {
		if arm.index < 0 {
			clauses = append(clauses, statements("if(-1===", dec, "){", arm.body.Node, "}"))
			continue
		}
		clauses = append(clauses, statements("if(", dec, "==="+strconv.Itoa(arm.index)+"){", arm.body.Node, "}"))
	}
	return statements("if(Array.isArray(", v, ")&&", v, ".length===2){const ", dec, "=", v.At(0), ";", v, "=", v.At(1), ";",
		joinedCodes(clauses, "else ").Node,
		"else{", unionIndexThrow(ctx, dec), "}}", unionDecodeThrow(ctx, v))
}

// wireObjectGuard tests that v is the merged object as the wire holds it.
func (layout FlatLayout) wireObjectGuard(ctx *EmitContext, v *codenode.Accessor, rebuildRaw bool) *codenode.Node {
	switch {
	case layout.PositionalMerged:
		return isArray(v)
	case rebuildRaw:
		return restoreObjectGuard(ctx, v)
	}
	return unknownKeysObjectGuard(v)
}

// wireDiscAccessor reads the discriminant off the wire object, a slot of the positional array in compact.
func (layout FlatLayout) wireDiscAccessor(v *codenode.Accessor) *codenode.Accessor {
	if !layout.HasDiscriminant || !layout.PositionalMerged {
		return layout.discAccessor(v)
	}
	for _, mp := range layout.MergedProps {
		if mp.Name == layout.DiscName {
			return v.At(mp.Place)
		}
	}
	return nil
}

// mergedPropRestoreCode mirrors emitMergedPropPrepare: `[subIdx, value]` candidates by index, bare ones by the
// discriminant, else by JSON kind, which only raw candidates share (needsDiscriminator).
// rebuildRaw (rjs) rebuilds a raw candidate too, to drop undeclared keys.
func mergedPropRestoreCode(mp FlatMergedProp, accessor, v *codenode.Accessor, layout FlatLayout, ctx *EmitContext, rebuildRaw bool) (RTCode, bool) {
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
		for _, cand := range mp.Candidates {
			ctx.SetChildAccessor(inner)
			jc := ctx.CompileChild(cand.ChildRef, CodeS)
			ctx.SetChildAccessor(nil)
			if jc.Type == CodeNS {
				return RTCode{}, false
			}
			if sub == nil {
				sub = ctx.element("sub", accessor.At(0))
			}
			tagged = append(tagged, statements("if(", sub, "==="+strconv.Itoa(cand.WireIndex)+"){", fullStopCode(jc).Node, "}"))
		}
		first := accessor.At(0)
		return statements("if(Array.isArray(", accessor, ")&&", accessor, ".length===2&&typeof ", first, "==='number'){const ", sub, "=",
			first, ";", accessor, "=", accessor.At(1), ";", joinedCodes(tagged, "else ").Node,
			unionDecodeThrow(ctx, sub), "}", unionDecodeThrow(ctx, accessor)), true
	}
	discAccessor := layout.wireDiscAccessor(v)
	useDisc := discAccessor != nil && mp.hasDiscDispatch()
	var bare []RTCode
	for i, cand := range mp.Candidates {
		if cand.Arm.class == decodeRaw && !rebuildRaw && !restoresDroppedKey(cand.Resolved, ctx) {
			continue
		}
		sharesRawKind := cand.Arm.class == decodeRaw && mp.rawKindShared(i)
		end := func() {}
		if !useDisc && !sharesRawKind {
			end = ctx.proving(proven{at: accessor, kinds: cand.Arm.kinds})
		}
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor(nil)
		end()
		if jc.Type == CodeNS {
			return RTCode{}, false
		}
		body := fullStopCode(jc)
		switch {
		case cand.Resolved == nil:
		case !useDisc && sharesRawKind:
			// Two raw candidates share a JSON kind: validate in the encoder's order, an empty body included
			// (`object` must win before `{x: string}` drops its extra keys); none passing keeps the value.
			guard := mp.rawArmGuard(i, ctx, accessor)
			if rebuildRaw {
				guard = mp.pickGuard(i, guard, func(member int) *codenode.Node { return layout.memberFits(member, true, v, ctx) }, nil, ctx)
				guard = keepsKeysFirst(guard, cand.Resolved, mp.candidateTypes()[i+1:], ctx, accessor)
			}
			bare = append(bare, ifCode(guard, "{", body, "}"))
		case body.IsEmpty():
		case useDisc:
			bare = append(bare, ifCode(discCandidateGuard(discAccessor, cand.DiscValues), "{", body, "}"))
		default:
			bare = append(bare, ifCode(untypedKindsGuard(ctx, cand.Arm.kinds, accessor), "{", body, "}"))
		}
	}
	return joinedCodes(bare, "else "), true
}

// rawAtomicKindShared: atomic member m reads back raw and another raw atomic member writes one of its JSON kinds.
func (layout FlatLayout) rawAtomicKindShared(m FlatAtomic) bool {
	for _, other := range layout.AtomicMembers {
		if other.WireIndex != m.WireIndex && other.Arm.class == decodeRaw && other.Arm.kinds&m.Arm.kinds != 0 {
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
