package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_flat.go holds the three KindUnion emits of the JSON-serialiser family; the layout they iterate is
// built by buildFlatLayout (union_flat_layout.go). Object/class members MERGE into one object carrying the union of
// their properties, which skips the per-object `validate` walk on encode. When two members share a JSON kind but decode
// it differently (needsDiscriminator), every member is written `[memberIndex, value]`, the merged object
// `[-1, merged]`; otherwise all are bare. A prop's candidates follow the same rule with `[subIdx, value]`.
// Compact writes the merged object positionally.

// flatUnionEncodeErrorVar registers the canonical encode-error context item once per emit pass, shared
// across all three emit families so the renderer collapses to a single declaration.
func flatUnionEncodeErrorVar(ctx *EmitContext) string {
	name := "fuEncErr"
	if !ctx.HasContextItem(name) {
		ctx.SetContextItem(name, "const "+name+" = '[mion] Can not json encode union: item does not belong to the union'")
	}
	return name
}

// unionDecodeThrow is the cold-branch parse error of a union envelope: the slot that matched no member and its kind.
func unionDecodeThrow(accessor string) string {
	return " else {" + throwInvalidAt("union", accessor) + "}"
}

// unionIndexThrow refuses an envelope's member index: `number` when it is not one, as scriptc's wire type reads it.
func unionIndexThrow(accessor string) string {
	return "throw utl.invalid(typeof " + accessor + " === 'number' ? 'union' : 'number'," + pathPlaceholder(accessor) + ",utl.kindOf(" + accessor + "));"
}

// discCandidateGuard returns the JS boolean that selects `cand` by the union discriminant value.
// It replaces the per-value `validate` check when the layout has a usable discriminant (mp.hasDiscDispatch):
// the discriminant survives a round-trip, so the sub-index is byte-stable even for a value whose prop
// normalises to a shape that would re-classify under the validate path.
func discCandidateGuard(discAccessor string, cand FlatPropCandidate) string {
	if len(cand.DiscValues) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cand.DiscValues))
	for _, value := range cand.DiscValues {
		parts = append(parts, discAccessor+" === "+value)
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " || ") + ")"
}

// mergedPropSurvivingGuard returns a JS boolean true iff `accessor`'s value matches one of the merged
// prop's SURVIVING candidates, i.e. belongs to a member where this prop was NOT DataOnly-stripped.
// Used only when mp.HasStrippedCandidate: a value from a stripped member still carries the key with a
// foreign type, so the encode applies the surviving codec only under this guard and DROPS the key
// otherwise (G3 / G4).
func mergedPropSurvivingGuard(mp FlatMergedProp, accessor string, ctx *EmitContext) string {
	var checks []string
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		validateExpr := unionMemberValidateCheck(cand.Resolved, ctx, accessor)
		guard := validateExpr
		if isObjectLikeKind(cand.Resolved.Kind) {
			guard = objectGuard(accessor, validateExpr)
		}
		checks = append(checks, "("+guard+")")
	}
	if len(checks) == 0 {
		return "false"
	}
	return strings.Join(checks, " || ")
}

// --- prepareForJson encode ---------------------------------------------------

// emitUnionPrepareForJsonFlat is the flat-union encode, mutating v; every member is wrapped `[index, v]` when the
// union needs the discriminator.
func emitUnionPrepareForJsonFlat(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	layout := wireUnionOf(rt, ctx, wireKeyed)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	// Round-trips raw: no transform to apply, no pair, identity. Broader than atomicOnlyJsonIdentity,
	// since mutate never strips, so a JSON-compatible object member also passes through untouched.
	if layout.RoundTripsRaw {
		return RTCode{Code: "", Type: CodeS}
	}

	var clauses []string

	// A class member's arm appears twice (identity + structural) selecting the same OriginalIndex, so
	// compile each member's body exactly once (atomicEncodeDispatch).
	prologue, arms := layout.atomicEncodeDispatch(v, ctx)
	bodyByIndex := make(map[int]string, len(layout.AtomicMembers))
	for _, m := range layout.AtomicMembers {
		prepareRT := ctx.CompileChild(m.Ref, CodeS)
		if prepareRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		body := strings.TrimSpace(prepareRT.Code)
		if body != "" && !strings.HasSuffix(body, ";") && !strings.HasSuffix(body, "}") {
			body += ";"
		}
		if layout.NeedsDiscriminator {
			body += v + " = [" + strconv.Itoa(m.OriginalIndex) + ", " + v + "]"
		}
		bodyByIndex[m.OriginalIndex] = body + layout.classNullCheck(m, v)
	}
	for _, arm := range arms {
		clause := "if (" + arm.Guard + ") {" + bodyByIndex[arm.Member.OriginalIndex] + "}"
		if len(clauses) > 0 {
			clause = " else " + clause
		}
		clauses = append(clauses, clause)
	}

	if len(layout.ObjectMembers) > 0 {
		discAccessor := layout.discAccessor(v)
		var propParts []string
		for _, mp := range layout.MergedProps {
			accessor := propertyAccessor(v, mp.Name, mp.IsSafeName)
			propCode, ok := emitMergedPropPrepare(mp, layout, accessor, discAccessor, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			if propCode == "" {
				continue
			}
			// A Required prop is present once the outer object-type gate passes, so it skips the guard.
			switch {
			case mp.Required:
				propParts = append(propParts, propCode)
			case mp.EnumGuard:
				propParts = append(propParts, "if ("+propertyIsEnumerableGuard(v, mp.Name)+") {"+propCode+"}")
			default:
				propParts = append(propParts, "if ("+accessor+" !== undefined) {"+propCode+"}")
			}
		}
		for _, stripped := range leakedStrippedProps(layout.ObjectMembers, layout.MergedProps, ctx) {
			propParts = append(propParts, "delete "+propertyAccessor(v, stripped.Name, stripped.IsSafeName))
		}
		body := joinSemicolons(append([]string{emitUnionAccessorCopy(layout, v, ctx)}, propParts...)...)
		if body != "" {
			body = endStatement(body)
		}
		if layout.NeedsDiscriminator {
			body += v + " = [-1, " + v + "]"
		}
		clause := "if (typeof " + v + " === 'object' && " + v + " !== null) {" + body + "}"
		if len(clauses) > 0 {
			clause = " else " + clause
		}
		clauses = append(clauses, clause)
	}

	errVar := flatUnionEncodeErrorVar(ctx)
	clauses = append(clauses, " else { throw new Error("+errVar+") }")
	return RTCode{Code: prologue + strings.Join(clauses, ""), Type: CodeS}
}

// emitUnionAccessorCopy copies all members' accessors: one the taken arm lacks reads undefined, which props and JSON skip.
func emitUnionAccessorCopy(layout FlatLayout, v string, ctx *EmitContext) string {
	var members []*reflection.RunType
	var tests []string
	seen := map[string]bool{}
	for _, member := range layout.ObjectMembers {
		for _, accessor := range hiddenAccessors(member.Resolved, ctx) {
			if !seen[accessor.Name] {
				seen[accessor.Name] = true
				members = append(members, accessor)
				tests = append(tests, quoteJS(accessor.Name)+" in "+v)
			}
		}
	}
	if len(members) == 0 {
		return ""
	}
	return "if (" + strings.Join(tests, " || ") + ") " + emitAccessorCopy(members, v)
}

// emitMergedPropPrepare returns the inline JS body that transforms one merged property's value, or
// ("", true) when no transform is required.
// Multi-candidate props run the matching candidate's transform, every candidate wrapped `[subIdx, value]` when the
// prop needs the discriminator.
// Under mp.HasStrippedCandidate the surviving codec runs only for a matching value; a value from a
// stripped member is `delete`d instead, matching its DataOnly projection (G3 / G4).
func emitMergedPropPrepare(mp FlatMergedProp, layout FlatLayout, accessor, discAccessor string, ctx *EmitContext) (string, bool) {
	base, ok := mergedPropPrepareBody(mp, accessor, discAccessor, ctx)
	if !ok {
		return "", false
	}
	if mp.HasStrippedCandidate {
		// A foreign value may pass the surviving check: the discriminant tells its member first.
		guard := joinGuards(mergedPropDiscGuard(layout, mp, discAccessor), mergedPropSurvivingGuard(mp, accessor, ctx))
		return "if (" + guard + ") {" + base + "} else { delete " + accessor + " }", true
	}
	return base, true
}

func mergedPropPrepareBody(mp FlatMergedProp, accessor, discAccessor string, ctx *EmitContext) (string, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		return strings.TrimSpace(jc.Code), true
	}
	// With a usable discriminant, gate each arm by the discriminant value, stable across a round-trip,
	// instead of re-validating the prop value.
	useDisc := discAccessor != "" && mp.hasDiscDispatch()
	var arms []string
	transforms := false
	for i, cand := range mp.Candidates {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		if cand.Resolved == nil {
			continue
		}
		guard := ""
		if useDisc {
			guard = discCandidateGuard(discAccessor, cand)
		} else {
			validateExpr := unionMemberValidateCheck(cand.Resolved, ctx, accessor)
			guard = validateExpr
			if isObjectLikeKind(cand.Resolved.Kind) {
				guard = objectGuard(accessor, validateExpr)
			}
		}
		body := strings.TrimSpace(jc.Code)
		if mp.NeedsDiscriminator {
			if body != "" && !strings.HasSuffix(body, ";") && !strings.HasSuffix(body, "}") {
				body += ";"
			}
			body += accessor + " = [" + strconv.Itoa(i) + ", " + accessor + "]"
		}
		if name := mp.nullableClassCandidate(i); body != "" && name != "" {
			body = terminated(body) + classNullThrow(name, accessor)
		}
		transforms = transforms || body != ""
		// An empty arm still ships: it shadows the later candidates' guards for this candidate's value.
		arm := "if (" + guard + ") {" + body + "}"
		if len(arms) > 0 {
			arm = " else " + arm
		}
		arms = append(arms, arm)
	}
	if !transforms {
		return "", true
	}
	return strings.Join(arms, ""), true
}

// --- restoreFromJsonMutate decode --------------------------------------------------

// emitUnionRestoreFromJsonFlat is the decode side of the flat-union wire shape: identity when every member
// round-trips raw, else emitUnionRestore.
func emitUnionRestoreFromJsonFlat(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitUnionRestoreFromJsonFlatLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionRestoreFromJsonFlatLayout is the decode body over a caller-built layout.
func emitUnionRestoreFromJsonFlatLayout(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	if layout.RoundTripsRaw {
		return RTCode{Code: "", Type: CodeS}
	}
	return emitUnionRestore(ctx, v, layout, emitMergedPropsInPlace, false)
}

// unionObjectArm builds the body of a union decoder's object branch: rj
// restores each merged prop in place (emitMergedPropsInPlace), rjs rebuilds
// the object from them (emitMergedPropsRebuild).
type unionObjectArm func(ctx *EmitContext, v string, layout FlatLayout) (string, bool)

// emitMergedPropsInPlace restores each defined merged prop where it sits; Required props skip the
// `=== undefined` guard, matching the encoder in emitUnionPrepareForJsonFlat.
func emitMergedPropsInPlace(ctx *EmitContext, v string, layout FlatLayout) (string, bool) {
	var propParts []string
	for _, mp := range layout.MergedProps {
		accessor := propertyAccessor(v, mp.Name, mp.IsSafeName)
		propCode, ok := emitMergedPropRestore(mp, accessor, layout.wireDiscAccessor(v), ctx, false)
		if !ok {
			return "", false
		}
		if propCode == "" {
			continue
		}
		if mp.Required {
			propParts = append(propParts, propCode)
		} else {
			propParts = append(propParts, "if ("+namedPropertyPresenceTest(mp.Name, v, accessor)+") {"+propCode+"}")
		}
	}
	return joinStatements(propParts...), true
}

// emitUnionRestore decodes the union wire: every member's `[index, value]` pair by its index, or each bare member by
// its JSON kind, unique among the members (needsDiscriminator). The wire is untrusted, so a pair is shape-checked
// before the unwrap (reflection.MustValidateJson lists KindUnion for that reason), an unknown index throws the typed
// `[mion]` error, and a non-pair throws too: leaving it would let validate accept it through a member it never encoded
// as. A bare value no member writes is left for validate.
// rebuildRaw (rjs): a raw merged object is rebuilt too, to drop undeclared keys, so a raw member sharing its JSON
// kind keeps its own clause, by the encoder's guard, ahead of the rebuild.
func emitUnionRestore(ctx *EmitContext, v string, layout FlatLayout, objectArm unionObjectArm, rebuildRaw bool) RTCode {
	if layout.NeedsDiscriminator {
		return emitPairedUnionRestore(ctx, v, layout, objectArm, rebuildRaw)
	}
	var bare []string
	if len(layout.ObjectMembers) > 0 && (rebuildRaw || layout.MergedArm.class != decodeRaw) {
		body, ok := objectArm(ctx, v, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		guard := unknownKeysObjectGuard(v)
		if rebuildRaw {
			guard = restoreObjectGuard(v)
		}
		if layout.PositionalMerged {
			guard = "Array.isArray(" + v + ")"
		}
		if body != "" {
			bare = append(bare, "if ("+guard+") {"+body+"}")
		}
	}

	var shadows []string
	for _, m := range layout.AtomicMembers {
		raw := m.Arm.class == decodeRaw
		if raw && !rebuildRaw {
			continue
		}
		restoreRT := ctx.CompileChild(m.Ref, CodeS)
		if restoreRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		code := strings.TrimSpace(restoreRT.Code)
		if raw {
			// rjs: a raw member still rebuilds inside (dropping undeclared keys), picked by the encoder's guard since
			// raw members may share a JSON kind; with nothing to rebuild it only shadows the merged object's rebuild.
			// An empty one beside a raw member of its kind keeps the encoder's order (`unknown[]` before `{x}[]`).
			sharesObjectKind := len(layout.ObjectMembers) > 0 && m.Arm.kinds&layout.MergedArm.kinds != 0
			if code != "" || sharesObjectKind || layout.rawAtomicKindShared(m) {
				shadows = append(shadows, "if ("+atomicStructuralGuard(m.Resolved, ctx, v)+") {"+terminated(code)+"}")
			}
			continue
		}
		if code == "" {
			continue
		}
		guard := "if (" + jsonKindsGuard(m.Arm.kinds, v) + ") {"
		if strings.HasPrefix(code, guard) && closesAtEnd(code, len(guard)-1) {
			// The member's restore already opens on its kind's guard (an array rebuild): no second copy.
			bare = append(bare, code)
		} else {
			bare = append(bare, "if ("+untypedKindsGuard(ctx, m.Arm.kinds, v)+") {"+terminated(code)+"}")
		}
	}
	clauses := append(shadows, bare...)
	if len(clauses) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: strings.Join(clauses, " else "), Type: CodeS}
}

// emitPairedUnionRestore unwraps `v` in place and restores the member its index names.
func emitPairedUnionRestore(ctx *EmitContext, v string, layout FlatLayout, objectArm unionObjectArm, rebuildRaw bool) RTCode {
	var tagged []string
	if len(layout.ObjectMembers) > 0 {
		body, ok := objectArm(ctx, v, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		guard := unknownKeysObjectGuard(v)
		if rebuildRaw {
			guard = restoreObjectGuard(v)
		}
		if layout.PositionalMerged {
			guard = "Array.isArray(" + v + ")"
		}
		// Leave wrong-shaped payloads untouched for validation.
		if body != "" {
			body = "if (" + guard + ") {" + body + "}"
		}
		tagged = append(tagged, "if (-1 === %s) {"+body+"}")
	}
	for _, m := range layout.AtomicMembers {
		restoreRT := ctx.CompileChild(m.Ref, CodeS)
		if restoreRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		tagged = append(tagged, "if (%s === "+strconv.Itoa(m.OriginalIndex)+") {"+terminated(strings.TrimSpace(restoreRT.Code))+"}")
	}
	decVar := ctx.NextLocalVar("dec")
	for i, arm := range tagged {
		tagged[i] = strings.Replace(arm, "%s", decVar, 1)
	}
	pair := "if (Array.isArray(" + v + ") && " + v + ".length === 2) {" +
		"const " + decVar + " = " + v + "[0]; " + v + " = " + v + "[1];" +
		strings.Join(tagged, " else ") + " else {" + unionIndexThrow(decVar) + "}}"
	return RTCode{Code: pair + unionDecodeThrow(v+beforeUnwrap+decVar), Type: CodeS}
}

// wireDiscAccessor reads the discriminant off the wire object, a slot of the positional array in compact.
func (layout FlatLayout) wireDiscAccessor(v string) string {
	if !layout.HasDiscriminant {
		return ""
	}
	if layout.PositionalMerged {
		for i, mp := range layout.MergedProps {
			if mp.Name == layout.DiscName {
				return v + "[" + strconv.Itoa(i) + "]"
			}
		}
		return ""
	}
	return layout.discAccessor(v)
}

// emitMergedPropRestore is the decode-side mirror of emitMergedPropPrepare: `[subIdx, value]` candidates by their
// index, bare ones by the discriminant, else by their JSON kind, unique among the candidates (needsDiscriminator).
// rebuildRaw (rjs): a raw candidate is rebuilt too, to drop undeclared keys.
func emitMergedPropRestore(mp FlatMergedProp, accessor, discAccessor string, ctx *EmitContext, rebuildRaw bool) (string, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		return strings.TrimSpace(jc.Code), true
	}
	if mp.NeedsDiscriminator {
		subDecVar := ""
		var tagged []string
		for i, cand := range mp.Candidates {
			ctx.SetChildAccessor(accessor)
			jc := ctx.CompileChild(cand.ChildRef, CodeS)
			ctx.SetChildAccessor("")
			if jc.Type == CodeNS {
				return "", false
			}
			if subDecVar == "" {
				subDecVar = ctx.NextLocalVar("sub")
			}
			tagged = append(tagged, "if ("+subDecVar+" === "+strconv.Itoa(i)+") {"+terminated(strings.TrimSpace(jc.Code))+"}")
		}
		return "if (Array.isArray(" + accessor + ") && " + accessor + ".length === 2 && typeof " + accessor + "[0] === 'number') {" +
			"const " + subDecVar + " = " + accessor + "[0]; " + accessor + " = " + accessor + "[1];" +
			strings.Join(tagged, " else ") + unionDecodeThrow(subDecVar) + "}" + unionDecodeThrow(accessor), true
	}
	useDisc := discAccessor != "" && mp.hasDiscDispatch()
	var bare []string
	for i, cand := range mp.Candidates {
		if cand.Arm.class == decodeRaw && !rebuildRaw {
			continue
		}
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		body := terminated(strings.TrimSpace(jc.Code))
		switch {
		case cand.Resolved == nil:
		case !useDisc && cand.Arm.class == decodeRaw && mp.rawKindShared(i):
			// Two raw candidates share a JSON kind: pick by validate in the encoder's order, an empty body included
			// (`object` must win before `{x: string}` drops its extra keys); none passing keeps the value.
			bare = append(bare, "if ("+atomicStructuralGuard(cand.Resolved, ctx, accessor)+") {"+body+"}")
		case body == "":
		case useDisc:
			bare = append(bare, "if ("+discCandidateGuard(discAccessor, cand)+") {"+body+"}")
		default:
			bare = append(bare, "if ("+jsonKindsGuard(cand.Arm.kinds, accessor)+") {"+body+"}")
		}
	}
	return strings.Join(bare, " else "), true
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

// closesAtEnd reports that the brace opening at code[open] closes on code's last byte, skipping quoted strings.
func closesAtEnd(code string, open int) bool {
	depth := 0
	var quote byte
	for i := open; i < len(code); i++ {
		c := code[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i == len(code)-1
			}
		}
	}
	return false
}
