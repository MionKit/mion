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
	build, rVar, ok := emitTypedCompactObjectBuild(rt, ctx, v, slots, func(child *reflection.RunType, accessor string) (string, string, bool) {
		expr, ok := safeChildExpr(child, accessor, ctx)
		return "", expr, ok
	})
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: "if (Array.isArray(" + v + ")) {" + build + "return " + typedClassResult(rt, ctx, rVar) + ";}" + throwInvalidAt("object", v), Type: CodeRB}
}

// emitTypedCompactObjectParse checks and rebuilds T_<id> from its C_<id> positional array, as emitCompactObjectParse.
func emitTypedCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) (string, string, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireLooseFallback(v, ctx, func(tmp string) RTCode {
			return emitCompactObjectParse(rt, ctx, tmp, compileParseChild)
		})
	}
	build, rVar, ok := emitTypedCompactObjectBuild(rt, ctx, v, slots, func(child *reflection.RunType, accessor string) (string, string, bool) {
		return compileTypedWireParseChild(ctx, child, accessor)
	})
	if !ok {
		return "", "", false
	}
	return "if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(slots)) + ") " + throwInvalidAt("object", v) + build, rVar, true
}

// emitTypedCompactObjectBuild builds the typed T_<id> literal from the slots of v, already known to be an array;
// child returns a slot's prologue and value expression.
func emitTypedCompactObjectBuild(rt *reflection.RunType, ctx *EmitContext, v string, slots []compactDeclaredSlot, child func(*reflection.RunType, string) (string, string, bool)) (string, string, bool) {
	rVar := ctx.NextLocalVar("r")
	var reqPrologue, optWrites strings.Builder
	var reqEntries []string
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			prologue, expr, ok := child(slot.childRef, elVar)
			if !ok {
				return "", "", false
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			optWrites.WriteString("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== " + slot.placeholder + " && " + elVar + " !== undefined) {" + prologue + dst + " = " + brandValue(slot.childRef, expr, ctx) + ";}}")
			continue
		}
		prologue, expr, ok := child(slot.childRef, accessor)
		if !ok {
			return "", "", false
		}
		reqPrologue.WriteString(prologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, expr, ctx))
	}
	return reqPrologue.String() + "const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreShapeInitCast(rt, ctx, true) + ";" + optWrites.String(), rVar, true
}
