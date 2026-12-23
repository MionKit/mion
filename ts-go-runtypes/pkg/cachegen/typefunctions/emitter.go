package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// ArgSpec describes one parameter of the emitted rt function: Key is the conceptual slot ("vλl", "pλth",
// "εrr"), Name the JS identifier in the emitted signature, Default the JS-source default expression.
type ArgSpec struct {
	Key     string
	Name    string
	Default string
}

// Emitter holds one rt function's logic: a new fn is one file with a `switch rt.Kind` in EmitVisitor, a Families row
// and its FamilyOptions, zero Walker edits. No optional methods, so a missing hook fails to compile.
// The Walker runs EmitVisitor, then EmitConstraints, on each inlined node.
type Emitter interface {
	// Args returns the inner function's parameters; the first one is the root frame's accessor.
	Args() []ArgSpec

	// Supports gates only the top level, so the renderer skips rt instead of letting EmitVisitor panic.
	// Children are NOT gated: an unhandled child kind should panic loudly so the bug surfaces at compile time.
	Supports(rt *reflection.RunType) bool

	// IsRTInlined answers whether rt is cheap enough to inline; the walker adds its depth gate, so the root always inlines.
	// Delegate to `DefaultIsRTInlined` (inlining.go) unless the family needs different rules.
	IsRTInlined(ctx *InlineContext) bool

	// EmitVisitor is the family's one kind switch, run once per inlined node.
	// expectedCType is the parent frame's required CodeType; most emitters ignore it, the Walker reconciles.
	EmitVisitor(rt *reflection.RunType, ctx *EmitContext, expectedCType CodeType) RTCode

	// EmitConstraints adds the node's own-value checks (format, contains, patternProperties, propertyNames) to base.
	EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode

	// EmitDependencyCall calls a child's pre-rendered entry, for a child past depth 1 too costly to inline.
	// It hoists the child's `utl.getRT` lookup; a self-recursive call uses neither the lookup nor `.fn`.
	EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node

	// Finalize answers isNoop from the root's value (ValueEmpty: no body), plus the body a noop factory gets instead.
	//
	//   validate: empty / constant true / `return true` → ("return true", true)
	//   validationErrors: empty → ("return er", true)
	//   prepareForJson et al: empty / `return v` → ("return v", true)
	Finalize(root codenode.Value) (noopBody *codenode.Node, isNoop bool)

	// IsNoopType: is rt's entry the family identity? Decided on the type graph, never the emitted text (noop_types.go).
	IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool

	// DiagCodeFor is the family's diagnostic code at a child-position silent-skip slot; "" disables emission there.
	DiagCodeFor(slot DiagSlot) string

	// DiagCodeForLeaf names the code of an alwaysThrow factory's unsupported root leaf.
	// "" keeps the silent skip, the safety net for a future kind with no registered code.
	DiagCodeForLeaf(leaf *reflection.RunType, resolve RefResolver) string

	// DiagLabelForLeaf is the alwaysThrow message argument when the family has its own; "" uses the shared label.
	DiagLabelForLeaf(leaf *reflection.RunType) string

	// EmitCircularGuard is the guard an armed `rejectCircularRefs` entry runs first.
	// JSON composites inline theirs (json_composite.go).
	EmitCircularGuard(ctx *EmitContext, findCycle, skeleton *codenode.Node) *codenode.Node

	// FamilyOptions is what the family's walk reads to pick a variant of its output; the walker copies it once.
	FamilyOptions() FamilyOptions

	// ReturnName is what the walker returns after a statement-shaped body: the first arg, or `er` for validationErrors.
	ReturnName() string
}

// returnsInputNoop is Finalize for the families whose noop returns their input.
func returnsInputNoop(root codenode.Value) (*codenode.Node, bool) {
	if root == codenode.ValueEmpty || root == codenode.ValueReturnsInput {
		input := codenode.Argument("v")
		return codenode.Return(input.Node(), input), true
	}
	return nil, false
}

// EmitContext keeps emitters off the Walker, so the interface stays stable and emitters out of traversal state.
// Its accessor is a snapshot: CompileChild pops back to this frame, so it holds for EmitVisitor and EmitConstraints.
type EmitContext struct {
	accessor *codenode.Accessor
	walker   *Walker
	// formatNode is the node whose format check is being emitted, for the checks that read its item types.
	formatNode *reflection.RunType
	// unionKindsInProgress holds the unions jsonKindsVisitor is laying out, so a recursive one reads its assumed kinds.
	unionKindsInProgress map[string]*unionKindsAssumption
	// unionKindsOuterRead is the lowest nesting depth of an in-progress union read since unionKindsOf reset it.
	// A nested result that read only unions at its own depth or deeper can be memoized.
	unionKindsOuterRead int
}

// Accessor is the value the emitter writes code for.
func (ctx *EmitContext) Accessor() *codenode.Accessor { return ctx.accessor }

func (ctx *EmitContext) formatValidateCheck(rt *reflection.RunType, emitter formats.Emitter, target *codenode.Accessor) *codenode.Node {
	ctx.formatNode = rt
	defer func() { ctx.formatNode = nil }()
	return emitter.EmitValidateCheck(rt.FormatAnnotation, target, ctx)
}

func (ctx *EmitContext) formatValidationErrorsCheck(rt *reflection.RunType, emitter formats.Emitter, path *codenode.Node, errorsArr string) *codenode.Node {
	ctx.formatNode = rt
	defer func() { ctx.formatNode = nil }()
	return emitter.EmitValidationErrorsCheck(rt.FormatAnnotation, ctx.formatValExpr(rt), path, errorsArr, ctx)
}

// CompileChild recurses into rt as a child of the current frame, for collection emitters (object literal,
// union, …) that compose child code into their own snippet.
func (ctx *EmitContext) CompileChild(rt *reflection.RunType, expectedCType CodeType) RTCode {
	return ctx.walker.compileNode(rt, expectedCType)
}

// AsExpression converts a statement / return-block RTCode into a call expression by hoisting the body into a
// factory-local context function (tier 3 of the dispatch ladder, see wrapAsCtxFn); CodeE and empty bodies
// pass through. Used by emitters that must AND-chain onto a base whose kind emits a statement body.
func (ctx *EmitContext) AsExpression(code RTCode) RTCode {
	if code.Type == CodeE || code.IsEmpty() {
		return code
	}
	return ctx.walker.wrapAsCtxFn(code)
}

// IsRoot reports whether the current EmitVisitor call is at the RT function's outermost frame.
func (ctx *EmitContext) IsRoot() bool {
	return ctx.walker != nil && len(ctx.walker.Stack) == 1
}

// InRootTuple reports whether the current node is a member of the tuple at the RT function's outermost frame.
func (ctx *EmitContext) InRootTuple() bool {
	if ctx.walker == nil || len(ctx.walker.Stack) != 2 {
		return false
	}
	root := ctx.walker.Stack[0].RT
	return root != nil && root.Kind == reflection.KindTuple
}

// ParentIsUnion reports whether the immediate parent frame is a union; compileNode resolves refs before
// pushStack, so the parent frame is the real resolved type, never a ref placeholder. Used by
// emitObjectValidate to drop its own `typeof === 'object'` guard as a direct union member, where
// emitUnionValidate's one shared guard already covers the whole OR-chain.
func (ctx *EmitContext) ParentIsUnion() bool {
	if ctx.walker == nil || len(ctx.walker.Stack) < 2 {
		return false
	}
	parent := ctx.walker.Stack[len(ctx.walker.Stack)-2].RT
	return parent != nil && parent.Kind == reflection.KindUnion
}

// HasVariantOption reports whether the current walker is rendering the variant `name`; always false for a
// plain walker. Root-scoped: children dispatch to plain factories, so only the variant root's own emit sees
// `true` and a nested same-kind node renders with the option turned OFF.
func (ctx *EmitContext) HasVariantOption(name string) bool {
	if ctx.walker == nil || ctx.walker.VariantOptions == nil {
		return false
	}
	return ctx.walker.VariantOptions[name]
}

// VariantOptionNames returns the ValidateOptions names in force on the current walker, in DECLARATION
// order, the order Canonical / FnHashFor expect; empty for a plain walker. Walker-scoped like
// HasVariantOption: it is the option set in force over everything this walker inlines, which is what a
// cross-family reference must match (see CrossFamilyVariantHash).
func (ctx *EmitContext) VariantOptionNames() []string {
	if ctx.walker == nil || len(ctx.walker.VariantOptions) == 0 {
		return nil
	}
	var names []string
	for _, opt := range constants.ValidateOptions {
		if ctx.walker.VariantOptions[opt.Name] {
			names = append(names, opt.Name)
		}
	}
	return names
}

// CrossFamilyVariantHash returns the fnHash another family's operation is keyed by UNDER THIS WALKER'S
// VARIANT, so the entry a cross-family reference resolves was compiled with the same options as the body
// referring to it. Reduces to PlainHash on a plain walker.
//
// rejectCircularRefs is deliberately NOT folded in: the armed guard is emitted once at the variant ROOT, so
// at any node the walker inlines the armed fork behaves exactly like the plain one, while the armed ENTRY
// for that node's own type would carry a guard of its own. Naming the plain hash keeps the two in step.
func (ctx *EmitContext) CrossFamilyVariantHash(opName string) string {
	return operations.VariantHash(opName, ctx.VariantOptionNames())
}

// ChecksUnknownKeys: the fused validateStrict / validationErrorsStrict families; object-ish arms splice the check.
// Unlike HasVariantOption, not root-scoped: every child entry shares it, so these are families (validate_strict.go).
func (ctx *EmitContext) ChecksUnknownKeys() bool {
	return ctx.walker != nil && ctx.walker.options.keyCheck == keyCheckAll
}

// keepsNestedNonData: removeUnknownKeys skips a value only when it is itself non-data, and shares one holding
// non-data deeper inside by reference.
func (ctx *EmitContext) keepsNestedNonData() bool {
	return ctx != nil && ctx.walker != nil && ctx.walker.options.keepsNestedNonData
}

// ChecksUnionMemberKeys: each union arm asserts the matched member declares every key (validateUnionKeys families).
// Not root-scoped, like ChecksUnknownKeys: a union dep-called into its own entry reaches the same verdict.
func (ctx *EmitContext) ChecksUnionMemberKeys() bool {
	return ctx.walker != nil && ctx.walker.options.keyCheck == keyCheckUnionMembers
}

// NumberMode returns the numberMode the current variant root is rendering: "typeof" / "notNaN" / "isFinite"
// (default). Root-scoped like HasVariantOption, so nested same-kind nodes render with the default check.
func (ctx *EmitContext) NumberMode() string {
	return constants.NumberModeFromOptions(ctx.HasVariantOption)
}

// ResolveRef dereferences a KindRef for emit decisions that peek at the resolved kind; a non-ref passes through,
// a ref to a missing entry returns nil.
func (ctx *EmitContext) ResolveRef(rt *reflection.RunType) *reflection.RunType {
	resolved := ctx.walker.resolveRef(rt)
	ctx.walker.noteRead(resolved)
	return resolved
}

// NextLocalVar returns a fresh local variable name, so child accessors and result locals never collide
// across nested frames. Prefix convention: "i" for loop counters, "res" for child-result locals.
func (ctx *EmitContext) NextLocalVar(prefix string) string {
	return ctx.walker.nextLocalVar(prefix)
}

// counter allocates a loop's index local.
func (ctx *EmitContext) counter(prefix string) *codenode.Accessor {
	return ctx.counterFrom(prefix, 0)
}

func (ctx *EmitContext) counterFrom(prefix string, start int) *codenode.Accessor {
	return ctx.walker.built(codenode.Counter(ctx.NextLocalVar(prefix), start))
}

// key allocates a for-in loop's key local over of.
func (ctx *EmitContext) key(prefix string, of *codenode.Accessor) *codenode.Accessor {
	return ctx.walker.built(codenode.Key(ctx.NextLocalVar(prefix), of))
}

// element allocates a local holding of or built from it; nil when not known, or bound later (Bind).
func (ctx *EmitContext) element(prefix string, of *codenode.Accessor) *codenode.Accessor {
	return ctx.walker.built(codenode.Element(ctx.NextLocalVar(prefix), of))
}

// SetChildAccessor sets the accessor of the children compiled next, until the next call; nil means the parent's own.
func (ctx *EmitContext) SetChildAccessor(accessor *codenode.Accessor) {
	ctx.walker.setChildAccessor(accessor)
}

func (ctx *EmitContext) utl() *codenode.Accessor {
	return ctx.walker.utl()
}

// pathArgument is the validationErrors walk's runtime path argument.
func (ctx *EmitContext) pathArgument() *codenode.Node {
	return ctx.walker.argument(1).Node()
}

// SetChildSegment is SetChildAccessor for the child's error path segment; only the validationErrors families read it.
func (ctx *EmitContext) SetChildSegment(segment *codenode.Node) {
	ctx.walker.setChildSegment(segment)
}

// AccessPath joins the stack's path segments and extra, outermost first, and counts them; nil lets the caller omit it.
func (ctx *EmitContext) AccessPath(extra *codenode.Node) (*codenode.Node, int) {
	var joined codenode.Builder
	count := 0
	add := func(segment *codenode.Node) {
		if segment == nil {
			return
		}
		if count > 0 {
			joined.Text(",")
		}
		count++
		joined.Node(segment)
	}
	for i := range ctx.walker.Stack {
		add(ctx.walker.Stack[i].segment)
	}
	add(extra)
	return joined.Done(), count
}

// registerRTLookup hoists `const <childID> = utl.getRT('<childID>')` once.
func (ctx *EmitContext) registerRTLookup(childID string) *codenode.Node {
	lookup := ctx.hoisted(childID)
	if lookup == nil {
		sig, known := lookupSignature(childID)
		if known && ctx.walker.Typed && ctx.wireIsNever(KeyTypeID(childID)) {
			sig = sig.neverWire()
		}
		lookup = ctx.hoist(childID, rtLookup(ctx.utl(), ctx.walker.Typed && known, sig, refsOf(KeyTypeID(childID)), childID))
	}
	// recordCrossFamilyDep drops the same-family lookups emitDepCall also sends through here; they stay in RTDependencies.
	ctx.walker.recordCrossFamilyDep(childID)
	return lookup
}

// wireIsNever: no value of typeID is ever written (never itself, or non-data, printed nonDataWire); its function always
// throws, and the caller still hands it the slot it reads, so the lookup takes that input as unknown.
func (ctx *EmitContext) wireIsNever(typeID string) bool {
	if typeID == "" || ctx.walker == nil {
		return false
	}
	rt := ctx.ResolveRef(&reflection.RunType{Kind: reflection.KindRef, ID: typeID})
	return rt != nil && (rt.Kind == reflection.KindNever || nonDataOf(rt, ctx) != reflection.Data)
}

func rtLookup(utl *codenode.Accessor, typed bool, sig tsSignature, refs typeRefs, key string) *codenode.Node {
	if !typed {
		return codenode.Code(utl, ".getRT("+quoteJS(key)+")")
	}
	return codenode.NonNull(codenode.Code(utl, ".getRT", codenode.TypeArguments(sig.fnType(refs)), "("+quoteJS(key)+")"))
}

// emitDepCall calls child childID's precompiled factory; a self-recursive call names the inner declaration directly.
func (ctx *EmitContext) emitDepCall(childID string, args ...any) *codenode.Node {
	var call codenode.Builder
	if childID == ctx.walker.RTFnHash {
		call.Text(ctx.walker.FnName, "(")
	} else {
		call.Add(ctx.registerRTLookup(childID), ".fn(")
	}
	call.Add(args...)
	call.Text(")")
	return call.Done()
}

// emitDepAssign is `v = <call>(v)`, for the families whose child may return a new value.
func (ctx *EmitContext) emitDepAssign(childID string) *codenode.Node {
	v := ctx.Accessor()
	return codenode.Code(v, " = ", ctx.emitDepCall(childID, v))
}

// emitPathTrackedDepCall pushes the pending path segments around the call, so the child's errors get the path prefix.
// A comma-expression fits an expression or a statement slot.
func (ctx *EmitContext) emitPathTrackedDepCall(childID string) *codenode.Node {
	pthArg := ctx.ArgName("pλth")
	call := ctx.emitDepCall(childID, ctx.depValExpr(ctx.Accessor()), ","+pthArg+","+ctx.ArgName("εrr"))
	path, length := ctx.AccessPath(nil)
	if length == 0 {
		return call
	}
	return codenode.Code("("+pthArg+".push(", path, "),", call, ","+popPath(pthArg, length, ",")+")")
}

// popPath unwinds count segments with one pop() each, joined by sep: splice(-N) would allocate the removed items on every call.
func popPath(pthArg string, count int, sep string) string {
	pops := make([]string, count)
	for i := range pops {
		pops[i] = pthArg + ".pop()"
	}
	return strings.Join(pops, sep)
}

// AddPureFnDependency records that the emitted body reaches the pure fn `id` names. The walker forwards
// each dependency to the resolver's integrity check; see Walker.AddPureFnDependency for the contract.
func (ctx *EmitContext) AddPureFnDependency(id string) {
	ctx.walker.AddPureFnDependency(id)
}

// UsePureFn is the ONE way an emitted body references a package-owned pure fn: a raw `utl.getPureFn` string
// records no dependency, so the build-owned import goes missing.
// `id` is a generated purefnids constant, so a moved or renamed built-in fails codegen.
func (ctx *EmitContext) UsePureFn(id string) *codenode.Node {
	ctx.AddPureFnDependency(id)
	alias := pureFnAliasFor(id)
	if fn := ctx.hoisted(alias); fn != nil {
		return fn
	}
	return ctx.hoist(alias, pureFnFetch(ctx.utl(), ctx.walker.Typed, id))
}

// pureFnFetch types the fetch in emitMode ts with the imported entry's same-name type, so scriptc compiles it statically.
func pureFnFetch(utl *codenode.Accessor, typed bool, id string) *codenode.Node {
	var binding *codenode.Node
	if typed {
		binding = codenode.TypeArguments(codenode.WordType(entrymodules.PureFnBinding(id)))
	}
	return tsOnly(typed).nonNull(codenode.Code(utl, ".getPureFn", binding, "(", pureFnId(typed, id), ")"))
}

// pureFnId is id cast to the type a pure fn lookup takes.
func pureFnId(typed bool, id string) *codenode.Node {
	return codenode.Cast(textNode(quoteJS(id)), tsOnly(typed).only(typePureFnId), 0)
}

// DiagSlot identifies a RT-throw / silent-skip site by its semantic shape rather than its per-family code,
// so emit code shared across several emitters still emits its diagnostics under the right per-family prefix.
type DiagSlot string

const (
	// Root-position throw slots — factory throws on call.
	SlotNeverRoot           DiagSlot = "never-root"
	SlotNonSerializableRoot DiagSlot = "ns-root"
	SlotFunctionRoot        DiagSlot = "fn-root"

	// Child-position silent-skip slots — factory degrades.
	SlotFunctionPropDropped DiagSlot = "fn-prop-dropped"
	SlotMethodDropped       DiagSlot = "method-dropped"
	SlotStaticDropped       DiagSlot = "static-dropped"
	SlotSymbolKeyedDropped  DiagSlot = "symbol-keyed-dropped"
	// SlotNonSerializablePropDropped — a property whose VALUE is DataOnly-stripped
	// to `never` was dropped, so `{a: symbol}` behaves as `{}`, matching
	// `DataOnly<{a: symbol}>`. Distinct from SlotSymbolKeyedDropped (a symbol KEY),
	// from SlotFunctionPropDropped, and from the *Root slots (a propagating
	// position). Emitted by strippedPropertyDrop.
	SlotNonSerializablePropDropped DiagSlot = "non-serializable-prop-dropped"
	// SlotUnsafeNamePropDropped — a property DECLARED with a name that is never a
	// property (reflection.UnsafePropertyNames, i.e. `__proto__`) was dropped, so
	// `{a: number, __proto__: string}` behaves as `{a: number}`: the VALUE is fine,
	// the NAME cannot carry data. Every family maps it to the family-agnostic data-proto-property-dropped.
	SlotUnsafeNamePropDropped DiagSlot = "unsafe-name-prop-dropped"
	// SlotUnionMemberDropped — a union member DataOnly strips to `never` was
	// dropped, so the union projects to its data members (DataOnly<Date | symbol>
	// = Date). Emitted from dataOnlyUnionMembers.
	SlotUnionMemberDropped DiagSlot = "union-member-dropped"

	// Advisory slots.
	SlotRootAnyUnknown DiagSlot = "root-any-unknown"
)

// RefResolver follows a ref to its node, so a callable interface behind a ref still reads as a function.
type RefResolver = func(*reflection.RunType) *reflection.RunType

// DiagCodeFor returns the per-family diag code the current emitter registered for slot, or "" when it provides none.
func (ctx *EmitContext) DiagCodeFor(slot DiagSlot) string {
	// A bare probe walker belongs to no family and reports nothing.
	if ctx.walker.Emitter == nil {
		return ""
	}
	return ctx.walker.Emitter.DiagCodeFor(slot)
}

// EmitDiagnosticSlot is the slot-keyed sibling of EmitDiagnostic for silent-skip sites.
func (ctx *EmitContext) EmitDiagnosticSlot(slot DiagSlot, args ...string) {
	code := ctx.DiagCodeFor(slot)
	if code == "" {
		return
	}
	ctx.walker.EmitDiagnostic(code, args...)
}

// EmitDiagnostic surfaces a build-time diagnostic without changing the emitted runtime behavior. Use it at
// silent-skip sites, where the emitter drops a member and the user has no other signal that it is missing.
func (ctx *EmitContext) EmitDiagnostic(code string, args ...string) {
	ctx.walker.EmitDiagnostic(code, args...)
}

// JSEngine returns the JS engine format-pattern checks run on (see formats.EmitContext). Nil when no engine
// is configured, and the format emitters then fail pattern checks closed with format-no-js-runtime.
func (ctx *EmitContext) JSEngine() jsengine.Engine {
	if ctx.walker == nil {
		return nil
	}
	return ctx.walker.JSEngine
}

// Profile answers what the compile target can do; no walker means the js target, untyped.
func (ctx *EmitContext) Profile() target.Profile {
	if ctx.walker == nil {
		return target.Profile{}
	}
	return ctx.walker.Profile
}

// ClassRegistration looks up a class's registration by type id.
func (ctx *EmitContext) ClassRegistration(typeID string) (ClassRegistration, bool) {
	if !ctx.Profile().StaticClassHandlers() {
		return ClassRegistration{}, false
	}
	registration, ok := ctx.walker.ClassRegistrations[typeID]
	return registration, ok
}

// FixedTuples reports the full-length tuple wire scriptc's typed parse reads; off emits the short form.
func (ctx *EmitContext) FixedTuples() bool {
	return ctx.walker != nil && ctx.walker.FixedTuples
}

// TypedInput reports whether this walk compiles a `{typedInput: true}` validator.
func (ctx *EmitContext) TypedInput() bool {
	return ctx.walker != nil && ctx.walker.TypedInput()
}

// depValExpr satisfies noUncheckedIndexedAccess.
func (ctx *EmitContext) depValExpr(v *codenode.Accessor) *codenode.Accessor {
	if ctx.TypedInput() && v.InBrackets() {
		return ctx.nonNull(v)
	}
	return v
}

// declared is local where a loop or a callback names it, `_name` when body never reads it.
func (ctx *EmitContext) declared(local *codenode.Accessor, body *codenode.Node) *codenode.Node {
	if ctx.unread(local, body) {
		return codenode.Unread(local.Node())
	}
	return local.Node()
}

func (ctx *EmitContext) unread(local *codenode.Accessor, body *codenode.Node) bool {
	return bool(ctx.walker.ts()) && !codenode.ReadsLocal(body, local)
}

// AnyType is `any` in typed output, nil in untyped.
func (ctx *EmitContext) AnyType() *codenode.TSType {
	return ctx.walker.ts().only(typeAny)
}

// nonNull asserts a read TypeScript may type as undefined, in typed output, once.
func (ctx *EmitContext) nonNull(v *codenode.Accessor) *codenode.Accessor {
	return v.NonNull(bool(ctx.walker.ts()))
}

// formatValExpr reads a typed format string `as string`: a member read (`v.cc[i0]`) does not narrow a union arm.
func (ctx *EmitContext) formatValExpr(rt *reflection.RunType) *codenode.Accessor {
	if ctx.TypedInput() && rt != nil && rt.Kind == reflection.KindString && rt.FormatAnnotation != nil {
		return ctx.Accessor().As(ctx.walker.ts().only(typeString), 0).View("(", ")")
	}
	return ctx.Accessor()
}

// MaxUnknownKeys is the per-object cap on unknown-key errors, the default when no knob reached this walker.
func (ctx *EmitContext) MaxUnknownKeys() int {
	if ctx.walker == nil || ctx.walker.MaxUnknownKeys <= 0 {
		return constants.DefaultMaxUnknownKeys
	}
	return ctx.walker.MaxUnknownKeys
}

// PatternSampleCount / PatternGenFailure mirror the resolver's pattern
// mockSample auto-generation state — see formats.EmitContext.
func (ctx *EmitContext) PatternSampleCount() int {
	if ctx.walker == nil {
		return 0
	}
	return ctx.walker.PatternSampleCount
}

func (ctx *EmitContext) PatternGenFailure(source, flags string) formats.PatternGenFailure {
	if ctx.walker == nil || ctx.walker.PatternGenFailures == nil {
		return formats.PatternGenFailure{}
	}
	return ctx.walker.PatternGenFailures[source+"\x00"+flags]
}

// ArgName looks up the JS identifier the inner function uses for a conceptual arg slot, via the emitter's
// Args list. Returns "" when the slot isn't declared on this emitter (validate has no "pλth" / "εrr"), so
// callers gating on those slots short-circuit cleanly instead of panicking.
func (ctx *EmitContext) ArgName(key string) string {
	for _, arg := range ctx.walker.Emitter.Args() {
		if arg.Key == key {
			return arg.Name
		}
	}
	return ""
}
