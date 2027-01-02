package typefunctions

import (
	"fmt"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// StackItem is one frame per RunType the walker is inside.
// child and childSegment are what the NEXT pushStack gives the child, set by a collection emitter before CompileChild.
// segment is this frame's own, which AccessPath joins across frames.
type StackItem struct {
	accessor     *codenode.Accessor
	RT           *reflection.RunType
	child        *codenode.Accessor
	childSegment *codenode.Node
	segment      *codenode.Node
	// repeatMark is what the frame's RepeatTracker.Open returned.
	repeatMark int
}

// Walker walks a RunType graph and assembles the closure body, one Walker per emitted rt function.
// It owns traversal state and the Emitter the per-fn switch, so a new fn is one new Emitter and no Walker edit.
type Walker struct {
	RootType *reflection.RunType
	// FnName is the inner function's name in the emitted `function <FnName>(<args>){…}`.
	FnName string
	// keyFormats remembers which key types ask something of a key, see checkedKeyFormat.
	keyFormats map[*reflection.RunType]bool
	// RTFnHash is the namespaced JS cache key, so a runtype id can have one entry per rt fn in the global rtFnsCache.
	// A dependency call to it is self-recursive.
	RTFnHash string
	// InnerPrefix is the key prefix of this walker's variant, shared by its children; the renderer sets it after NewWalker.
	InnerPrefix string
	// OverrideOpKey is this family's op key: a child overridden for it is dependency-called to reach its cfn redirect.
	// Empty for a family that is not publicly overridable, and for unit-test walkers.
	OverrideOpKey string
	// RefTable resolves the KindRef sentinels (`{kind: -1, id: "<hash>"}`) every child slot carries in the JSON wire form.
	// May be nil when the graph is fully knotted, as in unit tests.
	RefTable map[string]*reflection.RunType
	// derefFn resolves KindRef sentinels instead of RefTable, for a caller that only has a resolver (AbsentMarker).
	derefFn func(*reflection.RunType) *reflection.RunType
	// wireObjects and wireTuples memoise the wire model per node and form for this walk (wireObjectOf, wireTupleOf).
	wireObjects map[wireObjectKey]wireObjectModel
	// unionKinds memoises a union's JSON kinds per node and form for this walk (unionKindsOf).
	unionKinds unionKindsTable
	wireTuples map[*reflection.RunType]wireTupleModel
	// Emitter supplies the per-fn args, dispatch, and finalize logic.
	Emitter Emitter
	// VariantOptions is the `ValidateOptions` set of THIS walker, one walker per option tuple seen at a call site.
	// Every child entry shares it (InnerPrefix). Empty for the plain entry.
	VariantOptions map[string]bool
	// RejectCircular renders the armed (`{rejectCircularRefs: true}`) variant of a CircularGuarded family.
	// Root-scoped, unlike VariantOptions: only the root body carries the inline guard.
	RejectCircular bool
	// CircularSkeleton is the cycle-capable graph the inline guard walks, nil for an acyclic type, which gets no guard.
	CircularSkeleton *CircularSkeleton
	// options is Emitter.FamilyOptions, copied once by NewWalker; a bare probe walker has none.
	options FamilyOptions
	// accessor is the value the walk is at, dropped after use like a frame's or context's, so no node outlives the walk.
	accessor *codenode.Accessor
	// arguments are the emitter's Args as accessors, built on first use and dropped with the walk's nodes.
	arguments []*codenode.Accessor
	// utlLeaf is the factory's parameter, built on first use and dropped with the walk's nodes.
	utlLeaf *codenode.Accessor
	// nameLeaf is the inner function's name, as utlLeaf is kept.
	nameLeaf *codenode.Node
	// Stack is the live traversal stack, root first.
	Stack []StackItem
	// localVarCounters: one flat counter per prefix is enough, as each EmitVisitor allocates a fixed number of names once.
	localVarCounters map[string]int
	// localVarTypes types locals a hoisted function may take; dropped with the walk's nodes.
	localVarTypes map[string]*codenode.TSType
	// The root's body, the last non-empty frame result; Compile hands it on and drops it.
	result RTCode
	// declarations are the lines hoisted so far; Compile keeps those the body reaches.
	declarations declarations
	// RTDependencies / PureFnDependencies are the functions reached via dependency calls.
	RTDependencies     []string
	PureFnDependencies []protocol.PureFnDep
	// JSEngine mirrors RenderOpts.JSEngine. Nil fails pattern checks closed with format-no-js-runtime.
	JSEngine jsengine.Engine
	// PatternSampleCount / PatternGenFailures mirror RenderOpts, read by the format-sample-generation-failed lane.
	PatternSampleCount int
	PatternGenFailures map[string]formats.PatternGenFailure
	// MaxUnknownKeys mirrors RenderOpts.MaxUnknownKeys, read through EmitContext.MaxUnknownKeys.
	MaxUnknownKeys int
	// ClassRegistrations mirrors RenderOpts.ClassRegistrations, read through EmitContext.ClassRegistration.
	ClassRegistrations map[string]ClassRegistration
	// ClassWires mirrors RenderOpts.ClassWires.
	ClassWires map[string]string
	// FixedTuples mirrors RenderOpts.FixedTuples, read through EmitContext.FixedTuples.
	FixedTuples bool
	// Profile mirrors RenderOpts.Profile, read through EmitContext.Profile.
	Profile target.Profile
	// mergedViews: merged wire record locals; the record marks a member's required prop optional, so reads add `!`.
	mergedViews map[*codenode.Accessor]bool
	// CrossFamilyDeps are lookups of another family's entries (a serializer asks a validator which union member it has).
	// Same-family lookups go to RTDependencies only.
	CrossFamilyDeps []string
	// IsUnsupported latches the first CodeNS for the whole compile, so a droppable member is dropped before it compiles.
	// The renderer then emits an alwaysThrow entry.
	IsUnsupported bool
	// UnsupportedLeaf is the first RunType that returned CodeNS; DiagCodeForLeaf picks the alwaysThrow code from it.
	UnsupportedLeaf *reflection.RunType
	// Typed builds the TS-only nodes (emitMode ts); FamilyTag picks the signature they spell.
	Typed     bool
	FamilyTag string

	// DiagSink receives what EmitDiagnostic records, one slice per dispatch; nil when the caller wants no diagnostics.
	DiagSink *[]diagnostics.Diagnostic
	// rootProvenance is every marker call site that REACHES the root, by name or as a member; each site gets one report.
	rootProvenance []diagnostics.Site
	// rootedProvenance is the sites that NAMED this type: ScopeRoot's "always fails" is false where it is only contained.
	rootedProvenance []diagnostics.Site
	// diagSeen keys on code AND args: a repeated leaf reports once, two members dropped under one code each report.
	diagSeen map[string]bool
	// findings lists every distinct diagnostic of this walk, including those with no call site to report at.
	findings []diskcache.CachedDiagnostic
	// elidedDependencies are the external children the noop gate left out of the body, namespaced like RTDependencies.
	elidedDependencies []string
	// readNodes is every node the walk pushed or an emitter resolved, in first-read order; persisted as NodeRefs.
	readNodes   []*reflection.RunType
	readNodeIDs map[string]bool

	// facts memoizes the subtree predicates, nil in unit-test walkers. Every family render of a dispatch can share it:
	// a predicate depends only on the node's reachable subgraph, not on emitter or parent.
	facts *FactsTable
	// inlineCtx is reused: IsRTInlined completes before any child dispatch runs.
	inlineCtx InlineContext
	// repeats sends a large type this body would hold twice to a function of its own (compileEntry).
	repeats *reflection.RepeatTracker
	// ctxPool recycles EmitContexts. A parent's stays checked out while its children compile, so none aliases a live frame.
	ctxPool []*EmitContext
	// disableNoopElision is test-only: the predicate↔emit agreement harness compiles its ground truth without the noop gate.
	disableNoopElision bool
	// proof is what the parents of the node being compiled have tested (EmitContext.proving).
	proof proven
	// shared are the properties the members of the union being compiled have in common (EmitContext.sharing).
	shared *sharedProps
	// mock is what the user's `values` can hold for the node being compiled; only the mock family sets it.
	mock *mockPart
}

// factKind enumerates the memoized canonical-node predicates.
type factKind int

const (
	factJsonCompat factKind = iota
	factExtraProof
	factNoopPrepareJson
	factNoopRestoreJson
	factNoDroppedKey
	factNoopRestoreJsonSafe
	factNoopFormatTransform
	factNoopCompactFromJson
	factNoopRemoveUnknownKeys
	factRestoreKeyGuard
	factMockLoop
	factMockImpossible
	// factMayDropKey is keyed by the ids of a pair.
	factMayDropKey
	factCount
)

// FactsTable memoizes the canonical-node subtree predicates, one bool verdict per (fact, node ID). Only
// COMPLETED top-level walks are stored, because an intermediate node's in-walk value can depend on a
// cycle-back assumption for an ancestor still on the stack. A stored verdict is context-free: the predicate
// names the node's full reachable set, which is the same whichever parent asked. One per dispatch.
type FactsTable struct {
	verdicts [factCount]map[string]bool
	holds    reflection.HoldsMemo
}

// NewFactsTable returns an empty predicate memo.
func NewFactsTable() *FactsTable {
	table := &FactsTable{}
	for i := range table.verdicts {
		table.verdicts[i] = map[string]bool{}
	}
	return table
}

// Merge folds other's verdicts into table, for the parallel render path where each family memoizes in its
// own shard and the dispatcher merges after the join. A verdict is a pure function of the canonical node, so
// a key present in both shards carries the same value and the union is conflict-free. Nil-safe on both sides.
func (table *FactsTable) Merge(other *FactsTable) {
	if table == nil || other == nil {
		return
	}
	for kind := range other.verdicts {
		for id, verdict := range other.verdicts[kind] {
			table.verdicts[kind][id] = verdict
		}
	}
}

func (w *Walker) factsLookup(kind factKind, id string) (verdict bool, known bool) {
	if w == nil || w.facts == nil {
		return false, false
	}
	verdict, known = w.facts.verdicts[kind][id]
	return verdict, known
}

// factsKnown is factsLookup for a check walk's pre-answer: an ID-less node has no memo entry.
func (w *Walker) factsKnown(kind factKind, rt *reflection.RunType) (verdict bool, known bool) {
	if rt.ID == "" {
		return false, false
	}
	return w.factsLookup(kind, rt.ID)
}

// strippedOrMemo is the shared check pre-answer: a stripped non-data member is false, else the memo.
func strippedOrMemo(ctx *EmitContext, kind factKind, rt *reflection.RunType) (verdict bool, known bool) {
	if isStrippedUnionMember(rt, ctx) {
		return false, true
	}
	return ctx.walker.factsKnown(kind, rt)
}

func (w *Walker) factsStore(kind factKind, id string, verdict bool) {
	if w == nil || w.facts == nil {
		return
	}
	w.facts.verdicts[kind][id] = verdict
}

func (w *Walker) getEmitContext(accessor *codenode.Accessor) *EmitContext {
	if n := len(w.ctxPool); n > 0 {
		ctx := w.ctxPool[n-1]
		w.ctxPool = w.ctxPool[:n-1]
		ctx.accessor = accessor
		return ctx
	}
	return &EmitContext{accessor: accessor, walker: w}
}

func (w *Walker) putEmitContext(ctx *EmitContext) {
	ctx.accessor = nil
	w.ctxPool = append(w.ctxPool, ctx)
}

// memberLabel identifies a member-shaped RunType, falling back to "<anonymous>" for the rare
// anonymous-callable case that carries no Name.
func memberLabel(rt *reflection.RunType) string {
	if rt == nil || rt.Name == "" {
		return "<anonymous>"
	}
	return reflection.SymbolKeyLabel(rt.Name)
}

// EmitDiagnostic records a finding once per walk, even with no site to report at; args fill the JS catalog template.
func (w *Walker) EmitDiagnostic(code string, args ...string) {
	if w.DiagSink == nil {
		return
	}
	seenKey := code + "\x00" + strings.Join(args, "\x00")
	if w.diagSeen[seenKey] {
		return
	}
	if w.diagSeen == nil {
		w.diagSeen = map[string]bool{}
	}
	w.diagSeen[seenKey] = true
	w.findings = append(w.findings, diskcache.CachedDiagnostic{Code: code, Args: append([]string(nil), args...)})
	// Only the sites that named this type; ReportReachedFindings serves those whose function reaches the entry.
	for _, site := range w.rootedProvenance {
		*w.DiagSink = append(*w.DiagSink, diagnostics.New(code, site, args...))
	}
}

// throwProvenance is the site an alwaysThrow entry names in its runtime message: the site that NAMED the
// type is the one the author can act on, and a child entry nothing named falls back to whatever reaches it.
func (w *Walker) throwProvenance() []diagnostics.Site {
	if len(w.rootedProvenance) > 0 {
		return w.rootedProvenance
	}
	return w.rootProvenance
}

func NewWalker(rt *reflection.RunType, fnName string, emitter Emitter) *Walker {
	args := emitter.Args()
	if len(args) == 0 {
		panic("typefns: emitter returned empty Args()")
	}
	// fnName is `<innerPrefix><rt.ID>`, so as RTFnHash it matches the factory registration key.
	rtFnHash := ""
	if rt != nil {
		rtFnHash = fnName
	}
	walker := &Walker{
		RootType:           rt,
		FnName:             fnName,
		RTFnHash:           rtFnHash,
		Emitter:            emitter,
		options:            emitter.FamilyOptions(),
		RTDependencies:     []string{},
		PureFnDependencies: []protocol.PureFnDep{},
		CrossFamilyDeps:    []string{},
		localVarCounters:   map[string]int{},
		repeats:            reflection.NewRepeatTracker(nil),
	}
	walker.accessor = walker.argument(0)
	return walker
}

// nextLocalVar numbers each prefix separately, so one EmitVisitor can allocate both `i0` and `res0`.
func (w *Walker) nextLocalVar(prefix string) string {
	count := w.localVarCounters[prefix]
	w.localVarCounters[prefix] = count + 1
	return prefix + strconv.Itoa(count)
}

func (w *Walker) built(local *codenode.Accessor) *codenode.Accessor {
	if localHook != nil {
		localHook(w, local)
	}
	return local
}

func (w *Walker) setLocalType(name string, tsType *codenode.TSType) {
	if w == nil || name == "" || tsType == nil {
		return
	}
	if w.localVarTypes == nil {
		w.localVarTypes = map[string]*codenode.TSType{}
	}
	w.localVarTypes[name] = tsType
}

// argument is the emitter's Args()[i].
func (w *Walker) argument(i int) *codenode.Accessor {
	if len(w.arguments) == 0 {
		w.arguments = make([]*codenode.Accessor, len(w.Emitter.Args()))
	}
	if w.arguments[i] == nil {
		w.arguments[i] = codenode.Argument(w.Emitter.Args()[i].Name)
	}
	return w.arguments[i]
}

// utl is the factory's parameter: every read of it is this leaf, never text.
func (w *Walker) utl() *codenode.Accessor {
	if w.utlLeaf == nil {
		w.utlLeaf = newUtl()
	}
	return w.utlLeaf
}

// fnName is the inner function's name: every call to itself is this leaf, never text.
func (w *Walker) fnName() *codenode.Node {
	if w.nameLeaf == nil {
		w.nameLeaf = codenode.FunctionName(w.FnName)
	}
	return w.nameLeaf
}

// setChildAccessor persists on the caller's frame until the next call.
func (w *Walker) setChildAccessor(child *codenode.Accessor) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].child = child
}

// setChildSegment is setChildAccessor for the path segment.
func (w *Walker) setChildSegment(segment *codenode.Node) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].childSegment = segment
}

// AddPureFnDependency records a pure-fn id the emitted RT function will reach via `utl.getPureFn(<id>)`.
// Idempotent.
//
// Recording is O(1) with no source-file walk; the deps ride the wire for the module emitter. At render time
// the resolver cross-checks each against the program-wide registration set, so a dep that never registered
// is purefn-not-registered at build time instead of a `utl.getPureFn` throw at runtime.
func (w *Walker) AddPureFnDependency(id string) {
	for _, dep := range w.PureFnDependencies {
		if dep.ID == id {
			return
		}
	}
	w.PureFnDependencies = append(w.PureFnDependencies, protocol.PureFnDep{ID: id})
}

// UpdateDependencies records childHash as a rt dependency unless it's a noop or already tracked, so the
// entry's `rtDependencies` slot reflects every nested validator the body reaches.
func (w *Walker) UpdateDependencies(childHash string, childIsNoop bool) {
	if childIsNoop {
		return
	}
	for _, existing := range w.RTDependencies {
		if existing == childHash {
			return
		}
	}
	w.RTDependencies = append(w.RTDependencies, childHash)
}

// recordCrossFamilyDep records childID as a cross-family lookup edge, deduped. registerRTLookup funnels same-family dep
// calls here too, so the prefix gate separates the two; a unit-test walker (InnerPrefix "") records nothing.
func (w *Walker) recordCrossFamilyDep(childID string) {
	if w.InnerPrefix == "" || strings.HasPrefix(childID, w.InnerPrefix) {
		return
	}
	for _, existing := range w.CrossFamilyDeps {
		if existing == childID {
			return
		}
	}
	w.CrossFamilyDeps = append(w.CrossFamilyDeps, childID)
}

// compiledFn is what one Compile leaves: the walker keeps no node.
type compiledFn struct {
	// inner is `function <FnName>(<args>){…}`.
	inner *codenode.Node
	// utl is the leaf the code reads the factory's parameter through.
	utl *codenode.Accessor
	// declarations are the hoisted lines inner reaches, in registration order.
	declarations []*codenode.Node
	isNoop       bool
	// isUnsupported: a kind with no emit; the runtime cache miss falls through to createValidateFn's no-rt fallback.
	isUnsupported bool
}

func (w *Walker) Compile() compiledFn {
	w.compileNode(w.RootType, CodeE)
	defer w.dropNodes()
	body := w.result.Node
	if w.IsUnsupported {
		return compiledFn{isUnsupported: true}
	}
	noopBody, isNoop := w.Emitter.Finalize(body.Value(), w.returned())
	if isNoop {
		body = noopBody
	}
	// The cycle guard runs before the real body, so the finalized body is never an identity noop.
	if w.RejectCircular && w.CircularSkeleton != nil {
		body = codenode.Join([]*codenode.Node{w.circularGuard(), body}, "")
		isNoop = false
	}
	reached := codenode.Reached(w.declarations.ordered, body)
	w.dropLeftOutDependencies(reached)
	lines := make([]*codenode.Node, len(reached))
	for i, declaration := range reached {
		lines[i] = declaration.Node()
	}
	inner := codenode.Function(codenode.FunctionCode{Name: w.fnName(), Params: w.innerParams(), Result: w.innerResultType(), Body: body})
	return compiledFn{inner: inner, utl: w.utl(), declarations: lines, isNoop: isNoop}
}

// dropLeftOutDependencies keeps a dependency with no hoisted line: a self-call has none.
func (w *Walker) dropLeftOutDependencies(reached []*codenode.Declaration) {
	if len(reached) == len(w.declarations.ordered) {
		return
	}
	leftOut := make(map[string]bool, len(w.declarations.ordered)-len(reached))
	kept := reached
	for _, declaration := range w.declarations.ordered {
		if len(kept) > 0 && kept[0] == declaration {
			kept = kept[1:]
			continue
		}
		leftOut[declaration.Name()] = true
		if leftOutLineHook != nil {
			leftOutLineHook(w, declaration)
		}
	}
	isLeftOut := func(childID string) bool { return leftOut[childID] }
	w.RTDependencies = slices.DeleteFunc(w.RTDependencies, isLeftOut)
	w.CrossFamilyDeps = slices.DeleteFunc(w.CrossFamilyDeps, isLeftOut)
	w.PureFnDependencies = slices.DeleteFunc(w.PureFnDependencies, func(dep protocol.PureFnDep) bool { return leftOut[pureFnAliasFor(dep.ID)] })
}

// dropNodes frees what the walk built and nothing prints, even while the walker lives on.
func (w *Walker) dropNodes() {
	w.result = RTCode{}
	w.declarations = declarations{}
	w.localVarTypes = nil
	w.arguments = nil
	w.mock = nil
	w.utlLeaf = nil
	w.nameLeaf = nil
	w.accessor = nil
	w.proof = proven{}
}

// framePopHook lets the tree check see each frame result; nil in production.
var framePopHook func(walker *Walker, frame *codenode.Node)

// headReadHook lets the tree check test each return true head read against the print; nil in production.
var headReadHook func(walker *Walker, block *codenode.Node)

// frameDropHook lets the tree check see each frame result a parent answered for without printing; nil in production.
var frameDropHook func(walker *Walker, frame *codenode.Node)

// leftOutLineHook lets the tree check know each hoisted line no code reads; nil in production.
var leftOutLineHook func(walker *Walker, line *codenode.Declaration)

// localHook lets the tree check know every accessor local the walk allocates; nil in production.
var localHook func(walker *Walker, local *codenode.Accessor)

// identityReadHook lets the tree check test each identity read against the print; nil in production.
var identityReadHook func(walker *Walker, code *codenode.Node, accessor *codenode.Accessor)

// circularSkeletonConst names the closure-hoisted skeleton the guard walks.
const circularSkeletonConst = "cyP"

func circularSkeletonLine(ts tsOnly, literal string) *codenode.Declaration {
	return codenode.Const(circularSkeletonConst, textNode(literal)).Typed(ts.only(typeAny))
}

// noCircularGuard: rejectCircularRefs arms only CircularGuarded operations (validate, validationErrors, parse).
const noCircularGuard = "typefns: this family has no circular guard: rejectCircularRefs arms only CircularGuarded operations"

func (PrepareForJsonEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RestoreFromJsonEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (PrepareForJsonCloneEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RestoreFromJsonCloneEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (CompactForJsonEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (CompactFromJsonEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RemoveUnknownKeysEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (FormatTransformEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (JsonSchemaDocEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (ClassSerializerRegEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (MockEmitter) EmitCircularGuard(_ *EmitContext, _, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}

func (w *Walker) circularGuard() *codenode.Node {
	ctx := w.getEmitContext(w.accessor)
	defer w.putEmitContext(ctx)
	findCycle := ctx.UsePureFn(purefnids.FindCycle)
	return w.Emitter.EmitCircularGuard(ctx, findCycle, w.declarations.add(circularSkeletonLine(w.ts(), w.CircularSkeleton.JSLiteral())).Reference())
}

// compileNode resolves KindRef sentinels against w.RefTable before pushStack, so the kind switch never sees a placeholder.
// Once w.IsUnsupported is set it returns CodeNS, so parents propagate the sentinel and nothing more is emitted under it.
func (w *Walker) compileNode(rt *reflection.RunType, expectedCType CodeType) RTCode {
	if w.IsUnsupported {
		return RTCode{Type: CodeNS}
	}
	if rt == nil {
		return RTCode{Type: expectedCType}
	}
	rt = w.resolveRef(rt)
	if rt == nil {
		return RTCode{Type: expectedCType}
	}
	w.pushStack(rt)
	// An expression child may be hoisted into a function printed before its parent's tests.
	proof := w.proof
	if expectedCType != CodeS {
		w.proof = proven{}
	}
	defer func() { w.proof = proof }()
	var jc RTCode
	if w.refusesAllSkipped(rt) {
		jc = RTCode{Type: CodeNS}
	} else {
		jc = w.dispatch(rt, expectedCType)
	}
	if jc.Type == CodeNS {
		// First unsupported leaf wins: the renderer derives its per-family diag
		// code from it, and the latch short-circuits later CompileChild calls.
		if w.UnsupportedLeaf == nil {
			w.UnsupportedLeaf = rt
		}
		w.IsUnsupported = true
		w.popStack(jc)
		return jc
	}
	if !jc.IsEmpty() {
		jc = w.handleCodeInterpolation(jc, expectedCType)
	}
	w.popStack(jc)
	return jc
}

// refusesAllSkipped: an all-skipped node that cannot drop (root, array item, Map value) throws its family's root code.
// A property or union arm holding one drops it first (strippedPropertyDrop, dataOnlyUnionMembers).
//
//mion:kind-subset
func (w *Walker) refusesAllSkipped(rt *reflection.RunType) bool {
	switch rt.Kind {
	case reflection.KindUnion, reflection.KindObjectLiteral, reflection.KindClass:
	default:
		return false
	}
	// removeUnknownKeys keeps what holds non-data inside, so it never refuses an all-skipped node.
	if w.options.keepsNestedNonData || reflection.ValueNonData(rt, w.resolveRef) != reflection.NonDataAllSkipped {
		return false
	}
	if w.options.carriesJson {
		ctx := w.getEmitContext(w.accessor)
		defer w.putEmitContext(ctx)
		if handlerOwnsWire(rt, ctx) {
			return false
		}
	}
	return w.Emitter.DiagCodeForLeaf(rt, w.resolveRef) != ""
}

// resolveRef dereferences KindRef sentinels via the walker's RefTable; a non-ref passes through unchanged.
// A ref with no matching entry returns nil so the caller can short-circuit: that is a dangling cache
// reference, treated as a noop here and left for a higher level to surface.
func (w *Walker) resolveRef(rt *reflection.RunType) *reflection.RunType {
	if rt == nil || rt.Kind != reflection.KindRef {
		return rt
	}
	if w.derefFn != nil {
		return w.derefFn(rt)
	}
	if w.RefTable == nil {
		return nil
	}
	return w.RefTable[rt.ID]
}

// shouldDependOnChild keeps root inline so the factory has a body; root overrides redirect in renderEntry.
// An armed root calls its plain entry, the redirect, after the cycle check.
// inlineWouldCycle catches unflagged wrapper cycles (e.g. U | undefined).
func (w *Walker) shouldDependOnChild(rt *reflection.RunType) (shouldDepend, overrideChild bool) {
	w.inlineCtx.RT = rt
	overrideChild = (len(w.Stack) > 1 || w.RejectCircular) && w.hasOverride(rt)
	outside := w.inlineWouldCycle(rt.ID) || !w.inlinesShared(rt) && (!w.Emitter.IsRTInlined(&w.inlineCtx) || w.repeats.MustRefer(rt.ID))
	return overrideChild || outside && len(w.Stack) > 1, overrideChild
}

// hasOverride: the user wrote this family's function for rt.
func (w *Walker) hasOverride(rt *reflection.RunType) bool {
	return w.OverrideOpKey != "" && rt.Overrides[w.OverrideOpKey] != ""
}

// childID is the JS cache key of a child's own function (InnerPrefix is empty in unit-test walkers).
func (w *Walker) childID(rt *reflection.RunType) string {
	return w.InnerPrefix + rt.ID
}

func (w *Walker) dispatch(rt *reflection.RunType, expectedCType CodeType) RTCode {
	shouldDepend, overrideChild := w.shouldDependOnChild(rt)
	if shouldDepend {
		// Unsupported children have no factory; returning noop avoids dangling-dep cascade-removal of the parent.
		if !w.Emitter.Supports(rt) {
			return RTCode{Type: expectedCType}
		}
		// A child proven to be the family identity composes as empty code, which also folds circular identity bodies.
		// An override child skips the gate: its body is the user's contract, not the structural identity.
		if !overrideChild && !w.disableNoopElision {
			emitCtx := w.getEmitContext(w.accessor)
			childIsNoop := w.Emitter.IsNoopType(rt, emitCtx)
			w.putEmitContext(emitCtx)
			if childIsNoop {
				// Kept so the collect still renders the child and its findings reach the site.
				if elidedID := w.childID(rt); !slices.Contains(w.elidedDependencies, elidedID) {
					w.elidedDependencies = append(w.elidedDependencies, elidedID)
				}
				return RTCode{Type: expectedCType}
			}
		}
		childID := w.childID(rt)
		emitCtx := w.getEmitContext(w.accessor)
		callCode := w.Emitter.EmitDependencyCall(rt, childID, emitCtx)
		// Child isn't compiled yet so pass false; module.go's dangling-dep cascade drops missing factories.
		w.UpdateDependencies(childID, false)
		if w.options.prefixesDepPath {
			withPath := wrapDepCallPath(emitCtx, callCode, emitCtx.TypedInput())
			w.putEmitContext(emitCtx)
			return withPath
		}
		w.putEmitContext(emitCtx)
		return RTCode{Node: callCode, Type: CodeE}
	}
	emitCtx := w.getEmitContext(w.accessor)
	if w.options.dropsUndeclaredKeys {
		reportUnreachableMinimum(rt, emitCtx)
	}
	var result RTCode
	// Read per node: the loose fallback turns the typed option off for the subtree it renders plain.
	switch typed := w.TypedInput(); {
	case typed && w.options.typedWire == typedWireParse:
		result = emitTypedWireParse(rt, emitCtx)
	case typed && w.options.typedWire == typedWireRestore:
		result = typedWireRestoreVisitor(rt, emitCtx, emitCtx.Accessor())
	default:
		result = w.Emitter.EmitConstraints(rt, emitCtx, w.Emitter.EmitVisitor(rt, emitCtx, expectedCType))
	}
	w.putEmitContext(emitCtx)
	return result
}

// inlineWouldCycle reports whether id already sits on the walk stack BELOW the current frame (compileNode
// pushes the node before dispatching). A revisit means inlining would expand the cycle forever, so dispatch
// goes external instead, which resolves as a self-call when the revisited node is this walker's own root.
func (w *Walker) inlineWouldCycle(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(w.Stack)-1; i++ {
		if w.Stack[i].RT != nil && w.Stack[i].RT.ID == id {
			return true
		}
	}
	return false
}

func (w *Walker) pushStack(newChild *reflection.RunType) {
	if len(w.Stack) == 0 && newChild != w.RootType {
		panic("typefns: rootType must be the first item pushed onto the stack")
	}
	w.accessor = w.nextAccessor()
	w.noteRead(newChild)
	var segment *codenode.Node
	if len(w.Stack) > 0 {
		segment = w.Stack[len(w.Stack)-1].childSegment
	}
	w.Stack = append(w.Stack, StackItem{accessor: w.accessor, RT: newChild, segment: segment, repeatMark: w.repeats.Open()})
}

// noteRead records a node whose id or TypeName the emitted text may spell; a synthetic node outside RefTable
// (a pattern key slot) has neither; its parent and value are recorded.
func (w *Walker) noteRead(node *reflection.RunType) {
	if node == nil || w.RefTable[node.ID] == nil || w.readNodeIDs[node.ID] {
		return
	}
	if w.readNodeIDs == nil {
		w.readNodeIDs = map[string]bool{}
	}
	w.readNodeIDs[node.ID] = true
	w.readNodes = append(w.readNodes, node)
}

// popStack keeps the last non-empty code, the root's, as the body.
// The popped slot is emptied: the array behind Stack outlives the walk.
func (w *Walker) popStack(result RTCode) {
	if !result.IsEmpty() {
		w.result = result
		if framePopHook != nil {
			framePopHook(w, result.Node)
		}
	}
	if len(w.Stack) == 0 {
		return
	}
	if frame := w.Stack[len(w.Stack)-1]; frame.RT != nil {
		w.repeats.Close(frame.RT.ID, frame.repeatMark)
	}
	w.Stack[len(w.Stack)-1] = StackItem{}
	w.Stack = w.Stack[:len(w.Stack)-1]
	if parent := w.peekStack(); parent != nil {
		w.accessor = parent.accessor
	} else {
		w.accessor = w.argument(0)
	}
}

// inlineFrame serves a typed-wire walk that composes the child's code itself.
func (w *Walker) inlineFrame(child *reflection.RunType, visit func()) {
	w.pushStack(child)
	visit()
	w.popStack(RTCode{})
}

// looseFrame renders emit as the plain variant over the `any` local tmp.
func (w *Walker) looseFrame(tmp *codenode.Accessor, emit func() RTCode) RTCode {
	previous, previousFrame, typed := w.accessor, (*codenode.Accessor)(nil), w.TypedInput()
	w.accessor = tmp
	if frame := w.peekStack(); frame != nil {
		previousFrame, frame.accessor = frame.accessor, w.accessor
	}
	if typed {
		w.VariantOptions[constants.TypedInputOption] = false
	}
	result := emit()
	w.accessor = previous
	// Read again after emit: a push inside it can move Stack to a new array.
	if frame := w.peekStack(); frame != nil {
		frame.accessor = previousFrame
	}
	if typed {
		w.VariantOptions[constants.TypedInputOption] = true
	}
	// The parent lists a loose result untrimmed, as it lists a frame result, so the tree check sees it as one.
	if framePopHook != nil && !result.IsEmpty() {
		framePopHook(w, result.Node)
	}
	return result
}

func (w *Walker) peekStack() *StackItem {
	if len(w.Stack) == 0 {
		return nil
	}
	return &w.Stack[len(w.Stack)-1]
}

func (w *Walker) nextAccessor() *codenode.Accessor {
	if len(w.Stack) == 0 {
		return w.argument(0)
	}
	parent := &w.Stack[len(w.Stack)-1]
	if parent.child != nil {
		return parent.child
	}
	return parent.accessor
}

// TypedInput reports whether this walk compiles a `{typedInput: true}` validator.
func (w *Walker) TypedInput() bool {
	return w != nil && w.VariantOptions[constants.TypedInputOption]
}

// useLooseInner is true when the inner body uses dynamic guards or for-in copies TS/scriptc cannot type statically.
func (w *Walker) useLooseInner() bool {
	if w.RootType == nil {
		return false
	}
	// Short tuples keep a variadic wire (`[A, ...B[]]`), which scriptc cannot compile as a value.
	spreadWire := untypedSpreadWire(w.Profile, w.FixedTuples, w.RootType, w.RefTable)
	switch w.options.typedBody {
	case typedBodyWire:
		if spreadWire || (w.RootType.Kind == reflection.KindUnion && !w.typedUnionArmsRoot()) || w.hasReachableNode(func(node *reflection.RunType) bool {
			return looseIndexSig(w.Profile, node, w.resolveRef) || w.compactObjectUnion(node) || w.registrySerializedClass(node)
		}) {
			return true
		}
	case typedBodyValue:
		if (w.RootType.Kind == reflection.KindUnion && !w.Profile.TypedUnionArms()) || w.hasReachableNode(func(node *reflection.RunType) bool {
			// data-only-values: the typed body drops non-data members.
			if w.Profile.DataOnlyValues() {
				return looseIndexSig(w.Profile, node, w.resolveRef)
			}
			return node.Kind == reflection.KindIndexSignature ||
				node.SubKind == reflection.SubKindMap ||
				node.SubKind == reflection.SubKindSet ||
				node.Kind == reflection.KindClass ||
				((node.Kind == reflection.KindProperty || node.Kind == reflection.KindPropertySignature) && (node.Optional || node.NonEnumerable)) ||
				reflection.NonDataOf(node, w.resolveRef) != reflection.Data
		}) {
			return true
		}
	case typedBodyInPlace:
		// TS refuses an in-place write to a readonly node, or to a mixed index signature (mixed-index-signature-write).
		if w.hasReachableNode(func(node *reflection.RunType) bool {
			return node.Readonly || (looseIndexSig(w.Profile, node, w.resolveRef) && writesIndexSignature(node, &EmitContext{walker: w}))
		}) {
			return true
		}
	case typedBodyNone:
	}
	if w.TypedInput() && familyTypedWireDecode(w.FamilyTag) {
		restoreRoot := w.options.typedWire == typedWireRestore
		// optional-rest-tuple-value: no tuple value with an optional or rest item, so a decoder cannot return one typed.
		if spreadWire || (restoreRoot && w.RootType.Kind == reflection.KindUnion && !w.typedUnionArmsDecodeRoot()) || w.hasReachableNode(func(node *reflection.RunType) bool {
			return looseIndexSig(w.Profile, node, w.resolveRef) || w.compactObjectUnion(node) ||
				(w.Profile.UntypedOptionalRestTuples() && node.Kind == reflection.KindTupleMember && (node.Optional || isRestTupleMember(node)))
		}) {
			return true
		}
	}
	return false
}

// familyTypedWireDecode reports a decoder family with a typed-input sibling that reads the wire type.
func familyTypedWireDecode(tag string) bool {
	op, _ := operations.ByFamilyTag(tag)
	return op.SupportsTypedWire()
}

// typedEncode reports a clone or compact encoder walk whose body is typed, not loose.
func (w *Walker) typedEncode() bool {
	return w.options.typedBody == typedBodyWire && !w.useLooseInner()
}

// compactObjectUnion: a compact walk sends a union's object members merged, never member by member, so it stays loose.
func (w *Walker) compactObjectUnion(node *reflection.RunType) bool {
	if familyWireForm(w.FamilyTag) != wireCompact || node.Kind != reflection.KindUnion {
		return false
	}
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, facts: w.facts, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile}}
	return len(wireUnionOf(node, probe, wireCompact).ObjectMembers) > 0
}

// typedUnionArmsRoot reports whether the root union encodes member by member (typed-union-arms).
func (w *Walker) typedUnionArmsRoot() bool {
	if !w.Profile.TypedUnionArms() {
		return false
	}
	// A bare walker: the probe must not report the layout's diagnostics a second time.
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, facts: w.facts, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile, FamilyTag: w.FamilyTag}}
	return wireUnionOf(w.RootType, probe, familyWireForm(w.FamilyTag)).typedObjectArms(probe)
}

// typedUnionArmsDecodeRoot reports whether typed-union-arms decodes the typed-input root union member by member.
func (w *Walker) typedUnionArmsDecodeRoot() bool {
	if !w.Profile.TypedUnionArms() {
		return false
	}
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, facts: w.facts, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile, VariantOptions: w.VariantOptions, FamilyTag: w.FamilyTag}}
	_, ok := typedWireUnionLayout(w.RootType, probe)
	return ok
}

func (w *Walker) hasReachableNode(match func(*reflection.RunType) bool) bool {
	found := false
	reflection.WalkGraph(w.RootType, w.RefTable, func(node *reflection.RunType) reflection.WalkAction {
		if match(node) {
			found = true
			return reflection.WalkStop
		}
		// A format primitive's TypeMeta holds its brand params (a `never` brand name, a transform object), not value nodes.
		if node.FormatAnnotation != nil && isPrimitiveFormatKind(node.Kind) {
			return reflection.WalkSkipChildren
		}
		return reflection.WalkSkipBrand
	})
	return found
}

func isPrimitiveFormatKind(kind reflection.ReflectionKind) bool {
	return kind == reflection.KindString || kind == reflection.KindTemplateLiteral || kind == reflection.KindNumber ||
		kind == reflection.KindBigInt || kind == reflection.KindBoolean
}

func (w *Walker) innerParams() []codenode.Param {
	args := w.Emitter.Args()
	sig, hasSignature := signatureForVariant(w.FamilyTag, w.TypedInput())
	if hasSignature {
		args = args[:len(sig.innerArgs)]
	}
	params := make([]codenode.Param, len(args))
	for index, arg := range args {
		params[index] = codenode.Param{Local: w.argument(index), Default: arg.Default}
	}
	if !w.Typed {
		return params
	}
	refs, loose := w.sigRefs(), w.useLooseInner()
	for index := range params {
		argType, _ := sig.innerArg(index)
		if loose && index == 0 && argType != noRow {
			argType = rowAny
		}
		params[index].Type = refs.typeOf(argType)
		params[index].Optional = params[index].Default == "" && index > 0 && index <= len(sig.more) && sig.more[index-1].optional
	}
	return params
}

// registrySerializedClass: off static class handlers, a class whose `serialize` writes W_ still keeps the run-time
// registry's structural fallback, which W_ does not type.
func (w *Walker) registrySerializedClass(node *reflection.RunType) bool {
	if w.Profile.StaticClassHandlers() || node.Kind != reflection.KindClass {
		return false
	}
	_, ok := w.ClassWires[node.ID]
	return ok
}

func (w *Walker) innerResultType() *codenode.TSType {
	if w.RootType == nil || !w.Typed {
		return nil
	}
	sig, ok := signatureForVariant(w.FamilyTag, w.TypedInput())
	switch {
	case w.useLooseInner():
		return typeAny
	case w.returnsRegisteredClass():
		return refsOf(w.RootType.ID).typeOf(rowValue)
	case !ok:
		return nil
	}
	return w.sigRefs().typeOf(sig.innerResult())
}

// returnsRegisteredClass marks a loose decoder whose class root returns T_<id>: an `any` instance hits the dynamic tier.
func (w *Walker) returnsRegisteredClass() bool {
	if !w.Profile.StaticClassHandlers() || w.RootType == nil || w.RootType.Kind != reflection.KindClass || w.RootType.SubKind != reflection.SubKindNone {
		return false
	}
	if _, ok := w.ClassRegistrations[w.RootType.ID]; !ok {
		return false
	}
	sig, ok := signatureForVariant(w.FamilyTag, w.TypedInput())
	typedSig, _ := signatureForVariant(w.FamilyTag, true)
	return ok && sig.loose && typedSig.innerResult() == rowValue
}

// sigRefs fills the root's signature, with the batch placeholder slots of a fixedTuples root tuple.
func (w *Walker) sigRefs() typeRefs {
	if w.RootType == nil {
		return typeRefs{}
	}
	return placeholderRefs(w.RootType, &EmitContext{walker: w})
}

// handleCodeInterpolation returns the fragment WITH its reconciled CodeType: a block hoisted to a context fn is now a
// CodeE call, and one still typed CodeRB would be wrapped again and drop the value.
func (w *Walker) handleCodeInterpolation(child RTCode, parentCT CodeType) RTCode {
	childCT := child.Type
	isRoot := len(w.Stack) == 1
	if isRoot {
		switch childCT {
		case CodeE:
			return RTCode{Node: codenode.Return(child.Node, w.argument(0)), Type: childCT}
		case CodeS:
			return statements(child.Node.FullStop(), "return ", w.returned())
		case CodeRB:
			return child
		}
	}
	switch {
	case parentCT == CodeE && childCT == CodeE:
		return child
	case parentCT == CodeE && childCT == CodeS,
		parentCT == CodeE && childCT == CodeRB:
		return w.wrapAsCtxFn(child)
	case parentCT == CodeS && childCT == CodeE:
		return child
	case parentCT == CodeS && childCT == CodeS:
		return fullStopCode(child)
	case parentCT == CodeS && childCT == CodeRB:
		return w.wrapAsCtxFn(child)
	case parentCT == CodeRB && childCT == CodeE:
		panic("typefns: expected block but got expression — would emit useless code")
	case parentCT == CodeRB && childCT == CodeS:
		return fullStopCode(child)
	case parentCT == CodeRB && childCT == CodeRB:
		return child
	}
	panic(fmt.Sprintf("typefns: unexpected code type (parent=%s child=%s)", parentCT, childCT))
}

// returned is the argument Emitter.ReturnName names.
func (w *Walker) returned() *codenode.Accessor {
	name := w.Emitter.ReturnName()
	at := slices.IndexFunc(w.Emitter.Args(), func(arg ArgSpec) bool { return arg.Name == name })
	return w.argument(at)
}

// Created once per factory, not a per-call IIFE.
// Params shadow outer names so body text moves verbatim (outer refs are read-only; context consts close over).
// sharedCall finds the function again by key, which names all the body depends on; an empty one shares nothing.
func (w *Walker) createFnInContext(key string, body RTCode, params []codenode.Param, args []*codenode.Accessor) *codenode.Node {
	return w.hoistFunction(key, codenode.FunctionCode{Params: params, Body: body.Node, Returns: body.Type != CodeRB}, args)
}

func (w *Walker) hoistFunction(key string, function codenode.FunctionCode, args []*codenode.Accessor) *codenode.Node {
	name := w.nextLocalVar("ctxFn")
	if w.Typed {
		w.typeCtxFn(&function)
	}
	return callOf(w.declarations.addShared(shareKey("ctxFn", key), codenode.Const(name, codenode.Function(function))), args)
}

// sharedCall calls the function createFnInContext hoisted under key, nil when there is none yet.
func (w *Walker) sharedCall(key string, args ...*codenode.Accessor) *codenode.Node {
	if known := w.declarations.shared(shareKey("ctxFn", key)); known != nil {
		return callOf(known, args)
	}
	return nil
}

func callOf(function *codenode.Declaration, args []*codenode.Accessor) *codenode.Node {
	call := codenode.List{Separator: ","}
	for _, arg := range args {
		call.Add(arg)
	}
	return codenode.Atom(function.Reference(), "(", call.Done(), ")")
}

// typeCtxFn types loop variables by kind; a root whose signature types its input types the rest, else `any`.
func (w *Walker) typeCtxFn(function *codenode.FunctionCode) {
	sig, _ := signatureForVariant(w.FamilyTag, w.TypedInput())
	firstArg, hasArgs := sig.innerArg(0)
	signed, refs := hasArgs && firstArg != rowAny && w.RootType != nil && !w.useLooseInner(), w.sigRefs()
	if function.Result == nil {
		function.Result = typeAny
		if signed {
			function.Result = refs.typeOf(sig.ctxFnResult)
		}
	}
	for i := range function.Params {
		param := &function.Params[i]
		if param.Type == nil {
			param.Type = localKindType(param.Local)
		}
		if param.Type == nil && signed {
			param.Type = w.ctxFnParamType(param.Local, sig, refs)
		}
		if param.Type == nil {
			param.Type = typeAny
		}
	}
}

func (w *Walker) ctxFnParamType(local *codenode.Accessor, sig tsSignature, refs typeRefs) *codenode.TSType {
	if index := slices.Index(w.arguments, local); index >= 0 {
		if w.mock != nil && index == 1 {
			return w.mock.own
		}
		argType, _ := sig.innerArg(index)
		return refs.typeOf(argType)
	}
	return w.localVarTypes[local.Text()]
}

// localKindType is a loop variable's type, nil for a local holding a value.
func localKindType(local *codenode.Accessor) *codenode.TSType {
	switch local.Step() {
	case codenode.StepCounter:
		return typeNumber
	case codenode.StepKey:
		return typeString
	case codenode.StepArgument, codenode.StepElement, codenode.StepMember, codenode.StepOptionalMember, codenode.StepPosition, codenode.StepIndex,
		codenode.StepFromEnd, codenode.StepUnwrap, codenode.StepReplaced, codenode.StepCast, codenode.StepNonNull, codenode.StepNumber:
		return nil
	}
	panic("unreachable")
}

// wrapAsCtxFn is tier 3 of the dispatch ladder.
func (w *Walker) wrapAsCtxFn(child RTCode) RTCode {
	if child.IsEmpty() {
		return RTCode{Type: CodeE}
	}
	return w.hoistOver(child, w.accessor)
}

// hoistOver passes the locals body reads of the Args, accessor and mock part.
// Any other local body reads was named after accessor, so body declares it.
func (w *Walker) hoistOver(body RTCode, accessor *codenode.Accessor) RTCode {
	outside := make([]*codenode.Accessor, len(w.Emitter.Args()), len(w.Emitter.Args())+2)
	for index := range outside {
		outside[index] = w.argument(index)
	}
	outside = accessor.AppendLocals(outside)
	if w.mock != nil && w.mock.isSet() {
		outside = w.mock.at.AppendLocals(outside)
	}
	if w.options.prefixesDepPath {
		outside = accessor.AppendPathLocals(outside)
	}
	args := codenode.LocalsRead(body.Node, outside)
	params := make([]codenode.Param, len(args))
	for i, arg := range args {
		params[i] = codenode.Param{Local: arg}
	}
	return RTCode{Node: w.createFnInContext("", body, params, args), Type: CodeE}
}
