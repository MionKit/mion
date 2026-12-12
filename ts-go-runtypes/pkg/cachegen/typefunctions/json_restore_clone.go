package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// RestoreFromJsonCloneEmitter is the decode mirror of PrepareForJsonCloneEmitter. It reads the SAME keyed wire `rj`
// reads (the one `pjs` writes) but REBUILDS each object from the declared shape, which is what makes the `clone`
// strategy's "undeclared keys are dropped" promise hold for a payload mion did not write.
// Emit spells out the diverging arms; every other arm is restoreFromJsonMutate's, and recursion routes back through THIS
// emitter via ctx.CompileChild. The object arms REBIND the accessor (`v = _r`), which is why EmitDependencyCall captures
// the child's return.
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

func (RestoreFromJsonCloneEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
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

// Emit handles all container restore arms non-mutating; leaf transforms delegate to RestoreFromJsonEmitter.
func (RestoreFromJsonCloneEmitter) Emit(rt *reflection.RunType, ctx *EmitContext, codeType CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	if ctx.TypedInput() {
		return emitTypedWireRestore(rt, ctx, ctx.Vλl)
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

	case reflection.KindArray:
		return emitArrayRestoreClone(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleRestoreClone(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionRestoreFromJsonClone(rt, ctx, v)
	}
	return RestoreFromJsonEmitter{}.Emit(rt, ctx, codeType)
}

// terminated appends the `;` a statement needs before the next one.
func terminated(code string) string {
	if code == "" || strings.HasSuffix(code, "}") || strings.HasSuffix(code, ";") {
		return code
	}
	return code + ";"
}

// restoreChildToLocal compiles non-noop restores into a fresh local so accessor is never mutated.
func restoreChildToLocal(childRef *reflection.RunType, accessor string, ctx *EmitContext) (prologue string, expr string, ok bool) {
	tmpVar := ctx.NextLocalVar("p")
	ctx.SetChildAccessor(tmpVar)
	childRT := ctx.CompileChild(childRef, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return "", "", false
	}
	code := strings.TrimSpace(childRT.Code)
	if code == "" {
		return "", accessor, true
	}
	return "let " + tmpVar + " = " + accessor + ";" + terminated(code), tmpVar, true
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
	switch ctx.walker.FamilyTag {
	case "rjs", "prs", "prst", "pruk", "prc", "prck":
	default:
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
	if !canTypeRestoreShape(rt, ctx, records) || untypedIndexTarget(ctx.Profile(), rt, ctx.ResolveRef) {
		return ""
	}
	return ctx.walker.tsAnn(": " + restoreObjectTypeRef(rt, ctx))
}

func restoreObjectInitCast(rt *reflection.RunType, ctx *EmitContext) string {
	return restoreShapeInitCast(rt, ctx, false)
}

func restoreShapeInitCast(rt *reflection.RunType, ctx *EmitContext, records bool) string {
	if !canTypeRestoreShape(rt, ctx, records) || !hasOptionalConstructorProp(rt, ctx) {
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
		return RTCode{Code: "", Type: CodeNS}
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
	var restore strings.Builder
	restore.WriteString("if (" + restoreObjectGuard(v) + ") {")

	for _, child := range objectMembers(rt) {
		if signature := ctx.ResolveRef(child); signature != nil && signature.Kind == reflection.KindIndexSignature && signature.Child != nil && !symbolKeyedIndexSignatureDrop(signature, ctx) {
			indexSignatureValueDrop(signature, ctx.ResolveRef(signature.Child), ctx)
		}
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqPrologue strings.Builder
	var reqEntries []string
	var optWrites strings.Builder
	for _, slot := range slots {
		accessor := propertyAccessor(v, slot.name, slot.isSafeName)
		prologue, expr, ok := restoreChildToLocal(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if slot.optional {
			optWrites.WriteString("if (" + namedPropertyPresenceTest(slot.name, v, accessor) + ") {" + prologue + propertyAccessor(rVar, slot.name, slot.isSafeName) + " = " + brandValue(slot.childRef, expr, ctx) + ";}")
			continue
		}
		reqPrologue.WriteString(prologue)
		reqEntries = append(reqEntries, jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":"+brandValue(slot.childRef, expr, ctx))
	}

	restore.WriteString(reqPrologue.String())
	restore.WriteString("const " + rVar + restoreObjectTypeAnn(rt, ctx) + " = {" + strings.Join(reqEntries, ",") + "}" + restoreObjectInitCast(rt, ctx) + ";")

	if signatures := liveIndexSignatures(rt, ctx); len(signatures) > 0 {
		keyVar := ctx.NextLocalVar("k")
		loop, ok := emitIndexSigRebuildLoop(signatures, ctx, v, rVar, keyVar, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar))
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		restore.WriteString(loop)
	}

	restore.WriteString(optWrites.String())
	restore.WriteString(v + " = " + rVar + ";}")
	return RTCode{Code: restore.String(), Type: CodeS}
}

func emitArrayRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("el")
	ctx.SetChildAccessor(elemVar)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	code := strings.TrimSpace(childRT.Code)
	if code == "" {
		return RTCode{Code: "", Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	idxVar := ctx.NextLocalVar("i")
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + arrVar + ctx.walker.tsAnn(": unknown[]") + " = new Array(" + v + ".length);" +
		"for (let " + idxVar + " = 0; " + idxVar + " < " + v + ".length; " + idxVar + "++) {" +
		"let " + elemVar + " = " + v + "[" + idxVar + "];" + terminated(code) + arrVar + "[" + idxVar + "] = " + elemVar + ";}" +
		v + " = " + arrVar + ";}"
	return RTCode{Code: body, Type: CodeS}
}

func emitNativeIterableRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	indexVar := ctx.NextLocalVar("e")
	if isMap {
		var keyPrologue, valPrologue string
		keyExpr := v + "[" + indexVar + "][0]"
		valExpr := v + "[" + indexVar + "][1]"
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			keyPrologue, keyExpr, ok = restoreChildToLocal(innerTypes[0], keyExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			valPrologue, valExpr, ok = restoreChildToLocal(innerTypes[1], valExpr, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
		}
		okVar := ctx.NextLocalVar("ok")
		mapVar := ctx.NextLocalVar("m")
		body := "if (Array.isArray(" + v + ")) {" +
			"let " + okVar + " = true;const " + mapVar + " = new Map();" +
			"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
			"if (!Array.isArray(" + v + "[" + indexVar + "]) || " + v + "[" + indexVar + "].length !== 2) {" + okVar + " = false; break;}" +
			keyPrologue + valPrologue + mapVar + ".set(" + keyExpr + "," + valExpr + ");}" +
			"if (" + okVar + ") {" + v + " = " + mapVar + ";}}"
		return RTCode{Code: body, Type: CodeS}
	}
	var itemPrologue string
	itemExpr := v + "[" + indexVar + "]"
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		itemPrologue, itemExpr, ok = restoreChildToLocal(innerTypes[0], itemExpr, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	if itemPrologue == "" {
		return RTCode{Code: v + " = Array.isArray(" + v + ") ? new Set(" + v + ") : " + v, Type: CodeS}
	}
	setVar := ctx.NextLocalVar("s")
	body := "if (Array.isArray(" + v + ")) {" +
		"const " + setVar + " = new Set();" +
		"for (let " + indexVar + " = 0; " + indexVar + " < " + v + ".length; " + indexVar + "++) {" +
		itemPrologue + setVar + ".add(" + itemExpr + ");}" +
		v + " = " + setVar + ";}"
	return RTCode{Code: body, Type: CodeS}
}

func emitTupleRestoreClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	members := tupleMembers(rt, ctx)
	if len(members) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	reshaped := hasReshapedTupleMember(members, ctx)
	type slotPlan struct {
		pos       string
		optional  bool
		rest      bool
		marker    string
		childCode string
		localVar  string
	}
	plans := make([]slotPlan, 0, len(members))
	anyWork := reshaped
	for _, member := range members {
		if member.Child == nil || ctx.ResolveRef(member.Child) == nil {
			continue
		}
		tmpVar := ctx.NextLocalVar("el")
		ctx.SetChildAccessor(tmpVar)
		childRT := ctx.CompileChild(member.Child, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		code := strings.TrimSpace(childRT.Code)
		isRest := isRestTupleMember(member)
		marker := ""
		if member.Optional {
			anyWork = true
			marker = "null"
			if ctx.FixedTuples() {
				marker = absentMarkerOf(member.Child, ctx)
			}
		}
		if code != "" {
			anyWork = true
		}
		plans = append(plans, slotPlan{
			pos:       positionStr(member),
			optional:  member.Optional,
			rest:      isRest,
			marker:    marker,
			childCode: code,
			localVar:  tmpVar,
		})
	}
	if !anyWork {
		return RTCode{Code: "", Type: CodeS}
	}

	outVar := ctx.NextLocalVar("t")
	var body strings.Builder
	body.WriteString("if (Array.isArray(" + v + ")) {")
	if reshaped {
		refused := v + ".length !== " + strconv.Itoa(len(members))
		if restIndex := tupleRestIndex(members); restIndex >= 0 {
			refused += " || !Array.isArray(" + v + "[" + strconv.Itoa(restIndex) + "])"
		}
		body.WriteString("if (" + refused + ") throw new Error(" + tupleWireErrorVar(ctx) + ");")
	}
	body.WriteString("const " + outVar + " = [];")
	for _, plan := range plans {
		idxLit := plan.pos
		if plan.rest {
			iVar := ctx.NextLocalVar("i")
			src, start := v, idxLit
			if ctx.FixedTuples() {
				src, start = v+"["+idxLit+"]", "0"
			}
			body.WriteString("for (let " + iVar + " = " + start + "; " + iVar + " < " + src + ".length; " + iVar + "++) {")
			if plan.childCode == "" {
				body.WriteString(outVar + ".push(" + src + "[" + iVar + "]);}")
			} else {
				body.WriteString("let " + plan.localVar + " = " + src + "[" + iVar + "];" + terminated(plan.childCode) + outVar + ".push(" + plan.localVar + ");}")
			}
			continue
		}
		accessor := v + "[" + idxLit + "]"
		if plan.optional {
			if !ctx.FixedTuples() {
				body.WriteString("if (" + v + ".length > " + idxLit + ") {")
			}
			if plan.childCode == "" {
				body.WriteString(outVar + ".push(" + accessor + " === " + plan.marker + " ? undefined : " + accessor + ");")
			} else {
				body.WriteString("if (" + accessor + " === " + plan.marker + ") {" + outVar + ".push(undefined);} else {let " + plan.localVar + " = " + accessor + ";if (" + plan.localVar + " !== undefined) {" + terminated(plan.childCode) + "}" + outVar + ".push(" + plan.localVar + ");}")
			}
			if !ctx.FixedTuples() {
				body.WriteString("}")
			}
			continue
		}
		// Leave short inputs short so validation sees the wrong length.
		if !reshaped {
			body.WriteString("if (" + v + ".length > " + idxLit + ") {")
		}
		if plan.childCode == "" {
			body.WriteString(outVar + ".push(" + accessor + ");")
		} else {
			body.WriteString("let " + plan.localVar + " = " + accessor + ";" + terminated(plan.childCode) + outVar + ".push(" + plan.localVar + ");")
		}
		if !reshaped {
			body.WriteString("}")
		}
	}
	// Keep trailing extra items on non-reshaped tuples so validation sees the wrong length.
	if !reshaped && tupleRestIndex(members) < 0 {
		iVar := ctx.NextLocalVar("i")
		body.WriteString("for (let " + iVar + " = " + strconv.Itoa(len(members)) + "; " + iVar + " < " + v + ".length; " + iVar + "++) {" + outVar + ".push(" + v + "[" + iVar + "]);}")
	}
	body.WriteString(v + " = " + outVar + ";}")
	return RTCode{Code: body.String(), Type: CodeS}
}

// liveIndexSignatures filters out symbol-keyed and function-valued sigs: they emit no arm and admit no wire key.
func liveIndexSignatures(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	var live []*reflection.RunType
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind != reflection.KindIndexSignature || resolved.Child == nil || isSymbolKeyedIndexSig(resolved, ctx) {
			continue
		}
		if value := ctx.ResolveRef(resolved.Child); value == nil || isCallableValue(value, ctx) {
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
func emitIndexSigRebuildLoop(signatures []*reflection.RunType, ctx *EmitContext, v, rVar, keyVar, skipCode string) (string, bool) {
	accessor := v + "[" + keyVar + "]"
	copyKey := rVar + "[" + keyVar + "] = " + accessor + ";"
	var body strings.Builder
	body.WriteString("for (const " + keyVar + " in " + v + ") {")
	// The decoder rule: a prototype-named wire key is refused, never skipped the way an encoder skips it (unsafe_keys.go).
	body.WriteString(unsafeKeyThrow(keyVar))
	body.WriteString(skipCode)
	fallback := copyKey
	for _, signature := range signatures {
		keyGuard := indexSignatureKeyGuard(signature, ctx, keyVar)
		prologue, expr, ok := restoreChildToLocal(signature.Child, accessor, ctx)
		if !ok {
			return "", false
		}
		arm := prologue + rVar + "[" + keyVar + "] = " + expr + "; continue;"
		if keyGuard == "" {
			// A catch-all string signature admits every key, so nothing after its arm can run.
			body.WriteString(arm)
			fallback = ""
			break
		}
		body.WriteString("if (" + keyGuard + ") {" + arm + "}")
	}
	body.WriteString(fallback + "}")
	return body.String(), true
}

// emitUnionRestoreFromJsonClone gates the union decode the way the CLONE ENCODER does, not the way the plain restore
// does: restoreFromJsonMutate is identity without an envelope, and a union of plain objects never envelopes, so identity
// would strip nothing in the commonest case. Mirroring prepareForJsonClone's atomicOnlyJsonIdentity() gate keeps the pair
// agreed on the wire and the key set.
// The layout is buildFlatLayout UNWIDENED: rjs reads exactly what pjs writes, so widening would make the decoder expect
// an envelope the encoder never wrote (compact widens because it changes the wire).
func emitUnionRestoreFromJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitUnionRestoreFromJsonCloneLayout(rt, ctx, v, buildFlatLayout(rt, ctx))
}

// emitUnionRestoreFromJsonCloneLayout mirrors emitUnionPrepareForJsonCloneLayout; compact passes its widened layout.
// An index-signature member admits every key, so the object arm keeps unmatched keys.
func emitUnionRestoreFromJsonCloneLayout(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	// Every member is a JSON-identity atomic: nothing to unwrap and no declared object shape to rebuild.
	if layout.atomicOnlyJsonIdentity() {
		return RTCode{Code: "", Type: CodeS}
	}
	objectArm := emitMergedPropsRebuild
	if layout.hasIndexSignatureMember(ctx) {
		objectArm = emitMergedPropsOpenRebuild
	}
	if layout.AtomicNeedsTuple {
		return emitEnvelopedUnionRestore(ctx, v, layout, objectArm)
	}
	return emitBareUnionRestoreSafe(ctx, v, layout, objectArm)
}

// emitBareUnionRestoreSafe is the un-enveloped wire: every member round-trips raw, so the ENCODER's own guards in the
// encoder's own order pick the arm the encoder picked. An unmatched value is left for validate rather than thrown on,
// because unlike the enveloped wire a bare value IS a legal wire form here.
func emitBareUnionRestoreSafe(ctx *EmitContext, v string, layout FlatLayout, objectArm unionObjectArm) RTCode {
	prologue, dispatchArms := layout.atomicEncodeDispatch(v, ctx)
	var clauses []string

	for _, arm := range dispatchArms {
		restoreRT := ctx.CompileChild(arm.Member.Ref, CodeS)
		if restoreRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
		// An empty arm still ships: it SHADOWS the object clause below, stopping a bare `object` member being rebuilt.
		clauses = append(clauses, "if ("+arm.Guard+") {"+terminated(strings.TrimSpace(restoreRT.Code))+"}")
	}

	if len(layout.ObjectMembers) > 0 {
		body, ok := objectArm(ctx, v, layout)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if body != "" {
			guard := restoreObjectGuard(v)
			if layout.PositionalMerged {
				guard = "Array.isArray(" + v + ")"
			}
			clauses = append(clauses, "if ("+guard+") {"+body+"}")
		}
	}

	if len(clauses) == 0 {
		return RTCode{Code: "", Type: CodeS}
	}
	return RTCode{Code: prologue + strings.Join(clauses, " else "), Type: CodeS}
}

// Omits mergedPropSurvivingGuard: it checks runtime types, so wire-encoded values like Date strings would be dropped.
func emitMergedPropsRebuild(ctx *EmitContext, v string, layout FlatLayout) (string, bool) {
	rVar := ctx.NextLocalVar("r")
	var restore strings.Builder
	restore.WriteString("const " + rVar + " = {};")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, rVar, layout) {
		return "", false
	}
	restore.WriteString(v + " = " + rVar + ";")
	return restore.String(), true
}

func emitMergedPropsOpenRebuild(ctx *EmitContext, v string, layout FlatLayout) (string, bool) {
	rVar := ctx.NextLocalVar("r")
	keyVar := ctx.NextLocalVar("k")
	var declared []string
	for _, member := range layout.ObjectMembers {
		declared = append(declared, collectSiblingNamedKeys(member.Resolved, ctx)...)
	}
	var restore strings.Builder
	restore.WriteString("const " + rVar + " = {};")
	restore.WriteString("for (const " + keyVar + " in " + v + ") {")
	restore.WriteString(unsafeKeyThrow(keyVar))
	restore.WriteString(declaredNameSkipCode(dedupSortStrings(declared), keyVar))
	restore.WriteString(rVar + "[" + keyVar + "] = " + v + "[" + keyVar + "];}")
	if !writeMergedPropsRestoreInto(&restore, ctx, v, rVar, layout) {
		return "", false
	}
	restore.WriteString(v + " = " + rVar + ";")
	return restore.String(), true
}

func writeMergedPropsRestoreInto(restore *strings.Builder, ctx *EmitContext, v, rVar string, layout FlatLayout) bool {
	for i, mp := range layout.MergedProps {
		accessor := propertyAccessor(v, mp.Name, mp.IsSafeName)
		present := namedPropertyPresenceTest(mp.Name, v, accessor)
		// The placeholder maps to absent before any child restore runs.
		if layout.PositionalMerged {
			accessor = v + "[" + strconv.Itoa(i) + "]"
			present = accessor + " !== undefined && " + accessor + " !== " + mp.Placeholder
		}
		tmpVar := ctx.NextLocalVar("p")
		propCode, ok := emitMergedPropRestore(mp, tmpVar, ctx)
		if !ok {
			return false
		}
		var write string
		if propCode == "" {
			write = propertyAccessor(rVar, mp.Name, mp.IsSafeName) + " = " + accessor + ";"
		} else {
			write = "let " + tmpVar + " = " + accessor + ";" + terminated(propCode) + propertyAccessor(rVar, mp.Name, mp.IsSafeName) + " = " + tmpVar + ";"
		}
		if !mp.Required {
			write = "if (" + present + ") {" + write + "}"
		}
		restore.WriteString(write)
	}
	return true
}
