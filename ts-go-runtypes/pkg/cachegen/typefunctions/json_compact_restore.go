package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// CompactFromJsonEmitter is the decode walk of the `compact` JSON strategy, the inverse of CompactForJsonEmitter and a
// sibling of RestoreFromJsonEmitter differing in ONE arm: an object arrives as a POSITIONAL ARRAY and is rebuilt into a
// keyed object, each property's restore applied by position. Every other arm is reused from the restoreFromJsonMutate
// helpers, and recursion routes back through THIS emitter via ctx.CompileChild.
// The object arm REBINDS its accessor to the rebuilt object (`v = _r`), so it works inlined and as a dependency call.
// An optional slot maps its placeholder (firstFreeAbsentMarker) back to absent.
type CompactFromJsonEmitter struct{}

func (CompactFromJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports mirrors the restoreFromJsonMutate supported surface.
func (CompactFromJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (CompactFromJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// EmitDependencyCall captures the child's return into the accessor so a rebound object propagates.
func (CompactFromJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Vλl, "")
	}
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (CompactFromJsonEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (CompactFromJsonEmitter) ReturnName() string { return "v" }

// IsNoopType is restoreFromJsonMutate's arms with the object arms forced false: delegating rj's predicate wholesale
// would skip the rebuild and decoded objects would stay positional arrays.
func (CompactFromJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForCompactFromJson(rt, ctx)
}

// EmitVisitor mirrors RestoreFromJsonEmitter.EmitVisitor; only object-literal and plain-class arms rebuild from positions.
func (CompactFromJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown, reflection.KindNull, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindObject, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindNever, reflection.KindSymbol, reflection.KindPromise, reflection.KindFunction,
		reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined:
		return textExpr(undefinedAssign(v, ctx))

	case reflection.KindVoid:
		return textExpr(undefinedAssign(v, ctx))

	case reflection.KindBigInt:
		return textExpr(bigintRestoreCode(v, ctx))

	case reflection.KindRegexp:
		// Unsupported: a RegExp is a pattern the receiver would run, not data, so it is dropped like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return textExpr(v + " = typeof " + v + " === 'string' ? " + info.Builtin + ".from(" + v + ") : " + v)
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return textExpr(v + " = typeof " + v + " === 'string' ? new Date(" + v + ") : " + v)
		case reflection.SubKindUrl:
			return textExpr(restoreUrl(v))
		case reflection.SubKindNone:
			structural := emitObjectCompactFromJson(rt, ctx, v)
			return wrapRestoreWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreClone(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectCompactFromJson(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyRestoreFromJson(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignatureRestoreFromJson(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleRestoreClone(rt, ctx, v)

	case reflection.KindTupleMember:
		return emitTupleMemberRestoreFromJson(rt, ctx, v)

	case reflection.KindUnion:
		// Same compact layout as the encode (union_flat_compact.go), so both sides agree on envelope and positional merge.
		return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireCompact))

	case reflection.KindLiteral:
		return emitLiteralRestoreFromJson(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayRestoreClone(rt, ctx, v)
	}
	panic("unreachable")
}

func (CompactFromJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitObjectCompactFromJson decodes positional arrays using the encoder's shared collectCompactDeclaredSlots order.
func emitObjectCompactFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}

	// Mirrors emitObjectCompactForJson's keyed form.
	if wireCompactKeyed(rt, ctx) {
		return emitObjectRebuildFromJson(rt, ctx, v)
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	// Required slots' prologues, then their entries in `const r = {…}`, then the optional writes: three streams.
	var reqPrologues, reqEntries, optWrites codeBuilder
	required := 0
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		read, ok := restoreChildRead(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			optWrites.text("if (" + accessor + " !== undefined && " + accessor + " !== " + slot.placeholder + ") {")
			optWrites.writeRead(read, propertyAccessor(rVar, slot.name, slot.isSafeName)+" = ", nil, ";}", ctx)
			continue
		}
		reqPrologues.nodes.Node(read.prologue)
		if required > 0 {
			reqEntries.text(",")
		}
		required++
		reqEntries.text(jsonObjectKeyLiteral(slot.name, slot.isSafeName) + ":")
		reqEntries.code(read.value)
	}

	var restore codeBuilder
	// Leave non-arrays untouched for validate; rebuilding from v[0] would turn primitives into {} for all-optional types.
	restore.text("if (Array.isArray(" + v + ")) {")
	restore.code(reqPrologues.done(CodeS))
	restore.text("const " + rVar + " = {")
	restore.code(reqEntries.done(CodeE))
	restore.text("};")
	restore.code(optWrites.done(CodeS))
	restore.text(v + " = " + rVar + ";}")
	return restore.done(CodeS)
}
