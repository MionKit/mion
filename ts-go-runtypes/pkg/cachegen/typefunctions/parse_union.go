package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
		return RTCode{Type: CodeNS}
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
	saved := ctx.currentAccessor
	ctx.currentAccessor = atText(varName)
	base := emitKeyedObjectParse(member.Resolved, ctx, varName, false, compileParseChild)
	rtCode := applyParsePostConstraints(member.Resolved, ctx, base)
	ctx.currentAccessor = saved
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

func unionMemberKeyAssertionOn(resolved *reflection.RunType, ctx *EmitContext, targetVar string, assert func(*reflection.RunType, *EmitContext) *codenode.Node) *codenode.Node {
	saved := ctx.currentAccessor
	ctx.currentAccessor = atText(targetVar)
	assertion := assert(resolved, ctx)
	ctx.currentAccessor = saved
	return assertion
}

func emitParseUnionMemberKeyCheck(resolved *reflection.RunType, className string, ctx *EmitContext, srcVar, parsedVar string) *codenode.Node {
	if !unionMemberTakesKeyAssertion(resolved, ctx) {
		return nil
	}
	throwUnless := func(assertion *codenode.Node) *codenode.Node {
		return codenode.Wrap("if (!(", assertion, ")) "+throwInvalidAt("union", srcVar))
	}
	checkSrc := throwUnless(unionMemberKeyAssertionOn(resolved, ctx, srcVar, strictWireKeyAssertion))
	if className == "" {
		return checkSrc
	}
	slot, refresh := classSerializerLookup(ctx, resolved.ID, className)
	var check codeBuilder
	check.node(refresh)
	check.text(";")
	check.whenSerializes(slot)
	check.text("{")
	check.node(throwUnless(unionMemberKeyAssertionOn(resolved, ctx, parsedVar, strictObjectKeyAssertion)))
	check.text("} else {")
	check.node(checkSrc)
	check.text("}")
	return check.done(CodeS).Node
}

func emitEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	idxVar := ctx.NextLocalVar("idx")
	var body codeBuilder
	body.text("if (!Array.isArray(" + v + ") || " + v + ".length !== 2) " + throwInvalidAt("union", v))
	body.text("const " + idxVar + " = " + v + "[0];")
	body.text("switch (" + idxVar + ") {")

	if len(layout.ObjectMembers) > 0 {
		objArm, ok := emitEnvelopedUnionObjectArm(ctx, v, layout, checkMemberKeys, strategy)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.text("case -1: {")
		body.code(objArm)
		body.text(" break;}")
	}

	for _, member := range layout.AtomicMembers {
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.text("case " + strconv.Itoa(member.OriginalIndex) + ": {")
		if childRT.IsEmpty() {
			body.text(v + " = " + v + "[1];")
		} else {
			inVar := v + "[1]"
			if checkMemberKeys && unionMemberBearsKeys(member.Resolved) {
				rawVar := ctx.NextLocalVar("in")
				body.text("const " + rawVar + " = " + v + "[1];")
				inVar = rawVar
			}
			body.letChild(elVar, inVar, childRT)
			if checkMemberKeys {
				body.node(emitParseUnionMemberKeyCheck(member.Resolved, member.ClassName, ctx, inVar, elVar))
			}
			body.text(v + " = " + elVar + ";")
		}
		body.text(" break;}")
	}

	body.text("default: " + unionIndexThrow(idxVar) + "}")
	return body.done(CodeS)
}

func emitEnvelopedUnionObjectArm(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) (RTCode, bool) {
	objVar := ctx.NextLocalVar("obj")
	var body codeBuilder
	body.text("const " + objVar + " = " + v + "[1];")

	var srcVar string
	var subSlots []parseSubWrapSlot

	if layout.PositionalMerged {
		body.text("if (!Array.isArray(" + objVar + ") || " + objVar + ".length !== " + strconv.Itoa(len(layout.MergedProps)) + ") " + throwInvalidAt("object", objVar))
		unpackCode, unpackedVar, slots := emitUnpackPositionalMerged(ctx, objVar, layout)
		body.text(unpackCode)
		srcVar = unpackedVar
		subSlots = slots
	} else {
		body.add("if (!(", unknownKeysObjectGuard(codenode.Raw(objVar)), ")) "+throwInvalidAt("object", objVar))
		var unwrapCode string
		unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, objVar, layout, strategy)
		body.text(unwrapCode)
	}

	if len(layout.ObjectMembers) == 1 {
		member := layout.ObjectMembers[0]
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return RTCode{}, false
		}
		body.letChild(elVar, srcVar, childRT)
		if checkMemberKeys {
			body.node(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, srcVar, elVar))
		}
		body.text(v + " = " + elVar + ";")
		return body.done(CodeS), true
	}

	if layout.HasDiscriminant {
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{}, false
		}
		body.code(discCode)
		return body.done(CodeS), true
	}

	tryCode, ok := emitTryObjectMembersParse(ctx, v, srcVar, layout.ObjectMembers, subSlots, checkMemberKeys, strategy)
	if !ok {
		return RTCode{}, false
	}
	body.code(tryCode)
	return body.done(CodeS), true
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
		body.WriteString(emitSubWrapUnwrap(ctx, slot, accessor, dst, namedPropertyPresenceTest(slot.mp.Name, codenode.Raw(objVar), codenode.Raw(accessor)).Src()))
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
func emitDiscriminatedObjectMembersParse(ctx *EmitContext, v, srcVar string, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, breakLabel string, strategy parseStrategy) (RTCode, bool) {
	discAccessor := layout.discAccessor(codenode.Raw(srcVar)).Text()
	var body codeBuilder
	body.text("switch (" + discAccessor + ") {")
	for i, member := range layout.ObjectMembers {
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return RTCode{}, false
		}
		body.text("case " + layout.DiscValues[i] + ": {")
		if subCheck := memberSubWrapCheck(member.Resolved, subSlots, ctx); subCheck != "" {
			body.text("if (!(" + subCheck + ")) " + throwInvalidAt("union", v))
		}
		body.letChild(elVar, srcVar, childRT)
		if checkMemberKeys {
			body.node(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, srcVar, elVar))
		}
		body.text(v + " = " + elVar + ";")
		if breakLabel != "" {
			body.text(" break " + breakLabel + ";}")
		} else {
			body.text(" break;}")
		}
	}
	if breakLabel == "" {
		body.text("default: " + throwInvalidAt("union", v))
	}
	body.text("}")
	return body.done(CodeS), true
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

func emitParseUnionTryArm(ctx *EmitContext, v, srcVar, elVar string, childRT RTCode, resolved *reflection.RunType, className string, checkMemberKeys bool, label string, probeMutate bool) RTCode {
	errVar := ctx.NextLocalVar("e")
	var block codeBuilder
	block.text("try {")
	preCheckedMemberKeys := false
	if probeMutate && resolved != nil && resolved.ID != "" {
		probeOp := "parseClone"
		if ctx.ChecksUnknownKeys() {
			probeOp = "parseCloneStrict"
		} else if ctx.ChecksUnionMemberKeys() {
			probeOp = "parseCloneUnionKeys"
		}
		probe := ctx.registerRTLookup(ctx.CrossFamilyVariantHash(probeOp) + "_" + resolved.ID)
		// Probe and check member keys before mutating so a failed arm never corrupts srcVar for later arms.
		if checkMemberKeys {
			if className != "" {
				probeVar := ctx.NextLocalVar("pr")
				block.text("const " + probeVar + " = ")
				block.node(probe)
				block.text("?.fn(" + srcVar + ");")
				block.node(emitParseUnionMemberKeyCheck(resolved, className, ctx, srcVar, probeVar))
			} else {
				block.node(probe)
				block.text("?.fn(" + srcVar + ");")
				block.node(emitParseUnionMemberKeyCheck(resolved, "", ctx, srcVar, srcVar))
			}
			preCheckedMemberKeys = true
		} else {
			block.node(probe)
			block.text("?.fn(" + srcVar + ");")
		}
	}
	// `any`: a member that rebuilds its value (a Date from its string) reassigns a local the guard narrowed.
	block.letChild(elVar+ctx.walker.tsAnn(": any"), srcVar, childRT)
	if checkMemberKeys && !preCheckedMemberKeys {
		block.node(emitParseUnionMemberKeyCheck(resolved, className, ctx, srcVar, elVar))
	}
	block.text(v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}")
	return block.done(CodeS)
}

func emitTryObjectMembersParse(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, strategy parseStrategy) (RTCode, bool) {
	label := ctx.NextLocalVar("u")
	arms, ok := emitTryObjectMemberArms(ctx, v, srcVar, members, subSlots, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{}, false
	}
	return wrapped(label+": {", arms, throwInvalidAt("union", v)+"}", CodeS), true
}

func emitNonEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	if len(layout.AtomicMembers) == 0 && layout.HasDiscriminant {
		srcVar := v
		var guard codeBuilder
		var subSlots []parseSubWrapSlot
		if layout.PositionalMerged {
			unpackCode, unpacked, slots := emitUnpackPositionalMerged(ctx, v, layout)
			srcVar, subSlots = unpacked, slots
			guard.text("if (!Array.isArray("+v+") || "+v+".length !== "+strconv.Itoa(len(layout.MergedProps))+") "+throwInvalidAt("union", v), unpackCode)
		} else {
			var unwrapCode string
			unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, v, layout, strategy)
			guard.add("if (!(", unknownKeysObjectGuard(ctx.accessorOf(v)), ")) "+throwInvalidAt("union", v), unwrapCode)
		}
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		guard.code(discCode)
		return guard.done(CodeS)
	}

	label := ctx.NextLocalVar("u")
	var body codeBuilder
	body.text(label + ": {")

	atomicArms, ok := emitGroupedNonEnvelopedAtomics(ctx, v, layout.AtomicMembers, len(layout.ObjectMembers) > 0, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	body.code(atomicArms)

	if len(layout.ObjectMembers) > 0 {
		srcVar := v
		var subSlots []parseSubWrapSlot
		if layout.PositionalMerged {
			body.text("if (Array.isArray(" + v + ") && " + v + ".length === " + strconv.Itoa(len(layout.MergedProps)) + ") {")
			unpackCode, unpackedVar, slots := emitUnpackPositionalMerged(ctx, v, layout)
			body.text(unpackCode)
			srcVar, subSlots = unpackedVar, slots
		} else {
			body.add("if (", unknownKeysObjectGuard(ctx.accessorOf(v)), ") {")
			var unwrapCode string
			unwrapCode, srcVar, subSlots = emitKeyedSubUnwrap(ctx, v, layout, strategy)
			body.text(unwrapCode)
		}
		if layout.HasDiscriminant {
			discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(discCode)
		} else {
			objArms, ok := emitTryObjectMemberArms(ctx, v, srcVar, layout.ObjectMembers, subSlots, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(objArms)
		}
		body.text("}")
	}

	body.text(throwInvalidAt("union", v) + "}")
	return body.done(CodeS)
}

func hasParsePostConstraints(rt *reflection.RunType) bool {
	return rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
}

// Full guard for JSON-identity atomics that need no try/catch or clone.
func directWireMatchGuard(rt *reflection.RunType, ctx *EmitContext, v string) (*codenode.Node, bool) {
	if rt == nil || hasParsePostConstraints(rt) {
		return nil, false
	}
	if rt.Kind == reflection.KindAny || rt.Kind == reflection.KindUnknown {
		return nil, true
	}
	if rt.Kind == reflection.KindNumber && ctx.NumberMode() != constants.NumberModeTypeof {
		return nil, false
	}
	if rt.Kind == reflection.KindTemplateLiteral {
		return nil, false
	}
	guard, ok, _ := directBaseWireGuard(rt, ctx, v)
	return guard, ok
}

// memberWirePreGuard is atomicWirePreGuard read off the wire: a member decoded from another JSON kind (Date from a
// string) is guarded by that kind.
func memberWirePreGuard(member FlatAtomic, v string) *codenode.Node {
	if member.Arm.class == decodeRaw {
		return atomicWirePreGuard(member.Resolved, v)
	}
	if guard := jsonKindsGuard(member.Arm.kinds, codenode.Raw(v)); guard.Value() != codenode.ValueTrue {
		return guard
	}
	return nil
}

// Cheap wire-type pre-filter so non-matching values skip try/catch.
func atomicWirePreGuard(rt *reflection.RunType, v string) *codenode.Node {
	if rt == nil {
		return nil
	}
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return typeofCheck(codenode.Raw(v), "string")
	case reflection.KindNumber:
		return typeofCheck(codenode.Raw(v), "number")
	case reflection.KindBoolean:
		return typeofCheck(codenode.Raw(v), "boolean")
	case reflection.KindNull:
		return codenode.Wrap("", codenode.Raw(v).Node(), " === null")
	case reflection.KindArray, reflection.KindTuple:
		return isArray(codenode.Raw(v))
	case reflection.KindObjectLiteral, reflection.KindClass, reflection.KindIndexSignature:
		return unknownKeysObjectGuard(codenode.Raw(v))
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}
