package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// PrepareForJsonCloneEmitter is the non-mutating sibling of PrepareForJsonEmitter: it returns a NEW
// value holding only the declared keys and the transformed leaves, never touching the input.
// It pairs with RestoreFromJsonEmitter because the wire shape it writes is byte-for-byte the one
// `prepareForJson + JSON.stringify` writes, flat-union envelopes included.
// Cost model: one allocation per nested object / array node, with noop leaves (string, number, …)
// shared by reference, then native JSON.stringify does the serialising.
// No key-count gate: on V8, `Object.keys(v).length === N` costs more than the rebuild, and a count
// misses a class accessor.
type PrepareForJsonCloneEmitter struct{}

func (PrepareForJsonCloneEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports is the mutating sibling's set: the wire format is identical, so the two stay in lockstep.
func (PrepareForJsonCloneEmitter) Supports(rt *reflection.RunType) bool {
	return jsonWireSupports(rt)
}

func (PrepareForJsonCloneEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType — external children whose safe-clone entry is the identity compose as empty code, and
// the parent then uses the input accessor directly. See noop_types.go for the soundness contract.
func (PrepareForJsonCloneEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForPrepareJsonSafe(rt, ctx)
}

// ReturnName is `v` for the walker's tail-wrap, but most clone emits return CodeE or CodeRB and
// never use it; a noop body takes Finalize's `return v` path instead.
func (PrepareForJsonCloneEmitter) ReturnName() string {
	return "v"
}

// EmitDependencyCall is a bare expression, never `v = <call>`: a clone emit MUST NEVER mutate the input.
func (PrepareForJsonCloneEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.Accessor())
}

// Finalize mirrors PrepareForJsonEmitter's: isNoop lets the JS-side noop fastpath short-circuit dispatch.
func (PrepareForJsonCloneEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

// EmitVisitor returns a CodeE clone of v, a self-returning CodeRB when it needs locals, or empty CodeS for a noop.
// An empty child Code means the parent uses the input accessor (`v.<name>`, `v[i]`, `_e`) as the clone.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (PrepareForJsonCloneEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		return RTCode{Type: CodeS}

	case reflection.KindNever:
		return neverItem(ctx)

	case reflection.KindPromise, reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindBigInt:
		return expr(ctx.methodOwner(v, typeBigint), ".toString()")

	case reflection.KindSymbol:
		// Symbol identity does not round-trip.
		return RTCode{Type: CodeNS}

	case reflection.KindRegexp:
		// A RegExp is a pattern the receiver would run, not data; DataOnly strips it like a function.
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// JSON writes `undefined` as `null` in a slot, so the encoder writes that `null` itself.
		return textExpr("null")

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Temporal's toJSON() is the analogue of Date's toISOString().
			return expr(v, ".toJSON()")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return expr(ctx.methodOwner(v, typeDate), ".toISOString()")
		case reflection.SubKindUrl:
			return expr(v, ".href")
		case reflection.SubKindNone:
			if handlerOwnsWire(rt, ctx) {
				return classHandlerEncode(rt, v)
			}
			structural := objectPrepareForJsonCloneCode(rt, ctx, v)
			return classSafeCloneCode(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitIterableEncode(rt, ctx, v, wireKeyed)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return objectPrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindIndexSignature:
		return indexSignaturePrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindTuple:
		return tuplePrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionPrepareForJsonClone(rt, ctx, v)

	case reflection.KindIntersection, reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindLiteral:
		return literalPrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindArray:
		return arrayPrepareForJsonCloneCode(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		// Only a property reached at root lands here: its parent object consumes it inline.
		return RTCode{Type: CodeS}

	case reflection.KindTupleMember:
		// Consumed inline by its parent tuple.
		return RTCode{Type: CodeS}
	}
	panic("unreachable")
}

func (PrepareForJsonCloneEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// literalPrepareForJsonCloneCode encodes bigint and symbol literals; a primitive literal is a noop.
func literalPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		return asWireCode(rt, expr(ctx.methodOwner(v, typeBigint), ".toString()"), ctx)
	case litSymbol:
		// Mirrors emitLiteralPrepareForJson's symbol arm.
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}

// safeChildCode is an expression cloning `accessor`, the accessor itself for a noop child.
func safeChildCode(childRef *reflection.RunType, accessor *codenode.Accessor, ctx *EmitContext) (RTCode, bool) {
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(childRef, CodeE)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}, false
	}
	if childRT.IsEmpty() {
		return identityExpr(accessor), true
	}
	// Defensive: CompileChild already hoists CodeRB / CodeS for a CodeE slot.
	if childRT.Type == CodeS || childRT.Type == CodeRB {
		return ctx.walker.hoistOver(childRT, accessor), true
	}
	return childRT, true
}

// safeMemberCode clones a member its parent reads behind a presence check when guarded.
func safeMemberCode(childRef *reflection.RunType, accessor *codenode.Accessor, guarded bool, ctx *EmitContext) (RTCode, bool) {
	compile := func(read *codenode.Accessor) (RTCode, bool) { return safeChildCode(childRef, read, ctx) }
	if !guarded || ctx.walker == nil {
		return compile(accessor)
	}
	return presentCode(childRef, accessor, compile, ctx)
}

// presentCode compiles a value read behind a presence check TS loses in a hoisted ctx fn and past a cast.
// scriptc throws on `!` past a `null`: a nullable value is read bare, as its own guards narrow it, or copied by a cast.
func presentCode(childRef *reflection.RunType, accessor *codenode.Accessor, compile func(*codenode.Accessor) (RTCode, bool), ctx *EmitContext) (RTCode, bool) {
	if accessor.ReadsThroughCast() {
		return assertedCode(childRef, accessor, compile, ctx)
	}
	read := accessor
	if child := ctx.ResolveRef(childRef); child == nil || !acceptsNull(child, ctx) {
		read = ctx.nonNull(accessor)
	}
	code, ok := compile(read)
	if ok && isIdentityOf(ctx, code, read) {
		return identityExpr(accessor), true
	}
	return code, ok
}

// assertedCode compiles a value TS never narrows: read with `!`, but copied by a cast when it may be `null`.
func assertedCode(childRef *reflection.RunType, accessor *codenode.Accessor, compile func(*codenode.Accessor) (RTCode, bool), ctx *EmitContext) (RTCode, bool) {
	read := ctx.nonNull(accessor)
	code, ok := compile(read)
	if child := ctx.ResolveRef(childRef); ok && child != nil && acceptsNull(child, ctx) && isIdentityOf(ctx, code, read) {
		return identityExpr(accessor.As(ctx.valueType(child), 0)), true
	}
	return code, ok
}

// safeIndexValueCode clones the value under a key the for-in walk yielded.
func safeIndexValueCode(sig *reflection.RunType, v, key *codenode.Accessor, ctx *EmitContext) (RTCode, bool) {
	compile := func(read *codenode.Accessor) (RTCode, bool) { return safeChildCode(sig.Child, read, ctx) }
	return assertedCode(sig.Child, v.Index(indexKey(sig, ctx, key)), compile, ctx)
}

// safePropEmit is one declared property's clone plus what its parent object needs to write it.
type safePropEmit struct {
	name       string
	isSafeName bool
	optional   bool
	accessor   *codenode.Accessor // input accessor `v.<name>` for the undefined check
	code       RTCode             // clone expression evaluated against `accessor`
	// ownGuard runs before the read: reading a native error's `stack` formats the whole trace, only to drop it.
	ownGuard *codenode.Node
	// presenceGuard writes a merged-union prop only for a surviving candidate's value; a stripped member's omits the key (G4).
	presenceGuard *codenode.Node
	// dropUndefined: a required prop written in the literal, its key dropped when undefined, so later keys keep their place.
	dropUndefined bool
	// keptWhen keeps the key of an undefined dropUndefined prop.
	keptWhen *codenode.Node
}

func (builder *codeBuilder) ifPresent(prop safePropEmit) {
	builder.text("if(")
	if prop.ownGuard != nil {
		builder.add(prop.ownGuard, "&&")
	}
	builder.add(prop.accessor, "!==undefined")
	if prop.presenceGuard != nil {
		builder.add("&&", codenode.Group(prop.presenceGuard))
	}
	builder.text(")")
}

// objectPrepareForJsonCloneCode returns a new object of the declared keys only, with transformed leaves.
func objectPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	// A callable interface is DataOnly never: like a bare function, alwaysThrow at root and dropped at a property.
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	var props []safePropEmit
	var indexSigs []*reflection.RunType
	for _, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		resolved := member.Member
		switch member.Role {
		case roleIndex:
			indexSigs = append(indexSigs, resolved)
			continue
		case roleProp:
		default:
			reportMemberDrop(member, ctx)
			continue
		}
		accessor := v.Member(resolved.Name, resolved.IsSafeName)
		code, ok := safeMemberCode(resolved.Child, accessor, resolved.Optional, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		prop := safePropEmit{
			name:       resolved.Name,
			isSafeName: resolved.IsSafeName,
			optional:   resolved.Optional,
			accessor:   accessor,
			code:       code,
			// An any or unknown value may be undefined, whose key JSON drops: the clone drops it too, in place.
			dropUndefined: !resolved.Optional && holdsAnyValue(resolved.Child, ctx),
		}
		// A guarded (lib-global-inherited / `@nonEnumerable`) member is projected Optional, so it takes the guarded write:
		// held non-enumerably, it omits its key as native `JSON.stringify` does.
		if member.EnumGuard {
			prop.ownGuard = propertyIsEnumerableGuard(v, resolved.Name)
		}
		props = append(props, prop)
	}

	// Skip ALL declared keys, not only kept props: a DROPPED one (`p0: ArrayBuffer`) must not be copied back in (G6).
	if len(indexSigs) > 0 {
		return buildSafeIndexSignatureObject(rt, v, props, collectSiblingNamedKeys(rt, ctx), indexSigs, ctx)
	}

	if len(props) == 0 {
		return RTCode{Node: textNode("return{}"), Type: CodeRB}
	}

	return buildSafeObjectCloneCode(rt, props, ctx)
}

// cloneType is the type a clone's accumulator is built as, nil for an untyped one.
func cloneType(rt *reflection.RunType, ctx *EmitContext) *codenode.TSType {
	if rt == nil || rt.ID == "" || ctx.walker == nil {
		return nil
	}
	switch ctx.walker.options.typedBody {
	case typedBodyWire:
		return ctx.wireType(rt)
	case typedBodyValue:
		// Optional/non-enumerable readonly props fail TS2540 on `_r.k=...`; W_<id> drops readonly so pjs keeps its annotation.
		if !hasOptionalReadonlyProp(rt, ctx) {
			return writableRecordType(ctx.valueType(rt), rt, ctx)
		}
	case typedBodyNone, typedBodyInPlace:
	}
	return nil
}

// TypeScript would type a bare `{}` with no keys to fill.
func emptyCopy(ctx *EmitContext) *codenode.Node {
	return codenode.Code(codenode.Annotation(ctx.AnyType(), false), "={}")
}

// A loose copy is `any`: its type has no signature to write keys into (see looseIndexSig).
func indexedCopyStart(rt *reflection.RunType, props []safePropEmit, ctx *EmitContext) *codenode.Node {
	literal := requiredPropLiteral(props)
	if looseIndexSig(ctx.Profile(), rt, ctx.ResolveRef) {
		return codenode.Code(codenode.Annotation(ctx.AnyType(), false), "=", literal)
	}
	return copyStart(literal, rt, props, ctx)
}

// copyStart is `:T={…}`.
func copyStart(literal *codenode.Node, rt *reflection.RunType, props []safePropEmit, ctx *EmitContext) *codenode.Node {
	of := cloneType(rt, ctx)
	if of == nil {
		of = ctx.AnyType()
	} else {
		if losesRequiredKey(props) {
			// scriptc refuses to delete a key its type requires (SC1090).
			of = codenode.GenericType("Partial", of)
		}
		literal = inheritedCast(literal, of, rt, ctx)
	}
	return codenode.Code(codenode.Annotation(of, false), "=", literal)
}

// The wire type declares such a key optional already, so only a copy that keeps the key for a present `undefined` counts.
func losesRequiredKey(props []safePropEmit) bool {
	return slices.ContainsFunc(props, func(prop safePropEmit) bool { return prop.keptWhen != nil })
}

// wholeCopy casts a copy declared Partial back to its type, where its reader is typed.
func wholeCopy(result *codenode.Accessor, rt *reflection.RunType, props []safePropEmit, ctx *EmitContext) *codenode.Accessor {
	if !losesRequiredKey(props) || ctx.IsRoot() && ctx.walker.useLooseInner() {
		return result
	}
	if of := cloneType(rt, ctx); of != nil {
		return result.As(of, 0)
	}
	return result
}

// inheritedCast casts the literal where it can not be `of`. Its local still names the type: scriptc refuses a later
// write to a member the literal does not have (SC1090).
func inheritedCast(literal *codenode.Node, of *codenode.TSType, rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if of == nil || !hasOptionalInheritedProp(rt, ctx) {
		return literal
	}
	return codenode.Cast(literal, of, codenode.ThroughUnknown)
}

// An optional prop named like an Object.prototype member clashes with the member `{}` inherits.
func hasOptionalInheritedProp(rt *reflection.RunType, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved != nil && isInheritedPropertyName(resolved.Name) && (resolved.Optional || resolved.NonEnumerable) {
			return true
		}
	}
	return false
}

func hasOptionalReadonlyProp(rt *reflection.RunType, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		resolved := ctx.ResolveRef(child)
		if resolved != nil && (resolved.Kind == reflection.KindProperty || resolved.Kind == reflection.KindPropertySignature) && resolved.Readonly && (resolved.Optional || resolved.NonEnumerable) {
			return true
		}
	}
	return false
}

// buildSafeIndexSignatureObject copies a key matching no signature untouched, since validation refuses it.
func buildSafeIndexSignatureObject(rt *reflection.RunType, v *codenode.Accessor, props []safePropEmit, skipNames []string, indexSigs []*reflection.RunType, ctx *EmitContext) RTCode {
	liveSigs := make([]*reflection.RunType, 0, len(indexSigs))
	for _, sig := range indexSigs {
		if wireIndexSkipped(sig, ctx) {
			reportIndexDrop(sig, ctx)
			continue
		}
		if ctx.ResolveRef(sig.Child) == nil {
			continue
		}
		liveSigs = append(liveSigs, sig)
	}
	result := codenode.Element("_r", nil)
	ordered := orderIndexSignatures(withoutIdleKeyFormats(liveSigs, ctx, isNoopForPrepareJsonSafe), ctx)
	isAbsent := func(sig *reflection.RunType) bool { return wireShapeOf(ctx.ResolveRef(sig.Child), ctx) == wireAbsent }
	arms := make([]indexArm, 0, len(ordered))
	key := ctx.key("k", v)
	raw := rawKeyCopy(result, v, key, ctx)
	if len(ordered) > 0 && indexSignatureTier(ordered[len(ordered)-1], ctx) == tierCatchAll {
		raw = nil
	}
	if raw == nil {
		ordered = withoutIdleTail(ordered, isAbsent)
	}
	for _, sig := range ordered {
		keyGuard := indexSignatureKeyGuard(sig, ctx, key)
		if isAbsent(sig) {
			arms = append(arms, indexArm{keyGuard: keyGuard, absent: true})
			continue
		}
		value, ok := safeIndexValueCode(sig, v, key, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, indexArm{keyGuard: keyGuard, key: indexKey(sig, ctx, key), value: value})
	}
	var builder codeBuilder
	builder.add("const ", result, indexedCopyStart(rt, props, ctx), ";")
	if len(arms) > 0 {
		builder.node(indexWalkOpen(v, key, skipNames))
		builder.add(indexArmsCode(result, arms, raw), "}")
	}
	writePropAssignmentsCode(&builder, result, props, true)
	builder.add("return ", result)
	return builder.done(CodeRB)
}

// indexArm's keyGuard is nil for a catch-all string signature; an absent arm's keys have no key on the wire.
type indexArm struct {
	keyGuard *codenode.Node
	key      *codenode.Accessor
	value    RTCode
	absent   bool
}

// indexWalkOpen skips declared keys: their props are assigned after the walk, and a DROPPED one must stay out (G6).
func indexWalkOpen(v, key *codenode.Accessor, skipNames []string) *codenode.Node {
	var names []string
	for _, name := range skipNames {
		// for...in never yields a symbol key, so tsgo's spelling of one is never compared.
		if !reflection.IsSymbolKeyedName(name) {
			names = append(names, name)
		}
	}
	return codenode.Code("for(const ", key, " in ", v, "){", unsafeKeySkip(key), declaredNameSkipCode(names, key))
}

// indexArmsCode ends at the first catch-all arm, or at unmatched for a key no arm takes.
func indexArmsCode(result *codenode.Accessor, arms []indexArm, unmatched *codenode.Node) *codenode.Node {
	if i := slices.IndexFunc(arms, func(arm indexArm) bool { return arm.keyGuard == nil }); i >= 0 {
		arms, unmatched = arms[:i], arms[i].assigned(result)
	}
	var code codeBuilder
	for i, arm := range arms {
		code.node(guardedArm(arm.keyGuard, arm.assigned(result), unmatched == nil && i == len(arms)-1))
	}
	code.node(unmatched)
	return code.nodes.Done()
}

func (arm indexArm) assigned(result *codenode.Accessor) *codenode.Node {
	if arm.absent {
		return nil
	}
	return codenode.Code(result.Index(arm.key), "=", arm.value.Node, ";")
}

func requiredPropLiteral(props []safePropEmit) *codenode.Node {
	var literal codeBuilder
	literal.text("{")
	writeRequiredPropLiteralEntriesCode(&literal, props)
	literal.text("}")
	return literal.done(CodeE).Node
}

func writeRequiredPropLiteralEntriesCode(builder *codeBuilder, props []safePropEmit) {
	first := true
	for _, prop := range props {
		if prop.optional {
			continue
		}
		if !first {
			builder.text(",")
		}
		first = false
		builder.code(objectEntry(prop.name, prop.isSafeName, prop.code))
	}
}

func writePropAssignmentsCode(builder *codeBuilder, result *codenode.Accessor, props []safePropEmit, optionalOnly bool) {
	for _, prop := range props {
		if optionalOnly && !prop.optional {
			continue
		}
		if prop.optional {
			builder.ifPresent(prop)
		}
		builder.add(result.Member(prop.name, prop.isSafeName), "=", prop.code.Node.Ungrouped(), ";")
	}
}

// buildSafeObjectCloneCode assumes len(props) > 0; callers splice CodeRB in statement position or hoist it in expressions.
func buildSafeObjectCloneCode(rt *reflection.RunType, props []safePropEmit, ctx *EmitContext) RTCode {
	hasOptional := false
	for _, p := range props {
		if p.optional || p.dropUndefined {
			hasOptional = true
			break
		}
	}
	if !hasOptional {
		return RTCode{Node: requiredPropLiteral(props), Type: CodeE}
	}
	var clone codeBuilder
	result := codenode.Element("_r", nil)
	if keyedWriteReorders(rt, ctx) {
		// keyed-write-order: scriptc builds an any _r of any entries dynamic, so it keeps the order its keys are set in.
		dynamic := make([]safePropEmit, len(props))
		for i, p := range props {
			// Unparenthesized, so the stripped JS stays byte-identical; an any operand already makes the whole entry any.
			p.code.Node = codenode.Cast(p.code.Node, typeAny, 0)
			dynamic[i] = p
		}
		clone.add("const ", result, codenode.Annotation(typeAny, false), "=", requiredPropLiteral(dynamic), ";")
	} else {
		clone.add("const ", result, copyStart(requiredPropLiteral(props), rt, props, ctx), ";")
	}
	for _, p := range props {
		if !p.optional {
			continue
		}
		clone.ifPresent(p)
		clone.add(result.Member(p.name, p.isSafeName), "=", p.code.Node, ";")
	}
	clone.dropUndefinedKeys(result, props)
	clone.add("return ", wholeCopy(result, rt, props, ctx), ";")
	return clone.done(CodeRB)
}

func (builder *codeBuilder) dropUndefinedKeys(result *codenode.Accessor, props []safePropEmit) {
	for _, p := range props {
		if !p.dropUndefined {
			continue
		}
		key := result.Member(p.name, p.isSafeName)
		isUndefined := codenode.Code(key, "===undefined")
		if p.keptWhen != nil && isInheritedPropertyName(p.name) {
			isUndefined = nil
		}
		builder.add("if(", allOf(isUndefined, codenode.Not(p.keptWhen)), ")delete ", key, ";")
	}
}

// keyedWriteReorders reports whether rt's keyed compact wire writes an optional member after a required one declared
// below it, an order a typed object loses (keyed-write-order). Clone, and a target refusing dynamic code, keep the typed
// object and its order: a dynamic one would cost strict builds the static tier, where compact had none to lose.
func keyedWriteReorders(rt *reflection.RunType, ctx *EmitContext) bool {
	w := ctx.walker
	if w == nil || !w.Typed || w.options.typedBody != typedBodyWire || ctx.wireForm() != wireCompact ||
		!ctx.Profile().LooseReorderedKeyedWrites() || ctx.Profile().RefusesDynamicRoots() {
		return false
	}
	optionalAbove := false
	for _, member := range wireObjectOf(rt, ctx, wireKeyed).Members {
		if member.Role != roleProp {
			continue
		}
		if member.Member.Optional {
			optionalAbove = true
		} else if optionalAbove {
			return true
		}
	}
	return false
}

func objectEntry(name string, isSafeName bool, value RTCode) RTCode {
	return around(jsonObjectKeyLiteral(name, isSafeName)+":", value.Node.Ungrouped(), "", CodeE)
}

// jsonObjectKeyLiteral quotes a name that is no safe identifier, as Accessor.Member does.
func jsonObjectKeyLiteral(name string, isSafeName bool) string {
	if isSafeName {
		return name
	}
	return quoteJS(name)
}

// isExtraProof reports whether values of `rt` are guaranteed to carry NO extras under any input,
// which is what decides between passing a value through by reference (`string[]` → return v) and
// always cloning (`{a: string}[]` → v.map(…), each element could carry an extra).
// Stricter than `isJsonCompatible`, which describes the TYPE but not what a runtime value holds:
// an object or class is never extra-proof, and anything carrying a value transform (Date, bigint,
// a bigint / symbol literal) is not either, since sharing it by reference would skip the transform.
// Cycle-safe: re-entry on an in-progress ID answers false, and cloning is always the safe answer.
func isExtraProof(rt *reflection.RunType, ctx *EmitContext) bool {
	// Resolve first, as isJsonCompatible does: a Map/Set element arrives as a ref, and its false would be memoized under
	// the target's id, so `string[]` beside `Set<string>` would copy.
	rt = ctx.ResolveRef(rt)
	if rt != nil && rt.ID != "" {
		if verdict, known := ctx.walker.factsLookup(factExtraProof, rt.ID); known {
			return verdict
		}
	}
	result := newExtraProofWalk(ctx).check.Visit(rt)
	// Only completed top-level walks are stored (same note as isJsonCompatible): an intermediate
	// node's in-walk value may rest on a cycle-back assumption for an ancestor still on the stack.
	if rt != nil && rt.ID != "" {
		ctx.walker.factsStore(factExtraProof, rt.ID, result)
	}
	return result
}

// extraProofWalk is isExtraProof's walk: a nil node and a re-entry answer false, cloning being the safe answer.
type extraProofWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

func newExtraProofWalk(ctx *EmitContext) *extraProofWalk {
	walk := &extraProofWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{
		Resolve: ctx.ResolveRef, Visitor: walk.extraProofVisitor, Known: walk.known,
		OnNil: false, OnReentry: false, KeepSeen: true,
	}
	return walk
}

// known: non-data renders a CodeNS throw, which any shortcut verdict would hide; then the memo.
func (walk *extraProofWalk) known(rt *reflection.RunType) (bool, bool) {
	return strippedOrMemo(walk.ctx, factExtraProof, rt)
}

//mion:visitor TestJsonChecks_EveryKindHasARow
func (walk *extraProofWalk) extraProofVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindNull, reflection.KindEnum, reflection.KindTemplateLiteral:
		return true
	case reflection.KindLiteral:
		// A bigint / symbol literal needs literalPrepareForJsonCloneCode: JSON.stringify throws on `(1n|2n)[]`.
		return literalFlavour(rt) == litPrimitive
	case reflection.KindArray:
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))
	case reflection.KindTuple:
		for _, child := range rt.Children {
			if !walk.check.Visit(ctx.ResolveRef(child)) {
				return false
			}
		}
		return true
	case reflection.KindTupleMember:
		if isReshapedTupleMember(rt, ctx) {
			return false
		}
		if rt.Child == nil {
			return true
		}
		return walk.check.Visit(ctx.ResolveRef(rt.Child))
	case reflection.KindUnion:
		children := rt.SafeUnionChildren
		if len(children) == 0 {
			children = rt.Children
		}
		for _, child := range children {
			if !walk.check.Visit(ctx.ResolveRef(child)) {
				return false
			}
		}
		return true
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindSymbol, reflection.KindBigInt, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}

// arrayPrepareForJsonCloneCode shares extra-proof arrays by reference: JSON.stringify ignores non-index properties.
func arrayPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolvedChild := ctx.ResolveRef(rt.Child)
	if isExtraProof(resolvedChild, ctx) {
		return RTCode{Type: CodeS}
	}
	item := ctx.element("e", nil)
	setTypeLocal(rt.Child, item, ctx)
	elem, ok := safeChildCode(rt.Child, item, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	return expr(v, ".map(", itemFunction(item, ctx.valueType(resolvedChild), nil, elem.Node, ctx), ")")
}

// tuplePrepareForJsonCloneCode writes the fixedTuples wire at full length, the rest items as one array in the last slot.
func tuplePrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{Type: CodeS}
	}
	if isExtraProof(rt, ctx) {
		return RTCode{Type: CodeS}
	}
	tuple := wireTupleOf(rt, ctx)
	if !tuple.Fixed {
		return emitShortTuplePrepareForJsonClone(tuple, ctx, v)
	}
	root := ctx.IsRoot()
	slots := make([]RTCode, 0, len(tuple.Slots))
	for _, slot := range tuple.Slots {
		member := slot.Member
		if slot.Role == slotEmpty {
			slots = append(slots, textExpr("null"))
			continue
		}
		if slot.Role == slotRest {
			rest, ok := restSlicePrepareForJsonClone(member, ctx, v, root && slot.BatchNull)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			slots = append(slots, rest)
			continue
		}
		accessor := v.At(positionOf(member))
		batchNull := root && slot.BatchNull
		code, ok := safeMemberCode(member.Child, accessor, member.Optional || batchNull, ctx)
		if !ok {
			// A `null` placeholder for a function slot would be a lossy clone of a structural position.
			return RTCode{Type: CodeNS}
		}
		if batchNull && !isIdentityOf(ctx, code, accessor) {
			code = nullOrItsWire(accessor, code, member.Child, ctx)
		}
		if slot.Role == slotOptional {
			code = expr(codenode.Group(accessor, "===undefined?"+slot.Absent+":", code.Node))
		}
		slots = append(slots, code)
	}
	return wrapped("[", commaCodes(slots), "]", CodeE)
}

// emitShortTuplePrepareForJsonClone keeps a short value short: a missing optional as `null`, the rest spread in place.
func emitShortTuplePrepareForJsonClone(model wireTupleModel, ctx *EmitContext, v *codenode.Accessor) RTCode {
	var slots []RTCode
	hasOptional := false
	for _, slot := range model.Slots {
		member := slot.Member
		if slot.Role == slotEmpty {
			slots = append(slots, textExpr("null"))
			continue
		}
		if slot.Role == slotRest {
			item := ctx.element("e", nil)
			elem, ok := safeChildCode(member.Child, item, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			itemType := ctx.valueType(ctx.ResolveRef(member.Child))
			slice := codenode.Cast(model.RestSlice(v, member), itemType.Array(), codenode.InParens)
			slots = append(slots, expr("...", slice, ".map(", itemFunction(item, itemType, ctx.walker.ts().name(wireNameOf(member.Child, ctx)), elem.Node, ctx), ")"))
			continue
		}
		accessor := model.Item(member, v, ctx)
		code, ok := safeMemberCode(member.Child, accessor, member.Optional, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.Role == slotOptional {
			hasOptional = true
			// `null` keeps a non-trailing optional's slot in the JSON form.
			code = expr(codenode.Group(accessor, "===undefined?"+slot.Absent+":", code.Node))
		}
		slots = append(slots, code)
	}
	if len(slots) == 0 {
		return RTCode{Type: CodeS}
	}
	tuple := wrapped("[", commaCodes(slots), "]", CodeE)
	if hasOptional {
		// A short tuple stays short: the literal holds every declared slot.
		var trimmed codeBuilder
		trimmed.add(trimTupleFn(ctx), "(", tuple.Node, ",", v, ".length)")
		return trimmed.done(CodeE)
	}
	return tuple
}

// trimTupleFn hoists the tail trim once. `pop` allocates nothing: a `.slice` would copy every tuple.
func trimTupleFn(ctx *EmitContext) *codenode.Node {
	tuple, length := codenode.Argument("tuple"), codenode.Argument("length")
	return ctx.hoist("trimTuple", codenode.Function(codenode.FunctionCode{
		Params: []codenode.Param{{Local: tuple, Type: ctx.AnyType()}, {Local: length, Type: ctx.walker.ts().only(typeNumber)}},
		Body:   codenode.Code("while(", tuple, ".length>", length, ")", tuple, ".pop();return ", tuple),
	}))
}

// restSlicePrepareForJsonClone copies the rest items into their own array, mapped when the element needs work.
func restSlicePrepareForJsonClone(member *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, skipNull bool) (RTCode, bool) {
	itemType := ctx.valueType(ctx.ResolveRef(member.Child))
	listType := itemType.Array()
	if skipNull {
		itemType = codenode.UnionType(itemType, typeNull)
		listType = itemType.Parens().Array()
	}
	slice := codenode.Cast(codenode.Wrap("", v.Node(), ".slice("+positionStr(member)+")"), listType, codenode.InParens)
	item := ctx.element("e", nil)
	elem, ok := safeChildCode(member.Child, item, ctx)
	if !ok {
		return RTCode{Type: CodeNS}, false
	}
	if isIdentityOf(ctx, elem, item) {
		return expr(slice), true
	}
	if skipNull {
		elem = nullOrItsWire(item, elem, member.Child, ctx)
	}
	return expr(slice, ".map(", itemFunction(item, itemType, nil, elem.Node, ctx), ")"), true
}

// nullOrItsWire is a BatchNull slot's value: `null` stays, any other value is encoded.
func nullOrItsWire(value *codenode.Accessor, encoded RTCode, ref *reflection.RunType, ctx *EmitContext) RTCode {
	orNull := codenode.UnionType(ctx.walker.ts().name(wireNameOf(ref, ctx)), typeNull)
	return expr(codenode.Cast(codenode.Code(value, "===null?null:", encoded.Node), orNull, codenode.GroupsChild))
}

// indexSignaturePrepareForJsonCloneCode skips a symbol-keyed sig, as every rt fn does.
func indexSignaturePrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	if wireIndexSkipped(rt, ctx) {
		reportIndexDrop(rt, ctx)
		return RTCode{Type: CodeS}
	}
	value := ctx.ResolveRef(rt.Child)
	if value == nil {
		return RTCode{Type: CodeS}
	}
	// A value only ever `undefined` has no key on the wire.
	if wireShapeOf(value, ctx) == wireAbsent {
		return RTCode{Node: textNode("return{}"), Type: CodeRB}
	}
	rt = withoutIdleKeyFormats([]*reflection.RunType{rt}, ctx, nil)[0]
	key := ctx.key("k", v)
	keyGuard := indexSignatureKeyGuard(rt, ctx, key)
	clone, ok := safeIndexValueCode(rt, v, key, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	record := ctx.AnyType()
	if wire := ctx.walker.ts().name(wireNameOf(rt.Child, ctx)); wire != nil {
		keyType := "string"
		if isNumberKeyed(rt, ctx) {
			keyType = "number"
		}
		record = codenode.ObjectType(codenode.TSItem{Name: "[k:" + keyType + "]", Type: wire})
	}
	var body codeBuilder
	result := codenode.Element("_r", nil)
	body.add("const ", result, codenode.Annotation(record, false), "={};for(const ", key, " in ", v, "){", unsafeKeySkip(key))
	if keyGuard != nil {
		// Copy unmatched keys untouched: validation refuses them, not the codec.
		body.add("if(", codenode.Not(keyGuard), "){", rawKeyCopy(result, v, key, ctx), "continue}")
	}
	body.add(result.Index(indexKey(rt, ctx, key)), "=", clone.Node, "}return ", result)
	return body.done(CodeRB)
}

// emitUnionPrepareForJsonClone writes emitUnionPrepareForJsonFlat's wire for restoreFromJsonMutate, never touching v.
func emitUnionPrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return unionPrepareForJsonCloneCode(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// unionPrepareForJsonCloneCode is the encode body over a caller-built layout.
func unionPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	if layout.atomicOnlyJsonIdentity(ctx) {
		return RTCode{Type: CodeS}
	}

	// Order: class instance check, other atomics, class structural fallback; each clone is built once for both arms.
	prologue, arms := layout.atomicEncodeDispatch(v, ctx)
	retByIndex := make(map[int]RTCode, len(layout.AtomicMembers))
	members := layout.memberTypes()
	for _, m := range layout.AtomicMembers {
		var member RTCode
		copied := false
		if m.Resolved != nil && m.Resolved.Kind == reflection.KindNull {
			member = textExpr("null")
		} else {
			memberV := v
			typedArm := m.Resolved != nil && m.Resolved.ID != "" && ctx.walker != nil && ctx.walker.typedEncode()
			if typedArm {
				memberV = castTS(m.Resolved, v, ctx)
			}
			var ok bool
			if takesPlainValues(m.Resolved, members, ctx) {
				member, ok = dataReadCode(m.Resolved, v, ctx)
			} else {
				member, ok = safeChildCode(m.Ref, memberV, ctx)
			}
			if !ok {
				return RTCode{Type: CodeNS}
			}
			copied = !isIdentityOf(ctx, member, memberV)
		}
		result := member
		if copied && !layout.NeedsDiscriminator && isCollection(m.Resolved) {
			result = encodedCode(m.Resolved, member, ctx)
		}
		if layout.NeedsDiscriminator {
			result = encodedCode(rt, expr("["+strconv.Itoa(m.WireIndex)+",", member.Node, "]"), ctx)
		}
		ret := wrapped("return ", result, ";", CodeS)
		if layout.classMayWriteNull(m) {
			resVar := ctx.NextLocalVar("cr")
			ret = statements("{const "+resVar+"=", result.Node, ";", layout.classNullCheck(m, textNode(resVar)), "return "+resVar+"}")
		}
		retByIndex[m.WireIndex] = ret
	}
	clauses := make([]RTCode, 0, len(arms)+len(layout.ObjectMembers))
	for _, arm := range arms {
		clauses = append(clauses, ifCode(arm.Guard, "", retByIndex[arm.Member.WireIndex], ""))
	}

	if len(layout.ObjectMembers) > 0 {
		envelope := func(objLit RTCode) RTCode {
			if !layout.NeedsDiscriminator {
				return objLit
			}
			return encodedCode(rt, expr("[-1,", objLit.Node, "]"), ctx)
		}
		if ctx.Profile().TypedUnionArms() && layout.typedObjectArms(ctx) {
			exclusion := layout.atomicExclusion(ctx, v)
			discV, typeofV := v, v
			if !v.IsName() {
				// A cast read like `(v as T_p).next` never narrows on `!== null`, so its tag read takes a `!`.
				if ctx.Profile().CastsTypeofOperand() {
					typeofV = v.As(ctx.walker.ts().only(typeObjectOrNull), codenode.InParens)
				}
				discV = ctx.nonNull(v)
			}
			// Each member reads through its own T_<member>: an any view of the union is dynamic (typed-union-arms).
			for i := range layout.ObjectMembers {
				objLit, enveloped, ok := mergedObjectPrepareLiteral(v, castTS(layout.ObjectMembers[i].Resolved, v, ctx), layout, i, rt, ctx)
				if !ok {
					return RTCode{Type: CodeNS}
				}
				if !enveloped {
					objLit = envelope(objLit)
				}
				guard := objectGuardOf(typeofV, v, allOf(exclusion, layout.memberDiscTest(discV, i)))
				clauses = append(clauses, ifCode(guard, "return ", objLit, ";"))
			}
		} else {
			layout.reportUndiscriminatedScriptcUnion(rt, ctx)
			vObj := v
			switch {
			case len(layout.ObjectMembers) > 1 && ctx.walker != nil:
				vObj = v.As(ctx.AnyType(), codenode.InParens)
			case layout.castsOnlyObject(ctx):
				// The arm may move to a function of its own, where its guard narrows nothing.
				vObj = castTS(layout.ObjectMembers[0].Resolved, v, ctx)
			}
			objLit, _, ok := mergedObjectPrepareLiteral(v, vObj, layout, -1, rt, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			clauses = append(clauses, ifCode(objectGuard(v, nil), "return ", envelope(objLit), ";"))
		}
	}

	var body codeBuilder
	body.code(prologue)
	body.code(joinedCodes(clauses, ""))
	body.text("throw new Error(")
	body.node(flatUnionEncodeError(ctx))
	body.text(")")
	return body.done(CodeRB)
}

// dataReadCode copies the class's declared keys from an instance or a plain value, which its own encoder's param refuses.
func dataReadCode(rt *reflection.RunType, v *codenode.Accessor, ctx *EmitContext) (RTCode, bool) {
	read := ctx.Hoist("asData", rt.ID, func() *codenode.Node {
		value, data := codenode.Argument("a"), ctx.element("d", nil)
		emit := objectPrepareForJsonCloneCode
		if ctx.wireForm() == wireCompact {
			emit = emitObjectCompactForJson
		}
		copied := emit(rt, ctx, data)
		if copied.Type == CodeNS {
			return nil
		}
		var result *codenode.TSType
		if ctx.walker.typedEncode() {
			result = ctx.wireType(rt)
		}
		// `any` takes both; the cast is to the data type, as one to the class keeps the refusal.
		bind := codenode.Code("const ", data, "=", codenode.Cast(codenode.Code(value), dataShapeType(rt, ctx), 0), ";")
		body := codenode.Code(bind, fullStopCode(copied).Node)
		if copied.Type == CodeE {
			body = codenode.Code(bind, "return ", copied.Node, ";")
		}
		return codenode.Function(codenode.FunctionCode{
			Params: []codenode.Param{{Local: value, Type: ctx.AnyType()}}, Result: result, Body: body,
		})
	})
	if read == nil {
		return RTCode{Type: CodeNS}, false
	}
	return expr(read, "(", v, ")"), true
}

// castsOnlyObject: a typed body reads the one object member through its own T_<member>.
func (layout FlatLayout) castsOnlyObject(ctx *EmitContext) bool {
	return len(layout.ObjectMembers) == 1 && ctx.walker != nil && ctx.walker.typedEncode()
}

// pair is a union's `[index, value]`.
func encodedCode(rt *reflection.RunType, pair RTCode, ctx *EmitContext) RTCode {
	if ctx.walker == nil || !ctx.walker.typedEncode() {
		return pair
	}
	return asWireCode(rt, pair, ctx)
}

// mergedObjectPrepareLiteral keeps merged order for a single member too, so both forms write the same bytes.
// arm is a typed arm's object member, -1 for any; enveloped: objLit already carries the `[-1, …]` envelope.
func mergedObjectPrepareLiteral(v, vObj *codenode.Accessor, layout FlatLayout, arm int, union *reflection.RunType, ctx *EmitContext) (objLit RTCode, enveloped, ok bool) {
	discAccessor := layout.discAccessor(vObj)
	only := -1
	var props []safePropEmit
	slots := make([]RTCode, len(layout.MergedProps))
	for _, mp := range layout.MergedProps {
		optional := !mp.Required
		if arm >= 0 {
			// Skips a key the member lacks or holds only as `undefined`.
			if only = mp.candidateOf(arm); only < 0 {
				continue
			}
			optional = !memberRequiresProp(layout.ObjectMembers[arm].Resolved, mp.Name, ctx)
		}
		accessor := vObj.Member(mp.Name, mp.IsSafeName)
		compile := func(read *codenode.Accessor) (RTCode, bool) {
			return emitMergedPropPrepareSafe(mp, only, read, discAccessor, layout.valueTest(vObj, ctx), layout.losesTest(vObj, ctx), ctx)
		}
		var propCode RTCode
		if optional && (arm >= 0 || layout.castsOnlyObject(ctx)) {
			// With no arm there is one object member, so one candidate.
			propCode, ok = presentCode(mp.Candidates[max(only, 0)].ChildRef, accessor, compile, ctx)
		} else {
			propCode, ok = compile(accessor)
		}
		if !ok {
			return RTCode{Type: CodeNS}, false, false
		}
		// A foreign-typed value from a stripped member omits the key instead of running the surviving codec (G4).
		var presenceGuard *codenode.Node
		if mp.HasStrippedCandidate {
			optional = true
			presenceGuard = mergedPropSurvivingGuard(mp, accessor, ctx)
			if arm < 0 && !layout.PositionalMerged {
				presenceGuard = joinGuards(mergedPropDiscGuard(layout, mp, discAccessor), presenceGuard)
			}
		}
		if layout.PositionalMerged {
			// A positional slot cannot drop its key: a missing or foreign value writes the placeholder.
			// A guarded key is own-enumerable yet maybe `undefined`, so presence tests both.
			if optional {
				var slot codeBuilder
				if mp.EnumGuard {
					slot.add(propertyIsEnumerableGuard(vObj, mp.Name), "&&")
				}
				slot.add(accessor, "!==undefined")
				if presenceGuard != nil {
					slot.add("&&", codenode.Group(presenceGuard))
				}
				slot.add("?", propCode.Node, ":", mp.Placeholder)
				propCode = expr(codenode.Group(slot.nodes.Done()))
			}
			slots[mp.Place] = propCode
			continue
		}
		prop := safePropEmit{
			name:          mp.Name,
			isSafeName:    mp.IsSafeName,
			optional:      optional,
			accessor:      accessor,
			code:          propCode,
			presenceGuard: presenceGuard,
		}
		if mp.EnumGuard {
			prop.ownGuard = propertyIsEnumerableGuard(vObj, mp.Name)
		}
		props = append(props, prop)
	}
	switch {
	case layout.PositionalMerged:
		objLit = wrapped("[", commaCodes(slots), "]", CodeE)
	case layout.hasIndexSignatureMember(ctx):
		objLit = emitMergedObjectOpenClone(layout, vObj, props, ctx)
	case arm >= 0:
		return memberArmAccumulator(v, layout, props, union, ctx), layout.NeedsDiscriminator, true
	default:
		var typedAs *reflection.RunType
		if layout.castsOnlyObject(ctx) {
			typedAs = layout.ObjectMembers[0].Resolved
		}
		objLit = buildSafeObjectCloneCode(typedAs, props, ctx)
		if objLit.Type == CodeRB {
			// A union clause is an expression slot, so a mixed-optionality accumulator block hoists into a context fn.
			objLit = ctx.walker.hoistOver(objLit, v)
		}
	}
	return objLit, false, true
}

// mergedPropDiscGuard writes a key only for the members whose declaration survives, told by the discriminant:
// a stripped member's wire type lacks the key, yet its value may pass a surviving codec's check.
// Nil when every member writes it or there is no discriminant.
func mergedPropDiscGuard(layout FlatLayout, mp FlatMergedProp, discAccessor *codenode.Accessor) *codenode.Node {
	if discAccessor == nil {
		return nil
	}
	checks := codenode.List{Separator: "||"}
	count := 0
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		if len(cand.DiscValues) == 0 {
			return nil
		}
		for _, value := range cand.DiscValues {
			checks.Item("", discAccessor.Node(), "==="+value)
			count++
		}
	}
	if count == len(layout.ObjectMembers) {
		return nil
	}
	return checks.Done()
}

func joinGuards(disc, surviving *codenode.Node) *codenode.Node {
	if disc == nil {
		return surviving
	}
	return codenode.Code(codenode.Group(disc), "&&", codenode.Group(surviving))
}

// memberArmAccumulator types `_o` as the merged record so scriptc fills it in place, not copies it (SC6001).
func memberArmAccumulator(v *codenode.Accessor, layout FlatLayout, props []safePropEmit, union *reflection.RunType, ctx *EmitContext) RTCode {
	wire := ctx.wireType(union)
	record := wire
	if layout.NeedsDiscriminator {
		record = codenode.GenericType("Extract", wire, typeObjectPair).At(1)
	}
	var builder codeBuilder
	merged := codenode.Element("_o", nil)
	builder.add("const ", merged, codenode.Annotation(record, false), "={")
	writeRequiredPropLiteralEntriesCode(&builder, props)
	builder.text("};")
	for _, prop := range props {
		if !prop.optional {
			continue
		}
		builder.ifPresent(prop)
		builder.add(merged.Member(prop.name, prop.isSafeName), "=", prop.code.Node, ";")
	}
	if layout.NeedsDiscriminator {
		builder.add("return ", codenode.Cast(codenode.Code("[-1,", merged, "]"), wire, 0))
	} else {
		builder.add("return ", merged)
	}
	return ctx.walker.hoistOver(builder.done(CodeRB), v)
}

// emitMergedObjectOpenClone keeps every key as the decoders do: a carve-out union's index signature declares them all.
// The copy skips every declared name so the writes own their slot, a dropped one included (G6).
func emitMergedObjectOpenClone(layout FlatLayout, v *codenode.Accessor, props []safePropEmit, ctx *EmitContext) RTCode {
	identity := true
	for _, prop := range props {
		if !isIdentityOf(ctx, prop.code, prop.accessor) || prop.ownGuard != nil || prop.presenceGuard != nil {
			identity = false
			break
		}
	}
	var declared []string
	for _, member := range layout.ObjectMembers {
		declared = append(declared, collectSiblingNamedKeys(member.Resolved, ctx)...)
		// JSON cannot see an accessor on the untouched value.
		identity = identity && len(hiddenAccessors(member.Resolved, ctx)) == 0
	}
	if identity {
		return identityExpr(v)
	}
	key, result := ctx.key("k", v), codenode.Element("_r", nil)
	var body codeBuilder
	body.add("const ", result, emptyCopy(ctx), ";for(const ", key, " in ", v, "){", unsafeKeySkip(key),
		declaredNameSkipCode(dedupSortStrings(declared), key), result.Index(key), "=", v.Index(key), "}")
	writePropAssignmentsCode(&body, result, props, false)
	body.add("return ", result)
	return ctx.walker.hoistOver(body.done(CodeRB), v)
}

// emitMergedPropPrepareSafe is emitMergedPropPrepare's clone analog and returns an EXPRESSION.
// only is the candidate a typed arm declares, -1 for any member: TS refuses a sibling's fields there.
func emitMergedPropPrepareSafe(mp FlatMergedProp, only int, accessor, discAccessor *codenode.Accessor, fits memberTest, loses pairTest, ctx *EmitContext) (RTCode, bool) {
	if len(mp.Candidates) == 1 {
		return safeChildCode(mp.Candidates[0].ChildRef, accessor, ctx)
	}
	if only >= 0 {
		code, ok := safeChildCode(mp.Candidates[only].ChildRef, accessor, ctx)
		name := mp.nullableClassCandidate(only)
		if !ok || name == "" {
			return code, ok
		}
		return ctx.walker.hoistOver(classCandidateReturn(name, code, ctx), accessor), true
	}
	// The discriminant value is stable across round-trip, so it gates the arms instead of re-validating the prop value.
	useDisc := discAccessor != nil && mp.hasDiscDispatch()
	candidates := mp.candidateTypes()
	codes := make([]RTCode, len(mp.Candidates))
	transforms := false
	for i, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		var candCode RTCode
		var ok bool
		if !useDisc && takesPlainValues(cand.Resolved, candidates, ctx) {
			candCode, ok = dataReadCode(cand.Resolved, accessor, ctx)
		} else {
			candCode, ok = safeChildCode(cand.ChildRef, accessor, ctx)
		}
		if !ok {
			return RTCode{Type: CodeNS}, false
		}
		if mp.NeedsDiscriminator {
			candCode = wrapped("["+strconv.Itoa(cand.WireIndex)+",", candCode, "]", CodeE)
		}
		transforms = transforms || !isIdentityOf(ctx, candCode, accessor)
		codes[i] = candCode
	}
	if !transforms {
		return identityExpr(accessor), true
	}
	var arms []RTCode
	for i, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		var guard *codenode.Node
		if useDisc {
			guard = discCandidateGuard(discAccessor, cand.DiscValues)
		} else {
			guard = mp.pickGuard(i, atomicStructuralGuard(cand.Resolved, ctx, accessor), fits, loses, ctx)
		}
		if name := mp.nullableClassCandidate(i); name != "" {
			arms = append(arms, statements("if(", guard.Ungrouped(), "){", classCandidateReturn(name, codes[i], ctx).Node, "}"))
			continue
		}
		arms = append(arms, ifCode(guard, "return ", codes[i], ";"))
	}
	// A positional slot cannot drop its key, so no candidate matching writes the placeholder.
	if mp.Placeholder != "" {
		arms = append(arms, RTCode{Node: textNode("return " + mp.Placeholder + ";"), Type: CodeS})
	}
	// On the keyed form no candidate matching falls through to undefined.
	body := joinedCodes(arms, "")
	body.Type = CodeRB
	return ctx.walker.hoistOver(body, accessor), true
}

// classCandidateReturn throws on a class serializer's null: nullableClassCandidate says why.
func classCandidateReturn(name string, code RTCode, ctx *EmitContext) RTCode {
	result := ctx.NextLocalVar("cr")
	return RTCode{Node: codenode.Code("const "+result+"=", code.Node, ";", classNullThrow(name, textNode(result)), "return "+result+";"), Type: CodeRB}
}

// emitIterableEncode: the keyed form picks a plain copy from the types alone, which builds no child.
// The positional form may reorder a nested object, so it must compile the children to know.
func emitIterableEncode(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, form wireForm) RTCode {
	innerTypes := iterableInnerTypes(rt, ctx)
	entry, result := ctx.element("e", nil), ctx.element("a", v)
	if form == wireKeyed && !slices.ContainsFunc(innerTypes, func(inner *reflection.RunType) bool {
		return inner != nil && !(isJsonCompatible(inner, ctx) && isExtraProof(inner, ctx))
	}) {
		return iterableCopy(rt, ctx, v, entry, result, nil)
	}
	var parts []RTCode
	isIdentity := form == wireCompact
	for i, inner := range innerTypes {
		if inner == nil {
			continue
		}
		accessor := entry
		if rt.SubKind == reflection.SubKindMap {
			accessor = entry.At(i)
		}
		part, ok := safeChildCode(inner, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		isIdentity = isIdentity && isIdentityOf(ctx, part, accessor)
		parts = append(parts, part)
	}
	if isIdentity {
		parts = nil
	}
	return iterableCopy(rt, ctx, v, entry, result, parts)
}

// iterableCopy uses for...of instead of Array.from so native scriptc builds compile Map/Set clones.
// No parts copies the entries as they are.
func iterableCopy(rt *reflection.RunType, ctx *EmitContext, v, entry, result *codenode.Accessor, parts []RTCode) RTCode {
	listType := cloneType(rt, ctx)
	if listType == nil {
		listType = ctx.walker.ts().only(typeAnyList)
	}
	item := entry.Node()
	if len(parts) > 0 {
		item = parts[0].Node
		if rt.SubKind == reflection.SubKindMap {
			item = codenode.Wrap("[", commaCodes(parts).Node, "]")
		}
	}
	return RTCode{Node: codenode.Code("const ", result, codenode.Annotation(listType, false), "=[];for(const ", ctx.declared(entry, item), " of ", v, ")", result, ".push(", item, ");return ", result), Type: CodeRB}
}
