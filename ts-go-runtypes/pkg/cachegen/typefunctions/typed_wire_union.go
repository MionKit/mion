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
	if !layout.AtomicNeedsTuple {
		for _, member := range layout.AtomicMembers {
			if guard, ok := directWireMatchGuard(member.Resolved, ctx, "v"); !ok || guard == "" {
				return FlatLayout{}, false
			}
		}
	}
	return layout, true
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

// emitTypedWireUnionParseArms narrows a tuple wire on its index alone: scriptc reads no `length` on a tuple union.
// A native wire is already shaped by its type, so only Array.isArray is checked.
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
				ctx.walker.pushStack(member.Resolved)
				prologue, expr, ok := emitTypedWireParseExpr(member.Resolved, ctx, obj)
				ctx.walker.popStack(RTCode{})
				if !ok {
					return "", false
				}
				arm := prologue + resVar + " = " + expr + "; break " + label + ";"
				if layout.HasDiscriminant {
					arm = "if (" + layout.discAccessor(obj) + " === " + layout.DiscValues[i] + ") {" + arm + "}"
				}
				arms.WriteString(arm)
			}
			return arms.String(), true
		})
	}
	if layout.AtomicNeedsTuple {
		idxVar := ctx.NextLocalVar("idx")
		body.WriteString("if (!Array.isArray(" + wire + ")) " + throwInvalidAt("union", wire))
		body.WriteString("const " + idxVar + " = " + wire + "[0];")
		for _, member := range layout.AtomicMembers {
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
		if len(layout.ObjectMembers) > 0 {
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
	for _, member := range layout.AtomicMembers {
		guard, _ := directWireMatchGuard(member.Resolved, ctx, wire)
		body.WriteString("if (" + guard + ") {" + resVar + " = " + brandValue(member.Ref, wire, ctx) + "; break " + label + ";}")
	}
	if len(layout.ObjectMembers) > 0 {
		arms, ok := objectArms(wire)
		if !ok {
			return "", "", false
		}
		body.WriteString("if (" + unknownKeysObjectGuard(wire) + ") {" + arms + "}")
	}
	body.WriteString(throwInvalidAt("union", wire) + "}")
	return body.String(), resVar, true
}

// emitTypedWireUnionRestoreArms restores an enveloped typed union wire, returning each member from its own arm.
func emitTypedWireUnionRestoreArms(ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if !layout.AtomicNeedsTuple {
		// The wire round-trips raw, so it already is the value.
		return RTCode{Code: "", Type: CodeS}
	}
	var body strings.Builder
	wire := bindUnionWire(v, ctx, &body)
	idxVar := ctx.NextLocalVar("idx")
	body.WriteString("if (!Array.isArray(" + wire + ")) " + throwInvalidAt("union", wire))
	body.WriteString("const " + idxVar + " = " + wire + "[0];")
	for _, member := range layout.AtomicMembers {
		elVar := ctx.NextLocalVar("el")
		bindWireLocal(member.Ref, elVar, ctx)
		expr, ok := safeChildExpr(member.Ref, elVar, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		arm := "return " + brandValue(member.Ref, expr, ctx) + ";"
		body.WriteString("if (" + wire + "[0] === " + strconv.Itoa(member.OriginalIndex) + ") {" + bindArmPayload(elVar, wire, arm) + arm + "}")
	}
	if len(layout.ObjectMembers) > 0 {
		objVar := ctx.NextLocalVar("obj")
		arms, ok := withMergedView(ctx, objVar, func() (string, bool) {
			var arms strings.Builder
			for i, member := range layout.ObjectMembers {
				ctx.walker.pushStack(member.Resolved)
				code := emitTypedWireRestore(member.Resolved, ctx, objVar)
				ctx.walker.popStack(RTCode{})
				if code.Type == CodeNS {
					return "", false
				}
				arm := restoreArmReturn(code, objVar)
				if layout.HasDiscriminant {
					arm = "if (" + layout.discAccessor(objVar) + " === " + layout.DiscValues[i] + ") {" + arm + "}"
				}
				arms.WriteString(arm)
			}
			return arms.String(), true
		})
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString("if (" + wire + "[0] === -1) {const " + objVar + " = " + wire + "[1];" + objectWireGuard(objVar) + arms + throwInvalidAt("union", objVar) + "}")
	}
	body.WriteString(unionIndexThrow(idxVar))
	return RTCode{Code: body.String(), Type: CodeRB}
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
func bindArmPayload(elVar, wire, arm string) string {
	if !strings.Contains(arm, elVar) {
		return ""
	}
	return "const " + elVar + " = " + wire + "[1];"
}
