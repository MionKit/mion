package typefunctions

import (
	"strconv"
	"strings"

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

func (CompactFromJsonEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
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

// EmitVisitor mirrors RestoreFromJsonEmitter.EmitVisitor; only the object-literal and plain-class arms do the positional rebuild.
func (CompactFromJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if ctx.TypedInput() {
		return emitTypedWireRestore(rt, ctx, ctx.Vλl)
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindNever:
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUndefined:
		return RTCode{Code: undefinedAssign(v, ctx), Type: CodeE}

	case reflection.KindVoid:
		return RTCode{Code: undefinedAssign(v, ctx), Type: CodeE}

	case reflection.KindBigInt:
		return RTCode{Code: bigintRestoreCode(v, ctx), Type: CodeE}

	case reflection.KindSymbol:
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported: a RegExp is a pattern the receiver would run, not data, so it is dropped like a function.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return RTCode{Code: v + " = typeof " + v + " === 'string' ? " + info.Builtin + ".from(" + v + ") : " + v, Type: CodeE}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Code: v + " = typeof " + v + " === 'string' ? new Date(" + v + ") : " + v, Type: CodeE}
		case reflection.SubKindUrl:
			return RTCode{Code: restoreUrl(v), Type: CodeE}
		case reflection.SubKindNone:
			structural := emitObjectCompactFromJson(rt, ctx, v)
			return wrapRestoreWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreClone(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindPromise:
		return RTCode{Code: "", Type: CodeNS}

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

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUnion:
		// Same compact layout as the encode (union_flat_compact.go), so both sides agree on envelope and positional merge.
		return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireCompact))

	case reflection.KindIntersection:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindTemplateLiteral:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindLiteral:
		return emitLiteralRestoreFromJson(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayRestoreClone(rt, ctx, v)

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

// EmitConstraints returns base: this family adds no checks after its switch.
func (CompactFromJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitObjectCompactFromJson decodes positional arrays using the encoder's shared collectCompactDeclaredSlots order.
func emitObjectCompactFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}

	// Mirrors emitObjectCompactForJson's keyed form.
	if wireCompactKeyed(rt, ctx) {
		return emitObjectRebuildFromJson(rt, ctx, v)
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	rVar := ctx.NextLocalVar("r")
	var restore strings.Builder
	// Leave non-arrays untouched for validate; rebuilding from v[0] would turn primitives into {} for all-optional types.
	restore.WriteString("if (Array.isArray(" + v + ")) {")

	var reqPrologue strings.Builder
	var reqEntries []string
	var optWrites strings.Builder
	for pos, slot := range slots {
		accessor := v + "[" + strconv.Itoa(pos) + "]"
		prologue, expr, ok := restoreChildToLocal(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if slot.optional {
			optWrites.WriteString("if (" + accessor + " !== undefined && " + accessor + " !== " + slot.placeholder + ") {" + prologue + propertyAccessor(rVar, slot.name, slot.isSafeName) + " = " + expr + ";}")
			continue
		}
		reqPrologue.WriteString(prologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+expr)
	}

	restore.WriteString(reqPrologue.String())
	restore.WriteString("const " + rVar + " = {" + strings.Join(reqEntries, ",") + "};")
	restore.WriteString(optWrites.String())
	restore.WriteString(v + " = " + rVar + ";}")
	return RTCode{Code: restore.String(), Type: CodeS}
}
