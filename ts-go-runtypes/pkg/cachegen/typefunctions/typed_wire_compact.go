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
func emitTypedCompactObjectRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireRestoreFallback(v, ctx, func(tmp *codenode.Accessor) RTCode {
			return emitObjectCompactFromJson(rt, ctx, tmp)
		})
	}
	build, ok := emitTypedCompactObjectBuildCode(rt, ctx, v, slots, safeChildRead)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	build.value = typedClassResultCode(rt, ctx, build.value)
	return arrayRestoreBlock(v, "object", build, ctx)
}

// emitTypedCompactObjectParse checks and rebuilds T_<id> from its C_<id> positional array, as emitCompactObjectParse.
func emitTypedCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	if !typedCompactSlotsTypeable(slots) {
		return emitTypedWireLooseFallbackCode(v, ctx, func(tmp *codenode.Accessor) RTCode {
			return emitCompactObjectParse(rt, ctx, tmp, compileParseChild)
		})
	}
	build, ok := emitTypedCompactObjectBuildCode(rt, ctx, v, slots, compileTypedWireParseChild)
	if !ok {
		return wireRead{}, false
	}
	return checkedRead(codenode.Code("if (!", isArray(v), " || ", v, ".length !== "+strconv.Itoa(len(slots))+") ", throwInvalidAt("object", v), build.prologue),
		build.value)
}

// emitTypedCompactObjectBuildCode builds T_<id> from the slots of v, already an array.
func emitTypedCompactObjectBuildCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, slots []compactDeclaredSlot, child typedChildReader) (wireRead, bool) {
	result := ctx.element("r", v)
	var body, optWrites codeBuilder
	var reqEntries []RTCode
	for pos, slot := range slots {
		accessor := v.At(pos)
		if slot.optional {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			read, ok := child(ctx, slot.childRef, local)
			if !ok {
				return wireRead{}, false
			}
			optWrites.add("{const ", local, " = ", accessor, ";if (", local, " !== "+slot.placeholder+" && ", local, " !== undefined) {")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), " = "), slot.childRef, ";}}", ctx)
			continue
		}
		read, ok := child(ctx, slot.childRef, accessor)
		if !ok {
			return wireRead{}, false
		}
		body.node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, read.value, ctx), "", CodeE))
	}
	body.add("const ", result, restoreShapeTypeAnn(rt, ctx, true)+" = {", joinedCodes(reqEntries, ",").Node, "}"+restoreShapeInitCast(rt, ctx, true)+";",
		optWrites.done(CodeS).Node)
	return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, true
}
