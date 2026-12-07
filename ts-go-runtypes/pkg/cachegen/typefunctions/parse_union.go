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

// emitUnionParse emits fused wire decode + validate for KindUnion in clone mode, reusing buildFlatLayout
// so non-enveloped and enveloped wire shapes match prepareForJson and restoreFromJson.
func emitUnionParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	layout := buildFlatLayout(rt, ctx)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeNS}
	}
	checkMemberKeys := ctx.ChecksUnionMemberKeys() && layoutChecksMemberKeys(layout)
	if layout.AtomicNeedsTuple {
		return emitEnvelopedUnionParse(ctx, v, layout, checkMemberKeys)
	}
	return emitNonEnvelopedUnionParse(ctx, v, layout, checkMemberKeys)
}

func layoutChecksMemberKeys(layout FlatLayout) bool {
	keyBearing := 0
	for _, member := range layout.AtomicMembers {
		if member.Resolved != nil && unionMemberBearsKeys(member.Resolved) {
			keyBearing++
			if keyBearing > 1 {
				return true
			}
		}
	}
	for _, member := range layout.ObjectMembers {
		if member.Resolved != nil && unionMemberBearsKeys(member.Resolved) {
			keyBearing++
			if keyBearing > 1 {
				return true
			}
		}
	}
	return false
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
		return decl + ";if (" + csVar + " && " + csVar + ".serialize) {if (!(" + assertionParsed + ")) throw utl.validationError('union');} else {if (!(" + assertionSrc + ")) throw utl.validationError('union');}"
	}
	return "if (!(" + assertionSrc + ")) throw utl.validationError('union');"
}

func emitEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool) RTCode {
	idxVar := ctx.NextLocalVar("idx")
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== 2 || typeof " + v + "[0] !== 'number') throw utl.serializationError('union');")
	body.WriteString("const " + idxVar + " = " + v + "[0];")
	body.WriteString("switch (" + idxVar + ") {")

	if len(layout.ObjectMembers) > 0 {
		objArm, ok := emitEnvelopedUnionObjectArm(ctx, v, layout, checkMemberKeys)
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

	body.WriteString("default: throw utl.serializationError('union');}")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitEnvelopedUnionObjectArm(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool) (string, bool) {
	objVar := ctx.NextLocalVar("obj")
	var body strings.Builder
	body.WriteString("const " + objVar + " = " + v + "[1];")
	body.WriteString("if (!(" + unknownKeysObjectGuard(objVar) + ")) throw utl.serializationError('object');")

	srcVar := objVar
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

	if len(subSlots) > 0 {
		// Unwrap into a shallow copy so clone mode never mutates the caller's v[1].
		srcVar = ctx.NextLocalVar("src")
		body.WriteString("const " + srcVar + " = {..." + objVar + "};")
		for _, slot := range subSlots {
			accessor := propertyAccessor(objVar, slot.mp.Name, slot.mp.IsSafeName)
			dst := propertyAccessor(srcVar, slot.mp.Name, slot.mp.IsSafeName)
			swVar := ctx.NextLocalVar("sw")
			maxIdx := strconv.Itoa(len(slot.mp.Candidates))
			unwrap := "const " + swVar + " = " + accessor + ";" +
				"if (!Array.isArray(" + swVar + ") || " + swVar + ".length !== 2 || typeof " + swVar + "[0] !== 'number' || !Number.isInteger(" + swVar + "[0]) || " + swVar + "[0] < 0 || " + swVar + "[0] >= " + maxIdx + ") throw utl.serializationError('union');" +
				slot.subVar + " = " + swVar + "[0];" +
				dst + " = " + swVar + "[1];"
			body.WriteString("let " + slot.subVar + " = -1;")
			if slot.mp.Required {
				body.WriteString(unwrap)
			} else {
				body.WriteString("if (" + namedPropertyPresenceTest(slot.mp.Name, objVar, accessor) + ") {" + unwrap + "}")
			}
		}
	}

	if len(layout.ObjectMembers) == 1 {
		member := layout.ObjectMembers[0]
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return "", false
		}
		if subCheck := memberSubWrapCheck(member.Resolved, subSlots, ctx); subCheck != "" {
			body.WriteString("if (!(" + subCheck + ")) throw utl.serializationError('union');")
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
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, srcVar, layout, subSlots, checkMemberKeys, "")
		if !ok {
			return "", false
		}
		body.WriteString(discCode)
		return body.String(), true
	}

	tryCode, ok := emitTryObjectMembersParse(ctx, v, srcVar, layout.ObjectMembers, subSlots, checkMemberKeys)
	if !ok {
		return "", false
	}
	body.WriteString(tryCode)
	return body.String(), true
}

// memberSubWrapCheck builds a JS boolean ensuring every sub-wrapped merged prop that `member` declares
// arrived with `member`'s own candidate index (or was absent, `-1`).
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

// emitDiscriminatedObjectMembersParse emits an O(1) switch on the detected literal discriminant.
// When breakLabel is empty, member errors propagate directly; when non-empty (inside an outer union block),
// it breaks to breakLabel on match and lets outer handling run on default.
func emitDiscriminatedObjectMembersParse(ctx *EmitContext, v, srcVar string, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, breakLabel string) (string, bool) {
	discAccessor := layout.discAccessor(srcVar)
	var body strings.Builder
	body.WriteString("switch (" + discAccessor + ") {")
	for i, member := range layout.ObjectMembers {
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return "", false
		}
		body.WriteString("case " + layout.DiscValues[i] + ": {")
		if subCheck := memberSubWrapCheck(member.Resolved, subSlots, ctx); subCheck != "" {
			body.WriteString("if (!(" + subCheck + ")) throw utl.serializationError('union');")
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
		body.WriteString("default: throw utl.serializationError('union');")
	}
	body.WriteString("}")
	return body.String(), true
}

func emitTryObjectMembersParse(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool) (string, bool) {
	label := ctx.NextLocalVar("u")
	veVar := ctx.NextLocalVar("ve")
	var body strings.Builder
	body.WriteString("let " + veVar + " = false;")
	body.WriteString(label + ": {")
	for _, member := range members {
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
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
		errVar := ctx.NextLocalVar("e")
		tryBlock := "try {let " + elVar + " = " + srcVar + ";" + terminated(childRT.Code)
		if checkMemberKeys {
			tryBlock += emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, srcVar, elVar)
		}
		tryBlock += v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (" + errVar + " && " + errVar + ".name === 'ValidationError') " + veVar + " = true; else if (!(" + errVar + " && " + errVar + ".name === 'SerializationError')) throw " + errVar + ";}"
		if len(guards) > 0 {
			body.WriteString("if (" + strings.Join(guards, " && ") + ") {" + tryBlock + "}")
		} else {
			body.WriteString(tryBlock)
		}
	}
	body.WriteString("if (" + veVar + ") throw utl.validationError('union'); throw utl.serializationError('union');}")
	return body.String(), true
}

func emitNonEnvelopedUnionParse(ctx *EmitContext, v string, layout FlatLayout, checkMemberKeys bool) RTCode {
	// Pure discriminated object union with no atomic members needs no try/catch or label.
	if len(layout.AtomicMembers) == 0 && layout.HasDiscriminant {
		discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, v, layout, nil, checkMemberKeys, "")
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{
			Code: "if (!(" + unknownKeysObjectGuard(v) + ")) throw utl.serializationError('union');" + discCode,
			Type: CodeS,
		}
	}

	label := ctx.NextLocalVar("u")
	veVar := ctx.NextLocalVar("ve")
	needsVe := false
	var arms strings.Builder

	for _, member := range layout.AtomicMembers {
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
		needsVe = true
		errVar := ctx.NextLocalVar("e")
		tryBlock := "try {let " + elVar + " = " + v + ";" + terminated(childRT.Code)
		if checkMemberKeys {
			tryBlock += emitParseUnionMemberKeyCheck(member.Resolved, member.ClassName, ctx, v, elVar)
		}
		tryBlock += v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (" + errVar + " && " + errVar + ".name === 'ValidationError') " + veVar + " = true; else if (!(" + errVar + " && " + errVar + ".name === 'SerializationError')) throw " + errVar + ";}"
		if wireGuard := atomicWirePreGuard(member.Resolved, v); wireGuard != "" {
			arms.WriteString("if (" + wireGuard + ") {" + tryBlock + "}")
		} else {
			arms.WriteString(tryBlock)
		}
	}

	if len(layout.ObjectMembers) > 0 {
		arms.WriteString("if (" + unknownKeysObjectGuard(v) + ") {")
		if layout.HasDiscriminant {
			discCode, ok := emitDiscriminatedObjectMembersParse(ctx, v, v, layout, nil, checkMemberKeys, label)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			arms.WriteString(discCode)
		} else {
			needsVe = true
			for _, member := range layout.ObjectMembers {
				elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
				if !ok {
					return RTCode{Code: "", Type: CodeNS}
				}
				errVar := ctx.NextLocalVar("e")
				tryBlock := "try {let " + elVar + " = " + v + ";" + terminated(childRT.Code)
				if checkMemberKeys {
					tryBlock += emitParseUnionMemberKeyCheck(member.Resolved, "", ctx, v, elVar)
				}
				tryBlock += v + " = " + elVar + "; break " + label + ";} catch (" + errVar + ") {if (" + errVar + " && " + errVar + ".name === 'ValidationError') " + veVar + " = true; else if (!(" + errVar + " && " + errVar + ".name === 'SerializationError')) throw " + errVar + ";}"
				if gate := looseCheckGate(member.Resolved, ctx, v); gate != "" {
					arms.WriteString("if (" + gate + ") {" + tryBlock + "}")
				} else {
					arms.WriteString(tryBlock)
				}
			}
		}
		arms.WriteString("}")
	}

	var body strings.Builder
	if needsVe {
		body.WriteString("let " + veVar + " = false;")
	}
	body.WriteString(label + ": {")
	body.WriteString(arms.String())
	if needsVe {
		body.WriteString("if (" + veVar + ") throw utl.validationError('union');")
	}
	body.WriteString("throw utl.serializationError('union');}")
	return RTCode{Code: body.String(), Type: CodeS}
}

func hasParsePostConstraints(rt *reflection.RunType) bool {
	return rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
}

// directWireMatchGuard returns a JS boolean that completely validates a JSON-identity atomic member
// without needing a try/catch or clone.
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

// atomicWirePreGuard returns a cheap wire-type pre-filter so non-matching values skip try/catch.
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
