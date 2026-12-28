package typefunctions

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// PureFnDepUse pairs a pure-fn dep with the call sites that demanded it, so purefn-not-registered anchors at the user's createX<T>().
// Sites is empty for a transitively-reached child entry, and the resolver falls back to a file-less diagnostic.
type PureFnDepUse struct {
	Dep   protocol.PureFnDep
	Sites []diagnostics.Site
}

// ProvenanceKey addresses one RENDERED ENTRY's provenance: the type id plus the entry's family tag.
// A finding is family-specific, and keyed by id alone a `createValidateFn<T>()` site heard the JSON encoder's findings too.
func ProvenanceKey(typeID, familyTag string) string {
	return typeID + "\x00" + familyTag
}

// RenderOpts threads the per-session disk cache into the per-entry collectors; the zero value disables caching.
// Disk-layer errors never panic: a read failure falls through to a fresh compile, a write failure is logged and ignored.
type RenderOpts struct {
	// Store is the on-disk RT cache. Nil disables caching.
	Store *diskcache.Store
	// Lookup resolves structural ids ↔ short hashes; required when Store is
	// non-nil. The resolver passes its runtype.Cache here.
	Lookup diskcache.HashLookup
	// ThrowSitePath spells a call site's file in a runtime error message; nil keeps the site's own spelling.
	ThrowSitePath func(string) string
	// DiagSink is where the walker appends compile-time diagnostics from root-throw / silent-skip sites.
	// Nil disables emission, which keeps tests that don't care about the per-call-site fan-out quiet.
	DiagSink *[]diagnostics.Diagnostic
	// PureFnDepSink collects every pure-fn dep recorded while rendering a LIVE
	// entry body, paired with the call sites that demanded the entry, so a dep
	// with no registration surfaces purefn-not-registered at those sites. Noop, alwaysThrow
	// and disk-cache-hit entries contribute nothing (no `utl.getPureFn` call, or
	// no walk at all), so a warm cache validates only what was recomputed. Nil
	// disables collection; the parallel fan-out shards it per goroutine like DiagSink.
	PureFnDepSink *[]PureFnDepUse
	// JSEngine runs the format-pattern checks, the authority for pattern
	// mockSamples (real `new RegExp` semantics). Nil fails them closed with format-no-js-runtime.
	JSEngine jsengine.Engine
	// PatternGenFailures (keyed `source \x00 flags`) come from the pattern-sample pass, which runs before the collects.
	// With the mirrored PatternSampleCount, the generation-failed lane tells disabled (count 0) from failed.
	PatternSampleCount int
	PatternGenFailures map[string]formats.PatternGenFailure
	// MaxUnknownKeys mirrors the resolver knob; 0 means constants.DefaultMaxUnknownKeys.
	MaxUnknownKeys int
	// FixedTuples mirrors the resolver knob: the fixed-length tuple wire, read through EmitContext.FixedTuples.
	FixedTuples bool
	// Profile is read through EmitContext.Profile.
	Profile target.Profile
	// ClassRegistrations are the registered classes by type id, scriptc only; read through EmitContext.ClassRegistration.
	ClassRegistrations map[string]ClassRegistration
	// ClassWires maps each class a `serialize` handler writes to what it returns, on every target: "" prints `any`.
	ClassWires map[string]string
	// PlainStringifyIDs: roots no optional function member flows into skip the `unknown` cast (scriptc_stringify.go).
	PlainStringifyIDs map[string]bool
	// ProvenanceSites maps an entry (ProvenanceKey) to the sites whose TYPE reaches it, as throw messages and pure-fn deps name.
	ProvenanceSites map[string][]diagnostics.Site
	// RootedSites keeps the sites that NAME the id, the only ones a walk reports at; ReportReachedFindings covers the rest.
	RootedSites map[string][]diagnostics.Site
	// InlineMode is folded into the disk fingerprint, so the two modes never share cache entries.
	InlineMode constants.InlineMode
	// EmitMode selects what each fn entry ships: EmitCode (body string, factory
	// rebuilt via `new Function` on first lookup), EmitFunctions (live factory,
	// `code` derived lazily), or EmitBoth for runtimes that disallow
	// `new Function` (WorkerD, browser CSP) yet read `.code`.
	EmitMode constants.EmitMode
	// RefTable resolves child ref ids during a collect. The resolver passes the
	// FULL session cache, so a collect whose dump.RunTypes is a per-request
	// projection still resolves children interned while scanning another file.
	// Nil falls back to indexing dump.RunTypes (the unit-test shape).
	RefTable map[string]*reflection.RunType
	// Facts memoizes the canonical-node subtree predicates across every collect of
	// one dispatch. See FactsTable.
	Facts *FactsTable
}

// familyOp recovers the operation emitting entries under a cache-module's family Tag; panics on an unknown tag.
// Every cache key derives from the operation registry, NEVER from settings.Tag, so this lookup is the single bridge.
func familyOp(settings constants.CacheModuleSettings) operations.Operation {
	op, ok := operations.ByFamilyTag(settings.Tag)
	if !ok {
		panic(fmt.Sprintf("typefns: no operation registered for family tag %q", settings.Tag))
	}
	return op
}

// innerPrefix is a family's inner-fn name prefix: the registry's plain (default-variant) fnHash plus `_`.
// It also namespaces the JS cache key, and same-family child deps resolve to it, so a variant root uses plain children.
func innerPrefix(settings constants.CacheModuleSettings) string {
	return operations.PlainHash(familyOp(settings).Name) + "_"
}

// variantKey is an entry's cache key: `<plainFhash>_<id>` for the plain variant, `<variantFhash>_<id>` otherwise.
// The variant fhash folds the option NAMES in: FnHashFor(validate, [numberTypeof]) keys that variant of validate.
func variantKey(settings constants.CacheModuleSettings, suffix string, options []string, id string, rejectCircular bool) string {
	op := familyOp(settings)
	if suffix == "" && !rejectCircular {
		return operations.PlainHash(op.Name) + "_" + id
	}
	return operations.FnHashFor(op, options, "", rejectCircular) + "_" + id
}

// ExtraRoot is one (type id, variant) the cross-family fixpoint asks a family to render beyond its call-site demand.
// The variant fields are empty for a plain edge and carry the referring walker's options when the edge names a variant.
type ExtraRoot struct {
	ID            string
	VariantSuffix string
	Options       []string
}

// CollectFamilyEntries compiles one family's demanded cache entries: one per demanded (root, variant) plus the
// transitive closure of same-family child factories they reference. Each entry's Deps carry BOTH the same-family
// child deps and the cross-family edges, whose foreign entries the resolver's cross-family fixpoint renders.
//
// extraRoots seeds roots beyond the family's own call-site demand, each collected as its own entry plus its
// same-family closure; its variant fields are empty for a plain edge and carry the referring walker's options
// when the edge names a variant entry.
//
// With no dump.Sites and no extraRoots the collector emits a factory for every interned RunType the emitter
// supports, the unit-test (and embedded-API) shape predating demand scoping.
//
// Pure-fn deps are intentionally NOT module deps: a pure fn registers itself at its own `registerPureFnFactory`
// call site when the defining module is imported, always before any factory materializes.
func CollectFamilyEntries(dump protocol.Dump, settings constants.CacheModuleSettings, emitter Emitter, innerPrefix string, opts RenderOpts, extraRoots []ExtraRoot) entrymodules.Graph {
	// Cache entries store every child slot as a ref (`{kind: -1, id: …}`), so
	// without this table the walker would dispatch on the placeholder kind and
	// panic. opts.RefTable (the full session cache) wins when provided, so a
	// collect resolves children the per-request dump.RunTypes may not contain.
	refTable := opts.RefTable
	if refTable == nil {
		refTable = make(map[string]*reflection.RunType, len(dump.RunTypes))
		for _, runType := range dump.RunTypes {
			if runType == nil || runType.ID == "" {
				continue
			}
			refTable[runType.ID] = runType
		}
	}

	graph := make(entrymodules.Graph, len(dump.RunTypes))

	type queuedChild struct {
		id            string
		variantSuffix string
		options       []string
	}
	queued := make(map[string]bool)
	var childQueue []queuedChild
	enqueueChildren := func(deps []string, parentSuffix string, parentOptions []string) {
		variantPrefix := variantKey(settings, parentSuffix, parentOptions, "", false)
		for _, dep := range deps {
			childSuffix, childOptions := parentSuffix, parentOptions
			childHash, own := strings.CutPrefix(dep, variantPrefix)
			if !own {
				if childHash, own = strings.CutPrefix(dep, innerPrefix); !own {
					continue
				}
				childSuffix, childOptions = "", nil
			}
			key := childSuffix + "\x00" + childHash
			if queued[key] {
				continue
			}
			queued[key] = true
			childQueue = append(childQueue, queuedChild{id: childHash, variantSuffix: childSuffix, options: childOptions})
		}
	}

	// Under scriptc a plain wire-side entry delegates to its typed-input sibling, unless that sibling is a noop or throws.
	renderTypedDelegateEntry := func(runType *reflection.RunType, suffix string, options []string, rejectCircular bool,
		renderEntry func(*reflection.RunType, string, []string, bool) ([]string, bool), enqueue func([]string, string, []string)) (entryRender, bool) {
		typedOptions, ok := typedDelegateOptions(runType, refTable, settings, emitter.FamilyOptions(), options, opts)
		if !ok {
			return entryRender{}, false
		}
		typedSuffix := constants.ValidateVariantSuffix(typedOptions)
		typedDeps, ok := renderEntry(runType, typedSuffix, typedOptions, rejectCircular)
		typedKey := variantKey(settings, typedSuffix, typedOptions, runType.ID, rejectCircular)
		if typedEntry := graph[typedKey]; !ok || typedEntry == nil || typedEntry.Throw != nil || typedEntry.IsNoop {
			return entryRender{}, false
		}
		enqueue(typedDeps, typedSuffix, typedOptions)
		innerName := variantKey(settings, suffix, options, runType.ID, rejectCircular)
		return renderTypedDelegate(runType, settings, opts, innerName, typedKey), true
	}

	// renderEntry is idempotent via graph dedup; an unsupported child's CodeNS drops the factory (see codetype.go).
	var renderEntry func(runType *reflection.RunType, suffix string, options []string, rejectCircular bool) ([]string, bool)
	renderEntry = func(runType *reflection.RunType, suffix string, options []string, rejectCircular bool) ([]string, bool) {
		if runType == nil || !emitter.Supports(runType) {
			return nil, false
		}
		entryID := variantKey(settings, suffix, options, runType.ID, rejectCircular)
		if existing, exists := graph[entryID]; exists {
			return existing.Deps, true
		}
		// Option variants and the armed variant change behaviour an override can't express, so emit structurally.
		if !rejectCircular && suffix == "" {
			if cfnID := overrideHashForTag(runType, settings.Tag); cfnID != "" {
				graph.Add(buildRedirectEntry(entryID, settings.Tag, runType, cfnID, opts))
				return nil, true // a redirect has no same-family child deps
			}
		}
		rendered, delegated := renderTypedDelegateEntry(runType, suffix, options, rejectCircular, renderEntry, enqueueChildren)
		if !delegated {
			rendered = renderEntryWithDeps(runType, settings, emitter, innerPrefix, refTable, opts, suffix, options, rejectCircular)
		}
		if rendered.args == nil {
			return nil, false
		}
		entry := &entrymodules.Entry{
			Key:       entryID,
			Kind:      entrymodules.KindTypeFn,
			FamilyTag: settings.Tag,
			Args:      holeifyArgs(rendered.args),
			// Same-family deps are hard: the body calls them unconditionally, so absence cascades.
			// Cross-family and pure-fn deps are soft (`?.fn(…) ?? true`, or registered first); SoftDeps still imports and binds them.
			Deps:     append([]string(nil), rendered.deps...),
			SoftDeps: append(append([]string(nil), rendered.crossFamilyDeps...), rendered.pureFnDeps...),
			FnArgs:   rendered.args,
			IsNoop:   rendered.isNoop,
		}
		entry.Throw = rendered.throws
		entry.Findings = rendered.findings
		entry.Elided = rendered.elided
		entry.TypeNames = rendered.typeNames
		graph.Add(entry)
		// An elided child is rendered for its findings only; pruning drops it from the output again.
		return slices.Concat(rendered.deps, rendered.elided), true
	}

	if len(dump.Sites) > 0 || len(extraRoots) > 0 {
		// Demand-driven: a type only passed to getRunTypeId, or to another family's createX, leaves no entry here.
		demand := collectFamilyDemand(dump.Sites, settings.Tag)
		// Sorted roots keep walk, disk-cache write and diagnostics order stable across runs.
		rootIDs := make([]string, 0, len(demand))
		for rootID := range demand {
			rootIDs = append(rootIDs, rootID)
		}
		sort.Strings(rootIDs)
		for _, rootID := range rootIDs {
			root := refTable[rootID]
			if root == nil {
				continue
			}
			demands := demand[rootID]
			sort.Slice(demands, func(i, j int) bool {
				if demands[i].VariantSuffix != demands[j].VariantSuffix {
					return demands[i].VariantSuffix < demands[j].VariantSuffix
				}
				// Plain before armed, for a deterministic emit order.
				return !demands[i].RejectCircular && demands[j].RejectCircular
			})
			for _, demanded := range demands {
				// The redirect calls no primitive, and structural emit could alwaysThrow on the very type the user overrode.
				if composedByOverride(root, demanded.ComposedBy) {
					continue
				}
				if deps, ok := renderEntry(root, demanded.VariantSuffix, demanded.Options, demanded.RejectCircular); ok {
					enqueueChildren(deps, demanded.VariantSuffix, demanded.Options)
				}
			}
		}
		// Extra roots pull their same-family closure like demand roots; sorted for the same determinism.
		sortedExtra := append([]ExtraRoot(nil), extraRoots...)
		sort.Slice(sortedExtra, func(i, j int) bool {
			if sortedExtra[i].ID != sortedExtra[j].ID {
				return sortedExtra[i].ID < sortedExtra[j].ID
			}
			return sortedExtra[i].VariantSuffix < sortedExtra[j].VariantSuffix
		})
		for _, extra := range sortedExtra {
			key := extra.VariantSuffix + "\x00" + extra.ID
			if queued[key] {
				continue
			}
			queued[key] = true
			root := refTable[extra.ID]
			if root == nil {
				continue
			}
			if deps, ok := renderEntry(root, extra.VariantSuffix, extra.Options, false); ok {
				enqueueChildren(deps, extra.VariantSuffix, extra.Options)
			}
		}
		for len(childQueue) > 0 {
			item := childQueue[len(childQueue)-1]
			childQueue = childQueue[:len(childQueue)-1]
			child := refTable[item.id]
			if child == nil {
				continue
			}
			if deps, ok := renderEntry(child, item.variantSuffix, item.options, false); ok {
				enqueueChildren(deps, item.variantSuffix, item.options)
			}
		}
	} else {
		// Unit-test path with no call-site demand; the resolver-level cascade prunes parents of unsupported children.
		for _, runType := range dump.RunTypes {
			if runType == nil || !emitter.Supports(runType) {
				continue
			}
			renderEntry(runType, "", nil, false)
		}
	}

	return graph
}

// adoptsFindingsOf maps a family tag to the tag it takes its union verdict from (operations.Operation.VerdictFrom).
var adoptsFindingsOf = func() map[string]string {
	adopts := map[string]string{}
	for _, op := range operations.All() {
		if from, ok := operations.ByName(op.VerdictFrom); ok {
			adopts[op.FamilyTag] = from.FamilyTag
		}
	}
	return adopts
}()

// ReportReachedFindings reports at each site the throws and findings of the entries its function reaches.
// Runs once after the cross-family fixpoint: findings travel through entries of another family too.
// Cost, measured on 120 types x 5 families: the walk 1.4 ms and the elided renders ~15 ms of a 198 ms request.
func ReportReachedFindings(graph entrymodules.Graph, opts RenderOpts) {
	if opts.DiagSink == nil {
		return
	}
	reported := map[string]bool{}
	for _, diagnostic := range *opts.DiagSink {
		reported[reachedThrowKey(diagnostic.Code, diagnostic.Args, diagnostic.Site)] = true
	}
	report := func(finding diskcache.CachedDiagnostic, site diagnostics.Site) {
		reportKey := reachedThrowKey(finding.Code, finding.Args, site)
		if !reported[reportKey] {
			reported[reportKey] = true
			*opts.DiagSink = append(*opts.DiagSink, diagnostics.New(finding.Code, site, finding.Args...))
		}
	}
	keys := make([]string, 0, len(graph))
	for key, entry := range graph {
		if entry.Kind == entrymodules.KindTypeFn && entry.Throw == nil {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		sites := opts.RootedSites[entryProvenanceKey(graph[key])]
		if len(sites) == 0 {
			continue
		}
		// Every reached throw, another family's too: whichever entry materializes first decides the runtime code.
		throwing, adopted := reachableFindings(graph, key)
		findings := append(throwing, adopted...)
		for _, site := range sites {
			for _, finding := range findings {
				report(finding, site)
			}
		}
	}
}

// ReachingSite is a marker call site whose function reaches an entry, with the key of the entry that call demanded.
type ReachingSite struct {
	Site    diagnostics.Site
	RootKey string
}

// ReachingSites maps every entry key to the call sites whose function reaches it. One call can root an entry and
// the entry it calls (`createJsonParseFn` roots the JSON parse and the parse it runs): the site goes to the outer one.
func ReachingSites(graph entrymodules.Graph, rooted map[string][]diagnostics.Site) map[string][]ReachingSite {
	rootKeys := make([]string, 0, len(graph))
	for key, entry := range graph {
		if entry.Kind == entrymodules.KindTypeFn && len(rooted[entryProvenanceKey(entry)]) > 0 {
			rootKeys = append(rootKeys, key)
		}
	}
	sort.Strings(rootKeys)
	reach := make(map[string][]string, len(rootKeys))
	for _, rootKey := range rootKeys {
		reach[rootKey] = reachableKeys(graph, rootKey)
	}
	out := make(map[string][]ReachingSite, len(graph))
	for _, rootKey := range rootKeys {
		for _, site := range rooted[entryProvenanceKey(graph[rootKey])] {
			if calledByOuterRoot(graph, rooted, reach, rootKey, site) {
				continue
			}
			for _, key := range reach[rootKey] {
				out[key] = append(out[key], ReachingSite{Site: site, RootKey: rootKey})
			}
		}
	}
	return out
}

// reachableKeys is rootKey plus every entry it reaches through Deps, SoftDeps and Elided.
func reachableKeys(graph entrymodules.Graph, rootKey string) []string {
	visited := map[string]bool{rootKey: true}
	order := []string{}
	stack := []string{rootKey}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		order = append(order, current)
		entry, ok := graph[current]
		if !ok {
			continue
		}
		for _, dep := range slices.Concat(entry.Deps, entry.SoftDeps, entry.Elided) {
			if !visited[dep] {
				visited[dep] = true
				stack = append(stack, dep)
			}
		}
	}
	return order
}

// calledByOuterRoot reports another root at the same site that reaches rootKey without rootKey reaching it back.
func calledByOuterRoot(graph entrymodules.Graph, rooted map[string][]diagnostics.Site, reach map[string][]string, rootKey string, site diagnostics.Site) bool {
	for outerKey, outerReach := range reach {
		if outerKey == rootKey || !slices.Contains(outerReach, rootKey) || slices.Contains(reach[rootKey], outerKey) {
			continue
		}
		if slices.Contains(rooted[entryProvenanceKey(graph[outerKey])], site) {
			return true
		}
	}
	return false
}

// entryTypeID strips the `<fnHash>_` prefix off a type-fn entry key, if it has one.
func entryTypeID(entry *entrymodules.Entry) string {
	if _, typeID, ok := splitNamespacedHash(entry.Key); ok {
		return typeID
	}
	return entry.Key
}

// EntryTypeID is entryTypeID for a caller outside the package.
func EntryTypeID(entry *entrymodules.Entry) string {
	return entryTypeID(entry)
}

func entryProvenanceKey(entry *entrymodules.Entry) string {
	return ProvenanceKey(entryTypeID(entry), entry.FamilyTag)
}

// reachableFindings returns, in walk order, the throws and own- or adopted-family findings reachable from an entry.
func reachableFindings(graph entrymodules.Graph, entryID string) (throwing, adoptedFindings []diskcache.CachedDiagnostic) {
	adopted := adoptsFindingsOf[graph[entryID].FamilyTag]
	visited := map[string]bool{entryID: true}
	stack := []string{entryID}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entry, ok := graph[current]
		if !ok {
			continue
		}
		for _, dep := range slices.Concat(entry.Deps, entry.SoftDeps, entry.Elided) {
			if visited[dep] {
				continue
			}
			visited[dep] = true
			depEntry, ok := graph[dep]
			if !ok || depEntry.Kind != entrymodules.KindTypeFn {
				continue
			}
			if depEntry.Throw != nil {
				throwing = append(throwing, *depEntry.Throw)
			}
			// A throwing entry's own notes come too, as when the same type is inlined into the caller's walk.
			if depEntry.FamilyTag == graph[entryID].FamilyTag || (adopted != "" && depEntry.FamilyTag == adopted) {
				for _, finding := range depEntry.Findings {
					// A root-scoped finding is about that entry as a marker's root, never about a site reaching it.
					if diagnostics.ScopeOf(finding.Code) != diagnostics.ScopeRoot {
						adoptedFindings = append(adoptedFindings, finding)
					}
				}
			}
			if depEntry.Throw == nil {
				stack = append(stack, dep)
			}
		}
	}
	return throwing, adoptedFindings
}

func reachedThrowKey(code string, args []string, site diagnostics.Site) string {
	return fmt.Sprintf("%s\x00%s\x00%s:%d:%d", code, strings.Join(args, "\x01"), site.FilePath, site.StartLine, site.StartCol)
}

// collectFamilyDemand groups familyTag's demands per runtype id, deduped so N identical sites yield one entry.
func collectFamilyDemand(sites []protocol.Site, familyTag string) map[string][]protocol.SiteDemand {
	bySuffix := make(map[string]map[string]protocol.SiteDemand)
	// Armed and plain share a suffix, so fold RejectCircular in or the armed entry loses its guard.
	dedupKey := func(demanded protocol.SiteDemand) string {
		if demanded.RejectCircular {
			return demanded.VariantSuffix + "~C"
		}
		return demanded.VariantSuffix
	}
	for _, site := range sites {
		if site.ID == "" || len(site.Demand) == 0 {
			continue
		}
		for _, demanded := range site.Demand {
			if demanded.FamilyTag != familyTag {
				continue
			}
			typeID := demanded.EntryTypeID(site)
			if bySuffix[typeID] == nil {
				bySuffix[typeID] = make(map[string]protocol.SiteDemand)
			}
			key := dedupKey(demanded)
			// A direct demand, or two different composites, clears ComposedBy, so the primitive still renders.
			if existing, exists := bySuffix[typeID][key]; exists && (existing.ComposedBy == "" || existing.ComposedBy != demanded.ComposedBy) {
				demanded.ComposedBy = ""
			}
			bySuffix[typeID][key] = demanded
		}
	}
	out := make(map[string][]protocol.SiteDemand, len(bySuffix))
	for id, suffixes := range bySuffix {
		for _, demanded := range suffixes {
			out[id] = append(out[id], demanded)
		}
	}
	return out
}

// entryRender is one (RunType, variant) compiled to its tuple tail; `args` is nil when the entry is skipped.
// `deps` (same-family) drive the demand worklist; `crossFamilyDeps` feed the resolver's cross-family fixpoint.
// crossFamilyDeps is rebuilt from the persisted CrossFamilyRefs on a disk-cache hit too.
type entryRender struct {
	// args is the tuple tail before holes are cut; renderFnArgs gives its argument text.
	args            []string
	deps            []string
	crossFamilyDeps []string
	// pureFnDeps land on SoftDeps so the deps thunk registers each pure fn before the body runs; persisted as PureFnRefs.
	// Live path only: noop / alwaysThrow / redirect entries reach no pure fn.
	pureFnDeps []string
	// isNoop marks a short-form tuple whose runtime fn is the family identity, so consumers can elide references to it.
	isNoop bool
	// throws is the root code (and its args) of an alwaysThrow entry, so a parent that calls it can report it too.
	throws *diskcache.CachedDiagnostic
	// findings are the entry's own diagnostics, live or from the disk cache, for a site that reaches it across families.
	findings []diskcache.CachedDiagnostic
	// elided are the children the noop gate left out of the body: queued for rendering, never linked as deps.
	elided []string
	// typeNames is empty for untyped text; persisted as TypeNames.
	typeNames []codenode.TypeName
}

// compileEntry compiles again when a large type repeats: only a whole first walk can tell, and it already wrote one copy.
// What both walks report is the same finding twice, which diagnostics.Dedupe drops.
func compileEntry(setup func() *Walker) (*Walker, compiledFn) {
	walker := setup()
	compiled := walker.Compile()
	if shared := walker.repeats.Repeated; len(shared) > 0 {
		walker = setup()
		walker.repeats = reflection.NewRepeatTracker(shared)
		compiled = walker.Compile()
	}
	return walker, compiled
}

// renderEntryWithDeps compiles one RunType into its tuple tail and dependency hashes.
// `g_<key>` is only the closure's printed name, so stack traces show the same identity.
// A stale structural id, hash or TypeName is a disk-cache miss, and cache errors never fail the build.
func renderEntryWithDeps(runType *reflection.RunType, settings constants.CacheModuleSettings, emitter Emitter, innerPrefix string, refTable map[string]*reflection.RunType, opts RenderOpts, variantSuffix string, variantOptions []string, rejectCircular bool) entryRender {
	innerName := variantKey(settings, variantSuffix, variantOptions, runType.ID, rejectCircular)

	// An option variant is one cheap extra root, so it stays session-rendered.
	// The armed circular variant shares the PLAIN basename with a different body, so it must never touch that cache.
	cacheTag := settings.Tag
	// A program's class registrations reshape bodies the (id, tag) key cannot tell apart, so they bypass the disk cache.
	diskCacheable := !rejectCircular && variantSuffix == "" && len(opts.ClassRegistrations) == 0 && len(opts.ClassWires) == 0
	if diskCacheable {
		if cached, ok := tryReadCachedEntry(runType, settings, cacheTag, innerPrefix, refTable, opts); ok {
			// CrossFamilyRefs and IsNoop are persisted, so a hit returns what a fresh walk would.
			return cached
		}
	}

	setup := func() *Walker {
		walker := NewWalker(runType, innerName, emitter)
		walker.Typed = opts.EmitMode.EmitsTypes()
		walker.FamilyTag = settings.Tag
		walker.inlineCtx.InlineAllInternal = opts.InlineMode.AllInternal()
		walker.RefTable = refTable
		walker.facts = opts.Facts
		// typedInput propagates to same-family children so nested named structs stay on scriptc's flat-struct path.
		walker.InnerPrefix = innerPrefix
		walker.VariantPrefix = variantKey(settings, variantSuffix, variantOptions, "", false)
		if slices.Contains(variantOptions, constants.TypedInputOption) {
			walker.InnerPrefix = walker.VariantPrefix
		}
		walker.OverrideOpKey = overrideOpKeyForTag(settings.Tag)
		if len(variantOptions) > 0 {
			walker.VariantOptions = make(map[string]bool, len(variantOptions))
			for _, name := range variantOptions {
				walker.VariantOptions[name] = true
			}
		}
		if rejectCircular {
			// The skeleton is nil for an acyclic type, where the guard is a no-op.
			walker.RejectCircular = true
			walker.CircularSkeleton = buildCircularSkeleton(runType, refTable, walker.options.wireSkeleton, walker.options.compactWireSkeleton)
		}
		// EmitDiagnostic fans each recorded code out across every call site referencing this RT.
		walker.DiagSink = opts.DiagSink
		walker.JSEngine = opts.JSEngine
		walker.PatternSampleCount = opts.PatternSampleCount
		walker.PatternGenFailures = opts.PatternGenFailures
		walker.MaxUnknownKeys = opts.MaxUnknownKeys
		walker.FixedTuples = opts.FixedTuples
		walker.Profile = opts.Profile
		walker.ClassRegistrations = opts.ClassRegistrations
		walker.ClassWires = opts.ClassWires
		provenanceKey := ProvenanceKey(runType.ID, settings.Tag)
		if opts.ProvenanceSites != nil {
			walker.rootProvenance = opts.ProvenanceSites[provenanceKey]
		}
		if opts.RootedSites != nil {
			walker.rootedProvenance = opts.RootedSites[provenanceKey]
		}
		return walker
	}
	walker, compiled := compileEntry(setup)
	if compiled.isUnsupported {
		if walker.options.partialCoverage {
			// No args, so no entry. Never disk-cached: a later build may have the code.
			return entryRender{}
		}
		// Report the alwaysThrow's code at build time too, so the user sees the cause before runtime.
		diagLeaf := walker.UnsupportedLeaf
		diagCode := diagnostics.CodeUnsupportedLeafNoCode
		if code := emitter.DiagCodeForLeaf(diagLeaf, walker.resolveRef); code != "" {
			diagCode = code
		}
		diagArgs := []string{leafKindLabel(diagLeaf, walker.resolveRef)}
		if label := emitter.DiagLabelForLeaf(diagLeaf); label != "" && diagCode != diagnostics.CodeUnsupportedLeafNoCode {
			diagArgs = []string{label}
		} else if diagLeaf != nil && reflection.ValueNonData(diagLeaf, walker.resolveRef) == reflection.NonDataAllSkipped {
			diagArgs = []string{nonDataTypeLabel(diagLeaf, walker.resolveRef), allSkippedPartsLabel(diagLeaf, walker.resolveRef)}
		}
		walker.EmitDiagnostic(diagCode, diagArgs...)
		// Never disk-cached: the message names this build's call site, which a warm hit would freeze.
		provenance := walker.throwProvenance()
		// Only the first site is named, and the slice is the walker's own.
		if opts.ThrowSitePath != nil && len(provenance) > 0 {
			provenance = slices.Clone(provenance)
			provenance[0].FilePath = opts.ThrowSitePath(provenance[0].FilePath)
		}
		return entryRender{args: alwaysThrowArgs(runType, innerName, diagCode, diagArgs, provenance), throws: &diskcache.CachedDiagnostic{Code: diagCode, Args: diagArgs}, findings: walker.findings}
	}
	// The noop verdict comes from the type-graph predicate; the compiled shape is only a tripwire:
	// a predicate claiming identity over a live body would swap a real transform for the noop, silently corrupting data.
	isNoop := compiled.isNoop
	if walker.CircularSkeleton != nil {
		// The guard prologue must run, so an armed entry never collapses to the noop.
		isNoop = false
	} else {
		predicateCtx := walker.getEmitContext(walker.accessor)
		isNoop = emitter.IsNoopType(runType, predicateCtx)
		walker.putEmitContext(predicateCtx)
		if isNoop && !compiled.isNoop {
			fmt.Fprintf(os.Stderr,
				"mion: noop-predicate mismatch for %s_%s (%s): IsNoopType claims identity but the compiled body is not — shipping the live body; fix the predicate arm to mirror the emitter\n",
				settings.Tag, runType.ID, rtTypeName(runType))
			isNoop = false
		}
	}
	// Short-form tail: the JS side supplies the family identity `fn`, so a parent's `<hash>.fn(v)` hits a real function.
	if isNoop {
		args := []string{
			quoteJS(innerName),
			quoteJS(rtTypeName(runType)),
			"undefined", // code — holed by renderFnArgs (runtime uses the family noop identity)
			"true",      // isNoop — kept: the signal that selects the noop fn
		}
		if diskCacheable {
			// A noop body emits no dep calls, so nothing is registered.
			writeCachedEntry(runType, settings, cacheTag, innerPrefix, args, nil, walker.elidedDependencies, walker.readNodes, nil, nil, nil, true, walker.findings, opts)
		}
		return entryRender{args: args, isNoop: true, findings: walker.findings, elided: walker.elidedDependencies}
	}
	closure := newFactory(walker.FnName, compiled.utl, compiled.declarations, compiled.inner)
	// `code` lets a consumer holding only serialized data rebuild the fn via `new Function('utl', code)`.
	// A dep-less EmitCode entry ends at `code`; in EmitFunctions the factory blocks the trim, so defaults become holes.
	codeArg, createRTFnArg, typeNames := closure.slots(opts.EmitMode)
	deps := append([]string(nil), walker.RTDependencies...)
	crossFamilyDeps := append([]string(nil), walker.CrossFamilyDeps...)
	args := []string{
		quoteJS(innerName),
		quoteJS(rtTypeName(runType)),
		codeArg,
		boolJS(isNoop),
		rtDependenciesSlot(deps, crossFamilyDeps),
		pureFnDepsJS(walker.PureFnDependencies),
		createRTFnArg,
	}
	// Only the live path emits getPureFn calls, so this is the complete set a fresh walk contributes.
	// Each dep carries this root's call sites, so a missing one squiggles at the user's createX<T>().
	if opts.PureFnDepSink != nil {
		for _, dep := range walker.PureFnDependencies {
			*opts.PureFnDepSink = append(*opts.PureFnDepSink, PureFnDepUse{Dep: dep, Sites: walker.rootProvenance})
		}
	}
	pureFnDeps := pureFnDepKeys(walker.PureFnDependencies)
	if diskCacheable {
		writeCachedEntry(runType, settings, cacheTag, innerPrefix, args, deps, walker.elidedDependencies, walker.readNodes, crossFamilyDeps, pureFnDeps, typeNames, false, walker.findings, opts)
	}
	return entryRender{args: args, deps: deps, crossFamilyDeps: crossFamilyDeps, pureFnDeps: pureFnDeps, findings: walker.findings, elided: walker.elidedDependencies, typeNames: typeNames}
}

// pureFnDepKeys projects the walker's recorded deps down to the pure-fn ids the SoftDeps / disk cache carry.
func pureFnDepKeys(deps []protocol.PureFnDep) []string {
	if len(deps) == 0 {
		return nil
	}
	keys := make([]string, len(deps))
	for i, dep := range deps {
		keys[i] = dep.ID
	}
	return keys
}

// tryReadCachedEntry loads a cached entryRender; a ref whose hash, TypeName or union order changed is a miss.
// The read-time hash checks make re-namespacing the refs lossless, so a hit equals what a fresh walk would produce.
func tryReadCachedEntry(runType *reflection.RunType, settings constants.CacheModuleSettings, cacheTag string, innerPrefix string, refTable map[string]*reflection.RunType, opts RenderOpts) (entryRender, bool) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return entryRender{}, false
	}
	expectedStructural := opts.Lookup.StructuralForHash(runType.ID)
	if expectedStructural == "" {
		// Should not happen for an entry in the current dump; without the reverse mapping the file can't be verified.
		return entryRender{}, false
	}
	entry, ok, err := opts.Store.ReadRT(runType.ID, cacheTag)
	if err != nil || !ok || entry == nil || len(entry.Args) == 0 {
		return entryRender{}, false
	}
	if string(entry.StructuralID) != expectedStructural || !nodeRefsLive(entry.NodeRefs, cacheTag, refTable, opts) {
		return entryRender{}, false
	}
	deps, ok := liveChildHashes(entry.ChildRefs, innerPrefix, opts)
	if !ok {
		return entryRender{}, false
	}
	elided, ok := liveChildHashes(entry.ElidedRefs, innerPrefix, opts)
	if !ok {
		return entryRender{}, false
	}
	crossFamilyDeps := make([]string, 0, len(entry.CrossFamilyRefs))
	for _, ref := range entry.CrossFamilyRefs {
		currentHash := opts.Lookup.HashForStructural(string(ref.StructuralID))
		if currentHash == "" || currentHash != ref.Hash {
			// Same drift rule as ChildRefs: a changed member hash makes the whole entry stale.
			return entryRender{}, false
		}
		crossFamilyDeps = append(crossFamilyDeps, ref.Prefix+currentHash)
	}
	// A pure fn id hashes its body, so an id this binary no longer knows is a body changed since the write.
	// Nothing else catches it: the structural id is the type's, Args bake the old id, AddMissingStubs would stub the body.
	// purefnids is the whole oracle: every dep here comes from EmitContext.UsePureFn, whose argument is a generated constant.
	for _, id := range entry.PureFnRefs {
		if !purefnids.Has(id) {
			return entryRender{}, false
		}
	}
	pureFnDeps := append([]string(nil), entry.PureFnRefs...)
	typeNames, ok := liveTypeNames(entry.TypeNames, entry.NodeRefs)
	if !ok {
		return entryRender{}, false
	}
	replayCachedDiagnostics(runType, settings.Tag, entry.Diagnostics, opts)
	return entryRender{args: entry.Args, deps: deps, crossFamilyDeps: crossFamilyDeps, pureFnDeps: pureFnDeps, isNoop: entry.IsNoop, findings: entry.Diagnostics, elided: elided, typeNames: typeNames}, true
}

// liveChildHashes fails when a child was re-hashed (collision extension) or removed: the cached body's baked hash is stale.
func liveChildHashes(refs []diskcache.ChildRef, innerPrefix string, opts RenderOpts) ([]string, bool) {
	hashes := make([]string, 0, len(refs))
	for _, ref := range refs {
		currentHash := opts.Lookup.HashForStructural(string(ref.StructuralID))
		if currentHash == "" || currentHash != ref.Hash {
			return nil, false
		}
		hashes = append(hashes, innerPrefix+currentHash)
	}
	return hashes, true
}

// replayCachedDiagnostics re-emits persisted findings on a cache hit, or warnings would vanish from the second build on.
// Sites come from this build, the rooted ones as in a fresh walk: a cached file:line may point at nothing.
func replayCachedDiagnostics(runType *reflection.RunType, familyTag string, cached []diskcache.CachedDiagnostic, opts RenderOpts) {
	if len(cached) == 0 || opts.DiagSink == nil || runType == nil {
		return
	}
	sites := opts.RootedSites[ProvenanceKey(runType.ID, familyTag)]
	for _, entryDiag := range cached {
		for _, site := range sites {
			*opts.DiagSink = append(*opts.DiagSink, diagnostics.New(entryDiag.Code, site, entryDiag.Args...))
		}
	}
}

// splitNamespacedHash splits a namespaced cache hash into its family prefix (through the first `_`) and the
// bare hash. ok=false with no `_` separator: such an id can't be reconstructed as prefix+hash on read.
func splitNamespacedHash(namespaced string) (prefix string, bareHash string, ok bool) {
	idx := strings.IndexByte(namespaced, '_')
	if idx < 0 {
		return "", "", false
	}
	return namespaced[:idx+1], namespaced[idx+1:], true
}

// writeCachedEntry persists the entry so a hit skips the walker yet rebuilds its cross-family edges and noop verdict.
// Failures are logged and ignored (a read-only or full FS must not break the build); an unresolvable ref aborts the write.
func writeCachedEntry(runType *reflection.RunType, settings constants.CacheModuleSettings, cacheTag string, innerPrefix string, args []string, deps []string, elided []string, readNodes []*reflection.RunType, crossFamilyDeps []string, pureFnDeps []string, typeNames []codenode.TypeName, isNoop bool, entryDiags []diskcache.CachedDiagnostic, opts RenderOpts) {
	if opts.Store == nil || opts.Lookup == nil || runType == nil || runType.ID == "" {
		return
	}
	structural := opts.Lookup.StructuralForHash(runType.ID)
	if structural == "" {
		return
	}
	// A transient finding (format-pattern-timeout) judges this machine's load, not the type, so nothing is written.
	// Persisting it freezes a load spike into a build-halting error; the entry without it ships a runaway pattern silently.
	for _, entryDiag := range entryDiags {
		if diagnostics.IsTransient(entryDiag.Code) {
			return
		}
	}
	childRefs, ok := cachedChildRefs(deps, innerPrefix, opts)
	if !ok {
		return
	}
	elidedRefs, ok := cachedChildRefs(elided, innerPrefix, opts)
	if !ok {
		return
	}
	nodeRefs, ok := cachedNodeRefs(readNodes, cacheTag, opts)
	if !ok {
		return
	}
	crossFamilyRefs := make([]diskcache.CrossFamilyRef, 0, len(crossFamilyDeps))
	for _, dep := range crossFamilyDeps {
		prefix, bareHash, ok := splitNamespacedHash(dep)
		if !ok {
			// No `_` separator: abort rather than persist a record the reader can't check.
			return
		}
		crossStructural := opts.Lookup.StructuralForHash(bareHash)
		if crossStructural == "" {
			return
		}
		crossFamilyRefs = append(crossFamilyRefs, diskcache.CrossFamilyRef{
			Prefix:       prefix,
			StructuralID: diskcache.StructuralText(crossStructural),
			Hash:         bareHash,
		})
	}
	for _, id := range pureFnDeps {
		// The reader's rule, so it never gets a record it would refuse; only a hand-written id (not via UsePureFn) lands here.
		if !purefnids.Has(id) {
			return
		}
	}
	typeNameRefs, ok := cachedTypeNames(typeNames, nodeRefs)
	if !ok {
		return
	}
	entry := diskcache.RTEntry{
		Format:          diskcache.FormatVersion,
		StructuralID:    diskcache.StructuralText(structural),
		Args:            args,
		IsNoop:          isNoop,
		ChildRefs:       childRefs,
		ElidedRefs:      elidedRefs,
		NodeRefs:        nodeRefs,
		TypeNames:       typeNameRefs,
		CrossFamilyRefs: crossFamilyRefs,
		// Persisted verbatim, unlike the other refs; the drift check is purefnids.Has at both ends.
		PureFnRefs: append([]string(nil), pureFnDeps...),
		// So a warm build reports the same findings a cold one does.
		Diagnostics: entryDiags,
	}
	if err := opts.Store.WriteRT(runType.ID, cacheTag, entry); err != nil {
		// Best-effort: one line per failure surfaces an FS-permission misconfiguration without spamming.
		fmt.Fprintln(os.Stderr, "mion: disk-cache write failed:", err)
	}
}

// cachedNodeRefs fails on a node with no structural id or a collision placeholder id: that build fails, so nothing persists.
func cachedNodeRefs(nodes []*reflection.RunType, cacheTag string, opts RenderOpts) ([]diskcache.NodeRef, bool) {
	refs := make([]diskcache.NodeRef, 0, len(nodes))
	for _, node := range nodes {
		structural := opts.Lookup.StructuralForHash(node.ID)
		if structural == "" || opts.Lookup.IsPlaceholder(node.ID) {
			return nil, false
		}
		refs = append(refs, diskcache.NodeRef{ChildRef: diskcache.ChildRef{StructuralID: diskcache.StructuralText(structural), Hash: node.ID}, TypeName: node.TypeName, Members: unionMembers(node), Pool: samplePool(node, cacheTag)})
	}
	return refs, true
}

// nodeRefsLive fails when a node changed since the write: the cached text would differ from a cold walk.
func nodeRefsLive(refs []diskcache.NodeRef, cacheTag string, refTable map[string]*reflection.RunType, opts RenderOpts) bool {
	for _, ref := range refs {
		if opts.Lookup.HashForStructural(string(ref.StructuralID)) != ref.Hash {
			return false
		}
		if node := refTable[ref.Hash]; node == nil || node.TypeName != ref.TypeName || !slices.Equal(unionMembers(node), ref.Members) || samplePool(node, cacheTag) != ref.Pool {
			return false
		}
	}
	return true
}

func samplePool(node *reflection.RunType, cacheTag string) string {
	if cacheTag != constants.CacheModules["mock"].Tag || node.FormatAnnotation == nil {
		return ""
	}
	sum := sha256.Sum256([]byte(formats.ParamsKey(node.FormatAnnotation.Params)))
	return base64.RawURLEncoding.EncodeToString(sum[:15])
}

func unionMembers(node *reflection.RunType) []string {
	if node.Kind != reflection.KindUnion {
		return nil
	}
	ids := make([]string, len(node.Children))
	for i, member := range node.Children {
		ids[i] = member.ID
	}
	return ids
}

// cachedTypeNames fails on a name liveTypeNames would refuse, as no read could use the entry.
func cachedTypeNames(names []codenode.TypeName, nodeRefs []diskcache.NodeRef) ([]diskcache.TypeNameRef, bool) {
	refs := make([]diskcache.TypeNameRef, 0, len(names))
	for _, name := range names {
		refs = append(refs, diskcache.TypeNameRef{Prefix: name.Module.Prefix(), ID: name.ID})
	}
	_, ok := liveTypeNames(refs, nodeRefs)
	return refs, ok
}

// liveTypeNames refuses an unknown run-types name and a hash outside nodeRefs: unchecked, it could name another type.
// A class's name is refused too: a program with registered classes bypasses the cache.
func liveTypeNames(refs []diskcache.TypeNameRef, nodeRefs []diskcache.NodeRef) ([]codenode.TypeName, bool) {
	if len(refs) == 0 {
		return nil, true
	}
	live := make(map[string]bool, len(nodeRefs))
	for _, ref := range nodeRefs {
		live[ref.Hash] = true
	}
	names := make([]codenode.TypeName, 0, len(refs))
	for _, ref := range refs {
		if ref.Prefix == codenode.RunTypesType.Prefix() {
			name, ok := entrymodules.RuntimeTypeName(ref.ID)
			if !ok {
				return nil, false
			}
			names = append(names, name)
			continue
		}
		module, ok := codenode.ModuleOf(ref.Prefix)
		if !ok || module == codenode.ClassData || module == codenode.ClassHandler || !live[ref.ID] {
			return nil, false
		}
		names = append(names, codenode.TypeName{Module: module, ID: ref.ID})
	}
	return names, true
}

// cachedChildRefs fails on a child without innerPrefix or a structural id: it would break the read-time hash translation.
func cachedChildRefs(children []string, innerPrefix string, opts RenderOpts) ([]diskcache.ChildRef, bool) {
	refs := make([]diskcache.ChildRef, 0, len(children))
	for _, child := range children {
		childHash := strings.TrimPrefix(child, innerPrefix)
		if childHash == child {
			return nil, false
		}
		childStructural := opts.Lookup.StructuralForHash(childHash)
		if childStructural == "" {
			return nil, false
		}
		refs = append(refs, diskcache.ChildRef{StructuralID: diskcache.StructuralText(childStructural), Hash: childHash})
	}
	return refs, true
}

// leafKindLabel is the family-independent {0} arg of root-throw diagnostics; per-family wording lives in the catalog.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func leafKindLabel(leaf *reflection.RunType, resolve RefResolver) string {
	if leaf == nil {
		return "Unsupported"
	}
	switch leaf.Kind {
	case reflection.KindFunction, reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature:
		return "Function"
	case reflection.KindObjectLiteral, reflection.KindUnion:
		// A callable interface, or a union of functions.
		if reflection.NonDataOf(leaf, resolve) == reflection.NonDataFunction {
			return "Function"
		}
		return "Unsupported"
	case reflection.KindNever:
		return "Never"
	case reflection.KindSymbol:
		return "Symbol"
	case reflection.KindLiteral:
		if literalFlavour(leaf) == litSymbol {
			return "Symbol"
		}
		return "Unsupported"
	case reflection.KindPromise:
		return "Promise"
	case reflection.KindRegexp:
		return "RegExp"
	case reflection.KindClass:
		if leaf.SubKind == reflection.SubKindNonSerializable {
			if leaf.TypeName != "" {
				return leaf.TypeName
			}
			return "NonSerializableClass"
		}
		return "Class"
	case reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection,
		reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindInfer,
		reflection.KindRef:
		return "Unsupported"
	}
	panic("unreachable")
}

// alwaysThrowArgs is the alwaysThrow tuple tail; its last slot is the complete throw message, as no catalog ships.
// Every interior slot holes out: the runtime derives the throwing factory from the message slot.
func alwaysThrowArgs(runType *reflection.RunType, innerName string, diagCode string, diagArgs []string, provenance []diagnostics.Site) []string {
	args := []string{
		quoteJS(innerName),
		quoteJS(rtTypeName(runType)),
		"undefined", // code
		"false",     // isNoop
		"undefined", // rtDependencies
		"undefined", // pureFnDependencies
		"undefined", // createRTFn
		quoteJS(buildAlwaysThrowMessage(diagCode, diagArgs, provenance)),
	}
	return args
}

// buildAlwaysThrowMessage renders the headline here since no catalog ships in the marker package.
// provenance arrives sorted (resolver buildProvenanceSites), so the named site is stable across edits.
func buildAlwaysThrowMessage(diagCode string, diagArgs []string, provenance []diagnostics.Site) string {
	message := "[" + diagCode + "] " + rootThrowHeadline(diagCode, diagArgs...)
	if len(provenance) == 0 {
		return message
	}
	site := provenance[0]
	message += fmt.Sprintf(" (at %s:%d:%d", site.FilePath, site.StartLine, site.StartCol)
	switch others := len(provenance) - 1; others {
	case 0:
	case 1:
		message += ", and 1 other call site"
	default:
		message += fmt.Sprintf(", and %d other call sites", others)
	}
	return message + ")"
}

// KindTypeName is rtTypeName for a caller outside the package: a diagnostic naming a type that has no name.
func KindTypeName(runType *reflection.RunType) string { return rtTypeName(runType) }

// rtTypeName resolves an entry's `typeName`: the RunType's declared TypeName, or for an anonymous atomic a
// name derived from the kind. The names mirror the JS-side kind-name table.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func rtTypeName(runType *reflection.RunType) string {
	if runType.TypeName != "" {
		return runType.TypeName
	}
	switch runType.Kind {
	case reflection.KindAny:
		return "any"
	case reflection.KindUnknown:
		return "unknown"
	case reflection.KindNever:
		return "never"
	case reflection.KindVoid:
		return "void"
	case reflection.KindNull:
		return "null"
	case reflection.KindUndefined:
		return "undefined"
	case reflection.KindString:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindBigInt:
		return "bigint"
	case reflection.KindSymbol:
		return "symbol"
	case reflection.KindObject:
		// KindObject (deepkit's 4) takes the same name as KindObjectLiteral.
		return "objectLiteral"
	case reflection.KindRegexp:
		return "regexp"
	case reflection.KindLiteral:
		return "literal"
	case reflection.KindEnum:
		return "enum"
	case reflection.KindArray:
		return "array"
	case reflection.KindObjectLiteral:
		return "objectLiteral"
	case reflection.KindClass:
		switch runType.SubKind {
		case reflection.SubKindDate:
			return "date"
		case reflection.SubKindMap:
			return "map"
		case reflection.SubKindSet:
			return "set"
		}
		return "class"
	case reflection.KindProperty:
		return "property"
	case reflection.KindPropertySignature:
		return "propertySignature"
	case reflection.KindIndexSignature:
		return "indexSignature"
	case reflection.KindFunction:
		return "function"
	case reflection.KindMethod:
		return "method"
	case reflection.KindMethodSignature:
		return "methodSignature"
	case reflection.KindCallSignature:
		return "callSignature"
	case reflection.KindTuple:
		return "tuple"
	case reflection.KindTupleMember:
		return "tupleMember"
	case reflection.KindUnion:
		return "union"
	case reflection.KindTemplateLiteral:
		return "templateLiteral"
	case reflection.KindPromise:
		return "promise"
	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return ""
	}
	panic("unreachable")
}

func boolJS(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// fnEntryArgHoles maps an entry tail slot (0 key, 1 typeName, never holed) to values that read back as a JS array hole.
// Interior slots are holed too, or a later non-default one (the live factory) leaves `undefined,false,[],[]` spelled out.
var fnEntryArgHoles = map[int][]string{
	2:                   {"undefined"},       // code — derived from createRTFn in functions mode
	3:                   {"false"},           // isNoop — a hole reads as not-noop
	fnArgRTDependencies: {"[]", "undefined"}, // rtDependencies — read only to ship and evict fetched metadata
	5:                   {"[]", "undefined"}, // pureFnDependencies — same
	6:                   {"u", "undefined"},  // createRTFn — placeholder / derived from code
	7:                   {"undefined"},       // alwaysThrowMessage — a hole reads as no-throw
}

// fnArgRTDependencies is the rtDependencies slot of a fn entry's tuple tail.
const fnArgRTDependencies = 4

// renderFnArgs is a fn entry's argsText: its tail with default slots holed.
func renderFnArgs(args []string) string {
	return joinArgs(holeifyArgs(args))
}

// rtDependenciesSlot lists every entry the body looks up, own family first: fetched metadata ships exactly these.
func rtDependenciesSlot(deps, lookups []string) string {
	all := append([]string(nil), deps...)
	for _, lookup := range lookups {
		if !slices.Contains(all, lookup) {
			all = append(all, lookup)
		}
	}
	return stringSliceJS(all)
}

// DropUnrenderedLookups unlists cross-family targets that never rendered: the server refuses an unregistered key.
// The result is the bytes a walk listing only the rendered targets would emit.
// A cross-family edge is a SoftDep that is itself a fn entry; the other SoftDeps are pure fns.
func DropUnrenderedLookups(graph entrymodules.Graph) {
	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn || len(entry.FnArgs) <= fnArgRTDependencies || len(entry.SoftDeps) == 0 {
			continue
		}
		var live []string
		for _, dep := range entry.SoftDeps {
			if target, ok := graph[dep]; ok && target.Kind == entrymodules.KindTypeFn {
				live = append(live, dep)
			}
		}
		slot := rtDependenciesSlot(entry.Deps, live)
		if slot == entry.FnArgs[fnArgRTDependencies] {
			continue
		}
		entry.FnArgs = slices.Clone(entry.FnArgs)
		entry.FnArgs[fnArgRTDependencies] = slot
		entry.Args = holeifyArgs(entry.FnArgs)
	}
}

// holeifyArgs holes defaults in place, so a later non-default slot keeps its index, then trims the trailing holes.
// The runtime tolerates a hole at every one of these slots.
func holeifyArgs(args []string) []string {
	out := append([]string(nil), args...)
	for i := range out {
		for _, holeable := range fnEntryArgHoles[i] {
			if out[i] == holeable {
				out[i] = ""
				break
			}
		}
	}
	end := len(out)
	for end > 0 && out[end-1] == "" {
		end--
	}
	return out[:end]
}

// joinArgs concatenates positional args with bare commas: the createRTFn arg is multi-line, so padding would
// not align readably. Also used for path-literal segments, whose common single-segment case the len-1 path
// keeps allocation-free.
func joinArgs(args []string) string {
	switch len(args) {
	case 0:
		return ""
	case 1:
		return args[0]
	}
	total := len(args) - 1
	for _, a := range args {
		total += len(a)
	}
	b := make([]byte, 0, total)
	for i, a := range args {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, a...)
	}
	return string(b)
}
