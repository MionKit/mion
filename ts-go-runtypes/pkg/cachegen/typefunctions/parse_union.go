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

// Shared flat layout keeps wire shapes identical to prepareForJson and restoreFromJson.
func emitUnionParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) RTCode {
	form := wireKeyed
	if strategy == parseStrategyCompact {
		form = wireCompact
	}
	layout := wireUnionOf(rt, ctx, form)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeNS}
	}
	checkMemberKeys := ctx.ChecksUnionMemberKeys() && unionChecksMemberKeys(dataOnlyUnionMembers(rt, ctx), ctx)
	if !layout.NeedsDiscriminator {
		return emitNonEnvelopedUnionParse(ctx, v, layout, checkMemberKeys, strategy)
	}
	return emitEnvelopedUnionParse(ctx, v, layout, checkMemberKeys, strategy)
}

func compileUnionObjectMemberParse(ctx *EmitContext, member FlatObject, prefix string, strategy parseStrategy) (string, RTCode, bool) {
	if strategy != parseStrategyCompact {
		return compileParseChild(ctx, member.Ref, prefix)
	}
	varName := ctx.NextLocalVar(prefix)
	savedV := ctx.Vλl
	ctx.Vλl = varName
	base := emitKeyedObjectParse(member.Resolved, ctx, varName, false, compileParseChild)
	rtCode := applyParsePostConstraints(member.Resolved, ctx, base)
	ctx.Vλl = savedV
	return varName, rtCode, rtCode.Type != CodeNS
}

func emitSubWrapUnwrap(ctx *EmitContext, slot parseSubWrapSlot, srcExpr, dst, presentExpr string) string {
	swVar := ctx.NextLocalVar("sw")
	maxIdx := strconv.Itoa(len(slot.mp.Candidates))
	unwrap := "const " + swVar + " = " + srcExpr + ";" +
		"if (Array.isArray(" + swVar + ") && " + swVar + ".length === 2 && typeof " + swVar + "[0] === 'number') {" +
		"if (!Number.isInteger(" + swVar + "[0]) || " + swVar + "[0] < 0 || " + swVar + "[0] >= " + maxIdx + ") " + throwInvalidAt("union", swVar+"[0]") +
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
		if !mp.NeedsDiscriminator {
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

func emitUnpackPositionalMerged(ctx *EmitContext, objVar string, layout FlatLayout) (string, string, []parseSubWrapSlot) {
	srcVar := ctx.NextLocalVar("src")
	subSlots := collectParseSubWrapSlots(ctx, layout)
	subByName := map[string]parseSubWrapSlot{}
	for _, slot := range subSlots {
		subByName[slot.mp.Name] = slot
	}
	var body strings.Builder
	// A sub-wrapped slot is read through its own local, which the path resolver would take for the slots' array.
	if ctx.walker.parseOrigins == nil {
		ctx.walker.parseOrigins = map[string]string{}
	}
	ctx.walker.parseOrigins[srcVar] = objVar
	body.WriteString("const " + srcVar + " = {};")
	for i, mp := range layout.MergedProps {
		slotExpr := objVar + "[" + strconv.Itoa(i) + "]"
		dst := propertyAccessor(srcVar, mp.Name, mp.IsSafeName)
		present := slotExpr + " !== undefined && " + slotExpr + " !== " + mp.Placeholder
		if slot, hasSub := subByName[mp.Name]; hasSub {
			body.WriteString(emitSubWrapUnwrap(ctx, slot, slotExpr, dst, present))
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

func unionMemberKeyAssertionOn(resolved *reflection.RunType, ctx *EmitContext, targetVar string, assert func(*reflection.RunType, *EmitContext) string) string {
	saved := ctx.Vλl
	ctx.Vλl = targetVar
	assertion := assert(resolved, ctx)
	ctx.Vλl = saved
	return assertion
}

func emitParseUnionMemberKeyCheck(resolved *reflection.RunType, className string, ctx *EmitContext, srcVar, parsedVar string) string {
	if !unionMemberTakesKeyAssertion(resolved, ctx) {
		return ""
	}
	assertionSrc := unionMemberKeyAssertionOn(resolved, ctx, srcVar, strictWireKeyAssertion)
	if className != "" {
		csVar, decl := classSerializerLookup(ctx, resolved.ID, className)
		assertionParsed := unionMemberKeyAssertionOn(resolved, ctx, parsedVar, strictObjectKeyAssertion)
		return decl + ";if (" + csVar + " && " + csVar + ".serialize) {if (!(" + assertionParsed + ")) " + throwInvalidAt("union", srcVar) + "} else {if (!(" + assertionSrc + ")) " + throwInvalidAt("union", srcVar) + "}"
	}
	return "if (!(" + assertionSrc + ")) " + throwInvalidAt("union", srcVar)
}

func emitEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	idxVar := ctx.NextLocalVar("idx")
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== 2) " + throwInvalidAt("union", v))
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
		if childRT.IsEmpty() {
			body.WriteString(v + " = " + v + "[1];")
		} else {
			inVar := v + "[1]"
			if checkMemberKeys && unionMemberBearsKeys(member.Resolved) {
				rawVar := ctx.NextLocalVar("in")
				body.WriteString("const " + rawVar + " = " + v + "[1];")
				inVar = rawVar
			}
			body.WriteString("let " + elVar + " = " + inVar + ";")
			body.WriteString(addFullStop(childRT.Src()))
			if checkMemberKeys {
				body.WriteString(emitParseUnionMemberKeyCheck(member.Resolved, member.ClassName, ctx, inVar, elVar))
			}
			body.WriteString(v + " = " + elVar + ";")
		}
		body.WriteString(" break;}")
	}

	body.WriteString("default: " + unionIndexThrow(idxVar) + "}")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitEnvelopedUnionObjectArm(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) (string, bool) {
	objVar := ctx.NextLocalVar("obj")
	var body strings.Builder
	body.WriteString("const " + objVar + " = " + v + "[1];")

	var srcVar string
	var subSlots []parseSubWrapSlot

	if layout.PositionalMerged {
		body.WriteString("if (!Array.isArray(" + objVar + ") || " + objVar + ".length !== " + strconv.Itoa(len(layout.MergedProps)) + ") " + throwInvalidAt("object", objVar))
		unpackCode, unpackedVar, slots := emitUnpackPositionalMerged(ctx, objVar, layout)
		body.WriteString(unpackCode)
		srcVar = unpackedVar
		subSlots = slots
	} else {
		body.WriteString("if (!(" + unknownKeysObjectGuard(objVar) + ")) " + throwInvalidAt("object", objVar))
		var unwrapCode string
		unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, objVar, layout, strategy)
		body.WriteString(unwrapCode)
	}

	if len(layout.ObjectMembers) == 1 {
		member := layout.ObjectMembers[0]
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return "", false
		}
		body.WriteString("let " + elVar + " = " + srcVar + ";")
		body.WriteString(addFullStop(childRT.Src()))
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

// emitKeyedSubUnwrap unwraps each keyed merged prop written `[subIdx, value]` into srcVar, a copy unless mutating.
func emitKeyedSubUnwrap(ctx *EmitContext, objVar string, layout FlatLayout, strategy parseStrategy) (code, srcVar string, subSlots []parseSubWrapSlot) {
	srcVar = objVar
	subSlots = collectParseSubWrapSlots(ctx, layout)
	if len(subSlots) == 0 {
		return "", srcVar, nil
	}
	var body strings.Builder
	if strategy != parseStrategyMutate {
		// Avoid mutating the caller's object while unwrapping.
		srcVar = ctx.NextLocalVar("src")
		body.WriteString("const " + srcVar + " = {..." + objVar + "};")
	}
	for _, slot := range subSlots {
		accessor := propertyAccessor(objVar, slot.mp.Name, slot.mp.IsSafeName)
		dst := propertyAccessor(srcVar, slot.mp.Name, slot.mp.IsSafeName)
		body.WriteString(emitSubWrapUnwrap(ctx, slot, accessor, dst, namedPropertyPresenceTest(slot.mp.Name, objVar, accessor)))
	}
	return body.String(), srcVar, subSlots
}

// Checks each declared sub-wrapped prop used member's candidate index: -1 absent, -2 written bare.
func memberSubWrapCheck(member *reflection.RunType, subSlots []parseSubWrapSlot, ctx *EmitContext) string {
	if len(subSlots) == 0 {
		return ""
	}
	propChildID := make(map[string]string)
	for _, prop := range wireObjectOf(member, ctx, wireKeyed).Props() {
		propChildID[prop.Member.Name] = prop.Member.Child.ID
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
			body.WriteString("if (!(" + subCheck + ")) " + throwInvalidAt("union", v))
		}
		body.WriteString("let " + elVar + " = " + srcVar + ";")
		body.WriteString(addFullStop(childRT.Src()))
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
		body.WriteString("default: " + throwInvalidAt("union", v))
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
	case reflection.KindObject, reflection.KindSymbol, reflection.KindRegexp, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return true
	}
	panic("unreachable")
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
		// Probe and check member keys before mutating so a failed arm never corrupts srcVar for later arms.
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
	// `any`: a member that rebuilds its value (a Date from its string) reassigns a local the guard narrowed.
	block.WriteString("let " + elVar + ctx.walker.tsAnn(": any") + " = " + srcVar + ";" + addFullStop(childCode))
	if checkMemberKeys && !preCheckedMemberKeys {
		block.WriteString(emitParseUnionMemberKeyCheck(resolved, className, ctx, srcVar, elVar))
	}
	block.WriteString(v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}")
	return block.String()
}

func emitTryObjectMembersParse(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, strategy parseStrategy) (string, bool) {
	label := ctx.NextLocalVar("u")
	arms, ok := emitTryObjectMemberArms(ctx, v, srcVar, members, subSlots, checkMemberKeys, label, strategy)
	if !ok {
		return "", false
	}
	return label + ": {" + arms + throwInvalidAt("union", v) + "}", true
}

func emitNonEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	if len(layout.AtomicMembers) == 0 && layout.HasDiscriminant {
		srcVar, guard := v, "if (!("+unknownKeysObjectGuard(v)+")) "+throwInvalidAt("union", v)
		var subSlots []parseSubWrapSlot
		if layout.PositionalMerged {
			unpackCode, unpacked, slots := emitUnpackPositionalMerged(ctx, v, layout)
			srcVar, subSlots = unpacked, slots
			guard = "if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(layout.MergedProps)) + ") " + throwInvalidAt("union", v) + unpackCode
		} else {
			var unwrapCode string
			unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, v, layout, strategy)
			guard += unwrapCode
		}
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: guard + discCode, Type: CodeS}
	}

	label := ctx.NextLocalVar("u")
	var arms strings.Builder

	atomicArms, ok := emitGroupedNonEnvelopedAtomics(ctx, v, layout.AtomicMembers, len(layout.ObjectMembers) > 0, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	arms.WriteString(atomicArms)

	if len(layout.ObjectMembers) > 0 {
		srcVar := v
		var subSlots []parseSubWrapSlot
		if layout.PositionalMerged {
			arms.WriteString("if (Array.isArray(" + v + ") && " + v + ".length === " + strconv.Itoa(len(layout.MergedProps)) + ") {")
			unpackCode, unpackedVar, slots := emitUnpackPositionalMerged(ctx, v, layout)
			arms.WriteString(unpackCode)
			srcVar, subSlots = unpackedVar, slots
		} else {
			arms.WriteString("if (" + unknownKeysObjectGuard(v) + ") {")
			var unwrapCode string
			unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, v, layout, strategy)
			arms.WriteString(unwrapCode)
		}
		if layout.HasDiscriminant {
			discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			arms.WriteString(discCode)
		} else {
			objArms, ok := emitTryObjectMemberArms(ctx, v, srcVar, layout.ObjectMembers, subSlots, checkMemberKeys, label, strategy)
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
	body.WriteString(throwInvalidAt("union", v) + "}")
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
	if rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown {
		return "", true
	}
	if rt.Kind == reflection.KindNumber && ctx.NumberMode() != constants.NumberModeTypeof {
		return "", false
	}
	if rt.Kind == reflection.KindTemplateLiteral {
		return "", false
	}
	guard, ok, _ := directBaseWireGuard(rt, ctx, v)
	return guard, ok
}

// memberWirePreGuard is atomicWirePreGuard read off the wire: a member decoded from another JSON kind (Date from a
// string) is guarded by that kind.
func memberWirePreGuard(member FlatAtomic, v string) string {
	if member.Arm.class == decodeRaw {
		return atomicWirePreGuard(member.Resolved, v)
	}
	if guard := jsonKindsGuard(member.Arm.kinds, v); guard != "true" {
		return guard
	}
	return ""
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
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return ""
	}
	panic("unreachable")
}
