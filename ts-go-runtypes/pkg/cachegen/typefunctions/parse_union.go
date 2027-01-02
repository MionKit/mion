package typefunctions

import (
	"slices"
	"strconv"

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
func emitUnionParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy) RTCode {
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

func compileUnionObjectMemberParse(ctx *EmitContext, member FlatObject, prefix string, src *codenode.Accessor, strategy parseStrategy) (*codenode.Accessor, RTCode, bool) {
	// An override under compact takes the keyed object too: a union's member has no positional form of its own.
	if strategy != parseStrategyCompact || overrideHashForTag(member.Resolved, parseFamilyTag(ctx)) != "" {
		return compileParseChild(ctx, member.Ref, prefix, src)
	}
	local := ctx.element(prefix, src)
	// The union already rebuilt the value as a keyed object, so refuseNeverMember's array test would never hold.
	if never := neverMember(member.Resolved, ctx); never != nil {
		return local, statements(throwNeverMember(never, ctx, local)), true
	}
	defer ctx.provingCopy(local, src)()
	saved := ctx.accessor
	ctx.accessor = local
	base := emitKeyedObjectParse(member.Resolved, ctx, local, false, compileParseChild)
	rtCode := applyParsePostConstraints(member.Resolved, ctx, base)
	ctx.accessor = saved
	return local, rtCode, rtCode.Type != CodeNS
}

// emitSubWrapUnwrap sets target to read, or to its value when read is a `[subIdx, value]` pair.
// Later throws name read.At(1): no arm is tried on a bare value.
func emitSubWrapUnwrap(ctx *EmitContext, slot parseSubWrapSlot, read, target *codenode.Accessor, present *codenode.Node) *codenode.Node {
	wrap := ctx.element("sw", read)
	index := wrap.At(0)
	unwrap := codenode.Code("const ", wrap, "=", read, ";if(Array.isArray(", wrap, ")&&", wrap, ".length===2&&typeof ", index, "==='number'){",
		"if(!Number.isInteger(", index, ")||", index, "<0||", index, ">="+strconv.Itoa(len(slot.mp.Candidates))+")", throwInvalidAt(ctx, "union", index),
		slot.subVar+"=", index, ";", target, "=", wrap.At(1), "}else{"+slot.subVar+"=-2}")
	if slot.mp.Required {
		return codenode.Wrap("let "+slot.subVar+"=-1;", unwrap, "")
	}
	return codenode.Code("let "+slot.subVar+"=-1;if(", present, "){", unwrap, "}")
}

func collectParseSubWrapSlots(ctx *EmitContext, layout FlatLayout) []parseSubWrapSlot {
	var subSlots []parseSubWrapSlot
	for _, mp := range layout.MergedProps {
		if !mp.NeedsDiscriminator {
			continue
		}
		candByID := make(map[string]int, len(mp.Candidates))
		for _, cand := range mp.Candidates {
			if cand.ChildRef != nil {
				candByID[cand.ChildRef.ID] = cand.WireIndex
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

func emitUnpackPositionalMerged(ctx *EmitContext, obj *codenode.Accessor, layout FlatLayout) (*codenode.Node, *codenode.Accessor, []parseSubWrapSlot) {
	src, holds := ctx.element("src", nil), obj
	subSlots := collectParseSubWrapSlots(ctx, layout)
	subByName := map[string]parseSubWrapSlot{}
	for _, slot := range subSlots {
		subByName[slot.mp.Name] = slot
	}
	var body codenode.Builder
	body.Add("const ", src, emptyCopy(ctx), ";")
	for _, mp := range layout.MergedProps {
		read, target := obj.At(mp.Place), src.Member(mp.Name, mp.IsSafeName)
		present := codenode.Code(read, "!==undefined&&", read, "!=="+mp.Placeholder)
		if slot, hasSub := subByName[mp.Name]; hasSub {
			body.Add(emitSubWrapUnwrap(ctx, slot, read, target, present))
			holds = holds.Replaced(mp.Name, read.At(1))
			continue
		}
		holds = holds.Replaced(mp.Name, read)
		if mp.Required {
			body.Add(target, "=", read, ";")
		} else {
			body.Add("if(", present, "){", target, "=", read, "}")
		}
	}
	src.Bind(holds)
	return body.Done(), src, subSlots
}

func unionMemberKeyAssertionOn(resolved *reflection.RunType, ctx *EmitContext, target *codenode.Accessor, assert func(*reflection.RunType, *EmitContext) *codenode.Node) *codenode.Node {
	saved := ctx.accessor
	ctx.accessor = target
	assertion := assert(resolved, ctx)
	ctx.accessor = saved
	return assertion
}

func emitParseUnionMemberKeyCheck(resolved *reflection.RunType, className string, ctx *EmitContext, src, parsed *codenode.Accessor) *codenode.Node {
	if !unionMemberTakesKeyAssertion(resolved, ctx) {
		return nil
	}
	throwUnless := func(assertion *codenode.Node) *codenode.Node {
		return codenode.Code("if(", codenode.Not(assertion), ")", throwInvalidAt(ctx, "union", src))
	}
	checkSrc := throwUnless(unionMemberKeyAssertionOn(resolved, ctx, src, strictWireKeyAssertion))
	if className == "" {
		return checkSrc
	}
	slot, refresh := classSerializerLookup(ctx, resolved.ID, className)
	var check codeBuilder
	check.node(refresh)
	check.whenSerializes(slot)
	check.text("{")
	check.node(throwUnless(unionMemberKeyAssertionOn(resolved, ctx, parsed, strictObjectKeyAssertion)))
	check.text("}else{")
	check.node(checkSrc)
	check.text("}")
	return check.done(CodeS).Node
}

func emitEnvelopedUnionParse(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	index, value := ctx.element("idx", v.At(0)), v.At(1)
	var body codeBuilder
	body.add("if(!Array.isArray(", v, ")||", v, ".length!==2)", throwInvalidAt(ctx, "union", v))
	body.add("const ", index, "=", v.At(0), ";switch(", index, "){")

	if len(layout.ObjectMembers) > 0 {
		objArm, ok := emitEnvelopedUnionObjectArm(ctx, v, layout, checkMemberKeys, strategy)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.add("case-1:{", objArm.Node, "break}")
	}

	for _, member := range layout.AtomicMembers {
		local, childRT, ok := compileParseChild(ctx, member.Ref, "el", value)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.text("case " + strconv.Itoa(member.WireIndex) + ":{")
		if childRT.IsEmpty() {
			body.add(v, "=", value, ";")
		} else {
			in := value
			if checkMemberKeys && unionMemberBearsKeys(member.Resolved) {
				in = ctx.element("in", value)
				body.add("const ", in, "=", value, ";")
			}
			body.letChild(local, in, childRT)
			if checkMemberKeys {
				body.node(emitParseUnionMemberKeyCheck(member.Resolved, member.ClassName, ctx, in, local))
			}
			body.add(v, "=", local, ";")
		}
		body.text("break}")
	}

	body.add("default:", unionIndexThrow(ctx, index), "}")
	return body.done(CodeS)
}

func emitEnvelopedUnionObjectArm(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) (RTCode, bool) {
	obj := ctx.element("obj", v.At(1))
	var body codeBuilder
	body.add("const ", obj, "=", v.At(1), ";")

	unwrap, src, subSlots := emitObjectSubUnwrap(ctx, obj, layout, strategy)
	if layout.PositionalMerged {
		body.add("if(!Array.isArray(", obj, ")||", obj, ".length!=="+strconv.Itoa(len(layout.MergedProps))+")", throwInvalidAt(ctx, "object", obj))
	} else {
		body.add("if(", codenode.Not(unknownKeysObjectGuard(obj)), ")", throwInvalidAt(ctx, "object", obj))
	}
	body.node(unwrap)

	if len(layout.ObjectMembers) == 1 {
		member := layout.ObjectMembers[0]
		defer ctx.proving(proven{at: src, kinds: jsonObject})()
		local, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", src, strategy)
		if !ok {
			return RTCode{}, false
		}
		body.letChild(local, src, childRT)
		if checkMemberKeys {
			body.node(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, src, local))
		}
		body.add(v, "=", local, ";")
		return body.done(CodeS), true
	}

	if layout.HasDiscriminant {
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, src, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{}, false
		}
		body.code(discCode)
		return body.done(CodeS), true
	}

	tryCode, ok := emitTryObjectMembersParse(ctx, v, src, layout, subSlots, checkMemberKeys, strategy)
	if !ok {
		return RTCode{}, false
	}
	body.code(tryCode)
	return body.done(CodeS), true
}

// emitObjectSubUnwrap unwraps the merged object obj, written as an array of its slots or by key.
func emitObjectSubUnwrap(ctx *EmitContext, obj *codenode.Accessor, layout FlatLayout, strategy parseStrategy) (*codenode.Node, *codenode.Accessor, []parseSubWrapSlot) {
	if layout.PositionalMerged {
		return emitUnpackPositionalMerged(ctx, obj, layout)
	}
	return emitKeyedSubUnwrap(ctx, obj, layout, strategy)
}

// emitKeyedSubUnwrap unwraps each keyed merged prop written `[subIdx, value]` into src.
func emitKeyedSubUnwrap(ctx *EmitContext, obj *codenode.Accessor, layout FlatLayout, strategy parseStrategy) (code *codenode.Node, src *codenode.Accessor, subSlots []parseSubWrapSlot) {
	subSlots = collectParseSubWrapSlots(ctx, layout)
	if len(subSlots) == 0 {
		return nil, obj, nil
	}
	src, holds := obj, obj
	var body codenode.Builder
	if strategy != parseStrategyMutate {
		// Avoid mutating the caller's object while unwrapping.
		src = ctx.element("src", nil)
		body.Add("const ", src, codenode.Annotation(ctx.AnyType(), false), "={...", obj, "};")
	}
	for _, slot := range subSlots {
		read, target := obj.Member(slot.mp.Name, slot.mp.IsSafeName), src.Member(slot.mp.Name, slot.mp.IsSafeName)
		body.Add(emitSubWrapUnwrap(ctx, slot, read, target, namedPropertyPresenceTest(slot.mp.Name, obj, read)))
		holds = holds.Replaced(slot.mp.Name, read.At(1))
	}
	if strategy == parseStrategyMutate {
		return body.Done(), holds, subSlots
	}
	src.Bind(holds)
	return body.Done(), src, subSlots
}

// Checks each declared sub-wrapped prop used member's candidate index: -1 absent, -2 written bare.
func memberSubWrapChecks(member *reflection.RunType, subSlots []parseSubWrapSlot, ctx *EmitContext) []string {
	if len(subSlots) == 0 {
		return nil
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
		checks = append(checks, slot.subVar+"===-1||"+slot.subVar+"==="+strconv.Itoa(expectedIdx))
	}
	return checks
}

// allGrouped holds when every check does, nil for none.
func allGrouped(checks []string) *codenode.Node {
	grouped := codenode.List{Separator: "&&"}
	for _, check := range checks {
		grouped.Add(codenode.Group(check))
	}
	return grouped.Done()
}

// src is known to be an object. Non-empty breakLabel embeds the switch in an outer union block; default falls through.
func emitDiscriminatedObjectMembersParse(ctx *EmitContext, v, src *codenode.Accessor, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, breakLabel string, strategy parseStrategy) (RTCode, bool) {
	var body codeBuilder
	body.add("switch(", layout.discAccessor(src), "){")
	for i, member := range layout.ObjectMembers {
		end := ctx.proving(proven{at: src, kinds: jsonObject, tag: layout.DiscName, tagValue: layout.DiscValues[i]})
		local, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", src, strategy)
		end()
		if !ok {
			return RTCode{}, false
		}
		body.text("case " + layout.DiscValues[i] + ":{")
		if subCheck := allGrouped(memberSubWrapChecks(member.Resolved, subSlots, ctx)); subCheck != nil {
			body.add("if(", codenode.Not(subCheck), ")", throwInvalidAt(ctx, "union", v))
		}
		body.letChild(local, src, childRT)
		if checkMemberKeys {
			body.node(emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, src, local))
		}
		body.add(v, "=", local, ";")
		if breakLabel != "" {
			body.text("break " + breakLabel + "}")
		} else {
			body.text("break}")
		}
	}
	if breakLabel == "" {
		body.add("default:", throwInvalidAt(ctx, "union", v))
	}
	body.text("}")
	return body.done(CodeS), true
}

//mion:every-kind TestKindHelpers_EveryKindHasARow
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

func emitParseUnionTryArm(ctx *EmitContext, v, src, local *codenode.Accessor, childRT RTCode, resolved *reflection.RunType, className string, checkMemberKeys bool, label string, probeMutate bool) RTCode {
	errVar := ctx.NextLocalVar("e")
	var block codeBuilder
	block.text("try{")
	preCheckedMemberKeys := false
	if probeMutate && resolved != nil && resolved.ID != "" {
		probeOp := "parseClone"
		if ctx.ChecksUnknownKeys() {
			probeOp = "parseCloneStrict"
		} else if ctx.ChecksUnionMemberKeys() {
			probeOp = "parseCloneUnionKeys"
		}
		probe := ctx.registerRTLookup(ctx.CrossFamilyVariantHash(probeOp) + "_" + resolved.ID)
		// Probe and check member keys before mutating so a failed arm never corrupts src for later arms.
		if checkMemberKeys {
			parsed := src
			if className != "" {
				parsed = ctx.element("pr", src)
				block.add("const ", parsed, "=")
			}
			block.add(probe, "?.fn(", src, ");", emitParseUnionMemberKeyCheck(resolved, className, ctx, src, parsed))
			preCheckedMemberKeys = true
		} else {
			block.add(probe, "?.fn(", src, ");")
		}
	}
	// `any`: a member that rebuilds its value (a Date from its string) reassigns a local the guard narrowed.
	block.add("let ", local, codenode.Annotation(ctx.AnyType(), false), "=", src, ";")
	block.code(fullStopCode(childRT))
	if checkMemberKeys && !preCheckedMemberKeys {
		block.node(emitParseUnionMemberKeyCheck(resolved, className, ctx, src, local))
	}
	block.add(v, "=", local, ";break "+label+"}catch("+errVar+"){if(!", ctx.utl(), ".isInvalid("+errVar+"))throw "+errVar+"}")
	return block.done(CodeS)
}

func emitTryObjectMembersParse(ctx *EmitContext, v, src *codenode.Accessor, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, strategy parseStrategy) (RTCode, bool) {
	label := ctx.NextLocalVar("u")
	arms, ok := emitTryObjectMemberArms(ctx, v, src, layout, subSlots, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{}, false
	}
	return statements(label+":{", arms.Node, throwInvalidAt(ctx, "union", v), "}"), true
}

func emitNonEnvelopedUnionParse(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout, checkMemberKeys bool, strategy parseStrategy) RTCode {
	if len(layout.AtomicMembers) == 0 && layout.HasDiscriminant {
		var guard codeBuilder
		unwrap, src, subSlots := emitObjectSubUnwrap(ctx, v, layout, strategy)
		if layout.PositionalMerged {
			guard.add("if(!Array.isArray(", v, ")||", v, ".length!=="+strconv.Itoa(len(layout.MergedProps))+")", throwInvalidAt(ctx, "union", v))
		} else {
			guard.add("if(", codenode.Not(unknownKeysObjectGuard(v)), ")", throwInvalidAt(ctx, "union", v))
		}
		guard.node(unwrap)
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, src, layout, subSlots, checkMemberKeys, "", strategy)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		guard.code(discCode)
		return guard.done(CodeS)
	}

	label := ctx.NextLocalVar("u")
	var body codeBuilder
	body.text(label + ":{")
	// nil for a member whose JSON is not its value.
	raw := make([]*reflection.RunType, len(layout.AtomicMembers))
	for i, member := range layout.AtomicMembers {
		if member.Arm.class == decodeRaw && member.ClassName == "" {
			raw[i] = member.Ref
		}
	}
	keepsAll, untried, ok := emitKeepsAllArms(ctx, v, v, raw, nil, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	body.node(keepsAll)
	atomicArms, ok := emitGroupedNonEnvelopedAtomics(ctx, v, layout.AtomicMembers, untried, len(layout.ObjectMembers) > 0, checkMemberKeys, label, strategy)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	body.code(atomicArms)

	if len(layout.ObjectMembers) > 0 {
		unwrap, src, subSlots := emitObjectSubUnwrap(ctx, v, layout, strategy)
		if layout.PositionalMerged {
			body.add("if(Array.isArray(", v, ")&&", v, ".length==="+strconv.Itoa(len(layout.MergedProps))+"){")
		} else {
			body.add("if(", unknownKeysObjectGuard(v), "){")
		}
		body.node(unwrap)
		if layout.HasDiscriminant {
			discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, src, layout, subSlots, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(discCode)
		} else {
			objArms, ok := emitTryObjectMemberArms(ctx, v, src, layout, subSlots, checkMemberKeys, label, strategy)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(objArms)
		}
		body.text("}")
	}

	body.add(throwInvalidAt(ctx, "union", v), "}")
	return body.done(CodeS)
}

func hasParsePostConstraints(rt *reflection.RunType, ctx *EmitContext) bool {
	return neverMember(rt, ctx) != nil || rt.FormatAnnotation != nil || overrideHashForTag(rt, "fmt") != "" || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 ||
		slices.ContainsFunc(rt.PropNames, func(names *reflection.RunType) bool { return !isNoopForValidate(names, ctx) })
}

// Full guard for JSON-identity atomics that need no try/catch or clone.
func directWireMatchGuard(rt *reflection.RunType, ctx *EmitContext) (wireGuard, bool) {
	if rt == nil || hasParsePostConstraints(rt, ctx) || parsedByUser(rt, ctx) {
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
	guard, _ := directBaseWireGuard(rt)
	return guard, guard != nil
}

// wirePreGuard is a member's cheap pre-filter, so non-matching values skip try/catch; nil when it would filter nothing.
func wirePreGuard(kinds jsonKinds, v *codenode.Accessor) *codenode.Node {
	switch kinds {
	case 0, jsonEveryKind:
		return nil
	case jsonObject:
		return unknownKeysObjectGuard(v)
	}
	return jsonKindsGuard(kinds, v)
}

// bareMayDropKey: a shared prop is written bare, and one candidate may drop a key of another.
func (layout FlatLayout) bareMayDropKey(ctx *EmitContext) bool {
	return slices.ContainsFunc(layout.MergedProps, func(mp FlatMergedProp) bool {
		for i, one := range mp.Candidates {
			for j, other := range mp.Candidates {
				if i != j && mp.shareWire(i, j) && mayDropKeyOf(one.ChildRef, other.ChildRef, ctx) {
					return true
				}
			}
		}
		return false
	})
}

// emitKeepsAllArms tries a member before its turn when an earlier one would drop a key of src and it drops none.
// untried tests, per member that has such an arm, that the arm did not run: a second try would double per level.
func emitKeepsAllArms(ctx *EmitContext, v, src *codenode.Accessor, members []*reflection.RunType, guard func(member int) *codenode.Node, checkMemberKeys bool, label string, strategy parseStrategy) (arms *codenode.Node, untried map[int]string, ok bool) {
	// Only a clone drops keys: mutate keeps src, compact numbers such members, and a key check refuses them.
	if strategy != parseStrategyClone || checkMemberKeys || ctx.ChecksUnknownKeys() {
		return nil, nil, true
	}
	var out codeBuilder
	untried = map[int]string{}
	for i, member := range members {
		var earlierDrops []*codenode.Node
		tests := make([]*codenode.Node, 2)
		for j, other := range members {
			if i == j || member == nil || other == nil {
				continue
			}
			if j < i && mayDropKeyOf(other, member, ctx) {
				earlierDrops = append(earlierDrops, dropsKeyOf(other, member, ctx, src))
			}
			if mayDropKeyOf(member, other, ctx) {
				tests = append(tests, codenode.Not(dropsKeyOf(member, other, ctx, src)))
			}
		}
		if len(earlierDrops) == 0 {
			continue
		}
		if guard != nil {
			tests[0] = guard(i)
		}
		tests[1] = codenode.Group(anyTest(earlierDrops))
		local, parsed, compiled := compileParseChild(ctx, member, "el", src)
		if !compiled {
			return nil, nil, false
		}
		tried := ctx.NextLocalVar("tried")
		untried[i] = "!" + tried
		out.add("let "+tried+"=false;if(", allOf(tests...), "){"+tried+"=true;",
			emitParseUnionTryArm(ctx, v, src, local, parsed, ctx.ResolveRef(member), "", false, label, false).Node, "}")
	}
	return out.done(CodeS).Node, untried, true
}
