package typefunctions

import (
	"strconv"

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
		if _, direct := typedRawArmGuard(member, ctx, codenode.Argument("v")); direct {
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
func typedRawArmGuard(member FlatAtomic, ctx *EmitContext, wire *codenode.Accessor) (*codenode.Node, bool) {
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
func typedBareArmGuard(member FlatAtomic, ctx *EmitContext, wire *codenode.Accessor) *codenode.Node {
	if guard, direct := typedRawArmGuard(member, ctx, wire); direct {
		return guard
	}
	return jsonKindsGuard(member.Arm.kinds, wire)
}

// bindBareObjectWire binds the bare object members' wire beside scalar members to a local typed without the scalars:
// scriptc reads no field of a union that still holds one.
func bindBareObjectWire(rt *reflection.RunType, wire *codenode.Accessor, layout FlatLayout, ctx *EmitContext) (*codenode.Accessor, *codenode.Node) {
	if len(layout.AtomicMembers) == 0 {
		return wire, nil
	}
	obj := ctx.element("obj", wire)
	setWireLocalType(rt, obj, "Exclude<%s, string | number | boolean | null>", ctx)
	ann := ""
	if typeRef := wireTypeRefOf(rt, ctx); typeRef != "" {
		ann = ctx.walker.tsAnn(": Exclude<" + typeRef + ", string | number | boolean | null>")
	}
	return obj, codenode.Code("const ", obj, ann+" = ", wire, ";")
}

// withMergedView marks view as a merged wire record while emit runs.
func withMergedView[Result any](ctx *EmitContext, view *codenode.Accessor, emit func() (Result, bool)) (Result, bool) {
	if ctx.walker.mergedViews == nil {
		ctx.walker.mergedViews = map[*codenode.Accessor]bool{}
	}
	ctx.walker.mergedViews[view] = true
	defer delete(ctx.walker.mergedViews, view)
	return emit()
}

// requiredReadAccessor reads a required member prop; off a merged record view it adds a TS-only `!`, or a cast to the
// prop's wire type when that may be `null`, as scriptc throws on a non-null assertion past a `null`.
func requiredReadAccessor(v, accessor *codenode.Accessor, prop *reflection.RunType, ctx *EmitContext) *codenode.Accessor {
	if ctx.walker == nil || !ctx.walker.mergedViews[v] {
		return accessor
	}
	if jsonKindsVisitor(prop, ctx, ctx.wireForm())&jsonNull != 0 {
		if ref := wireTypeRefOf(prop, ctx); ref != "" {
			return accessor.View("", ctx.walker.tsAnn(" as "+ref))
		}
	}
	return accessor.View("", ctx.walker.tsAnn("!"))
}

// bindUnionWire names a non-identifier wire once: TS narrows `x[0] === n` only on a stable reference.
func bindUnionWire(v *codenode.Accessor, ctx *EmitContext, body *codeBuilder) *codenode.Accessor {
	if isSimpleIdentifier(v.Text()) {
		return v
	}
	bound := ctx.element("uw", v)
	body.add("const ", bound, " = ", v, ";")
	return bound
}

// emitTypedWireUnionParseArms narrows the pairs on their index alone: scriptc reads no `length` on a tuple union.
// A native wire is already shaped by its type.
func emitTypedWireUnionParseArms(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (wireRead, bool) {
	var body codeBuilder
	result := ctx.element("ur", v)
	label := ctx.NextLocalVar("ul")
	body.add("let ", result, ctx.walker.tsAnn(": "+TypeRef(rt.ID))+";")
	wire := bindUnionWire(v, ctx, &body)
	body.text(label + ": {")
	setResult := codenode.Wrap("", result.Node(), " = ")
	objectArms := func(obj *codenode.Accessor) (RTCode, bool) {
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
					arms.add("if (", layout.discAccessor(obj), " === "+layout.DiscValues[i]+") {")
				}
				arms.node(bind)
				arms.writeRead(read, setResult, nil, "; break "+label+";", ctx)
				if layout.HasDiscriminant {
					arms.text("}")
				}
			}
			return arms.done(CodeS), true
		})
	}
	if layout.NeedsDiscriminator {
		index := ctx.element("idx", wire.At(0))
		body.add(throwUnlessPair(wire), "const ", index, " = ", wire.At(0), ";")
		for _, member := range layout.AtomicMembers {
			local := ctx.element("el", wire.At(1))
			// A hoisted child fn takes the narrowed payload as a param, so it carries the member's own wire type.
			bindWireLocal(member.Ref, local, ctx)
			read, ok := compileTypedWireParseChild(ctx, member.Ref, local)
			if !ok {
				return wireRead{}, false
			}
			body.add("if (", wire.At(0), " === "+strconv.Itoa(member.OriginalIndex)+") {", unionPairLengthCheck(wire), bindArmPayload(local, wire.At(1), read))
			body.writeRead(read, setResult, member.Ref, "; break "+label+";}", ctx)
		}
		if len(layout.ObjectMembers) > 0 {
			obj := ctx.element("obj", wire.At(1))
			setWireLocalType(rt, obj, "Extract<%s, [-1, object]>[1]", ctx)
			arms, ok := objectArms(obj)
			if !ok {
				return wireRead{}, false
			}
			body.node(pairObjectArm(wire, obj, arms))
		}
		body.add(unionIndexThrow(index), "}")
		return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, true
	}
	for _, member := range layout.AtomicMembers {
		guard := typedBareArmGuard(member, ctx, wire)
		if _, direct := typedRawArmGuard(member, ctx, wire); direct {
			body.ifNode(guard)
			body.text("{")
			body.writeRead(wireRead{value: rawArmValue(member, wire)}, setResult, member.Ref, "; break "+label+";}", ctx)
			continue
		}
		local := ctx.element("el", wire)
		bindWireLocal(member.Ref, local, ctx)
		read, ok := compileTypedWireParseChild(ctx, member.Ref, local)
		if !ok {
			return wireRead{}, false
		}
		body.ifNode(guard)
		body.add("{", bindArmPayload(local, wire, read))
		body.writeRead(read, setResult, member.Ref, "; break "+label+";}", ctx)
	}
	if len(layout.ObjectMembers) > 0 {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := objectArms(obj)
		if !ok {
			return wireRead{}, false
		}
		body.add("if (", unknownKeysObjectGuard(wire), ") {", bind, arms.Node, "}")
	}
	body.add(throwInvalidAt("union", wire), "}")
	return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, true
}

// emitTypedWireUnionRestoreArms returns each member from its own arm: bare by their test, `[index, value]` pairs by index.
func emitTypedWireUnionRestoreArms(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) RTCode {
	if layout.RoundTripsRaw {
		// The wire round-trips raw, so it already is the value.
		return RTCode{Type: CodeS}
	}
	var body codeBuilder
	wire := bindUnionWire(v, ctx, &body)
	if layout.NeedsDiscriminator {
		index := ctx.element("idx", wire.At(0))
		body.add(throwUnlessPair(wire), "const ", index, " = ", wire.At(0), ";")
		for _, member := range layout.AtomicMembers {
			local := ctx.element("el", wire.At(1))
			bindWireLocal(member.Ref, local, ctx)
			value, ok := safeChildCode(member.Ref, local, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			read := wireRead{value: value}
			body.add("if (", wire.At(0), " === "+strconv.Itoa(member.OriginalIndex)+") {", unionPairLengthCheck(wire), bindArmPayload(local, wire.At(1), read))
			body.writeRead(read, "return ", member.Ref, ";}", ctx)
		}
		if len(layout.ObjectMembers) > 0 {
			obj := ctx.element("obj", wire.At(1))
			arms, ok := typedObjectRestoreArms(ctx, obj, layout)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.node(pairObjectArm(wire, obj, arms))
		}
		body.node(unionIndexThrow(index))
		return body.done(CodeRB)
	}
	for _, member := range layout.AtomicMembers {
		guard := typedBareArmGuard(member, ctx, wire)
		if member.Arm.class == decodeRaw {
			body.ifNode(guard)
			body.writeRead(wireRead{value: rawArmValue(member, wire)}, "return ", member.Ref, ";", ctx)
			continue
		}
		local := ctx.element("el", wire)
		bindWireLocal(member.Ref, local, ctx)
		value, ok := safeChildCode(member.Ref, local, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		read := wireRead{value: value}
		body.ifNode(guard)
		body.add("{", bindArmPayload(local, wire, read))
		body.writeRead(read, "return ", member.Ref, ";}", ctx)
	}
	if len(layout.ObjectMembers) > 0 {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := typedObjectRestoreArms(ctx, obj, layout)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.add("if (", unknownKeysObjectGuard(wire), ") {", bind, arms.Node, "}")
	}
	body.node(throwInvalidAt("union", wire))
	return body.done(CodeRB)
}

// typedObjectRestoreArms returns each object member from its own restore, picked by the discriminant.
func typedObjectRestoreArms(ctx *EmitContext, obj *codenode.Accessor, layout FlatLayout) (RTCode, bool) {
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
				arms.add("if (", layout.discAccessor(obj), " === "+layout.DiscValues[i]+") {")
			}
			arms.node(bind)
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
func narrowObjectMember(ctx *EmitContext, obj *codenode.Accessor, member FlatObject, layout FlatLayout) (*codenode.Accessor, *codenode.Node) {
	if !layout.HasDiscriminant || len(layout.ObjectMembers) < 2 {
		return obj, nil
	}
	typeRef := wireTypeRefOf(member.Resolved, ctx)
	if typeRef == "" {
		return obj, nil
	}
	local := ctx.element("om", obj)
	ctx.walker.setLocalVarType(local.Text(), typeRef)
	return local, codenode.Code("const ", local, ctx.walker.tsAnn(": "+typeRef)+" = ", obj, ";")
}

// objectWireGuard rejects a non-object payload before an arm reads its discriminant.
func objectWireGuard(obj *codenode.Accessor) *codenode.Node {
	return codenode.Code("if (!(", unknownKeysObjectGuard(obj), ")) ", throwInvalidAt("object", obj))
}

// pairObjectArm runs arms over the object payload of a `[-1, value]` pair.
func pairObjectArm(wire, obj *codenode.Accessor, arms RTCode) *codenode.Node {
	return codenode.Code("if (", wire.At(0), " === -1) {", unionPairLengthCheck(wire), "const ", obj, " = ", wire.At(1), ";",
		objectWireGuard(obj), arms.Node, throwInvalidAt("union", obj), "}")
}

// restoreArmReturnCode turns a member restore into statements that return the member.
func restoreArmReturnCode(code RTCode, v *codenode.Accessor) RTCode {
	switch code.Type {
	case CodeRB:
		return code
	case CodeE:
		return wrapped("return ", code, ";", CodeRB)
	default:
		return RTCode{Node: codenode.Code(fullStopCode(code).Node, "return ", v, ";"), Type: CodeRB}
	}
}

// rawArmValue is what a bare raw arm returns: the literal for a null-only arm, as scriptc does not narrow the wire to
// null on `=== null`, else the wire itself.
func rawArmValue(member FlatAtomic, wire *codenode.Accessor) RTCode {
	if member.Arm.kinds == jsonNull {
		return textExpr("null")
	}
	return identityExpr(wire)
}

// unionPairLengthCheck refuses a pair that is not two items, read inside a narrowed arm: scriptc reads no `length`
// on a tuple union.
func unionPairLengthCheck(wire *codenode.Accessor) *codenode.Node {
	return codenode.Code("if (", wire, ".length !== 2) ", throwInvalidAt("union", wire))
}

// throwUnlessPair refuses a wire that is no `[index, value]` array.
func throwUnlessPair(wire *codenode.Accessor) *codenode.Node {
	return codenode.Code("if (!", isArray(wire), ") ", throwInvalidAt("union", wire))
}

// bindArmPayload binds an arm's payload only when the arm reads it: an undefined arm returns undefined.
func bindArmPayload(local, payload *codenode.Accessor, read wireRead) *codenode.Node {
	if !read.spellsLocal(local) {
		return nil
	}
	return codenode.Code("const ", local, " = ", payload, ";")
}
