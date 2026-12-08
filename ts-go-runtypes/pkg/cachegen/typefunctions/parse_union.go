package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type parseSubWrapSlot struct {
	mp       FlatMergedProp
	subVar   string
	candByID map[string]int
}

// Reuses buildFlatLayout (or buildCompactFlatLayout for compact) so wire shapes match prepareForJson and restoreFromJson.
func emitUnionParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) RTCode {
	var layout FlatLayout
	if strategy == parseStrategyCompact {
		layout = buildCompactFlatLayout(rt, ctx)
	} else {
		layout = buildFlatLayout(rt, ctx)
	}
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeNS}
	}
	checkMemberKeys := ctx.ChecksUnionMemberKeys() && unionChecksMemberKeys(dataOnlyUnionMembers(rt, ctx), ctx)
	if layout.AtomicNeedsTuple {
		return emitEnvelopedUnionParse(ctx, v, layout, checkMemberKeys, strategy)
	}
	return emitNonEnvelopedUnionParse(ctx, v, layout, checkMemberKeys, strategy)
}

func compileUnionObjectMemberParse(ctx *EmitContext, member FlatObject, prefix string, strategy parseStrategy) (string, RTCode, bool) {
	if strategy != parseStrategyCompact {
		return compileParseChild(ctx, member.Ref, prefix)
	}
	varName := ctx.NextLocalVar(prefix)
	savedV := ctx.Vλl
	ctx.Vλl = varName
	base := emitKeyedObjectParse(member.Resolved, ctx, varName, false)
	rtCode := applyParsePostConstraints(member.Resolved, ctx, base)
	ctx.Vλl = savedV
	return varName, rtCode, rtCode.Type != CodeNS
}

func emitSubWrapUnwrap(ctx *EmitContext, slot parseSubWrapSlot, errVar, srcExpr, dst, presentExpr string) string {
	swVar := ctx.NextLocalVar("sw")
	maxIdx := strconv.Itoa(len(slot.mp.Candidates))
	unwrap := "const " + swVar + " = " + srcExpr + ";" +
		"if (Array.isArray(" + swVar + ") && " + swVar + ".length === 2 && typeof " + swVar + "[0] === 'number') {" +
		"if (!Number.isInteger(" + swVar + "[0]) || " + swVar + "[0] < 0 || " + swVar + "[0] >= " + maxIdx + ") throw new Error(" + errVar + " + " + swVar + "[0]);" +
		slot.subVar + " = " + swVar + "[0];" +
		dst + " = " + swVar + "[1];} else {" + slot.subVar + " = -2;}"
	if slot.mp.Required {
		return "let " + slot.subVar + " = -1;" + unwrap
	}
	return "let " + slot.subVar + " = -1;if (" + presentExpr + ") {" + unwrap + "}"
}

func collectParseSubWrapSlots(ctx *EmitContext, layout FlatLayout) []parseSubWrapSlot {
	var subSlots []parseSubWrapSlot
	for _, mp := range layout.MergedProps {
		if !mp.NeedsSubWrap {
			continue
		}
		candByID := make(map[string]int, len(mp.Candidates))
		for idx, cand := range mp.Candidates {
			if cand.ChildRef != nil {
				candByID[cand.ChildRef.ID] = idx
			}
		}
		subSlots = append(subSlots, parseSubWrapSlot{
			mp:       mp,
			subVar:   ctx.NextLocalVar("sub"),
			candByID: candByID,
		})
	}
	return subSlots
}

func emitUnpackPositionalMerged(ctx *EmitContext, objVar string, layout FlatLayout, withSubWrap bool) (string, string, []parseSubWrapSlot) {
	srcVar := ctx.NextLocalVar("src")
	var subSlots []parseSubWrapSlot
	subByName := map[string]parseSubWrapSlot{}
	if withSubWrap {
		subSlots = collectParseSubWrapSlots(ctx, layout)
		for _, slot := range subSlots {
			subByName[slot.mp.Name] = slot
		}
	}
	errVar := ""
	if len(subSlots) > 0 {
		errVar = flatUnionDecodeErrorVar(ctx)
	}
	var body strings.Builder
	body.WriteString("const " + srcVar + " = {};")
	for i, mp := range layout.MergedProps {
		slotExpr := objVar + "[" + strconv.Itoa(i) + "]"
		dst := propertyAccessor(srcVar, mp.Name, mp.IsSafeName)
		present := slotExpr + " !== undefined && " + slotExpr + " !== " + mp.Placeholder
		if slot, hasSub := subByName[mp.Name]; hasSub {
			body.WriteString(emitSubWrapUnwrap(ctx, slot, errVar, slotExpr, dst, present))
			continue
		}
		if mp.Required {
			body.WriteString(dst + " = " + slotExpr + ";")
		} else {
			body.WriteString("if (" + present + ") {" + dst + " = " + slotExpr + ";}")
		}
	}
	return body.String(), srcVar, subSlots
}

func unionMemberKeyAssertionOn(resolved *reflection.RunType, ctx *EmitContext, targetVar string) string {
	saved := ctx.Vλl
	ctx.Vλl = targetVar
	assertion := unionMemberKeyAssertion(resolved, ctx)
	ctx.Vλl = saved
	return assertion
}

func emitParseUnionMemberKeyCheck(resolved *reflection.RunType, className string, ctx *EmitContext, srcVar, parsedVar string) string {
	assertionSrc := unionMemberKeyAssertionOn(resolved, ctx, srcVar)
	if assertionSrc == "" {
		return ""
	}
	if className != "" {
		csVar, decl := classSerializerLookup(ctx, resolved.ID, className)
		assertionParsed := unionMemberKeyAssertionOn(resolved, ctx, parsedVar)
		return decl + ";if (" + csVar + " && " + csVar + ".serialize) {if (!(" + assertionParsed + ")) throw utl.invalid('union');} else {if (!(" + assertionSrc + ")) throw utl.invalid('union');}"
	}
	return "if (!(" + assertionSrc + ")) throw utl.invalid('union');"
}

func emitEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	errVar := flatUnionDecodeErrorVar(ctx)
	idxVar := ctx.NextLocalVar("idx")
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== 2) throw new Error(" + errVar + " + " + v + ");")
	body.WriteString("const " + idxVar + " = " + v + "[0];")
	body.WriteString("switch (" + idxVar + ") {")

	if len(layout.ObjectMembers) > 0 {
		objArm, ok := emitEnvelopedUnionObjectArm(ctx, v, layout, checkMemberKeys, strategy)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString("case -1: {" + objArm + " break;}")
	}

	for _, member := range layout.AtomicMembers {
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString("case " + strconv.Itoa(member.OriginalIndex) + ": {")
		if childRT.Code == "" {
			body.WriteString(v + " = " + v + "[1];")
		} else {
			inVar := v + "[1]"
			if checkMemberKeys && unionMemberBearsKeys(member.Resolved) {
				rawVar := ctx.NextLocalVar("in")
				body.WriteString("const " + rawVar + " = " + v + "[1];")
				inVar = rawVar
			}
			body.WriteString("let " + elVar + " = " + inVar + ";")
			body.WriteString(terminated(childRT.Code))
			if checkMemberKeys {
				body.WriteString(emitParseUnionMemberKeyCheck(member.Resolved, member.ClassName, ctx, inVar, elVar))
			}
			body.WriteString(v + " = " + elVar + ";")
		}
		body.WriteString(" break;}")
	}

	body.WriteString("default: throw new Error(" + errVar + " + " + idxVar + ");}")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitEnvelopedUnionObjectArm(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) (string, bool) {
	objVar := ctx.NextLocalVar("obj")
	var body strings.Builder
	body.WriteString("const " + objVar + " = " + v + "[1];")

	var srcVar string
	var subSlots []parseSubWrapSlot

	if layout.PositionalMerged {
		body.WriteString("if (!Array.isArray(" + objVar + ") || " + objVar + ".length !== " + strconv.Itoa(len(layout.MergedProps)) + ") throw utl.invalid('object');")
		unpackCode, unpackedVar, slots := emitUnpackPositionalMerged(ctx, objVar, layout, true)
		body.WriteString(unpackCode)
		srcVar = unpackedVar
		subSlots = slots
	} else {
		body.WriteString("if (!(" + unknownKeysObjectGuard(objVar) + ")) throw utl.invalid('object');")
		srcVar = objVar
		subSlots = collectParseSubWrapSlots(ctx, layout)
		if len(subSlots) > 0 {
			errVar := flatUnionDecodeErrorVar(ctx)
			if strategy != parseStrategyMutate {
				// Non-mutate modes must not mutate the caller's v[1] while unwrapping.
				srcVar = ctx.NextLocalVar("src")
				body.WriteString("const " + srcVar + " = {..." + objVar + "};")
			}
			for _, slot := range subSlots {
				accessor := propertyAccessor(objVar, slot.mp.Name, slot.mp.IsSafeName)
				dst := propertyAccessor(srcVar, slot.mp.Name, slot.mp.IsSafeName)
				body.WriteString(emitSubWrapUnwrap(ctx, slot, errVar, accessor, dst, namedPropertyPresenceTest(slot.mp.Name, objVar, accessor)))
			}
		}
	}

	if len(layout.ObjectMembers) == 1 {
		member := layout.ObjectMembers[0]
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return "", false
		}
		body.WriteString("let " + elVar + " = " + srcVar + ";")
		body.WriteString(terminated(childRT.Code))
		if checkMemberKeys {
			body.WriteString(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, srcVar, elVar))
		}
		body.WriteString(v + " = " + elVar + ";")
		return body.String(), true
	}

	if layout.HasDiscriminant {
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return "", false
		}
		body.WriteString(discCode)
		return body.String(), true
	}

	tryCode, ok := emitTryObjectMembersParse(ctx, v, srcVar, layout.ObjectMembers, subSlots, checkMemberKeys, strategy)
	if !ok {
		return "", false
	}
	body.WriteString(tryCode)
	return body.String(), true
}

// Checks each declared sub-wrapped prop used member's candidate index (-1 means absent).
func memberSubWrapCheck(member *reflection.RunType, subSlots []parseSubWrapSlot, ctx *EmitContext) string {
	if len(subSlots) == 0 {
		return ""
	}
	propChildID := make(map[string]string)
	for _, propRef := range member.Children {
		prop := ctx.ResolveRef(propRef)
		if prop == nil || prop.IsStatic || isMethodMember(prop.Kind) {
			continue
		}
		if prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature {
			continue
		}
		if prop.Child == nil {
			continue
		}
		if resolved := ctx.ResolveRef(prop.Child); resolved == nil || isStrippedUnionMember(resolved, ctx) {
			continue
		}
		propChildID[prop.Name] = prop.Child.ID
	}
	var checks []string
	for _, slot := range subSlots {
		childID, declared := propChildID[slot.mp.Name]
		if !declared {
			continue
		}
		expectedIdx, ok := slot.candByID[childID]
		if !ok {
			continue
		}
		checks = append(checks, "("+slot.subVar+" === -1 || "+slot.subVar+" === "+strconv.Itoa(expectedIdx)+")")
	}
	return strings.Join(checks, " && ")
}

// Non-empty breakLabel embeds the switch in an outer union block; default falls through.
func emitDiscriminatedObjectMembersParse(ctx *EmitContext, v, srcVar string, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, breakLabel string, strategy parseStrategy) (string, bool) {
	discAccessor := layout.discAccessor(srcVar)
	var body strings.Builder
	body.WriteString("switch (" + discAccessor + ") {")
	for i, member := range layout.ObjectMembers {
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return "", false
		}
		body.WriteString("case " + layout.DiscValues[i] + ": {")
		if subCheck := memberSubWrapCheck(member.Resolved, subSlots, ctx); subCheck != "" {
			body.WriteString("if (!(" + subCheck + ")) throw utl.invalid('union');")
		}
		body.WriteString("let " + elVar + " = " + srcVar + ";")
		body.WriteString(terminated(childRT.Code))
		if checkMemberKeys {
			body.WriteString(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, srcVar, elVar))
		}
		body.WriteString(v + " = " + elVar + ";")
		if breakLabel != "" {
			body.WriteString(" break " + breakLabel + ";}")
		} else {
			body.WriteString(" break;}")
		}
	}
	if breakLabel == "" {
		body.WriteString("default: throw utl.invalid('union');")
	}
	body.WriteString("}")
	return body.String(), true
}

func canMutateInPlace(rt *reflection.RunType) bool {
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindNumber, reflection.KindString, reflection.KindBoolean,
		reflection.KindNull, reflection.KindUndefined, reflection.KindVoid,
		reflection.KindBigInt, reflection.KindLiteral, reflection.KindEnum,
		reflection.KindTemplateLiteral, reflection.KindNever,
		reflection.KindAny, reflection.KindUnknown:
		return false
	case reflection.KindClass:
		return rt.SubKind == reflection.SubKindNone || rt.SubKind == reflection.SubKindSet || rt.SubKind == reflection.SubKindMap
	default:
		return true
	}
}

func emitParseUnionTryArm(ctx *EmitContext, v, srcVar, elVar, childCode string, resolved *reflection.RunType, className string, checkMemberKeys bool, label string, probeMutate bool) string {
	errVar := ctx.NextLocalVar("e")
	var block strings.Builder
	block.WriteString("try {")
	preCheckedMemberKeys := false
	if probeMutate && resolved != nil && resolved.ID != "" {
		probeOp := "parseClone"
		if ctx.ChecksUnknownKeys() {
			probeOp = "parseCloneStrict"
		} else if ctx.ChecksUnionMemberKeys() {
			probeOp = "parseCloneUnionKeys"
		}
		probeHash := ctx.CrossFamilyVariantHash(probeOp) + "_" + resolved.ID
		ctx.registerRTLookup(probeHash)
		// Probe with non-mutating parseClone (and check union member keys before mutating) so a failed arm never corrupts srcVar for later arms.
		if checkMemberKeys {
			if className != "" {
				probeVar := ctx.NextLocalVar("pr")
				block.WriteString("const " + probeVar + " = " + probeHash + "?.fn(" + srcVar + ");")
				block.WriteString(emitParseUnionMemberKeyCheck(resolved, className, ctx, srcVar, probeVar))
			} else {
				block.WriteString(probeHash + "?.fn(" + srcVar + ");")
				block.WriteString(emitParseUnionMemberKeyCheck(resolved, "", ctx, srcVar, srcVar))
			}
			preCheckedMemberKeys = true
		} else {
			block.WriteString(probeHash + "?.fn(" + srcVar + ");")
		}
	}
	block.WriteString("let " + elVar + " = " + srcVar + ";" + terminated(childCode))
	if checkMemberKeys && !preCheckedMemberKeys {
		block.WriteString(emitParseUnionMemberKeyCheck(resolved, className, ctx, srcVar, elVar))
	}
	block.WriteString(v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}")
	return block.String()
}

func emitTryObjectMemberArms(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, label string, strategy parseStrategy) (string, bool) {
	var body strings.Builder
	for i, member := range members {
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return "", false
		}
		var guards []string
		if subCheck := memberSubWrapCheck(member.Resolved, subSlots, ctx); subCheck != "" {
			guards = append(guards, subCheck)
		}
		if gate := looseCheckGate(member.Resolved, ctx, srcVar); gate != "" {
			guards = append(guards, gate)
		}
		probeMutate := strategy == parseStrategyMutate && i < len(members)-1
		tryBlock := emitParseUnionTryArm(ctx, v, srcVar, elVar, childRT.Code, member.Resolved, "", checkMemberKeys, label, probeMutate)
		if len(guards) > 0 {
			body.WriteString("if (" + strings.Join(guards, " && ") + ") {" + tryBlock + "}")
		} else {
			body.WriteString(tryBlock)
		}
	}
	return body.String(), true
}

func emitTryObjectMembersParse(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, strategy parseStrategy) (string, bool) {
	label := ctx.NextLocalVar("u")
	arms, ok := emitTryObjectMemberArms(ctx, v, srcVar, members, subSlots, checkMemberKeys, label, strategy)
	if !ok {
		return "", false
	}
	return label + ": {" + arms + "throw utl.invalid('union');}", true
}

func emitNonEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	if len(layout.AtomicMembers) == 0 && layout.HasDiscriminant {
		srcVar, guard := v, "if (!("+unknownKeysObjectGuard(v)+")) throw utl.invalid('union');"
		if layout.PositionalMerged {
			unpackCode, unpacked, _ := emitUnpackPositionalMerged(ctx, v, layout, false)
			srcVar = unpacked
			guard = "if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(layout.MergedProps)) + ") throw utl.invalid('union');" + unpackCode
		}
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, nil, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: guard + discCode, Type: CodeS}
	}

	label := ctx.NextLocalVar("u")
	var arms strings.Builder

	for i, member := range layout.AtomicMembers {
		directGuard, canSkipTry := directWireMatchGuard(member.Resolved, ctx, v)
		if canSkipTry {
			if directGuard == "" {
				arms.WriteString("break " + label + ";")
			} else {
				arms.WriteString("if (" + directGuard + ") break " + label + ";")
			}
			continue
		}
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code == "" {
			arms.WriteString("break " + label + ";")
			continue
		}
		hasMoreArms := i < len(layout.AtomicMembers)-1 || len(layout.ObjectMembers) > 0
		probeMutate := strategy == parseStrategyMutate && hasMoreArms && canMutateInPlace(member.Resolved)
		tryBlock := emitParseUnionTryArm(ctx, v, v, elVar, childRT.Code, member.Resolved, member.ClassName, checkMemberKeys, label, probeMutate)
		if wireGuard := atomicWirePreGuard(member.Resolved, v); wireGuard != "" {
			arms.WriteString("if (" + wireGuard + ") {" + tryBlock + "}")
		} else {
			arms.WriteString(tryBlock)
		}
	}

	if len(layout.ObjectMembers) > 0 {
		srcVar := v
		if layout.PositionalMerged {
			arms.WriteString("if (Array.isArray(" + v + ") && " + v + ".length === " + strconv.Itoa(len(layout.MergedProps)) + ") {")
			unpackCode, unpackedVar, _ := emitUnpackPositionalMerged(ctx, v, layout, false)
			arms.WriteString(unpackCode)
			srcVar = unpackedVar
		} else {
			arms.WriteString("if (" + unknownKeysObjectGuard(v) + ") {")
		}
		if layout.HasDiscriminant {
			discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, nil, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			arms.WriteString(discCode)
		} else {
			objArms, ok := emitTryObjectMemberArms(ctx, v, srcVar, layout.ObjectMembers, nil, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			arms.WriteString(objArms)
		}
		arms.WriteString("}")
	}

	var body strings.Builder
	body.WriteString(label + ": {")
	body.WriteString(arms.String())
	body.WriteString("throw utl.invalid('union');}")
	return RTCode{Code: body.String(), Type: CodeS}
}

func hasParsePostConstraints(rt *reflection.RunType) bool {
	return rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
}

// Full guard for JSON-identity atomics that need no try/catch or clone.
func directWireMatchGuard(rt *reflection.RunType, ctx *EmitContext, v string) (string, bool) {
	if rt == nil || hasParsePostConstraints(rt) {
		return "", false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		return "", true
	case reflection.KindString:
		return "typeof " + v + " === 'string'", true
	case reflection.KindBoolean:
		return "typeof " + v + " === 'boolean'", true
	case reflection.KindNull:
		return v + " === null", true
	case reflection.KindNumber:
		if ctx.NumberMode() == constants.NumberModeTypeof {
			return "typeof " + v + " === 'number'", true
		}
		return "", false
	case reflection.KindLiteral:
		if lit, ok := plainLiteralJS(rt); ok {
			return v + " === " + lit, true
		}
		return "", false
	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return "", false
		}
		parts := make([]string, 0, len(rt.Values))
		for _, item := range rt.Values {
			lit, err := jsLiteralFromAny(item)
			if err != nil {
				return "", false
			}
			parts = append(parts, v+" === "+lit)
		}
		return strings.Join(parts, " || "), true
	}
	return "", false
}

// Cheap wire-type pre-filter so non-matching values skip try/catch.
func atomicWirePreGuard(rt *reflection.RunType, v string) string {
	if rt == nil {
		return ""
	}
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return "typeof " + v + " === 'string'"
	case reflection.KindNumber:
		return "typeof " + v + " === 'number'"
	case reflection.KindBoolean:
		return "typeof " + v + " === 'boolean'"
	case reflection.KindNull:
		return v + " === null"
	case reflection.KindArray, reflection.KindTuple:
		return "Array.isArray(" + v + ")"
	case reflection.KindObjectLiteral, reflection.KindClass, reflection.KindIndexSignature:
		return unknownKeysObjectGuard(v)
	}
	return ""
}
