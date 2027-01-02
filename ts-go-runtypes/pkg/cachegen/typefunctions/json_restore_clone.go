package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"slices"
)

// RestoreFromJsonCloneEmitter is the decode mirror of PrepareForJsonCloneEmitter: it reads rj's keyed wire (pjs writes it)
// but REBUILDS each object from the declared shape, so `clone` drops undeclared keys even in a payload mion did not write.
// Arms it does not spell out are restoreFromJsonMutate's, recursing back through THIS emitter via ctx.CompileChild.
// Object arms REBIND the accessor (`v = _r`), which is why EmitDependencyCall captures the child's return.
type RestoreFromJsonCloneEmitter struct{}

func (RestoreFromJsonCloneEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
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

func (RestoreFromJsonCloneEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

func (RestoreFromJsonCloneEmitter) ReturnName() string { return "v" }

// IsNoopType is restoreFromJsonMutate's arms with every rebuilding arm forced false: delegating rj's predicate wholesale
// would skip the rebuild and undeclared keys would survive the decode.
func (RestoreFromJsonCloneEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForRestoreJsonSafe(rt, ctx)
}

// EmitVisitor restores containers without mutating; leaf transforms delegate to RestoreFromJsonEmitter.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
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
			if handlerOwnsWire(rt, ctx) {
				return scriptcClassRestoreCode(rt, ctx, v, RTCode{})
			}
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

// restoreSlotRead is restoreChildRead for a slot the literal always writes: read is undefined when the wire lacks it.
func restoreSlotRead(slot compactDeclaredSlot, accessor *codenode.Accessor, read *codenode.Node, ctx *EmitContext) (wireRead, bool) {
	tmp := ctx.element("p", accessor)
	ctx.SetChildAccessor(tmp)
	childRT := ctx.CompileChild(slot.childRef, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return wireRead{}, false
	}
	if childRT.IsEmpty() {
		return wireRead{value: expr(read)}, true
	}
	return wireRead{prologue: slot.letRead(tmp, read, childRT), value: identityExpr(tmp)}, true
}

// letRead skips an optional slot's child on undefined, which read gives for a missing key.
func (slot compactDeclaredSlot) letRead(local *codenode.Accessor, read *codenode.Node, child RTCode) *codenode.Node {
	child = fullStopCode(child)
	if slot.optional {
		child = ifCode(codenode.Code(local, "!==undefined"), "{", child, "}")
	}
	return codenode.Code("let ", local, "=", read.Ungrouped(), ";", child.Node)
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
		if isHiddenMember(resolved) {
			return false
		}
	}
	return true
}

// restoredObject declares result; with no annotation, the literal's cast types it.
func restoredObject(result *codenode.Accessor, entries []RTCode, rt *reflection.RunType, ctx *EmitContext, records bool) *codenode.Node {
	literal, of, _ := restoredLiteral(entries, rt, ctx, records)
	return declaredObject(result, literal, of)
}

func declaredObject(result *codenode.Accessor, literal *codenode.Node, of *codenode.TSType) *codenode.Node {
	return codenode.Code("const ", result, codenode.Annotation(of, false), "=", literal, ";")
}

// readRestored skips the local when isDone: no write or key check after the literal needs its name.
// Root function only: its result type types the literal, and a hoisted function has none.
func readRestored(result *codenode.Accessor, entries []RTCode, rt *reflection.RunType, ctx *EmitContext, isDone bool) (declared *codenode.Node, value RTCode) {
	literal, of, isOwnType := restoredLiteral(entries, rt, ctx, true)
	_, registered := scriptcClassReg(rt, ctx)
	isChecked := ctx.walker.options.typedWire == typedWireParse && hasParsePostConstraints(rt, ctx)
	if isDone && isOwnType && !registered && !isChecked && ctx.IsRoot() {
		return nil, RTCode{Node: literal, Type: CodeE}
	}
	return declaredObject(result, literal, of), identityExpr(result)
}

// restoredLiteral is the object and its annotation, `any` unless it is written as its own type.
func restoredLiteral(entries []RTCode, rt *reflection.RunType, ctx *EmitContext, records bool) (literal *codenode.Node, of *codenode.TSType, isOwnType bool) {
	literal, of = codenode.Wrap("{", commaCodes(entries).Node, "}"), ctx.AnyType()
	if canTypeRestoreShape(rt, ctx, records) {
		own := dataShapeType(rt, ctx)
		if !looseIndexSig(ctx.Profile(), rt, ctx.ResolveRef) {
			own = writableRecordType(own, rt, ctx)
			return restoredCast(literal, own, rt, ctx), own, true
		}
		if hasOptionalInheritedProp(rt, ctx) {
			return restoredCast(literal, own, rt, ctx), nil, true
		}
	}
	return literal, of, false
}

// writableRecordType: a copy's keys are written one by one, which TS refuses on a readonly index signature.
func writableRecordType(of *codenode.TSType, rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	isReadonly := func(child *reflection.RunType) bool {
		member := ctx.ResolveRef(child)
		return member != nil && member.Kind == reflection.KindIndexSignature && member.Readonly
	}
	if of == nil || !slices.ContainsFunc(objectMembers(rt), isReadonly) {
		return of
	}
	return ctx.walker.ts().only(codenode.GenericNameType(codenode.Mutable, of))
}

// restoredCast goes through unknown only when the literal lacks an inherited name, one no restore writes.
// Else still a cast: exactOptionalPropertyTypes refuses the explicit undefined.
func restoredCast(literal *codenode.Node, of *codenode.TSType, rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if !hasOptionalInheritedProp(rt, ctx) {
		return literal
	}
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved != nil && resolved.Optional && isInheritedPropertyName(resolved.Name) && !restoresKey(resolved, ctx) {
			return inheritedCast(literal, of, rt, ctx)
		}
	}
	return codenode.Cast(literal, of, 0)
}

func emitObjectRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	return emitObjectRebuildFromJson(rt, ctx, v)
}

// restoreObjectGuard leaves Date/Map/Set/RegExp inputs for validate, and still accepts cross-realm plain objects
// and objects with an own `constructor` key.
func restoreObjectGuard(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	return allOf(objectUnproven(ctx, v), codenode.Code(codenode.Not(v, " instanceof Date"), "&&", codenode.Not(v, " instanceof Map"), "&&", codenode.Not(v, " instanceof Set"), "&&", codenode.Not(v, " instanceof RegExp")))
}

// emitObjectRebuildFromJson rebuilds v into a fresh local, never mutating the input.
func emitObjectRebuildFromJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	result := ctx.element("r", v)
	reportIndexDrops(rt, ctx)

	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqPrologue, optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			reqEntries = append(reqEntries, slot.absentEntry()...)
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		read, ok := wireRead{}, false
		if slot.restoresName {
			read, ok = restoreSlotRead(slot, accessor, ownRead(slot.name, v, accessor), ctx)
		} else {
			read, ok = restoreChildRead(slot.childRef, accessor, ctx)
		}
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.writtenLate() {
			optWrites.add("if(", namedPropertyPresenceTest(slot.name, v, accessor), "){")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), "="), slot.childRef, "}", ctx)
			continue
		}
		if holdsAnyValue(slot.childRef, ctx) {
			read.value = expr(ownRead(slot.name, v, accessor))
		}
		reqPrologue.node(read.prologue)
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, read.value, ctx)))
	}

	var restore codeBuilder
	restore.add("if(", restoreObjectGuard(ctx, v), "){", reqPrologue.done(CodeS).Node,
		restoredObject(result, reqEntries, rt, ctx, false))

	if signatures := decodedIndexSignatures(rt, ctx); len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitIndexSigRebuildLoop(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key))
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}

	restore.add(optWrites.done(CodeS).Node, v, "=", result, "}")
	return restore.done(CodeS)
}

func emitArrayRestoreClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	ctx.SetChildAccessor(item)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	result := ctx.element("a", v)
	var body codeBuilder
	body.letChild(item, v.Index(index), childRT)
	body.add(result.Index(index), "=", item, ";")
	return whenArray(ctx, v, statements("const ", result, codenode.Annotation(ctx.walker.ts().only(typeUnknownList), false), "=", newListLike(ctx, v), ";",
		countLoop(index, lengthOf(v), body.done(CodeS)).Node, v, "=", result, ";"))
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
		result := ctx.element("m", v)
		body := statements("if(!Array.isArray(", item, ")||", item, ".length!==2){"+okVar+"=false;break}",
			keyRead.prologue, valRead.prologue, result, ".set(", keyRead.value.Node, ",", valRead.value.Node, ");")
		return whenArray(ctx, v, statements("let "+okVar+"=true;const ", result, "=new Map();",
			countLoop(index, lengthOf(v), body).Node, "if("+okVar+"){", v, "=", result, "}"))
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
		return setFromArray(ctx, v)
	}
	result := ctx.element("s", v)
	var body codeBuilder
	body.writeRead(itemRead, codenode.Code(result, ".add("), nil, ");", ctx)
	return whenArray(ctx, v, statements("const ", result, "=new Set();",
		countLoop(index, lengthOf(v), body.done(CodeS)).Node, v, "=", result, ";"))
}

func emitTupleRestoreClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	tuple := wireTupleOf(rt, ctx)
	if len(tuple.Slots) == 0 {
		return RTCode{Type: CodeS}
	}
	reshaped := tuple.Reshaped()
	type slotPlan struct {
		slot     wireTupleSlot
		pos      *codenode.Node
		accessor *codenode.Accessor
		// index is the rest loop's counter, nil for any other slot.
		index     *codenode.Accessor
		restEnd   *codenode.Node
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
		var index *codenode.Accessor
		var restEnd *codenode.Node
		if slot.Role == slotRest {
			src, start, end := v, tuple.RestIndex, tuple.RestEnd(v)
			if tuple.Fixed {
				src, start, end = accessor, 0, lengthOf(accessor)
			}
			index, restEnd = ctx.counterFrom("i", start), end
			accessor = src.Index(index)
		}
		local := ctx.element("el", accessor)
		ctx.SetChildAccessor(local)
		childRT := ctx.CompileChild(member.Child, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		restores := !childRT.IsEmpty()
		if slot.RestoresAbsent || restores {
			anyWork = true
		}
		plans = append(plans, slotPlan{
			pos:       tuple.Index(member, v),
			accessor:  accessor,
			slot:      slot,
			index:     index,
			restEnd:   restEnd,
			childCode: childRT,
			restores:  restores,
			local:     local,
		})
	}
	if !anyWork {
		return RTCode{Type: CodeS}
	}

	result := ctx.element("t", v)
	var body codeBuilder
	if reshaped {
		body.throwTupleWireError(tuple.FixedLengthFails(v), ctx)
	}
	body.add("const ", result, codenode.Annotation(ctx.walker.ts().only(typeAnyList), false), "=[];")
	for _, plan := range plans {
		accessor := plan.accessor
		if plan.index != nil {
			var push codeBuilder
			if !plan.restores {
				push.add(result, ".push(", accessor, ");")
			} else {
				push.letChild(plan.local, accessor, plan.childCode)
				push.add(result, ".push(", plan.local, ");")
			}
			body.code(countLoop(plan.index, plan.restEnd, push.done(CodeS)))
			continue
		}
		if plan.slot.Role == slotOptional && (plan.restores || plan.slot.RestoresAbsent) {
			if !tuple.Fixed {
				body.add("if(", v, ".length>", plan.pos, "){")
			}
			if !plan.restores {
				body.add(result, ".push(", accessor, "==="+plan.slot.Absent+"?undefined:", accessor, ");")
			} else {
				if plan.slot.RestoresAbsent {
					body.add("if(", accessor, "==="+plan.slot.Absent+"){", result, ".push(undefined)}else")
				}
				body.add("{let ", plan.local, "=", accessor, ";if(", plan.local, "!==undefined){", fullStopCode(plan.childCode).Node, "}",
					result, ".push(", plan.local, ")}")
			}
			if !tuple.Fixed {
				body.text("}")
			}
			continue
		}
		// Leave short inputs short so validation sees the wrong length.
		if !reshaped {
			body.add("if(", v, ".length>", plan.pos, "){")
		}
		if !plan.restores {
			body.add(result, ".push(", accessor, ");")
		} else {
			body.letChild(plan.local, accessor, plan.childCode)
			body.add(result, ".push(", plan.local, ");")
		}
		if !reshaped {
			body.text("}")
		}
	}
	// Keep trailing extra items on non-reshaped tuples so validation sees the wrong length.
	if !reshaped && tuple.RestIndex < 0 {
		index := ctx.counterFrom("i", len(tuple.Slots))
		body.code(countLoop(index, lengthOf(v), statements(result, ".push(", v.Index(index), ");")))
	}
	body.add(v, "=", result, ";")
	return underGuard(tupleDecodable(ctx, tuple, v), body.done(CodeS))
}

// liveIndexSignatures filters out symbol-keyed and function-valued sigs: they emit no arm and admit no wire key.
// A `never` value stays where the family refuses it: any matching key is an error.
func liveIndexSignatures(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var live []*reflection.RunType
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind != reflection.KindIndexSignature || resolved.Child == nil || isSymbolKeyedIndexSig(resolved, ctx) {
			continue
		}
		if wireIndexSkipped(resolved, ctx) && !(ctx.refusesNever() && isNeverValue(resolved.Child, ctx)) {
			continue
		}
		if ctx.ResolveRef(resolved.Child) == nil {
			continue
		}
		live = append(live, resolved)
	}
	return orderIndexSignatures(live, ctx)
}

// decodedIndexSignatures is liveIndexSignatures for a decoder, which refuses no key (withoutIdleKeyFormats).
func decodedIndexSignatures(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	return orderIndexSignatures(withoutIdleKeyFormats(liveIndexSignatures(rt, ctx), ctx, isNoopForRestoreJsonSafe), ctx)
}

// declaredNameSkipCode keeps an index arm off declared keys, kept AND dropped (collectSiblingNamedKeys, G6).
// It takes names, as only publishSiblingNamedKeysForIndexSig callers have the hoisted sibling set.
func declaredNameSkipCode(names []string, key *codenode.Accessor) *codenode.Node {
	if len(names) == 0 {
		return nil
	}
	checks := codenode.List{Separator: "||"}
	for _, name := range names {
		checks.Item("", key.Node(), "==="+quoteJS(name))
	}
	return codenode.Wrap("if(", checks.Done(), ")continue;")
}

// emitIndexSigRebuildLoop copies unmatched keys untouched (validation refuses them); first matching arm wins.
func emitIndexSigRebuildLoop(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node) (RTCode, bool) {
	accessor, target := v.Index(key), result.Index(key)
	var body codeBuilder
	// The decoder rule: a prototype-named wire key is refused, never skipped the way an encoder skips it (unsafe_keys.go).
	body.add("for(const ", key, " in ", v, "){", unsafeKeyThrow(key), skip)
	catchAll := false
	for _, signature := range signatures {
		keyGuard := indexSignatureKeyGuard(signature, ctx, key)
		read, ok := restoreChildRead(signature.Child, accessor, ctx)
		if !ok {
			return RTCode{}, false
		}
		if keyGuard == nil {
			// A catch-all string signature admits every key, so nothing after its arm can run.
			body.writeRead(read, codenode.Code(target, "="), nil, ";", ctx)
			catchAll = true
			break
		}
		body.ifNode(keyGuard)
		body.text("{")
		body.writeRead(read, codenode.Code(target, "="), nil, ";continue}", ctx)
	}
	if !catchAll {
		body.add(target, "=", accessor, ";")
	}
	body.text("}")
	return body.done(CodeS), true
}

// emitUnionRestoreFromJsonClone shares the clone encoder's gate: restoreFromJsonMutate's would keep undeclared keys.
// The layout is that encoder's keyed one: compact's may expect an envelope it never wrote.
func emitUnionRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionRestoreFromJsonCloneLayout mirrors unionPrepareForJsonCloneCode; compact passes its layout.
// An index-signature member admits every key, so the object arm keeps unmatched keys.
func emitUnionRestoreFromJsonCloneLayout(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	// Nothing to unwrap or write back, and no object shape to rebuild.
	if layout.atomicOnlyJsonIdentity(ctx) && !layout.restoresDroppedKey(ctx) {
		return RTCode{Type: CodeS}
	}
	return unionRestoreCode(ctx, v, layout, emitMergedPropsRebuild, true)
}

// Omits mergedPropSurvivingGuard: it checks runtime types, so wire-encoded values like Date strings would be dropped.
func emitMergedPropsRebuild(ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) (RTCode, bool) {
	result := ctx.element("r", v)
	var restore codeBuilder
	restore.add("const ", result, emptyCopy(ctx), ";")
	if layout.hasIndexSignatureMember(ctx) {
		key := ctx.key("k", v)
		var declared []string
		for _, member := range layout.ObjectMembers {
			declared = append(declared, collectSiblingNamedKeys(member.Resolved, ctx)...)
		}
		restore.add("for(const ", key, " in ", v, "){", unsafeKeyThrow(key),
			declaredNameSkipCode(dedupSortStrings(declared), key), result.Index(key), "=", v.Index(key), "}")
	}
	if !writeMergedPropsRestoreInto(&restore, ctx, v, result, layout) {
		return RTCode{}, false
	}
	restore.add(v, "=", result, ";")
	return restore.done(CodeS), true
}

func writeMergedPropsRestoreInto(restore *codeBuilder, ctx *EmitContext, v, result *codenode.Accessor, layout FlatLayout) bool {
	for i, mp := range layout.MergedProps {
		// The placeholder maps to absent before any child restore runs.
		accessor, present := layout.slot(i, v)
		wireValue := accessor.Node()
		if mp.Required && !layout.PositionalMerged && len(mp.RestoresKeyIn) > 0 {
			wireValue = ownRead(mp.Name, v, accessor)
		}
		tmp := ctx.element("p", accessor)
		propCode, ok := mergedPropRestoreCode(mp, tmp, v, layout, ctx, true)
		if !ok {
			return false
		}
		target := result.Member(mp.Name, mp.IsSafeName)
		if !mp.Required {
			restore.add("if(", present, "){")
		}
		if propCode.IsEmpty() {
			restore.add(target, "=", wireValue.Ungrouped(), ";")
		} else {
			restore.add("let ", tmp, "=", wireValue.Ungrouped(), ";", fullStopCode(propCode).Node, target, "=", tmp, ";")
		}
		if !mp.Required {
			restore.text("}")
			if guard, writes := layout.droppedKeyGuard(mp, v, ctx); writes {
				if guard != nil {
					restore.add("else if(", guard.Ungrouped(), ")")
				} else {
					restore.text("else ")
				}
				restore.add(target, "=undefined;")
			}
		}
	}
	return true
}
