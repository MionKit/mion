package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// RestoreFromJsonCloneEmitter is the decode mirror of PrepareForJsonCloneEmitter: it reads rj's keyed wire (pjs writes it)
// but REBUILDS each object from the declared shape, so `clone` drops undeclared keys even in a payload mion did not write.
// Arms it does not spell out are restoreFromJsonMutate's, recursing back through THIS emitter via ctx.CompileChild.
// Object arms REBIND the accessor (`v = _r`), which is why EmitDependencyCall captures the child's return.
type RestoreFromJsonCloneEmitter struct{}

func (RestoreFromJsonCloneEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports mirrors the restoreFromJsonMutate supported surface.
func (RestoreFromJsonCloneEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (RestoreFromJsonCloneEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// EmitDependencyCall captures the child's return into the accessor so a rebuilt object propagates.
func (RestoreFromJsonCloneEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Accessor())
	}
	return ctx.emitDepAssign(childID)
}

func (RestoreFromJsonCloneEmitter) Finalize(root codenode.Value) (*codenode.Node, bool) {
	return returnsInputNoop(root)
}

func (RestoreFromJsonCloneEmitter) ReturnName() string { return "v" }

// IsNoopType is restoreFromJsonMutate's arms with every rebuilding arm forced false: delegating rj's predicate wholesale
// would skip the rebuild and undeclared keys would survive the decode.
func (RestoreFromJsonCloneEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForRestoreJsonSafe(rt, ctx)
}

// EmitVisitor restores containers without mutating; leaf transforms delegate to RestoreFromJsonEmitter.
func (RestoreFromJsonCloneEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, codeType CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindObjectLiteral:
		return emitObjectRestoreFromJsonClone(rt, ctx, v)

	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			return classRestoreCode(rt, ctx, v, emitObjectRestoreFromJsonClone(rt, ctx, v))
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterableRestoreClone(rt, ctx, v)
		}
		return RestoreFromJsonEmitter{}.EmitVisitor(rt, ctx, codeType)

	case reflection.KindArray:
		return emitArrayRestoreClone(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleRestoreClone(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionRestoreFromJsonClone(rt, ctx, v)

	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RestoreFromJsonEmitter{}.EmitVisitor(rt, ctx, codeType)
	}
	panic("unreachable")
}

func (RestoreFromJsonCloneEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// restoreChildRead compiles non-noop restores into a fresh local so accessor is never mutated.
func restoreChildRead(childRef *reflection.RunType, accessor *codenode.Accessor, ctx *EmitContext) (wireRead, bool) {
	tmp := ctx.element("p", accessor)
	ctx.SetChildAccessor(tmp)
	childRT := ctx.CompileChild(childRef, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return wireRead{}, false
	}
	if childRT.IsEmpty() {
		return identityRead(accessor), true
	}
	var prologue codeBuilder
	prologue.letChild(tmp, accessor, childRT)
	return wireRead{prologue: prologue.nodes.Done(), value: identityExpr(tmp)}, true
}

// canTypeRestoreObject reports whether r can be typed as T_<id> in a single-pass object literal plus optional writes.
func canTypeRestoreObject(rt *reflection.RunType, ctx *EmitContext) bool {
	return canTypeRestoreShape(rt, ctx, false)
}

// canTypeRestoreShape with records: the typed wire bodies also fill index keys into the typed literal, in one walk.
func canTypeRestoreShape(rt *reflection.RunType, ctx *EmitContext, records bool) bool {
	if rt == nil || rt.ID == "" || rt.FormatAnnotation != nil || len(rt.TypeMeta) > 0 || ctx.walker == nil {
		return false
	}
	if !familyTypedWireDecode(ctx.walker.FamilyTag) {
		return false
	}
	// Read untyped (untypedSpreadWire): a typed literal would check each `any` field with no field in the path.
	if untypedSpreadWire(ctx.Profile(), ctx.FixedTuples(), rt, ctx.walker.RefTable) {
		return false
	}
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil {
			continue
		}
		if resolved.Kind == reflection.KindIndexSignature && !records {
			return false
		}
		if (resolved.Kind == reflection.KindProperty || resolved.Kind == reflection.KindPropertySignature) && resolved.Readonly && (resolved.Optional || resolved.NonEnumerable) {
			return false
		}
		if resolved.Visibility != nil && *resolved.Visibility != reflection.VisibilityPublic {
			return false
		}
	}
	return true
}

func restoreObjectTypeAnn(rt *reflection.RunType, ctx *EmitContext) string {
	return restoreShapeTypeAnn(rt, ctx, false)
}

func restoreShapeTypeAnn(rt *reflection.RunType, ctx *EmitContext, records bool) string {
	if !canTypeRestoreShape(rt, ctx, records) || looseIndexSig(ctx.Profile(), rt, ctx.ResolveRef) {
		return ""
	}
	return ctx.walker.tsAnn(": " + restoreObjectTypeRef(rt, ctx))
}

func restoreObjectInitCast(rt *reflection.RunType, ctx *EmitContext) string {
	return restoreShapeInitCast(rt, ctx, false)
}

func restoreShapeInitCast(rt *reflection.RunType, ctx *EmitContext, records bool) string {
	if !canTypeRestoreShape(rt, ctx, records) || !hasOptionalInheritedProp(rt, ctx) {
		return ""
	}
	return ctx.walker.tsAnn(" as unknown as " + restoreObjectTypeRef(rt, ctx))
}

// restoreObjectTypeRef types a registered class as its data shape D_<id>, since its handler builds the instance.
func restoreObjectTypeRef(rt *reflection.RunType, ctx *EmitContext) string {
	if _, ok := scriptcClassReg(rt, ctx); ok {
		return ClassDataRef(rt.ID)
	}
	return TypeRef(rt.ID)
}

func emitObjectRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	return emitObjectRebuildFromJson(rt, ctx, v)
}

// restoreObjectGuard leaves Date/Map/Set/RegExp inputs for validate, and still accepts cross-realm plain objects
// and objects with an own `constructor` key.
func restoreObjectGuard(v *codenode.Accessor) *codenode.Node {
	return codenode.Code(unknownKeysObjectGuard(v), " && !(", v, " instanceof Date) && !(", v, " instanceof Map) && !(",
		v, " instanceof Set) && !(", v, " instanceof RegExp)")
}

// emitObjectRebuildFromJson rebuilds v from its declared shape into a fresh T_<id> local, never mutating v.
func emitObjectRebuildFromJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	result := ctx.element("r", v)
	reportIndexDrops(rt, ctx)

	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqPrologue, optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		read, ok := restoreChildRead(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			optWrites.add("if (", namedPropertyPresenceTest(slot.name, v, accessor), ") {")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), " = "), slot.childRef, ";}", ctx)
			continue
		}
		reqPrologue.node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, read.value, ctx), "", CodeE))
	}

	var restore codeBuilder
	restore.add("if (", restoreObjectGuard(v), ") {", reqPrologue.done(CodeS).Node,
		"const ", result, restoreObjectTypeAnn(rt, ctx)+" = {", joinedCodes(reqEntries, ",").Node, "}"+restoreObjectInitCast(rt, ctx)+";")

	if signatures := liveIndexSignatures(rt, ctx); len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitIndexSigRebuildLoop(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key))
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}

	restore.add(optWrites.done(CodeS).Node, v, " = ", result, ";}")
	return restore.done(CodeS)
}

func emitArrayRestoreClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	item := ctx.element("el", v)
	ctx.SetChildAccessor(item)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	index := ctx.counter("i")
	var body codeBuilder
	body.letChild(item, v.Index(index), childRT)
	body.add(arrVar+"[", index, "] = ", item, ";")
	return guardedCode(isArray(v), statements("const "+arrVar+ctx.walker.tsAnn(": unknown[]")+" = new Array(", v, ".length);",
		countLoop(index, "0", lengthOf(v), body.done(CodeS)).Node, v, " = "+arrVar+";"), CodeS)
}

func emitNativeIterableRestoreClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	index := ctx.counter("e")
	item := v.Index(index)
	if isMap {
		keyRead, valRead := identityRead(item.At(0)), identityRead(item.At(1))
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			keyRead, ok = restoreChildRead(innerTypes[0], item.At(0), ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			valRead, ok = restoreChildRead(innerTypes[1], item.At(1), ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		okVar := ctx.NextLocalVar("ok")
		mapVar := ctx.NextLocalVar("m")
		body := statements("if (!Array.isArray(", item, ") || ", item, ".length !== 2) {"+okVar+" = false; break;}",
			keyRead.prologue, valRead.prologue, mapVar+".set(", keyRead.value.Node, ",", valRead.value.Node, ");")
		return guardedCode(isArray(v), statements("let "+okVar+" = true;const "+mapVar+" = new Map();",
			countLoop(index, "0", lengthOf(v), body).Node, "if ("+okVar+") {", v, " = "+mapVar+";}"), CodeS)
	}
	itemRead := identityRead(item)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		itemRead, ok = restoreChildRead(innerTypes[0], item, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	if itemRead.prologue == nil {
		return statements(v, " = Array.isArray(", v, ") ? new Set(", v, ") : ", v)
	}
	setVar := ctx.NextLocalVar("s")
	var body codeBuilder
	body.writeRead(itemRead, setVar+".add(", nil, ");", ctx)
	return guardedCode(isArray(v), statements("const "+setVar+" = new Set();",
		countLoop(index, "0", lengthOf(v), body.done(CodeS)).Node, v, " = "+setVar+";"), CodeS)
}

func emitTupleRestoreClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	tuple := wireTupleOf(rt, ctx)
	if len(tuple.Slots) == 0 {
		return RTCode{Type: CodeS}
	}
	reshaped := tuple.Reshaped()
	type slotPlan struct {
		pos       *codenode.Node
		accessor  *codenode.Accessor
		optional  bool
		rest      bool
		marker    string
		childCode RTCode
		restores  bool
		local     *codenode.Accessor
	}
	plans := make([]slotPlan, 0, len(tuple.Slots))
	anyWork := reshaped
	for _, slot := range tuple.Slots {
		member := slot.Member
		if slot.Role == slotEmpty {
			continue
		}
		accessor := tuple.Read(member, v)
		local := ctx.element("el", accessor)
		ctx.SetChildAccessor(local)
		childRT := ctx.CompileChild(member.Child, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		restores := !childRT.IsEmpty()
		if slot.Role == slotOptional || restores {
			anyWork = true
		}
		plans = append(plans, slotPlan{
			pos:       tuple.Index(member, v),
			accessor:  accessor,
			optional:  slot.Role == slotOptional,
			rest:      slot.Role == slotRest,
			marker:    slot.Absent,
			childCode: childRT,
			restores:  restores,
			local:     local,
		})
	}
	if !anyWork {
		return RTCode{Type: CodeS}
	}

	outVar := ctx.NextLocalVar("t")
	var body codeBuilder
	if reshaped {
		body.throwTupleWireError(tuple.FixedLengthFails(v), ctx)
	}
	body.text("const " + outVar + " = [];")
	for _, plan := range plans {
		if plan.rest {
			index := ctx.counter("i")
			src, start, end := v, plan.pos, tuple.RestEnd(v)
			if tuple.Fixed {
				src, start, end = plan.accessor, textNode("0"), lengthOf(plan.accessor)
			}
			body.add("for (let ", index, " = ", start, "; ", index, " < ", end, "; ", index, "++) {")
			if !plan.restores {
				body.add(outVar+".push(", src.Index(index), ");}")
			} else {
				body.letChild(plan.local, src.Index(index), plan.childCode)
				body.add(outVar+".push(", plan.local, ");}")
			}
			continue
		}
		accessor := plan.accessor
		if plan.optional {
			if !tuple.Fixed {
				body.add("if (", v, ".length > ", plan.pos, ") {")
			}
			if !plan.restores {
				body.add(outVar+".push(", accessor, " === "+plan.marker+" ? undefined : ", accessor, ");")
			} else {
				body.add("if (", accessor, " === "+plan.marker+") {"+outVar+".push(undefined);} else {let ", plan.local, " = ", accessor,
					";if (", plan.local, " !== undefined) {", fullStopCode(plan.childCode).Node, "}"+outVar+".push(", plan.local, ");}")
			}
			if !tuple.Fixed {
				body.text("}")
			}
			continue
		}
		// Leave short inputs short so validation sees the wrong length.
		if !reshaped {
			body.add("if (", v, ".length > ", plan.pos, ") {")
		}
		if !plan.restores {
			body.add(outVar+".push(", accessor, ");")
		} else {
			body.letChild(plan.local, accessor, plan.childCode)
			body.add(outVar+".push(", plan.local, ");")
		}
		if !reshaped {
			body.text("}")
		}
	}
	// Keep trailing extra items on non-reshaped tuples so validation sees the wrong length.
	if !reshaped && tuple.RestIndex < 0 {
		index := ctx.counter("i")
		body.code(countLoop(index, strconv.Itoa(len(tuple.Slots)), lengthOf(v), statements(outVar+".push(", v.Index(index), ");")))
	}
	body.add(v, " = "+outVar+";")
	return guardedCode(tupleDecodable(tuple, v), body.done(CodeS), CodeS)
}

// liveIndexSignatures filters out symbol-keyed and function-valued sigs: they emit no arm and admit no wire key.
func liveIndexSignatures(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var live []*reflection.RunType
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind != reflection.KindIndexSignature || resolved.Child == nil || wireIndexSkipped(resolved, ctx) {
			continue
		}
		if ctx.ResolveRef(resolved.Child) == nil {
			continue
		}
		live = append(live, resolved)
	}
	return orderIndexSignatures(live, ctx)
}

// declaredNameSkipCode keeps an index arm off declared keys, kept AND dropped (collectSiblingNamedKeys, G6).
// It takes names, as only publishSiblingNamedKeysForIndexSig callers have the hoisted sibling set.
func declaredNameSkipCode(names []string, key *codenode.Accessor) *codenode.Node {
	if len(names) == 0 {
		return nil
	}
	checks := codenode.List{Separator: " || "}
	for _, name := range names {
		checks.Item("", key.Node(), " === "+quoteJS(name))
	}
	return codenode.Wrap("if (", checks.Done(), ") continue;")
}

// emitIndexSigRebuildLoop copies unmatched keys untouched (validation refuses them); first matching arm wins.
func emitIndexSigRebuildLoop(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node) (RTCode, bool) {
	accessor, target := v.Index(key), result.Index(key)
	var body codeBuilder
	// The decoder rule: a prototype-named wire key is refused, never skipped the way an encoder skips it (unsafe_keys.go).
	body.add("for (const ", key, " in ", v, ") {", unsafeKeyThrow(key), skip)
	catchAll := false
	for _, signature := range signatures {
		keyGuard := indexSignatureKeyGuard(signature, ctx, key)
		read, ok := restoreChildRead(signature.Child, accessor, ctx)
		if !ok {
			return RTCode{}, false
		}
		if keyGuard == nil {
			// A catch-all string signature admits every key, so nothing after its arm can run.
			body.writeRead(read, codenode.Code(target, " = "), nil, "; continue;", ctx)
			catchAll = true
			break
		}
		body.ifNode(keyGuard)
		body.text("{")
		body.writeRead(read, codenode.Code(target, " = "), nil, "; continue;}", ctx)
	}
	if !catchAll {
		body.add(target, " = ", accessor, ";")
	}
	body.text("}")
	return body.done(CodeS), true
}

// emitUnionRestoreFromJsonClone gates the union decode the way the CLONE ENCODER does, not the way the plain restore
// does: restoreFromJsonMutate is identity without an envelope, and a union of plain objects never envelopes, so identity
// would strip nothing in the commonest case. Mirroring prepareForJsonClone's atomicOnlyJsonIdentity() gate keeps the pair
// agreed on the wire and the key set.
// The layout is buildFlatLayout UNWIDENED: rjs reads exactly what pjs writes, so widening would make the decoder expect
// an envelope the encoder never wrote (compact widens because it changes the wire).
func emitUnionRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionRestoreFromJsonCloneLayout mirrors unionPrepareForJsonCloneCode; compact passes its layout.
// An index-signature member admits every key, so the object arm keeps unmatched keys.
func emitUnionRestoreFromJsonCloneLayout(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	// Every member is a JSON-identity atomic: nothing to unwrap and no declared object shape to rebuild.
	if layout.atomicOnlyJsonIdentity() {
		return RTCode{Type: CodeS}
	}
	objectArm := emitMergedPropsRebuild
	if layout.hasIndexSignatureMember(ctx) {
		objectArm = emitMergedPropsOpenRebuild
	}
	return unionRestoreCode(ctx, v, layout, objectArm, true)
}

// Omits mergedPropSurvivingGuard: it checks runtime types, so wire-encoded values like Date strings would be dropped.
func emitMergedPropsRebuild(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (RTCode, bool) {
	result := ctx.element("r", v)
	var restore codeBuilder
	restore.add("const ", result, " = {};")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, result, layout) {
		return RTCode{}, false
	}
	restore.add(v, " = ", result, ";")
	return restore.done(CodeS), true
}

func emitMergedPropsOpenRebuild(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (RTCode, bool) {
	result := ctx.element("r", v)
	key := ctx.key("k", v)
	var declared []string
	for _, member := range layout.ObjectMembers {
		declared = append(declared, collectSiblingNamedKeys(member.Resolved, ctx)...)
	}
	var restore codeBuilder
	restore.add("const ", result, " = {};for (const ", key, " in ", v, ") {", unsafeKeyThrow(key),
		declaredNameSkipCode(dedupSortStrings(declared), key), result.Index(key), " = ", v.Index(key), ";}")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, result, layout) {
		return RTCode{}, false
	}
	restore.add(v, " = ", result, ";")
	return restore.done(CodeS), true
}

func writeMergedPropsRestoreInto(restore *codeBuilder, ctx *EmitContext, v, result *codenode.Accessor, layout FlatLayout) bool {
	for i, mp := range layout.MergedProps {
		var present *codenode.Node
		accessor := v.Member(mp.Name, mp.IsSafeName)
		// The placeholder maps to absent before any child restore runs.
		if layout.PositionalMerged {
			accessor = v.At(i)
			present = codenode.Code(accessor, " !== undefined && ", accessor, " !== "+mp.Placeholder)
		} else {
			present = namedPropertyPresenceTest(mp.Name, v, accessor)
		}
		tmp := ctx.element("p", accessor)
		propCode, ok := mergedPropRestoreCode(mp, tmp, layout.wireDiscAccessor(v), ctx, true)
		if !ok {
			return false
		}
		target := result.Member(mp.Name, mp.IsSafeName)
		if !mp.Required {
			restore.add("if (", present, ") {")
		}
		if propCode.IsEmpty() {
			restore.add(target, " = ", accessor, ";")
		} else {
			restore.letChild(tmp, accessor, propCode)
			restore.add(target, " = ", tmp, ";")
		}
		if !mp.Required {
			restore.text("}")
		}
	}
	return true
}
