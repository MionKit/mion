package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emitTypedCompactObjectRestore rebuilds T_<id> from its C_<id> positional array, each slot read by index.
func emitTypedCompactObjectRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	slots := collectCompactDeclaredSlots(rt, ctx)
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
	build, ok := emitTypedCompactObjectBuildCode(rt, ctx, v, slots, compileTypedWireParseChild)
	if !ok {
		return wireRead{}, false
	}
	return checkedRead(codenode.Code("if(!", isArray(v), "||", v, ".length!=="+strconv.Itoa(len(slots))+")", throwInvalidAt(ctx, "object", v), build.prologue),
		build.value)
}

// emitTypedCompactObjectBuildCode builds T_<id> from the slots of v, already an array.
func emitTypedCompactObjectBuildCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, slots []compactDeclaredSlot, child typedChildReader) (wireRead, bool) {
	result := ctx.element("r", v)
	var body, optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		accessor := v.At(slot.place)
		if slot.writtenLate() {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			read, ok := child(ctx, slot.childRef, local)
			if !ok {
				return wireRead{}, false
			}
			optWrites.add("{const ", local, "=", accessor, ";if(", local, "!=="+slot.placeholder+"&&", local, "!==undefined){")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), "="), slot.childRef, "}}", ctx)
			continue
		}
		read, ok := wireRead{}, false
		if slot.optional {
			read, ok = typedSlotRead(slot, accessor, slot.positionalRead(accessor), child, ctx)
		} else {
			read, ok = child(ctx, slot.childRef, accessor)
		}
		if !ok {
			return wireRead{}, false
		}
		body.node(read.prologue)
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, read.value, ctx)))
	}
	writes := optWrites.done(CodeS).Node
	declared, value := readRestored(result, reqEntries, rt, ctx, writes == nil)
	body.add(declared, writes)
	return checkedRead(body.nodes.Done(), value)
}
