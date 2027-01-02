package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// PrepareForJsonEmitter implements the `prepareForJson` rt function: it transforms a runtime value
// in place into a JSON-serializable form (a BigInt becomes a decimal string, …); the downstream
// JSON.stringify handles Dates via their built-in toJSON() contract.
// Paired with RestoreFromJsonEmitter — the round-trip
// `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))` must deep-equal v.
type PrepareForJsonEmitter struct{}

func (PrepareForJsonEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

func (PrepareForJsonEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (PrepareForJsonEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType — external children whose prepare entry is the identity compose as empty code (no dep
// call, no import). See noop_types.go for the soundness contract.
func (PrepareForJsonEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForPrepareJson(rt, ctx)
}

// ReturnName is `v`: prepareForJson mutates or rebinds the input value, then returns it.
func (PrepareForJsonEmitter) ReturnName() string {
	return "v"
}

// EmitVisitor returns a converting atomic as `v = <expr>`, so v is mutated before the trailing `return v`.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (PrepareForJsonEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// Finalize collapses these empty bodies to `return v` + the noop flag.
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		return neverItem(ctx)

	case reflection.KindBigInt:
		// Reassign so the mutated value is what gets returned.
		return expr(v, "=", v, ".toString()")

	case reflection.KindSymbol:
		// Unsupported: symbol identity does not survive JSON (Symbol("x") !== Symbol("x")), so a description is lossy.
		return RTCode{Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported: a RegExp is a pattern the receiver would run, not data; DataOnly strips it like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// The root parameter is never read again, so the root returns the `null` itself.
		if ctx.IsRoot() {
			return RTCode{Node: textNode("null"), Type: CodeE}
		}
		return expr(v, "=null")

	case reflection.KindClass:
		// Date has its own toJSON(); Map / Set become an Array, which JSON.stringify can write.
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Like Date: no-op — JSON.stringify invokes the type's toJSON().
			return RTCode{Type: CodeS}
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return RTCode{Type: CodeS}
		case reflection.SubKindUrl:
			return RTCode{Type: CodeS}
		case reflection.SubKindNone:
			if handlerOwnsWire(rt, ctx) {
				return statements(v, "=", classSerializeExpr(rt, v))
			}
			structural := emitObjectJsonPrepare(rt, ctx, v)
			return wrapPrepareWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterablePrepareForJson(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindPromise:
		// Unsupported: the value is not available synchronously, so there is nothing to write.
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectJsonPrepare(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		return emitPropertyPrepareForJson(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturePrepareForJson(rt, ctx, v)

	case reflection.KindTuple:
		return emitTuplePrepareForJson(rt, ctx, v)

	case reflection.KindTupleMember:
		return emitTupleMemberPrepareForJson(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// Only a root, union-member or tuple-slot function gets here: the parent emit drops object / property ones.
		return RTCode{Type: CodeNS}

	case reflection.KindUnion:
		// Object members merge so encode skips the per-member validate walk (union_flat.go).
		// All members pair as `[index, value]` when two decode one JSON kind differently.
		return emitUnionPrepareForJsonFlat(rt, ctx, v)

	case reflection.KindIntersection:
		// Defensive noop — intersections are pre-resolved by the checker (see jsonWireSupports).
		return RTCode{Type: CodeS}

	case reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindLiteral:
		// A literal defers to its underlying kind's transform; primitive literals are noops.
		return emitLiteralPrepareForJson(rt, v)

	case reflection.KindArray:
		if rt.Child == nil {
			return RTCode{Type: CodeS}
		}
		return emitElementLoop(rt.Child, ctx, v, 0, lengthOf(v))

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindInfer, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func (PrepareForJsonEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitLiteralPrepareForJson encodes bigint and symbol literals; a primitive literal is a noop.
func emitLiteralPrepareForJson(rt *reflection.RunType, v *codenode.Accessor) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return expr(v, "=", v, ".toString()")
	case litSymbol:
		// A rebuilt Symbol() is never the symbol the literal type names, so it is unsupported like the bare kind.
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}

// emitObjectJsonPrepare is the object walk on a copy when the object has an accessor.
func emitObjectJsonPrepare(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	children := emitObjectJsonChildren(rt, ctx, false)
	members := hiddenAccessors(rt, ctx)
	if children.Type == CodeNS || len(members) == 0 {
		return children
	}
	return joinStatementCodes(RTCode{Node: emitAccessorCopy(members, v), Type: CodeS}, children)
}

// emitObjectJsonChildren is shared by prepare and restore; per-property differences live in child emits.
func emitObjectJsonChildren(rt *reflection.RunType, ctx *EmitContext, restore bool) RTCode {
	// A callable interface is DataOnly never: like a bare function, alwaysThrow at root and dropped at a property.
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	var parts []RTCode
	var indexSigs []*reflection.RunType
	children := objectMembers(rt)
	for i, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		switch member.Role {
		case roleSkip:
			if member.Member == nil {
				continue
			}
		case roleIndex:
			indexSigs = append(indexSigs, member.Member)
			continue
		case roleStatic, roleMethod:
			reportMemberDrop(member, ctx)
			continue
		}
		// A stripped prop still compiles: the property emit reports it and deletes a value JSON.stringify would leak.
		childRT := ctx.CompileChild(children[i], CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, childRT)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesJsonMutate(rt, indexSigs, ctx, ctx.Accessor(), restore)
		if idxRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, idxRT)
	}
	return joinStatementCodes(parts...)
}

// indexSigValueID returns the structural id of an index signature's VALUE type, the key the object
// walk dedups split index signatures by.
func indexSigValueID(rt *reflection.RunType, ctx *EmitContext) string {
	if rt.Child == nil {
		return ""
	}
	value := ctx.ResolveRef(rt.Child)
	if value == nil {
		return ""
	}
	return value.ID
}

// jsonStringifyLeaks: `JSON.stringify` omits functions and symbols but writes other dropped values as `{}` or `[null]`.
// Mutate stringifies the live object, so it must `delete` those to match the clone / direct data-only projection.
func jsonStringifyLeaks(resolved *reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) bool {
	if resolved == nil {
		return false
	}
	if resolved.Kind == reflection.KindUnion {
		// A stripped union is all non-data: one leaking member is enough to need the delete.
		for _, member := range resolved.Children {
			if jsonStringifyLeaks(resolve(member), resolve) {
				return true
			}
		}
		return false
	}
	switch reflection.NonDataOf(resolved, resolve) {
	case reflection.NonDataFunction, reflection.NonDataSymbol, reflection.NonDataNever:
		return false
	}
	return true
}

// indexSignatureLeaks reports a skipped index signature whose values `JSON.stringify` would still write, so the
// mutate encoder must `delete` its keys.
func indexSignatureLeaks(signature *reflection.RunType, ctx *EmitContext) bool {
	if signature.Child == nil || isSymbolKeyedIndexSig(signature, ctx) || !wireIndexSkipped(signature, ctx) {
		return false
	}
	return jsonStringifyLeaks(ctx.ResolveRef(signature.Child), ctx.ResolveRef)
}

func emitPropertyPrepareForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Type: CodeS}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// JSON.stringify would still write this dropped value; a symbol key or an unsafe name never reaches the output.
		if !isStrippedPropertyName(rt.Name) && isStrippedUnionMember(resolved, ctx) && jsonStringifyLeaks(resolved, ctx.ResolveRef) {
			return statements("delete ", v.Member(rt.Name, rt.IsSafeName))
		}
		return RTCode{Type: CodeS}
	}
	accessor := v.Member(rt.Name, rt.IsSafeName)
	// A property only holding `undefined` has no key on the wire (roleAbsent).
	if wireShapeOf(resolved, ctx) == wireAbsent {
		return statements("delete ", accessor)
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	if rt.Optional {
		return ifCode(propertyPresenceTest(rt, v, accessor), "{", childRT, "}")
	}
	return childRT
}

func emitIndexSignaturePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitIndexSignaturesJsonMutate(nil, []*reflection.RunType{rt}, ctx, v, false)
}

// emitIndexSignaturesJsonMutate keeps the loop on restore even for noop values so prototype-named keys are refused.
func emitIndexSignaturesJsonMutate(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v *codenode.Accessor, restore bool) RTCode {
	var live []*reflection.RunType
	deleted := map[*reflection.RunType]bool{}
	for _, sig := range withoutIdleKeyFormats(sigs, ctx, nil) {
		if sig == nil || sig.Child == nil {
			continue
		}
		if wireIndexSkipped(sig, ctx) {
			reportIndexDrop(sig, ctx)
			if !restore && indexSignatureLeaks(sig, ctx) {
				deleted[sig] = true
				live = append(live, sig)
			}
			continue
		}
		value := ctx.ResolveRef(sig.Child)
		if value == nil {
			continue
		}
		// A value only ever `undefined` has no key on the wire.
		if !restore && wireShapeOf(value, ctx) == wireAbsent {
			deleted[sig] = true
		}
		live = append(live, sig)
	}
	ordered := orderIndexSignatures(live, ctx)
	if len(ordered) == 0 {
		return RTCode{Type: CodeS}
	}
	type mutateArm struct {
		sig  *reflection.RunType
		code RTCode
	}
	key := ctx.key("k", v)
	arms := make([]mutateArm, 0, len(ordered))
	anyWork := false
	for _, sig := range ordered {
		if deleted[sig] {
			anyWork = true
			arms = append(arms, mutateArm{sig: sig, code: statements("delete ", v.Index(key), ";")})
			continue
		}
		ctx.SetChildAccessor(v.Index(key))
		childRT := ctx.CompileChild(sig.Child, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			anyWork = true
		}
		arms = append(arms, mutateArm{sig: sig, code: childRT})
	}
	if !restore && !anyWork {
		return RTCode{Type: CodeS}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	body.add("for(const ", key, " in ", v, "){")
	if restore {
		body.node(unsafeKeyThrow(key))
	}
	body.node(siblingNamedSkipCode(ordered[0], ctx, key))
	if len(arms) == 1 && indexSignatureTier(arms[0].sig, ctx) == tierCatchAll {
		body.code(arms[0].code)
	} else if anyWork {
		for i, arm := range arms {
			guard := indexSignatureKeyGuard(arm.sig, ctx, key)
			if guard != nil {
				if i > 0 {
					body.text("else ")
				}
				body.ifNode(guard)
				body.text("{")
				body.code(arm.code)
				body.text("}")
				continue
			}
			if !arm.code.IsEmpty() {
				if i == 0 {
					body.code(arm.code)
				} else {
					body.text("else{")
					body.code(arm.code)
					body.text("}")
				}
			}
			break
		}
	}
	body.text("}")
	if restore {
		// Nothing has checked the value yet, and a text has a key per character.
		return whenShaped(typeofCheck(v, "object"), body.done(CodeS))
	}
	return body.done(CodeS)
}

// emitTuplePrepareForJson folds the rest first in the fixedTuples wire, so every member sits at its JSON position.
// Not idempotent then: a second run nests the rest again.
func emitTuplePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{Type: CodeS}
	}
	var parts []RTCode
	if tuple := wireTupleOf(rt, ctx); tuple.Fixed && tuple.RestIndex >= 0 {
		parts = append(parts, foldTupleRest(v, tuple.RestIndex))
	}
	for _, child := range rt.Children {
		childRT := ctx.CompileChild(child, CodeS)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		parts = append(parts, childRT)
	}
	return joinStatementCodes(parts...)
}

// foldTupleRest: a trailing rest past a short value leaves holes, which the optional members' marker fill closes.
func foldTupleRest(v *codenode.Accessor, restIndex int) RTCode {
	return statements(v.At(restIndex), "=", v, ".splice("+strconv.Itoa(restIndex)+")")
}

// emitTupleMemberPrepareForJson writes a missing optional inside the value as null, keeping the length. fixedTuples
// grows the array past the end with the absent marker, and a rest walks foldTupleRest's array.
func emitTupleMemberPrepareForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	if resolved := ctx.ResolveRef(rt.Child); resolved == nil {
		return RTCode{Type: CodeS}
	}
	// A function-typed slot compiles to CodeNS: slots are positional, so dropping one silently would be lossy.
	tuple := parentTuple(ctx)
	accessor := tuple.Read(rt, v)
	slot := wireTupleSlotOf(rt, ctx.FixedTuples(), ctx)
	placeholder := ctx.InRootTuple() && slot.BatchNull
	if slot.Role == slotRest {
		if slot.Short {
			return emitElementLoopSkipping(rt.Child, ctx, v, positionOf(rt), tuple.RestEnd(v), placeholder)
		}
		return emitElementLoopSkipping(rt.Child, ctx, accessor, 0, lengthOf(accessor), placeholder)
	}
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if placeholder && !childRT.IsEmpty() {
		childRT = RTCode{Node: codenode.Code("if(", accessor, "!==null){", childRT.Node, "}"), Type: childRT.Type}
	}
	if slot.Role == slotOptional {
		var optional codeBuilder
		optional.add("if(", accessor, "===undefined){")
		if !slot.Reshaped {
			optional.add("if(", v, ".length>", tuple.Index(rt, v), ")")
		}
		optional.add(accessor, "="+slot.Absent+"}")
		if !childRT.IsEmpty() {
			optional.add("else{", childRT.Node, "}")
		}
		return optional.done(CodeS)
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return childRT
}

// unionMemberValidateCheck falls back to `?? true` for noop kinds (any / unknown), which have no validate factory.
// looseCheckGate is ANDed on, or an all-optional member would match ANY object (`{c: 1n}` as `{d?: string}`).
func unionMemberValidateCheck(member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	// A leaf member inlines the very check its `val_<member>` entry holds: no getRT lookup, no cross-family SoftDep edge,
	// and the entry can be elided. Leaf kinds are never object-like, so looseCheckGate never applies to them.
	if inlined := tryInlineLeafValidateCheck(member, ctx, v); inlined != nil {
		return codenode.Group(inlined)
	}
	lookup := ctx.registerRTLookup(operations.PlainHash("validate") + "_" + member.ID)
	gate := looseCheckGate(member, ctx, v)
	if gate == nil {
		return codenode.Group(lookup, "?.fn(", v, ")??true")
	}
	return codenode.Group(codenode.Group(lookup, "?.fn(", v, ")??true"), "&&", gate)
}

// tryInlineLeafValidateCheck returns nil to send the caller to the cache path.
// A throwaway context is safe ONLY because gated leaves read just `ctx.Accessor()`, never the walker.
func tryInlineLeafValidateCheck(member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if !isInlinableLeafValidateKind(member) {
		return nil
	}
	sub := &EmitContext{accessor: v, walker: ctx.walker}
	rt := ValidateEmitter{}.EmitVisitor(member, sub, CodeE)
	// Empty / CodeNS is unsupported and a constant discriminates nothing: both go to the cache path's `?? true` noop.
	switch rt.Node.Value() {
	case codenode.ValueEmpty, codenode.ValueTrue, codenode.ValueFalse:
		return nil
	}
	if rt.Type != CodeE {
		return nil
	}
	return rt.Node
}

// isInlinableLeafValidateKind reports whether member's validate is a single-expression LEAF for tryInlineLeafValidateCheck.
// Excluded: a user's own check, format, contains, patternProperties or propertyNames checks and template literals (they hoist a line),
// compound kinds and Map / Set (they recurse), NonSerializable (CodeNS), and any / unknown / never / symbol
// (a constant or diagnostic arm, no discriminating value).
//
//mion:every-kind TestIsInlinableLeafValidateKind_EveryKindHasARow
func isInlinableLeafValidateKind(member *reflection.RunType) bool {
	if member == nil || member.FormatAnnotation != nil || member.Overrides["validate"] != "" ||
		len(member.Contains) > 0 || len(member.PatternProps) > 0 || len(member.PropNames) > 0 {
		return false
	}
	switch member.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined,
		reflection.KindVoid, reflection.KindRegexp, reflection.KindObject,
		reflection.KindLiteral, reflection.KindEnum, reflection.KindPromise,
		reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		return true
	case reflection.KindClass:
		// Date, URL and the Temporal builtins emit a bare `instanceof` with no CompileChild; Map / Set
		// and a plain user class recurse through CompileChild, NonSerializable emits CodeNS.
		return member.SubKind == reflection.SubKindDate || member.SubKind == reflection.SubKindUrl ||
			reflection.IsTemporalSubKind(member.SubKind)
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindSymbol,
		reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindInfer, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

// looseCheckGate is TS's weak-type rule for an all-optional shape: a declared prop is present OR the value is `{}`.
func looseCheckGate(member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if member.Kind != reflection.KindObjectLiteral && member.Kind != reflection.KindClass {
		return nil
	}
	var propNames []string
	for _, childRef := range member.Children {
		child := ctx.ResolveRef(childRef)
		if child == nil {
			continue
		}
		// Index signatures absorb arbitrary keys — TS requires no specific prop to be present.
		if child.Kind == reflection.KindIndexSignature {
			return nil
		}
		if child.Kind != reflection.KindProperty && child.Kind != reflection.KindPropertySignature {
			continue
		}
		// One required prop means the bare validate already enforces presence.
		if !child.Optional {
			return nil
		}
		propNames = append(propNames, child.Name)
	}
	if len(propNames) == 0 {
		return nil
	}
	gate := codenode.List{Separator: "||"}
	for _, name := range propNames {
		gate.Add(codenode.Group(namedPropertyInTest(name, v)))
	}
	gate.Add("Object.keys(", v, ").length===0")
	return codenode.Group(gate.Done())
}

// emitNativeIterablePrepareForJson: a Set's loop binding is the element, a Map's the [key, value] tuple.
func emitNativeIterablePrepareForJson(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)

	entry := ctx.element("e", nil)
	var childCodes []RTCode
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := entry
		if isMap {
			accessor = entry.At(i)
		}
		ctx.SetChildAccessor(accessor)
		childRT := ctx.CompileChild(innerType, CodeS)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !childRT.IsEmpty() {
			childCodes = append(childCodes, childRT)
		}
	}

	if len(childCodes) == 0 {
		return statements(v, "=Array.from(", v, ")")
	}

	resVar := ctx.NextLocalVar("ml")
	return statements("const "+resVar, codenode.Annotation(ctx.walker.ts().only(typeAnyList), false), "=[];for(let ", entry, " of ", v, "){",
		fullStopCode(joinStatementCodes(childCodes...)).Node, resVar+".push(", entry, ")}", v, "="+resVar)
}

// EmitDependencyCall assigns the return to the accessor: the child rebinds its own local, which the caller never sees.
// A nested compound mutates in place, so the assignment is a no-op there, but ONE shape lets the array emit treat
// dep-call children like inline atomic ones.
func (PrepareForJsonEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepAssign(childID)
}

// Finalize still emits a noop factory (~30 bytes): a parent's `<childHash>.fn(v[i])` must hit a real fn.
// isNoop reaches consumers on the RTCompiledFn entry, so they short-circuit dispatch on a noop value.
func (PrepareForJsonEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

// undefinedAssign returns a bare `undefined` at the root: assigning there would leave a write-only parameter.
func undefinedAssign(accessor *codenode.Accessor, ctx *EmitContext) RTCode {
	if ctx.IsRoot() {
		return textExpr("undefined")
	}
	return expr(accessor, "=undefined")
}
