package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// FormatTransformEmitter implements the value-transform family behind createFormatTransformFn<T>: it applies
// a format's value mutation wherever a TypeFormat brand specifies one (trim / lowercase / uppercase /
// capitalize, domain / ip / url lowercasing), in place. IDENTITY is the default for every non-transforming
// kind, and there are no unsupported kinds, so a type with no transforming format compiles to `return v`.
// It reaches a string format through objects, user classes, arrays, tuples, record values, Map keys and values,
// Set items and union members (formattransform_union.go). Date, URL and other native classes pass through unchanged.
type FormatTransformEmitter struct{}

// Args mirrors validate / prepareForJson: a single value arg, mutated and returned.
func (FormatTransformEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports is true for (almost) every kind, identity being a valid transform, so createFormatTransformFn<T>
// still resolves to a real fn and a parent dep-call still hits a live factory.
func (FormatTransformEmitter) Supports(rt *reflection.RunType) bool {
	if rt == nil {
		return false
	}
	if rt.Kind == reflection.KindArray {
		return rt.Child != nil
	}
	return true
}

func (FormatTransformEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType implements the walker's dispatch-time noop gate: identity being this family's default, without
// it every NAMED compound child was dep-called into an entry that itself rendered as the noop short-form,
// chaining `v.inner = <fmtHash>_<id>.fn(v.inner)` calls that do nothing. isNoopForFormatTransform proves no
// value-transforming format and no fmt override is reachable, so parents compose around such a child.
func (FormatTransformEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForFormatTransform(rt, ctx)
}

// ReturnName is `v`: format mutates the input value, or rebinds it at a transforming leaf, and returns it.
func (FormatTransformEmitter) ReturnName() string {
	return "v"
}

// EmitVisitor: identity is an empty CodeS, which Finalize makes `return v`.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (FormatTransformEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {
	case reflection.KindString:
		read := v.As(ctx.walker.ts().only(typeString), codenode.InParens)
		if transformed := formatTransformExpr(rt, read, ctx); transformed != nil {
			// A transform returns a plain string, not the branded type.
			return expr(v, "=", codenode.Cast(transformed.Ungrouped(), ctx.walker.ts().name(valueName(rt.ID)), 0))
		}
		return RTCode{Type: CodeS}

	case reflection.KindObjectLiteral:
		return emitObjectFormat(rt, ctx, v)

	case reflection.KindClass:
		// Date, URL, Temporal and other native classes pass through unchanged.
		switch rt.SubKind {
		case reflection.SubKindNone:
			return emitObjectFormat(rt, ctx, v)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitIterableFormat(rt, ctx, v)
		}
		return RTCode{Type: CodeS}

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyFormat(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayFormat(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleFormat(rt, ctx)

	case reflection.KindTupleMember:
		return emitTupleMemberFormat(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionFormat(rt, ctx, v)

	case reflection.KindIndexSignature:
		// Reached with no parent object: an object walks its own signatures (emitObjectFormat).
		return emitIndexSignaturesFormat(nil, []*reflection.RunType{rt}, ctx, v)

	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeS}
	}
	panic("unreachable")
}

func (FormatTransformEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// formatTransformExpr returns rt's transform applied to v (`v.trim().toLowerCase()`), nil when its format has none.
func formatTransformExpr(rt *reflection.RunType, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	emitter, ok := formats.LookupForRunType(rt)
	if !ok {
		return nil
	}
	transformer, ok := emitter.(formats.FormatTransformer)
	if !ok {
		return nil
	}
	return transformer.EmitFormatTransform(rt.FormatAnnotation, v, ctx)
}

// NestedTransformIDs lists the strings below root a mock of root draws and their format rewrites, in walk order.
// A string with its own fmt override is left out: loading it would apply the override where it did not before.
func NestedTransformIDs(root *reflection.RunType, resolve func(ref *reflection.RunType) *reflection.RunType) []string {
	var ids []string
	scratch := formats.NewScratchEmitContext()
	reflection.MockReaches(root, resolve, func(node *reflection.RunType) bool {
		if node.ID != root.ID && node.Kind == reflection.KindString && overrideHashForTag(node, "fmt") == "" &&
			formatTransformExpr(node, codenode.Argument("v"), scratch) != nil {
			ids = append(ids, node.ID)
		}
		return false
	})
	return ids
}

func emitObjectFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	var members []RTCode
	var indexSigs []*reflection.RunType
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.IsStatic || isMethodMember(resolved.Kind) || skipsFormat(rt, resolved) {
			continue
		}
		if resolved.Kind == reflection.KindIndexSignature {
			indexSigs = append(indexSigs, resolved)
			continue
		}
		childRT := ctx.CompileChild(child, CodeS)
		switch {
		case childRT.IsEmpty():
		case hasNoSetter(resolved):
			// A copy of a no-setter member: a plain value owns the key, a class value still answers through its accessor.
			members = append(members, ifCode(propertyIsEnumerableGuard(v, resolved.Name), "{", childRT, "}"))
		default:
			members = append(members, childRT)
		}
	}
	if len(indexSigs) > 0 {
		members = append(members, emitIndexSignaturesFormat(rt, indexSigs, ctx, v))
	}
	return joinStatementCodes(members...)
}

// emitIndexSignaturesFormat writes each value back under its own key: the JSON mutate loop's key handling, values only.
// parent is nil for a signature reached on its own; else its declared keys are skipped.
func emitIndexSignaturesFormat(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	ordered := orderIndexSignatures(slices.DeleteFunc(slices.Clone(sigs), func(sig *reflection.RunType) bool {
		return sig == nil || sig.Child == nil || ctx.ResolveRef(sig.Child) == nil
	}), ctx)
	if len(ordered) == 0 {
		return RTCode{Type: CodeS}
	}
	key := ctx.key("k", v)
	// computed-write-class-dispatch: a keyed write makes every scriptc class method dynamic.
	// A user class keeps its prototype, so stays in place.
	var rebuilt *codenode.Accessor
	if ctx.Profile().RebuildsRecordsAsLiterals() && (parent == nil || parent.Kind == reflection.KindObjectLiteral) {
		rebuilt = ctx.element("r", nil)
	}
	written := v
	if rebuilt != nil {
		written = rebuilt
	}
	codes := make([]RTCode, len(ordered))
	anyWork := false
	for i, sig := range ordered {
		ctx.SetChildAccessor(ctx.nonNull(written.Index(key)))
		codes[i] = ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor(nil)
		anyWork = anyWork || !codes[i].IsEmpty()
	}
	if !anyWork {
		return RTCode{Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	typedRecord := rebuilt != nil && typedRebuild(parent, ordered, ctx)
	if rebuilt != nil {
		recordType := ctx.AnyType()
		if typedRecord {
			recordType = ctx.valueType(parent)
		}
		body.add("const ", rebuilt, codenode.Annotation(recordType, false), "={};")
	}
	body.add("for(const ", key, " in ", v, "){")
	if rebuilt != nil {
		// A cast, not a `!`: scriptc throws on a `!` past a null value.
		copied := v.Index(key)
		if typedRecord {
			copied = castTS(ctx.ResolveRef(ordered[0].Child), copied, ctx)
		}
		body.add(rebuilt.Index(key), "=", copied, ";")
	}
	body.node(siblingNamedSkipCode(ordered[0], ctx, key))
	for i, sig := range ordered {
		guard := indexSignatureKeyGuard(sig, ctx, key)
		if guard == nil {
			// A catch-all takes every key the guarded arms before it left.
			if !codes[i].IsEmpty() {
				if i > 0 {
					body.text("else{")
					body.code(codes[i])
					body.text("}")
				} else {
					body.code(codes[i])
				}
			}
			break
		}
		if i > 0 {
			body.text("else ")
		}
		body.ifNode(guard)
		body.text("{")
		body.code(codes[i])
		body.text("}")
	}
	body.text("}")
	if rebuilt != nil {
		body.add(writeTarget(v).Unasserted(), "=", rebuilt, ";")
	}
	return body.done(CodeS)
}

// writesIndexSignature reports an object whose index signature value the format transform writes.
func writesIndexSignature(rt *reflection.RunType, ctx *EmitContext) bool {
	return slices.ContainsFunc(rt.Children, func(child *reflection.RunType) bool {
		return child.Kind == reflection.KindIndexSignature && child.Child != nil && !isNoopForFormatTransform(child.Child, ctx)
	})
}

// typedRebuild reports a record whose own type takes a bare `{}` and one value type for every key; any other is
// rebuilt as any, so no key the signature does not own goes through its value's cast.
func typedRebuild(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext) bool {
	return parent != nil && len(sigs) == 1 && len(parent.Children) == 1 && !sigs[0].Readonly &&
		!looseIndexSig(ctx.Profile(), parent, ctx.ResolveRef) && indexSignatureTier(sigs[0], ctx) == 2
}

// writeTarget writes past a cast (a union member read through its type): scriptc takes no write to a cast.
func writeTarget(v *codenode.Accessor) *codenode.Accessor {
	if v.Step() == codenode.StepCast {
		return v.Base()
	}
	return v
}

// skipsFormat reports a member of a class no format may write. Shared with the noop predicate.
func skipsFormat(rt, member *reflection.RunType) bool {
	return rt.Kind == reflection.KindClass && hasNoSetter(member)
}

// emitIterableFormat refills the same Map or Set from a snapshot: a key may change, and a Map visits what it gains mid-loop.
func emitIterableFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	entry := ctx.element("e", nil)
	setIterableItemType(isMap, iterableTypeArgs(innerTypes, ctx), entry, ctx)
	var parts []RTCode
	for i, inner := range innerTypes {
		if inner == nil {
			continue
		}
		accessor := entry
		if isMap {
			accessor = entry.At(i)
		}
		ctx.SetChildAccessor(accessor)
		part := ctx.CompileChild(inner, CodeS)
		ctx.SetChildAccessor(nil)
		if !part.IsEmpty() {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return RTCode{Type: CodeS}
	}
	snapshot := ctx.element("s", v)
	// Every item is transformed before the clear: a throw leaves the collection whole for validation to report.
	if isMap {
		// A Map entry writes into its own pair.
		return statements("const ", snapshot, "=Array.from(", v, ");for(const ", entry, " of ", snapshot, "){",
			joinStatementCodes(parts...).Node, "}", v, ".clear();for(const ", entry, " of ", snapshot, "){",
			v, ".set(", entry.At(0), ",", entry.At(1), ")}")
	}
	// A Set item rebinds its loop local.
	slot := ctx.key("i", snapshot)
	return statements("const ", snapshot, "=Array.from(", v, ");let ", slot, "=0;for(let ", entry, " of ", snapshot, "){",
		joinStatementCodes(append(parts, statements(snapshot, "[", slot, "++]=", entry))...).Node, "}", v,
		".clear();for(const ", entry, " of ", snapshot, "){", v, ".add(", entry, ")}")
}

// emitPropertyFormat sets the property accessor, recurses, and guards an optional property on undefined.
func emitPropertyFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil || isCallableValue(resolved, ctx) {
		return RTCode{Type: CodeS}
	}
	accessor := v.Member(rt.Name, rt.IsSafeName)
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if rt.Optional {
		return ifCode(propertyPresenceTest(rt, v, accessor), "{", childRT, "}")
	}
	return childRT
}

func emitArrayFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	index := ctx.counter("i")
	ctx.SetChildAccessor(ctx.nonNull(v.Index(index)))
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return countLoop(index, lengthOf(v), childRT)
}

func emitTupleFormat(rt *reflection.RunType, ctx *EmitContext) RTCode {
	members := make([]RTCode, 0, len(rt.Children))
	for _, child := range rt.Children {
		members = append(members, ctx.CompileChild(child, CodeS))
	}
	return joinStatementCodes(members...)
}

func emitTupleMemberFormat(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Type: CodeS}
	}
	if isRestTupleMember(rt) {
		index := ctx.counterFrom("i", positionOf(rt))
		ctx.SetChildAccessor(ctx.nonNull(v.Index(index)))
		childRT := ctx.CompileChild(rt.Child, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.IsEmpty() {
			return RTCode{Type: CodeS}
		}
		return countLoop(index, parentTuple(ctx).RestEnd(v), childRT)
	}
	accessor := parentTuple(ctx).Read(rt, v)
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if rt.Optional {
		return statements("if(", accessor, "!==undefined){", childRT.Node, "}")
	}
	return childRT
}

// EmitDependencyCall mirrors PrepareForJsonEmitter: the inner factory rebinds its own `v`, so the return is captured.
func (FormatTransformEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	v := ctx.Accessor()
	return codenode.Code(writeTarget(v), "=", ctx.emitDepCall(childID, v))
}

// Finalize's isNoop makes the renderer emit the short-form noop init line, whose JS-side identity fn is `(v) => v`.
func (FormatTransformEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}
