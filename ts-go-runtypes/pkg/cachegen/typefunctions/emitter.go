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
	// Args returns the inner function's parameter list. The first entry's Name is
	// the base value accessor, which the Walker uses as the root frame's Vλl.
	Args() []ArgSpec

	// Supports gates only the top level, so the renderer skips rt instead of letting EmitVisitor panic.
	// Children are NOT gated: an unhandled child kind should panic loudly so the bug surfaces at compile time.
	Supports(rt *reflection.RunType) bool

	// IsRTInlined answers the intrinsic "is rt cheap enough to inline?" question.
	// The walker adds its own depth gate (dependency calls only past depth 1, so
	// the root always inlines).
	//
	// `DefaultIsRTInlined` (inlining.go) is the shared answer every emitter
	// delegates to unless it needs different rules. Per-fn override is CAPABILITY,
	// not policy: share unless you have a concrete reason to diverge.
	IsRTInlined(ctx *InlineContext) bool

	// EmitVisitor is the family's one kind switch, run once per inlined node.
	// expectedCType is the parent frame's required CodeType; most emitters ignore it, the Walker reconciles.
	EmitVisitor(rt *reflection.RunType, ctx *EmitContext, expectedCType CodeType) RTCode

	// EmitConstraints adds the node's own-value checks (format, contains, patternProperties, propertyNames) to base.
	EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode

	// EmitDependencyCall returns the JS expression that invokes a pre-rendered
	// child RT entry, used when the dispatch site finds a child non-inline-cheap
	// past depth 1. The emitter also registers a `const <hash> = utl.getRT('<hash>')`
	// context item so the inner factory's closure resolves the child.
	//
	// A self-recursive call (childID == own hash) emits `<hash>(args)`, a
	// cross-function one `<hash>.fn(args)`.
	EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string

	// Finalize reads the root node's value (ValueEmpty: no body) and answers isNoop, which makes the renderer skip the
	// factory, with the body a noop factory gets instead.
	//
	//   validate: empty / constant true / `return true` → ("return true", true)
	//   validationErrors: empty → ("return er", true)
	//   prepareForJson et al: empty / `return v` → ("return v", true)
	Finalize(root codenode.Value) (noopBody string, isNoop bool)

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
	EmitCircularGuard(fcpAlias, skeletonConst string) string

	// FamilyOptions is what the family's walk reads to pick a variant of its output; the walker copies it once.
	FamilyOptions() FamilyOptions

	// ReturnName is the identifier the walker appends as `… return <ReturnName>`
	// after a statement-shaped body: the first arg's Name for most families, and
	// `er` for validationErrors, whose accumulator is the third arg.
	ReturnName() string
}

// returnsInputNoop is Finalize for the families whose noop returns their input.
func returnsInputNoop(root codenode.Value) (string, bool) {
	if root == codenode.ValueEmpty || root == codenode.ValueReturnsInput {
		return "return v", true
	}
	return "", false
}

// EmitContext keeps emitters off the Walker, so the interface stays stable and emitters out of traversal state.
// Vλl is a snapshot: CompileChild pops back to this frame before returning, so it holds for EmitVisitor and EmitConstraints.
type EmitContext struct {
	Vλl    string
	walker *Walker
	// formatNode is the node whose format check is being emitted, for the checks that read its item types.
	formatNode *reflection.RunType
	// unionKindsInProgress holds the unions jsonKindsVisitor is laying out, so a recursive one reads its assumed kinds.
	unionKindsInProgress map[string]*unionKindsAssumption
	// unionKindsOuterRead is the lowest nesting depth of an in-progress union read since unionKindsOf reset it, so a
	// nested result that read only unions at its own depth or deeper (itself included) can be memoized.
	unionKindsOuterRead int
}

func (ctx *EmitContext) formatValidateCheck(rt *reflection.RunType, emitter formats.Emitter, target string) *codenode.Node {
	ctx.formatNode = rt
	defer func() { ctx.formatNode = nil }()
	if nodeChecks, ok := emitter.(formats.NodeChecks); ok {
		return nodeChecks.EmitValidateCheckNode(rt.FormatAnnotation, target, ctx)
	}
	return textNode(emitter.EmitValidateCheck(rt.FormatAnnotation, target, ctx))
}

func (ctx *EmitContext) formatValidationErrorsCheck(rt *reflection.RunType, emitter formats.Emitter, pathExpr, errorsArr string) *codenode.Node {
	ctx.formatNode = rt
	defer func() { ctx.formatNode = nil }()
	if nodeChecks, ok := emitter.(formats.NodeChecks); ok {
		return nodeChecks.EmitValidationErrorsCheckNode(rt.FormatAnnotation, ctx.formatValExpr(rt), pathExpr, errorsArr, ctx)
	}
	return textNode(emitter.EmitValidationErrorsCheck(rt.FormatAnnotation, ctx.formatValExpr(rt), pathExpr, errorsArr, ctx))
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

// SetChildAccessor records the value-accessor the next pushStack uses as the child's Vλl, for collection
// emitters pointing a child frame at a subscript or property expression instead of the parent's own Vλl.
// The accessor stays attached to the parent frame, so the parent can call it again for its next child.
func (ctx *EmitContext) SetChildAccessor(accessor string) {
	ctx.walker.setChildAccessor(accessor)
}

// SetChildPathLiteral records the path-literal the next pushStack frame inherits. Symmetric with
// SetChildAccessor: collection emitters call it before each CompileChild so the child's PathLiteral names
// the property, tuple index or loop counter it sits at. validationErrors-style emitters build access-path
// arrays from it; validate ignores it.
func (ctx *EmitContext) SetChildPathLiteral(literal string) {
	ctx.walker.setChildPathLiteral(literal)
}

// AccessPathLiteral returns a JS array literal of every non-empty PathLiteral on the current stack, with
// `extra` appended as a trailing segment when non-empty; an empty path returns "" so the caller omits the
// argument. Used by validationErrors emitters to embed the static path segments at error sites.
func (ctx *EmitContext) AccessPathLiteral(extra string) string {
	segments := ctx.walker.accessPath()
	if extra != "" {
		segments = append(segments, extra)
	}
	if len(segments) == 0 {
		return ""
	}
	return "[" + joinArgs(segments) + "]"
}

// AccessPathLength counts the static path segments the current stack contributes, `extra` included when
// non-empty. Sizes the pops (popPath) that unwind the path after a dependency call returns.
func (ctx *EmitContext) AccessPathLength(extra string) int {
	n := len(ctx.walker.accessPath())
	if extra != "" {
		n++
	}
	return n
}

// SetContextItem registers a closure-prologue `const xyz = …;` declaration. WrapClosure emits these before
// the inner function, so they evaluate once per factory call rather than on every validator invocation.
func (ctx *EmitContext) SetContextItem(key, value string) {
	ctx.walker.ContextItems.set(key, value)
}

func (ctx *EmitContext) HasContextItem(key string) bool {
	return ctx.walker.ContextItems.has(key)
}

func (ctx *EmitContext) GetContextItem(key string) (string, bool) {
	return ctx.walker.ContextItems.get(key)
}

// registerRTLookup ensures the closure-prologue `const <childID> = utl.getRT('<childID>')` exists, so the
// inner factory resolves the child RT via the rtUtils singleton. Idempotent via the ordered context set.
func (ctx *EmitContext) registerRTLookup(childID string) {
	if !ctx.HasContextItem(childID) {
		lookupType := KeyLookupType(childID)
		if ctx.wireIsNever(KeyTypeID(childID)) {
			lookupType = NeverWireLookupType(childID)
		}
		ctx.SetContextItem(childID, "const "+childID+" = utl.getRT"+ctx.typeArgs(lookupType)+"("+quoteJS(childID)+")"+ctx.walker.tsAnn("!"))
	}
	// A lookup is cross-family when childID's tag prefix differs from this
	// walker's own InnerPrefix, as when a serializer body resolves a validator
	// entry. recordCrossFamilyDep applies that gate, so the same-family lookups
	// emitDepCall also funnels through here stay in RTDependencies.
	if ctx.walker != nil {
		ctx.walker.recordCrossFamilyDep(childID)
	}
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

// typeArgs spells `<fnType>` as a TS-only type argument list, empty for an unknown type.
func (ctx *EmitContext) typeArgs(fnType string) string {
	if fnType == "" {
		return ""
	}
	return ctx.walker.tsAnn("<" + fnType + ">")
}

// emitDepCall builds the JS expression that invokes child childID's precompiled factory with argsExpr. A
// self-recursive call (childID is this fn's own RTFnHash) calls the inner declaration directly; a
// cross-function one goes through `<childID>.fn(args)` and registers the getRT lookup. A non-empty assignTo
// wraps the result as `<assignTo> = <call>`, for the mutate-in-place families.
func (ctx *EmitContext) emitDepCall(childID, argsExpr, assignTo string) string {
	var call string
	if ctx.walker != nil && childID == ctx.walker.RTFnHash {
		call = ctx.walker.FnName + "(" + argsExpr + ")"
	} else {
		ctx.registerRTLookup(childID)
		call = childID + ".fn(" + argsExpr + ")"
	}
	if assignTo != "" {
		return assignTo + " = " + call
	}
	return call
}

// emitPathTrackedDepCall wraps a dep call in `pth.push(...) , <call> , pth.pop()…` while static path segments
// are pending, so the child's errors get the path prefix. A comma-expression fits an expression or a statement slot.
func (ctx *EmitContext) emitPathTrackedDepCall(childID string) string {
	pthArg := ctx.ArgName("pλth")
	errArg := ctx.ArgName("εrr")
	callCode := ctx.emitDepCall(childID, ctx.depValExpr(ctx.Vλl)+","+pthArg+","+errArg, "")
	pathLit := ctx.AccessPathLiteral("")
	pathLen := ctx.AccessPathLength("")
	if pathLen == 0 {
		return callCode
	}
	pushArgs := pathLit[1 : len(pathLit)-1] // strip `[` … `]` for push(...args)
	return "(" + pthArg + ".push(" + pushArgs + ")," + callCode + "," + popPath(pthArg, pathLen, ",") + ")"
}

// popPath unwinds count segments with one pop() each, joined by sep: splice(-N) would allocate the removed items on every call.
func popPath(pthArg string, count int, sep string) string {
	pops := make([]string, count)
	for i := range pops {
		pops[i] = pthArg + ".pop()"
	}
	return strings.Join(pops, sep)
}

// CreateFnInContext is the EmitContext face of Walker.createFnInContext, for emitters that hand-build
// statement blocks in expression position. See it for the params/args contract.
func (ctx *EmitContext) CreateFnInContext(body string, codeType CodeType, params, args []string) string {
	return ctx.walker.createFnInContext(body, codeType, params, args)
}

// CtxFnParams derives a context function's parameter list for a block emitted against accessor: the
// emitter's Args plus any allocated loop counters free in it (see Walker.ctxFnParamsFor).
func (ctx *EmitContext) CtxFnParams(accessor string) []string {
	return ctx.walker.ctxFnParamsFor(accessor)
}

// AddPureFnDependency records that the emitted body reaches the pure fn `id` names. The walker forwards
// each dependency to the resolver's integrity check; see Walker.AddPureFnDependency for the contract.
func (ctx *EmitContext) AddPureFnDependency(id string) {
	ctx.walker.AddPureFnDependency(id)
}

// UsePureFn is the ONE choke point for referencing a package-owned pure fn from an emitted body: it records
// the dependency (so it rides the entry's SoftDeps / purefn-not-registered check), hoists the deduped
// `const <alias> = utl.getPureFn('<id>')` prologue line, and returns the alias the body calls. A raw
// `utl.getPureFn` string anywhere else is a review smell: a missed dependency becomes a missing import,
// since delivery is build-owned.
//
// `id` comes from the generated purefnids constants, so a built-in that moves or is renamed fails codegen
// rather than emitting a body that reaches nothing.
func (ctx *EmitContext) UsePureFn(id string) string {
	ctx.AddPureFnDependency(id)
	alias := pureFnAliasFor(id)
	if !ctx.HasContextItem(alias) {
		ctx.SetContextItem(alias, "const "+alias+" = "+pureFnFetch(ctx.walker != nil && ctx.walker.Typed, id)+ctx.walker.tsAnn("!"))
	}
	return alias
}

// pureFnFetch types the fetch in emitMode ts with the imported entry's same-name type, so scriptc compiles it statically.
func pureFnFetch(typed bool, id string) string {
	return "utl.getPureFn" + tsAnnIf(typed, "<"+entrymodules.PureFnBinding(id)+">") + "(" + quoteJS(id) + tsAnnIf(typed, " as PureFnId") + ")"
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

// depValExpr asserts indexed elements non-null under typedInput for noUncheckedIndexedAccess.
func (ctx *EmitContext) depValExpr(v string) string {
	if ctx.TypedInput() && strings.HasSuffix(v, "]") {
		return v + ctx.walker.tsAnn("!")
	}
	return v
}

// formatValExpr reads a typed format string `as string`: a member read (`v.cc[i0]`) does not narrow a union arm.
func (ctx *EmitContext) formatValExpr(rt *reflection.RunType) string {
	if ctx.TypedInput() && rt != nil && rt.Kind == reflection.KindString && rt.FormatAnnotation != nil {
		return "(" + ctx.Vλl + ctx.walker.tsAnn(" as string") + ")"
	}
	return ctx.Vλl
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
