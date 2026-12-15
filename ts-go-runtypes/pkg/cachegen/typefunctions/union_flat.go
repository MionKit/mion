package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_flat.go holds the three KindUnion emits of the JSON-serialiser family; the layout they iterate is
// built by buildFlatLayout (union_flat_layout.go). Wire shape: each member writes its own JSON, object/class
// members MERGED into one object carrying the union of their properties, each encoded when its key is defined.
// The merge avoids the per-object `validate` walk on encode for a discriminated bag of N large classes. A member
// whose JSON kind another member also writes, read back differently, is written `[memberIndex, value]`, the
// merged object `[-1, merged]` (needsDiscriminator); a prop's candidates follow the same rule with `[subIdx, value]`.
// Compact writes the merged object positionally (buildCompactFlatLayout).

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

// emitUnionPrepareForJsonFlat is the encode side of the flat-union wire shape, mutating v: object members
// get every defined property transformed, atomic members run their prepare, each wrapped `[index, v]` when it
// needs the discriminator.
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
		if m.NeedsDiscriminator {
			body += v + " = [" + strconv.Itoa(m.OriginalIndex) + ", " + v + "]"
		}
		bodyByIndex[m.OriginalIndex] = body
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
			body += ";"
		}
		if layout.MergedNeedsDiscriminator {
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
// Multi-candidate props run the matching candidate's transform; a candidate flagged NeedsDiscriminator also
// wraps `[subIdx, value]`.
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
		if cand.NeedsDiscriminator {
			if body != "" && !strings.HasSuffix(body, ";") && !strings.HasSuffix(body, "}") {
				body += ";"
			}
			body += accessor + " = [" + strconv.Itoa(i) + ", " + accessor + "]"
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
		propCode, ok := emitMergedPropRestore(mp, accessor, layout.wireDiscAccessor(v), ctx)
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
	return strings.Join(propParts, ";"), true
}

// emitUnionRestore decodes the union wire: an `[index, value]` pair by its index, a bare member by its JSON kind,
// unique among the bare members (needsDiscriminator). The wire is untrusted, so a pair is shape-checked before the
// unwrap (reflection.MustValidateJson lists KindUnion for that reason) and an unknown index throws the typed `[mion]`
// error. A bare value no member writes is left for validate. When every member is paired a non-pair throws too:
// leaving it would let validate accept it through a member it never encoded as.
// rebuildRaw (rjs): a raw merged object is rebuilt too, to drop undeclared keys, so a raw member sharing its JSON
// kind keeps its own clause, by the encoder's guard, ahead of the rebuild.
func emitUnionRestore(ctx *EmitContext, v string, layout FlatLayout, objectArm unionObjectArm, rebuildRaw bool) RTCode {
	var tagged, bare []string
	allTagged := len(layout.ObjectMembers) == 0 || layout.MergedNeedsDiscriminator
	for _, m := range layout.AtomicMembers {
		allTagged = allTagged && m.NeedsDiscriminator
	}
	// Beside bare members the pair unwraps into its own local: an in-place unwrap of v would add `[1]` to the error
	// paths of the bare branches too (resolveParsePaths reads the text, not the branches).
	payload := v
	if !allTagged {
		payload = ctx.NextLocalVar("pw")
	}

	if len(layout.ObjectMembers) > 0 && (layout.MergedNeedsDiscriminator || rebuildRaw || layout.MergedArm.class != decodeRaw) {
		at := v
		if layout.MergedNeedsDiscriminator {
			at = payload
		}
		body, ok := objectArm(ctx, at, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		guard := unknownKeysObjectGuard(at)
		if rebuildRaw {
			guard = restoreObjectGuard(at)
		}
		if layout.PositionalMerged {
			guard = "Array.isArray(" + at + ")"
		}
		if layout.MergedNeedsDiscriminator {
			// Leave wrong-shaped payloads untouched for validation.
			if body != "" {
				body = "if (" + guard + ") {" + body + "}"
			}
			tagged = append(tagged, "if (-1 === %s) {"+body+"}")
		} else if body != "" {
			bare = append(bare, "if ("+guard+") {"+body+"}")
		}
	}

	var shadows []string
	for _, m := range layout.AtomicMembers {
		raw := m.Arm.class == decodeRaw
		if !m.NeedsDiscriminator && raw && !rebuildRaw {
			continue
		}
		if m.NeedsDiscriminator && payload != v {
			ctx.SetChildAccessor(payload)
		}
		restoreRT := ctx.CompileChild(m.Ref, CodeS)
		ctx.SetChildAccessor("")
		if restoreRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		code := strings.TrimSpace(restoreRT.Code)
		if !m.NeedsDiscriminator && raw {
			// rjs: a raw member still rebuilds inside (dropping undeclared keys), picked by the encoder's guard since
			// raw members may share a JSON kind; with nothing to rebuild it only shadows the merged object's rebuild.
			sharesObjectKind := len(layout.ObjectMembers) > 0 && !layout.MergedNeedsDiscriminator && m.Arm.kinds&layout.MergedArm.kinds != 0
			if code != "" || sharesObjectKind {
				shadows = append(shadows, "if ("+atomicStructuralGuard(m.Resolved, ctx, v)+") {"+terminated(code)+"}")
			}
			continue
		}
		if m.NeedsDiscriminator {
			tagged = append(tagged, "if (%s === "+strconv.Itoa(m.OriginalIndex)+") {"+terminated(code)+"}")
		} else if code != "" {
			guard := "if (" + jsonKindsGuard(m.Arm.kinds, v) + ") {"
			if strings.HasPrefix(code, guard) && closesAtEnd(code, len(guard)-1) {
				// The member's restore already opens on its kind's guard (an array rebuild): no second copy.
				bare = append(bare, code)
			} else {
				bare = append(bare, guard+terminated(code)+"}")
			}
		}
	}
	bare = append(shadows, bare...)

	var clauses []string
	if len(tagged) > 0 {
		decVar := ctx.NextLocalVar("dec")
		for i, arm := range tagged {
			tagged[i] = strings.Replace(arm, "%s", decVar, 1)
		}
		unwrap, rewrap := v+" = "+v+"[1];", ""
		if payload != v {
			unwrap, rewrap = "let "+payload+" = "+v+"[1];", v+" = "+payload+";"
		}
		pair := "if (Array.isArray(" + v + ") && " + v + ".length === 2) {" +
			"const " + decVar + " = " + v + "[0]; " + unwrap +
			strings.Join(tagged, " else ") + " else {" + unionIndexThrow(decVar) + "}" + rewrap + "}"
		if allTagged {
			return RTCode{Code: pair + unionDecodeThrow(v+beforeUnwrap+decVar), Type: CodeS}
		}
		clauses = append(clauses, pair)
	}
	clauses = append(clauses, bare...)
	if len(clauses) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: strings.Join(clauses, " else "), Type: CodeS}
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

// emitMergedPropRestore is the decode-side mirror of emitMergedPropPrepare: a `[subIdx, value]` candidate by its
// index, a bare one by the discriminant, else by its JSON kind, unique among the bare candidates (needsDiscriminator).
func emitMergedPropRestore(mp FlatMergedProp, accessor, discAccessor string, ctx *EmitContext) (string, bool) {
	if len(mp.Candidates) == 1 {
		ctx.SetChildAccessor(accessor)
		jc := ctx.CompileChild(mp.Candidates[0].ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		return strings.TrimSpace(jc.Code), true
	}
	useDisc := discAccessor != "" && mp.hasDiscDispatch()
	subDecVar := ""
	// As in emitUnionRestore: beside bare candidates the pair unwraps into its own local.
	payload := accessor
	for _, cand := range mp.Candidates {
		if !cand.NeedsDiscriminator {
			payload = ctx.NextLocalVar("pw")
			break
		}
	}
	var tagged, bare []string
	for i, cand := range mp.Candidates {
		if !cand.NeedsDiscriminator && cand.Arm.class == decodeRaw {
			continue
		}
		if cand.NeedsDiscriminator {
			ctx.SetChildAccessor(payload)
		} else {
			ctx.SetChildAccessor(accessor)
		}
		jc := ctx.CompileChild(cand.ChildRef, CodeS)
		ctx.SetChildAccessor("")
		if jc.Type == CodeNS {
			return "", false
		}
		body := terminated(strings.TrimSpace(jc.Code))
		switch {
		case cand.NeedsDiscriminator:
			if subDecVar == "" {
				subDecVar = ctx.NextLocalVar("sub")
			}
			tagged = append(tagged, "if ("+subDecVar+" === "+strconv.Itoa(i)+") {"+body+"}")
		case body == "" || cand.Resolved == nil:
		case useDisc:
			bare = append(bare, "if ("+discCandidateGuard(discAccessor, cand)+") {"+body+"}")
		default:
			bare = append(bare, "if ("+jsonKindsGuard(cand.Arm.kinds, accessor)+") {"+body+"}")
		}
	}
	var clauses []string
	if len(tagged) > 0 {
		unwrap, rewrap := accessor+" = "+accessor+"[1];", ""
		if payload != accessor {
			unwrap, rewrap = "let "+payload+" = "+accessor+"[1];", accessor+" = "+payload+";"
		}
		clauses = append(clauses, "if (Array.isArray("+accessor+") && "+accessor+".length === 2 && typeof "+accessor+"[0] === 'number') {"+
			"const "+subDecVar+" = "+accessor+"[0]; "+unwrap+
			strings.Join(tagged, " else ")+unionDecodeThrow(subDecVar)+rewrap+"}")
	}
	clauses = append(clauses, bare...)
	return strings.Join(clauses, " else "), true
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
