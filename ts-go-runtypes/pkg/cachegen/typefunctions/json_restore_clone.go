package typefunctions

import (
	"strconv"
	"strings"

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
func (RestoreFromJsonCloneEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Vλl, "")
	}
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (RestoreFromJsonCloneEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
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
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindObjectLiteral:
		return emitObjectRestoreFromJsonClone(rt, ctx, v)

	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			return wrapRestoreWithClassSerializer(rt, ctx, v, emitObjectRestoreFromJsonClone(rt, ctx, v))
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
func restoreChildRead(childRef *reflection.RunType, accessor string, ctx *EmitContext) (wireRead, bool) {
	tmpVar := ctx.NextLocalVar("p")
	ctx.SetChildAccessor(tmpVar)
	childRT := ctx.CompileChild(childRef, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return wireRead{}, false
	}
	code := trimmedCode(childRT)
	if code.Src() == "" {
		return wireRead{value: textExpr(accessor)}, true
	}
	var prologue codeBuilder
	prologue.letChild(tmpVar, accessor, code)
	return wireRead{prologue: prologue.nodes.Done(), value: textExpr(tmpVar)}, true
}

// restoreChildToLocal prints restoreChildRead, for compact restore still on text.
func restoreChildToLocal(childRef *reflection.RunType, accessor string, ctx *EmitContext) (prologue string, expr string, ok bool) {
	read, ok := restoreChildRead(childRef, accessor, ctx)
	return read.prologue.Src(), read.value.Src(), ok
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

func emitObjectRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	return emitObjectRebuildFromJson(rt, ctx, v)
}

// restoreObjectGuard excludes built-in containers so Date/Map/Set/RegExp inputs stay untouched for validate
// while keeping cross-realm plain objects and objects with an own `constructor` key working.
func restoreObjectGuard(v string) string {
	return unknownKeysObjectGuard(v) + " && !(" + v + " instanceof Date) && !(" + v + " instanceof Map) && !(" + v + " instanceof Set) && !(" + v + " instanceof RegExp)"
}

// emitObjectRebuildFromJson rebuilds v from its declared shape into a fresh T_<id> local, never mutating v.
func emitObjectRebuildFromJson(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	rVar := ctx.NextLocalVar("r")
	reportIndexDrops(rt, ctx)

	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqPrologue, optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		read, ok := restoreChildRead(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.optional {
			optWrites.text("if (" + namedPropertyPresenceTest(slot.name, v, accessor) + ") {")
			optWrites.writeRead(read, propertyAccessor(rVar, slot.name, slot.isSafeName)+" = ", slot.childRef, ";}", ctx)
			continue
		}
		reqPrologue.nodes.Node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValueCode(slot.childRef, read.value, ctx), "", CodeE))
	}

	var restore codeBuilder
	restore.text("if (" + restoreObjectGuard(v) + ") {")
	restore.code(reqPrologue.done(CodeS))
	restore.text("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {")
	restore.code(joinedCodes(reqEntries, ","))
	restore.text("}" + restoreObjectInitCast(rt, ctx) + ";")

	if signatures := liveIndexSignatures(rt, ctx); len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitIndexSigRebuildLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar))
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}

	restore.code(optWrites.done(CodeS))
	restore.text(v + " = " + rVar + ";}")
	return ctx.codeForWalker(restore.done(CodeS))
}

func emitArrayRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("el")
	ctx.SetChildAccessor(elemVar)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	code := trimmedCode(childRT)
	if code.Src() == "" {
		return RTCode{Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	idxVar := ctx.NextLocalVar("i")
	var body codeBuilder
	body.text("if (Array.isArray(" + v + ")) {" +
		"const " + arrVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + v + ".length);" +
		"for (let " + idxVar + " = 0; " + idxVar + " < " + v + ".length; " + idxVar + "++) {")
	body.letChild(elemVar, v+"["+idxVar+"]", code)
	body.text(arrVar + "[" + idxVar + "] = " + elemVar + ";}" + v + " = " + arrVar + ";}")
	return ctx.codeForWalker(body.done(CodeS))
}

func emitNativeIterableRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	indexVar := ctx.NextLocalVar("e")
	if isMap {
		keyExpr := v + "[" + indexVar + "][0]"
		valExpr := v + "[" + indexVar + "][1]"
		keyRead, valRead := wireRead{value: textExpr(keyExpr)}, wireRead{value: textExpr(valExpr)}
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			keyRead, ok = restoreChildRead(innerTypes[0], keyExpr, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			valRead, ok = restoreChildRead(innerTypes[1], valExpr, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		okVar := ctx.NextLocalVar("ok")
		mapVar := ctx.NextLocalVar("m")
		var body codeBuilder
		body.text("if (Array.isArray(" + v + ")) {" +
			"let " + okVar + " = true;const " + mapVar + " = new Map();" +
			"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"if (!Array.isArray(" + v + "[" + indexVar + "]) || " + v + "[" + indexVar + "].length !== 2) {" + okVar + " = false; break;}")
		body.nodes.Node(keyRead.prologue)
		body.nodes.Node(valRead.prologue)
		body.text(mapVar + ".set(")
		body.code(keyRead.value)
		body.text(",")
		body.code(valRead.value)
		body.text(");}" + "if (" + okVar + ") {" + v + " = " + mapVar + ";}}")
		return ctx.codeForWalker(body.done(CodeS))
	}
	itemExpr := v + "[" + indexVar + "]"
	itemRead := wireRead{value: textExpr(itemExpr)}
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		itemRead, ok = restoreChildRead(innerTypes[0], itemExpr, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	if itemRead.prologue == nil {
		return ctx.codeForWalker(textStatements(v + " = Array.isArray(" + v + ") ? new Set(" + v + ") : " + v))
	}
	setVar := ctx.NextLocalVar("s")
	var body codeBuilder
	body.text("if (Array.isArray(" + v + ")) {" +
		"const " + setVar + " = new Set();" +
		"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {")
	body.writeRead(itemRead, setVar+".add(", nil, ");}"+v+" = "+setVar+";}", ctx)
	return ctx.codeForWalker(body.done(CodeS))
}

func emitTupleRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	tuple := wireTupleOf(rt, ctx)
	if len(tuple.Slots) == 0 {
		return RTCode{Type: CodeS}
	}
	reshaped := tuple.Reshaped()
	type slotPlan struct {
		pos       string
		optional  bool
		rest      bool
		marker    string
		childCode RTCode
		restores  bool
		localVar  string
	}
	plans := make([]slotPlan, 0, len(tuple.Slots))
	anyWork := reshaped
	for _, slot := range tuple.Slots {
		member := slot.Member
		if slot.Role == slotEmpty {
			continue
		}
		tmpVar := ctx.NextLocalVar("el")
		ctx.SetChildAccessor(tmpVar)
		childRT := ctx.CompileChild(member.Child, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		code := trimmedCode(childRT)
		restores := code.Src() != ""
		if slot.Role == slotOptional || restores {
			anyWork = true
		}
		plans = append(plans, slotPlan{
			pos:       tuple.Index(member, v),
			optional:  slot.Role == slotOptional,
			rest:      slot.Role == slotRest,
			marker:    slot.Absent,
			childCode: code,
			restores:  restores,
			localVar:  tmpVar,
		})
	}
	if !anyWork {
		return RTCode{Type: CodeS}
	}

	outVar := ctx.NextLocalVar("t")
	var body codeBuilder
	body.text("if (" + tupleDecodable(tuple, v) + ") {")
	if reshaped {
		refused := v + ".length !== " + strconv.Itoa(len(tuple.Slots))
		if tuple.RestIndex >= 0 {
			refused += " || !Array.isArray(" + v + "[" + strconv.Itoa(tuple.RestIndex) + "])"
		}
		body.text("if (" + refused + ") throw new Error(" + tupleWireErrorVar(ctx) + ");")
	}
	body.text("const " + outVar + " = [];")
	for _, plan := range plans {
		idxLit := plan.pos
		if plan.rest {
			iVar := ctx.NextLocalVar("i")
			src, start, end := v, idxLit, tuple.RestEnd(v)
			if tuple.Fixed {
				src, start = v+"["+idxLit+"]", "0"
				end = src + ".length"
			}
			body.text("for (let " + iVar + " = " + start + "; " + iVar + " < " + end + "; " + iVar + "++) {")
			if !plan.restores {
				body.text(outVar + ".push(" + src + "[" + iVar + "]);}")
			} else {
				body.letChild(plan.localVar, src+"["+iVar+"]", plan.childCode)
				body.text(outVar + ".push(" + plan.localVar + ");}")
			}
			continue
		}
		accessor := v + "[" + idxLit + "]"
		if plan.optional {
			if !tuple.Fixed {
				body.text("if (" + v + ".length > " + idxLit + ") {")
			}
			if !plan.restores {
				body.text(outVar + ".push(" + accessor + " === " + plan.marker + " ? undefined : " + accessor + ");")
			} else {
				body.text("if (" + accessor + " === " + plan.marker + ") {" + outVar + ".push(undefined);} else {let " + plan.localVar + " = " + accessor + ";if (" + plan.localVar + " !== undefined) {")
				body.code(fullStopCode(plan.childCode))
				body.text("}" + outVar + ".push(" + plan.localVar + ");}")
			}
			if !tuple.Fixed {
				body.text("}")
			}
			continue
		}
		// Leave short inputs short so validation sees the wrong length.
		if !reshaped {
			body.text("if (" + v + ".length > " + idxLit + ") {")
		}
		if !plan.restores {
			body.text(outVar + ".push(" + accessor + ");")
		} else {
			body.letChild(plan.localVar, accessor, plan.childCode)
			body.text(outVar + ".push(" + plan.localVar + ");")
		}
		if !reshaped {
			body.text("}")
		}
	}
	// Keep trailing extra items on non-reshaped tuples so validation sees the wrong length.
	if !reshaped && tuple.RestIndex < 0 {
		iVar := ctx.NextLocalVar("i")
		body.text("for (let " + iVar + " = " + strconv.Itoa(len(tuple.Slots)) + "; " + iVar + " < " + v + ".length; " + iVar + "++) {" + outVar + ".push(" + v + "[" + iVar + "]);}")
	}
	body.text(v + " = " + outVar + ";}")
	return ctx.codeForWalker(body.done(CodeS))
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

// declaredNameSkipCode is the prologue a rebuild loop opens with so an index arm never touches a declared key.
// It takes the names (collectSiblingNamedKeys: the kept AND dropped set, per G6) rather than reading the sibling-keys
// context item, which only publishSiblingNamedKeysForIndexSig callers publish, so any loop can build its chain here.
func declaredNameSkipCode(names []string, keyVar string) string {
	if len(names) == 0 {
		return ""
	}
	checks := make([]string, 0, len(names))
	for _, name := range names {
		checks = append(checks, keyVar+" === "+quoteJS(name))
	}
	return "if (" + strings.Join(checks, " || ") + ") continue;"
}

// emitIndexSigRebuildLoop copies unmatched keys untouched (validation refuses them); first matching arm wins.
func emitIndexSigRebuildLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string) (RTCode, bool) {
	accessor := v + "[" + keyVar + "]"
	copyKey := rVar + "[" + keyVar + "] = " + accessor + ";"
	var body codeBuilder
	body.text("for (const " + keyVar + " in " + v + ") {")
	// The decoder rule: a prototype-named wire key is refused, never skipped the way an encoder skips it (unsafe_keys.go).
	body.text(unsafeKeyThrow(keyVar))
	body.text(skipCode)
	fallback := copyKey
	for _, signature := range signatures {
		keyGuard := indexSignatureKeyGuard(signature, ctx, keyVar)
		read, ok := restoreChildRead(signature.Child, accessor, ctx)
		if !ok {
			return RTCode{}, false
		}
		if keyGuard == "" {
			// A catch-all string signature admits every key, so nothing after its arm can run.
			body.writeRead(read, rVar+"["+keyVar+"] = ", nil, "; continue;", ctx)
			fallback = ""
			break
		}
		body.text("if (" + keyGuard + ") {")
		body.writeRead(read, rVar+"["+keyVar+"] = ", nil, "; continue;}", ctx)
	}
	body.text(fallback + "}")
	return body.done(CodeS), true
}

// emitUnionRestoreFromJsonClone gates the union decode the way the CLONE ENCODER does, not the way the plain restore
// does: restoreFromJsonMutate is identity without an envelope, and a union of plain objects never envelopes, so identity
// would strip nothing in the commonest case. Mirroring prepareForJsonClone's atomicOnlyJsonIdentity() gate keeps the pair
// agreed on the wire and the key set.
// The layout is buildFlatLayout UNWIDENED: rjs reads exactly what pjs writes, so widening would make the decoder expect
// an envelope the encoder never wrote (compact widens because it changes the wire).
func emitUnionRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionRestoreFromJsonCloneLayout mirrors emitUnionPrepareForJsonCloneLayout; compact passes its layout.
// An index-signature member admits every key, so the object arm keeps unmatched keys.
func emitUnionRestoreFromJsonCloneLayout(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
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
	return ctx.codeForWalker(unionRestoreCode(ctx, v, layout, objectArm, true))
}

// Omits mergedPropSurvivingGuard: it checks runtime types, so wire-encoded values like Date strings would be dropped.
func emitMergedPropsRebuild(ctx *EmitContext, v string, layout FlatLayout) (RTCode, bool) {
	rVar := ctx.NextLocalVar("r")
	var restore codeBuilder
	restore.text("const " + rVar + " = {};")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, rVar, layout) {
		return RTCode{}, false
	}
	restore.text(v + " = " + rVar + ";")
	return restore.done(CodeS), true
}

func emitMergedPropsOpenRebuild(ctx *EmitContext, v string, layout FlatLayout) (RTCode, bool) {
	rVar := ctx.NextLocalVar("r")
	keyVar := ctx.NextLocalVar("k")
	var declared []string
	for _, member := range layout.ObjectMembers {
		declared = append(declared, collectSiblingNamedKeys(member.Resolved, ctx)...)
	}
	var restore codeBuilder
	restore.text("const " + rVar + " = {};")
	restore.text("for (const " + keyVar + " in " + v + ") {")
	restore.text(unsafeKeyThrow(keyVar))
	restore.text(declaredNameSkipCode(dedupSortStrings(declared), keyVar))
	restore.text(rVar + "[" + keyVar + "] = " + v + "[" + keyVar + "];}")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, rVar, layout) {
		return RTCode{}, false
	}
	restore.text(v + " = " + rVar + ";")
	return restore.done(CodeS), true
}

func writeMergedPropsRestoreInto(restore *codeBuilder, ctx *EmitContext, v, rVar string, layout FlatLayout) bool {
	for i, mp := range layout.MergedProps {
		accessor := propertyAccessor(v, mp.Name, mp.IsSafeName)
		present := namedPropertyPresenceTest(mp.Name, v, accessor)
		// The placeholder maps to absent before any child restore runs.
		if layout.PositionalMerged {
			accessor = v + "[" + strconv.Itoa(i) + "]"
			present = accessor + " !== undefined && " + accessor + " !== " + mp.Placeholder
		}
		tmpVar := ctx.NextLocalVar("p")
		propCode, ok := mergedPropRestoreCode(mp, tmpVar, layout.wireDiscAccessor(v), ctx, true)
		if !ok {
			return false
		}
		dst := propertyAccessor(rVar, mp.Name, mp.IsSafeName)
		if !mp.Required {
			restore.text("if (" + present + ") {")
		}
		if propCode.Src() == "" {
			restore.text(dst + " = " + accessor + ";")
		} else {
			restore.letChild(tmpVar, accessor, propCode)
			restore.text(dst + " = " + tmpVar + ";")
		}
		if !mp.Required {
			restore.text("}")
		}
	}
	return true
}
