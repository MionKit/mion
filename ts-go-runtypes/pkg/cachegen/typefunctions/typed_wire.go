package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireRead: prologue statements (nil: none) run before value, an expression.
// value is text mion wrote, or a dependency child's call node: the walker's frame result.
type wireRead struct {
	prologue *codenode.Node
	value    RTCode
}

func (builder *codeBuilder) writeRead(read wireRead, before any, ref *reflection.RunType, after string, ctx *EmitContext) {
	builder.add(read.prologue, before, brandValue(ref, read.value, ctx).Node.Ungrouped(), after)
}

// checkedRead reads value once prologue has run.
func checkedRead(prologue *codenode.Node, value RTCode) (wireRead, bool) {
	return wireRead{prologue: prologue, value: value}, true
}

// leafRead takes a parse.go leaf check as the prologue.
func leafRead(check RTCode, v *codenode.Accessor) (wireRead, bool) {
	if check.Type == CodeNS {
		return wireRead{}, false
	}
	return checkedRead(check.Node, identityExpr(v))
}

func identityRead(accessor *codenode.Accessor) wireRead {
	return wireRead{value: identityExpr(accessor)}
}

// spellsLocal reports that the read's code uses local, so the caller must bind it.
func (read wireRead) spellsLocal(local *codenode.Accessor) bool {
	return codenode.ReadsLocal(read.prologue, local) || codenode.ReadsLocal(read.value.Node, local)
}

// valueType is rt's T_<id>, nil in untyped output.
func (ctx *EmitContext) valueType(rt *reflection.RunType) *codenode.TSType {
	if rt == nil {
		return nil
	}
	return ctx.walker.ts().name(valueName(rt.ID))
}

// dataShapeType types a literal of rt's members: a class whose handler builds the instance has its own data type.
func dataShapeType(rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if _, isRegistered := scriptcClassReg(rt, ctx); isRegistered {
		return ctx.walker.ts().name(codenode.TypeName{Module: codenode.ClassData, ID: rt.ID})
	}
	return ctx.valueType(rt)
}

func typedTargetAnn(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	return codenode.Annotation(ctx.valueType(rt), false)
}

// typedArrayTargetAnn: a readonly T_<id> takes no writes, so the array a restore fills is `T_<id>[number][]`.
func typedArrayTargetAnn(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if rt == nil || !rt.Readonly {
		return typedTargetAnn(rt, ctx)
	}
	return codenode.Annotation(ctx.valueType(rt).Items().Array(), false)
}

// typedCollectionTargetAnn: a read-only T_<id> has no `set` / `add`, so a restore fills the writable type.
func typedCollectionTargetAnn(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if writable := writableCollectionType(rt, ctx); writable != nil {
		return codenode.Annotation(writable, false)
	}
	return typedTargetAnn(rt, ctx)
}

// writableCollectionType is the `Map<K,V>` / `Set<E>` behind a read-only one, nil when rt is writable or untyped.
func writableCollectionType(rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if !rt.Readonly {
		return nil
	}
	typeArgs := iterableTypeArgs(iterableInnerTypes(rt, ctx), ctx)
	if len(typeArgs) == 0 {
		return nil
	}
	if rt.SubKind == reflection.SubKindMap {
		return codenode.GenericType("Map", typeArgs...)
	}
	return codenode.GenericType("Set", typeArgs...)
}

// bindWireLocal types local, a possible hoisted context fn param, as ref's wire; its read casts to the result.
func bindWireLocal(ref *reflection.RunType, local *codenode.Accessor, ctx *EmitContext) *codenode.TSType {
	wire := wireTypeOf(ref, ctx)
	ctx.walker.setLocalType(local.Text(), wire)
	return wire
}

// wireTypeOf is the type wireNameOf names, nil in untyped output.
func wireTypeOf(ref *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	return ctx.walker.ts().name(wireNameOf(ref, ctx))
}

// setTypeLocal types local, a possible hoisted context fn param, as ref's T_<id>.
func setTypeLocal(ref *reflection.RunType, local *codenode.Accessor, ctx *EmitContext) {
	ctx.walker.setLocalType(local.Text(), ctx.valueType(ctx.ResolveRef(ref)))
}

// wireNameOf names ref's JSON wire type, in untyped output too; no id where it names none.
func wireNameOf(ref *reflection.RunType, ctx *EmitContext) codenode.TypeName {
	resolved := ctx.ResolveRef(ref)
	if resolved == nil || ctx.walker == nil {
		return codenode.TypeName{}
	}
	if isBrandedPrimitive(resolved) {
		return valueName(resolved.ID)
	}
	// A plain compact decode reads an untyped wire, so it has no C_<id> to cast to.
	if ctx.wireForm() == wireCompact && ctx.walker.options.typedWire != 0 && !ctx.TypedInput() {
		return codenode.TypeName{}
	}
	return ctx.wireName(resolved.ID)
}

// wireIndexRead casts a value that may be `null` to its wire type: scriptc throws on `!` past a `null`.
func wireIndexRead(obj *codenode.Accessor, sig *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Accessor {
	if wire := wireTypeOf(sig.Child, ctx); wire != nil && jsonKindsVisitor(sig.Child, ctx, ctx.wireForm())&jsonNull != 0 {
		return obj.Index(indexKey(sig, ctx, key)).As(wire, 0)
	}
	return indexRead(obj, sig, ctx, key)
}

// wireForm is the wire this walk reads or writes: compact for the compact families, keyed otherwise.
func (ctx *EmitContext) wireForm() wireForm {
	if ctx.walker == nil {
		return wireKeyed
	}
	return familyWireForm(ctx.walker.FamilyTag)
}

// wireName names typeID's wire type in this walk's wire form: W_<id> or C_<id>.
func (ctx *EmitContext) wireName(typeID string) codenode.TypeName {
	if ctx.walker == nil {
		return codenode.TypeName{Module: codenode.WireType, ID: typeID}
	}
	return familyWireName(ctx.walker.FamilyTag, typeID)
}

// wireType is nil in untyped output.
func (ctx *EmitContext) wireType(rt *reflection.RunType) *codenode.TSType {
	return ctx.walker.ts().name(ctx.wireName(rt.ID))
}

// isBrandedPrimitive: `string & {brand}` is written as the bare primitive; a branded Date or list keeps its T_<id>.
func isBrandedPrimitive(rt *reflection.RunType) bool {
	return rt != nil && rt.ID != "" && len(rt.TypeMeta) > 0 &&
		(isPrimitiveFormatKind(rt.Kind) || rt.Kind == reflection.KindLiteral || rt.Kind == reflection.KindEnum)
}

func innerTypeAt(types []*reflection.RunType, index int) *reflection.RunType {
	if index < len(types) {
		return types[index]
	}
	return nil
}

// brandValue casts the value of a branded primitive or template child to its T_<id> in TS, where it lands in a typed slot:
// an inlined check of a template leaves it a plain string.
func brandValue(ref *reflection.RunType, value RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || ref == nil {
		return value
	}
	resolved := ctx.ResolveRef(ref)
	if !isBrandedPrimitive(resolved) && (resolved == nil || resolved.Kind != reflection.KindTemplateLiteral) {
		return value
	}
	return asTypeOfCode(resolved, value, ctx)
}

// emitTypedWireLooseFallbackCode points the walker and its frame at an any local, so child dep calls assign back to it.
func emitTypedWireLooseFallbackCode(v *codenode.Accessor, ctx *EmitContext, emit func(tmp *codenode.Accessor) RTCode) (wireRead, bool) {
	tmp := ctx.element("u", v)
	previous := ctx.accessor
	ctx.accessor = tmp
	rtCode := ctx.walker.looseFrame(tmp, func() RTCode { return emit(tmp) })
	ctx.accessor = previous
	if rtCode.Type == CodeNS {
		return wireRead{}, false
	}
	if rtCode.IsEmpty() {
		return identityRead(v), true
	}
	return checkedRead(codenode.Code("let ", tmp, codenode.Annotation(ctx.AnyType(), false), "=", v, ";", fullStopCode(rtCode).Node), identityExpr(tmp))
}

func emitTypedWireRestoreFallback(v *codenode.Accessor, ctx *EmitContext, emit func(tmp *codenode.Accessor) RTCode) RTCode {
	read, ok := emitTypedWireLooseFallbackCode(v, ctx, emit)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if read.prologue == nil {
		return RTCode{Type: CodeS}
	}
	var block codeBuilder
	block.writeRead(read, "return ", nil, ";", ctx)
	return block.done(CodeRB)
}

func typedBigintRestore(ctx *EmitContext, v *codenode.Accessor, of *codenode.TSType) RTCode {
	return RTCode{Node: codenode.Code(throwUnlessType(ctx, "string", v), "if(", bigintWireRegex(ctx), ".test(", v, "))return ",
		codenode.Cast(codenode.Code("BigInt(", v, ")"), of, 0), ";",
		throwInvalidAt(ctx, "bigint", v)), Type: CodeRB}
}

func typedStringRestore(ctx *EmitContext, v *codenode.Accessor, build string) RTCode {
	return typedTextRestore(ctx, v, codenode.Code(build, v, ")"))
}

func typedTextRestore(ctx *EmitContext, v *codenode.Accessor, restored *codenode.Node) RTCode {
	return RTCode{Node: codenode.Code("if(typeof ", v, "==='string')return ", restored, ";", throwInvalidAt(ctx, "string", v)), Type: CodeRB}
}

// typedWireRestoreVisitor emits non-mutating W_<id> -> T_<id> restore bodies so v stays statically typed.
//
//mion:visitor TestTypedWire_KindCoverage
func typedWireRestoreVisitor(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum, reflection.KindTemplateLiteral,
		reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindTupleMember:
		return RTCode{Type: CodeS}

	case reflection.KindUndefined, reflection.KindVoid:
		return textExpr("undefined")

	case reflection.KindBigInt:
		var of *codenode.TSType
		if isBrandedPrimitive(rt) {
			of = ctx.valueType(rt)
		}
		return typedBigintRestore(ctx, v, of)

	case reflection.KindLiteral:
		switch literalFlavour(rt) {
		case litBigInt:
			return typedBigintRestore(ctx, v, ctx.valueType(rt))
		case litSymbol:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectRestore(rt, ctx, v)

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return typedStringRestore(ctx, v, info.Builtin+".from(")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return typedTextRestore(ctx, v, dateFromText(ctx, v))
		case reflection.SubKindUrl:
			return typedStringRestore(ctx, v, "new URL(")
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitTypedWireNativeIterableRestore(rt, ctx, v)
		case reflection.SubKindNone:
			return emitTypedWireClassObjectRestore(rt, ctx, v)
		}
		return RTCode{Type: CodeNS}

	case reflection.KindArray:
		return emitTypedWireArrayRestore(rt, ctx, v)

	case reflection.KindTuple:
		return emitTypedWireTupleRestore(rt, ctx, v)

	case reflection.KindUnion:
		if layout, ok := typedWireUnionLayout(rt, ctx); ok {
			return emitTypedWireUnionRestoreArms(rt, ctx, v, layout)
		}
		return emitTypedWireRestoreFallback(v, ctx, func(tmp *codenode.Accessor) RTCode {
			return emitUnionRestoreFromJsonCloneLayout(rt, ctx, tmp, wireUnionOf(rt, ctx, ctx.wireForm()))
		})

	case reflection.KindNever:
		return neverItem(ctx)

	case reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func emitTypedWireClassObjectRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if handlerOwnsWire(rt, ctx) {
		return wrapped("return ", classDeserializeExpr(rt, expr(v)), ";", CodeRB)
	}
	if registryClassName(rt, ctx) == "" {
		return emitTypedWireObjectRestore(rt, ctx, v)
	}
	return emitTypedWireRestoreFallback(v, ctx, func(tmp *codenode.Accessor) RTCode {
		if ctx.wireForm() == wireCompact {
			return classRestoreCode(rt, ctx, tmp, emitObjectCompactFromJson(rt, ctx, tmp))
		}
		return classRestoreCode(rt, ctx, tmp, emitObjectRestoreFromJsonClone(rt, ctx, tmp))
	})
}

func typedClassResultCode(rt *reflection.RunType, ctx *EmitContext, value RTCode) RTCode {
	if _, ok := scriptcClassReg(rt, ctx); ok {
		return classDeserializeExpr(rt, value)
	}
	return value
}

func emitTypedWireObjectRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		return emitTypedCompactObjectRestore(rt, ctx, v)
	}
	reportIndexDrops(rt, ctx)
	signatures := decodedIndexSignatures(rt, ctx)
	result := ctx.element("r", v)
	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqEntries []RTCode
	var restore, optWrites codeBuilder
	restore.add("if(", restoreObjectGuard(ctx, v), "){")
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			reqEntries = append(reqEntries, slot.absentEntry()...)
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		if slot.restoresName {
			read, ok := typedSlotRead(slot, accessor, ownRead(slot.name, v, accessor), safeChildRead, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			restore.node(read.prologue)
			reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, read.value, ctx)))
			continue
		}
		if slot.optional {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			value, ok := safeChildCode(slot.childRef, local, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			optWrites.writeRead(wireRead{value: value}, codenode.Code("{const ", local, "=", accessor, ";if(", local, "!==undefined){",
				result.Member(slot.name, slot.isSafeName), "="), slot.childRef, "}}", ctx)
			continue
		}
		read := accessor
		if ctx.walker != nil && ctx.walker.mergedViews[v] {
			// A hoisted child fn takes the read as a param: a typed local gives it the prop's own wire type.
			read = ctx.element("el", accessor)
			bindWireLocal(slot.childRef, read, ctx)
			restore.add("const ", read, "=", requiredReadAccessor(v, accessor, slot.childRef, ctx), ";")
		}
		value, ok := safeChildCode(slot.childRef, read, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if holdsAnyValue(slot.childRef, ctx) {
			value = expr(ownRead(slot.name, v, read))
		}
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, value, ctx)))
	}
	writes := optWrites.done(CodeS).Node
	declared, value := readRestored(result, reqEntries, rt, ctx, len(signatures) == 0 && writes == nil)
	restore.node(declared)
	if len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), false)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}
	restore.add(writes, "return ", typedClassResultCode(rt, ctx, value).Node, "}", throwInvalidAt(ctx, "object", v))
	return restore.done(CodeRB)
}

func emitTypedWireArrayRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	itemType := bindWireLocal(rt.Child, item, ctx)
	value, ok := safeChildCode(rt.Child, item, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if isIdentityOf(ctx, value, item) {
		return RTCode{Type: CodeS}
	}
	result := ctx.element("a", v)
	read := wireRead{value: value}
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, "=", v.Index(index).As(itemType, 0), ";")
	}
	fill.writeRead(read, codenode.Code(result.Index(index), "="), rt.Child, ";", ctx)
	return RTCode{Node: codenode.Code("if(", isArray(v), "){const ", result, typedArrayTargetAnn(rt, ctx), "=", newListLike(ctx, v), ";",
		countLoop(index, lengthOf(v), fill.done(CodeS)).Node, "return ", result, "}", throwInvalidAt(ctx, "array", v)), Type: CodeRB}
}

func emitTypedWireNativeIterableRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	index := ctx.counter("e")
	if isMap {
		entry := ctx.element("me", v.Index(index))
		ctx.walker.setLocalType(entry.Text(), wireTypeOf(rt, ctx).Items())
		key, value := identityExpr(entry.At(0)), identityExpr(entry.At(1))
		if len(innerTypes) > 0 && innerTypes[0] != nil {
			var ok bool
			key, ok = safeChildCode(innerTypes[0], entry.At(0), ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		if len(innerTypes) > 1 && innerTypes[1] != nil {
			var ok bool
			value, ok = safeChildCode(innerTypes[1], entry.At(1), ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		result := ctx.element("m", v)
		var fill codeBuilder
		fill.add("const ", entry, "=", ctx.nonNull(v.Index(index)), ";", throwUnlessArray(ctx, "array", entry), "if(", entry, ".length!==2)", throwInvalidAt(ctx, "tuple", entry))
		fill.writeRead(wireRead{value: key}, codenode.Code(result, ".set("), innerTypeAt(innerTypes, 0), ",", ctx)
		fill.writeRead(wireRead{value: value}, "", innerTypeAt(innerTypes, 1), ");", ctx)
		return typedIterableRestore(rt, ctx, v, index, result, "Map", fill.done(CodeS))
	}
	item := ctx.element("el", v.Index(index))
	var itemType *codenode.TSType
	read := identityRead(item)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemType = bindWireLocal(innerTypes[0], item, ctx)
		var ok bool
		read.value, ok = safeChildCode(innerTypes[0], item, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	// A branded item needs its T_<id> cast in TS, which `new Set(v)` has no slot for.
	if isIdentityOf(ctx, read.value, item) && !isBrandedPrimitive(ctx.ResolveRef(innerTypeAt(innerTypes, 0))) {
		return RTCode{Node: codenode.Code("if(", isArray(v), ")return new Set(", v, ");", throwInvalidAt(ctx, "array", v)), Type: CodeRB}
	}
	result := ctx.element("s", v)
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, "=", v.Index(index).As(itemType, 0), ";")
	}
	fill.writeRead(read, codenode.Code(result, ".add("), innerTypeAt(innerTypes, 0), ");", ctx)
	return typedIterableRestore(rt, ctx, v, index, result, "Set", fill.done(CodeS))
}

func typedIterableRestore(rt *reflection.RunType, ctx *EmitContext, v, index, result *codenode.Accessor, class string, fill RTCode) RTCode {
	return RTCode{Node: codenode.Code("if(", isArray(v), "){const ", result, typedCollectionTargetAnn(rt, ctx), "=", newCollection(rt, ctx, class), ";",
		countLoop(index, lengthOf(v), fill).Node, "return ", result, "}", throwInvalidAt(ctx, "array", v)), Type: CodeRB}
}

// newCollection names its types when one is `never`: TypeScript would infer `any`, which strict code refuses.
func newCollection(rt *reflection.RunType, ctx *EmitContext, class string) *codenode.Node {
	var types []*codenode.TSType
	hasNever := false
	for _, inner := range iterableInnerTypes(rt, ctx) {
		item := ctx.ResolveRef(inner)
		hasNever = hasNever || item != nil && item.Kind == reflection.KindNever
		types = append(types, ctx.valueType(item))
	}
	if !hasNever {
		return textNode("new " + class + "()")
	}
	return codenode.Code("new "+class, codenode.TypeArguments(types...), "()")
}

// emitTypedWireParse emits non-mutating W_<id> -> T_<id> parseClone bodies so v stays statically typed.
func emitTypedWireParse(rt *reflection.RunType, ctx *EmitContext) RTCode {
	if rt == nil {
		return RTCode{Type: CodeNS}
	}
	read, ok := emitTypedWireParseExpr(rt, ctx, ctx.Accessor())
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if read.prologue == nil && isIdentityOf(ctx, read.value, ctx.Accessor()) {
		return RTCode{Type: CodeS}
	}
	if read.prologue == nil {
		return read.value
	}
	value := read.value
	// A branded primitive's guarded wire value is still bare: name it T_<id> in TS only.
	if isBrandedPrimitive(rt) {
		value = asTypeOfCode(rt, value, ctx)
	}
	var body codeBuilder
	body.node(read.prologue)
	body.text("return ")
	body.code(value)
	body.text(";")
	return body.done(CodeRB)
}

func compileTypedWireParseChild(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool) {
	return compileTypedWireParseInPlace(ctx, child, accessor, accessor)
}

// compileTypedWireParseInPlace parses local, bound to source, and leaves local unread where the value is only passed on.
func compileTypedWireParseInPlace(ctx *EmitContext, child *reflection.RunType, local, source *codenode.Accessor) (wireRead, bool) {
	resolved := ctx.ResolveRef(child)
	if resolved == nil {
		return identityRead(source), true
	}
	var read wireRead
	ok, depend := true, false
	if ctx.walker == nil {
		read, ok = emitTypedWireParseExpr(resolved, ctx, local)
	} else {
		ctx.walker.inlineFrame(resolved, func() {
			if depend, _ = ctx.walker.shouldDependOnChild(resolved); !depend {
				read, ok = emitTypedWireParseExpr(resolved, ctx, local)
			}
		})
	}
	switch {
	case depend:
		read.value, ok = safeChildCode(child, source, ctx)
	case ok && read.prologue == nil && isIdentityOf(ctx, read.value, local):
		return identityRead(source), true
	}
	return read, ok
}

func emitTypedWireParseExpr(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	read, ok := typedWireParseVisitor(rt, ctx, v)
	if !ok {
		return wireRead{}, false
	}
	return applyTypedWireParsePostConstraints(rt, ctx, v, read)
}

// nameFormatted names a formatted value, so its type check, format check and result share one read.
func nameFormatted(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (*codenode.Node, *codenode.Accessor) {
	if rt.FormatAnnotation == nil || v.IsName() {
		return nil, v
	}
	named := ctx.element("res", v)
	return codenode.Code("const ", named, "=", v, ";"), named
}

func applyTypedWireParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, read wireRead) (wireRead, bool) {
	reportInvalidParams(rt, ctx)
	if !hasParsePostConstraints(rt, ctx) {
		return read, true
	}
	var post codeBuilder
	post.node(refuseNeverMember(rt, ctx, v))
	post.node(read.prologue)
	target := read.value.Node.Accessor()
	if target == nil || !target.IsName() {
		target = ctx.element("res", v)
		post.add("const ", target, "=", read.value.Node, ";")
		read.value = identityExpr(target)
	}
	// A template is rewritten before its regex.
	if rewritten := rewrittenValue(rt, ctx, target); rewritten != nil && rt.Kind != reflection.KindTemplateLiteral {
		target = ctx.element("rw", v)
		post.add("const ", target, "=", rewritten.Ungrouped(), ";")
		read.value = identityExpr(target)
	}
	previous := ctx.accessor
	ctx.accessor = target
	if rt.FormatAnnotation != nil {
		if check := parseFormatCheck(rt, ctx, target); check != nil {
			post.add("if(", codenode.Not(check), ")", throwInvalidAt(ctx, rt.FormatAnnotation.Name, target))
		}
	}
	for _, containsCheck := range rt.Contains {
		post.code(emitParseContainsCheck(ctx, rt, containsCheck))
	}
	for _, patternProp := range rt.PatternProps {
		post.code(emitParsePatternPropCheck(ctx, rt, patternProp))
	}
	for _, propNames := range rt.PropNames {
		post.code(emitParsePropNamesCheck(ctx, rt, propNames))
	}
	ctx.accessor = previous
	return checkedRead(post.nodes.Done(), read.value)
}

//mion:visitor TestTypedWire_KindCoverage
func typedWireParseVisitor(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		return identityRead(v), true

	case reflection.KindString:
		bind, named := nameFormatted(rt, ctx, v)
		return checkedRead(codenode.Code(bind, throwUnlessType(ctx, "string", named)), identityExpr(named))

	case reflection.KindBoolean:
		return checkedRead(throwUnlessType(ctx, "boolean", v), identityExpr(v))

	case reflection.KindNull:
		return checkedRead(codenode.Code("if(", v, "!==null)", throwInvalidAt(ctx, "null", v)), identityExpr(v))

	case reflection.KindUndefined, reflection.KindVoid:
		return checkedRead(throwUnlessUndefined(rt, ctx, v, wireUndefined(ctx, v, ctx.typedParseStrategy())), textExpr("undefined"))

	case reflection.KindNumber:
		bind, named := nameFormatted(rt, ctx, v)
		return checkedRead(codenode.Code(bind, emitNumberParse(ctx, named).Node), identityExpr(named))

	case reflection.KindBigInt:
		return checkedRead(codenode.Code(throwUnlessType(ctx, "string", v), "if(!", bigintWireRegex(ctx), ".test(", v, "))", throwInvalidAt(ctx, "bigint", v)),
			expr("BigInt(", v, ")"))

	case reflection.KindLiteral:
		if literalFlavour(rt) == litBigInt {
			value := ctx.element("bi", v)
			return checkedRead(codenode.Code(throwUnlessType(ctx, "string", v), "if(!", bigintWireRegex(ctx), ".test(", v, "))", throwInvalidAt(ctx, "literal", v),
				"const ", value, "=BigInt(", v, ");", literalBigIntCheck(ctx, rt, value, v)), identityExpr(value))
		}
		return leafRead(emitLiteralParse(rt, ctx, v), v)

	case reflection.KindEnum:
		return leafRead(emitEnumParse(ctx, rt, v), v)

	case reflection.KindTemplateLiteral:
		if !rewritesValue(rt, ctx) {
			return leafRead(emitTemplateLiteralParse(rt, ctx, v), v)
		}
		cleaned := ctx.element("rw", v)
		return leafRead(statements("let ", cleaned, codenode.Annotation(ctx.walker.ts().only(typeString), false), "=", v, ";", emitTemplateLiteralParse(rt, ctx, cleaned).Node), cleaned)

	case reflection.KindObject:
		return checkedRead(codenode.Code("if(!", objectGuard(v, nil), ")", throwInvalidAt(ctx, "object", v)), identityExpr(v))

	case reflection.KindIntersection, reflection.KindProperty, reflection.KindPropertySignature,
		reflection.KindIndexSignature, reflection.KindTupleMember:
		return identityRead(v), true

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectParse(rt, ctx, v)

	case reflection.KindClass:
		return emitTypedWireClassParse(rt, ctx, v)

	case reflection.KindArray:
		return emitTypedWireArrayParse(rt, ctx, v)

	case reflection.KindTuple:
		return emitTypedWireTupleParse(rt, ctx, v)

	case reflection.KindUnion:
		return emitTypedWireUnionParse(rt, ctx, v)

	case reflection.KindNever:
		if ctx.IsRoot() {
			return wireRead{}, false
		}
		return checkedRead(throwInvalidAt(ctx, "never", v), identityExpr(v))

	case reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return wireRead{}, false
	}
	panic("unreachable")
}

type typedChildReader func(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool)

func emitTypedWireTupleParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	build, _, ok := emitTypedWireTupleBuildCode(rt, ctx, v, compileTypedWireParseChild)
	if !ok {
		return wireRead{}, false
	}
	return checkedRead(codenode.Code(throwUnlessArray(ctx, "array", v), build.prologue), build.value)
}

// safeChildRead reads a typed restore child through safeChildCode, which needs no prologue.
func safeChildRead(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool) {
	value, ok := safeChildCode(child, accessor, ctx)
	return wireRead{value: value}, ok
}

// typedSlotRead is restoreSlotRead for a typed body: read is undefined when the wire lacks the key.
func typedSlotRead(slot compactDeclaredSlot, accessor *codenode.Accessor, read *codenode.Node, child typedChildReader, ctx *EmitContext) (wireRead, bool) {
	local := ctx.element("el", accessor)
	wire := bindWireLocal(slot.childRef, local, ctx)
	present, ok := child(ctx, slot.childRef, local)
	if !ok {
		return wireRead{}, false
	}
	if present.prologue == nil && isIdentityOf(ctx, present.value, local) {
		return wireRead{value: expr(read)}, true
	}
	if !slot.optional {
		return checkedRead(codenode.Code("const ", local, "=", codenode.Cast(read, wire, 0), ";", present.prologue), present.value)
	}
	var body codeBuilder
	body.add("const ", local, "=", read.Ungrouped(), ";")
	if present.prologue == nil {
		return checkedRead(body.nodes.Done(), expr(codenode.Group(local, "===undefined?undefined:", present.value.Node)))
	}
	result := ctx.element("o", accessor)
	body.add("let ", result, codenode.Annotation(codenode.UnionType(ctx.valueType(ctx.ResolveRef(slot.childRef)), typeUndefined), false), ";if(", local, "!==undefined){")
	body.writeRead(present, codenode.Code(result, "="), slot.childRef, "}", ctx)
	return checkedRead(body.nodes.Done(), identityExpr(result))
}

func arrayRestoreBlock(v *codenode.Accessor, expected string, build wireRead, ctx *EmitContext) RTCode {
	var restore codeBuilder
	restore.add("if(", isArray(v), "){")
	restore.writeRead(build, "return ", nil, "}", ctx)
	restore.node(throwInvalidAt(ctx, expected, v))
	return restore.done(CodeRB)
}

func emitTypedWireTupleRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	build, changed, ok := emitTypedWireTupleBuildCode(rt, ctx, v, safeChildRead)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if !changed {
		return RTCode{Type: CodeS}
	}
	return arrayRestoreBlock(v, "array", build, ctx)
}

// emitTypedWireTupleBuildCode needs v already checked as an array.
func emitTypedWireTupleBuildCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, child typedChildReader) (wireRead, bool, bool) {
	tuple := wireTupleOf(rt, ctx)
	slots := tuple.Slots
	restIndex := tuple.RestIndex
	fixed := tuple.Reshaped()
	changed := fixed
	count := strconv.Itoa(len(slots))
	var body codeBuilder
	badLength := func(test string) *codenode.Node { return codenode.Wrap("", v.Node(), ".length"+test) }
	switch {
	case fixed:
		body.throwTupleWireError(badLength("!=="+count), ctx)
	case restIndex >= 0:
		if required := tuple.Required(); required > 0 {
			body.add("if(", badLength("<"+strconv.Itoa(required)), ")", throwInvalidAt(ctx, "tuple", v))
		}
	case tuple.AllRequired() || len(slots) == 0:
		body.add("if(", badLength("!=="+count), ")", throwInvalidAt(ctx, "tuple", v))
	default:
		body.add("if(", badLength(">"+count), ")", throwInvalidAt(ctx, "tuple", v))
	}
	elems := make([]RTCode, 0, len(slots))
	for _, slot := range slots {
		member := slot.Member
		accessor := tuple.Read(member, v)
		if member.Child == nil {
			elems = append(elems, expr(accessor))
			continue
		}
		switch slot.Role {
		case slotRest:
			rest, items, childChanged, ok := emitTypedWireTupleRest(tuple, member, ctx, v, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(rest)
			elems = append(elems, expr("...", items))
			changed = changed || childChanged
		case slotOptional:
			optional, item, childChanged, ok := emitTypedWireTupleOptional(tuple, slot, ctx, v, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(optional)
			elems = append(elems, expr(item))
			changed = changed || childChanged
		default:
			local := ctx.element("el", accessor)
			bindWireLocal(member.Child, local, ctx)
			read, ok := child(ctx, member.Child, local)
			if !ok {
				return wireRead{}, false, false
			}
			if read.spellsLocal(local) {
				body.add("const ", local, "=", accessor, ";")
			}
			body.node(read.prologue)
			elems = append(elems, brandValue(member.Child, read.value, ctx))
			changed = changed || read.prologue != nil || !isIdentityOf(ctx, read.value, local)
		}
	}
	result := ctx.element("t", v)
	literal := wrapped("[", commaCodes(elems), "]", CodeE)
	if tuple.HasOptional() {
		// A plain-wire short tuple stays short: absent trailing optionals stay absent.
		if !fixed && restIndex < 0 {
			literal = expr(literal.Node, ".slice(0,", v, ".length)")
		}
	}
	var ann *codenode.Node
	switch {
	case ctx.Profile().UntypedOptionalRestTuples() && (tuple.HasOptional() || restIndex >= 0) && ctx.walker != nil && ctx.walker.useLooseInner():
		// optional-rest-tuple-value: no value of such a tuple type, so a loose walk keeps it untyped, even nested.
		ann = codenode.Annotation(ctx.AnyType(), false)
	case tuple.HasOptional():
		// exactOptionalPropertyTypes refuses an explicit undefined in an optional slot, so the literal is cast instead.
		literal = asTypeOfCode(rt, literal, ctx)
	default:
		ann = typedTargetAnn(rt, ctx)
	}
	body.add("const ", result, ann, "=", literal.Node, ";")
	return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, changed, true
}

// emitTypedWireTupleOptional: a missing item, or its absent marker (wireTupleSlot.RestoresAbsent), reads as undefined.
func emitTypedWireTupleOptional(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v *codenode.Accessor, child typedChildReader) (*codenode.Node, *codenode.Accessor, bool, bool) {
	member := slot.Member
	raw := ctx.element("el", tuple.Read(member, v))
	local := raw
	if !tuple.Fixed {
		// TS does not narrow the item by the length.
		local = ctx.element("el", raw)
	}
	localType := bindWireLocal(member.Child, local, ctx)
	read, ok := child(ctx, member.Child, local)
	if !ok {
		return nil, nil, false, false
	}
	result := ctx.element("o", raw)
	optAnn := codenode.Annotation(codenode.UnionType(ctx.valueType(ctx.ResolveRef(member.Child)), typeUndefined), false)
	present := codenode.List{Separator: "&&"}
	if !tuple.Fixed {
		present.Add(tuple.Index(member, v), "<", v, ".length")
	}
	if slot.RestoresAbsent {
		present.Add(raw, "!=="+slot.Absent)
	}
	open := textNode("{")
	if test := present.Done(); test != nil {
		open = codenode.Code("if(", test, "){")
	}
	var body codeBuilder
	body.add("const ", raw, "=", tuple.Read(member, v), ";let ", result, optAnn, "=undefined;", open)
	if local != raw && read.spellsLocal(local) {
		body.add("const ", local, "=", raw.As(localType, 0), ";")
	}
	body.writeRead(read, codenode.Code(result, "="), member.Child, "}", ctx)
	return body.nodes.Done(), result, slot.RestoresAbsent || read.prologue != nil || !isIdentityOf(ctx, read.value, local), true
}

// emitTypedWireTupleRest: the fixed wire nests rest items in its last slot; the plain wire inlines them.
func emitTypedWireTupleRest(tuple wireTupleModel, member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, child typedChildReader) (*codenode.Node, *codenode.Accessor, bool, bool) {
	list, start, end := v, positionOf(member), tuple.RestEnd(v)
	if tuple.Fixed {
		list, start = tuple.Read(member, v), 0
	}
	index := ctx.counterFrom("i", start)
	item := ctx.element("el", list.Index(index))
	itemType := bindWireLocal(member.Child, item, ctx)
	read, ok := child(ctx, member.Child, item)
	if !ok {
		return nil, nil, false, false
	}
	result := ctx.element("a", v)
	arrAnn := codenode.Annotation(ctx.valueType(ctx.ResolveRef(member.Child)).Array(), false)
	var body, fill codeBuilder
	if tuple.Fixed {
		rest := ctx.element("rest", list)
		body.add("const ", rest, "=", list, ";")
		body.throwTupleWireError(codenode.Not(isArray(rest)), ctx)
		list, end = rest, lengthOf(rest)
	}
	if read.spellsLocal(item) {
		fill.add("const ", item, "=", list.Index(index).As(itemType, 0), ";")
	}
	fill.writeRead(read, codenode.Code(result, ".push("), member.Child, ");", ctx)
	body.add("const ", result, arrAnn, "=[];", countLoop(index, end, fill.done(CodeS)).Node)
	return body.nodes.Done(), result, read.prologue != nil || !isIdentityOf(ctx, read.value, item), true
}

//mion:every-kind TestKindHelpers_EveryKindHasARow
func typedWireScalarGuard(member *reflection.RunType, v *codenode.Accessor) (*codenode.Node, bool) {
	if member == nil || member.FormatAnnotation != nil || overrideHashForTag(member, "fmt") != "" {
		return nil, false
	}
	equals := func(literal string) (*codenode.Node, bool) { return codenode.Wrap("", v.Node(), "==="+literal), true }
	switch member.Kind {
	case reflection.KindNull:
		return equals("null")
	case reflection.KindString:
		return typeofCheck(v, "string"), true
	case reflection.KindNumber:
		return codenode.Code(typeofCheck(v, "number"), "&&Number.isFinite(", v, ")"), true
	case reflection.KindBoolean:
		return typeofCheck(v, "boolean"), true
	case reflection.KindLiteral:
		if literalFlavour(member) != litPrimitive {
			return nil, false
		}
		literal, err := jsLiteralFromAny(member.Literal)
		if err != nil {
			return nil, false
		}
		return equals(literal)
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return nil, false
	}
	panic("unreachable")
}

func emitTypedWireUnionParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	guards := make([]*codenode.Node, 0, len(rt.Children))
	// Only a union whose JSON is its value: a member written another way (or as `[index, value]`) needs its decoder.
	allScalar := len(rt.Children) > 0 && wireUnionOf(rt, ctx, ctx.wireForm()).RoundTripsRaw
	for _, ref := range rt.Children {
		member := ctx.ResolveRef(ref)
		guard, ok := typedWireScalarGuard(member, v)
		if !ok {
			allScalar = false
			break
		}
		guards = append(guards, guard)
	}
	if allScalar {
		label := ctx.NextLocalVar("u")
		var body codenode.Builder
		body.Text(label, ":{")
		for _, guard := range guards {
			body.Add("if(", guard.Ungrouped(), ")break "+label+";")
		}
		body.Add(throwInvalidAt(ctx, "union", v), "}")
		return checkedRead(body.Done(), identityExpr(v))
	}
	if layout, ok := typedWireUnionLayout(rt, ctx); ok {
		return emitTypedWireUnionParseArms(rt, ctx, v, layout)
	}
	return emitTypedWireLooseFallbackCode(v, ctx, func(tmp *codenode.Accessor) RTCode {
		return emitUnionParse(rt, ctx, tmp, ctx.typedParseStrategy())
	})
}

// typedParseStrategy is the plain parse a typed-input parse falls back to: the one over its own wire.
func (ctx *EmitContext) typedParseStrategy() parseStrategy {
	if ctx.wireForm() == wireCompact {
		return parseStrategyCompact
	}
	return parseStrategyClone
}

// wire is the string the error reports: value is already the converted bigint.
func literalBigIntCheck(ctx *EmitContext, rt *reflection.RunType, value, wire *codenode.Accessor) *codenode.Node {
	decimal, ok := rt.Literal.(string)
	if !ok || !IsDecimalInteger(decimal) {
		return nil
	}
	return codenode.Code("if(", value, "!=="+decimal+"n)", throwInvalidAt(ctx, "literal", wire))
}

func emitTypedWireClassParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return checkedRead(throwUnlessType(ctx, "string", v), expr(info.Builtin+".from(", v, ")"))
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		date := ctx.element("d", v)
		return checkedRead(codenode.Code(throwUnlessType(ctx, "string", v), "const ", date, "=", dateFromText(ctx, v), ";if(Number.isNaN(", date, ".getTime()))",
			throwInvalidAt(ctx, "date", v)), identityExpr(date))
	case reflection.SubKindUrl:
		return checkedRead(throwUnlessType(ctx, "string", v), expr("new URL(", v, ")"))
	case reflection.SubKindSet:
		return emitTypedWireSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitTypedWireMapParse(rt, ctx, v)
	case reflection.SubKindNone:
		if handlerOwnsWire(rt, ctx) {
			// As without typed input: the handler builds the instance, then the class's own validator checks it.
			instance := ctx.element("c", v)
			return checkedRead(codenode.Code("const ", instance, "=", classDeserializeExpr(rt, expr(v)).Node, ";if(", failsClassValidator(rt, ctx, instance), ")", throwInvalidAt(ctx, "object", v)),
				identityExpr(instance))
		}
		if _, registered := scriptcClassReg(rt, ctx); registered {
			read, ok := emitTypedWireObjectParse(rt, ctx, v)
			if !ok {
				return wireRead{}, false
			}
			read.value = typedClassResultCode(rt, ctx, read.value)
			return read, true
		}
		if registryClassName(rt, ctx) != "" {
			return emitTypedWireLooseFallbackCode(v, ctx, func(tmp *codenode.Accessor) RTCode {
				return wrapParseWithClassSerializer(rt, ctx, tmp, emitObjectParse(rt, ctx, tmp, ctx.typedParseStrategy(), compileParseChild))
			})
		}
		return emitTypedWireObjectParse(rt, ctx, v)
	default:
		return wireRead{}, false
	}
}

func emitTypedWireObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	if isCallableValue(rt, ctx) {
		return wireRead{}, false
	}
	if ctx.wireForm() == wireCompact && !wireCompactKeyed(rt, ctx) {
		return emitTypedCompactObjectParse(rt, ctx, v)
	}
	reportIndexDrops(rt, ctx)
	signatures := liveIndexSignatures(rt, ctx)
	hasRealIndexSig := false
	for _, sig := range signatures {
		if !isSyntheticPatternPropSig(sig) {
			hasRealIndexSig = true
			break
		}
	}

	slots := collectCompactDeclaredSlots(rt, ctx)
	hasContributingChild := hasRealIndexSig
	allOptional := !hasRealIndexSig
	hasArrayProofRequiredProp := false
	for _, slot := range slots {
		if slot.optional && isNoopForParse(slot.childRef, ctx) {
			continue
		}
		hasContributingChild = true
		if !slot.optional {
			allOptional = false
			if !arrayCarriesName(slot.name) {
				hasArrayProofRequiredProp = true
			}
		}
	}

	result := ctx.element("r", v)
	var body codeBuilder
	guard := unknownKeysObjectGuard(v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard = codenode.Code(guard, "&&Object.prototype.toString.call(", v, ")==='[object Object]'")
	}
	body.add("if(", codenode.Not(guard), ")", throwInvalidAt(ctx, "object", v))

	var optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			accessor := v.Member(slot.name, slot.isSafeName)
			check := throwUnlessUndefined(ctx.ResolveRef(slot.childRef), ctx, accessor, nil)
			if slot.restoresName {
				check = codenode.Code("if(", namedPropertyPresenceTest(slot.name, v, accessor), ")", check)
			}
			body.node(check)
			reqEntries = append(reqEntries, slot.absentEntry()...)
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		if slot.restoresName {
			read, ok := typedSlotRead(slot, accessor, ownRead(slot.name, v, accessor), compileTypedWireParseChild, ctx)
			if !ok {
				return wireRead{}, false
			}
			body.node(read.prologue)
			reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, read.value, ctx)))
			continue
		}
		if slot.optional {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			read, ok := compileTypedWireParseChild(ctx, slot.childRef, local)
			if !ok {
				return wireRead{}, false
			}
			optWrites.add("{const ", local, "=", accessor, ";if(", local, "!==undefined){")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), "="), slot.childRef, "}}", ctx)
			continue
		}
		readAccessor := requiredReadAccessor(v, accessor, slot.childRef, ctx)
		read, ok := compileTypedWireParseChild(ctx, slot.childRef, readAccessor)
		if !ok {
			return wireRead{}, false
		}
		if read.prologue == nil && isIdentityOf(ctx, read.value, readAccessor) {
			read.value = expr(ownRead(slot.name, v, readAccessor))
		}
		body.node(read.prologue)
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, read.value, ctx)))
	}

	writes, checksKeys := optWrites.done(CodeS).Node, emitsUnknownKeyCheck(rt, ctx, nil)
	declared, value := readRestored(result, reqEntries, rt, ctx, len(signatures) == 0 && writes == nil && !checksKeys)
	body.node(declared)
	if len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), true)
		if !ok {
			return wireRead{}, false
		}
		body.code(loop)
	}
	body.node(writes)

	if checksKeys {
		body.add("if(", codenode.Not(unionMemberKeyAssertionOn(rt, ctx, v, strictWireKeyAssertion)), ")", throwInvalidAt(ctx, "never", v))
	}
	return checkedRead(body.nodes.Done(), value)
}

func emitTypedWireArrayParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	if rt.Child == nil {
		return wireRead{}, false
	}
	if item := ctx.ResolveRef(rt.Child); item != nil && item.Kind == reflection.KindNever {
		// Strict TypeScript refuses the `any[]` of `new Array(n)` as a `never[]`.
		return checkedRead(codenode.Code(throwUnlessArray(ctx, "array", v), "if(", v, ".length!==0)", throwInvalidAt(ctx, "never", v.At(0))), textExpr("[]"))
	}
	result := ctx.element("a", v)
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	itemType := bindWireLocal(rt.Child, item, ctx)
	read, ok := compileTypedWireParseChild(ctx, rt.Child, item)
	if !ok {
		return wireRead{}, false
	}
	var fill codeBuilder
	if read.prologue == nil && isIdentityOf(ctx, read.value, item) {
		fill.add(result.Index(index), "=", v.Index(index).As(itemType, 0), ";")
	} else {
		if read.spellsLocal(item) {
			fill.add("const ", item, "=", v.Index(index).As(itemType, 0), ";")
		}
		fill.writeRead(read, codenode.Code(result.Index(index), "="), rt.Child, ";", ctx)
	}
	return checkedRead(codenode.Code(throwUnlessArray(ctx, "array", v), "const ", result, typedArrayTargetAnn(rt, ctx), "=", newListLike(ctx, v), ";",
		countLoop(index, lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

func emitTypedWireSetParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	result := ctx.element("s", v)
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	var itemType *codenode.TSType
	read := identityRead(item)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemType = bindWireLocal(innerTypes[0], item, ctx)
		var ok bool
		read, ok = compileTypedWireParseChild(ctx, innerTypes[0], item)
		if !ok {
			return wireRead{}, false
		}
	}
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, "=", v.Index(index).As(itemType, 0), ";")
	}
	fill.writeRead(read, codenode.Code(result, ".add("), innerTypeAt(innerTypes, 0), ");", ctx)
	return checkedRead(codenode.Code(throwUnlessArray(ctx, "array", v), "const ", result, typedCollectionTargetAnn(rt, ctx), "=", newCollection(rt, ctx, "Set"), ";",
		countLoop(index, lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

func emitTypedWireMapParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	result := ctx.element("m", v)
	index := ctx.counter("i")
	entry := ctx.element("me", v.Index(index))
	keyLocal, valueLocal := ctx.element("mk", entry.At(0)), ctx.element("mv", entry.At(1))
	entryType := wireTypeOf(rt, ctx).Items()
	ctx.walker.setLocalType(entry.Text(), entryType)
	ctx.walker.setLocalType(keyLocal.Text(), entryType.At(0))
	ctx.walker.setLocalType(valueLocal.Text(), entryType.At(1))
	key, ok := compileTypedWireParseInPlace(ctx, innerTypeAt(innerTypes, 0), keyLocal, entry.At(0))
	if !ok {
		return wireRead{}, false
	}
	value, ok := compileTypedWireParseInPlace(ctx, innerTypeAt(innerTypes, 1), valueLocal, entry.At(1))
	if !ok {
		return wireRead{}, false
	}
	var fill codeBuilder
	fill.add("const ", entry, "=", ctx.nonNull(v.Index(index)), ";", throwUnlessArray(ctx, "array", entry), "if(", entry, ".length!==2)", throwInvalidAt(ctx, "tuple", entry))
	if key.spellsLocal(keyLocal) {
		fill.add("const ", keyLocal, "=", entry.At(0), ";")
	}
	fill.node(key.prologue)
	if value.spellsLocal(valueLocal) {
		fill.add("const ", valueLocal, "=", entry.At(1), ";")
	}
	fill.add(value.prologue, result, ".set(", brandValue(innerTypeAt(innerTypes, 0), key.value, ctx).Node, ",",
		brandValue(innerTypeAt(innerTypes, 1), value.value, ctx).Node, ");")
	return checkedRead(codenode.Code(throwUnlessArray(ctx, "array", v), "const ", result, typedCollectionTargetAnn(rt, ctx), "=", newCollection(rt, ctx, "Map"), ";",
		countLoop(index, lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

// asTypeOfCode casts a whole value expr to rt's T_<id> in TS only, with no parens: JS keeps expr byte for byte.
func asTypeOfCode(rt *reflection.RunType, expr RTCode, ctx *EmitContext) RTCode {
	return RTCode{Node: codenode.Cast(expr.Node, ctx.valueType(rt), 0), Type: expr.Type}
}

// Mirrors asTypeOfCode.
func asWireCode(rt *reflection.RunType, expr RTCode, ctx *EmitContext) RTCode {
	return RTCode{Node: codenode.Cast(expr.Node, ctx.wireType(rt), 0), Type: expr.Type}
}

// isCollection: a copied list or tuple a union arm returns is cast, as nothing there tells TS the type it expects.
func isCollection(rt *reflection.RunType) bool {
	return rt != nil && (rt.Kind == reflection.KindTuple || rt.Kind == reflection.KindArray || rt.SubKind == reflection.SubKindMap || rt.SubKind == reflection.SubKindSet)
}

// newListLike is an empty list of v's length.
func newListLike(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	return newListOf(ctx, lengthOf(v))
}

// untyped-list-length: the length of an `any` is cast.
func newListOf(ctx *EmitContext, length *codenode.Node) *codenode.Node {
	return codenode.Code("new Array(", codenode.Cast(length, ctx.walker.ts().only(typeNumber), 0), ")")
}

func castTS(target *reflection.RunType, value *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	return value.As(ctx.valueType(target), codenode.InParens)
}

// emitTypedWireIndexLoopCode mirrors emitIndexSigRebuildLoop and emitIndexSigParseLoop.
// A wire key named after the prototype is refused, a declared key skipped.
func emitTypedWireIndexLoopCode(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node, parse bool) (RTCode, bool) {
	arms, ok := compileIndexLoopArms(signatures, ctx, nil, func(sig *reflection.RunType) (compiled indexLoopArm, ok bool) {
		if isNeverValue(sig.Child, ctx) {
			return indexLoopArm{guard: indexSignatureKeyGuard(sig, ctx, key), code: codenode.Code(throwInvalidAt(ctx, "never", readAsRecord(v, ctx).Index(key)))}, true
		}
		local := ctx.element("el", v.Index(key))
		bindWireLocal(sig.Child, local, ctx)
		var read wireRead
		if parse {
			read, ok = compileTypedWireParseChild(ctx, sig.Child, local)
		} else {
			read.value, ok = safeChildCode(sig.Child, local, ctx)
		}
		if !ok {
			return compiled, false
		}
		var write codeBuilder
		if read.spellsLocal(local) {
			write.add("const ", local, "=", wireIndexRead(v, sig, ctx, key), ";")
		}
		write.writeRead(read, codenode.Code(result.Index(indexKey(sig, ctx, key)), "="), sig.Child, ";", ctx)
		return indexLoopArm{guard: indexSignatureKeyGuard(sig, ctx, key), code: write.done(CodeS).Node}, true
	})
	if !ok {
		return RTCode{}, false
	}
	var body codeBuilder
	body.add("for(const ", key, " in ", v, "){", unsafeKeyThrow(key), skip)
	for _, item := range arms.guarded {
		body.ifNode(item.guard)
		body.add("{", item.code, "continue}")
	}
	switch {
	case arms.catchAll != nil:
		body.node(arms.catchAll.code)
	case parse && arms.refusesRest, !parse && ctx.Profile().DataOnlyValues():
		// A data-only record has no slot for the key, and dropping it would hide it from validation.
		body.node(arms.throwBadKey(ctx, v, key))
	default:
		body.node(rawKeyCopy(result, v, key, ctx))
	}
	body.text("}")
	return body.done(CodeS), true
}
