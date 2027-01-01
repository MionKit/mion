package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports mirrors the restoreFromJsonMutate supported surface.
func (CompactFromJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (CompactFromJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// EmitDependencyCall captures the child's return into the accessor so a rebound object propagates.
func (CompactFromJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Accessor())
	}
	return ctx.emitDepAssign(childID)
}

func (CompactFromJsonEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

func (CompactFromJsonEmitter) ReturnName() string { return "v" }

// IsNoopType is restoreFromJsonMutate's arms with the object arms forced false: delegating rj's predicate wholesale
// would skip the rebuild and decoded objects would stay positional arrays.
func (CompactFromJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForCompactFromJson(rt, ctx)
}

// EmitVisitor mirrors RestoreFromJsonEmitter.EmitVisitor; only object-literal and plain-class arms rebuild from positions.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (CompactFromJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown, reflection.KindNull, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindObject, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		return neverItem(ctx)

	case reflection.KindSymbol, reflection.KindPromise, reflection.KindFunction,
		reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		return undefinedAssign(v, ctx)

	case reflection.KindBigInt:
		return bigintRestoreCode(v, ctx)

	case reflection.KindRegexp:
		// A RegExp is a pattern the receiver would run, not data, so it is dropped like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return restoreFromString(ctx, v, info.Builtin+".from(")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return restoreText(ctx, v, dateFromText(ctx, v))
		case reflection.SubKindUrl:
			return restoreFromString(ctx, v, "new URL(")
		case reflection.SubKindNone:
			if handlerOwnsWire(rt, ctx) {
				return scriptcClassRestoreCode(rt, ctx, v, RTCode{})
			}
			structural := emitObjectCompactFromJson(rt, ctx, v)
			return classRestoreCode(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreClone(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectCompactFromJson(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return propertyRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturesJsonMutate(nil, []*reflection.RunType{rt}, ctx, v, true)

	case reflection.KindTuple:
		return emitTupleRestoreClone(rt, ctx, v)

	case reflection.KindTupleMember:
		return tupleMemberRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindUnion:
		// Same compact layout as the encode (union_flat_compact.go), so both sides agree on envelope and positional merge.
		return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireCompact))

	case reflection.KindLiteral:
		return literalRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayRestoreClone(rt, ctx, v)
	}
	panic("unreachable")
}

func (CompactFromJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitObjectCompactFromJson decodes positional arrays using the encoder's shared collectCompactDeclaredSlots order.
func emitObjectCompactFromJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}

	// Mirrors emitObjectCompactForJson's keyed form.
	if wireCompactKeyed(rt, ctx) {
		return emitObjectRebuildFromJson(rt, ctx, v)
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	result := ctx.element("r", v)
	var reqPrologues, optWrites codeBuilder
	var reqEntries []RTCode
	for pos, slot := range slots {
		accessor := v.At(pos)
		read, ok := wireRead{}, false
		if slot.optional && slot.restoresName {
			read, ok = restoreSlotRead(slot, accessor, slot.positionalRead(accessor), ctx)
		} else {
			read, ok = restoreChildRead(slot.childRef, accessor, ctx)
		}
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.writtenLate() {
			optWrites.add("if(", accessor, "!==undefined&&", accessor, "!=="+slot.placeholder+"){")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), "="), nil, "}", ctx)
			continue
		}
		reqPrologues.node(read.prologue)
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, read.value))
	}

	var restore codeBuilder
	// Leave non-arrays untouched for validate; rebuilding from v[0] would turn primitives into {} for all-optional types.
	restore.add(reqPrologues.done(CodeS).Node, "const ", result, codenode.Annotation(ctx.AnyType(), false), "={", commaCodes(reqEntries).Node, "};",
		optWrites.done(CodeS).Node, v, "=", result, ";")
	return whenArray(ctx, v, restore.done(CodeS))
}
