package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedWireUnionLayout reports whether a typed-input union decodes member by member (typed-union-arms).
func typedWireUnionLayout(rt *reflection.RunType, ctx *EmitContext) (FlatLayout, bool) {
	if !ctx.Profile().TypedUnionArms() || ctx.ChecksUnionMemberKeys() {
		return FlatLayout{}, false
	}
	layout := wireUnionOf(rt, ctx, ctx.wireForm())
	// The compact wire merges object members into one record or array, so no member arm reads its own shape.
	if ctx.wireForm() == wireCompact && len(layout.ObjectMembers) > 0 {
		return FlatLayout{}, false
	}
	layout.reportUndiscriminatedScriptcUnion(rt, ctx)
	if !layout.typedObjectArms(ctx) || (len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0) {
		return FlatLayout{}, false
	}
	for _, mp := range layout.MergedProps {
		if len(mp.Candidates) > 1 && !(layout.HasDiscriminant && mp.Name == layout.DiscName) {
			return FlatLayout{}, false
		}
	}
	if layout.NeedsDiscriminator {
		return layout, true
	}
	for _, member := range layout.AtomicMembers {
		if _, direct := typedRawArmGuard(member, ctx, "v"); direct {
			continue
		}
		// Read by its JSON kind: no other bare member may share it, and an object or array is not told apart.
		if member.Arm.kinds&(jsonArray|jsonObject) != 0 || bareKindShared(layout, member) {
			return FlatLayout{}, false
		}
	}
	return layout, true
}

// typedRawArmGuard is a raw member's own value test, direct when the arm returns the wire as is.
func typedRawArmGuard(member FlatAtomic, ctx *EmitContext, wire string) (*codenode.Node, bool) {
	if member.Arm.class != decodeRaw {
		return nil, false
	}
	guard, ok := directWireMatchGuard(member.Resolved, ctx, wire)
	return guard, ok && guard != nil
}

// bareKindShared reports another member writing one of member's JSON kinds.
func bareKindShared(layout FlatLayout, member FlatAtomic) bool {
	for _, other := range layout.AtomicMembers {
		if other.OriginalIndex != member.OriginalIndex && other.Arm.kinds&member.Arm.kinds != 0 {
			return true
		}
	}
	return false
}

// typedBareArmGuard tests a bare member's wire: its own value test when it has a direct one, else its JSON kind.
func typedBareArmGuard(member FlatAtomic, ctx *EmitContext, wire string) *codenode.Node {
	if guard, direct := typedRawArmGuard(member, ctx, wire); direct {
		return guard
	}
	return jsonKindsGuard(member.Arm.kinds, codenode.Raw(wire))
}

// bindBareObjectWire binds the bare object members' wire beside scalar members to a local typed without the scalars:
// scriptc reads no field of a union that still holds one.
func bindBareObjectWire(rt *reflection.RunType, wire string, layout FlatLayout, ctx *EmitContext) (string, string) {
	if len(layout.AtomicMembers) == 0 {
		return wire, ""
	}
	obj := ctx.NextLocalVar("obj")
	setWireLocalType(rt, obj, "Exclude<%s, string | number | boolean | null>", ctx)
	ann := ""
	if typeRef := wireTypeRefOf(rt, ctx); typeRef != "" {
		ann = ctx.walker.tsAnn(": Exclude<" + typeRef + ", string | number | boolean | null>")
	}
	return obj, "const " + obj + ann + " = " + wire + ";"
}

// withMergedView marks view as a merged wire record while emit runs.
func withMergedView[Result any](ctx *EmitContext, view string, emit func() (Result, bool)) (Result, bool) {
	if ctx.walker.mergedViews == nil {
		ctx.walker.mergedViews = map[string]bool{}
	}
	ctx.walker.mergedViews[view] = true
	defer delete(ctx.walker.mergedViews, view)
	return emit()
}

// requiredReadAccessor reads a required member prop; off a merged record view it adds a TS-only `!`, or a cast to the
// prop's wire type when that may be `null`, as scriptc throws on a non-null assertion past a `null`.
func requiredReadAccessor(v string, accessor string, prop *reflection.RunType, ctx *EmitContext) string {
	if ctx.walker == nil || !ctx.walker.mergedViews[v] {
		return accessor
	}
	if jsonKindsVisitor(prop, ctx, ctx.wireForm())&jsonNull != 0 {
		if ref := wireTypeRefOf(prop, ctx); ref != "" {
			return accessor + ctx.walker.tsAnn(" as "+ref)
		}
	}
	return accessor + ctx.walker.tsAnn("!")
}

// bindUnionWire names a non-identifier wire once: TS narrows `x[0] === n` only on a stable reference.
func bindUnionWire(v string, ctx *EmitContext, body *codeBuilder) string {
	if isSimpleIdentifier(v) {
		return v
	}
	bound := ctx.NextLocalVar("uw")
	body.text("const " + bound + " = " + v + ";")
	return bound
}

// emitTypedWireUnionParseArms reads bare members by their test, or narrows the `[index, value]` pairs on their index
// alone: scriptc reads no `length` on a tuple union. A native wire is already shaped by its type.
func emitTypedWireUnionParseArms(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) (wireRead, bool) {
	var body codeBuilder
	resVar := ctx.NextLocalVar("ur")
	label := ctx.NextLocalVar("ul")
	body.text("let " + resVar + ctx.walker.tsAnn(": "+TypeRef(rt.ID)) + ";")
	wire := bindUnionWire(v, ctx, &body)
	body.text(label + ": {")
	objectArms := func(obj string) (RTCode, bool) {
		return withMergedView(ctx, obj, func() (RTCode, bool) {
			var arms codeBuilder
			for i, member := range layout.ObjectMembers {
				memberObj, bind := narrowObjectMember(ctx, obj, member, layout)
				var read wireRead
				var ok bool
				ctx.walker.inlineFrame(member.Resolved, func() { read, ok = emitTypedWireParseExpr(member.Resolved, ctx, memberObj) })
				if !ok {
					return RTCode{}, false
				}
				if layout.HasDiscriminant {
					arms.text("if (" + layout.discAccessor(codenode.Raw(obj)).Text() + " === " + layout.DiscValues[i] + ") {")
				}
				arms.text(bind)
				arms.writeRead(read, resVar+" = ", nil, "; break "+label+";", ctx)
				if layout.HasDiscriminant {
					arms.text("}")
				}
			}
			return arms.done(CodeS), true
		})
	}
	// Built before the payload bind: the caller binds elVar only when the arm's print reads it.
	arm := func(read wireRead, ref *reflection.RunType) RTCode {
		var write codeBuilder
		write.writeRead(read, resVar+" = ", ref, "; break "+label+";", ctx)
		return write.done(CodeS)
	}
	if layout.NeedsDiscriminator {
		body.text("if (!Array.isArray(" + wire + ")) " + throwInvalidAt("union", wire))
		idxVar := ctx.NextLocalVar("idx")
		body.text("const " + idxVar + " = " + wire + "[0];")
		for _, member := range layout.AtomicMembers {
			elVar := ctx.NextLocalVar("el")
			// A hoisted child fn takes the narrowed payload as a param, so it carries the member's own wire type.
			bindWireLocal(member.Ref, elVar, ctx)
			read, ok := compileTypedWireParseChild(ctx, member.Ref, elVar)
			if !ok {
				return wireRead{}, false
			}
			memberArm := arm(read, member.Ref)
			body.text("if (" + wire + "[0] === " + strconv.Itoa(member.OriginalIndex) + ") {" + unionPairLengthCheck(wire) + bindArmPayload(elVar, wire, memberArm.Src()))
			body.code(memberArm)
			body.text("}")
		}
		if len(layout.ObjectMembers) > 0 {
			objVar := ctx.NextLocalVar("obj")
			setWireLocalType(rt, objVar, "Extract<%s, [-1, object]>[1]", ctx)
			arms, ok := objectArms(objVar)
			if !ok {
				return wireRead{}, false
			}
			body.text("if (" + wire + "[0] === -1) {" + unionPairLengthCheck(wire) + "const " + objVar + " = " + wire + "[1];")
			body.node(objectWireGuard(objVar))
			body.code(arms)
			body.text(throwInvalidAt("union", objVar) + "}")
		}
		body.text(unionIndexThrow(idxVar) + "}")
		return wireRead{prologue: body.nodes.Done(), value: textExpr(resVar)}, true
	}
	for _, member := range layout.AtomicMembers {
		guard := typedBareArmGuard(member, ctx, wire)
		if _, direct := typedRawArmGuard(member, ctx, wire); direct {
			body.ifNode(guard)
			body.writeRead(wireRead{value: textExpr(rawArmValue(member, wire))}, "{"+resVar+" = ", member.Ref, "; break "+label+";}", ctx)
			continue
		}
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		read, ok := compileTypedWireParseChild(ctx, member.Ref, elVar)
		if !ok {
			return wireRead{}, false
		}
		memberArm := arm(read, member.Ref)
		body.ifNode(guard)
		body.text("{" + bindBarePayload(elVar, wire, memberArm.Src()))
		body.code(memberArm)
		body.text("}")
	}
	if len(layout.ObjectMembers) > 0 {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := objectArms(obj)
		if !ok {
			return wireRead{}, false
		}
		body.add("if (", unknownKeysObjectGuard(codenode.Raw(wire)), ") {"+bind)
		body.code(arms)
		body.text("}")
	}
	body.text(throwInvalidAt("union", wire) + "}")
	return wireRead{prologue: body.nodes.Done(), value: textExpr(resVar)}, true
}

// emitTypedWireUnionRestoreArms restores a typed union wire, returning each member from its own arm: bare members by
// their test, or the `[index, value]` pairs by index.
func emitTypedWireUnionRestoreArms(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if layout.RoundTripsRaw {
		// The wire round-trips raw, so it already is the value.
		return RTCode{Type: CodeS}
	}
	var body codeBuilder
	wire := bindUnionWire(v, ctx, &body)
	if layout.NeedsDiscriminator {
		body.text("if (!Array.isArray(" + wire + ")) " + throwInvalidAt("union", wire))
		idxVar := ctx.NextLocalVar("idx")
		body.text("const " + idxVar + " = " + wire + "[0];")
		for _, member := range layout.AtomicMembers {
			elVar := ctx.NextLocalVar("el")
			bindWireLocal(member.Ref, elVar, ctx)
			value, ok := safeChildCode(member.Ref, elVar, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			arm := wrapped("return ", brandValue(member.Ref, value, ctx), ";", CodeRB)
			body.text("if (" + wire + "[0] === " + strconv.Itoa(member.OriginalIndex) + ") {" + unionPairLengthCheck(wire) + bindArmPayload(elVar, wire, arm.Src()))
			body.code(arm)
			body.text("}")
		}
		if len(layout.ObjectMembers) > 0 {
			objVar := ctx.NextLocalVar("obj")
			arms, ok := typedObjectRestoreArms(ctx, objVar, layout)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.text("if (" + wire + "[0] === -1) {" + unionPairLengthCheck(wire) + "const " + objVar + " = " + wire + "[1];")
			body.node(objectWireGuard(objVar))
			body.code(arms)
			body.text(throwInvalidAt("union", objVar) + "}")
		}
		body.text(unionIndexThrow(idxVar))
		return body.done(CodeRB)
	}
	for _, member := range layout.AtomicMembers {
		guard := typedBareArmGuard(member, ctx, wire)
		if member.Arm.class == decodeRaw {
			body.ifNode(guard)
			body.writeRead(wireRead{value: textExpr(rawArmValue(member, wire))}, "return ", member.Ref, ";", ctx)
			continue
		}
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		value, ok := safeChildCode(member.Ref, elVar, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		arm := wrapped("return ", brandValue(member.Ref, value, ctx), ";", CodeRB)
		body.ifNode(guard)
		body.text("{" + bindBarePayload(elVar, wire, arm.Src()))
		body.code(arm)
		body.text("}")
	}
	if len(layout.ObjectMembers) > 0 {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := typedObjectRestoreArms(ctx, obj, layout)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.add("if (", unknownKeysObjectGuard(codenode.Raw(wire)), ") {"+bind)
		body.code(arms)
		body.text("}")
	}
	body.text(throwInvalidAt("union", wire))
	return body.done(CodeRB)
}

// typedObjectRestoreArms returns each object member from its own restore, picked by the discriminant.
func typedObjectRestoreArms(ctx *EmitContext, obj string, layout FlatLayout) (RTCode, bool) {
	return withMergedView(ctx, obj, func() (RTCode, bool) {
		var arms codeBuilder
		for i, member := range layout.ObjectMembers {
			memberObj, bind := narrowObjectMember(ctx, obj, member, layout)
			var code RTCode
			ctx.walker.inlineFrame(member.Resolved, func() { code = typedWireRestoreVisitor(member.Resolved, ctx, memberObj) })
			if code.Type == CodeNS {
				return RTCode{}, false
			}
			if layout.HasDiscriminant {
				arms.text("if (" + layout.discAccessor(codenode.Raw(obj)).Text() + " === " + layout.DiscValues[i] + ") {")
			}
			arms.text(bind)
			arms.code(restoreArmReturnCode(code, memberObj))
			if layout.HasDiscriminant {
				arms.text("}")
			}
		}
		return arms.done(CodeS), true
	})
}

// narrowObjectMember binds a discriminated member's wire to a local of the member's own wire type: a hoisted
// context fn takes it as a param, and scriptc reads no member-only field off the whole object union.
func narrowObjectMember(ctx *EmitContext, obj string, member FlatObject, layout FlatLayout) (string, string) {
	if !layout.HasDiscriminant || len(layout.ObjectMembers) < 2 {
		return obj, ""
	}
	typeRef := wireTypeRefOf(member.Resolved, ctx)
	if typeRef == "" {
		return obj, ""
	}
	local := ctx.NextLocalVar("om")
	ctx.walker.setLocalVarType(local, typeRef)
	return local, "const " + local + ctx.walker.tsAnn(": "+typeRef) + " = " + obj + ";"
}

// objectWireGuard rejects a non-object payload before an arm reads its discriminant.
func objectWireGuard(obj string) *codenode.Node {
	return codenode.Wrap("if (!(", unknownKeysObjectGuard(codenode.Raw(obj)), ")) "+throwInvalidAt("object", obj))
}

// restoreArmReturnCode turns a member restore into statements that return the member.
func restoreArmReturnCode(code RTCode, v string) RTCode {
	switch code.Type {
	case CodeRB:
		return code
	case CodeE:
		return wrapped("return ", code, ";", CodeRB)
	default:
		return wrapped("", fullStopCode(code), "return "+v+";", CodeRB)
	}
}

// rawArmValue is what a bare raw arm returns: the literal for a null-only arm, as scriptc does not narrow the wire to
// null on `=== null`, else the wire itself.
func rawArmValue(member FlatAtomic, wire string) string {
	if member.Arm.kinds == jsonNull {
		return "null"
	}
	return wire
}

// bindBarePayload binds a bare arm's wire to elVar only when the arm reads it.
func bindBarePayload(elVar, wire, arm string) string {
	if !strings.Contains(arm, elVar) {
		return ""
	}
	return "const " + elVar + " = " + wire + ";"
}

// unionPairLengthCheck refuses a pair that is not two items, read inside a narrowed arm: scriptc reads no `length`
// on a tuple union.
func unionPairLengthCheck(wire string) string {
	return "if (" + wire + ".length !== 2) " + throwInvalidAt("union", wire)
}

// bindArmPayload binds a tagged arm's payload only when the arm reads it: an undefined arm returns undefined.
func bindArmPayload(elVar, wire, arm string) string {
	if !strings.Contains(arm, elVar) {
		return ""
	}
	return "const " + elVar + " = " + wire + "[1];"
}
