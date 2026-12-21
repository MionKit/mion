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

// StackItem is one frame per RunType the walker is inside; Vλl is snapshotted on push so popStack can
// restore the parent's accessor.
//
// ChildAccessor is the JS expression the NEXT pushStack adopts as the child's Vλl, set by a collection
// emitter before each CompileChild so the child inherits the right subscript / property expression.
//
// ChildPathLiteral is the same idea for validationErrors path tracking, and is empty for kinds that
// contribute no path segment. PathLiteral is its snapshot at pushStack time, which AccessPathLiteral joins
// across frames into a `[seg1, seg2, …]` literal.
type StackItem struct {
	Vλl              string
	RT               *reflection.RunType
	ChildAccessor    string
	ChildPathLiteral string
	PathLiteral      string
}

// orderedItems keeps context items in insertion order, which is what makes the emitted JS source
// deterministic across runs: a Go map alone would not.
type orderedItems struct {
	keys   []string
	values map[string]string
}

// newOrderedItems leaves the map nil: most walkers never register a context item, and set() allocates lazily.
func newOrderedItems() *orderedItems {
	return &orderedItems{}
}

func (o *orderedItems) set(key, value string) {
	if o.values == nil {
		o.values = map[string]string{}
	}
	if _, exists := o.values[key]; !exists {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

func (o *orderedItems) has(key string) bool { _, ok := o.values[key]; return ok }

func (o *orderedItems) get(key string) (string, bool) { v, ok := o.values[key]; return v, ok }

func (o *orderedItems) ordered() []string {
	out := make([]string, len(o.keys))
	for i, key := range o.keys {
		out[i] = o.values[key]
	}
	return out
}

// liveIn keeps only declarations body reaches, directly or via a kept one: the rest cost bytes and fail noUnusedLocals.
func (o *orderedItems) liveIn(body string) []string {
	items := o.ordered()
	live := make([]bool, len(items))
	reached := body
	for changed := true; changed; {
		changed = false
		for i, item := range items {
			if live[i] {
				continue
			}
			names := declaredNames(item)
			if len(names) == 0 || slices.ContainsFunc(names, func(name string) bool { return spellsIdentifier(reached, name) }) {
				live[i] = true
				reached += "\n" + item
				changed = true
			}
		}
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		if live[i] {
			out = append(out, item)
		}
	}
	return out
}

// declaredNames reads the bindings a `const a = …` / `let a, b = …` declaration introduces.
func declaredNames(declaration string) []string {
	rest, ok := strings.CutPrefix(declaration, "const ")
	if !ok {
		if rest, ok = strings.CutPrefix(declaration, "let "); !ok {
			return nil
		}
	}
	var names []string
	for _, part := range strings.Split(rest, ",") {
		name := strings.TrimSpace(part)
		if end := strings.IndexAny(name, " =\x02:"); end >= 0 {
			name = name[:end]
		}
		if name == "" || !isIdentStart(name[0]) {
			break
		}
		names = append(names, name)
		if strings.Contains(part, "=") {
			break
		}
	}
	return names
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
	// Vλl is the current value-accessor expression, recomputed on every pushStack
	// from the live frames: "v" at an atomic root, "v.foo" or "v[i0]" at a member.
	Vλl string
	// Stack is the live traversal stack: the root is pushed on Compile entry, and
	// emitters push more frames through EmitContext.CompileChild.
	Stack []StackItem
	// localVarCounters: one flat counter per prefix is enough, as each EmitVisitor allocates a fixed number of names once.
	localVarCounters map[string]int
	localVarTypes    map[string]string
	// Code is the assembled function body, the latest root-level emit; Finalize decides on exit whether it is a noop.
	Code string
	// Node mode's pending body; Compile prints it into Code and drops it.
	result RTCode
	// ContextItems is the ordered set of `const xyz = …;` declarations WrapClosure
	// emits before the inner function returns.
	ContextItems *orderedItems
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
func (w *Walker) getEmitContext(accessor string) *EmitContext {
	if n := len(w.ctxPool); n > 0 {
		ctx := w.ctxPool[n-1]
		w.ctxPool = w.ctxPool[:n-1]
		ctx.Vλl = accessor
		return ctx
	}
	return &EmitContext{Vλl: accessor, walker: w}
}

func (w *Walker) putEmitContext(ctx *EmitContext) {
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

// NewWalker primes a Walker for the given RunType + Emitter pair. Vλl starts at the first arg's Name, the
// base value accessor, and pushStack refreshes it on every descent.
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
		Vλl:                args[0].Name,
		ContextItems:       newOrderedItems(),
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

func (w *Walker) setLocalVarType(name, tsType string) {
	if w == nil || name == "" || tsType == "" {
		return
	}
	if w.localVarTypes == nil {
		w.localVarTypes = map[string]string{}
	}
	w.localVarTypes[name] = tsType
}

// setChildAccessor records the accessor for the next pushStack. It persists on the caller's frame until the
// next call, so a parent can iterate children, setting the accessor before each CompileChild.
func (w *Walker) setChildAccessor(accessor string) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].ChildAccessor = accessor
}

// setChildPathLiteral records the path-literal contribution for the next pushStack. Symmetric with
// setChildAccessor: a collection emitter sets it before each CompileChild so the child frame's PathLiteral
// names the property, tuple index or loop counter the child sits at.
func (w *Walker) setChildPathLiteral(literal string) {
	if len(w.Stack) == 0 {
		return
	}
	w.Stack[len(w.Stack)-1].ChildPathLiteral = literal
}

// accessPath returns the non-empty PathLiteral segments from the current stack in push order, as raw JS
// expressions, so callers can fold in extra trailing segments before joining.
func (w *Walker) accessPath() []string {
	out := make([]string, 0, len(w.Stack))
	for i := range w.Stack {
		lit := w.Stack[i].PathLiteral
		if lit != "" {
			out = append(out, lit)
		}
	}
	return out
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

// Compile returns the inner function for WrapClosure; isNoop skips the factory. isUnsupported (a kind with no emit)
// skips the RunType, so the runtime cache miss falls through to createValidateFn's hasRunType-but-no-rt fallback.
func (w *Walker) Compile() (innerFnDecl string, isNoop bool, isUnsupported bool) {
	w.compileNode(w.RootType, CodeE)
	if w.options.returnsNodes {
		w.printResult()
	}
	if w.IsUnsupported {
		return "", false, true
	}
	finalCode, noop := w.Emitter.Finalize(w.Code)
	w.Code = finalCode
	w.resolveParsePaths()
	// The cycle guard runs before the real body, so the finalized body is never an identity noop.
	if w.RejectCircular && w.CircularSkeleton != nil {
		w.emitCircularGuard()
		noop = false
	}
	innerFnDecl = fmt.Sprintf("function %s(%s)%s{%s}", w.FnName, w.argsList(true), w.innerResultAnn(), w.Code)
	return innerFnDecl, noop, false
}

// compiledTreeHook sees each walker or composite root before its drop; an unsupported walk's root is unprinted.
var compiledTreeHook func(fnKey string, root *codenode.Node)

// framePopHook lets the tree check see each frame result; nil in production.
var framePopHook func(walker *Walker, frame *codenode.Node)

// ctxFnBodyHook lets the tree check see each code hoisted as a ctx fn body, whose frames it cannot reach; nil in production.
var ctxFnBodyHook func(walker *Walker, body *codenode.Node)

func (w *Walker) noteCtxFnBody(body RTCode) {
	if ctxFnBodyHook != nil && body.Node != nil {
		ctxFnBodyHook(w, body.Node)
	}
}

// textModeResultHook sees each text-mode dispatch result before the root's wrap prints it; tests fail on a leaked node.
var textModeResultHook func(walker *Walker, result RTCode)

// printResult drops the tree once printed, so only the text outlives Compile.
func (w *Walker) printResult() {
	if !w.IsUnsupported {
		w.Code = w.result.Src()
	}
	if compiledTreeHook != nil {
		compiledTreeHook(w.FnName, w.result.AsNode())
	}
	w.result = RTCode{}
}

// resolveParsePaths fills the parse throw paths in the body and its context fns, which share its local names.
func (w *Walker) resolveParsePaths() {
	sources := append([]string{w.Code}, w.ContextItems.ordered()...)
	rootArg := w.Emitter.Args()[0].Name
	w.Code, _ = resolveParsePaths(w.Code, rootArg, sources, w.parseOrigins)
	reads := map[string][]string{}
	for _, key := range w.ContextItems.keys {
		w.ContextItems.values[key], reads[key] = resolveParsePaths(w.ContextItems.values[key], rootArg, sources, w.parseOrigins)
	}
	w.Code = passPathReads(w.Code, w.ContextItems.values, w.ContextItems.keys, reads, sources)
}

// circularGuardContextKey names the closure-hoisted skeleton const the guard prologue shares.
const circularGuardContextKey = "cyP"

// noCircularGuard: rejectCircularRefs arms only CircularGuarded operations (validate, validationErrors, parse).
const noCircularGuard = "typefns: this family has no circular guard: rejectCircularRefs arms only CircularGuarded operations"

func (PrepareForJsonEmitter) EmitCircularGuard(string, string) string       { panic(noCircularGuard) }
func (RestoreFromJsonEmitter) EmitCircularGuard(string, string) string      { panic(noCircularGuard) }
func (PrepareForJsonCloneEmitter) EmitCircularGuard(string, string) string  { panic(noCircularGuard) }
func (RestoreFromJsonCloneEmitter) EmitCircularGuard(string, string) string { panic(noCircularGuard) }
func (CompactForJsonEmitter) EmitCircularGuard(string, string) string       { panic(noCircularGuard) }
func (CompactFromJsonEmitter) EmitCircularGuard(string, string) string      { panic(noCircularGuard) }
func (RemoveUnknownKeysEmitter) EmitCircularGuard(string, string) string    { panic(noCircularGuard) }
func (FormatTransformEmitter) EmitCircularGuard(string, string) string      { panic(noCircularGuard) }
func (JsonSchemaDocEmitter) EmitCircularGuard(string, string) string        { panic(noCircularGuard) }
func (ClassSerializerRegEmitter) EmitCircularGuard(string, string) string   { panic(noCircularGuard) }

// emitCircularGuard prepends the family's guard; its findCycle alias and skeleton const hoist into the factory closure.
func (w *Walker) emitCircularGuard() {
	ctx := w.getEmitContext(w.Vλl)
	defer w.putEmitContext(ctx)
	fcpAlias := ctx.UsePureFn(purefnids.FindCycle)
	ctx.SetContextItem(circularGuardContextKey, "const "+circularGuardContextKey+" = "+w.CircularSkeleton.JSLiteral())
	w.Code = w.Emitter.EmitCircularGuard(fcpAlias, circularGuardContextKey) + w.Code
}

// ContextLines joins the `const xyz = …` declarations in insertion order with `;\n`, so WrapClosure's
// prologue can embed them verbatim. Empty when no emitter registered a context item.
func (w *Walker) ContextLines() string {
	return strings.Join(w.ContextItems.liveIn(w.Code), ";\n")
}

// compileNode resolves KindRef sentinels against w.RefTable before pushStack, so the kind switch never sees a placeholder.
// Once w.IsUnsupported is set it returns CodeNS, so parents propagate the sentinel and nothing more is emitted under it.
func (w *Walker) compileNode(rt *reflection.RunType, expectedCType CodeType) RTCode {
	if w.IsUnsupported {
		return RTCode{Code: "", Type: CodeNS}
	}
	if rt == nil {
		return RTCode{Code: "", Type: expectedCType}
	}
	rt = w.resolveRef(rt)
	if rt == nil {
		return RTCode{Code: "", Type: expectedCType}
	}
	w.pushStack(rt)
	var jc RTCode
	if w.refusesAllSkipped(rt) {
		jc = RTCode{Code: "", Type: CodeNS}
	} else {
		jc = w.dispatch(rt, expectedCType)
	}
	if textModeResultHook != nil && !w.options.returnsNodes {
		textModeResultHook(w, jc)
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
			return RTCode{Code: "", Type: expectedCType}
		}
		// A child proven to be the family identity composes as empty code, which also folds circular identity bodies.
		// An override child skips the gate: its body is the user's contract, not the structural identity.
		if !overrideChild && !w.disableNoopElision {
			emitCtx := w.getEmitContext(w.Vλl)
			childIsNoop := w.Emitter.IsNoopType(rt, emitCtx)
			w.putEmitContext(emitCtx)
			if childIsNoop {
				// Kept so the collect still renders the child and its findings reach the site.
				if elidedID := w.InnerPrefix + rt.ID; !slices.Contains(w.elidedDependencies, elidedID) {
					w.elidedDependencies = append(w.elidedDependencies, elidedID)
				}
				return RTCode{Code: "", Type: expectedCType}
			}
		}
		// InnerPrefix namespaces childID to match JS cache keys (empty in unit-test walkers).
		childID := w.InnerPrefix + rt.ID
		emitCtx := w.getEmitContext(w.Vλl)
		callCode := w.Emitter.EmitDependencyCall(rt, childID, emitCtx)
		// Child isn't compiled yet so pass false; module.go's dangling-dep cascade drops missing factories.
		w.UpdateDependencies(childID, false)
		if w.options.prefixesDepPath {
			wrapped := wrapDepCallPath(emitCtx, callCode, emitCtx.TypedInput())
			w.putEmitContext(emitCtx)
			return wrapped
		}
		w.putEmitContext(emitCtx)
		return w.textCode(callCode, CodeE)
	}
	emitCtx := w.getEmitContext(w.Vλl)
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

// pushStack snapshots the current Vλl onto a new stack frame; getStackVλl computes the descendant accessor
// from the pre-push stack, which for an atomic root is the function's first argument.
func (w *Walker) pushStack(newChild *reflection.RunType) {
	if len(w.Stack) == 0 && newChild != w.RootType {
		panic("typefns: rootType must be the first item pushed onto the stack")
	}
	w.Vλl = w.getStackVλl()
	w.noteRead(newChild)
	pathLit := ""
	if len(w.Stack) > 0 {
		pathLit = w.Stack[len(w.Stack)-1].ChildPathLiteral
	}
	w.Stack = append(w.Stack, StackItem{Vλl: w.Vλl, RT: newChild, PathLiteral: pathLit})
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

// popStack keeps the last non-empty code, the root's, as the body, and restores Vλl to the parent frame's snapshot.
func (w *Walker) popStack(result RTCode) {
	if !result.IsEmpty() {
		if w.options.returnsNodes {
			w.result = result
			if framePopHook != nil {
				framePopHook(w, result.AsNode())
			}
		} else {
			w.Code = result.Src()
		}
	}
	if len(w.Stack) == 0 {
		return
	}
	w.Stack = w.Stack[:len(w.Stack)-1]
	if parent := w.peekStack(); parent != nil {
		w.Vλl = parent.Vλl
	} else {
		w.Vλl = w.Emitter.Args()[0].Name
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
	prevVλl, prevFrameVλl, typed := w.Vλl, "", w.TypedInput()
	w.Vλl = tmp
	if len(w.Stack) > 0 {
		prevFrameVλl, w.Stack[len(w.Stack)-1].Vλl = w.Stack[len(w.Stack)-1].Vλl, tmp
	}
	if typed {
		w.VariantOptions[constants.TypedInputOption] = false
	}
	result := emit()
	w.Vλl = prevVλl
	// Re-indexed after emit: a push inside it can move Stack to a new array.
	if len(w.Stack) > 0 {
		w.Stack[len(w.Stack)-1].Vλl = prevFrameVλl
	}
	if typed {
		w.VariantOptions[constants.TypedInputOption] = true
	}
	return result
}

func (w *Walker) peekStack() *StackItem {
	if len(w.Stack) == 0 {
		return nil
	}
	return &w.Stack[len(w.Stack)-1]
}

// getStackVλl computes the child accessor for the next pushStack: the parent's ChildAccessor when a member
// kind set one before CompileChild, otherwise the parent's own Vλl, or the first arg's name on an empty stack.
func (w *Walker) getStackVλl() string {
	if len(w.Stack) == 0 {
		return w.Emitter.Args()[0].Name
	}
	parent := &w.Stack[len(w.Stack)-1]
	if parent.ChildAccessor != "" {
		return parent.ChildAccessor
	}
	return parent.Vλl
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
			return w.wrapCode(childCT, "return ", child, "")
		case CodeS:
			return w.wrapCode(childCT, "", child, missingFullStop(child.Src())+" return "+w.returnName())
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
		return w.wrapCode(childCT, "", child, missingFullStop(child.Src()))
	case parentCT == CodeS && childCT == CodeRB:
		return w.wrapAsCtxFn(child)
	case parentCT == CodeRB && childCT == CodeE:
		panic("typefns: expected block but got expression — would emit useless code")
	case parentCT == CodeRB && childCT == CodeS:
		return w.wrapCode(childCT, "", child, missingFullStop(child.Src()))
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

func (w *Walker) wrapCode(codeType CodeType, before string, child RTCode, after string) RTCode {
	if before == "" && after == "" {
		child.Type = codeType
		return child
	}
	if !w.options.returnsNodes {
		return RTCode{Code: before + child.Src() + after, Type: codeType}
	}
	return wrapped(before, child, after, codeType)
}

func (w *Walker) textCode(text string, codeType CodeType) RTCode {
	if w.options.returnsNodes {
		return RTCode{Node: textNode(text), Type: codeType}
	}
	return RTCode{Code: text, Type: codeType}
}

// addFullStop ensures a snippet ends with a `;` so the next statement can concatenate without ambiguity.
func addFullStop(code string) string {
	return fullStopCode(RTCode{Node: textNode(code)}).Src()
}

func missingFullStop(code string) string {
	if code == "" {
		return ""
	}
	last := code[len(code)-1]
	if last == ';' || last == '}' {
		return ""
	}
	return ";"
}

// endStatement, unlike addFullStop, also adds `;` after `}`.
func endStatement(code string) string {
	return endStatementCode(RTCode{Node: textNode(code)}).Src()
}

// joinStatements skips empty parts and never writes `;;`.
func joinStatements(parts ...string) string {
	return joinStatementCodes(textCodes(parts)...).Src()
}

// Hoists a block to a closure created once per factory instead of a per-call IIFE.
// Params shadow outer names so body text moves verbatim (outer refs are read-only; context consts close over).
func (w *Walker) createFnInContext(body string, codeType CodeType, params, args []string) string {
	name := w.nextLocalVar("ctxFn")
	prefix := ""
	if codeType != CodeRB {
		prefix = "return "
	}
	renderedParams := params
	retAnn := ": any"
	firstArgType := ""
	if w.RootType != nil && !w.useLooseInner() {
		firstArgType = innerArgType(w.FamilyTag, w.sigRefs(), w.TypedInput(), 0)
	}
	if firstArgType != "" && firstArgType != "any" {
		renderedParams = make([]string, len(params))
		emitterArgs := w.Emitter.Args()
		for i, param := range params {
			paramType := ""
			for argIdx, arg := range emitterArgs {
				if arg.Name == param {
					paramType = innerArgType(w.FamilyTag, w.sigRefs(), w.TypedInput(), argIdx)
					break
				}
			}
			if paramType == "" && w.localVarTypes != nil {
				paramType = w.localVarTypes[param]
			}
			if paramType == "" {
				paramType = ctxFnLocalParamType(param)
			}
			if paramType != "" {
				renderedParams[i] = param + w.tsAnn(paramAnnotation(paramType))
			} else {
				renderedParams[i] = param
			}
		}
		sig, _ := signatureForVariant(w.FamilyTag, w.TypedInput())
		retAnn = sig.ctxFnAnn
	}
	w.ContextItems.set(name, "const "+name+" = function("+strings.Join(renderedParams, ",")+")"+w.tsAnn(retAnn)+"{"+prefix+body+"}")
	return name + "(" + strings.Join(args, ",") + ")"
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
// expression, tier 3 of the dispatch ladder. Params are the emitter's own Args plus any walker-allocated
// loop counters free in the current accessor; over-passing a name the body never reads is harmless.
func (w *Walker) wrapAsCtxFn(child RTCode) RTCode {
	w.noteCtxFnBody(child)
	body := strings.TrimSpace(child.Src())
	if body == "" {
		return RTCode{Code: "", Type: CodeE}
	}
	params := w.ctxFnParamsFor(w.Vλl)
	return w.textCode(w.createFnInContext(body, child.Type, params, params), CodeE)
}

// ctxFnParamsFor derives the parameter list for a context function whose body was emitted against accessor:
// the emitter's Args plus the walker-allocated loop counters free in it. Same-named params shadow the
// enclosing bindings, so the args list is the params list.
func (w *Walker) ctxFnParamsFor(accessor string) []string {
	params := make([]string, 0, 4)
	for _, arg := range w.Emitter.Args() {
		params = append(params, arg.Name)
	}
	for _, name := range identifiersIn(accessor) {
		if w.isAllocatedLocal(name) && !slices.Contains(params, name) {
			params = append(params, name)
		}
	}
	return params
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
