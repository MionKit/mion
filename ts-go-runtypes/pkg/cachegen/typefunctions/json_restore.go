package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// RestoreFromJsonEmitter implements `restoreFromJsonMutate`, rebuilding the runtime shape from a JSON.parse value.
// Paired with PrepareForJsonEmitter: `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))` must deep-equal v.
// Mirrors the per-kind emitRestoreFromJson methods (ref: packages/run-types/src/nodes/**).
type RestoreFromJsonEmitter struct{}

// Args mirrors `rtArgs.vλl = 'v'`, the same single-arg shape as PrepareForJsonEmitter.
func (RestoreFromJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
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

// EmitVisitor is restoreFromJsonVisitor for the calling walker: the restore clone family calls it too.
func (RestoreFromJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	return ctx.codeForWalker(restoreFromJsonVisitor(rt, ctx))
}

// restoreFromJsonVisitor arms mirror each kind's emitRestoreFromJson; a converting arm leaves all but the exact wire
// form for validate. A bare expression (`BigInt(v)`) is emitted as `v = BigInt(v)`, so v is mutated before the
// trailing `return v`.
func restoreFromJsonVisitor(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// AtomicRunType default — noop.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindNever:
		// (ref: nodes/atomic/never.ts) — a never type cannot be decoded from JSON.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUndefined:
		// JSON has no undefined, so the parsed input may be null or missing; force-rebind (ref: nodes/atomic/undefined.ts).
		return RTCode{Code: undefinedAssign(v, ctx), Type: CodeE}

	case reflection.KindVoid:
		return RTCode{Code: undefinedAssign(v, ctx), Type: CodeE}

	case reflection.KindBigInt:
		return RTCode{Code: bigintRestoreCode(v, ctx), Type: CodeE}

	case reflection.KindSymbol:
		// Unsupported — symmetric with prepareForJson's symbol arm.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported — a RegExp is a pattern the receiver would run, not data;
		// it is dropped from the wire like a function (DataOnly strips it).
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
			structural := emitObjectJsonChildren(rt, ctx, true)
			return classRestoreCode(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreFromJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			// (ref: nodes/native/nonSerializable.ts) — RT compilation is disabled for non-serializable types.
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindPromise:
		// (ref: nodes/native/promise.ts) — a Promise is non-serializable, same as on the prepare side.
		return RTCode{Code: "", Type: CodeNS}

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
		// (ref: nodes/function/function.ts) — a function has no restore; params and return are compiled separately.
		return RTCode{Code: "", Type: CodeNS}

	case reflection.KindUnion:
		// Decodes the flat-union wire shape of emitUnionPrepareForJsonFlat (union_flat.go).
		return emitUnionRestoreFromJsonFlat(rt, ctx, v)

	case reflection.KindIntersection:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindTemplateLiteral:
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindLiteral:
		return literalRestoreFromJsonCode(rt, ctx, v)

	case reflection.KindArray:
		// Each element gets the child's restore applied in place; empty child code collapses the loop to a noop.
		if rt.Child == nil {
			return RTCode{Code: "", Type: CodeS}
		}
		return emitElementLoop(rt.Child, ctx, v, "0", v+".length")

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Code: "", Type: CodeNS}
	}
	panic("unreachable")
}

func (RestoreFromJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitLiteralRestoreFromJson is literalRestoreFromJsonCode for the calling walker: compact restore calls it too.
func emitLiteralRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(literalRestoreFromJsonCode(rt, ctx, v))
}

// literalRestoreFromJsonCode defers to the base kind, with the same flag dispatch as emitLiteralPrepareForJson.
func literalRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return RTCode{Code: bigintRestoreCode(v, ctx), Type: CodeE}
	case litSymbol:
		// Nothing is encoded, so there is no wire form to restore.
		return RTCode{Code: "", Type: CodeNS}
	}
	// Primitive literal — noop.
	return RTCode{Code: "", Type: CodeS}
}

// emitPropertyRestoreFromJson is propertyRestoreFromJsonCode for the calling walker: compact restore calls it too.
func emitPropertyRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(propertyRestoreFromJsonCode(rt, ctx, v))
}

// propertyRestoreFromJsonCode — sibling of emitPropertyPrepareForJson.
func propertyRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// Directly DataOnly-stripped value — drop the property.
		return RTCode{Code: "", Type: CodeS}
	}
	accessor := propertyAccessor(v, rt.Name, rt.IsSafeName)
	if !rt.Optional && holdsAnyValue(rt.Child, ctx) {
		// JSON dropped the key of an undefined value: the required key comes back, as the clone restore writes it.
		return RTCode{Code: accessor + " = " + requiredAnyRead(rt.Name, v, accessor) + ";", Type: CodeS}
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	if rt.Optional {
		return RTCode{
			Code: "if (" + propertyPresenceTest(rt, v, accessor) + ") {" + childRT.Code + "}",
			Type: CodeS,
		}
	}
	return childRT
}

// emitIndexSignatureRestoreFromJson is the index signature loop for the calling walker: compact restore calls it too.
func emitIndexSignatureRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(emitIndexSignaturesJsonMutate(nil, []*reflection.RunType{rt}, ctx, v, true))
}

// emitTupleRestoreFromJson throws on an array not in its fixed-length wire form when the tuple has an optional or rest
// item; a non-array is left for validation.
func emitTupleRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	var parts []string
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			parts = append(parts, childRT.Code)
		}
	}
	tuple := wireTupleOf(rt, ctx)
	if !tuple.Reshaped() {
		// its JSON is its value, so validation refuses another length
		if len(parts) == 0 {
			return RTCode{Code: "", Type: CodeS}
		}
		guard := "if (" + tupleDecodable(tuple, v) + ") {"
		if allGuarded(parts, guard) {
			return RTCode{Code: joinStatements(parts...), Type: CodeS}
		}
		return RTCode{Code: guard + joinStatements(parts...) + "}", Type: CodeS}
	}
	// fixed length only matches scriptc's typed parse, which refuses optional and rest items; drop once it takes them
	refused := v + ".length !== " + strconv.Itoa(len(tuple.Slots))
	if tuple.RestIndex >= 0 {
		refused += " || !Array.isArray(" + v + "[" + strconv.Itoa(tuple.RestIndex) + "])"
		parts = append(parts, unfoldTupleRest(v, ctx))
	}
	check := "if (" + refused + ") throw new Error(" + tupleWireErrorVar(ctx) + ");"
	return RTCode{Code: "if (Array.isArray(" + v + ")) {" + check + joinStatements(parts...) + "}", Type: CodeS}
}

// allGuarded reports parts that each open with guard already, a rest loop's own array check, so wrapping them again
// would only repeat it.
func allGuarded(parts []string, guard string) bool {
	for _, part := range parts {
		if !strings.HasPrefix(part, guard) {
			return false
		}
	}
	return true
}

// tupleDecodable gates a tuple decode; a value it rejects is left untouched for validate to refuse.
func tupleDecodable(tuple wireTupleModel, v string) string {
	if lengthFails := tuple.LengthFails(v); tuple.Tail() > 0 {
		return "Array.isArray(" + v + ") && !(" + lengthFails + ")"
	}
	return "Array.isArray(" + v + ")"
}

// tupleWireErrorVar registers the tuple decode message once per emit pass.
// Not a parse error: the router's serialization error makes a client lacking fixed-length metadata resend.
func tupleWireErrorVar(ctx *EmitContext) string {
	name := "tupWireErr"
	if !ctx.HasContextItem(name) {
		ctx.SetContextItem(name, "const "+name+" = '[mion] Can not json decode tuple: not its fixed-length wire form'")
	}
	return name
}

// unfoldTupleRest puts the last slot's rest items back in its place. A loop, not `push(...items)`: spreading a long
// rest would pass the engine's argument limit.
func unfoldTupleRest(v string, ctx *EmitContext) string {
	restVar := ctx.NextLocalVar("t")
	iVar := ctx.NextLocalVar("i")
	return "const " + restVar + " = " + v + ".pop();" +
		"for (let " + iVar + " = 0; " + iVar + " < " + restVar + ".length; " + iVar + "++) " + v + ".push(" + restVar + "[" + iVar + "])"
}

// emitTupleMemberRestoreFromJson is tupleMemberRestoreFromJsonCode for the calling walker: compact restore calls it too.
func emitTupleMemberRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(tupleMemberRestoreFromJsonCode(rt, ctx, v))
}

// tupleMemberRestoreFromJsonCode turns an optional slot's `null` back into `undefined`; a rest member restores its
// items. In the fixedTuples wire the optional slot holds the absent marker and the rest items their slot's array,
// which emitTupleRestoreFromJson then unfolds.
func tupleMemberRestoreFromJsonCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	// A function-typed slot falls through to CompileChild so its CodeNS reaches the renderer as an alwaysThrow; restoring
	// it to `undefined` would hide the unsupported shape.
	idxLit := parentTuple(ctx).Index(rt, v)
	accessor := v + "[" + idxLit + "]"
	slot := wireTupleSlotOf(rt, ctx.FixedTuples(), ctx)
	if slot.Role == slotRest {
		if slot.Short {
			return emitElementLoop(rt.Child, ctx, v, idxLit, parentTuple(ctx).RestEnd(v))
		}
		return emitElementLoop(rt.Child, ctx, accessor, "0", accessor+".length")
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	if slot.Role == slotOptional {
		// The child transform runs only on a present value.
		optionalCode := "if (" + accessor + " === " + slot.Absent + ") {" + accessor + " = undefined}"
		if childRT.Code == "" {
			return RTCode{Code: optionalCode, Type: CodeS}
		}
		return RTCode{Code: optionalCode + " else if (" + accessor + " !== undefined) {" + childRT.Code + "}", Type: CodeS}
	}
	if childRT.Code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	return childRT
}

// emitNativeIterableRestoreFromJson walks the array wire form, applies each child's restore, then rebuilds the Map / Set.
// The loop counter is an INDEX, not an entry: the array form is accessed by length (Set: v[e0], Map: v[e0][0] and [1]).
func emitNativeIterableRestoreFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	ctorName := "Map"
	if !isMap {
		ctorName = "Set"
	}

	innerTypes := iterableInnerTypes(rt, ctx)

	indexVar := ctx.NextLocalVar("e")
	var childCodes []string
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := v + "[" + indexVar + "]"
		if isMap {
			accessor = v + "[" + indexVar + "][" + strconv.Itoa(i) + "]"
		}
		ctx.SetChildAccessor(accessor)
		childRT := ctx.CompileChild(innerType, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		if childRT.Code != "" {
			childCodes = append(childCodes, childRT.Code)
		}
	}

	// Leave non-arrays for validate (`new Set(null)` makes an empty Set); mirrors emitElementLoop (json_shared.go).
	if isMap {
		okVar := ctx.NextLocalVar("ok")
		loopBody := joinStatements(childCodes...)
		body := "if (Array.isArray(" + v + ")) {let " + okVar + " = true;for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"if (!Array.isArray(" + v + "[" + indexVar + "]) || " + v + "[" + indexVar + "].length !== 2) {" + okVar + " = false; break;}" +
			loopBody + "} if (" + okVar + ") {" +
			v + " = new Map(" + v + ")}}"
		return RTCode{Code: body, Type: CodeS}
	}
	if len(childCodes) == 0 {
		return RTCode{Code: v + " = Array.isArray(" + v + ") ? new " + ctorName + "(" + v + ") : " + v, Type: CodeS}
	}
	body := "if (Array.isArray(" + v + ")) {for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
		joinStatements(childCodes...) + "} " +
		v + " = new " + ctorName + "(" + v + ")}"
	return RTCode{Code: body, Type: CodeS}
}

// EmitDependencyCall has the parent frame capture the call's return, so a `v = new Date(v)` rebind inside the inner
// function reaches the caller. Full rationale on PrepareForJsonEmitter.EmitDependencyCall.
func (RestoreFromJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

// Finalize still emits a noop factory, so dep-call chains resolve; isNoop lets the consumer short-circuit.
func (RestoreFromJsonEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

// restoreUrl: like `Temporal.X.from`, `new URL` throws on a bad string; a decoder may throw on bad input.
func restoreUrl(v string) string {
	return v + " = typeof " + v + " === 'string' ? new URL(" + v + ") : " + v
}
