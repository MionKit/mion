package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
func emitTypedCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v string) (wireRead, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireLooseFallbackCode(v, ctx, func(tmp string) RTCode {
			return emitCompactObjectParse(rt, ctx, tmp, compileParseChild)
		})
	}
	build, ok := emitTypedCompactObjectBuildCode(rt, ctx, v, slots, func(child *reflection.RunType, accessor string) (wireRead, bool) {
		return compileTypedWireParseChild(ctx, child, accessor)
	})
	if !ok {
		return wireRead{}, false
	}
	guard := "if (!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(slots)) + ") " + throwInvalidAt("object", v)
	return wireRead{prologue: codenode.Wrap(guard, build.prologue, ""), value: build.value}, true
}

// emitTypedCompactObjectBuild prints emitTypedCompactObjectBuildCode, for the typed restore walk still on text.
func emitTypedCompactObjectBuild(rt *reflection.RunType, ctx *EmitContext, v string, slots []compactDeclaredSlot, child func(*reflection.RunType, string) (string, string, bool)) (string, string, bool) {
	build, ok := emitTypedCompactObjectBuildCode(rt, ctx, v, slots, textWireChild(child))
	return build.prologue.Src(), build.value.Src(), ok
}

// emitTypedCompactObjectBuildCode builds T_<id> from the slots of v, already an array; child gives a slot's read.
func emitTypedCompactObjectBuildCode(rt *reflection.RunType, ctx *EmitContext, v string, slots []compactDeclaredSlot, child func(*reflection.RunType, string) (wireRead, bool)) (wireRead, bool) {
	rVar := ctx.NextLocalVar("r")
	var body, optWrites codeBuilder
	var reqEntries []RTCode
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		if slot.optional {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(slot.childRef, elVar, ctx)
			read, ok := child(slot.childRef, elVar)
			if !ok {
				return wireRead{}, false
			}
			dst := propertyAccessor(rVar, slot.name, slot.isSafeName)
			optWrites.text("{const " + elVar + " = " + accessor + ";if (" + elVar + " !== " + slot.placeholder + " && " + elVar + " !== undefined) {")
			optWrites.writeRead(read, dst+" = ", slot.childRef, ";}}", ctx)
			continue
		}
		read, ok := child(slot.childRef, accessor)
		if !ok {
			return wireRead{}, false
		}
		body.nodes.Node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValueCode(slot.childRef, read.value, ctx), "", CodeE))
	}
	body.text("const " + rVar + restoreShapeTypeAnn(rt, ctx, true) + " = {")
	body.code(joinedCodes(reqEntries, ","))
	body.text("}" + restoreShapeInitCast(rt, ctx, true) + ";")
	body.code(optWrites.done(CodeS))
	return wireRead{prologue: body.nodes.Done(), value: textExpr(rVar)}, true
}
