package typefunctions

import (
	"fmt"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// currentAccessor is the accessor a frame, context or walker is at. Vλl is its text, for families that still build text.
// It holds a node only while the walk runs: a popped frame, a returned context and a finished walker drop it.
type currentAccessor struct {
	Vλl string
	// value is nil while only the text is known.
	value *codenode.Accessor
}

func atAccessor(accessor *codenode.Accessor) currentAccessor {
	if accessor == nil {
		return currentAccessor{}
	}
	return currentAccessor{Vλl: accessor.Text(), value: accessor}
}

func atText(text string) currentAccessor {
	return currentAccessor{Vλl: text}
}

// Accessor is the value every place that spells the accessor lists.
func (current *currentAccessor) Accessor() *codenode.Accessor {
	if current.value == nil {
		current.value = codenode.Raw(current.Vλl)
	}
	return current.value
}

// StackItem is one frame per RunType the walker is inside; its accessor is snapshotted on push so popStack can
// restore the parent's.
//
// child is what the NEXT pushStack adopts as the child's accessor, set by a collection emitter before each
// CompileChild so the child inherits the right subscript / property expression.
//
// childSegment is the same idea for validationErrors path tracking, nil for kinds that contribute no path segment.
// segment is its snapshot at pushStack time, which AccessPath joins across frames.
type StackItem struct {
	currentAccessor
	RT           *reflection.RunType
	child        currentAccessor
	childSegment *codenode.Node
	segment      *codenode.Node
}

// Walker walks a RunType graph, dispatches each node through the supplied Emitter, reconciles child code
// types with parent expectations, and assembles the final closure body. One Walker per emitted rt function.
//
// The Walker owns traversal state and the Emitter owns the per-fn switch and finalize logic, so adding a new
// fn is one new Emitter implementation and no Walker edit.
type Walker struct {
	// RootType is the entry-point RunType for this rt function.
	RootType *reflection.RunType
	// FnName is the inner function name landing in the emitted
	// `function <FnName>(<args>){…}`.
	FnName string
	// RTFnHash is the namespaced JS-side cache key, so one runtype id can have a
	// distinct entry per rt fn without colliding in the global rtFnsCache.
	// EmitDependencyCall compares childID against it to spot a self-recursive
	// call, which emits `<hash>(args)` without the `.fn` indirection.
	RTFnHash string
	// InnerPrefix is the namespacing prefix the current emitter uses, set by the
	// renderer after NewWalker so the childIDs dispatch composes stay consistent
	// with the factory keys.
	InnerPrefix string
	// OverrideOpKey is this walker's family op key, used to spot a child carrying
	// an `overrideX<T>(pureFn)` for THIS family. Such a child must be
	// dependency-called, never inlined, so the parent references its cfn-redirect
	// entry instead of the structural body. Empty for a family that is not
	// publicly overridable, and for hand-constructed unit-test walkers.
	OverrideOpKey string
	// RefTable resolves KindRef sentinels to their real RunType: every Child /
	// Children / Parameters slot in the JSON wire form carries a ref
	// (`{kind: -1, id: "<hash>"}`), so without it the per-kind switch would see
	// the placeholder. May be nil when the input graph is fully knotted, as in
	// unit tests that hand-construct RunType structs.
	RefTable map[string]*reflection.RunType
	// derefFn resolves KindRef sentinels instead of RefTable, for a caller that only has a resolver (AbsentMarker).
	derefFn func(*reflection.RunType) *reflection.RunType
	// wireObjects and wireTuples memoise the wire model per node and form for this walk (wireObjectOf, wireTupleOf).
	wireObjects map[wireObjectKey]wireObjectModel
	// unionKinds memoises a union's JSON kinds per node and form, when exact (unionKindsOf).
	unionKinds map[wireObjectKey]jsonKinds
	// reachesCircular memoises whether a union's ref closure holds a circular node (unionMayReachItself).
	reachesCircular map[*reflection.RunType]bool
	wireTuples      map[*reflection.RunType]wireTupleModel
	// Emitter supplies the per-fn args, dispatch, and finalize logic.
	Emitter Emitter
	// VariantOptions carries the `ValidateOptions` set for THIS walker only. The
	// renderer fans one RunType across several walkers, one plain plus one per
	// option-tuple seen at a call site, each producing its own cache entry.
	// Root-scoped: children dispatch through plain dep calls, so the variant only
	// changes the root's body. Empty when this walker emits the plain entry.
	VariantOptions map[string]bool
	// RejectCircular renders the armed (`{rejectCircularRefs: true}`) variant of a
	// CircularGuarded family: with a non-nil CircularSkeleton, Compile prepends the
	// inline guard to the finalized body. Root-scoped like VariantOptions, so
	// children render plain and only the root body carries the guard.
	RejectCircular bool
	// CircularSkeleton is the baked cycle-capable graph the inline guard walks, and
	// is nil for an acyclic armed type, where no guard is emitted.
	CircularSkeleton *CircularSkeleton
	// options is Emitter.FamilyOptions, copied once by NewWalker; a bare probe walker has none.
	options FamilyOptions
	// The current value accessor, recomputed on every pushStack from the live
	// frames: "v" at an atomic root, "v.foo" or "v[i0]" at a member.
	currentAccessor
	// arguments are the emitter's Args as accessors, built on first use and dropped with the walk's nodes.
	arguments []*codenode.Accessor
	// Stack is the live traversal stack: the root is pushed on Compile entry, and
	// emitters push more frames through EmitContext.CompileChild.
	Stack []StackItem
	// localVarCounters: one flat counter per prefix is enough, as each EmitVisitor allocates a fixed number of names once.
	localVarCounters map[string]int
	localVarTypes    map[string]string
	// The root's body, the last non-empty frame result; Compile hands it on and drops it.
	result RTCode
	// declarations are the lines hoisted so far; Compile keeps those the body reaches.
	declarations declarations
	// RTDependencies / PureFnDependencies track which other rt and pure functions
	// this function reaches via dependency calls.
	RTDependencies     []string
	PureFnDependencies []protocol.PureFnDep
	// JSEngine mirrors RenderOpts.JSEngine, exposed to the format emitters through
	// EmitContext.JSEngine. Nil fails pattern checks closed with format-no-js-runtime.
	JSEngine jsengine.Engine
	// PatternSampleCount / PatternGenFailures mirror the RenderOpts fields of the
	// same names; the pattern emitter's format-sample-generation-failed lane reads them at emit time.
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
	mergedViews map[string]bool
	// parseOrigins: objects built empty from positional slots, to the array they came from (resolveParsePaths).
	parseOrigins map[string]string
	// CrossFamilyDeps records the cross-family RT lookups this function reaches via
	// registerRTLookup: childIDs whose family-tag prefix differs from this walker's
	// own InnerPrefix, as when a serializer body references a validator entry to
	// discriminate a union member. Same-family lookups flow through RTDependencies
	// and are NOT duplicated here.
	CrossFamilyDeps []string
	// IsUnsupported latches the first CodeNS sentinel anywhere in the traversal:
	// the rest of the compile short-circuits without descending UNLESS a parent
	// absorbs the child via AbsorbUnsupported (property / PropertySignature emits
	// are the only positions that absorb). The renderer reads it with
	// UnsupportedLeaf to pick between a regular factory and an alwaysThrow entry.
	IsUnsupported bool
	// UnsupportedLeaf points at the RunType whose emit first returned CodeNS, which
	// DiagCodeForLeaf turns into the per-family alwaysThrow code. First encounter
	// wins, and AbsorbUnsupported clears the slot so a sibling can latch its own.
	UnsupportedLeaf *reflection.RunType
	// Typed renders TS annotations as tsMark spans (emitMode ts); FamilyTag picks the signature they spell.
	Typed     bool
	FamilyTag string

	// DiagSink receives what EmitDiagnostic records. Nil when the caller wants no
	// diagnostics, as in unit tests with no provenance threading. The renderer sets
	// it from RenderOpts.DiagSink so one dispatch collects everything in one slice.
	DiagSink *[]diagnostics.Diagnostic
	// rootProvenance is every marker call site that REACHES the root being walked,
	// whether it named the type or pulled it in as a member. EmitDiagnostic fans
	// out one Diagnostic per site: dedup is one-per-call-site, not one-per-typeid.
	rootProvenance []diagnostics.Site
	// rootedProvenance narrows rootProvenance to the sites that NAMED this
	// type. A ScopeRoot code only belongs to those: it says the function the
	// call produced always fails, which is false at a site that merely
	// contains the type somewhere inside.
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

	// facts is the per-dispatch memo for the canonical-node subtree predicates; nil
	// disables memoization (hand-constructed unit-test walkers). Shared across every
	// family render of one dispatch, because the predicates are pure functions of a
	// canonical node's reachable subgraph, independent of emitter and parent.
	facts *FactsTable
	// inlineCtx is reused across every dispatch call: IsRTInlined completes before
	// any child dispatch runs, so one instance per walker is safe.
	inlineCtx InlineContext
	// ctxPool recycles EmitContext instances LIFO. A parent's context stays checked
	// out while its children compile, so a pooled one can never alias a live frame.
	ctxPool []*EmitContext
	// disableNoopElision turns OFF the dispatch-time noop gate. Test-only escape
	// hatch: the predicate↔emit agreement harness compiles ground-truth bodies with
	// the gate off so the two sides stay independent.
	disableNoopElision bool
}

// factKind enumerates the memoized canonical-node predicates.
type factKind int

const (
	factJsonCompat factKind = iota
	factExtraProof
	factNoopPrepareJson
	factNoopRestoreJson
	factNoopRestoreJsonSafe
	factNoopFormatTransform
	factNoopCompactFromJson
	factNoopRemoveUnknownKeys
	factRestoreKeyGuard
	factCount
)

// FactsTable memoizes the canonical-node subtree predicates, one bool verdict per (fact, node ID). Only
// COMPLETED top-level walks are stored, because an intermediate node's in-walk value can depend on a
// cycle-back assumption for an ancestor still on the stack. A stored verdict is context-free: the predicate
// names the node's full reachable set, which is the same whichever parent asked. One per dispatch.
type FactsTable struct {
	verdicts [factCount]map[string]bool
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

// getEmitContext pops a recycled EmitContext (or allocates one) primed
// with the current value accessor.
func (w *Walker) getEmitContext(current currentAccessor) *EmitContext {
	if n := len(w.ctxPool); n > 0 {
		ctx := w.ctxPool[n-1]
		w.ctxPool = w.ctxPool[:n-1]
		ctx.currentAccessor = current
		return ctx
	}
	return &EmitContext{currentAccessor: current, walker: w}
}

func (w *Walker) putEmitContext(ctx *EmitContext) {
	ctx.currentAccessor = currentAccessor{}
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

// NewWalker primes a Walker for the given RunType + Emitter pair. The accessor starts at the first arg, and
// pushStack refreshes it on every descent.
func NewWalker(rt *reflection.RunType, fnName string, emitter Emitter) *Walker {
	args := emitter.Args()
	if len(args) == 0 {
		panic("typefns: emitter returned empty Args()")
	}
	// fnName is `<innerPrefix><rt.ID>`, used directly as the namespaced RTFnHash so
	// the cache key matches the factory registration site. The renderer also sets
	// InnerPrefix, so dispatch can build childIDs for non-root nodes too.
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
		currentAccessor:    atText(args[0].Name),
		RTDependencies:     []string{},
		PureFnDependencies: []protocol.PureFnDep{},
		CrossFamilyDeps:    []string{},
		localVarCounters:   map[string]int{},
	}
	walker.inlineCtx = InlineContext{walker: walker}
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

func (w *Walker) setLocalVarType(name, tsType string) {
	if w == nil || name == "" || tsType == "" {
		return
	}
	if w.localVarTypes == nil {
		w.localVarTypes = map[string]string{}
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

// setChildAccessor records the accessor for the next pushStack. It persists on the caller's frame until the
// next call, so a parent can iterate children, setting the accessor before each CompileChild.
func (w *Walker) setChildAccessor(child currentAccessor) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].child = child
}

// setChildSegment records the path segment of the next pushStack. Symmetric with
// setChildAccessor: a collection emitter sets it before each CompileChild so the child frame's segment
// names the property, tuple index or loop counter the child sits at.
func (w *Walker) setChildSegment(segment *codenode.Node) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].childSegment = segment
}

// pathSegments joins the current stack's path segments and extra with commas, outermost first, and counts them.
// Segments with no local in them print as one text.
func (w *Walker) pathSegments(extra *codenode.Node) (*codenode.Node, int) {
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
		joined.Inline(segment)
	}
	for i := range w.Stack {
		add(w.Stack[i].segment)
	}
	add(extra)
	return joined.Done(), count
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

// recordCrossFamilyDep records childID as a cross-family lookup edge, deduped, only when childID's
// family-tag prefix differs from this walker's own InnerPrefix. registerRTLookup is the single choke point
// both same-family dep calls and cross-family lookups funnel through, so this prefix gate is what separates
// the two. InnerPrefix=="" (hand-constructed unit-test walkers) records nothing.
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
	noopBody, isNoop := w.Emitter.Finalize(body.Value())
	if isNoop {
		body = noopBody
	}
	// The cycle guard runs before the real body, so the finalized body is never an identity noop.
	if w.RejectCircular && w.CircularSkeleton != nil {
		body = codenode.Join([]*codenode.Node{w.circularGuard(), body}, "")
		isNoop = false
	}
	reached := codenode.Reached(w.declarations.ordered, body)
	lines := make([]*codenode.Node, len(reached))
	for i, declaration := range reached {
		lines[i] = declaration.Node()
	}
	body, lines = w.resolveParsePaths(body, lines)
	inner := codenode.Wrap("function "+w.FnName+"("+w.argsList(true)+")"+w.innerResultAnn()+"{", body, "}")
	return compiledFn{inner: inner, declarations: lines, isNoop: isNoop}
}

// dropNodes frees what the walk built and nothing prints, even while the walker lives on.
func (w *Walker) dropNodes() {
	w.result = RTCode{}
	w.declarations = declarations{}
	w.arguments = nil
	w.currentAccessor = currentAccessor{}
}

// parsePathHook lets the tree check see each printed piece resolveParsePaths turns into text; nil in production.
var parsePathHook func(walker *Walker, piece *codenode.Node)

// framePopHook lets the tree check see each frame result; nil in production.
var framePopHook func(walker *Walker, frame *codenode.Node)

// guardReadHook lets the tree check test each guard read against the print; nil in production.
var guardReadHook func(walker *Walker, code, condition *codenode.Node)

// headReadHook lets the tree check test each return true head read against the print; nil in production.
var headReadHook func(walker *Walker, block *codenode.Node)

// ctxFnParamsHook lets the tree check compare a context function's parameters with a scan of the accessor's text; nil in
// production.
var ctxFnParamsHook func(walker *Walker, accessor *codenode.Accessor, params []*codenode.Accessor)

// localHook lets the tree check know every accessor local the walk allocates; nil in production.
var localHook func(walker *Walker, local *codenode.Accessor)

// identityReadHook lets the tree check test each identity read against the print; nil in production.
var identityReadHook func(walker *Walker, code *codenode.Node, accessor string)

// resolveParsePaths takes the body and its context fns together, as they share local names.
// It works on text, so a piece it rewrites is a text leaf from here on.
func (w *Walker) resolveParsePaths(body *codenode.Node, declarations []*codenode.Node) (*codenode.Node, []*codenode.Node) {
	if !w.options.prefixesDepPath {
		return body, declarations
	}
	pieces := append([]*codenode.Node{body}, declarations...)
	sources := make([]string, len(pieces))
	hasPath := false
	for i, piece := range pieces {
		sources[i] = piece.Src()
		hasPath = hasPath || strings.Contains(sources[i], pathOpen)
	}
	if !hasPath {
		return body, declarations
	}
	texts, rewritten := resolvePathPieces(sources, w.Emitter.Args()[0].Name, w.parseOrigins)
	for i, text := range texts {
		if !rewritten[i] {
			continue
		}
		if parsePathHook != nil {
			parsePathHook(w, pieces[i])
		}
		pieces[i] = textNode(text)
	}
	return pieces[0], pieces[1:]
}

// circularSkeletonConst names the closure-hoisted skeleton the guard walks.
const circularSkeletonConst = "cyP"

// noCircularGuard: rejectCircularRefs arms only CircularGuarded operations (validate, validationErrors, parse).
const noCircularGuard = "typefns: this family has no circular guard: rejectCircularRefs arms only CircularGuarded operations"

func (PrepareForJsonEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RestoreFromJsonEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (PrepareForJsonCloneEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RestoreFromJsonCloneEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (CompactForJsonEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (CompactFromJsonEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (RemoveUnknownKeysEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (FormatTransformEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (JsonSchemaDocEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}
func (ClassSerializerRegEmitter) EmitCircularGuard(_, _ *codenode.Node) *codenode.Node {
	panic(noCircularGuard)
}

func (w *Walker) circularGuard() *codenode.Node {
	ctx := w.getEmitContext(w.currentAccessor)
	defer w.putEmitContext(ctx)
	findCycle := ctx.UsePureFn(purefnids.FindCycle)
	return w.Emitter.EmitCircularGuard(findCycle, ctx.hoistOnce(circularSkeletonConst, w.CircularSkeleton.JSLiteral()))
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

// shouldDependOnChild keeps root inline so the factory has a body, and forces cycles and overrides external.
// inlineWouldCycle catches unflagged wrapper cycles (e.g. U | undefined); root overrides redirect in renderEntry.
func (w *Walker) shouldDependOnChild(rt *reflection.RunType) (shouldDepend, overrideChild bool) {
	w.inlineCtx.RT = rt
	overrideChild = len(w.Stack) > 1 && w.OverrideOpKey != "" && rt.Overrides[w.OverrideOpKey] != ""
	shouldDepend = overrideChild || ((!w.Emitter.IsRTInlined(&w.inlineCtx) || w.inlineWouldCycle(rt.ID)) && len(w.Stack) > 1)
	return shouldDepend, overrideChild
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
			emitCtx := w.getEmitContext(w.currentAccessor)
			childIsNoop := w.Emitter.IsNoopType(rt, emitCtx)
			w.putEmitContext(emitCtx)
			if childIsNoop {
				// Kept so the collect still renders the child and its findings reach the site.
				if elidedID := w.InnerPrefix + rt.ID; !slices.Contains(w.elidedDependencies, elidedID) {
					w.elidedDependencies = append(w.elidedDependencies, elidedID)
				}
				return RTCode{Type: expectedCType}
			}
		}
		// InnerPrefix namespaces childID to match JS cache keys (empty in unit-test walkers).
		childID := w.InnerPrefix + rt.ID
		emitCtx := w.getEmitContext(w.currentAccessor)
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
	emitCtx := w.getEmitContext(w.currentAccessor)
	var result RTCode
	// Read per node: the loose fallback turns the typed option off for the subtree it renders plain.
	switch typed := w.TypedInput(); {
	case typed && w.options.typedWire == typedWireParse:
		result = emitTypedWireParse(rt, emitCtx)
	case typed && w.options.typedWire == typedWireRestore:
		result = typedWireRestoreVisitor(rt, emitCtx, emitCtx.Vλl)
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

// pushStack snapshots the current accessor onto a new stack frame; nextAccessor computes the descendant's
// from the pre-push stack, which for an atomic root is the function's first argument.
func (w *Walker) pushStack(newChild *reflection.RunType) {
	if len(w.Stack) == 0 && newChild != w.RootType {
		panic("typefns: rootType must be the first item pushed onto the stack")
	}
	w.currentAccessor = w.nextAccessor()
	w.noteRead(newChild)
	var segment *codenode.Node
	if len(w.Stack) > 0 {
		segment = w.Stack[len(w.Stack)-1].childSegment
	}
	w.Stack = append(w.Stack, StackItem{currentAccessor: w.currentAccessor, RT: newChild, segment: segment})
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

// popStack keeps the last non-empty code, the root's, as the body, and restores the parent frame's accessor.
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
	w.Stack[len(w.Stack)-1] = StackItem{}
	w.Stack = w.Stack[:len(w.Stack)-1]
	if parent := w.peekStack(); parent != nil {
		w.currentAccessor = parent.currentAccessor
	} else {
		w.currentAccessor = atAccessor(w.argument(0))
	}
}

// inlineFrame serves a typed-wire walk that composes the child's code itself.
func (w *Walker) inlineFrame(child *reflection.RunType, visit func()) {
	w.pushStack(child)
	visit()
	w.popStack(RTCode{})
}

// looseFrame renders emit as the plain variant over the `any` local tmp.
func (w *Walker) looseFrame(tmp string, emit func() RTCode) RTCode {
	previous, previousFrame, typed := w.currentAccessor, currentAccessor{}, w.TypedInput()
	w.currentAccessor = atText(tmp)
	if frame := w.peekStack(); frame != nil {
		previousFrame, frame.currentAccessor = frame.currentAccessor, w.currentAccessor
	}
	if typed {
		w.VariantOptions[constants.TypedInputOption] = false
	}
	result := emit()
	w.currentAccessor = previous
	// Read again after emit: a push inside it can move Stack to a new array.
	if frame := w.peekStack(); frame != nil {
		frame.currentAccessor = previousFrame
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

// nextAccessor is the accessor of the next pushStack: the parent's child accessor when a member kind set one
// before CompileChild, otherwise the parent's own, or the first arg on an empty stack.
func (w *Walker) nextAccessor() currentAccessor {
	if len(w.Stack) == 0 {
		return atAccessor(w.argument(0))
	}
	parent := &w.Stack[len(w.Stack)-1]
	if parent.child.Vλl != "" {
		return parent.child
	}
	return parent.currentAccessor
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
		// TS refuses an in-place write to a readonly property, array or tuple.
		if w.hasReachableNode(func(node *reflection.RunType) bool { return node.Readonly }) {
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
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile}}
	return len(wireUnionOf(node, probe, wireCompact).ObjectMembers) > 0
}

// typedUnionArmsRoot reports whether the root union encodes member by member (typed-union-arms).
func (w *Walker) typedUnionArmsRoot() bool {
	if !w.Profile.TypedUnionArms() {
		return false
	}
	// A bare walker: the probe must not report the layout's diagnostics a second time.
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile, FamilyTag: w.FamilyTag}}
	return wireUnionOf(w.RootType, probe, familyWireForm(w.FamilyTag)).typedObjectArms(probe)
}

// typedUnionArmsDecodeRoot reports whether typed-union-arms decodes the typed-input root union member by member.
func (w *Walker) typedUnionArmsDecodeRoot() bool {
	if !w.Profile.TypedUnionArms() {
		return false
	}
	probe := &EmitContext{walker: &Walker{FixedTuples: w.FixedTuples, derefFn: w.derefFn, RefTable: w.RefTable, Profile: w.Profile, VariantOptions: w.VariantOptions, FamilyTag: w.FamilyTag}}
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
		return reflection.WalkContinue
	})
	return found
}

func isPrimitiveFormatKind(kind reflection.ReflectionKind) bool {
	return kind == reflection.KindString || kind == reflection.KindNumber || kind == reflection.KindBigInt || kind == reflection.KindBoolean
}

// argsList renders the function's parameter list; includeDefaults spells `name=defaultValue` for a
// parameter that declares a default.
func (w *Walker) argsList(includeDefaults bool) string {
	args := w.Emitter.Args()
	refs := w.sigRefs()
	typedInput := w.TypedInput()
	loose := w.useLooseInner()
	parts := make([]string, 0, len(args))
	for index, arg := range args {
		name := arg.Name
		argType := innerArgType(w.FamilyTag, refs, typedInput, index)
		if loose && index == 0 {
			argType = "any"
		}
		if argType != "" {
			name += w.tsAnn(paramAnnotation(argType))
		}
		if includeDefaults && arg.Default != "" {
			parts = append(parts, name+"="+arg.Default)
		} else {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ",")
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

// innerResultAnn is the inner declaration's return-type annotation, empty unless typed.
func (w *Walker) innerResultAnn() string {
	if w.RootType == nil {
		return ""
	}
	if w.useLooseInner() {
		return w.tsAnn(": any")
	}
	if w.returnsRegisteredClass() {
		return w.tsAnn(": " + TypeRef(w.RootType.ID))
	}
	result := innerResultFor(w.FamilyTag, w.sigRefs(), w.TypedInput())
	if result == "" {
		return ""
	}
	return w.tsAnn(": " + result)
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
	return ok && sig.loose && innerResultFor(w.FamilyTag, refsOf(w.RootType.ID), true) == TypeRef(w.RootType.ID)
}

// ClosureTypes is the factory's typed parameter and return annotations, empty unless typed.
func (w *Walker) ClosureTypes() ClosureTypes {
	if w.RootType == nil {
		return ClosureTypes{}
	}
	refs := w.sigRefs()
	types := closureTypesFor(w.Typed, w.FamilyTag, refs, w.TypedInput())
	if w.useLooseInner() && types.ReturnCast == "" {
		types.ReturnCast = tsAnnIf(w.Typed, " as unknown as "+fnTypeOf(w.FamilyTag, refs, w.TypedInput()))
	}
	return types
}

// sigRefs fills the root's signature, with the batch placeholder slots of a fixedTuples root tuple.
func (w *Walker) sigRefs() typeRefs {
	if w.RootType == nil {
		return typeRefs{}
	}
	return placeholderRefs(w.RootType, &EmitContext{walker: w})
}

// handleCodeInterpolation reconciles a child emitter's CodeType with the parent's expected one, over the
// full cross-product so composite emits can compose CodeE / CodeS / CodeRB children.
//
// It returns the fragment WITH its post-reconciliation CodeType: a block hoisted to a context fn comes back
// as the CodeE call expression it now is. Keeping the child's stale type is what the old IIFE double-wrap
// guard absorbed: a wrapped `ctxFn0(v)` re-entering as "CodeRB" would re-wrap and drop the value.
func (w *Walker) handleCodeInterpolation(child RTCode, parentCT CodeType) RTCode {
	childCT := child.Type
	isRoot := len(w.Stack) == 1
	if isRoot {
		switch childCT {
		case CodeE:
			return RTCode{Node: codenode.Return(child.Node, w.argument(0)), Type: childCT}
		case CodeS:
			return wrapCode(childCT, "", child, fullStop(child)+" return "+w.returnName())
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
		return wrapCode(childCT, "", child, fullStop(child))
	case parentCT == CodeS && childCT == CodeRB:
		return w.wrapAsCtxFn(child)
	case parentCT == CodeRB && childCT == CodeE:
		panic("typefns: expected block but got expression — would emit useless code")
	case parentCT == CodeRB && childCT == CodeS:
		return wrapCode(childCT, "", child, fullStop(child))
	case parentCT == CodeRB && childCT == CodeRB:
		return child
	}
	panic(fmt.Sprintf("typefns: unexpected code type (parent=%s child=%s)", parentCT, childCT))
}

// returnName delegates to the emitter so per-fn divergence stays inside the per-fn file: validate,
// prepareForJson, format and mock return their first arg, validationErrors its accumulator.
func (w *Walker) returnName() string {
	return w.Emitter.ReturnName()
}

func wrapCode(codeType CodeType, before string, child RTCode, after string) RTCode {
	if before == "" && after == "" {
		child.Type = codeType
		return child
	}
	return wrapped(before, child, after, codeType)
}

// Hoists a block to a closure created once per factory instead of a per-call IIFE.
// Params shadow outer names so body text moves verbatim (outer refs are read-only; context consts close over).
func (w *Walker) createFnInContext(body RTCode, params, args []*codenode.Accessor) *codenode.Node {
	name := w.nextLocalVar("ctxFn")
	var refs typeRefs
	typesParams := false
	if w.Typed && w.RootType != nil && !w.useLooseInner() {
		refs = w.sigRefs()
		firstArgType := innerArgType(w.FamilyTag, refs, w.TypedInput(), 0)
		typesParams = firstArgType != "" && firstArgType != "any"
	}
	retAnn := ": any"
	if typesParams {
		sig, _ := signatureForVariant(w.FamilyTag, w.TypedInput())
		retAnn = sig.ctxFnAnn
	}
	var fn codenode.Builder
	fn.Text("function(")
	for i, param := range params {
		if i > 0 {
			fn.Text(",")
		}
		fn.Add(param)
		if typesParams {
			fn.Text(w.ctxFnParamAnn(param.Text(), refs))
		}
	}
	fn.Text(")", w.tsAnn(retAnn), "{")
	if body.Type != CodeRB {
		fn.Text("return ")
	}
	fn.Node(body.Node)
	fn.Text("}")
	declared := w.declarations.add(codenode.Const(name, fn.Done()))
	var call codenode.Builder
	call.Node(declared.Reference())
	call.Text("(")
	for i, arg := range args {
		if i > 0 {
			call.Text(",")
		}
		call.Add(arg)
	}
	call.Text(")")
	return call.Done()
}

// ctxFnParamAnn is the emitter argument's type, else the one recorded for the local, else the one its name implies.
func (w *Walker) ctxFnParamAnn(param string, refs typeRefs) string {
	paramType := ""
	for i, arg := range w.Emitter.Args() {
		if arg.Name == param {
			paramType = innerArgType(w.FamilyTag, refs, w.TypedInput(), i)
			break
		}
	}
	if paramType == "" {
		paramType = w.localVarTypes[param]
	}
	if paramType == "" {
		paramType = ctxFnLocalParamType(param)
	}
	if paramType == "" {
		return ""
	}
	return w.tsAnn(paramAnnotation(paramType))
}

// ctxFnLocalParamType types a walker-allocated local captured by a typedInput ctxFn.
func ctxFnLocalParamType(name string) string {
	split := len(name)
	for split > 0 && name[split-1] >= '0' && name[split-1] <= '9' {
		split--
	}
	switch name[:split] {
	case "i", "ci":
		return "number"
	case "k", "pk":
		return "string"
	default:
		return ""
	}
}

// wrapAsCtxFn hoists an inline child's statement/return-block into a context function and returns the call
// expression, tier 3 of the dispatch ladder.
func (w *Walker) wrapAsCtxFn(child RTCode) RTCode {
	if child.IsEmpty() {
		return RTCode{Type: CodeE}
	}
	params := w.ctxFnParams(w.Accessor())
	return RTCode{Node: w.createFnInContext(child, params, params), Type: CodeE}
}

// ctxFnParams are the parameters of a context function whose body reads accessor, and the arguments of its call:
// the emitter's Args, then the locals accessor spells. Passing one the body never reads is harmless.
func (w *Walker) ctxFnParams(accessor *codenode.Accessor) []*codenode.Accessor {
	args := w.Emitter.Args()
	params := make([]*codenode.Accessor, len(args), len(args)+1)
	for i := range args {
		params[i] = w.argument(i)
	}
	params = accessor.AppendLocals(params, w.scanLocals)
	if ctxFnParamsHook != nil {
		ctxFnParamsHook(w, accessor, params)
	}
	return params
}

// scanLocals finds the walk's own locals in a raw accessor's text.
func (w *Walker) scanLocals(text string) []*codenode.Accessor {
	var locals []*codenode.Accessor
	for _, name := range identifiersIn(text) {
		if w.isAllocatedLocal(name) {
			locals = append(locals, codenode.Raw(name))
		}
	}
	return locals
}

// identifiersIn lists the names an accessor expression reads, in first-appearance order.
// A quoted key (`v['q-i0']`) is a string token, not a read: a stray name would be passed where it may not exist.
func identifiersIn(accessor string) []string {
	var names []string
	seen := map[string]bool{}
	tokens := scanner.NewScanner()
	tokens.SetText(accessor)
	previous := ast.KindUnknown
	for token := tokens.Scan(); token != ast.KindEndOfFile; token = tokens.Scan() {
		if token == ast.KindIdentifier && previous != ast.KindDotToken && previous != ast.KindQuestionDotToken {
			if name := tokens.TokenValue(); !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		previous = token
	}
	return names
}

func isIdentStart(ch byte) bool {
	return ch == '_' || ch == '$' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

// isAllocatedLocal reports whether name was handed out by nextLocalVar during this walk. Allocation-driven,
// so a user property that merely LOOKS like a counter (`i0` with no `i` allocations) never matches.
func (w *Walker) isAllocatedLocal(name string) bool {
	split := len(name)
	for split > 0 && name[split-1] >= '0' && name[split-1] <= '9' {
		split--
	}
	if split == 0 || split == len(name) {
		return false
	}
	index, err := strconv.Atoi(name[split:])
	if err != nil {
		return false
	}
	return index < w.localVarCounters[name[:split]]
}
