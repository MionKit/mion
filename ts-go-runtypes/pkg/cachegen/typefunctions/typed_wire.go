package typefunctions

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireRead: prologue statements (nil: none) run before value, an expression.
// value is text mion wrote, or a dependency child's call node: the walker's frame result.
type wireRead struct {
	prologue *codenode.Node
	value    RTCode
}

func (builder *codeBuilder) writeRead(read wireRead, before any, ref *reflection.RunType, after string, ctx *EmitContext) {
	builder.add(read.prologue, before, brandValue(ref, read.value, ctx).Node, after)
}

func checkedRead(check *codenode.Node, value RTCode) (wireRead, bool) {
	return wireRead{prologue: check, value: value}, true
}

// leafRead takes a parse.go leaf check as the prologue.
func leafRead(check RTCode, v *codenode.Accessor) (wireRead, bool) {
	if check.Type == CodeNS {
		return wireRead{}, false
	}
	return wireRead{prologue: check.Node, value: identityExpr(v)}, true
}

// identityRead reads accessor as it is.
func identityRead(accessor *codenode.Accessor) wireRead {
	return wireRead{value: identityExpr(accessor)}
}

// spellsLocal reports that the read's code uses local, so the caller must bind it.
func (read wireRead) spellsLocal(local *codenode.Accessor) bool {
	return strings.Contains(read.prologue.Src()+read.value.Src(), local.Text())
}

func typedTargetAnn(rt *reflection.RunType, ctx *EmitContext) string {
	if rt == nil || rt.ID == "" || ctx.walker == nil {
		return ""
	}
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID))
}

// typedArrayTargetAnn types the array a restore fills: a readonly T_<id> takes no writes, so it gets `T_<id>[number][]`.
func typedArrayTargetAnn(rt *reflection.RunType, ctx *EmitContext) string {
	if rt == nil || !rt.Readonly || rt.ID == "" || ctx.walker == nil {
		return typedTargetAnn(rt, ctx)
	}
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID) + "[number][]")
}

func bindWireLocal(ref *reflection.RunType, local *codenode.Accessor, ctx *EmitContext) string {
	typeRef := wireTypeRefOf(ref, ctx)
	if typeRef == "" {
		return ""
	}
	ctx.walker.setLocalVarType(local.Text(), typeRef)
	return ctx.walker.tsAnn(" as " + typeRef)
}

// setWireLocalType types local, a possible hoisted context fn param, as ref's wire type put in position's `%s`.
// A ref with no wire name leaves the param to ctxFnLocalParamType.
func setWireLocalType(ref *reflection.RunType, local *codenode.Accessor, position string, ctx *EmitContext) {
	if typeRef := wireTypeRefOf(ref, ctx); typeRef != "" {
		ctx.walker.setLocalVarType(local.Text(), strings.Replace(position, "%s", typeRef, 1))
	}
}

// setTypeLocal types local, a local a hoisted context fn may take as a param, as ref's T_<id>.
func setTypeLocal(ref *reflection.RunType, local *codenode.Accessor, ctx *EmitContext) {
	if resolved := ctx.ResolveRef(ref); resolved != nil && resolved.ID != "" {
		ctx.walker.setLocalVarType(local.Text(), TypeRef(resolved.ID))
	}
}

// wireTypeRefOf names ref's JSON wire type, "" outside a typed walk.
func wireTypeRefOf(ref *reflection.RunType, ctx *EmitContext) string {
	resolved := ctx.ResolveRef(ref)
	if resolved == nil || resolved.ID == "" || ctx.walker == nil {
		return ""
	}
	if isBrandedPrimitive(resolved) {
		return TypeRef(resolved.ID)
	}
	// A plain compact decode reads an untyped wire, so it has no C_<id> to cast to.
	if ctx.wireForm() == wireCompact && ctx.walker.options.typedWire != 0 && !ctx.TypedInput() {
		return ""
	}
	return ctx.wireTypeRef(resolved.ID)
}

// wireIndexRead reads a wire value the for-in walk yielded. A value that may be `null` is cast to its wire type, as
// scriptc throws on a non-null assertion past a `null`.
func wireIndexRead(obj *codenode.Accessor, sig *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Accessor {
	if jsonKindsVisitor(sig.Child, ctx, ctx.wireForm())&jsonNull != 0 {
		if ref := wireTypeRefOf(sig.Child, ctx); ref != "" {
			return obj.Index(indexKey(sig, ctx, key)).View("", ctx.walker.tsAnn(" as "+ref))
		}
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

// wireTypeRef names typeID's wire type in this walk's wire form: W_<id> or C_<id>.
func (ctx *EmitContext) wireTypeRef(typeID string) string {
	if ctx.walker == nil {
		return WireTypeRef(typeID)
	}
	return familyWireTypeRef(ctx.walker.FamilyTag, typeID)
}

// isBrandedPrimitive is a collapsed `string & {brand}`: its wire form is the bare primitive, not its T_<id>.
func isBrandedPrimitive(rt *reflection.RunType) bool {
	return rt != nil && rt.ID != "" && len(rt.TypeMeta) > 0
}

func innerTypeAt(types []*reflection.RunType, index int) *reflection.RunType {
	if index < len(types) {
		return types[index]
	}
	return nil
}

var plainPath = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*|\[[^\[\]]*\])*$`)

// brandValue casts a branded primitive child's value to its T_<id> in TS, where it lands in a typed slot.
func brandValue(ref *reflection.RunType, value RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || ref == nil {
		return value
	}
	resolved := ctx.ResolveRef(ref)
	if !isBrandedPrimitive(resolved) {
		return value
	}
	cast := " as " + TypeRef(resolved.ID)
	if plainPath.MatchString(value.Src()) {
		return withEnd(value, ctx.walker.tsAnn(cast))
	}
	if ctx.walker.Typed {
		return wrapped(ctx.walker.tsAnn("("), value, ctx.walker.tsAnn(cast+")"), value.Type)
	}
	return value
}

// emitTypedWireLooseFallbackCode routes walker/stack Vλl to a temporary any local so child dep calls assign back to u.
func emitTypedWireLooseFallbackCode(v *codenode.Accessor, ctx *EmitContext, emit func(tmp *codenode.Accessor) RTCode) (wireRead, bool) {
	tmp := ctx.element("u", v)
	previous := ctx.currentAccessor
	ctx.currentAccessor = atAccessor(tmp)
	rtCode := ctx.walker.looseFrame(tmp, func() RTCode { return emit(tmp) })
	ctx.currentAccessor = previous
	if rtCode.Type == CodeNS {
		return wireRead{}, false
	}
	if rtCode.IsEmpty() {
		return identityRead(v), true
	}
	return checkedRead(codenode.Code("let ", tmp, ctx.walker.tsAnn(": any")+" = ", v, ";", fullStopCode(rtCode).Node), identityExpr(tmp))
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

func typedBigintRestore(ctx *EmitContext, v *codenode.Accessor, cast string) RTCode {
	return RTCode{Node: codenode.Code(throwUnlessType("string", v), "if (", bigintWireRegex(ctx), ".test(", v, ")) return BigInt(", v, ")"+cast+";",
		throwInvalidAt("bigint", v)), Type: CodeRB}
}

// typedStringRestore is a value built from its wire string.
func typedStringRestore(v *codenode.Accessor, build string) RTCode {
	return RTCode{Node: codenode.Code("if (typeof ", v, " === 'string') return "+build, v, ");", throwInvalidAt("string", v)), Type: CodeRB}
}

// typedWireRestoreVisitor emits non-mutating W_<id> -> T_<id> restore bodies so v stays statically typed.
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
		cast := ""
		if isBrandedPrimitive(rt) {
			cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
		}
		return typedBigintRestore(ctx, v, cast)

	case reflection.KindLiteral:
		switch literalFlavour(rt) {
		case litBigInt:
			cast := ""
			if rt.ID != "" && ctx != nil && ctx.walker != nil {
				cast = ctx.walker.tsAnn(" as " + TypeRef(rt.ID))
			}
			return typedBigintRestore(ctx, v, cast)
		case litSymbol:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitTypedWireObjectRestore(rt, ctx, v)

	case reflection.KindClass:
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			return typedStringRestore(v, info.Builtin+".from(")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return typedStringRestore(v, "new Date(")
		case reflection.SubKindUrl:
			return typedStringRestore(v, "new URL(")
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

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func emitTypedWireClassObjectRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if registration, ok := scriptcClassReg(rt, ctx); ok && registration.HasSerialize {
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
	signatures := liveIndexSignatures(rt, ctx)
	result := ctx.element("r", v)
	slots := collectCompactDeclaredSlots(rt, ctx)
	var reqEntries []RTCode
	var restore, optWrites codeBuilder
	restore.add("if (", restoreObjectGuard(v), ") {")
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		if slot.optional {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			value, ok := safeChildCode(slot.childRef, local, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			if isInheritedPropertyName(slot.name) {
				optWrites.add("if (", propertyIsEnumerableGuard(v, slot.name), ") ")
			}
			optWrites.writeRead(wireRead{value: value}, codenode.Code("{const ", local, " = ", accessor, ";if (", local, " !== undefined) {",
				result.Member(slot.name, slot.isSafeName), " = "), slot.childRef, ";}}", ctx)
			continue
		}
		read := accessor
		if ctx.walker != nil && ctx.walker.mergedViews[v] {
			// A hoisted child fn takes the read as a param: a typed local gives it the prop's own wire type.
			read = ctx.element("el", accessor)
			bindWireLocal(slot.childRef, read, ctx)
			restore.add("const ", read, " = ", requiredReadAccessor(v, accessor, slot.childRef, ctx), ";")
		}
		value, ok := safeChildCode(slot.childRef, read, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, value, ctx), "", CodeE))
	}
	restore.add("const ", result, restoreShapeTypeAnn(rt, ctx, true)+" = {", joinedCodes(reqEntries, ",").Node, "}"+restoreShapeInitCast(rt, ctx, true)+";")
	if len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), false)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		restore.code(loop)
	}
	restore.add(optWrites.done(CodeS).Node, "return ", typedClassResultCode(rt, ctx, expr(result)).Node, ";}", throwInvalidAt("object", v))
	return restore.done(CodeRB)
}

func emitTypedWireArrayRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	item := ctx.element("el", v)
	itemCast := bindWireLocal(rt.Child, item, ctx)
	value, ok := safeChildCode(rt.Child, item, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	if isIdentityOf(ctx, value, item) {
		return RTCode{Type: CodeS}
	}
	arrVar := ctx.NextLocalVar("a")
	index := ctx.counter("i")
	read := wireRead{value: value}
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, " = ", v.Index(index), itemCast+";")
	}
	fill.writeRead(read, codenode.Code(arrVar+"[", index, "] = "), rt.Child, ";", ctx)
	return RTCode{Node: codenode.Code("if (", isArray(v), ") {const "+arrVar+typedArrayTargetAnn(rt, ctx)+" = new Array(", v, ".length);",
		countLoop(index, "0", lengthOf(v), fill.done(CodeS)).Node, "return "+arrVar+";}", throwInvalidAt("array", v)), Type: CodeRB}
}

func emitTypedWireNativeIterableRestore(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	index := ctx.counter("e")
	if isMap {
		entry := ctx.element("me", v)
		setWireLocalType(rt, entry, "%s[number]", ctx)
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
		mapVar := ctx.NextLocalVar("m")
		var fill codeBuilder
		fill.add("const ", entry, " = ", v.Index(index), ctx.walker.tsAnn("!")+";", throwUnlessArray(entry), "if (", entry, ".length !== 2) ", throwInvalidAt("tuple", entry))
		fill.writeRead(wireRead{value: key}, mapVar+".set(", innerTypeAt(innerTypes, 0), ",", ctx)
		fill.writeRead(wireRead{value: value}, "", innerTypeAt(innerTypes, 1), ");", ctx)
		return typedIterableRestore(rt, ctx, v, index, mapVar, "Map", fill.done(CodeS))
	}
	item := ctx.element("el", v)
	itemCast := ""
	read := identityRead(item)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemCast = bindWireLocal(innerTypes[0], item, ctx)
		var ok bool
		read.value, ok = safeChildCode(innerTypes[0], item, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
	}
	// A branded item needs its T_<id> cast in TS, which `new Set(v)` has no slot for.
	if isIdentityOf(ctx, read.value, item) && !isBrandedPrimitive(ctx.ResolveRef(innerTypeAt(innerTypes, 0))) {
		return RTCode{Node: codenode.Code("if (", isArray(v), ") return new Set(", v, ");", throwInvalidAt("array", v)), Type: CodeRB}
	}
	setVar := ctx.NextLocalVar("s")
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, " = ", v.Index(index), itemCast+";")
	}
	fill.writeRead(read, setVar+".add(", innerTypeAt(innerTypes, 0), ");", ctx)
	return typedIterableRestore(rt, ctx, v, index, setVar, "Set", fill.done(CodeS))
}

// typedIterableRestore fills a new Map or Set, held by outVar, from every item of v.
func typedIterableRestore(rt *reflection.RunType, ctx *EmitContext, v, index *codenode.Accessor, outVar, class string, fill RTCode) RTCode {
	return RTCode{Node: codenode.Code("if (", isArray(v), ") {const "+outVar+typedTargetAnn(rt, ctx)+" = new "+class+"();",
		countLoop(index, "0", lengthOf(v), fill).Node, "return "+outVar+";}", throwInvalidAt("array", v)), Type: CodeRB}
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
		value = withEnd(value, ctx.walker.tsAnn(" as "+TypeRef(rt.ID)))
	}
	var body codeBuilder
	body.node(read.prologue)
	body.text("return ")
	body.code(value)
	body.text(";")
	return body.done(CodeRB)
}

func compileTypedWireParseChild(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool) {
	if child == nil {
		return identityRead(accessor), true
	}
	resolved := ctx.ResolveRef(child)
	if resolved == nil {
		return identityRead(accessor), true
	}
	if ctx.walker == nil {
		return emitTypedWireParseExpr(resolved, ctx, accessor)
	}
	var read wireRead
	ok, depend := true, false
	ctx.walker.inlineFrame(resolved, func() {
		if depend, _ = ctx.walker.shouldDependOnChild(resolved); !depend {
			read, ok = emitTypedWireParseExpr(resolved, ctx, accessor)
		}
	})
	if depend {
		read.value, ok = safeChildCode(child, accessor, ctx)
	}
	return read, ok
}

func emitTypedWireParseExpr(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	read, ok := typedWireParseVisitor(rt, ctx, v)
	if !ok {
		return wireRead{}, false
	}
	return applyTypedWireParsePostConstraints(rt, ctx, read)
}

func applyTypedWireParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, read wireRead) (wireRead, bool) {
	needsPost := rt.FormatAnnotation != nil || len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0
	if !needsPost {
		return read, true
	}
	var post codeBuilder
	post.node(read.prologue)
	target := read.value.Node.Accessor()
	if target == nil || !isSimpleIdentifier(target.Text()) {
		target = ctx.element("res", target)
		post.add("const ", target, " = ", read.value.Node, ";")
		read.value = identityExpr(target)
	}
	previous := ctx.currentAccessor
	ctx.currentAccessor = atAccessor(target)
	if rt.FormatAnnotation != nil {
		if check := parseFormatCheck(rt, ctx, target); check != nil {
			post.add("if (!(", check, ")) ", throwInvalidAt(rt.FormatAnnotation.Name, target))
		}
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
		for _, containsCheck := range rt.Contains {
			post.code(emitParseContainsCheck(ctx, rt, containsCheck))
		}
	}
	for _, patternProp := range rt.PatternProps {
		post.code(emitParsePatternPropCheck(ctx, patternProp))
	}
	for _, propNames := range rt.PropNames {
		post.code(emitParsePropNamesCheck(ctx, propNames))
	}
	ctx.currentAccessor = previous
	return wireRead{prologue: post.nodes.Done(), value: read.value}, true
}

func isSimpleIdentifier(expr string) bool {
	if expr == "" {
		return false
	}
	for i := 0; i < len(expr); i++ {
		if !isIdentPart(expr[i]) {
			return false
		}
	}
	return true
}

func typedWireParseVisitor(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return wireRead{}, false
		}
		return identityRead(v), true

	case reflection.KindString:
		return checkedRead(throwUnlessType("string", v), identityExpr(v))

	case reflection.KindBoolean:
		return checkedRead(throwUnlessType("boolean", v), identityExpr(v))

	case reflection.KindNull:
		return checkedRead(codenode.Code("if (", v, " !== null) ", throwInvalidAt("null", v)), identityExpr(v))

	case reflection.KindUndefined, reflection.KindVoid:
		return wireRead{value: textExpr("undefined")}, true

	case reflection.KindNumber:
		return leafRead(emitNumberParse(ctx, v), v)

	case reflection.KindBigInt:
		return checkedRead(codenode.Code(throwUnlessType("string", v), "if (!", bigintWireRegex(ctx), ".test(", v, ")) ", throwInvalidAt("bigint", v)),
			expr("BigInt(", v, ")"))

	case reflection.KindLiteral:
		if literalFlavour(rt) == litBigInt {
			value := ctx.element("bi", v)
			return checkedRead(codenode.Code(throwUnlessType("string", v), "if (!", bigintWireRegex(ctx), ".test(", v, ")) ", throwInvalidAt("literal", v),
				"const ", value, " = BigInt(", v, ");", literalBigIntCheck(rt, value, v)), identityExpr(value))
		}
		return leafRead(emitLiteralParse(rt, ctx, v), v)

	case reflection.KindEnum:
		return leafRead(emitEnumParse(rt, v), v)

	case reflection.KindTemplateLiteral:
		return leafRead(emitTemplateLiteralParse(rt, ctx, v), v)

	case reflection.KindObject:
		return checkedRead(codenode.Code("if (!", objectGuard(v, nil), ") ", throwInvalidAt("object", v)), identityExpr(v))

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

	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return wireRead{}, false
	}
	panic("unreachable")
}

// typedChildReader reads one child of a typed wire value.
type typedChildReader func(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool)

func emitTypedWireTupleParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	build, _, ok := emitTypedWireTupleBuildCode(rt, ctx, v, compileTypedWireParseChild)
	if !ok {
		return wireRead{}, false
	}
	return checkedRead(codenode.Code(throwUnlessArray(v), build.prologue), build.value)
}

// safeChildRead reads a typed restore child through safeChildCode, which needs no prologue.
func safeChildRead(ctx *EmitContext, child *reflection.RunType, accessor *codenode.Accessor) (wireRead, bool) {
	value, ok := safeChildCode(child, accessor, ctx)
	return wireRead{value: value}, ok
}

func arrayRestoreBlock(v *codenode.Accessor, expected string, build wireRead, ctx *EmitContext) RTCode {
	var restore codeBuilder
	restore.add("if (", isArray(v), ") {")
	restore.writeRead(build, "return ", nil, ";}", ctx)
	restore.node(throwInvalidAt(expected, v))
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

// emitTypedWireTupleBuildCode builds a typed T_<id> tuple literal from the W_<id> slots; v is already an array.
func emitTypedWireTupleBuildCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, child typedChildReader) (wireRead, bool, bool) {
	tuple := wireTupleOf(rt, ctx)
	slots := tuple.Slots
	restIndex := tuple.RestIndex
	fixed := tuple.Reshaped()
	changed := fixed
	count := strconv.Itoa(len(slots))
	var body codeBuilder
	badLength := func(test string) *codenode.Node { return codenode.Wrap("", v.Node(), ".length "+test) }
	switch {
	case fixed:
		body.throwTupleWireError(badLength("!== "+count), ctx)
	case restIndex >= 0:
		body.add("if (", badLength("< "+strconv.Itoa(len(slots)-1)), ") ", throwInvalidAt("tuple", v))
	case tuple.AllRequired() || len(slots) == 0:
		body.add("if (", badLength("!== "+count), ") ", throwInvalidAt("tuple", v))
	default:
		body.add("if (", badLength("> "+count), ") ", throwInvalidAt("tuple", v))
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
			rest, arrVar, childChanged, ok := emitTypedWireTupleRest(tuple, member, ctx, v, fixed, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(rest)
			elems = append(elems, textExpr("..."+arrVar))
			changed = changed || childChanged
		case slotOptional:
			optional, optVar, childChanged, ok := emitTypedWireTupleOptional(tuple, slot, ctx, v, fixed, child)
			if !ok {
				return wireRead{}, false, false
			}
			body.node(optional)
			elems = append(elems, textExpr(optVar))
			changed = changed || childChanged
		default:
			local := ctx.element("el", accessor)
			bindWireLocal(member.Child, local, ctx)
			read, ok := child(ctx, member.Child, local)
			if !ok {
				return wireRead{}, false, false
			}
			if read.spellsLocal(local) {
				body.add("const ", local, " = ", accessor, ";")
			}
			body.node(read.prologue)
			elems = append(elems, brandValue(member.Child, read.value, ctx))
			changed = changed || read.prologue != nil || !isIdentityOf(ctx, read.value, local)
		}
	}
	result := ctx.element("t", v)
	literal := wrapped("[", joinedCodes(elems, ","), "]", CodeE)
	if tuple.HasOptional() {
		// A plain-wire short tuple stays short: absent trailing optionals stay absent.
		if !fixed && restIndex < 0 {
			literal = expr(literal.Node, ".slice(0, ", v, ".length)")
		}
	}
	ann := ""
	switch {
	case ctx.Profile().UntypedOptionalRestTuples() && (tuple.HasOptional() || restIndex >= 0) && ctx.walker != nil && ctx.walker.useLooseInner():
		// optional-rest-tuple-value: no value of an optional or rest tuple type, so a loose walk keeps it untyped, even nested.
		ann = ctx.walker.tsAnn(": any")
	case tuple.HasOptional():
		// exactOptionalPropertyTypes refuses an explicit undefined in an optional slot, so the literal is cast instead.
		literal = asTypeOfCode(rt, literal, ctx)
	default:
		ann = typedTargetAnn(rt, ctx)
	}
	body.add("const ", result, ann+" = ", literal.Node, ";")
	return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, changed, true
}

// emitTypedWireTupleOptional: the absent marker (fixed wire) or a missing or null item (plain wire) reads as undefined.
func emitTypedWireTupleOptional(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v *codenode.Accessor, fixed bool, child typedChildReader) (*codenode.Node, string, bool, bool) {
	member := slot.Member
	raw := ctx.element("el", tuple.Read(member, v))
	local := ctx.element("el", raw)
	localCast := bindWireLocal(member.Child, local, ctx)
	read, ok := child(ctx, member.Child, local)
	if !ok {
		return nil, "", false, false
	}
	optVar := ctx.NextLocalVar("o")
	optAnn := ""
	if resolved := ctx.ResolveRef(member.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
		optAnn = ctx.walker.tsAnn(": " + TypeRef(resolved.ID) + " | undefined")
	}
	present := codenode.Wrap("", raw.Node(), " !== "+slot.Absent)
	if !fixed {
		present = codenode.Code(tuple.Index(member, v), " < ", v, ".length && ", raw, " !== null")
	}
	var body codeBuilder
	body.add("const ", raw, " = ", tuple.Read(member, v), ";let "+optVar+optAnn+" = undefined;if (", present, ") {")
	if read.spellsLocal(local) {
		body.add("const ", local, " = ", raw, localCast+";")
	}
	body.writeRead(read, optVar+" = ", member.Child, ";}", ctx)
	return body.nodes.Done(), optVar, read.prologue != nil || !isIdentityOf(ctx, read.value, local), true
}

// emitTypedWireTupleRest: the fixed wire nests rest items in its last slot; the plain wire inlines them.
func emitTypedWireTupleRest(tuple wireTupleModel, member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, fixed bool, child typedChildReader) (*codenode.Node, string, bool, bool) {
	index := ctx.counter("i")
	item := ctx.element("el", v)
	itemCast := bindWireLocal(member.Child, item, ctx)
	read, ok := child(ctx, member.Child, item)
	if !ok {
		return nil, "", false, false
	}
	arrVar := ctx.NextLocalVar("a")
	arrAnn := ""
	if resolved := ctx.ResolveRef(member.Child); resolved != nil && resolved.ID != "" && ctx.walker != nil {
		arrAnn = ctx.walker.tsAnn(": " + TypeRef(resolved.ID) + "[]")
	}
	var body, fill codeBuilder
	src, start, end := v, positionStr(member), tuple.RestEnd(v)
	if fixed {
		src = ctx.element("rest", tuple.Read(member, v))
		body.add("const ", src, " = ", tuple.Read(member, v), ";")
		body.throwTupleWireError(codenode.Wrap("!", isArray(src), ""), ctx)
		start, end = "0", lengthOf(src)
	}
	if read.spellsLocal(item) {
		fill.add("const ", item, " = ", src.Index(index), itemCast+";")
	}
	fill.writeRead(read, arrVar+".push(", member.Child, ");", ctx)
	body.add("const "+arrVar+arrAnn+" = [];", countLoop(index, start, end, fill.done(CodeS)).Node)
	return body.nodes.Done(), arrVar, read.prologue != nil || !isIdentityOf(ctx, read.value, item), true
}

func typedWireScalarGuard(member *reflection.RunType, v *codenode.Accessor) (*codenode.Node, bool) {
	if member == nil || member.FormatAnnotation != nil {
		return nil, false
	}
	is := func(literal string) (*codenode.Node, bool) { return codenode.Wrap("", v.Node(), " === "+literal), true }
	switch member.Kind {
	case reflection.KindNull:
		return is("null")
	case reflection.KindString:
		return typeofCheck(v, "string"), true
	case reflection.KindNumber:
		return codenode.Code(typeofCheck(v, "number"), " && Number.isFinite(", v, ")"), true
	case reflection.KindBoolean:
		return typeofCheck(v, "boolean"), true
	case reflection.KindLiteral:
		if literalFlavour(member) != litPrimitive {
			return nil, false
		}
		switch lit := member.Literal.(type) {
		case string:
			return is(jsquote.Single(lit))
		case float64:
			return is(strconv.FormatFloat(lit, 'g', -1, 64))
		case int:
			return is(strconv.Itoa(lit))
		case int64:
			return is(strconv.FormatInt(lit, 10))
		case bool:
			return is(strconv.FormatBool(lit))
		}
		return nil, false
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
		body.Text(label, ": {")
		for _, guard := range guards {
			body.Add("if (", guard, ") break "+label+";")
		}
		body.Add(throwInvalidAt("union", v), "}")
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

// wireVar names the wire string the error reports, since biVar holds the converted bigint.
func literalBigIntCheck(rt *reflection.RunType, value, wire *codenode.Accessor) *codenode.Node {
	decimal, ok := rt.Literal.(string)
	if !ok || !IsDecimalInteger(decimal) {
		return nil
	}
	return codenode.Code("if (", value, " !== "+decimal+"n) ", throwInvalidAt("literal", wire))
}

func emitTypedWireClassParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return checkedRead(throwUnlessType("string", v), expr(info.Builtin+".from(", v, ")"))
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		date := ctx.element("d", v)
		arg := v
		if ctx.Profile().CastsDateConstructorArg() {
			// date-from-narrowed-union: a compact slot's `string | 0` narrowed to string still builds a dynamic Date.
			arg = v.View("", ctx.walker.tsAnn(" as string"))
		}
		return checkedRead(codenode.Code(throwUnlessType("string", v), "const ", date, " = new Date(", arg, ");if (Number.isNaN(", date, ".getTime())) ",
			throwInvalidAt("date", v)), identityExpr(date))
	case reflection.SubKindUrl:
		return checkedRead(throwUnlessType("string", v), expr("new URL(", v, ")"))
	case reflection.SubKindSet:
		return emitTypedWireSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitTypedWireMapParse(rt, ctx, v)
	case reflection.SubKindNone:
		registration, registered := scriptcClassReg(rt, ctx)
		if registered && !registration.HasSerialize {
			read, ok := emitTypedWireObjectParse(rt, ctx, v)
			if !ok {
				return wireRead{}, false
			}
			read.value = typedClassResultCode(rt, ctx, read.value)
			return read, true
		}
		if registered {
			// The handler builds the instance from its own wire form; the validator then checks it, as off-typed.
			instance := ctx.element("c", v)
			validateOp := "validate"
			if ctx.ChecksUnknownKeys() {
				validateOp = "validateStrict"
			}
			return checkedRead(codenode.Code("const ", instance, " = ", classDeserializeExpr(rt, expr(v)).Node, ";if (!(",
				ctx.registerRTLookup(ctx.CrossFamilyVariantHash(validateOp)+"_"+rt.ID), "?.fn(", instance, ") ?? true)) ", throwInvalidAt("object", v)),
				identityExpr(instance))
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
		guard = codenode.Code(guard, " && Object.prototype.toString.call(", v, ") === '[object Object]'")
	}
	body.add("if (!(", guard, ")) ", throwInvalidAt("object", v))

	var optWrites codeBuilder
	var reqEntries []RTCode
	for _, slot := range slots {
		if absentFromKeyedWire(slot, ctx) {
			continue
		}
		accessor := v.Member(slot.name, slot.isSafeName)
		if slot.optional {
			local := ctx.element("el", accessor)
			bindWireLocal(slot.childRef, local, ctx)
			read, ok := compileTypedWireParseChild(ctx, slot.childRef, local)
			if !ok {
				return wireRead{}, false
			}
			if isInheritedPropertyName(slot.name) {
				optWrites.add("if (", propertyIsEnumerableGuard(v, slot.name), ") ")
			}
			optWrites.add("{const ", local, " = ", accessor, ";if (", local, " !== undefined) {")
			optWrites.writeRead(read, codenode.Code(result.Member(slot.name, slot.isSafeName), " = "), slot.childRef, ";}}", ctx)
			continue
		}
		readAccessor := requiredReadAccessor(v, accessor, slot.childRef, ctx)
		read, ok := compileTypedWireParseChild(ctx, slot.childRef, readAccessor)
		if !ok {
			return wireRead{}, false
		}
		if read.prologue == nil && isIdentityOf(ctx, read.value, readAccessor) {
			read.value = expr(requiredAnyRead(slot.name, v, readAccessor))
		}
		body.node(read.prologue)
		reqEntries = append(reqEntries, wrapped(jsonObjectKeyLiteral(slot.name, slot.isSafeName)+":", brandValue(slot.childRef, read.value, ctx), "", CodeE))
	}

	body.add("const ", result, restoreShapeTypeAnn(rt, ctx, true)+" = {", joinedCodes(reqEntries, ",").Node, "}"+restoreShapeInitCast(rt, ctx, true)+";")
	if len(signatures) > 0 {
		key := ctx.key("k", v)
		loop, ok := emitTypedWireIndexLoopCode(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), true)
		if !ok {
			return wireRead{}, false
		}
		body.code(loop)
	}
	body.code(optWrites.done(CodeS))

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.add("if (!(", unionMemberKeyAssertionOn(rt, ctx, v, strictWireKeyAssertion), ")) ", throwInvalidAt("never", v))
	}
	return wireRead{prologue: body.nodes.Done(), value: identityExpr(result)}, true
}

func emitTypedWireArrayParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	if rt.Child == nil {
		return wireRead{}, false
	}
	result := ctx.element("a", v)
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	itemCast := bindWireLocal(rt.Child, item, ctx)
	read, ok := compileTypedWireParseChild(ctx, rt.Child, item)
	if !ok {
		return wireRead{}, false
	}
	var fill codeBuilder
	if read.prologue == nil && isIdentityOf(ctx, read.value, item) {
		fill.add(result.Index(index), " = ", v.Index(index), itemCast+";")
	} else {
		if read.spellsLocal(item) {
			fill.add("const ", item, " = ", v.Index(index), itemCast+";")
		}
		fill.writeRead(read, codenode.Code(result.Index(index), " = "), rt.Child, ";", ctx)
	}
	return checkedRead(codenode.Code(throwUnlessArray(v), "const ", result, typedArrayTargetAnn(rt, ctx)+" = new Array(", v, ".length);",
		countLoop(index, "0", lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

func emitTypedWireSetParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	result := ctx.element("s", v)
	index := ctx.counter("i")
	item := ctx.element("el", v.Index(index))
	itemCast := ""
	read := identityRead(item)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		itemCast = bindWireLocal(innerTypes[0], item, ctx)
		var ok bool
		read, ok = compileTypedWireParseChild(ctx, innerTypes[0], item)
		if !ok {
			return wireRead{}, false
		}
	}
	var fill codeBuilder
	if read.spellsLocal(item) {
		fill.add("const ", item, " = ", v.Index(index), itemCast+";")
	}
	fill.writeRead(read, codenode.Code(result, ".add("), innerTypeAt(innerTypes, 0), ");", ctx)
	return checkedRead(codenode.Code(throwUnlessArray(v), "const ", result, typedTargetAnn(rt, ctx)+" = new Set();",
		countLoop(index, "0", lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

func emitTypedWireMapParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) (wireRead, bool) {
	innerTypes := iterableInnerTypes(rt, ctx)
	result := ctx.element("m", v)
	index := ctx.counter("i")
	entry := ctx.element("me", v.Index(index))
	keyLocal, valueLocal := ctx.element("mk", entry.At(0)), ctx.element("mv", entry.At(1))
	setWireLocalType(rt, entry, "%s[number]", ctx)
	setWireLocalType(rt, keyLocal, "%s[number][0]", ctx)
	setWireLocalType(rt, valueLocal, "%s[number][1]", ctx)
	key := identityRead(keyLocal)
	if len(innerTypes) > 0 && innerTypes[0] != nil {
		var ok bool
		key, ok = compileTypedWireParseChild(ctx, innerTypes[0], keyLocal)
		if !ok {
			return wireRead{}, false
		}
	}
	value := identityRead(valueLocal)
	if len(innerTypes) > 1 && innerTypes[1] != nil {
		var ok bool
		value, ok = compileTypedWireParseChild(ctx, innerTypes[1], valueLocal)
		if !ok {
			return wireRead{}, false
		}
	}
	var fill codeBuilder
	fill.add("const ", entry, " = ", v.Index(index), ctx.walker.tsAnn("!")+";", throwUnlessArray(entry), "if (", entry, ".length !== 2) ", throwInvalidAt("tuple", entry))
	if key.spellsLocal(keyLocal) {
		fill.add("const ", keyLocal, " = ", entry.At(0), ";")
	}
	fill.node(key.prologue)
	if value.spellsLocal(valueLocal) {
		fill.add("const ", valueLocal, " = ", entry.At(1), ";")
	}
	fill.add(value.prologue, result, ".set(", brandValue(innerTypeAt(innerTypes, 0), key.value, ctx).Node, ",",
		brandValue(innerTypeAt(innerTypes, 1), value.value, ctx).Node, ");")
	return checkedRead(codenode.Code(throwUnlessArray(v), "const ", result, typedTargetAnn(rt, ctx)+" = new Map();",
		countLoop(index, "0", lengthOf(v), fill.done(CodeS)).Node), identityExpr(result))
}

// asTypeOfCode casts a whole value expr to rt's T_<id> in TS only, with no parens: JS keeps expr byte for byte.
func asTypeOfCode(rt *reflection.RunType, expr RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || rt == nil || rt.ID == "" {
		return expr
	}
	return withEnd(expr, ctx.walker.tsAnn(" as "+TypeRef(rt.ID)))
}

func castTS(target *reflection.RunType, suffix string, value *codenode.Accessor, ctx *EmitContext) *codenode.Accessor {
	if ctx.walker == nil || target == nil || target.ID == "" {
		return value
	}
	return value.View(ctx.walker.tsAnn("("), ctx.walker.tsAnn(" as "+TypeRef(target.ID)+suffix+")"))
}

// castSlice is castTS for a copied rest, sliceType spelled whole.
func castSlice(slice *codenode.Node, sliceType string, ctx *EmitContext) *codenode.Node {
	return codenode.Wrap(ctx.walker.tsAnn("("), slice, ctx.walker.tsAnn(" as "+sliceType)+ctx.walker.tsAnn(")"))
}

// emitTypedWireIndexLoopCode mirrors emitIndexSigRebuildLoop and emitIndexSigParseLoop.
// A wire key named after the prototype is refused, a declared key skipped.
func emitTypedWireIndexLoopCode(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node, parse bool) (RTCode, bool) {
	type arm struct {
		guard *codenode.Node
		code  RTCode
		noop  bool
	}
	var guarded, catchAll, synthetic []arm
	for _, sig := range signatures {
		local := ctx.element("el", v)
		bindWireLocal(sig.Child, local, ctx)
		var read wireRead
		var ok bool
		if parse {
			read, ok = compileTypedWireParseChild(ctx, sig.Child, local)
		} else {
			read.value, ok = safeChildCode(sig.Child, local, ctx)
		}
		if !ok {
			return RTCode{}, false
		}
		var write codeBuilder
		if read.spellsLocal(local) {
			write.add("const ", local, " = ", wireIndexRead(v, sig, ctx, key), ";")
		}
		write.writeRead(read, codenode.Code(result.Index(indexKey(sig, ctx, key)), " = "), sig.Child, ";", ctx)
		item := arm{guard: indexSignatureKeyGuard(sig, ctx, key), code: write.done(CodeS), noop: read.prologue == nil && isIdentityOf(ctx, read.value, local)}
		switch {
		case parse && isSyntheticPatternPropSig(sig):
			synthetic = append(synthetic, item)
		case item.guard == nil:
			catchAll = append(catchAll, item)
		default:
			guarded = append(guarded, item)
		}
	}
	var body codeBuilder
	writeGuarded := func(items []arm) {
		for _, item := range items {
			body.ifNode(item.guard)
			body.add("{", item.code.Node, " continue;}")
		}
	}
	body.add("for (const ", key, " in ", v, ") {", unsafeKeyThrow(key), skip)
	switch {
	case len(catchAll) > 0:
		writeGuarded(guarded)
		if catchAll[0].noop {
			writeGuarded(synthetic)
		}
		body.code(catchAll[0].code)
	case len(guarded) > 0 && (parse || ctx.Profile().DataOnlyValues()):
		// A data-only record has no slot for the key, and dropping it would hide it from validation.
		writeGuarded(guarded)
		body.node(throwInvalidAt("never", v))
	default:
		writeGuarded(guarded)
		writeGuarded(synthetic)
		body.node(rawKeyCopy(result, v, key, ctx))
	}
	body.text("}")
	return body.done(CodeS), true
}
