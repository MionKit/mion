package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// RemoveUnknownKeysEmitter rebuilds the declared shape, never `{...v}`, so `clone(x) !== x` at every object. The
// result is typed `T`: each declared member is copied, shared per `sharedValues`, or the factory always throws. A
// class copy keeps the prototype but never runs the constructor, so `#private` fields refuse (unknown-keys-private-fields). A symbol-keyed
// property refuses (unknown-keys-symbol-key): the code cannot name the symbol, and copying every own symbol would keep undeclared
// ones; a `[k: symbol]: V` signature declares them all. `overrideRemoveUnknownKeys<T>()` is the escape hatch.
// No key-count gate: on V8, `Object.keys(x).length === N` costs more than the rebuild (1.6x slower).
type RemoveUnknownKeysEmitter struct {
	shared sharedValuesMode
}

// sharedValuesMode is the `sharedValues` option; each mode is its own family, so nested entries follow it too.
type sharedValuesMode int

const (
	sharedValuesWarn   sharedValuesMode = iota // option absent: shared, unknown-keys-function-shared / unknown-keys-non-data-shared Warning
	sharedValuesShare                          // 'share': shared, unknown-keys-value-shared Info
	sharedValuesRefuse                         // 'refuse': the factory always throws, unknown-keys-shared-value-refused
)

func (RemoveUnknownKeysEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports lets functions and promises reach EmitVisitor, which shares or refuses them per `sharedValues`.
func (RemoveUnknownKeysEmitter) Supports(rt *reflection.RunType) bool {
	return unknownKeysSupports(rt)
}

func (RemoveUnknownKeysEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType: identity is sound only when the reachable subtree is immutable; a mutable or shared one needs a body.
func (RemoveUnknownKeysEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForRemoveUnknownKeys(rt, ctx)
}

func (RemoveUnknownKeysEmitter) ReturnName() string {
	return "v"
}

// EmitDependencyCall is an expression, never a mutation statement: the child factory RETURNS the cloned
// value and the parent composes it into an expression slot, mirroring PrepareForJsonCloneEmitter.
func (RemoveUnknownKeysEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, "")
}

// Finalize's isNoop lets the JS-side noop fastpath short-circuit dispatch.
func (RemoveUnknownKeysEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

// EmitVisitor returns CodeE, a self-returning CodeRB, or empty CodeS, meaning the child's clone IS its accessor.
// Parents share or refuse a child that can only be shared before compiling it, so the shared arm is reached at the root.
func (emitter RemoveUnknownKeysEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindObjectLiteral:
		if code, shared := emitter.shareValue(rt, ctx); shared {
			return code
		}
		return emitter.emitObject(rt, ctx, v, false)

	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone:
			if ctx.Profile().StaticClassHandlers() {
				return emitter.emitScriptcClass(rt, ctx, v)
			}
			// Keeps the prototype so `instanceof` survives; a custom serializer registration is JSON-only and does not apply.
			return emitter.emitObject(rt, ctx, v, true)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitter.emitNativeIterable(rt, ctx, v)
		case reflection.SubKindDate:
			// Dates are mutable (setTime & friends), so always re-wrap.
			return textExpr("new Date(" + v + ".getTime())")
		case reflection.SubKindUrl:
			// Mutable (every component has a setter), so always re-wrap.
			return textExpr("new URL(" + v + ".href)")
		case reflection.SubKindNonSerializable:
			code, _ := emitter.shareValue(rt, ctx)
			return code
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Immutable, but still a fresh instance: `clone(x).field !== x.field` must hold for every object-typed field.
			return textExpr("globalThis." + info.Builtin + ".from(" + v + ")")
		}
		return RTCode{Type: CodeS}

	case reflection.KindArray:
		return emitter.emitArray(rt, ctx, v)

	case reflection.KindTuple:
		return emitter.emitTuple(rt, ctx, v)

	case reflection.KindIndexSignature:
		// Bare index-signature dispatch (root reach-in); the object arm normally consumes sigs itself.
		return emitter.buildIndexObject(nil, v, "{}", nil, nil, []*reflection.RunType{rt}, ctx)

	case reflection.KindUnion:
		if code, shared := emitter.shareValue(rt, ctx); shared {
			return code
		}
		return emitter.emitUnion(rt, ctx)

	case reflection.KindRegexp, reflection.KindMethod, reflection.KindFunction, reflection.KindPromise,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		code, _ := emitter.shareValue(rt, ctx)
		return code

	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection, reflection.KindTupleMember,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindPropertySignature, reflection.KindInfer,
		reflection.KindRef:
		// Immutable kinds (a bigint is not `.toString()`ed: no JSON projection here) and any / unknown / object are shared.
		return RTCode{Type: CodeS}
	}
	panic("unreachable")
}

// shareValue answers a value the copy can only share (a function or an opaque value); false for data.
func (emitter RemoveUnknownKeysEmitter) shareValue(rt *reflection.RunType, ctx *EmitContext) (RTCode, bool) {
	slot, shared := sharedValueSlot(rt, ctx)
	if !shared {
		return RTCode{}, false
	}
	if !emitter.shareOrRefuse(slot, "the value", rt, ctx) {
		return RTCode{Type: CodeNS}, true
	}
	return RTCode{Type: CodeS}, true
}

func (RemoveUnknownKeysEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// sharedValueSlot reports a value the copy can only share, and its warning; a symbol is a primitive, so it is not here.
func sharedValueSlot(rt *reflection.RunType, ctx *EmitContext) (DiagSlot, bool) {
	if rt == nil {
		return "", false
	}
	switch nonDataOf(rt, ctx) {
	case reflection.NonDataFunction:
		return SlotFunctionPropDropped, true
	case reflection.NonDataOpaque:
		return SlotNonSerializablePropDropped, true
	}
	// A `never` value cannot exist, so there is nothing to share.
	return "", false
}

// shareOrRefuse returns false to refuse, with leaf latched so DiagCodeForLeaf names unknown-keys-shared-value-refused and where.
func (emitter RemoveUnknownKeysEmitter) shareOrRefuse(slot DiagSlot, where string, leaf *reflection.RunType, ctx *EmitContext) bool {
	if emitter.shared == sharedValuesRefuse {
		refuseWith(leaf, ctx)
		return false
	}
	ctx.EmitDiagnosticSlot(slot, where)
	return true
}

// appendSharedProp keeps a non-data member by reference; a data-only T_<id> has no such member, so it drops it.
func appendSharedProp(props []safePropEmit, shared safePropEmit, ctx *EmitContext) []safePropEmit {
	if ctx.Profile().DataOnlyValues() {
		return props
	}
	return append(props, shared)
}

// refuseWith latches leaf as the reason this entry always throws; the caller returns CodeNS.
func refuseWith(leaf *reflection.RunType, ctx *EmitContext) {
	if ctx.walker.UnsupportedLeaf == nil {
		ctx.walker.UnsupportedLeaf = leaf
	}
}

// propertyWhere names a member in a warning, in the user's words.
func propertyWhere(member *reflection.RunType) string {
	return "property `" + memberLabel(member) + "`"
}

// isPrototypeMember reports a class member the copy inherits from the prototype: a method or an accessor.
func isPrototypeMember(member *reflection.RunType) bool {
	if hasFlag(member.Flags, reflection.FlagAccessor) {
		return true
	}
	return member.Kind == reflection.KindMethod && !hasFlag(member.Flags, reflection.FlagField)
}

// coveredBySymbolSig reports a symbol-keyed property whose value type is exactly the symbol signature's.
func coveredBySymbolSig(member, symbolSig *reflection.RunType, ctx *EmitContext) bool {
	if symbolSig == nil || member.Child == nil || symbolSig.Child == nil {
		return false
	}
	if member.Kind != reflection.KindProperty && member.Kind != reflection.KindPropertySignature {
		return false
	}
	memberType, sigType := ctx.ResolveRef(member.Child), ctx.ResolveRef(symbolSig.Child)
	return memberType != nil && sigType != nil && memberType.ID == sigType.ID
}

// emitObject rebuilds an object literal or a class instance from its declared members.
func (emitter RemoveUnknownKeysEmitter) emitObject(rt *reflection.RunType, ctx *EmitContext, v string, asClass bool) RTCode {
	if asClass && hasFlag(rt.Flags, reflection.FlagPrivateFields) {
		refuseWith(rt, ctx)
		return RTCode{Type: CodeNS}
	}
	var props []safePropEmit
	var indexSigs []*reflection.RunType
	var symbolSig *reflection.RunType
	hasOmittedProp := false
	for _, child := range objectMembers(rt) {
		if resolved := ctx.ResolveRef(child); resolved != nil && resolved.Kind == reflection.KindIndexSignature {
			indexSigs = append(indexSigs, resolved)
			if symbolSig == nil && isSymbolKeyedIndexSig(resolved, ctx) {
				symbolSig = resolved
			}
		}
	}
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind == reflection.KindIndexSignature {
			continue
		}
		if resolved.IsStatic {
			ctx.EmitDiagnosticSlot(SlotStaticDropped, memberLabel(resolved))
			continue
		}
		// Writing `__proto__` into the clone's literal would set its prototype from the input.
		if reflection.IsUnsafePropertyName(resolved.Name) {
			ctx.EmitDiagnosticSlot(SlotUnsafeNamePropDropped, resolved.Name)
			continue
		}
		if asClass && isPrototypeMember(resolved) {
			// The copy inherits it; an own copy would shadow the prototype and change Object.keys. Advisory only.
			ctx.EmitDiagnosticSlot(SlotMethodDropped, memberLabel(resolved))
			continue
		}
		if reflection.IsSymbolKeyedName(resolved.Name) {
			// The symbol-signature walk copies it with the signature's value type, so only an identical type is safe.
			if coveredBySymbolSig(resolved, symbolSig, ctx) {
				continue
			}
			refuseWith(resolved, ctx)
			return RTCode{Type: CodeNS}
		}
		accessor := propertyAccessor(v, resolved.Name, resolved.IsSafeName)
		shared := safePropEmit{
			name:       resolved.Name,
			isSafeName: resolved.IsSafeName,
			optional:   resolved.Optional,
			accessor:   accessor,
			code:       textExpr(accessor),
		}
		if isMethodMember(resolved.Kind) {
			// An object-literal method or a class function field is an own value: the copy shares it.
			if !emitter.shareOrRefuse(SlotFunctionPropDropped, propertyWhere(resolved), resolved, ctx) {
				return RTCode{Type: CodeNS}
			}
			hasOmittedProp = true
			props = appendSharedProp(props, shared, ctx)
			continue
		}
		if resolved.Kind != reflection.KindProperty && resolved.Kind != reflection.KindPropertySignature {
			continue
		}
		if resolved.Child == nil {
			continue
		}
		propResolved := ctx.ResolveRef(resolved.Child)
		if propResolved == nil {
			continue
		}
		if slot, opaque := sharedValueSlot(propResolved, ctx); opaque {
			if !emitter.shareOrRefuse(slot, propertyWhere(resolved), resolved, ctx) {
				return RTCode{Type: CodeNS}
			}
			hasOmittedProp = true
			props = appendSharedProp(props, shared, ctx)
			continue
		}
		if valueNonData(propResolved, ctx) != reflection.Data {
			// T_<id> has no such member (`{a: symbol}`, `{a: {b: symbol}}`): a data-only copy leaves it out too.
			hasOmittedProp = true
			if ctx.Profile().DataOnlyValues() {
				continue
			}
		}
		childAccessor := accessor
		if resolved.Optional && ctx.walker != nil {
			// The write is guarded, but a hoisted child body reads the member where TS lost that narrowing.
			childAccessor += ctx.walker.tsAnn("!")
		}
		code, ok := safeChildCode(resolved.Child, childAccessor, ctx)
		if !ok {
			// Never absorbed: dropping the property would hand back a copy missing a declared member.
			return RTCode{Type: CodeNS}
		}
		prop := safePropEmit{
			name:       resolved.Name,
			isSafeName: resolved.IsSafeName,
			optional:   resolved.Optional,
			accessor:   accessor,
			code:       code,
		}
		if isEnumerabilityGuarded(resolved) {
			prop.ownGuard = propertyIsEnumerableGuard(v, resolved.Name)
		}
		props = append(props, prop)
	}

	newObject := "{}"
	if asClass {
		newObject = "Object.create(Object.getPrototypeOf(" + v + "))"
	}
	if len(indexSigs) > 0 || asClass {
		typeRT := rt
		if hasOmittedProp || asClass {
			typeRT = nil
		}
		// A key matching no signature is dropped: sharing it would break clone(x) !== x.
		return emitter.buildIndexObject(typeRT, v, newObject, props, collectSiblingNamedKeys(rt, ctx), indexSigs, ctx)
	}
	if len(props) == 0 {
		// No declared property: the exact shape is `{}` whatever v holds, stripping ALL extras.
		return RTCode{Node: textNode("return {}"), Type: CodeRB}
	}
	cloneRT := rt
	if hasOmittedProp {
		// T_<id> omits methods and non-data properties, so annotating _r with T_<id> triggers TS2353/TS7053.
		cloneRT = nil
	}
	clone := buildSafeObjectCloneCode(cloneRT, props, ctx)
	if clone.Type == CodeRB {
		// The mixed-optionality accumulator self-returns, so splice it directly as the body.
		return clone
	}
	return wrapped("return ", clone, "", CodeRB)
}

// buildIndexObject assigns declared props after the index loop so they win any clash.
// typeRT types the copy as T_<id> under scriptc, required props first so the literal is whole from the start.
// Plain JS keeps index keys first, so outside scriptc the copy stays loose.
func (emitter RemoveUnknownKeysEmitter) buildIndexObject(typeRT *reflection.RunType, v, newObject string, props []safePropEmit, skipNames []string, indexSigs []*reflection.RunType, ctx *EmitContext) RTCode {
	var nonSymbolSigs []*reflection.RunType
	var symbolSig *reflection.RunType
	for _, sig := range indexSigs {
		if sig.Child == nil {
			continue
		}
		if isSymbolKeyedIndexSig(sig, ctx) {
			if symbolSig == nil {
				symbolSig = sig
			}
			continue
		}
		nonSymbolSigs = append(nonSymbolSigs, sig)
	}
	ordered := orderIndexSignatures(nonSymbolSigs, ctx)
	var arms []indexArm
	keyVar := ctx.NextLocalVar("k")
	symbolVar := ctx.NextLocalVar("s")
	compileSigCode := func(sig *reflection.RunType, accessor string) (RTCode, bool) {
		if slot, opaque := sharedValueSlot(ctx.ResolveRef(sig.Child), ctx); opaque {
			if !emitter.shareOrRefuse(slot, "index signature values", sig, ctx) {
				return RTCode{Type: CodeNS}, false
			}
			return textExpr(accessor), true
		}
		return safeChildCode(sig.Child, accessor, ctx)
	}
	for _, sig := range ordered {
		value, ok := compileSigCode(sig, indexRead(v, sig, ctx, keyVar))
		if !ok {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, indexArm{keyGuard: indexSignatureKeyGuard(sig, ctx, keyVar), key: indexKey(sig, ctx, keyVar), value: value})
	}
	var symbolValue RTCode
	if symbolSig != nil {
		var ok bool
		symbolValue, ok = compileSigCode(symbolSig, indexRead(v, symbolSig, ctx, symbolVar))
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	var builder codeBuilder
	requiredFirst := typeRT != nil && ctx.Profile().DataOnlyValues()
	switch {
	case requiredFirst:
		ann, initCast := cloneTypeAnn(typeRT, ctx, ": "), cloneObjectInitCast(typeRT, ctx)
		// A loose index signature node keeps an untyped copy: its T has no signature to write keys into (see looseIndexSig).
		if looseIndexSig(ctx.Profile(), typeRT, ctx.ResolveRef) {
			ann, initCast = "", ""
		}
		builder.text("const _r" + ann + " = {")
		writeRequiredPropLiteralEntriesCode(&builder, props)
		builder.text("}" + initCast + ";")
	default:
		builder.text("const _r = " + newObject + ";")
	}
	if len(arms) > 0 {
		var walkOpen strings.Builder
		writeIndexWalkOpen(&walkOpen, v, keyVar, skipNames)
		builder.text(walkOpen.String())
		for _, arm := range arms {
			if arm.keyGuard != "" {
				writeGuardedArmCode(&builder, arm)
				continue
			}
			builder.text("_r[" + arm.key + "] = ")
			builder.code(arm.value)
			builder.text(";")
			break
		}
		builder.text("}")
	}
	if symbolSig != nil {
		builder.text("for (const " + symbolVar + " of Object.getOwnPropertySymbols(" + v + ")) {")
		builder.text("if (Object.prototype.propertyIsEnumerable.call(" + v + ", " + symbolVar + ")) _r[" + symbolVar + "] = ")
		builder.code(symbolValue)
		builder.text(";}")
	}
	writePropAssignmentsCode(&builder, props, requiredFirst)
	builder.text("return _r")
	return builder.done(CodeRB)
}

// elementCode compiles one element slot, sharing (or refusing) a value the copy cannot rebuild.
func (emitter RemoveUnknownKeysEmitter) elementCode(child *reflection.RunType, accessor, where string, ctx *EmitContext) (RTCode, bool) {
	if resolved := ctx.ResolveRef(child); resolved != nil {
		if slot, opaque := sharedValueSlot(resolved, ctx); opaque {
			return textExpr(accessor), emitter.shareOrRefuse(slot, where, resolved, ctx)
		}
	}
	return safeChildCode(child, accessor, ctx)
}

// emitArray always returns a fresh array, even when elements clone to themselves: arrays are mutable.
func (emitter RemoveUnknownKeysEmitter) emitArray(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return textExpr(v + ".slice()")
	}
	elemVar := ctx.NextLocalVar("e")
	elem, ok := emitter.elementCode(rt.Child, elemVar, "array elements", ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if elem.Src() == elemVar {
		return textExpr(v + ".slice()")
	}
	return wrapped(v+".map(function("+elemVar+"){return ", elem, "})", CodeE)
}

// emitTuple always returns a fresh array; optional slots keep `undefined`, no JSON `null` placeholder.
func (emitter RemoveUnknownKeysEmitter) emitTuple(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		return asTypeOfCode(rt, textExpr(v+".slice()"), ctx)
	}
	var parts []RTCode
	hasRest := false
	anyTransform := false
	hasOptional := false
	hasNever := false
	tuple := wireTupleOf(rt, ctx)
	for _, child := range rt.Children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind != reflection.KindTupleMember || resolved.Child == nil {
			continue
		}
		if isRestTupleMember(resolved) {
			elemVar := ctx.NextLocalVar("e")
			elem, ok := emitter.elementCode(resolved.Child, elemVar, "tuple elements", ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			if elem.Src() != elemVar {
				anyTransform = true
			}
			hasRest = true
			restMap := "..." + castTS(ctx.ResolveRef(resolved.Child), "[]", tuple.RestSlice(v, resolved), ctx) + ".map(function(" + elemVar +
				typedTargetAnn(ctx.ResolveRef(resolved.Child), ctx) + "){return "
			parts = append(parts, wrapped(restMap, elem, "})", CodeE))
			continue
		}
		idx := tuple.Index(resolved, v)
		accessor := tuple.Item(resolved, v, ctx)
		childAccessor := accessor
		if resolved.Optional && ctx.walker != nil {
			// The read is guarded, but a hoisted child body reads the slot where TS lost that narrowing.
			childAccessor += ctx.walker.tsAnn("!")
		}
		elem, ok := emitter.elementCode(resolved.Child, childAccessor, "tuple element "+idx, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if elem.Src() != childAccessor {
			anyTransform = true
			if resolved.Optional {
				elem = wrapped("("+accessor+" === undefined ? undefined : ", elem, ")", CodeE)
			}
		} else {
			elem = textExpr(accessor)
		}
		if resolved.Optional {
			hasOptional = true
		}
		if child := ctx.ResolveRef(resolved.Child); child != nil && child.Kind == reflection.KindNever {
			hasNever = true
		}
		parts = append(parts, elem)
	}
	if !anyTransform {
		return asTypeOfCode(rt, textExpr(v+".slice()"), ctx)
	}
	if len(parts) == 0 {
		return asTypeOfCode(rt, textExpr(v+".slice()"), ctx)
	}
	var literal codeBuilder
	literal.text("[")
	for i, part := range parts {
		if i > 0 {
			literal.text(",")
		}
		literal.code(part)
	}
	literal.text("]")
	if hasOptional {
		// The literal always has N slots, turning `[4n]` into `[4n, undefined]`: absent trailing optionals must stay absent.
		// A rest only fills once every optional is present, so the input length still bounds the copy.
		literal.text(".slice(0, " + v + ".length)")
		return asTypeOfCode(rt, literal.done(CodeE), ctx)
	}
	if (hasNever || hasRest) && !ctx.IsRoot() {
		// TS reads a spread literal with no contextual type as an array, and refuses a loose `any` in a `never` member.
		// The root returns `any`, so it needs no cast, and scriptc refuses a cast to a rest tuple.
		return asTypeOfCode(rt, literal.done(CodeE), ctx)
	}
	return literal.done(CodeE)
}

// emitUnion refuses object members (unknown-keys-object-union): with no arm discrimination it could keep unknown keys.
func (emitter RemoveUnknownKeysEmitter) emitUnion(rt *reflection.RunType, ctx *EmitContext) RTCode {
	// The flat layout drops members DataOnly strips (functions, Promises), so share or refuse those here first.
	for _, member := range rt.Children {
		resolved := ctx.ResolveRef(member)
		if slot, shared := sharedValueSlot(resolved, ctx); shared {
			if !emitter.shareOrRefuse(slot, "union member `"+strippedMemberLabel(resolved, ctx)+"`", resolved, ctx) {
				return RTCode{Type: CodeNS}
			}
		}
	}
	layout := buildFlatLayout(rt, ctx)
	if len(layout.ObjectMembers) > 0 {
		return RTCode{Type: CodeNS}
	}
	v := ctx.Vλl
	var clauses codeBuilder
	hasClause := false
	for _, m := range layout.AtomicMembers {
		if m.Resolved == nil {
			continue
		}
		read := v
		if ctx.Profile().TypedUnionArms() {
			// A guarded member reads through its own type: the validator lookup's `?.` does not narrow.
			read = castTS(m.Resolved, "", v, ctx)
		}
		member, ok := emitter.elementCode(m.Ref, read, "union member `"+strippedMemberLabel(m.Resolved, ctx)+"`", ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if member.Src() == read {
			// An immutable or shared member is covered by the `return v` tail.
			continue
		}
		guard := atomicStructuralGuard(m.Resolved, ctx, v)
		if guard == "" {
			return RTCode{Type: CodeNS}
		}
		if hasClause {
			clauses.text(" ")
		}
		hasClause = true
		clauses.text("if (" + guard + ") return ")
		clauses.code(member)
		clauses.text(";")
	}
	if !hasClause {
		return RTCode{Type: CodeS}
	}
	clauses.text(" return " + v)
	return clauses.done(CodeRB)
}

// emitScriptcClass: no untyped Object.create (static-class-handlers), so a registered class rebuilds through its handler.
// An unregistered one becomes the plain T_<id> object its JSON decoders also return.
func (emitter RemoveUnknownKeysEmitter) emitScriptcClass(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	registration, registered := scriptcClassReg(rt, ctx)
	if registered && registration.HasSerialize {
		return classDeserializeCode(rt, textExpr(classSerializeExpr(rt, v)))
	}
	copied := emitter.emitObject(rt, ctx, v, false)
	if !registered || copied.Type == CodeNS {
		return copied
	}
	if copied.Type == CodeRB {
		copied = ctx.walker.wrapAsCtxFn(copied)
	}
	return classDeserializeCode(rt, copied)
}

// emitNativeIterable always returns a fresh Map / Set: both are mutable.
func (emitter RemoveUnknownKeysEmitter) emitNativeIterable(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	ctor := "Set"
	where := []string{"Set values"}
	if isMap {
		ctor = "Map"
		where = []string{"Map keys", "Map values"}
	}
	innerTypes := iterableInnerTypes(rt, ctx)
	entryVar := ctx.NextLocalVar("e")
	typeArgs := iterableTypeArgs(innerTypes, ctx)
	if typeArgs != "" {
		entryType := typeArgs
		if isMap {
			entryType = "[" + typeArgs + "]"
		}
		ctx.walker.setLocalVarType(entryVar, entryType)
	}
	var entryParts []RTCode
	anyTransform := false
	for i, innerType := range innerTypes {
		accessor := entryVar
		if isMap {
			accessor = entryVar + "[" + strconv.Itoa(i) + "]"
		}
		if innerType == nil {
			if isMap {
				entryParts = append(entryParts, textExpr(accessor))
			}
			continue
		}
		part, ok := emitter.elementCode(innerType, accessor, where[i%len(where)], ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if part.Src() != accessor {
			anyTransform = true
		}
		entryParts = append(entryParts, part)
	}
	if !anyTransform || len(entryParts) == 0 {
		return textExpr("new " + ctor + "(" + v + ")")
	}
	outVar := ctx.NextLocalVar("_c")
	var builder codeBuilder
	builder.text("const " + outVar + " = new " + ctor + ctx.walker.tsAnn("<"+typeArgs+">") + "();")
	if isMap {
		builder.text("for (const " + entryVar + " of " + v + ") " + outVar + ".set(")
		builder.code(entryParts[0])
		builder.text(",")
		builder.code(entryParts[1])
		builder.text(");")
	} else {
		builder.text("for (const " + entryVar + " of " + v + ") " + outVar + ".add(")
		builder.code(entryParts[0])
		builder.text(");")
	}
	builder.text("return " + outVar + ";")
	return builder.done(CodeRB)
}

// iterableTypeArgs is a Map's `T_k, T_v` or a Set's `T_e`, "" when a slot has no named type or the walk is untyped.
func iterableTypeArgs(innerTypes []*reflection.RunType, ctx *EmitContext) string {
	if ctx.walker == nil || !ctx.walker.Typed {
		return ""
	}
	refs := make([]string, 0, len(innerTypes))
	for _, inner := range innerTypes {
		resolved := ctx.ResolveRef(inner)
		if resolved == nil || resolved.ID == "" {
			return ""
		}
		refs = append(refs, TypeRef(resolved.ID))
	}
	return strings.Join(refs, ", ")
}

// isNoopForRemoveUnknownKeys must mirror the EmitVisitor arms, or the noop fastpath shares a mutable position.
// No NonDataOf guard: this family copies or shares non-data by sharedValueSlot, which the walk below asks instead.
func isNoopForRemoveUnknownKeys(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	if rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factNoopRemoveUnknownKeys, rt.ID); known {
			return verdict
		}
	}
	result := newRemoveUnknownKeysNoopWalk(ctx).check.Visit(rt)
	if rt.ID != "" {
		ctx.walker.factsStore(factNoopRemoveUnknownKeys, rt.ID, result)
	}
	return result
}

// removeUnknownKeysNoopWalk is isNoopForRemoveUnknownKeys's walk. A re-entry is unreachable (a cycle passes an
// object / class node, which answers false); true keeps the walk total.
type removeUnknownKeysNoopWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newRemoveUnknownKeysNoopWalk(ctx *EmitContext) *removeUnknownKeysNoopWalk {
	walk := &removeUnknownKeysNoopWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.removeUnknownKeysNoopVisitor, Known: walk.known,
		OnNil: true, OnReentry: true, KeepSeen: true,
	}
	return walk
}

func (walk *removeUnknownKeysNoopWalk) known(rt *reflection.RunType) (bool, bool) {
	return walk.ctx.walker.factsKnown(factNoopRemoveUnknownKeys, rt)
}

func (walk *removeUnknownKeysNoopWalk) removeUnknownKeysNoopVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {

	// Only shared, never copied (sharedValueSlot): the entry must compile so the warning fires, or the refusal throws.
	case reflection.KindFunction, reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindPromise, reflection.KindRegexp:
		return false

	// Mutable positions always need a live clone body.
	case reflection.KindObjectLiteral,
		reflection.KindArray, reflection.KindTuple, reflection.KindIndexSignature:
		return false

	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindNone, reflection.SubKindMap, reflection.SubKindSet, reflection.SubKindDate, reflection.SubKindUrl,
			reflection.SubKindNonSerializable:
			return false
		}
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Immutable, but re-materialized anyway: object identity must be fresh at every object position.
			return false
		}
		return true

	case reflection.KindProperty, reflection.KindPropertySignature:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))

	case reflection.KindTupleMember:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))

	case reflection.KindUnion:
		// A union of function / opaque members is shared whole.
		if _, shared := sharedValueSlot(rt, ctx); shared {
			return false
		}
		// An object-bearing union is unsupported, so never noop; an atomic union is identity iff every member is.
		for _, member := range rt.Children {
			if _, shared := sharedValueSlot(ctx.ResolveRef(member), ctx); shared {
				return false
			}
		}
		layout := buildFlatLayout(rt, ctx)
		if len(layout.ObjectMembers) > 0 {
			return false
		}
		for _, m := range layout.AtomicMembers {
			if m.Resolved == nil {
				continue
			}
			if !walk.check.Visit(m.Resolved) {
				return false
			}
		}
		return true

	// Immutable kinds (primitives, symbols, enums, literals, bigints, void/null/undefined/never) and any/unknown/object.
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer:
		return true
	}
	panic("unreachable")
}
