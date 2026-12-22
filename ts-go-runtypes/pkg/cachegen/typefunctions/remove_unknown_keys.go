package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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

// EmitDependencyCall is an expression, never a mutation: the child factory RETURNS the clone.
func (RemoveUnknownKeysEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.Accessor())
}

// Finalize's isNoop lets the JS-side noop fastpath short-circuit dispatch.
func (RemoveUnknownKeysEmitter) Finalize(root codenode.Value) (*codenode.Node, bool) {
	return returnsInputNoop(root)
}

// EmitVisitor returns CodeE, a self-returning CodeRB, or empty CodeS, meaning the child's clone IS its accessor.
// Parents share or refuse a child that can only be shared before compiling it, so the shared arm is reached at the root.
func (emitter RemoveUnknownKeysEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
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
			return expr("new Date(", v, ".getTime())")
		case reflection.SubKindUrl:
			// Mutable (every component has a setter), so always re-wrap.
			return expr("new URL(", v, ".href)")
		case reflection.SubKindNonSerializable:
			code, _ := emitter.shareValue(rt, ctx)
			return code
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Immutable, but still a fresh instance: `clone(x).field !== x.field` must hold for every object-typed field.
			return expr("globalThis."+info.Builtin+".from(", v, ")")
		}
		return RTCode{Type: CodeS}

	case reflection.KindArray:
		return emitter.emitArray(rt, ctx, v)

	case reflection.KindTuple:
		return emitter.emitTuple(rt, ctx, v)

	case reflection.KindIndexSignature:
		// Bare index-signature dispatch (root reach-in); the object arm normally consumes sigs itself.
		return emitter.buildIndexObject(nil, v, textNode("{}"), nil, nil, []*reflection.RunType{rt}, ctx)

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

func (emitter RemoveUnknownKeysEmitter) emitObject(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, asClass bool) RTCode {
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
		accessor := v.Member(resolved.Name, resolved.IsSafeName)
		shared := safePropEmit{
			name:       resolved.Name,
			isSafeName: resolved.IsSafeName,
			optional:   resolved.Optional,
			accessor:   accessor,
			code:       identityExpr(accessor),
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
		if resolved.Optional {
			// The write is guarded, but a hoisted child body reads the member where TS lost that narrowing.
			childAccessor = ctx.nonNull(accessor)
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

	// TypeScript types what Object.create returns, not an empty literal.
	start := codenode.Code(codenode.Annotation(ctx.walker.ts().only(typeAny), false), " = {}")
	if asClass {
		start = codenode.Wrap(" = Object.create(Object.getPrototypeOf(", v.Node(), "))")
	}
	if len(indexSigs) > 0 || asClass {
		typeRT := rt
		if hasOmittedProp || asClass {
			typeRT = nil
		}
		// A key matching no signature is dropped: sharing it would break clone(x) !== x.
		return emitter.buildIndexObject(typeRT, v, start, props, collectSiblingNamedKeys(rt, ctx), indexSigs, ctx)
	}
	if len(props) == 0 {
		// The exact shape is `{}` whatever v holds.
		return RTCode{Node: textNode("return {}"), Type: CodeRB}
	}
	cloneRT := rt
	if hasOmittedProp {
		// T_<id> omits methods and non-data properties: `_r: T_<id>` triggers TS2353/TS7053.
		cloneRT = nil
	}
	clone := buildTypedObjectCloneCode(cloneRT, copyType(cloneRT, ctx), props, ctx)
	if clone.Type == CodeRB {
		// The mixed-optionality accumulator already returns.
		return clone
	}
	return wrapped("return ", clone, "", CodeRB)
}

// copyType is the type a copy is built as, `any` for one with no type of its own.
func copyType(rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if of := cloneType(rt, ctx); of != nil {
		return of
	}
	return ctx.walker.ts().only(typeAny)
}

// buildIndexObject assigns declared props after the index loop so they win any clash.
// typeRT types the copy as T_<id> under scriptc, required props first so the literal is whole from the start.
// Plain JS keeps index keys first, so outside scriptc the copy stays loose.
func (emitter RemoveUnknownKeysEmitter) buildIndexObject(typeRT *reflection.RunType, v *codenode.Accessor, start *codenode.Node, props []safePropEmit, skipNames []string, indexSigs []*reflection.RunType, ctx *EmitContext) RTCode {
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
	// No ctx.key: symbols come from a list, and a for-in key is typed `string`.
	key, symbolKey := ctx.key("k", v), ctx.element("s", nil)
	compileSigCode := func(sig *reflection.RunType, accessor *codenode.Accessor) (RTCode, bool) {
		if slot, opaque := sharedValueSlot(ctx.ResolveRef(sig.Child), ctx); opaque {
			if !emitter.shareOrRefuse(slot, "index signature values", sig, ctx) {
				return RTCode{Type: CodeNS}, false
			}
			return identityExpr(accessor), true
		}
		return safeChildCode(sig.Child, accessor, ctx)
	}
	for _, sig := range ordered {
		value, ok := compileSigCode(sig, indexRead(v, sig, ctx, key))
		if !ok {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, indexArm{keyGuard: indexSignatureKeyGuard(sig, ctx, key), key: indexKey(sig, ctx, key), value: value})
	}
	var symbolValue RTCode
	if symbolSig != nil {
		var ok bool
		symbolValue, ok = compileSigCode(symbolSig, indexRead(v, symbolSig, ctx, symbolKey))
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	var builder codeBuilder
	result := codenode.Element("_r", nil)
	requiredFirst := typeRT != nil && ctx.Profile().DataOnlyValues()
	switch {
	case requiredFirst:
		of, literal := copyType(typeRT, ctx), requiredPropLiteral(props)
		// A loose index signature node keeps an untyped copy: its T has no signature to write keys into (see looseIndexSig).
		if looseIndexSig(ctx.Profile(), typeRT, ctx.ResolveRef) {
			of = ctx.walker.ts().only(typeAny)
		} else {
			literal = cloneObjectInitCast(literal, typeRT, ctx)
		}
		builder.add("const ", result, codenode.Annotation(of, false), " = ", literal, ";")
	default:
		builder.add("const ", result, start, ";")
	}
	if len(arms) > 0 {
		builder.node(indexWalkOpen(v, key, skipNames))
		for _, arm := range arms {
			if arm.keyGuard != nil {
				writeGuardedArmCode(&builder, result, arm)
				continue
			}
			builder.add(result.Index(arm.key), " = ", arm.value.Node, ";")
			break
		}
		builder.text("}")
	}
	if symbolSig != nil {
		builder.add("for (const ", symbolKey, " of Object.getOwnPropertySymbols(", v, ")) {if (Object.prototype.propertyIsEnumerable.call(",
			v, ", ", symbolKey, ")) ", result.Index(symbolKey), " = ", symbolValue.Node, ";}")
	}
	writePropAssignmentsCode(&builder, result, props, requiredFirst)
	builder.add("return ", result)
	return builder.done(CodeRB)
}

// elementCode compiles one element slot, sharing (or refusing) a value the copy cannot rebuild.
func (emitter RemoveUnknownKeysEmitter) elementCode(child *reflection.RunType, accessor *codenode.Accessor, where string, ctx *EmitContext) (RTCode, bool) {
	if resolved := ctx.ResolveRef(child); resolved != nil {
		if slot, opaque := sharedValueSlot(resolved, ctx); opaque {
			return identityExpr(accessor), emitter.shareOrRefuse(slot, where, resolved, ctx)
		}
	}
	return safeChildCode(child, accessor, ctx)
}

// emitArray always returns a fresh array, even when elements clone to themselves: arrays are mutable.
func (emitter RemoveUnknownKeysEmitter) emitArray(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return expr(v, ".slice()")
	}
	item := ctx.element("e", nil)
	elem, ok := emitter.elementCode(rt.Child, item, "array elements", ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if isIdentityOf(ctx, elem, item) {
		return expr(v, ".slice()")
	}
	return expr(v, ".map(", itemFunction(item, nil, elem.Node, ctx), ")")
}

// itemFunction returns what elem makes of item, an optional `any` when of is nil.
func itemFunction(item *codenode.Accessor, of *codenode.TSType, elem *codenode.Node, ctx *EmitContext) *codenode.Node {
	param := codenode.Param{Local: item, Type: of}
	if of == nil {
		param.Type, param.Optional = ctx.walker.ts().only(typeAny), true
	}
	return codenode.Function(codenode.FunctionCode{Params: []codenode.Param{param}, Body: elem, Returns: true})
}

// emitTuple always returns a fresh array; optional slots keep `undefined`, no JSON `null` placeholder.
func (emitter RemoveUnknownKeysEmitter) emitTuple(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		return asTypeOfCode(rt, expr(v, ".slice()"), ctx)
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
			item := ctx.element("e", nil)
			elem, ok := emitter.elementCode(resolved.Child, item, "tuple elements", ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			if !isIdentityOf(ctx, elem, item) {
				anyTransform = true
			}
			hasRest = true
			itemType := ctx.valueType(ctx.ResolveRef(resolved.Child))
			slice := codenode.Cast(tuple.RestSlice(v, resolved), itemType.Array(), codenode.InParens)
			parts = append(parts, expr("...", slice, ".map(", itemFunction(item, itemType, elem.Node, ctx), ")"))
			continue
		}
		idx := tuple.Index(resolved, v).Src()
		accessor := tuple.Item(resolved, v, ctx)
		childAccessor := accessor
		if resolved.Optional {
			// The read is guarded, but a hoisted child body reads the slot where TS lost that narrowing.
			childAccessor = ctx.nonNull(accessor)
		}
		elem, ok := emitter.elementCode(resolved.Child, childAccessor, "tuple element "+idx, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if !isIdentityOf(ctx, elem, childAccessor) {
			anyTransform = true
			if resolved.Optional {
				elem = expr("(", accessor, " === undefined ? undefined : ", elem.Node, ")")
			}
		} else {
			elem = identityExpr(accessor)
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
		return asTypeOfCode(rt, expr(v, ".slice()"), ctx)
	}
	if len(parts) == 0 {
		return asTypeOfCode(rt, expr(v, ".slice()"), ctx)
	}
	literal := wrapped("[", joinedCodes(parts, ","), "]", CodeE)
	if hasOptional {
		// The literal has N slots, turning `[4n]` into `[4n, undefined]`: absent trailing optionals must stay absent.
		// A rest only fills once every optional is present, so the input length still bounds the copy.
		return asTypeOfCode(rt, expr(literal.Node, ".slice(0, ", v, ".length)"), ctx)
	}
	if (hasNever || hasRest) && !ctx.IsRoot() {
		// TS reads a spread literal with no contextual type as an array, and refuses a loose `any` in a `never` member.
		// The root returns `any`, so it needs no cast, and scriptc refuses a cast to a rest tuple.
		return asTypeOfCode(rt, literal, ctx)
	}
	return literal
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
	v := ctx.Accessor()
	var clauses []RTCode
	for _, m := range layout.AtomicMembers {
		if m.Resolved == nil {
			continue
		}
		read := v
		if ctx.Profile().TypedUnionArms() {
			// A guarded member reads through its own type: the validator lookup's `?.` does not narrow.
			read = castTS(m.Resolved, v, ctx)
		}
		member, ok := emitter.elementCode(m.Ref, read, "union member `"+strippedMemberLabel(m.Resolved, ctx)+"`", ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if isIdentityOf(ctx, member, read) {
			// An immutable or shared member is covered by the `return v` tail.
			continue
		}
		clauses = append(clauses, ifCode(atomicStructuralGuard(m.Resolved, ctx, v), "return ", member, ";"))
	}
	if len(clauses) == 0 {
		return RTCode{Type: CodeS}
	}
	return RTCode{Node: codenode.Code(joinedCodes(clauses, " ").Node, " return ", v), Type: CodeRB}
}

// emitScriptcClass: no untyped Object.create (static-class-handlers), so a registered class rebuilds through its handler.
// An unregistered one becomes the plain T_<id> object its JSON decoders also return.
func (emitter RemoveUnknownKeysEmitter) emitScriptcClass(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	registration, registered := scriptcClassReg(rt, ctx)
	if registered && registration.HasSerialize {
		return classDeserializeExpr(rt, RTCode{Node: classSerializeExpr(rt, v), Type: CodeE})
	}
	copied := emitter.emitObject(rt, ctx, v, false)
	if !registered || copied.Type == CodeNS {
		return copied
	}
	if copied.Type == CodeRB {
		copied = ctx.walker.wrapAsCtxFn(copied)
	}
	return classDeserializeExpr(rt, copied)
}

// emitNativeIterable always returns a fresh Map / Set: both are mutable.
func (emitter RemoveUnknownKeysEmitter) emitNativeIterable(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	ctor := "Set"
	where := []string{"Set values"}
	if isMap {
		ctor = "Map"
		where = []string{"Map keys", "Map values"}
	}
	innerTypes := iterableInnerTypes(rt, ctx)
	entry := ctx.element("e", nil)
	typeArgs := iterableTypeArgs(innerTypes, ctx)
	setIterableItemType(isMap, typeArgs, entry, ctx)
	var entryParts []RTCode
	anyTransform := false
	for i, innerType := range innerTypes {
		accessor := entry
		if isMap {
			accessor = entry.At(i)
		}
		if innerType == nil {
			if isMap {
				entryParts = append(entryParts, identityExpr(accessor))
			}
			continue
		}
		part, ok := emitter.elementCode(innerType, accessor, where[i%len(where)], ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if !isIdentityOf(ctx, part, accessor) {
			anyTransform = true
		}
		entryParts = append(entryParts, part)
	}
	if !anyTransform || len(entryParts) == 0 {
		return expr("new "+ctor+"(", v, ")")
	}
	result := ctx.element("_c", v)
	var builder codeBuilder
	builder.add("const ", result, " = new "+ctor, codenode.TypeArguments(typeArgs...), "();")
	write := ".add("
	if isMap {
		write = ".set("
	}
	// A Map entry is its key and value parts, a Set entry its one part.
	builder.add("for (const ", entry, " of ", v, ") ", result, write, joinedCodes(entryParts, ",").Node, ");return ", result, ";")
	return builder.done(CodeRB)
}

// iterableTypeArgs is a Map's `T_k, T_v` or a Set's `T_e`, nil when untyped or a slot has no named type.
func iterableTypeArgs(innerTypes []*reflection.RunType, ctx *EmitContext) []*codenode.TSType {
	if !ctx.walker.ts() {
		return nil
	}
	args := make([]*codenode.TSType, 0, len(innerTypes))
	for _, inner := range innerTypes {
		arg := ctx.valueType(ctx.ResolveRef(inner))
		if arg == nil {
			return nil
		}
		args = append(args, arg)
	}
	return args
}

// setIterableItemType types item, what a `for…of` over a Map or Set reads, from the container's iterableTypeArgs.
func setIterableItemType(isMap bool, typeArgs []*codenode.TSType, item *codenode.Accessor, ctx *EmitContext) {
	if len(typeArgs) == 0 {
		return
	}
	of := typeArgs[0]
	if isMap {
		slots := make([]codenode.TSItem, len(typeArgs))
		for i, arg := range typeArgs {
			slots[i].Type = arg
		}
		of = codenode.TupleType(slots...)
	}
	ctx.walker.setLocalType(item.Text(), of)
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
