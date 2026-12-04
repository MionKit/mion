package typefunctions

import (
	"fmt"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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
	// Frame numbers each push, so a local's frame is told from a popped sibling's at the same depth.
	Frame int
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
	if rest, ok := strings.CutPrefix(declaration, "function "); ok {
		if end := strings.IndexByte(rest, '('); end > 0 {
			return []string{rest[:end]}
		}
		return nil
	}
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
	// Vλl is the current value-accessor expression, recomputed on every pushStack
	// from the live frames: "v" at an atomic root, "v.foo" or "v[i0]" at a member.
	Vλl string
	// Stack is the live traversal stack: the root is pushed on Compile entry, and
	// emitters push more frames through EmitContext.CompileChild.
	Stack []StackItem
	// localVarCounters numbers the names NextLocalVar hands out, one counter per
	// prefix. A flat per-prefix counter is enough because each Emit allocates a
	// fixed number of names once.
	localVarCounters map[string]int
	// localFrames is the frame each local was handed out in, 0 before the root push: one in scope only while its
	// frame is on the stack.
	localFrames map[string]int
	frames      int
	// inPlace is the node CompileChildInPlace prints in place of a call, consumed by its own dispatch.
	inPlace *reflection.RunType
	// Code is the assembled function body, the most recent root-level emitted code;
	// Finalize normalises it on exit.
	Code string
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
	// Static renders one plain typed function (emitMode static): typed params, direct calls, no registry.
	Static bool
	// staticTypes are the root's type names the static signature spells.
	staticTypes staticTypes
	// TypeText spells a node's data type in emitMode static, `T_<id>` for a module worthy node.
	TypeText func(*reflection.RunType) string
	// wirePrinter spells wire types in emitMode static.
	wirePrinter *WirePrinter
	// paramsRoot: the root is a route's params, taken as `TP_<id>`, an object keyed by position.
	paramsRoot bool
	// MionClass says a class node is one of mion's own data classes (emitMode static).
	MionClass func(*reflection.RunType) bool
	// staticNarrow is, per accessor, the arm test a member's guard repeats: a context function re-reads it unnarrowed.
	staticNarrow map[string]string
	// staticDecl is the static function Compile rendered.
	staticDecl string
	// localTypes types the locals a static context function takes as params, by name.
	localTypes map[string]string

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
		Vλl:                args[0].Name,
		ContextItems:       newOrderedItems(),
		RTDependencies:     []string{},
		PureFnDependencies: []protocol.PureFnDep{},
		CrossFamilyDeps:    []string{},
		localVarCounters:   map[string]int{},
		localFrames:        map[string]int{},
	}
	walker.inlineCtx = InlineContext{walker: walker}
	return walker
}

// nextLocalVar hands out a fresh local-variable name. Each prefix numbers separately, so one Emit can
// allocate `i0` and `res0` without the second colliding with the first.
func (w *Walker) nextLocalVar(prefix string) string {
	count := w.localVarCounters[prefix]
	w.localVarCounters[prefix] = count + 1
	name := prefix + strconv.Itoa(count)
	if top := w.peekStack(); top != nil {
		w.localFrames[name] = top.Frame
	}
	return name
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

// Compile walks RootType, drives the Emitter, finalizes, and returns the inner function declaration ready
// for WrapClosure. isNoop makes the renderer skip the factory. isUnsupported means the compile reached a
// kind with no emit, so the renderer skips this RunType entirely and the runtime cache miss falls through to
// createValidateFn's hasRunType-but-no-rt fallback.
func (w *Walker) Compile() (innerFnDecl string, isNoop bool, isUnsupported bool) {
	w.compileNode(w.RootType, CodeE)
	if w.IsUnsupported {
		return "", false, true
	}
	finalCode, noop := w.Emitter.Finalize(w.Code)
	w.Code = finalCode
	// The guard runs a restricted walk of the value against the baked skeleton and
	// applies the family's reaction (return false / push a `circular` error /
	// throw) before the real body, so the finalized body is never an identity noop.
	if w.RejectCircular && w.CircularSkeleton != nil {
		w.emitCircularGuard()
		noop = false
	}
	if w.Static {
		w.staticDecl = w.renderStaticDecl()
		return w.staticDecl, noop, false
	}
	innerFnDecl = fmt.Sprintf("function %s(%s)%s{%s}", w.FnName, w.argsList(true), w.innerResultAnn(), w.Code)
	return innerFnDecl, noop, false
}

// CircularGuardReactor emits the cycle guard prepended to walker CircularGuarded bodies (validate / validationErrors).
// On a cycle it returns false or records `{expected:'circular'}`; JSON composites inline theirs in json_composite.go.
type CircularGuardReactor interface {
	EmitCircularGuard(fcpAlias, skeletonConst string) string
}

// circularGuardContextKey names the closure-hoisted skeleton const the guard prologue shares.
const circularGuardContextKey = "cyP"

// emitCircularGuard hoists the findCycle alias and the baked skeleton const into the factory closure and
// prepends the family's guard statement. No-op unless the emitter is a CircularGuardReactor.
func (w *Walker) emitCircularGuard() {
	reactor, ok := w.Emitter.(CircularGuardReactor)
	if !ok {
		return
	}
	ctx := w.getEmitContext(w.Vλl)
	defer w.putEmitContext(ctx)
	fcpAlias := ctx.UsePureFn(purefnids.FindCycle)
	ctx.SetContextItem(circularGuardContextKey, "const "+circularGuardContextKey+" = "+w.CircularSkeleton.JSLiteral())
	w.Code = reactor.EmitCircularGuard(fcpAlias, circularGuardContextKey) + w.Code
}

// ContextLines joins the `const xyz = …` declarations in insertion order with `;\n`, so WrapClosure's
// prologue can embed them verbatim. Empty when no emitter registered a context item.
func (w *Walker) ContextLines() string {
	return strings.Join(w.ContextItems.liveIn(w.Code), ";\n")
}

// compileNode is the recursive entry point: push the frame, dispatch through the Emitter, reconcile the
// result against the parent's expected code type, pop. KindRef sentinels resolve against w.RefTable before
// pushStack, so the per-kind switch never sees a placeholder.
//
// Once w.IsUnsupported is set it short-circuits and returns CodeNS, so a compound parent up the recursion
// chain propagates the sentinel without emitting: no further work happens under an unsupported node.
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
	jc := w.dispatch(rt, expectedCType)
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
	if jc.Code != "" {
		jc = w.handleCodeInterpolation(jc, expectedCType)
	}
	w.popStack(jc)
	return jc
}

// resolveRef dereferences KindRef sentinels via the walker's RefTable; a non-ref passes through unchanged.
// A ref with no matching entry returns nil so the caller can short-circuit: that is a dangling cache
// reference, treated as a noop here and left for a higher level to surface.
func (w *Walker) resolveRef(rt *reflection.RunType) *reflection.RunType {
	if rt == nil || rt.Kind != reflection.KindRef {
		return rt
	}
	if w.RefTable == nil {
		return nil
	}
	return w.RefTable[rt.ID]
}

// dispatch decides between inline emission and a dependency call: a dep call happens only when BOTH the
// predicate says the node is NOT inline-cheap AND the walker is past depth 1, so the root always inlines and
// the top-level factory has a body. The child's compile is deferred to its own top-level render pass.
//
// dispatch heads a THREE-tier ladder: tier 1 is the external dep call below, tier 2 the inline splice, tier
// 3 an inlined child whose CodeS/CodeRB block lands in an expression slot and hoists into a factory-local
// context function (see wrapAsCtxFn). Tier 3 lives one level up in handleCodeInterpolation because it needs
// the POST-emit CodeType, which only exists after Emit returns.
//
// `childIsNoop` is passed false here because the child hasn't been compiled yet on this path. The renderer's
// dangling-dep cascade in module.go drops any parent whose recorded deps have no emitted factory, so the
// over-recording can't break anything at runtime.
func (w *Walker) dispatch(rt *reflection.RunType, expectedCType CodeType) RTCode {
	w.inlineCtx.RT = rt
	// inlineWouldCycle is the walker's own cycle breaker: a node already on the
	// walk stack must go external whatever the predicate says, or the inline
	// expansion recurses forever. Needed because IsCircular marks only the
	// serializer's RE-ENTRY node, so an anonymous wrapper union (`U | undefined`
	// from an optional `a?: U`) participates in the cycle UNFLAGGED. Default mode
	// makes every compound external anyway; allInternal needs the explicit guard.
	// An overridden child MUST go external so the parent references its
	// cfn-redirect entry: inlining would splice the structural body and the
	// override would never run. That forces the dep path AND skips the noop
	// short-circuits below. A root frame is never redirected here, because
	// renderEntry substitutes an overridden root's entry upstream.
	overrideChild := len(w.Stack) > 1 && w.OverrideOpKey != "" && rt.Overrides[w.OverrideOpKey] != ""
	inPlace := w.inPlace == rt
	w.inPlace = nil
	shouldDepend := overrideChild || (((!inPlace && !w.Emitter.IsRTInlined(&w.inlineCtx)) || w.inlineWouldCycle(rt.ID)) && len(w.Stack) > 1)
	if shouldDepend {
		// A child kind this emitter doesn't support gets no factory, and a dep
		// call on a missing one would cascade-remove the parent at the
		// dangling-dep stage. Treat it as an inline noop so the parent composes
		// around it, matching the "skip the slot, let identity restore the
		// original" semantic the JS side already uses for a missing entry.
		if !w.Emitter.Supports(rt) {
			return RTCode{Code: "", Type: expectedCType}
		}
		// A child proven to be the family identity composes as empty code, which also folds circular identity bodies.
		// An override child skips the gate: its body is the user's contract, not the structural identity.
		if !overrideChild && !w.disableNoopElision {
			if predicate, ok := w.Emitter.(NoopTypePredicate); ok {
				emitCtx := w.getEmitContext(w.Vλl)
				childIsNoop := predicate.IsNoopType(rt, emitCtx)
				w.putEmitContext(emitCtx)
				if childIsNoop {
					// Kept so the collect still renders the child and its findings reach the site.
					if elidedID := w.InnerPrefix + rt.ID; !slices.Contains(w.elidedDependencies, elidedID) {
						w.elidedDependencies = append(w.elidedDependencies, elidedID)
					}
					return RTCode{Code: "", Type: expectedCType}
				}
			}
		}
		// Namespaced childID, matching the factory registration key the JS-side
		// cache stores the entry under. InnerPrefix is empty for hand-constructed
		// unit-test walkers, where childID stays bare.
		childID := w.InnerPrefix + rt.ID
		emitCtx := w.getEmitContext(w.Vλl)
		callCode := w.Emitter.EmitDependencyCall(rt, childID, emitCtx)
		w.putEmitContext(emitCtx)
		// A child the noop gate proved identity never reaches this line; for an
		// emitter with no predicate the compiled noop bit isn't known at dispatch
		// time, so false is passed and the dep IS recorded.
		w.UpdateDependencies(childID, false)
		return RTCode{Code: callCode, Type: CodeE}
	}
	emitCtx := w.getEmitContext(w.Vλl)
	result := w.Emitter.Emit(rt, emitCtx, expectedCType)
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
	pathLit := ""
	if len(w.Stack) > 0 {
		pathLit = w.Stack[len(w.Stack)-1].ChildPathLiteral
	}
	w.frames++
	w.Stack = append(w.Stack, StackItem{Vλl: w.Vλl, RT: newChild, PathLiteral: pathLit, Frame: w.frames})
}

// popStack stores the emitted code on the Walker, so the root frame's code survives as w.Code, and restores
// Vλl to the parent frame's snapshot.
func (w *Walker) popStack(result RTCode) {
	if result.Code != "" {
		w.Code = result.Code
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

// argsList renders the function's parameter list; includeDefaults spells `name=defaultValue` for a
// parameter that declares a default.
func (w *Walker) argsList(includeDefaults bool) string {
	args := w.Emitter.Args()
	parts := make([]string, 0, len(args))
	for index, arg := range args {
		name := arg.Name
		if argType := innerArgType(w.FamilyTag, index); argType != "" {
			name += w.tsAnn(": " + argType)
		}
		if includeDefaults && arg.Default != "" {
			parts = append(parts, name+"="+arg.Default)
		} else {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ",")
}

// renderStaticDecl is the static function over the finalized body.
func (w *Walker) renderStaticDecl() string {
	sig, _ := staticSignatureFor(w.FamilyTag)
	if w.RootType != nil && staticWrappedRoot(w, w.RootType) {
		sig.result = "null"
	}
	return renderStaticFunction(w.FnName, sig, w.staticTypes, w.argNames(), w.Code)
}

// argNames lists the emitter's parameter names by position.
func (w *Walker) argNames() []string {
	args := w.Emitter.Args()
	names := make([]string, len(args))
	for index, arg := range args {
		names[index] = arg.Name
	}
	return names
}

// SetLocalType records the TS type of a local a static context function may take as a param.
func (w *Walker) SetLocalType(name, tsType string) {
	if w.localTypes == nil {
		w.localTypes = map[string]string{}
	}
	w.localTypes[name] = tsType
}

// staticCtxParam types one static context function param: an emitter arg by the signature, a local by its record.
func (w *Walker) staticCtxParam(name string) string {
	sig, _ := staticSignatureFor(w.FamilyTag)
	if argType := staticParamType(sig, w.staticTypes, w.argNames(), name); argType != "" {
		return name + ": " + argType
	}
	if localType, ok := w.localTypes[name]; ok {
		return name + ": " + localType
	}
	// Loop counters and for-in keys are the locals no emitter records: a key's name starts with `k` or `pk`.
	if base := strings.TrimRight(name, "0123456789"); base == "k" || base == "pk" {
		return name + ": string"
	}
	return name + ": number"
}

// innerResultAnn is the inner declaration's return-type annotation, empty unless typed.
func (w *Walker) innerResultAnn() string {
	if w.RootType == nil {
		return ""
	}
	result := innerResult(w.FamilyTag, w.RootType.ID)
	if result == "" {
		return ""
	}
	return w.tsAnn(": " + result)
}

// ClosureTypes is the factory's typed parameter and return annotations, empty unless typed.
func (w *Walker) ClosureTypes() ClosureTypes {
	if w.RootType == nil {
		return ClosureTypes{}
	}
	return closureTypes(w.Typed, w.FamilyTag, w.RootType.ID)
}

// handleCodeInterpolation reconciles a child emitter's CodeType with the parent's expected one, over the
// full cross-product so composite emits can compose CodeE / CodeS / CodeRB children.
//
// It returns the fragment WITH its post-reconciliation CodeType: a block hoisted to a context fn comes back
// as the CodeE call expression it now is. Keeping the child's stale type is what the old IIFE double-wrap
// guard absorbed: a wrapped `ctxFn0(v)` re-entering as "CodeRB" would re-wrap and drop the value.
func (w *Walker) handleCodeInterpolation(child RTCode, parentCT CodeType) RTCode {
	code := child.Code
	childCT := child.Type
	isRoot := len(w.Stack) == 1
	if isRoot {
		switch childCT {
		case CodeE:
			return RTCode{Code: "return " + code, Type: childCT}
		case CodeS:
			return RTCode{Code: addFullStop(code) + " return " + w.returnName(), Type: childCT}
		case CodeRB:
			return child
		}
	}
	if w.Static && !isRoot && staticNeedsOwnValue(code, w.Vλl) {
		// A variable-index read is never narrowed and noUncheckedIndexedAccess adds `undefined`: checks move to a typed helper.
		switch {
		case childCT == CodeE && (parentCT == CodeE || parentCT == CodeS):
			if call, ok := w.staticValueCtxFn(code, CodeE); ok {
				return RTCode{Code: call, Type: CodeE}
			}
		case childCT == CodeS && parentCT == CodeS:
			if call, ok := w.staticValueCtxFn(code, CodeS); ok {
				return RTCode{Code: call + ";", Type: CodeS}
			}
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
		return RTCode{Code: addFullStop(code), Type: childCT}
	case parentCT == CodeS && childCT == CodeRB:
		return w.wrapAsCtxFn(child)
	case parentCT == CodeRB && childCT == CodeE:
		panic("typefns: expected block but got expression — would emit useless code")
	case parentCT == CodeRB && childCT == CodeS:
		return RTCode{Code: addFullStop(code), Type: childCT}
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

// normaliseWhitespace collapses runs of spaces/tabs and repeated `;`. Newlines are preserved, since a
// template literal may rely on them.
func normaliseWhitespace(code string) string {
	var builder strings.Builder
	builder.Grow(len(code))
	prevSpace := false
	prevSemicolon := false
	for _, r := range code {
		switch {
		case r == ' ' || r == '\t':
			if !prevSpace {
				builder.WriteRune(' ')
			}
			prevSpace = true
			prevSemicolon = false
		case r == ';':
			if !prevSemicolon {
				builder.WriteRune(';')
			}
			prevSpace = false
			prevSemicolon = true
		default:
			builder.WriteRune(r)
			prevSpace = false
			prevSemicolon = false
		}
	}
	return builder.String()
}

// addFullStop ensures a snippet ends with a `;` so the next statement can concatenate without ambiguity.
func addFullStop(code string) string {
	if code == "" {
		return code
	}
	last := code[len(code)-1]
	if last == ';' || last == '}' {
		return code
	}
	return code + ";"
}

// createFnInContext registers `const ctxFn<N> = function(<params>){…}` as a context line and returns the
// call expression for the parent's expression slot. The factory-LOCAL analogue of a dep call: the block
// becomes a closure created ONCE per factory materialization instead of an IIFE allocated on every call.
// A CodeS body gets `return ` prepended; a CodeRB body carries its own returns and moves verbatim. params
// deliberately shadow the enclosing bindings BY NAME so the body text moves unchanged, which is safe because
// every outer reference in a moved block is read-only and context consts resolve through the closure.
func (w *Walker) createFnInContext(body string, codeType CodeType, params, args []string) string {
	name := w.nextLocalVar("ctxFn")
	prefix := ""
	if codeType != CodeRB {
		prefix = "return "
	}
	if w.Static {
		typed := make([]string, len(params))
		for index, param := range params {
			typed[index] = w.staticCtxParam(param)
		}
		w.ContextItems.set(name, "function "+name+"("+strings.Join(typed, ", ")+"){"+prefix+body+"}")
		return name + "(" + strings.Join(args, ",") + ")"
	}
	w.ContextItems.set(name, "const "+name+" = function("+strings.Join(params, ",")+"){"+prefix+body+"}")
	return name + "(" + strings.Join(args, ",") + ")"
}

// wrapAsCtxFn hoists an inline child's statement/return-block into a context function and returns the call
// expression, tier 3 of the dispatch ladder. Params are the emitter's own Args plus any walker-allocated
// loop counters free in the current accessor; over-passing a name the body never reads is harmless.
func (w *Walker) wrapAsCtxFn(child RTCode) RTCode {
	body := strings.TrimSpace(child.Code)
	if body == "" {
		return RTCode{Code: "", Type: CodeE}
	}
	if w.Static {
		if call, ok := w.staticValueCtxFn(body, child.Type); ok {
			return RTCode{Code: call, Type: CodeE}
		}
	}
	params := w.ctxFnParamsFor(w.Vλl)
	return RTCode{Code: w.createFnInContext(body, child.Type, params, params), Type: CodeE}
}

// variableIndexRead matches an accessor ending in an element read by a variable, `v.list[i0]` or `v.rec[k1]`.
var variableIndexRead = regexp.MustCompile(`\[[A-Za-z_$][\w$]*\]$`)

// declaredLocal matches a name the body declares itself, which never becomes a parameter.
var declaredLocal = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)`)

// functionParams matches the parameter list of a function the body declares, `function(e1, i0)`.
var functionParams = regexp.MustCompile(`\bfunction\s*[\w$]*\s*\(([^)]*)\)`)

// staticNeedsOwnValue reports a variable-index item read beyond one pass-through, which needs a narrowed, defined value.
func staticNeedsOwnValue(code, accessor string) bool {
	if !variableIndexRead.MatchString(accessor) {
		return false
	}
	uses := accessorUses(code, accessor)
	if len(uses) > 1 {
		return true
	}
	for _, end := range uses {
		if end < len(code) && (code[end] == '.' || code[end] == '[') {
			return true
		}
	}
	return len(uses) == 1
}

// accessorUses lists the end offset of each whole occurrence of accessor in code.
func accessorUses(code, accessor string) []int {
	var ends []int
	for from := 0; ; {
		index := strings.Index(code[from:], accessor)
		if index < 0 {
			return ends
		}
		start := from + index
		end := start + len(accessor)
		before := start == 0 || !isIdentPart(code[start-1]) && code[start-1] != '.'
		after := end >= len(code) || !isIdentPart(code[end])
		if before && after {
			ends = append(ends, end)
		}
		from = end
	}
}

// replaceAccessor writes name for each whole occurrence of accessor in code.
func replaceAccessor(code, accessor, name string) string {
	ends := accessorUses(code, accessor)
	var out strings.Builder
	last := 0
	for _, end := range ends {
		out.WriteString(code[last : end-len(accessor)])
		out.WriteString(name)
		last = end
	}
	out.WriteString(code[last:])
	return out.String()
}

// accessorOwner is the nearest non-member frame: a property, tuple slot or index signature reads its parent's accessor.
func (w *Walker) accessorOwner(accessor string) *reflection.RunType {
	for index := len(w.Stack) - 1; index >= 0; index-- {
		frame := w.Stack[index]
		if frame.Vλl != accessor {
			return nil
		}
		switch frame.RT.Kind {
		case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember, reflection.KindIndexSignature:
			continue
		}
		return frame.RT
	}
	return nil
}

// staticValueType spells the current node's type in the family's input form, false when it cannot.
func (w *Walker) staticValueType(node *reflection.RunType) (string, bool) {
	sig, ok := staticSignatureFor(w.FamilyTag)
	if !ok || len(sig.params) == 0 || node == nil {
		return "", false
	}
	switch sig.params[0].tsType {
	case "%T":
		if w.TypeText == nil {
			return "", false
		}
		text := w.TypeText(node)
		return text, text != "" && text != "unknown"
	case "%W", "%WP":
		if w.wirePrinter == nil {
			return "", false
		}
		form := WireExact
		if sig.params[0].tsType == "%WP" {
			form = WireParse
		}
		ctx := w.getEmitContext(w.Vλl)
		defer w.putEmitContext(ctx)
		return ctx.StaticWireText(node, form)
	}
	return "", false
}

// staticValueCtxFn hoists body into a context function taking the current value as a typed first parameter, so the
// call site's narrowing of an optional member, a union arm or an indexed item carries in.
func (w *Walker) staticValueCtxFn(body string, codeType CodeType) (string, bool) {
	accessor := w.Vλl
	names := w.argNames()
	if len(w.Stack) < 2 || len(names) == 0 {
		return "", false
	}
	owner := w.accessorOwner(accessor)
	// At the root value only a union member needs its own type: the root's is the parameter's already.
	if accessor == names[0] && (owner == nil || w.RootType == nil || owner.ID == w.RootType.ID) {
		return "", false
	}
	valueType, ok := w.staticValueType(owner)
	if !ok {
		return "", false
	}
	valueName := names[0]
	// The helper's parameter is defined: a read's `!` stays at the call site, never on a narrowed `v`.
	body = replaceAccessor(strings.ReplaceAll(body, accessor+"!", accessor), accessor, valueName)
	declared := map[string]bool{}
	for _, match := range declaredLocal.FindAllStringSubmatch(body, -1) {
		declared[match[1]] = true
	}
	// A callback's own parameter, `.map(function(e1){...})`, is bound inside the body.
	for _, match := range functionParams.FindAllStringSubmatch(body, -1) {
		for _, param := range strings.Split(match[1], ",") {
			declared[strings.TrimSpace(strings.SplitN(param, ":", 2)[0])] = true
		}
	}
	params := []string{valueName + ": " + valueType}
	arg := accessor
	if variableIndexRead.MatchString(accessor) {
		arg += "!"
	}
	args := []string{arg}
	used := map[string]bool{}
	for _, name := range identifiersIn(body) {
		used[name] = true
	}
	if !used[valueName] {
		// A body that never reads the value (`{}`'s clone is `{}`) takes no parameter for it: strict TS flags one unread.
		params, args = params[:0], args[:0]
	}
	for _, name := range names[1:] {
		if used[name] {
			params = append(params, w.staticCtxParam(name))
			args = append(args, name)
		}
	}
	for _, name := range identifiersIn(body) {
		if name != valueName && !slices.Contains(names, name) && !declared[name] && w.isLiveLocal(name) && !w.ContextItems.has(name) {
			params = append(params, w.staticCtxParam(name))
			args = append(args, name)
		}
	}
	fnName := w.nextLocalVar("ctxFn")
	prefix := ""
	if codeType == CodeE {
		prefix = "return "
	}
	call := fnName + "(" + strings.Join(args, ",") + ")"
	if reassigns(body, valueName) {
		// The body rewrites the value (`v = v.trim()`): the parameter is a copy, so it is returned and the call site stores it.
		w.ContextItems.set(fnName, "function "+fnName+"("+strings.Join(params, ", ")+"){"+strings.TrimPrefix(body, "return ")+"; return "+valueName+"}")
		return accessor + " = " + call, true
	}
	// A statement body returns nothing: the call stands as a statement.
	w.ContextItems.set(fnName, "function "+fnName+"("+strings.Join(params, ", ")+"){"+prefix+body+"}")
	return call, true
}

// reassigns reports a body that assigns name itself, not one of its members.
func reassigns(body, name string) bool {
	return regexp.MustCompile(`(^|[^.\w$])` + regexp.QuoteMeta(name) + `\s*=[^=]`).MatchString(body)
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

// identifiersIn lists the JS identifiers code reads, in first-appearance order: member names, object literal keys
// and quoted text are skipped, a template literal's `${}` holes are read. A tag literal `'t0'` or a key `{p0: v.p0}`
// read as a local would make a static helper take a parameter its caller never declares.
func identifiersIn(accessor string) []string {
	var names []string
	seen := map[string]bool{}
	// holes counts the open braces of each template literal hole being read, innermost last.
	var holes []int
	for i := 0; i < len(accessor); {
		ch := accessor[i]
		if ch == '\'' || ch == '"' {
			i = skipQuoted(accessor, i)
			continue
		}
		if ch == '`' {
			i = skipTemplateText(accessor, i+1, &holes)
			continue
		}
		if len(holes) > 0 {
			switch ch {
			case '{':
				holes[len(holes)-1]++
			case '}':
				if holes[len(holes)-1] == 0 {
					holes = holes[:len(holes)-1]
					i = skipTemplateText(accessor, i+1, &holes)
					continue
				}
				holes[len(holes)-1]--
			}
		}
		if isIdentStart(ch) {
			start := i
			for i < len(accessor) && isIdentPart(accessor[i]) {
				i++
			}
			if start > 0 && accessor[start-1] == '.' {
				continue
			}
			if isObjectKey(accessor, start, i) {
				continue
			}
			name := accessor[start:i]
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
			continue
		}
		i++
	}
	return names
}

// skipQuoted returns the index just past the string literal that opens at start, escapes included.
func skipQuoted(text string, start int) int {
	quote := text[start]
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		}
	}
	return len(text)
}

// skipTemplateText returns the index past a template literal's text from start: past its closing backtick, or past
// the `${` of its next hole, which it pushes on holes.
func skipTemplateText(text string, start int, holes *[]int) int {
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			return i + 1
		case '$':
			if i+1 < len(text) && text[i+1] == '{' {
				*holes = append(*holes, 0)
				return i + 2
			}
		}
	}
	return len(text)
}

// isObjectKey reports the identifier text[start:end] written as an object literal key or a typed binding: right after
// `{` or `,`, right before a single `:`. A computed key `[p0]:` and a shorthand `{p0}` stay reads.
func isObjectKey(text string, start, end int) bool {
	before := start - 1
	for before >= 0 && text[before] == ' ' {
		before--
	}
	if before < 0 || (text[before] != '{' && text[before] != ',') {
		return false
	}
	after := end
	for after < len(text) && text[after] == ' ' {
		after++
	}
	return after < len(text) && text[after] == ':' && (after+1 >= len(text) || text[after+1] != ':')
}

func isIdentStart(ch byte) bool {
	return ch == '_' || ch == '$' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

// isLiveLocal reports an allocated local whose frame is still on the stack: a popped sibling's is out of scope.
func (w *Walker) isLiveLocal(name string) bool {
	if !w.isAllocatedLocal(name) {
		return false
	}
	frame := w.localFrames[name]
	if frame == 0 {
		return true
	}
	for _, item := range w.Stack {
		if item.Frame == frame {
			return true
		}
	}
	return false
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
