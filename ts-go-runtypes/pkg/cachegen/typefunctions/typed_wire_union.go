package typefunctions

import (
	"strconv"
	"strings"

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
	// A bare member is told apart by a scalar test; a bare object beside `[index, value]` pairs is not.
	if layout.hasDiscriminator() && len(layout.ObjectMembers) > 0 && !layout.MergedNeedsDiscriminator {
		return FlatLayout{}, false
	}
	for _, member := range layout.AtomicMembers {
		if member.NeedsDiscriminator {
			continue
		}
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
func typedRawArmGuard(member FlatAtomic, ctx *EmitContext, wire string) (string, bool) {
	if member.Arm.class != decodeRaw {
		return "", false
	}
	guard, ok := directWireMatchGuard(member.Resolved, ctx, wire)
	return guard, ok && guard != ""
}

// bareKindShared reports another bare member writing one of member's JSON kinds.
func bareKindShared(layout FlatLayout, member FlatAtomic) bool {
	for _, other := range layout.AtomicMembers {
		if other.OriginalIndex != member.OriginalIndex && !other.NeedsDiscriminator && other.Arm.kinds&member.Arm.kinds != 0 {
			return true
		}
	}
	return false
}

// typedBareArmGuard tests a bare member's wire: its own value test when it has a direct one, else its JSON kind.
func typedBareArmGuard(member FlatAtomic, ctx *EmitContext, wire string) string {
	if guard, direct := typedRawArmGuard(member, ctx, wire); direct {
		return guard
	}
	return jsonKindsGuard(member.Arm.kinds, wire)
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

// bindPairedWire types the `[index, value]` rest of a wire whose bare scalar members already returned: scriptc
// reads no element of a union that still holds a scalar.
func bindPairedWire(rt *reflection.RunType, wire string, layout FlatLayout, ctx *EmitContext, body *strings.Builder) string {
	for _, member := range layout.AtomicMembers {
		if !member.NeedsDiscriminator {
			paired := ctx.NextLocalVar("up")
			ann := ""
			if typeRef := wireTypeRefOf(rt, ctx); typeRef != "" {
				ann = ctx.walker.tsAnn(": Extract<" + typeRef + ", [number, unknown]>")
			}
			body.WriteString("const " + paired + ann + " = " + wire + ";")
			return paired
		}
	}
	body.WriteString("if (!Array.isArray(" + wire + ")) " + throwInvalidAt("union", wire))
	return wire
}

// withMergedView marks view as a merged wire record while emit runs.
func withMergedView(ctx *EmitContext, view string, emit func() (string, bool)) (string, bool) {
	if ctx.walker.mergedViews == nil {
		ctx.walker.mergedViews = map[string]bool{}
	}
	ctx.walker.mergedViews[view] = true
	defer delete(ctx.walker.mergedViews, view)
	return emit()
}

// requiredReadAccessor reads a required member prop; off a merged record view it adds a TS-only `!`.
func requiredReadAccessor(v string, accessor string, ctx *EmitContext) string {
	if ctx.walker != nil && ctx.walker.mergedViews[v] {
		return accessor + ctx.walker.tsAnn("!")
	}
	return accessor
}

// bindUnionWire names a non-identifier wire once: TS narrows `x[0] === n` only on a stable reference.
func bindUnionWire(v string, ctx *EmitContext, body *strings.Builder) string {
	if isSimpleIdentifier(v) {
		return v
	}
	bound := ctx.NextLocalVar("uw")
	body.WriteString("const " + bound + " = " + v + ";")
	return bound
}

// emitTypedWireUnionParseArms reads the bare scalar members by their test, then narrows the `[index, value]` pairs on
// their index alone: scriptc reads no `length` on a tuple union. A native wire is already shaped by its type.
func emitTypedWireUnionParseArms(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) (string, string, bool) {
	var body strings.Builder
	resVar := ctx.NextLocalVar("ur")
	label := ctx.NextLocalVar("ul")
	body.WriteString("let " + resVar + ctx.walker.tsAnn(": "+TypeRef(rt.ID)) + ";")
	wire := bindUnionWire(v, ctx, &body)
	body.WriteString(label + ": {")
	objectArms := func(obj string) (string, bool) {
		return withMergedView(ctx, obj, func() (string, bool) {
			var arms strings.Builder
			for i, member := range layout.ObjectMembers {
				memberObj, bind := narrowObjectMember(ctx, obj, member, layout)
				ctx.walker.pushStack(member.Resolved)
				prologue, expr, ok := emitTypedWireParseExpr(member.Resolved, ctx, memberObj)
				ctx.walker.popStack(RTCode{})
				if !ok {
					return "", false
				}
				arm := bind + prologue + resVar + " = " + expr + "; break " + label + ";"
				if layout.HasDiscriminant {
					arm = "if (" + layout.discAccessor(obj) + " === " + layout.DiscValues[i] + ") {" + arm + "}"
				}
				arms.WriteString(arm)
			}
			return arms.String(), true
		})
	}
	for _, member := range layout.AtomicMembers {
		if member.NeedsDiscriminator {
			continue
		}
		guard := typedBareArmGuard(member, ctx, wire)
		if _, direct := typedRawArmGuard(member, ctx, wire); direct {
			body.WriteString("if (" + guard + ") {" + resVar + " = " + brandValue(member.Ref, rawArmValue(member, wire), ctx) + "; break " + label + ";}")
			continue
		}
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		prologue, expr, ok := compileTypedWireParseChild(ctx, member.Ref, elVar)
		if !ok {
			return "", "", false
		}
		arm := prologue + resVar + " = " + brandValue(member.Ref, expr, ctx) + "; break " + label + ";"
		body.WriteString("if (" + guard + ") {" + bindBarePayload(elVar, wire, arm) + arm + "}")
	}
	if layout.hasDiscriminator() {
		wire = bindPairedWire(rt, wire, layout, ctx, &body)
		idxVar := ctx.NextLocalVar("idx")
		body.WriteString("const " + idxVar + " = " + wire + "[0];")
		for _, member := range layout.AtomicMembers {
			if !member.NeedsDiscriminator {
				continue
			}
			elVar := ctx.NextLocalVar("el")
			// A hoisted child fn takes the narrowed payload as a param, so it carries the member's own wire type.
			bindWireLocal(member.Ref, elVar, ctx)
			prologue, expr, ok := compileTypedWireParseChild(ctx, member.Ref, elVar)
			if !ok {
				return "", "", false
			}
			arm := prologue + resVar + " = " + brandValue(member.Ref, expr, ctx) + "; break " + label + ";"
			body.WriteString("if (" + wire + "[0] === " + strconv.Itoa(member.OriginalIndex) + ") {" + bindArmPayload(elVar, wire, arm) + arm + "}")
		}
		if len(layout.ObjectMembers) > 0 && layout.MergedNeedsDiscriminator {
			objVar := ctx.NextLocalVar("obj")
			setWireLocalType(rt, objVar, "Extract<%s, [-1, object]>[1]", ctx)
			arms, ok := objectArms(objVar)
			if !ok {
				return "", "", false
			}
			body.WriteString("if (" + wire + "[0] === -1) {const " + objVar + " = " + wire + "[1];" + objectWireGuard(objVar) + arms + throwInvalidAt("union", objVar) + "}")
		}
		body.WriteString(unionIndexThrow(idxVar) + "}")
		return body.String(), resVar, true
	}
	if len(layout.ObjectMembers) > 0 {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := objectArms(obj)
		if !ok {
			return "", "", false
		}
		body.WriteString("if (" + unknownKeysObjectGuard(wire) + ") {" + bind + arms + "}")
	}
	body.WriteString(throwInvalidAt("union", wire) + "}")
	return body.String(), resVar, true
}

// emitTypedWireUnionRestoreArms restores a typed union wire, returning each member from its own arm: the bare scalar
// members by their test, then the `[index, value]` pairs by index.
func emitTypedWireUnionRestoreArms(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if layout.RoundTripsRaw {
		// The wire round-trips raw, so it already is the value.
		return RTCode{Code: "", Type: CodeS}
	}
	var body strings.Builder
	wire := bindUnionWire(v, ctx, &body)
	for _, member := range layout.AtomicMembers {
		if member.NeedsDiscriminator {
			continue
		}
		guard := typedBareArmGuard(member, ctx, wire)
		if member.Arm.class == decodeRaw {
			body.WriteString("if (" + guard + ") return " + brandValue(member.Ref, rawArmValue(member, wire), ctx) + ";")
			continue
		}
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		expr, ok := safeChildExpr(member.Ref, elVar, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		arm := "return " + brandValue(member.Ref, expr, ctx) + ";"
		body.WriteString("if (" + guard + ") {" + bindBarePayload(elVar, wire, arm) + arm + "}")
	}
	if len(layout.ObjectMembers) > 0 && !layout.MergedNeedsDiscriminator {
		obj, bind := bindBareObjectWire(rt, wire, layout, ctx)
		arms, ok := typedObjectRestoreArms(ctx, obj, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString("if (" + unknownKeysObjectGuard(wire) + ") {" + bind + arms + "}")
	}
	if !layout.hasDiscriminator() {
		body.WriteString(throwInvalidAt("union", wire))
		return RTCode{Code: body.String(), Type: CodeRB}
	}
	wire = bindPairedWire(rt, wire, layout, ctx, &body)
	idxVar := ctx.NextLocalVar("idx")
	body.WriteString("const " + idxVar + " = " + wire + "[0];")
	for _, member := range layout.AtomicMembers {
		if !member.NeedsDiscriminator {
			continue
		}
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		expr, ok := safeChildExpr(member.Ref, elVar, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		arm := "return " + brandValue(member.Ref, expr, ctx) + ";"
		body.WriteString("if (" + wire + "[0] === " + strconv.Itoa(member.OriginalIndex) + ") {" + bindArmPayload(elVar, wire, arm) + arm + "}")
	}
	if len(layout.ObjectMembers) > 0 && layout.MergedNeedsDiscriminator {
		objVar := ctx.NextLocalVar("obj")
		arms, ok := typedObjectRestoreArms(ctx, objVar, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString("if (" + wire + "[0] === -1) {const " + objVar + " = " + wire + "[1];" + objectWireGuard(objVar) + arms + throwInvalidAt("union", objVar) + "}")
	}
	body.WriteString(unionIndexThrow(idxVar))
	return RTCode{Code: body.String(), Type: CodeRB}
}

// typedObjectRestoreArms returns each object member from its own restore, picked by the discriminant.
func typedObjectRestoreArms(ctx *EmitContext, obj string, layout FlatLayout) (string, bool) {
	return withMergedView(ctx, obj, func() (string, bool) {
		var arms strings.Builder
		for i, member := range layout.ObjectMembers {
			memberObj, bind := narrowObjectMember(ctx, obj, member, layout)
			ctx.walker.pushStack(member.Resolved)
			code := emitTypedWireRestore(member.Resolved, ctx, memberObj)
			ctx.walker.popStack(RTCode{})
			if code.Type == CodeNS {
				return "", false
			}
			arm := bind + restoreArmReturn(code, memberObj)
			if layout.HasDiscriminant {
				arm = "if (" + layout.discAccessor(obj) + " === " + layout.DiscValues[i] + ") {" + arm + "}"
			}
			arms.WriteString(arm)
		}
		return arms.String(), true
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
func objectWireGuard(obj string) string {
	return "if (!(" + unknownKeysObjectGuard(obj) + ")) " + throwInvalidAt("object", obj)
}

// restoreArmReturn turns a member restore into statements that return the member.
func restoreArmReturn(code RTCode, v string) string {
	switch code.Type {
	case CodeRB:
		return code.Code
	case CodeE:
		return "return " + code.Code + ";"
	default:
		return terminated(code.Code) + "return " + v + ";"
	}
}

// bindArmPayload binds a tagged arm's payload only when the arm reads it: an undefined arm returns undefined.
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

func bindArmPayload(elVar, wire, arm string) string {
	if !strings.Contains(arm, elVar) {
		return ""
	}
	return "const " + elVar + " = " + wire + "[1];"
}
