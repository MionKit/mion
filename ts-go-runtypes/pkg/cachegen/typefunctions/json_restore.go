package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// RestoreFromJsonEmitter implements `restoreFromJsonMutate`, rebuilding the runtime shape from a JSON.parse value.
// Paired with PrepareForJsonEmitter: `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))` must deep-equal v.
// Mirrors the per-kind emitRestoreFromJson methods (ref: packages/run-types/src/nodes/**).
type RestoreFromJsonEmitter struct{}

// Args mirrors PrepareForJsonEmitter.
func (RestoreFromJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports is the shared JSON-wire kind set: every kind the prepare side handles has a restore arm.
func (RestoreFromJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (RestoreFromJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType gates dispatch: an external child whose restore is the identity composes as empty code, no dep call or
// import. Soundness contract in noop_types.go.
func (RestoreFromJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForRestoreJson(rt, ctx)
}

// ReturnName is `v`: restoreFromJsonMutate rebinds v and returns the reconstructed value.
func (RestoreFromJsonEmitter) ReturnName() string {
	return "v"
}

// EmitVisitor's converting arms leave non-wire forms to validate, and rebind v (`v = BigInt(v)`) before `return v`.
// The restore clone family calls it too.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (RestoreFromJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		// A never type cannot be decoded from JSON.
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// JSON has no undefined, so the parsed input may be null or missing.
		return undefinedAssign(v, ctx)

	case reflection.KindBigInt:
		return bigintRestoreCode(v, ctx)

	case reflection.KindSymbol:
		// Unsupported — symmetric with prepareForJson's symbol arm.
		return RTCode{Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported: a RegExp is a pattern the receiver would run, not data; DataOnly strips it like a function.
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
			structural := emitObjectJsonChildren(rt, ctx, true)
			return classRestoreCode(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreFromJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			// RT compilation is disabled for non-serializable types.
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindPromise:
		// A Promise is non-serializable, same as on the prepare side.
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectJsonChildren(rt, ctx, true)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return propertyRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturesJsonMutate(nil, []*reflection.RunType{rt}, ctx, v, true)

	case reflection.KindTuple:
		return emitTupleRestoreFromJson(rt, ctx, v)

	case reflection.KindTupleMember:
		return tupleMemberRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// A function has no restore; params and return are compiled separately.
		return RTCode{Type: CodeNS}

	case reflection.KindUnion:
		// Decodes the flat-union wire shape of emitUnionPrepareForJsonFlat (union_flat.go).
		return emitUnionRestoreFromJsonFlat(rt, ctx, v)

	case reflection.KindIntersection:
		return RTCode{Type: CodeS}

	case reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindLiteral:
		return literalRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindArray:
		// Each element gets the child's restore applied in place; empty child code collapses the loop to a noop.
		if rt.Child == nil {
			return RTCode{Type: CodeS}
		}
		return emitElementLoop(rt.Child, ctx, v, 0, lengthOf(v))

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func (RestoreFromJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// literalRestoreFromJsonCode defers to the base kind, with the same flag dispatch as emitLiteralPrepareForJson.
func literalRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return bigintRestoreCode(v, ctx)
	case litSymbol:
		// Nothing is encoded, so there is no wire form to restore.
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}

// propertyRestoreFromJsonCode — sibling of emitPropertyPrepareForJson.
func propertyRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// Directly DataOnly-stripped value — drop the property.
		return RTCode{Type: CodeS}
	}
	accessor := v.Member(rt.Name, rt.IsSafeName)
	if !rt.Optional && holdsAnyValue(rt.Child, ctx) {
		// JSON dropped the key of an undefined value: the required key comes back, as the clone restore writes it.
		return statements(accessor, "=", ownRead(rt.Name, v, accessor).Ungrouped(), ";")
	}
	restoresName := restoresInheritedName(rt, ctx)
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if restoresName && (childRT.IsEmpty() || !rt.Optional) {
		return statements(accessor, "=", ownRead(rt.Name, v, accessor).Ungrouped(), ";", childRT.Node)
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if restoresName {
		return statements("if(", propertyIsEnumerableGuard(v, rt.Name), "){", childRT.Node, "}else ", accessor, "=undefined;")
	}
	if rt.Optional {
		return ifCode(propertyPresenceTest(rt, v, accessor), "{", childRT, "}")
	}
	return childRT
}

// emitTupleRestoreFromJson throws on an array not in its fixed-length wire form when the tuple has an optional or rest
// item; a non-array is left for validation.
func emitTupleRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	tuple := wireTupleOf(rt, ctx)
	guard := tupleDecodable(ctx, tuple, v)
	if tuple.Reshaped() {
		guard = arrayUnproven(ctx, v)
	}
	// Every part sits under the tuple's own guard.
	defer ctx.proving(proven{at: v, kinds: jsonArray})()
	var parts []RTCode
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			parts = append(parts, childRT)
		}
	}
	if !tuple.Reshaped() {
		// its JSON is its value, so validation refuses another length
		if len(parts) == 0 {
			return RTCode{Type: CodeS}
		}
		return underGuard(guard, joinStatementCodes(parts...))
	}
	// fixed length only matches scriptc's typed parse, which refuses optional and rest items; drop once it takes them
	if tuple.RestIndex >= 0 {
		parts = append(parts, unfoldTupleRest(v, ctx))
	}
	var body codeBuilder
	body.throwTupleWireError(tuple.FixedLengthFails(v), ctx)
	body.code(joinStatementCodes(parts...))
	return underGuard(guard, body.done(CodeS))
}

// tupleDecodable gates a tuple decode, nil with nothing left to test; a value it rejects is left for validate to refuse.
func tupleDecodable(ctx *EmitContext, tuple wireTupleModel, v *codenode.Accessor) *codenode.Node {
	if tuple.Tail() > 0 {
		return allOf(arrayUnproven(ctx, v), codenode.Not(tuple.LengthFails(v)))
	}
	return arrayUnproven(ctx, v)
}

// throwTupleWireError is no parse error: a serialization error makes a client lacking fixed-length metadata resend.
func (builder *codeBuilder) throwTupleWireError(refused *codenode.Node, ctx *EmitContext) {
	builder.add("if(", refused.Ungrouped(), ")throw new Error(",
		ctx.hoistOnce("tupWireErr", "'[mion] Can not json decode tuple: not its fixed-length wire form'"), ");")
}

// unfoldTupleRest loops rather than `push(...items)`: spreading a long rest would pass the engine's argument limit.
func unfoldTupleRest(v *codenode.Accessor, ctx *EmitContext) RTCode {
	rest := ctx.element("t", v.FromEnd(1))
	index := ctx.counter("i")
	return statements("const ", rest, "=", v, ".pop();for(let ", index, "=0;", index, "<", rest, ".length;", index, "++)",
		v, ".push(", rest.Index(index), ")")
}

// tupleMemberRestoreFromJsonCode turns an optional slot's `null` back into `undefined` (wireTupleSlot.RestoresAbsent).
// In the fixedTuples wire that slot holds the absent marker, and emitTupleRestoreFromJson unfolds the rest slot's array.
func tupleMemberRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Type: CodeS}
	}
	// A function-typed slot stays CodeNS (alwaysThrow): restoring it to `undefined` would hide the unsupported shape.
	tuple := parentTuple(ctx)
	accessor := tuple.Read(rt, v)
	slot := wireTupleSlotOf(rt, ctx.FixedTuples(), ctx)
	if slot.Role == slotRest {
		if slot.Short {
			return emitElementLoop(rt.Child, ctx, v, positionOf(rt), tuple.RestEnd(v))
		}
		return emitElementLoop(rt.Child, ctx, accessor, 0, lengthOf(accessor))
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if slot.Role == slotOptional {
		var optional codeBuilder
		if slot.RestoresAbsent {
			optional.add("if(", accessor, "==="+slot.Absent+"){", accessor, "=undefined}")
			if !childRT.IsEmpty() {
				optional.text("else ")
			}
		}
		if !childRT.IsEmpty() {
			optional.add("if(", accessor, "!==undefined){", childRT.Node, "}")
		}
		return optional.done(CodeS)
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return childRT
}

// emitNativeIterableRestoreFromJson loops by INDEX, not entry: the wire is an array (Set: v[e0], Map: v[e0][0] and [1]).
func emitNativeIterableRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	index := ctx.counter("e")
	item := v.Index(index)
	var childCodes []RTCode
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := item
		if isMap {
			accessor = item.At(i)
		}
		ctx.SetChildAccessor(accessor)
		childRT := ctx.CompileChild(innerType, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			childCodes = append(childCodes, childRT)
		}
	}

	// Leave non-arrays for validate (`new Set(null)` makes an empty Set); mirrors emitElementLoop (json_shared.go).
	if isMap {
		okVar := ctx.NextLocalVar("ok")
		body := statements(
			"let "+okVar+"=true;for(let ", index, "=0;", index, "<", v, ".length;", index, "++){if(!Array.isArray(", item,
			")||", item, ".length!==2){"+okVar+"=false;break}",
			joinStatementCodes(childCodes...).Node,
			"}if("+okVar+"){", v, "=new Map(", v, ")}",
		)
		return whenArray(ctx, v, body)
	}
	if len(childCodes) == 0 {
		return setFromArray(ctx, v)
	}
	body := statements(countLoop(index, lengthOf(v), joinStatementCodes(childCodes...)).Node, v, "=new Set(", v, ")")
	return whenArray(ctx, v, body)
}

// setFromArray restores a Set whose items are read as they are.
func setFromArray(ctx *EmitContext, v *codenode.Accessor) RTCode {
	set := statements(v, "=new Set(", v, ")")
	if ctx.isProven(v, jsonArray) {
		return set
	}
	if !v.IsName() {
		// The write to itself makes a missing or inherited key an own one.
		return statements(v, "=Array.isArray(", v, ")?new Set(", v, "):", v)
	}
	return ifCode(isArray(v), "", set, "")
}

// EmitDependencyCall captures the return, as explained on PrepareForJsonEmitter.EmitDependencyCall.
func (RestoreFromJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepAssign(childID)
}

// Finalize still emits a noop factory, so dep-call chains resolve; isNoop lets the consumer short-circuit.
func (RestoreFromJsonEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

// restoreFromString: `new URL` and Temporal's `from` throw on a bad string, as a decoder may on bad input.
func restoreFromString(ctx *EmitContext, v *codenode.Accessor, open string) RTCode {
	return restoreText(ctx, v, codenode.Code(open, v, ")"))
}

func restoreText(ctx *EmitContext, v *codenode.Accessor, restored *codenode.Node) RTCode {
	if ctx.isProven(v, jsonString) {
		return expr(v, "=", restored)
	}
	return expr(v, "=typeof ", v, "==='string'?", restored, ":", v)
}
