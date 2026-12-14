package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedCompactSlotsTypeable: a required guarded slot keeps the absent marker as its value, which no T_<id> holds.
func typedCompactSlotsTypeable(slots []compactDeclaredSlot) bool {
	for _, slot := range slots {
		if slot.nonEnumerable && !slot.optional {
			return false
		}
	}
	return true
}

// emitTypedCompactObjectRestore rebuilds T_<id> from its C_<id> positional array, each slot read by index.
func emitTypedCompactObjectRestore(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireRestoreFallback(v, ctx, func(tmp string) RTCode {
			return emitObjectCompactFromJson(rt, ctx, tmp)
		})
	}
	rVar := ctx.NextLocalVar("r")
	var reqEntries []string
	var optWrites strings.Builder
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			expr, ok := safeChildExpr(slot.childRef, elVar, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== undefined && " + elVar + " !== " + slot.placeholder + ") {" + dst + " = " + brandValue(slot.childRef, expr, ctx) + ";}}")
			continue
		}
		expr, ok := safeChildExpr(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, expr, ctx))
	}
	var body strings.Builder
	body.WriteString("if (Array.isArray(" + v + ")) {")
	body.WriteString("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreShapeInitCast(rt, ctx, true) + ";")
	body.WriteString(optWrites.String())
	body.WriteString("return " + typedClassResult(rt, ctx, rVar) + ";}")
	body.WriteString(throwInvalidAt("object", v))
	return RTCode{Code: body.String(), Type: CodeRB}
}

// emitTypedCompactObjectParse checks and rebuilds T_<id> from its C_<id> positional array, as emitCompactObjectParse.
func emitTypedCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireLooseFallback(v, ctx, func(tmp string) RTCode {
			return emitCompactObjectParse(rt, ctx, tmp, compileParseChild)
		})
	}
	rVar := ctx.NextLocalVar("r")
	var body, reqPrologue, optWrites strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(slots)) + ") " + throwInvalidAt("object", v))
	var reqEntries []string
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, elVar)
			if !ok {
				return "", "", false
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== " + slot.placeholder + " && " + elVar + " !== undefined) {" + childPrologue + dst + " = " + brandValue(slot.childRef, childExpr, ctx) + ";}}")
			continue
		}
		childPrologue, childExpr, ok := compileTypedWireParseChild(ctx, slot.childRef, accessor)
		if !ok {
			return "", "", false
		}
		reqPrologue.WriteString(childPrologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, childExpr, ctx))
	}
	body.WriteString(reqPrologue.String())
	body.WriteString("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreShapeInitCast(rt, ctx, true) + ";")
	body.WriteString(optWrites.String())
	return body.String(), rVar, true
}
