package typefunctions

import (
	"strconv"
	"strings"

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
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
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

// EmitDependencyCall emits the bare `<hash>.fn(v)` expression, not the mutating sibling's
// `v = <hash>.fn(v)` statement: a clone emit MUST NEVER mutate the input, and the parent consumes
// the call as an expression slot (`{inner: <hash>.fn(v.inner)}`).
func (PrepareForJsonCloneEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, "")
}

// Finalize mirrors PrepareForJsonEmitter's: isNoop lets the JS-side noop fastpath short-circuit dispatch.
func (PrepareForJsonCloneEmitter) Finalize(code string) (string, bool) {
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

// EmitVisitor returns a CodeE clone of v, a self-returning CodeRB when it needs locals, or empty CodeS for a noop.
// An empty child Code means the parent uses the input accessor (`v.<name>`, `v[i]`, `_e`) as the clone.
func (PrepareForJsonCloneEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeS}
	}
	v := ctx.Vλl
	switch rt.Kind {

	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNull,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindObject, reflection.KindEnum:
		// Atomic JSON-compatible kinds — Finalize collapses to noop.
		return RTCode{Type: CodeS}

	case reflection.KindNever, reflection.KindPromise, reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindParameter,
		reflection.KindTypeParameter, reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer,
		reflection.KindRef:
		return RTCode{Type: CodeNS}

	case reflection.KindBigInt:
		return textExpr(v + ".toString()")

	case reflection.KindSymbol:
		// Unsupported — symbol identity does not round-trip.
		return RTCode{Type: CodeNS}

	case reflection.KindRegexp:
		// Unsupported — a RegExp is a pattern the receiver would run, not data;
		// it is dropped from the wire like a function (DataOnly strips it).
		return RTCode{Type: CodeNS}

	case reflection.KindUndefined, reflection.KindVoid:
		// JSON writes `undefined` as `null` in a slot, so the encoder writes that `null` itself.
		return textExpr("null")

	case reflection.KindClass:
		if reflection.IsTemporalSubKind(rt.SubKind) {
			// Temporal's toJSON() is the analogue of Date's toISOString().
			return textExpr(v + ".toJSON()")
		}
		switch rt.SubKind {
		case reflection.SubKindDate:
			return textExpr(v + ".toISOString()")
		case reflection.SubKindUrl:
			return textExpr(v + ".href")
		case reflection.SubKindNone:
			structural := emitObjectPrepareForJsonClone(rt, ctx, v)
			return wrapSafeWithClassSerializer(rt, ctx, v, structural)
		case reflection.SubKindMap, reflection.SubKindSet:
			return emitNativeIterablePrepareForJsonClone(rt, ctx, v)
		case reflection.SubKindNonSerializable:
			return RTCode{Type: CodeNS}
		}
		return RTCode{Type: CodeNS}

	case reflection.KindObjectLiteral:
		return emitObjectPrepareForJsonClone(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignaturePrepareForJsonClone(rt, ctx, v)

	case reflection.KindTuple:
		return emitTuplePrepareForJsonClone(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionPrepareForJsonClone(rt, ctx, v)

	case reflection.KindIntersection, reflection.KindTemplateLiteral:
		return RTCode{Type: CodeS}

	case reflection.KindLiteral:
		return emitLiteralPrepareForJsonClone(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayPrepareForJsonClone(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		// A property is normally consumed inline by its parent object; this arm only catches one
		// reached at root, where the mutating sibling is a noop too.
		return RTCode{Type: CodeS}

	case reflection.KindTupleMember:
		// Same as Property: a tuple member is consumed inline by its parent tuple.
		return RTCode{Type: CodeS}
	}
	panic("unreachable")
}

func (PrepareForJsonCloneEmitter) EmitConstraints(_ *reflection.RunType, _ *EmitContext, base RTCode) RTCode {
	return base
}

// emitLiteralPrepareForJsonClone encodes bigint and symbol literals; a primitive literal is a noop.
func emitLiteralPrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(literalPrepareForJsonCloneCode(rt, ctx, v))
}

func literalPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		cast := ""
		if rt != nil && rt.ID != "" && ctx != nil && ctx.walker != nil {
			cast = ctx.walker.tsAnn(" as " + ctx.wireTypeRef(rt.ID))
		}
		return textExpr(v + ".toString()" + cast)
	case litSymbol:
		// Unsupported — symmetric with emitLiteralPrepareForJson's symbol arm.
		return RTCode{Type: CodeNS}
	}
	return RTCode{Type: CodeS}
}

// safeChildCode is the composition primitive: an expression cloning `accessor`, the accessor itself for a noop child.
func safeChildCode(childRef *reflection.RunType, accessor string, ctx *EmitContext) (RTCode, bool) {
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(childRef, CodeE)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}, false
	}
	if childRT.IsEmpty() {
		return ctx.walker.textCode(accessor, CodeE), true
	}
	// CodeRB / CodeS results hoist into a context fn to fit an expression slot. CompileChild
	// already does this when CodeE is expected; defensive catch for a child emit returning CodeRB
	// at an unexpected level.
	if childRT.Type == CodeS || childRT.Type == CodeRB {
		params := ctx.CtxFnParams(accessor)
		ctx.walker.noteCtxFnBody(childRT)
		return ctx.walker.textCode(ctx.CreateFnInContext(childRT.Src(), childRT.Type, params, params), CodeE), true
	}
	return childRT, true
}

// safeChildExpr prints safeChildCode, for the families still on text.
func safeChildExpr(childRef *reflection.RunType, accessor string, ctx *EmitContext) (string, bool) {
	code, ok := safeChildCode(childRef, accessor, ctx)
	return code.Src(), ok
}

// safeMemberCode adds `!` to an optional member's TS accessor: a hoisted ctx fn loses the caller's presence check.
func safeMemberCode(childRef *reflection.RunType, accessor string, optional bool, ctx *EmitContext) (RTCode, bool) {
	if !optional || ctx.walker == nil {
		return safeChildCode(childRef, accessor, ctx)
	}
	narrowed := accessor + ctx.walker.tsAnn("!")
	code, ok := safeChildCode(childRef, narrowed, ctx)
	if ok && code.Src() == narrowed {
		return ctx.walker.textCode(accessor, CodeE), true
	}
	return code, ok
}

// safeMemberExpr prints safeMemberCode, for the families still on text.
func safeMemberExpr(childRef *reflection.RunType, accessor string, optional bool, ctx *EmitContext) (string, bool) {
	code, ok := safeMemberCode(childRef, accessor, optional, ctx)
	return code.Src(), ok
}

// safePropEmit is one declared property's compiled clone expression plus what the parent object
// emit needs to assemble the clone.
type safePropEmit struct {
	name       string
	isSafeName bool
	optional   bool
	accessor   string // input accessor `v.<name>` for the undefined check
	code       RTCode // clone expression evaluated against `accessor`
	// ownGuard runs before the read: reading a native error's `stack` formats the whole trace, only to drop it.
	ownGuard string
	// presenceGuard is ANDed into the `!== undefined` check so a merged-union prop with a stripped
	// sibling is emitted only for a surviving candidate's values; a value from the stripped member
	// (present but foreign-typed) omits the key (G4).
	presenceGuard string
	// dropUndefined: a required prop written in the literal, its key dropped when undefined, so later keys keep their place.
	dropUndefined bool
}

// presence guards an optional prop's write; ownGuard goes first, before the value is read.
func (prop safePropEmit) presence() string {
	test := prop.accessor + " !== undefined"
	if prop.ownGuard != "" {
		test = prop.ownGuard + " && " + test
	}
	if prop.presenceGuard != "" {
		test += " && (" + prop.presenceGuard + ")"
	}
	return test
}

// emitObjectPrepareForJsonClone builds a CodeRB block returning a new object of the declared keys
// only, with transformed leaves.
func emitObjectPrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(objectPrepareForJsonCloneCode(rt, ctx, v))
}

func objectPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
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
			// Deferred to buildSafeIndexSignatureObject below.
			indexSigs = append(indexSigs, resolved)
			continue
		case roleProp:
		default:
			reportMemberDrop(member, ctx)
			continue
		}
		accessor := propertyAccessor(v, resolved.Name, resolved.IsSafeName)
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
		// Guarded members (lib-global-inherited / `@nonEnumerable`) are projected Optional, so they take the guarded write.
		// A value carrying the prop non-enumerably omits the key, as native `JSON.stringify` does.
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
		// No serializable declared properties — the clone is `{}` whatever v holds.
		return RTCode{Node: textNode("return {}"), Type: CodeRB}
	}

	return buildSafeObjectCloneCode(rt, props, ctx)
}

// cloneTypeAnn spells prefix + the type a clone's accumulator is built as, "" for an untyped one.
func cloneTypeAnn(rt *reflection.RunType, ctx *EmitContext, prefix string) string {
	if rt == nil || rt.ID == "" || ctx.walker == nil {
		return ""
	}
	switch ctx.walker.options.typedBody {
	case typedBodyWire:
		return ctx.walker.tsAnn(prefix + ctx.wireTypeRef(rt.ID))
	case typedBodyValue:
		// Optional/non-enumerable readonly props fail TS2540 on `_r.k=...`; W_<id> drops readonly so pjs keeps its annotation.
		if !hasOptionalReadonlyProp(rt, ctx) {
			return ctx.walker.tsAnn(prefix + TypeRef(rt.ID))
		}
	case typedBodyNone, typedBodyInPlace:
	}
	return ""
}

func cloneObjectInitCast(rt *reflection.RunType, ctx *EmitContext) string {
	if cast := cloneTypeAnn(rt, ctx, " as unknown as "); cast != "" && hasOptionalInheritedProp(rt, ctx) {
		return cast
	}
	return ""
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
func buildSafeIndexSignatureObject(rt *reflection.RunType, v string, props []safePropEmit, skipNames []string, indexSigs []*reflection.RunType, ctx *EmitContext) RTCode {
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
	ordered := orderIndexSignatures(liveSigs, ctx)
	arms := make([]indexArm, 0, len(ordered))
	keyVar := ctx.NextLocalVar("k")
	for _, sig := range ordered {
		keyGuard := indexSignatureKeyGuard(sig, ctx, keyVar)
		if wireShapeOf(ctx.ResolveRef(sig.Child), ctx) == wireAbsent {
			arms = append(arms, indexArm{keyGuard: keyGuard, absent: true})
			continue
		}
		value, ok := safeChildCode(sig.Child, indexRead(v, sig, ctx, keyVar), ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, indexArm{keyGuard: keyGuard, key: indexKey(sig, ctx, keyVar), value: value})
	}
	var builder codeBuilder
	ann, initCast := cloneTypeAnn(rt, ctx, ": "), cloneObjectInitCast(rt, ctx)
	if looseIndexSig(ctx.Profile(), rt, ctx.ResolveRef) {
		ann, initCast = "", ""
	}
	builder.text("const _r" + ann + " = {")
	writeRequiredPropLiteralEntriesCode(&builder, props)
	builder.text("}" + initCast + ";")
	if len(arms) > 0 {
		var walkOpen strings.Builder
		writeIndexWalkOpen(&walkOpen, v, keyVar, skipNames)
		builder.text(walkOpen.String())
		copyRaw := true
		for _, arm := range arms {
			if arm.keyGuard != "" {
				writeGuardedArmCode(&builder, arm)
				continue
			}
			copyRaw = false
			if !arm.absent {
				builder.text("_r[" + arm.key + "] = ")
				builder.code(arm.value)
				builder.text(";")
			}
			break
		}
		if copyRaw {
			builder.text(rawKeyCopy("_r", v, keyVar, ctx))
		}
		builder.text("}")
	}
	writePropAssignmentsCode(&builder, props, true)
	builder.text("return _r")
	return builder.done(CodeRB)
}

// indexArm's keyGuard is empty for a catch-all string signature; an absent arm's keys have no key on the wire.
type indexArm struct {
	keyGuard string
	key      string
	value    RTCode
	absent   bool
}

// writeIndexWalkOpen skips declared keys: their props are assigned after the walk, and a DROPPED one must stay out (G6).
func writeIndexWalkOpen(builder *strings.Builder, v, keyVar string, skipNames []string) {
	builder.WriteString("for (const " + keyVar + " in " + v + ") {")
	builder.WriteString(unsafeKeySkip(keyVar))
	var checks []string
	for _, name := range skipNames {
		// for...in never yields a symbol key, so tsgo's spelling of one is never compared.
		if !reflection.IsSymbolKeyedName(name) {
			checks = append(checks, keyVar+" === "+quoteJS(name))
		}
	}
	if len(checks) > 0 {
		builder.WriteString("if (" + strings.Join(checks, " || ") + ") continue;")
	}
}

func writeGuardedArmCode(builder *codeBuilder, arm indexArm) {
	if arm.absent {
		builder.text("if (" + arm.keyGuard + ") continue;")
		return
	}
	builder.text("if (" + arm.keyGuard + ") { _r[" + arm.key + "] = ")
	builder.code(arm.value)
	builder.text("; continue; }")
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
		builder.text(jsonObjectKeyLiteral(prop.name, prop.isSafeName), ":")
		builder.code(prop.code)
	}
}

func writePropAssignmentsCode(builder *codeBuilder, props []safePropEmit, optionalOnly bool) {
	for _, prop := range props {
		if optionalOnly && !prop.optional {
			continue
		}
		if prop.optional {
			builder.text("if (" + prop.presence() + ") ")
		}
		builder.text("_r[" + quoteJS(prop.name) + "] = ")
		builder.code(prop.code)
		builder.text(";")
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
	var clone codeBuilder
	if !hasOptional {
		clone.text("{")
		for i, p := range props {
			if i > 0 {
				clone.text(",")
			}
			clone.text(jsonObjectKeyLiteral(p.name, p.isSafeName), ":")
			clone.code(p.code)
		}
		clone.text("}")
		return clone.done(CodeE)
	}
	if keyedWriteReorders(rt, ctx) {
		// keyed-write-order: scriptc builds an any _r of any entries dynamic, so it keeps the order its keys are set in.
		dynamic := make([]safePropEmit, len(props))
		for i, p := range props {
			// Unparenthesized, so the stripped JS stays byte-identical; an any operand already makes the whole entry any.
			p.code = withEnd(p.code, ctx.walker.tsAnn(" as any"))
			dynamic[i] = p
		}
		clone.text("const _r" + ctx.walker.tsAnn(": any") + "={")
		writeRequiredPropLiteralEntriesCode(&clone, dynamic)
		clone.text("};")
	} else {
		clone.text("const _r" + cloneTypeAnn(rt, ctx, ": ") + "={")
		writeRequiredPropLiteralEntriesCode(&clone, props)
		clone.text("}" + cloneObjectInitCast(rt, ctx) + ";")
	}
	for _, p := range props {
		if !p.optional {
			continue
		}
		clone.text("if (", p.presence(), ") ", propertyAccessor("_r", p.name, p.isSafeName), "=")
		clone.code(p.code)
		clone.text(";")
	}
	for _, p := range props {
		if p.dropUndefined {
			key := propertyAccessor("_r", p.name, p.isSafeName)
			clone.text("if (" + key + " === undefined) delete " + key + ";")
		}
	}
	clone.text("return _r;")
	return clone.done(CodeRB)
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
		if member.Member.Optional || member.EnumGuard {
			optionalAbove = true
		} else if optionalAbove {
			return true
		}
	}
	return false
}

// jsonObjectKeyLiteral returns the JS object-literal key form for a property name, quoting anything
// that is not a safe identifier. Mirrors propertyAccessor's safe-vs-quoted decision.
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

func (walk *extraProofWalk) extraProofVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindNull, reflection.KindEnum, reflection.KindTemplateLiteral:
		return true
	case reflection.KindLiteral:
		// A bigint / symbol literal carries a value transform (emitLiteralPrepareForJsonClone), so
		// answering true here handed `(1n|2n)[]` straight to JSON.stringify, which throws.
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

// emitArrayPrepareForJsonClone is a noop when the element type is extra-proof: the input array can
// be shared by reference, since JSON.stringify ignores an array's non-index properties and the
// elements carry no extras either.
func emitArrayPrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(arrayPrepareForJsonCloneCode(rt, ctx, v))
}

func arrayPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeS}
	}
	resolvedChild := ctx.ResolveRef(rt.Child)
	if isExtraProof(resolvedChild, ctx) {
		return RTCode{Type: CodeS}
	}
	elemVar := ctx.NextLocalVar("e")
	elemAnn := ""
	if resolvedChild != nil && resolvedChild.ID != "" && ctx.walker != nil {
		elemType := TypeRef(resolvedChild.ID)
		ctx.walker.setLocalVarType(elemVar, elemType)
		elemAnn = ctx.walker.tsAnn(": " + elemType)
	}
	elem, ok := safeChildCode(rt.Child, elemVar, ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	return wrapped(v+".map(function("+elemVar+elemAnn+"){return ", elem, "})", CodeE)
}

// emitTuplePrepareForJsonClone emits a per-position tuple literal, a rest as a mapped tail spread. The fixedTuples wire
// emits it full length instead, the rest items as one array in the last slot.
func emitTuplePrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(tuplePrepareForJsonCloneCode(rt, ctx, v))
}

func tuplePrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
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
	var literal codeBuilder
	literal.text("[")
	for i, slot := range tuple.Slots {
		if i > 0 {
			literal.text(",")
		}
		member := slot.Member
		if slot.Role == slotEmpty {
			literal.text("null")
			continue
		}
		// Function-typed slots latch as unsupported: a `null` placeholder would be a lossy clone of a structural position.
		if slot.Role == slotRest {
			rest, ok := restSlicePrepareForJsonClone(member, ctx, v, root && slot.BatchNull)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			literal.code(rest)
			continue
		}
		accessor := v + "[" + positionStr(member) + "]"
		code, ok := safeMemberCode(member.Child, accessor, member.Optional, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if root && code.Src() != accessor && slot.BatchNull {
			cast := ""
			if typeRef := wireTypeRefOf(member.Child, ctx); typeRef != "" {
				cast = ctx.walker.tsAnn(" as null | " + typeRef)
			}
			code = wrapped("("+accessor+" === null ? null : ", code, ")"+cast, CodeE)
		}
		if slot.Role == slotOptional {
			code = wrapped("("+accessor+" === undefined ? "+slot.Absent+" : ", code, ")", CodeE)
		}
		literal.code(code)
	}
	literal.text("]")
	return literal.done(CodeE)
}

// emitShortTuplePrepareForJsonClone keeps a short value short: a missing optional as `null`, the rest spread in place.
func emitShortTuplePrepareForJsonClone(model wireTupleModel, ctx *EmitContext, v string) RTCode {
	var literal codeBuilder
	literal.text("[")
	slots := 0
	hasOptional := false
	for _, slot := range model.Slots {
		if slots > 0 {
			literal.text(",")
		}
		slots++
		member := slot.Member
		if slot.Role == slotEmpty {
			literal.text("null")
			continue
		}
		if slot.Role == slotRest {
			elemVar := ctx.NextLocalVar("e")
			elem, ok := safeChildCode(member.Child, elemVar, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			elemAnn := ""
			sliceExpr := model.RestSlice(v, member)
			if ctx.walker != nil {
				if resolvedElem := ctx.ResolveRef(member.Child); resolvedElem != nil && resolvedElem.ID != "" {
					elemAnn = ctx.walker.tsAnn(": " + TypeRef(resolvedElem.ID))
					sliceExpr = ctx.walker.tsAnn("(") + sliceExpr + ctx.walker.tsAnn(" as "+TypeRef(resolvedElem.ID)+"[]") + ctx.walker.tsAnn(")")
				}
			}
			literal.text("..." + sliceExpr + ".map(function(" + elemVar + elemAnn + "){return ")
			literal.code(elem)
			literal.text("})")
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
			code = wrapped("("+accessor+" === undefined ? "+slot.Absent+" : ", code, ")", CodeE)
		}
		literal.code(code)
	}
	if slots == 0 {
		return RTCode{Type: CodeS}
	}
	literal.text("]")
	tuple := literal.done(CodeE)
	if hasOptional {
		// A short tuple stays short: the literal holds every declared slot.
		tuple = wrapped(trimTupleFn(ctx)+"(", tuple, ","+v+".length)", CodeE)
	}
	return tuple
}

// trimTupleFn hoists the tail trim once. `pop` allocates nothing: a `.slice` would copy every tuple.
func trimTupleFn(ctx *EmitContext) string {
	const name = "trimTuple"
	if !ctx.HasContextItem(name) {
		ctx.SetContextItem(name, "const "+name+" = function(tuple,length){while(tuple.length>length)tuple.pop();return tuple}")
	}
	return name
}

// restSlicePrepareForJsonClone copies the rest items into their own array, mapped when the element needs work.
func restSlicePrepareForJsonClone(member *reflection.RunType, ctx *EmitContext, v string, skipNull bool) (RTCode, bool) {
	elemAnn := ""
	slice := v + ".slice(" + positionStr(member) + ")"
	if ctx.walker != nil {
		if resolvedElem := ctx.ResolveRef(member.Child); resolvedElem != nil && resolvedElem.ID != "" {
			elemType, sliceType := TypeRef(resolvedElem.ID), TypeRef(resolvedElem.ID)+"[]"
			if skipNull {
				elemType, sliceType = "null | "+elemType, "(null | "+elemType+")[]"
			}
			elemAnn = ctx.walker.tsAnn(": " + elemType)
			slice = ctx.walker.tsAnn("(") + slice + ctx.walker.tsAnn(" as "+sliceType) + ctx.walker.tsAnn(")")
		}
	}
	elemVar := ctx.NextLocalVar("e")
	elem, ok := safeChildCode(member.Child, elemVar, ctx)
	if !ok {
		return RTCode{Type: CodeNS}, false
	}
	if elem.Src() == elemVar {
		return textExpr(slice), true
	}
	if skipNull {
		elem = wrapped(elemVar+" === null ? null : ", elem, "", CodeE)
		if typeRef := wireTypeRefOf(member.Child, ctx); typeRef != "" {
			elem = wrapped(ctx.walker.tsAnn("("), elem, ctx.walker.tsAnn(") as null | "+typeRef), CodeE)
		}
	}
	return wrapped(slice+".map(function("+elemVar+elemAnn+"){return ", elem, "})", CodeE), true
}

// emitIndexSignaturePrepareForJsonClone produces a new object whose values are the child's
// transform over the original ones. Symbol-keyed sigs are skipped, as in every rt fn.
func emitIndexSignaturePrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return ctx.codeForWalker(indexSignaturePrepareForJsonCloneCode(rt, ctx, v))
}

func indexSignaturePrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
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
		return RTCode{Node: textNode("return {}"), Type: CodeRB}
	}
	keyVar := ctx.NextLocalVar("k")
	keyGuard := indexSignatureKeyGuard(rt, ctx, keyVar)
	clone, ok := safeChildCode(rt.Child, indexRead(v, rt, ctx, keyVar), ctx)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	recordAnn := ""
	if wire := wireTypeRefOf(rt.Child, ctx); wire != "" {
		keyType := "string"
		if indexSignatureTier(rt, ctx) == 1 {
			keyType = "number"
		}
		recordAnn = ctx.walker.tsAnn(": {[k: " + keyType + "]: " + wire + "}")
	}
	var body codeBuilder
	body.text("const _r" + recordAnn + " = {};for (const " + keyVar + " in " + v + ") {" + unsafeKeySkip(keyVar))
	if keyGuard != "" {
		// Copy unmatched keys untouched: validation refuses them, not the codec.
		body.text("if (!" + keyGuard + ") {" + rawKeyCopy("_r", v, keyVar, ctx) + " continue;}")
	}
	body.text("_r[" + indexKey(rt, ctx, keyVar) + "] = ")
	body.code(clone)
	body.text(";}return _r")
	return body.done(CodeRB)
}

// emitUnionPrepareForJsonClone is the non-mutating variant of emitUnionPrepareForJsonFlat: it
// produces the same flat-union wire shape, so the result decodes through the flat
// restoreFromJsonMutate, but every clause returns a NEW value and the input is never touched.
func emitUnionPrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	return emitUnionPrepareForJsonCloneLayout(rt, ctx, v, wireUnionOf(rt, ctx, wireKeyed))
}

// emitUnionPrepareForJsonCloneLayout is the encode body over a caller-built layout.
func emitUnionPrepareForJsonCloneLayout(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	return ctx.codeForWalker(unionPrepareForJsonCloneCode(rt, ctx, v, layout))
}

func unionPrepareForJsonCloneCode(rt *reflection.RunType, ctx *EmitContext, v string, layout FlatLayout) RTCode {
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Type: CodeS}
	}
	// All members JSON-identity — the value passes through unchanged; skip the
	// per-member validate-and-return dispatch (see atomicOnlyJsonIdentity).
	if layout.atomicOnlyJsonIdentity() {
		return RTCode{Type: CodeS}
	}

	var body codeBuilder
	clauses := 0
	clause := func(guard string, ret RTCode) {
		if clauses > 0 {
			body.text(" ")
		}
		clauses++
		body.text("if (" + guard + ") ")
		body.code(ret)
	}

	// Class members dispatch by instance identity first, then non-class atomics, then a class
	// structural fallback; each member's clone, built once, is glued into both its arms.
	prologue, arms := layout.atomicEncodeDispatch(v, ctx)
	body.text(prologue)
	retByIndex := make(map[int]RTCode, len(layout.AtomicMembers))
	for _, m := range layout.AtomicMembers {
		var member RTCode
		if m.Resolved != nil && m.Resolved.Kind == reflection.KindNull {
			member = textExpr("null")
		} else {
			memberV := v
			typedArm := m.Resolved != nil && m.Resolved.ID != "" && ctx.walker != nil && ctx.walker.typedEncode()
			if typedArm {
				memberV = ctx.walker.tsAnn("(") + v + ctx.walker.tsAnn(" as "+TypeRef(m.Resolved.ID)+")")
			}
			var ok bool
			member, ok = safeChildCode(m.Ref, memberV, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
		}
		result := member
		if layout.NeedsDiscriminator {
			cast := ""
			if rt != nil && rt.ID != "" && ctx.walker != nil && ctx.walker.typedEncode() {
				cast = ctx.walker.tsAnn(" as " + ctx.wireTypeRef(rt.ID))
			}
			result = wrapped("["+strconv.Itoa(m.OriginalIndex)+",", member, "]"+cast, CodeE)
		}
		ret := wrapped("return ", result, ";", CodeS)
		if layout.classMayWriteNull(m) {
			resVar := ctx.NextLocalVar("cr")
			ret = wrapped("{const "+resVar+" = ", result, ";"+layout.classNullCheck(m, resVar)+"return "+resVar+";}", CodeS)
		}
		retByIndex[m.OriginalIndex] = ret
	}
	for _, arm := range arms {
		clause(arm.Guard, retByIndex[arm.Member.OriginalIndex])
	}

	if len(layout.ObjectMembers) > 0 {
		envelope := func(objLit RTCode) RTCode {
			if !layout.NeedsDiscriminator {
				return objLit
			}
			cast := ""
			if rt != nil && rt.ID != "" && ctx.walker != nil && ctx.walker.typedEncode() {
				cast = ctx.walker.tsAnn(" as " + ctx.wireTypeRef(rt.ID))
			}
			return wrapped("[-1, ", objLit, "]"+cast, CodeE)
		}
		returns := func(objLit RTCode) RTCode {
			return wrapped("return ", objLit, ";", CodeS)
		}
		if ctx.Profile().TypedUnionArms() && layout.typedObjectArms(ctx) {
			// Each member reads through its own T_<member>: an any view of the union is dynamic (typed-union-arms).
			for i := range layout.ObjectMembers {
				member := &layout.ObjectMembers[i]
				objLit, enveloped, ok := mergedObjectPrepareLiteral(v, castTS(member.Resolved, "", v, ctx), layout, member, rt, ctx)
				if !ok {
					return RTCode{Type: CodeNS}
				}
				if !enveloped {
					objLit = envelope(objLit)
				}
				exclusion, _ := layout.atomicExclusion(v)
				discV, typeofV := v, v
				if !isSimpleIdentifier(v) {
					// A cast read like `(v as T_p).next` never narrows on `!== null`, so its tag read takes a TS-only `!`.
					if ctx.Profile().CastsTypeofOperand() {
						typeofV = ctx.walker.tsAnn("(") + v + ctx.walker.tsAnn(" as object | null)")
					}
					if !strings.HasSuffix(TsText(v), "!") {
						discV += ctx.walker.tsAnn("!")
					}
				}
				guard := objectGuardOf(typeofV, v, joinAnd([]string{exclusion, layout.memberDiscTest(discV, i)}))
				clause(guard, returns(objLit))
			}
		} else {
			layout.reportUndiscriminatedScriptcUnion(rt, ctx)
			vObj := v
			if len(layout.ObjectMembers) > 1 && ctx.walker != nil {
				vObj = ctx.walker.tsAnn("(") + v + ctx.walker.tsAnn(" as any)")
			}
			objLit, _, ok := mergedObjectPrepareLiteral(v, vObj, layout, nil, rt, ctx)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			guard := objectGuard(v, "")
			clause(guard, returns(envelope(objLit)))
		}
	}

	errVar := flatUnionEncodeErrorVar(ctx)
	body.text(" throw new Error(" + errVar + ")")
	return body.done(CodeRB)
}

// mergedObjectPrepareLiteral encodes the merged wire object; a member arm keeps merged order to write the same bytes.
// enveloped reports that objLit already carries the `[-1, …]` envelope.
func mergedObjectPrepareLiteral(v, vObj string, layout FlatLayout, member *FlatObject, union *reflection.RunType, ctx *EmitContext) (objLit RTCode, enveloped, ok bool) {
	discAccessor := layout.discAccessor(vObj)
	var props []safePropEmit
	var slots []RTCode
	for _, mp := range layout.MergedProps {
		optional := !mp.Required
		if member != nil {
			declared, required := memberPropDecl(member.Resolved, mp.Name, ctx)
			if !declared {
				continue
			}
			optional = !required
		}
		accessor := propertyAccessor(vObj, mp.Name, mp.IsSafeName)
		valueAccessor := accessor
		if member != nil && optional && ctx.walker != nil {
			// A cast member read never narrows, so the guarded optional value needs a TS-only `!`.
			valueAccessor += ctx.walker.tsAnn("!")
		}
		propCode, ok := emitMergedPropPrepareSafe(mp, valueAccessor, discAccessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}, false, false
		}
		// A foreign-typed value from a stripped member omits the key instead of running the surviving codec (G4).
		presenceGuard := ""
		if mp.HasStrippedCandidate {
			optional = true
			presenceGuard = mergedPropSurvivingGuard(mp, accessor, ctx)
			if member == nil && !layout.PositionalMerged {
				presenceGuard = joinGuards(mergedPropDiscGuard(layout, mp, discAccessor), presenceGuard)
			}
		}
		if layout.PositionalMerged {
			// A positional slot cannot drop its key: a missing or foreign value writes the placeholder.
			// A guarded key is own-enumerable yet maybe `undefined`, so presence tests both.
			present := accessor + " !== undefined"
			if mp.EnumGuard {
				present = propertyIsEnumerableGuard(vObj, mp.Name) + " && " + present
			}
			if presenceGuard != "" {
				present += " && (" + presenceGuard + ")"
			}
			if optional {
				propCode = wrapped("("+present+" ? ", propCode, " : "+mp.Placeholder+")", CodeE)
			}
			slots = append(slots, propCode)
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
		objLit = wrapped("[", joinedCodes(slots, ","), "]", CodeE)
	case layout.hasIndexSignatureMember(ctx):
		objLit = emitMergedObjectOpenClone(layout, vObj, props, ctx)
	case member != nil:
		return memberArmAccumulator(v, layout, props, union, ctx), layout.NeedsDiscriminator, true
	default:
		objLit = buildSafeObjectCloneCode(nil, props, ctx)
		if objLit.Type == CodeRB {
			// A union clause is an expression slot, so a mixed-optionality accumulator block hoists into a context fn.
			objLit = hoistCloneBody(objLit, v, ctx)
		}
	}
	return objLit, false, true
}

// hoistCloneBody prints a self-returning body into a context fn over accessor and returns the call; hoisted bodies stay text.
func hoistCloneBody(body RTCode, accessor string, ctx *EmitContext) RTCode {
	ctx.walker.noteCtxFnBody(body)
	params := ctx.CtxFnParams(accessor)
	return textExpr(ctx.CreateFnInContext(body.Src(), CodeRB, params, params))
}

// mergedPropDiscGuard keeps a key some member declares stripped only on the members whose declaration survives, told
// by the discriminant: the stripped member's wire type lacks the key, yet its value may pass a surviving codec's check.
// Empty when every member writes it or there is no discriminant.
func mergedPropDiscGuard(layout FlatLayout, mp FlatMergedProp, discAccessor string) string {
	if discAccessor == "" {
		return ""
	}
	var checks []string
	for _, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		if len(cand.DiscValues) == 0 {
			return ""
		}
		for _, value := range cand.DiscValues {
			checks = append(checks, discAccessor+" === "+value)
		}
	}
	if len(checks) == 0 || len(checks) == len(layout.ObjectMembers) {
		return ""
	}
	return strings.Join(checks, " || ")
}

// joinGuards ands two boolean guards, either maybe empty.
func joinGuards(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return "(" + a + ") && (" + b + ")"
}

// memberArmAccumulator types `_o` as the merged record so scriptc fills it in place, not copies it (SC6001).
func memberArmAccumulator(v string, layout FlatLayout, props []safePropEmit, union *reflection.RunType, ctx *EmitContext) RTCode {
	wire := ctx.wireTypeRef(union.ID)
	record := wire
	if layout.NeedsDiscriminator {
		record = "Extract<" + wire + ", [-1, unknown]>[1]"
	}
	var builder codeBuilder
	builder.text("const _o" + ctx.walker.tsAnn(": "+record) + "={")
	writeRequiredPropLiteralEntriesCode(&builder, props)
	builder.text("};")
	for _, prop := range props {
		if !prop.optional {
			continue
		}
		builder.text("if (" + prop.presence() + ") " + propertyAccessor("_o", prop.name, prop.isSafeName) + "=")
		builder.code(prop.code)
		builder.text(";")
	}
	if layout.NeedsDiscriminator {
		builder.text("const _r" + ctx.walker.tsAnn(": "+wire) + "=[-1, _o];return _r;")
	} else {
		builder.text("return _o;")
	}
	return hoistCloneBody(builder.done(CodeRB), v, ctx)
}

// emitMergedObjectOpenClone keeps every key as the decoders do: a carve-out union's index signature declares them all.
// The copy skips every declared name so the writes own their slot, a dropped one included (G6).
func emitMergedObjectOpenClone(layout FlatLayout, v string, props []safePropEmit, ctx *EmitContext) RTCode {
	identity := true
	for _, prop := range props {
		if prop.code.Src() != prop.accessor || prop.ownGuard != "" || prop.presenceGuard != "" {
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
		return textExpr(v)
	}
	keyVar := ctx.NextLocalVar("k")
	var body codeBuilder
	body.text("const _r = {};for (const " + keyVar + " in " + v + ") {" + unsafeKeySkip(keyVar))
	body.text(declaredNameSkipCode(dedupSortStrings(declared), keyVar))
	body.text("_r[" + keyVar + "] = " + v + "[" + keyVar + "];}")
	for _, prop := range props {
		if prop.optional {
			body.text("if (" + prop.presence() + ") ")
		}
		body.text("_r[" + quoteJS(prop.name) + "] = ")
		body.code(prop.code)
		body.text(";")
	}
	body.text("return _r")
	return hoistCloneBody(body.done(CodeRB), v, ctx)
}

// emitMergedPropPrepareSafe returns the clone EXPRESSION for one merged property's value, the
// cloning analog of emitMergedPropPrepare. A multi-candidate prop dispatches per candidate, every one returning
// `[subIdx, cloneExpr]` when the prop needs the discriminator.
func emitMergedPropPrepareSafe(mp FlatMergedProp, accessor, discAccessor string, ctx *EmitContext) (RTCode, bool) {
	if len(mp.Candidates) == 1 {
		return safeChildCode(mp.Candidates[0].ChildRef, accessor, ctx)
	}
	transforms := false
	// With a usable discriminant, gate each arm by the discriminant value
	// (stable across round-trip) instead of re-validating the prop value.
	useDisc := discAccessor != "" && mp.hasDiscDispatch()
	var arms []RTCode
	for i, cand := range mp.Candidates {
		if cand.Resolved == nil {
			continue
		}
		candCode, ok := safeChildCode(cand.ChildRef, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}, false
		}
		guard := ""
		if useDisc {
			guard = discCandidateGuard(discAccessor, cand)
		} else {
			validateExpr := unionMemberValidateCheck(cand.Resolved, ctx, accessor)
			guard = validateExpr
			if isObjectLikeKind(cand.Resolved.Kind) {
				guard = objectGuard(accessor, validateExpr)
			}
		}
		if mp.NeedsDiscriminator {
			candCode = wrapped("["+strconv.Itoa(i)+", ", candCode, "]", CodeE)
		}
		transforms = transforms || candCode.Src() != accessor
		arm := wrapped("if ("+guard+") return ", candCode, ";", CodeS)
		if name := mp.nullableClassCandidate(i); name != "" {
			resVar := ctx.NextLocalVar("cr")
			arm = wrapped("if ("+guard+") {const "+resVar+" = ", candCode, ";"+classNullThrow(name, resVar)+"return "+resVar+";}", CodeS)
		}
		arms = append(arms, arm)
	}
	if !transforms {
		return textExpr(accessor), true
	}
	// A positional slot cannot drop its key, so no candidate matching writes the placeholder.
	if mp.Placeholder != "" {
		arms = append(arms, RTCode{Node: textNode("return " + mp.Placeholder + ";"), Type: CodeS})
	}
	// Dispatch arms hoist into a context fn; on the keyed form no candidate matching falls through to undefined.
	return hoistCloneBody(joinedCodes(arms, " "), accessor, ctx), true
}

// Uses for...of instead of Array.from so native scriptc builds compile Map/Set clones.
func emitNativeIterablePrepareForJsonClone(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	innerTypes := iterableInnerTypes(rt, ctx)
	entryVar := ctx.NextLocalVar("e")
	arrVar := ctx.NextLocalVar("a")
	arrAnn := cloneTypeAnn(rt, ctx, ": ")
	allCompat := true
	for _, t := range innerTypes {
		if t == nil {
			continue
		}
		if !isJsonCompatible(t, ctx) || !isExtraProof(t, ctx) {
			allCompat = false
			break
		}
	}
	loopOpen := "const " + arrVar + arrAnn + " = [];for (const " + entryVar + " of " + v + ") " + arrVar + ".push("
	loopClose := ");return " + arrVar
	if allCompat {
		return RTCode{Node: textNode(loopOpen + entryVar + loopClose), Type: CodeRB}
	}
	var entries []RTCode
	for i, innerType := range innerTypes {
		if innerType == nil {
			continue
		}
		accessor := entryVar
		if isMap {
			accessor = entryVar + "[" + strconv.Itoa(i) + "]"
		}
		entry, ok := safeChildCode(innerType, accessor, ctx)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		entries = append(entries, entry)
	}
	var perEntry RTCode
	if isMap {
		perEntry = wrapped("[", joinedCodes(entries, ","), "]", CodeE)
	} else {
		perEntry = entries[0]
	}
	return wrapped(loopOpen, perEntry, loopClose, CodeRB)
}
