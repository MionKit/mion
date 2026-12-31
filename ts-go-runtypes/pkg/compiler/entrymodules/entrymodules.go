// Package entrymodules assembles the per-entry virtual ES modules the resolver emits, `rtmod:/<basename>.js`,
// each exporting one positional tuple under its binding name. The SAME name binds an entry everywhere: the
// export, every importer's clause and the call-site binding the rewrite injects, so nothing is ever renamed.
// Runtype nodes are denser than fn entries (one tiny row per node, heavily shared), so they ship as ROWS of
// one data module per source file, exporting one facade per reflection root; see
// pkg/cachegen/runtype.CollectEntries. The tuple head is fixed: slot 0 the kind discriminator (a QUOTED
// family tag for type-fn entries), slot 1 the deps thunk, inlined so an import cycle never hits TDZ, slot 2
// the initEntry fn, slot 3+ the positional args with the cache key always at slot 3; an absent head slot is
// a JS array HOLE, read back as undefined by the runtime's index-only access. Imports and deps() carry the
// DIRECT dependencies only: ESM loads the closure through the dep modules' own imports and the runtime
// recursion re-walks the same edges, so flattening bought only 6x wire payload and 2-4x render time.
// Ordering invariant: imports and deps() are LEAVES-FIRST by dependency level, alphabetical within a level,
// cycles collapsed to one level by Tarjan SCC, and self never appears; intra-SCC order is
// correctness-neutral because cycle members reference each other only through lookups that run after the
// whole registration phase.
package entrymodules

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// Kind discriminates the tuple layout of one entry module.
type Kind int

const (
	// KindRunType — a runTypes reflection-cache node (tuple slot 0 = 0).
	KindRunType Kind = 0
	// KindTypeFn — a type-fn factory entry; slot 0 carries the QUOTED family tag instead of a number, so
	// the runtime picks the per-family entry metadata without a hash reverse-lookup.
	KindTypeFn Kind = 1
	// KindPureFn — a pure-function entry (tuple slot 0 = 2).
	KindPureFn Kind = 2
	// KindMissing — a stub for a demanded key whose entry was dropped. The module resolves so the injected
	// import never breaks the build, and the runtime falls back to the family identity fn (tuple slot 0 = 3).
	KindMissing Kind = 3
	// KindRunTypeBundle — a module's runtype data: slot 3 a content-hash key, slot 4 its roots' rows, slot 2 the footer.
	// The processed-keys guard sees the hash, not the module name, so an evolved module re-registers (slot 0 = 4).
	KindRunTypeBundle Kind = 4
	// KindRunTypeFacade — a per-root alias registering nothing, so the rewrite's binding-only injection works.
	// It holds the root id in the key slot and the module's data entry in the deps thunk (tuple slot 0 = 5).
	KindRunTypeFacade Kind = 5
	// KindTypeDecl — a type-only module (emitMode ts) exporting one type id's printed type; no tuple, nothing at runtime.
	KindTypeDecl Kind = 6
)

// Entry is one compiled cache entry awaiting module assembly.
type Entry struct {
	// Key is the canonical cache key: bare typeId, <fnHash>_<typeId> for a type-fn, <ns>::<fn> for a pure fn.
	Key string
	// Kind selects the tuple layout. KindTypeFn entries must set FamilyTag.
	Kind Kind
	// FamilyTag is emitted in tuple slot 0 for KindTypeFn entries; empty for every other kind.
	FamilyTag string
	// Args holds the slots from slot 3 on, "" for a hole, starting with the quoted Key; empty for KindMissing.
	Args []string
	// Rows and Rels are a KindRunTypeBundle's rows and rels rows as slots, nil for a leaf's rels row.
	Rows [][]string
	Rels [][]string
	// InitBody carries the runtype footer statements, newline-terminated lines referencing `c(id)`; empty
	// for a non-runtype entry, and an empty InitBody renders a hole in the ini slot.
	InitBody string
	// Deps lists the HARD direct dependency keys, child runtype refs and same-family child factories. A
	// type-fn entry whose hard dep is missing cascades out, its body calling `<dep>.fn(…)` unconditionally.
	// Self-references are ignored and duplicates deduped at render time.
	Deps []string
	// SoftDeps lists the SOFT direct dependency keys: cross-family edges, composite to primitive references
	// and pure-fn deps. They are imported like hard deps, the module closure must load them, but a missing
	// soft dep never cascades: the emitted bodies guard those lookups, so it degrades to a KindMissing stub.
	SoftDeps []string
	// FnArgs is a live KindTypeFn entry's tuple tail before holes are cut, so a slot can be re-rendered.
	FnArgs []string
	// IsNoop marks a KindTypeFn entry whose fn is the family identity, so a consumer that references it only
	// to call its fn can elide the reference; the JSON composite collector drops dead primitive bindings on
	// it. False for every other kind.
	IsNoop bool
	// Throw is the root code of a KindTypeFn entry rendered as alwaysThrow; nil otherwise.
	Throw *diskcache.CachedDiagnostic
	// Findings are the diagnostics the entry's own walk produced, kept even when no call site names the entry.
	Findings []diskcache.CachedDiagnostic
	// Elided are the children the noop gate left out of the body: never imported, yet their findings still count.
	Elided []string
	// Module is the per-file module a runtype entry renders in; a root in several files gets a Key per module.
	Module string
	// Export, when set, is the export name's basename in place of the Key's.
	Export string
	// TypeNames are the type names the entry's own typed text spells; the module imports the run-types ones.
	// The resolver turns a KindTypeFn's others into the imports below.
	TypeNames []codenode.TypeName
	// TypeImports are the type ids whose type modules this entry's typed text names, imported type-only.
	TypeImports []string
	// WireTypeImports are the type ids whose JSON wire type modules (`w/<id>`) this entry names, imported type-only.
	WireTypeImports []string
	// CompactTypeImports are the type ids whose compact JSON wire type modules (`c/<id>`) this entry names, type-only.
	CompactTypeImports []string
	// DataTypeImports are the class type ids whose data type modules (`d/<id>`) this entry names, imported type-only.
	DataTypeImports []string
	// MockValuesImports are the type ids whose mock settings type modules (`v/<id>`) this entry names, imported type-only.
	MockValuesImports []string
	// HandlerImports are the class type ids whose typed handlers (`h/<id>`) this entry calls (target scriptc).
	HandlerImports []string
	// ClassCheckImports are the class type ids whose exact-class check (`h/<id>` too) this entry calls.
	ClassCheckImports []string
	// ModuleBody, on a KindTypeDecl, replaces the type alias export with this source: a class's handler module.
	ModuleBody string
	// Ambient are free names the typed text only reads under `typeof`, declared `unknown` at module top (emitMode ts).
	Ambient []string
	// TypeText, TypeDoc and FormatImports are a KindTypeDecl's printed type, its doc line and the format brand imports.
	TypeText      string
	TypeDoc       string
	FormatImports []string
	// TypedPureFn is a typed pure fn's written signature, exported in emitMode ts.
	TypedPureFn *TypedPureFn
}

// TypedPureFn becomes `export type <binding> = Sig` beside the entry, the type a typed caller fetches it with.
type TypedPureFn struct {
	// Sig is the type of the fn the factory returns, as written, each named type read through its Imports alias.
	Sig string
	// PublicSig is Sig with each type read through its Public entry's alias, the text a published artifact ships.
	PublicSig string
	Imports   []TypeImport
	// TypeNames are the run-types types Sig and PublicSig spell.
	TypeNames []codenode.TypeName
}

// TypeImport is `import type * as <Alias> from '<Target>'`: the module declaring a type Sig names.
type TypeImport struct {
	Alias string
	// Target is a package specifier, or a file of the project.
	Target importpath.Target
	// Public is the package specifier a consumer of the published package imports it by, empty when none exports it.
	Public string
}

// TypeDeclKey is the key, and module basename, of typeID's type module.
func TypeDeclKey(typeID string) string {
	return constants.TypeModuleDir + "/" + typeID
}

// WireTypeDeclKey is the key, and module basename, of typeID's JSON wire type module.
func WireTypeDeclKey(typeID string) string {
	return constants.WireTypeModuleDir + "/" + typeID
}

// CompactTypeDeclKey is the key, and module basename, of typeID's compact JSON wire type module.
func CompactTypeDeclKey(typeID string) string {
	return constants.CompactTypeModuleDir + "/" + typeID
}

// allDeps iterates entry's hard + soft deps (callers dedup via sortedDeps).
func (entry *Entry) allDeps() []string {
	if len(entry.SoftDeps) == 0 {
		return entry.Deps
	}
	out := make([]string, 0, len(entry.Deps)+len(entry.SoftDeps))
	out = append(out, entry.Deps...)
	out = append(out, entry.SoftDeps...)
	return out
}

// Graph is the full entry set of one render pass, keyed by Entry.Key.
type Graph map[string]*Entry

// Add inserts entry, replacing any previous entry with the same key.
func (graph Graph) Add(entry *Entry) {
	if entry == nil || entry.Key == "" {
		return
	}
	graph[entry.Key] = entry
}

// Merge folds every entry of other into graph (other wins on key clashes).
func (graph Graph) Merge(other Graph) {
	for key, entry := range other {
		graph[key] = entry
	}
}

// Cascade removes type-fn entries whose HARD deps are missing, to fixpoint since dropping X can orphan Y:
// an entry calling `<dep>.fn(…)` for a dep that never rendered would not even resolve its import. Soft deps
// never cascade, their lookups being guarded in the emitted bodies, and neither do runtype entries (a
// missing ref is a renderer bug the render pass surfaces) or pure-fn ones (a missing dep degrades to a stub).
// Returns the dropped keys, sorted.
func (graph Graph) Cascade() []string {
	var dropped []string
	for {
		removed := 0
		for key, entry := range graph {
			if entry.Kind != KindTypeFn {
				continue
			}
			for _, dep := range entry.Deps {
				if dep == key {
					continue
				}
				if target, ok := graph[dep]; !ok || target.Kind == KindMissing {
					delete(graph, key)
					dropped = append(dropped, key)
					removed++
					break
				}
			}
		}
		if removed == 0 {
			break
		}
	}
	sort.Strings(dropped)
	return dropped
}

// AddMissingStubs stubs every demanded key with no surviving entry, plus every unresolved dep of a
// surviving one, so each emitted import specifier resolves; the runtime skips a stub.
func (graph Graph) AddMissingStubs(demanded []string) {
	for _, key := range demanded {
		if key == "" {
			continue
		}
		if _, ok := graph[key]; !ok {
			graph.Add(&Entry{Key: key, Kind: KindMissing})
		}
	}
	var stubs []string
	for _, entry := range graph {
		for _, dep := range entry.allDeps() {
			if dep == "" || dep == entry.Key {
				continue
			}
			if _, ok := graph[dep]; !ok {
				stubs = append(stubs, dep)
			}
		}
	}
	for _, key := range stubs {
		graph.Add(&Entry{Key: key, Kind: KindMissing})
	}
}

// ModuleName is the virtual-module basename of an entry key. Runtype and type-fn keys are hashes and pass
// through; a pure fn's key is its id, path-encoded as `pf/<owner>/<hash>` with non-safe bytes escaped per
// segment (no owner half lands at `pf/<hash>`). The encoding is injective because the id separator and `/`
// are the only separators an id can hold and neither survives escaping inside a segment.
func ModuleName(key string, kind Kind) string {
	if kind == KindRunTypeBundle {
		return constants.RunTypesBundleBasename
	}
	// A missing pure-fn stub takes the pure-fn layout too: a module specifier reads the id's `:` as a URL scheme.
	if kind != KindPureFn && !(kind == KindMissing && strings.Contains(key, constants.PureFnHashPrefix)) {
		return key
	}
	location, name := key, ""
	if idx := strings.LastIndex(key, constants.PureFnHashPrefix); idx >= 0 {
		location, name = key[:idx], key[idx+len(constants.PureFnHashPrefix):]
	}
	segments := []string{constants.PureFnModuleDir}
	if location != "" {
		for _, part := range strings.Split(location, "/") {
			segments = append(segments, escapeModuleSegment(part))
		}
	}
	return strings.Join(append(segments, escapeModuleSegment(name)), "/")
}

// escapeModuleSegment hex-escapes as `$XX`, '$' itself included, so any path or fn name gives a
// collision-free, URL-safe segment. `@` is kept because a scoped package name is an id's first segment.
func escapeModuleSegment(segment string) string {
	var builder strings.Builder
	for i := 0; i < len(segment); i++ {
		ch := segment[i]
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9',
			ch == '_', ch == '.', ch == '-', ch == '@':
			builder.WriteByte(ch)
		default:
			fmt.Fprintf(&builder, "$%02X", ch)
		}
	}
	return builder.String()
}

// BindingName is the import identifier for a module basename, every non-identifier byte hex-escaped as
// `$XX`; a literal '$' never survives module escaping unescaped, so the mapping stays collision-free.
func BindingName(basename string) string {
	var builder strings.Builder
	builder.WriteString(constants.EntryBindingPrefix)
	for i := 0; i < len(basename); i++ {
		ch := basename[i]
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9',
			ch == '_', ch == '$':
			builder.WriteByte(ch)
		default:
			fmt.Fprintf(&builder, "$%02X", ch)
		}
	}
	return builder.String()
}

// MockValuesDeclKey is the key, and module basename, of typeID's mock settings type module.
func MockValuesDeclKey(typeID string) string {
	return constants.MockValuesModuleDir + "/" + typeID
}

// ClassDataDeclKey is the key, and module basename, of a registered class's data type module (target scriptc).
func ClassDataDeclKey(typeID string) string {
	return constants.ClassDataModuleDir + "/" + typeID
}

// ClassHandlerDeclKey is the key, and module basename, of a registered class's handler module (target scriptc).
func ClassHandlerDeclKey(typeID string) string {
	return constants.ClassHandlerModuleDir + "/" + typeID
}

// Grouping returns the bundle basename for an entry with no Module, or empty for its own module; nil means per-entry.
type Grouping func(*Entry) string

// PureFnBinding is the name a module binds the pure-fn entry `id` to: its export name, and its import name in a dependent.
func PureFnBinding(id string) string {
	return BindingName(ModuleName(id, KindPureFn))
}

// ExportName is BindingName over the entry's per-entry basename, so the identifier the rewrite splices at
// call sites IS the export name and bundle imports never rename.
func ExportName(entry *Entry) string {
	if entry.Kind == KindTypeDecl {
		if id, ok := strings.CutPrefix(entry.Key, constants.WireTypeModuleDir+"/"); ok {
			return constants.WireTypeRefPrefix + id
		}
		if id, ok := strings.CutPrefix(entry.Key, constants.CompactTypeModuleDir+"/"); ok {
			return constants.CompactTypeRefPrefix + id
		}
		if id, ok := strings.CutPrefix(entry.Key, constants.ClassDataModuleDir+"/"); ok {
			return constants.ClassDataRefPrefix + id
		}
		if id, ok := strings.CutPrefix(entry.Key, constants.MockValuesModuleDir+"/"); ok {
			return constants.MockValuesRefPrefix + id
		}
		if id, ok := strings.CutPrefix(entry.Key, constants.ClassHandlerModuleDir+"/"); ok {
			return constants.ClassHandlerRefPrefix + id
		}
		return constants.TypeRefPrefix + strings.TrimPrefix(entry.Key, constants.TypeModuleDir+"/")
	}
	if entry.Export != "" {
		return BindingName(entry.Export)
	}
	return BindingName(ModuleName(entry.Key, entry.Kind))
}

// RenderGrouped renders entries sharing a bundle basename into ONE module, each a named export, and the
// rest per-entry. A bundle member references a same-bundle dep as a direct const and any other dep as a
// named import of its export name, the same clause shape for a per-entry module and for another bundle.
func RenderGrouped(graph Graph, grouping Grouping, typed bool, spell importpath.ModuleSpeller) (map[string]string, error) {
	keys := make([]string, 0, len(graph))
	for key := range graph {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	order := levelOrder(graph, keys)

	groupOf := make(map[string]string, len(graph))
	bundles := make(map[string][]string)
	for _, key := range keys {
		if bundle := bundleOf(graph[key], grouping); bundle != "" {
			groupOf[key] = bundle
			bundles[bundle] = append(bundles[bundle], key)
		}
	}

	out := make(map[string]string, len(graph))
	for _, key := range keys {
		if groupOf[key] != "" {
			continue
		}
		entry := graph[key]
		name := ModuleName(entry.Key, entry.Kind)
		source, err := renderModule(graph, entry, order, groupOf, typed, spell(name))
		if err != nil {
			return nil, err
		}
		out[name] = source
	}
	bundleNames := make([]string, 0, len(bundles))
	for name := range bundles {
		bundleNames = append(bundleNames, name)
	}
	sort.Strings(bundleNames)
	for _, name := range bundleNames {
		source, err := renderBundle(graph, name, bundles[name], order, groupOf, typed, spell(name))
		if err != nil {
			return nil, err
		}
		out[name] = source
	}
	return out, nil
}

// bundleOf is the bundle an entry renders into, "" for its own module.
func bundleOf(entry *Entry, grouping Grouping) string {
	if entry.Module == "" && grouping != nil {
		return grouping(entry)
	}
	return entry.Module
}

// ModuleOf is the module name RenderGrouped writes an entry into.
func ModuleOf(entry *Entry, grouping Grouping) string {
	if bundle := bundleOf(entry, grouping); bundle != "" {
		return bundle
	}
	return ModuleName(entry.Key, entry.Kind)
}

// levels is each key's dependency level (leaves 0, SCC members sharing one), the sort key of every
// module's imports and deps() thunk.
type levels map[string]int

// levelOrder condenses the graph with Tarjan SCC, cycles collapsing to one node, then levels it as
// level(scc) = 1 + max(level(dep sccs)), leaves at 0.
func levelOrder(graph Graph, keys []string) levels {
	// Recursion depth equals the longest dep chain, which entry graphs keep small.
	index := 0
	indices := make(map[string]int, len(graph))
	low := make(map[string]int, len(graph))
	onStack := make(map[string]bool, len(graph))
	var stack []string
	sccOf := make(map[string]int, len(graph))
	sccCount := 0

	var strongConnect func(key string)
	strongConnect = func(key string) {
		indices[key] = index
		low[key] = index
		index++
		stack = append(stack, key)
		onStack[key] = true
		entry := graph[key]
		for _, dep := range sortedDeps(entry) {
			if dep == key {
				continue
			}
			if _, ok := graph[dep]; !ok {
				continue // surfaced as an error in renderModule
			}
			if _, seen := indices[dep]; !seen {
				strongConnect(dep)
				if low[dep] < low[key] {
					low[key] = low[dep]
				}
			} else if onStack[dep] && indices[dep] < low[key] {
				low[key] = indices[dep]
			}
		}
		if low[key] == indices[key] {
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[top] = false
				sccOf[top] = sccCount
				if top == key {
					break
				}
			}
			sccCount++
		}
	}
	for _, key := range keys {
		if _, seen := indices[key]; !seen {
			strongConnect(key)
		}
	}

	// Condensed-DAG levels by explicit memoized recursion: Tarjan's reverse topological emission does not
	// order SCCs across separate roots.
	sccLevel := make([]int, sccCount)
	for i := range sccLevel {
		sccLevel[i] = -1
	}
	members := make([][]string, sccCount)
	for key, scc := range sccOf {
		members[scc] = append(members[scc], key)
	}
	var levelOf func(scc int) int
	levelOf = func(scc int) int {
		if sccLevel[scc] >= 0 {
			return sccLevel[scc]
		}
		sccLevel[scc] = 0 // breaks would-be recursion; real cycles are intra-SCC
		max := -1
		for _, key := range members[scc] {
			for _, dep := range graph[key].allDeps() {
				target, ok := graph[dep]
				if !ok || dep == key {
					continue
				}
				depSCC := sccOf[target.Key]
				if depSCC == scc {
					continue
				}
				if depLevel := levelOf(depSCC); depLevel > max {
					max = depLevel
				}
			}
		}
		sccLevel[scc] = max + 1
		return sccLevel[scc]
	}

	out := make(levels, len(graph))
	for key, scc := range sccOf {
		out[key] = levelOf(scc)
	}
	return out
}

// sortedDeps is the deterministic edge order every walk in this package uses; hard and soft deps differ
// only for the cascade, ordering and imports treat them alike.
func sortedDeps(entry *Entry) []string {
	if entry == nil {
		return nil
	}
	all := entry.allDeps()
	if len(all) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(all))
	out := make([]string, 0, len(all))
	for _, dep := range all {
		if dep == "" || dep == entry.Key || seen[dep] {
			continue
		}
		seen[dep] = true
		out = append(out, dep)
	}
	sort.Strings(out)
	return out
}

// directDeps sorts the deps leaves-first by level then alphabetically, the exact order the import block and
// the deps() thunk emit. A dep with no graph entry is a programmer error: the cascade and stub passes
// guarantee resolvability before rendering.
func directDeps(graph Graph, entry *Entry, order levels) ([]string, error) {
	deps := sortedDeps(entry)
	for _, dep := range deps {
		if graph[dep] == nil {
			return nil, fmt.Errorf("entrymod: entry %q references missing dep %q (cascade/stub pass skipped?)", entry.Key, dep)
		}
	}
	sort.SliceStable(deps, func(i, j int) bool {
		if order[deps[i]] != order[deps[j]] {
			return order[deps[i]] < order[deps[j]]
		}
		return deps[i] < deps[j]
	})
	return deps, nil
}

// depBinding writes the dep's import line into imports, deduped per identifier: an entry is bound by its
// export name everywhere and only the specifier differs, the dep's bundle when grouped and its own module
// otherwise. A same-bundle dep references the sibling const directly, with no import at all.
func depBinding(graph Graph, depKey string, selfBundle string, groupOf map[string]string, imports *strings.Builder, imported map[string]bool, spell importpath.Speller) string {
	target := graph[depKey]
	bundle := groupOf[depKey]
	name := ExportName(target)
	if bundle != "" && bundle == selfBundle {
		return name
	}
	module := ModuleName(target.Key, target.Kind)
	if bundle != "" {
		module = bundle
	}
	if !imported[name] {
		imported[name] = true
		imports.WriteString("import {" + name + "} from " + jsquote.Single(spell(importpath.Module(module))) + ";\n")
	}
	return name
}

// renderModule emits one entry's module source.
func renderModule(graph Graph, entry *Entry, order levels, groupOf map[string]string, typed bool, spell importpath.Speller) (string, error) {
	var body strings.Builder
	if entry.Kind == KindTypeDecl {
		return renderTypeDecl(entry, spell), nil
	}

	var names codenode.NameList
	// A missing stub carries just the key; its deps / ini head slots are JS array holes.
	if entry.Kind == KindMissing {
		body.WriteString(missingExport(entry, &names, typed))
		return withTypedHeader(body.String(), &names, nil, typed), nil
	}
	ambient := ambientLines(entry.Ambient)

	deps, err := directDeps(graph, entry, order)
	if err != nil {
		return "", err
	}

	// The direct deps in (level, alpha) order, each imported by its export name, never renamed.
	var imports strings.Builder
	imported := make(map[string]bool)
	bindings := make([]string, len(deps))
	for i, key := range deps {
		bindings[i] = depBinding(graph, key, "", groupOf, &imports, imported, spell)
	}
	body.WriteString(imports.String())
	body.WriteString(typeImportLines(graph, entry.TypeImports, entry.WireTypeImports, entry.CompactTypeImports, entry.MockValuesImports, typed, spell))
	body.WriteString(classImportLines(graph, entry.DataTypeImports, entry.HandlerImports, entry.ClassCheckImports, typed, spell))
	body.WriteString(pureFnTypeImportLines([]*Entry{entry}, typed, spell))

	// The deps thunk never includes self, every consumer of the tuple already holding it; a dep-less entry
	// leaves the slot a JS array hole.
	depsSlot := ""
	if len(bindings) > 0 {
		depsSlot = "()=>[" + strings.Join(bindings, ",") + "]"
	}

	// `c` resolves through the registry so patched slots hold the materialized singletons, never raw
	// tuples; imported bindings are touched only inside deps().
	iniSlot := ""
	if entry.InitBody != "" {
		body.WriteString("function ini" + iniParams(&names, typed) + "\n")
		body.WriteString(entry.InitBody)
		if !strings.HasSuffix(entry.InitBody, "\n") {
			body.WriteByte('\n')
		}
		body.WriteString("}\n")
		iniSlot = "ini"
	}

	export, err := entryExport(entry, ExportName(entry), depsSlot, iniSlot, &names, typed)
	if err != nil {
		return "", err
	}
	body.WriteString(export)
	return withTypedHeader(body.String(), &names, ambient, typed), nil
}

// facadeHoistMin is where hoisting the facades' identical deps thunk into one shared local starts paying
// for the declaration (break-even ≈ 2.6). Mirrors the footer's hoistMinRefs.
const facadeHoistMin = 3

// facadeThunkLocal is the name of that shared thunk local.
const facadeThunkLocal = "rtL"

func sharesFacadeThunk(entry *Entry) bool {
	return entry.Kind == KindRunTypeFacade && len(entry.SoftDeps) == 0
}

// renderBundle emits ONE module carrying every member as a named export: the deps thunk inlines so no
// shared `deps` identifier can collide, same-bundle deps are direct const references and ini fns are
// index-suffixed. Members render leaves-first only for readability; thunks are lazy and inis run
// post-registration, so correctness does not depend on it.
func renderBundle(graph Graph, name string, memberKeys []string, order levels, groupOf map[string]string, typed bool, spell importpath.Speller) (string, error) {
	members := append([]string(nil), memberKeys...)
	sort.SliceStable(members, func(i, j int) bool {
		if order[members[i]] != order[members[j]] {
			return order[members[i]] < order[members[j]]
		}
		return members[i] < members[j]
	})

	// Only facades without SoftDeps have identical thunks: a SoftDep names the facade's own type.
	facadeCount := 0
	for _, key := range members {
		if sharesFacadeThunk(graph[key]) {
			facadeCount++
		}
	}
	hoistFacadeThunk := facadeCount >= facadeHoistMin
	facadeThunkEmitted := false

	var imports strings.Builder
	var body strings.Builder
	var names codenode.NameList
	imported := make(map[string]bool)
	memberEntries := make([]*Entry, len(members))
	for i, key := range members {
		memberEntries[i] = graph[key]
	}
	var typeImports, wireTypeImports, compactTypeImports, mockValuesImports, dataTypeImports, handlerImports, checkImports, ambient []string
	for memberIndex, key := range members {
		entry := graph[key]
		exportName := ExportName(entry)
		typeImports = append(typeImports, entry.TypeImports...)
		wireTypeImports = append(wireTypeImports, entry.WireTypeImports...)
		compactTypeImports = append(compactTypeImports, entry.CompactTypeImports...)
		mockValuesImports = append(mockValuesImports, entry.MockValuesImports...)
		dataTypeImports = append(dataTypeImports, entry.DataTypeImports...)
		handlerImports = append(handlerImports, entry.HandlerImports...)
		checkImports = append(checkImports, entry.ClassCheckImports...)
		ambient = append(ambient, entry.Ambient...)
		if entry.Kind == KindMissing {
			body.WriteString(missingExport(entry, &names, typed))
			continue
		}
		deps, err := directDeps(graph, entry, order)
		if err != nil {
			return "", err
		}
		bindings := make([]string, len(deps))
		for i, dep := range deps {
			bindings[i] = depBinding(graph, dep, name, groupOf, &imports, imported, spell)
		}
		iniSlot := ""
		if entry.InitBody != "" {
			iniName := "ini" + strconv.Itoa(memberIndex)
			body.WriteString("function " + iniName + iniParams(&names, typed) + "\n")
			body.WriteString(entry.InitBody)
			if !strings.HasSuffix(entry.InitBody, "\n") {
				body.WriteByte('\n')
			}
			body.WriteString("}\n")
			iniSlot = iniName
		}
		depsSlot := ""
		if len(bindings) > 0 {
			depsSlot = "()=>[" + strings.Join(bindings, ",") + "]"
		}
		// The kind-4 data entry this thunk references sorts first, so it is already declared above.
		if hoistFacadeThunk && sharesFacadeThunk(entry) && depsSlot != "" {
			if !facadeThunkEmitted {
				body.WriteString("const " + facadeThunkLocal + "=" + depsSlot + ";\n")
				facadeThunkEmitted = true
			}
			depsSlot = facadeThunkLocal
		}
		export, err := entryExport(entry, exportName, depsSlot, iniSlot, &names, typed)
		if err != nil {
			return "", err
		}
		body.WriteString(export)
	}
	return withTypedHeader(imports.String()+typeImportLines(graph, typeImports, wireTypeImports, compactTypeImports, mockValuesImports, typed, spell)+
		classImportLines(graph, dataTypeImports, handlerImports, checkImports, typed, spell)+pureFnTypeImportLines(memberEntries, typed, spell)+body.String(),
		&names, ambientLines(ambient), typed), nil
}

// kindSlot renders tuple slot 0: the numeric kind, or the quoted family tag for a type-fn entry.
func kindSlot(entry *Entry) (string, error) {
	switch entry.Kind {
	case KindRunType:
		return strconv.Itoa(int(KindRunType)), nil
	case KindPureFn:
		return strconv.Itoa(int(KindPureFn)), nil
	case KindRunTypeBundle:
		return strconv.Itoa(int(KindRunTypeBundle)), nil
	case KindRunTypeFacade:
		return strconv.Itoa(int(KindRunTypeFacade)), nil
	case KindTypeFn:
		if entry.FamilyTag == "" {
			return "", fmt.Errorf("entrymod: type-fn entry %q has no FamilyTag", entry.Key)
		}
		return jsquote.Single(entry.FamilyTag), nil
	}
	return "", fmt.Errorf("entrymod: entry %q has unsupported kind %d", entry.Key, entry.Kind)
}

// iniParams opens a runtype footer fn: its parameter list and the `c` lookup shorthand, typed in emitMode ts.
func iniParams(names *codenode.NameList, typed bool) string {
	if typed {
		return "(rtu: " + names.Spell(codenode.RTUtils) + "){const c=(id: string)=>rtu.useRunType(id);"
	}
	return "(rtu){const c=(id)=>rtu.useRunType(id);"
}

// entryExport writes one entry's export: a tuple, or an object in emitMode ts.
func entryExport(entry *Entry, exportName, depsSlot, iniSlot string, names *codenode.NameList, typed bool) (string, error) {
	slot0, err := kindSlot(entry)
	if err != nil {
		return "", err
	}
	if typed {
		object, err := entryObject(entry, slot0, depsSlot, iniSlot)
		if err != nil {
			return "", err
		}
		addRunTypesNames(names, entry.TypeNames)
		return pureFnTypeExport(entry, exportName) + "export const " + exportName + ": " + names.Spell(entryTypes[entry.Kind]) + "=" + object + ";\n", nil
	}
	var out strings.Builder
	out.WriteString("export const " + exportName + "=[" + slot0 + "," + depsSlot + "," + iniSlot)
	if argsText := entry.ArgsText(); argsText != "" {
		out.WriteByte(',')
		out.WriteString(argsText)
	}
	out.WriteString("];\n")
	return out.String(), nil
}

// untypedPureFn is run-types' PureFunction, written out so the module needs no import.
const untypedPureFn = "(...args: any[]) => any"

// pureFnTypeExport: the entry stays a plain PureFnEntry, as scriptc copies differently typed entries a deps list holds.
func pureFnTypeExport(entry *Entry, exportName string) string {
	if entry.Kind != KindPureFn {
		return ""
	}
	sig := untypedPureFn
	if entry.TypedPureFn != nil {
		sig = entry.TypedPureFn.Sig
	}
	return "export type " + exportName + " = " + sig + ";\n"
}

// pureFnTypeImportLines imports each module the entries' signatures name once; one alias per Target, so they never clash.
func pureFnTypeImportLines(entries []*Entry, typed bool, spell importpath.Speller) string {
	if !typed {
		return ""
	}
	seen := map[string]bool{}
	var lines []string
	for _, entry := range entries {
		if entry.Kind != KindPureFn || entry.TypedPureFn == nil {
			continue
		}
		for _, typeImport := range entry.TypedPureFn.Imports {
			if !seen[typeImport.Alias] {
				seen[typeImport.Alias] = true
				lines = append(lines, "import type * as "+typeImport.Alias+" from "+jsquote.Single(spell(typeImport.Target))+";\n")
			}
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "")
}

// ArgsText is the tuple text of Args, and for a data bundle its rows and rels arrays. One row per line: newlines
// in an array literal are inert, and the bundle key hashes the ids, not this text.
func (entry *Entry) ArgsText() string {
	text := strings.Join(entry.Args, ",")
	if entry.Kind != KindRunTypeBundle {
		return text
	}
	rows := make([]string, len(entry.Rows))
	for i, row := range entry.Rows {
		rows[i] = "[" + strings.Join(row, ",") + "]"
	}
	rels := make([]string, len(entry.Rels))
	for i, rel := range entry.Rels {
		if len(rel) > 0 {
			rels[i] = "[" + strings.Join(rel, ",") + "]"
		}
	}
	return text + ",[" + strings.Join(rows, ",\n") + "],[" + strings.Join(rels, ",") + "]"
}

func missingExport(entry *Entry, names *codenode.NameList, typed bool) string {
	kind := strconv.Itoa(int(KindMissing))
	if typed {
		export := "export const " + ExportName(entry) + ": " + names.Spell(entryTypes[KindMissing]) + "={entryKind:" + kind + ",key:" + jsquote.Single(entry.Key) + "};\n"
		// A typed caller fetches a pure fn by its same-name type.
		if strings.Contains(entry.Key, constants.PureFnHashPrefix) {
			export = "export type " + ExportName(entry) + " = " + untypedPureFn + ";\n" + export
		}
		return export
	}
	return "export const " + ExportName(entry) + "=[" + kind + ",,," + jsquote.Single(entry.Key) + "];\n"
}

// entryTypes names the object type each kind's export has in emitMode ts.
var entryTypes = map[Kind]codenode.TypeName{
	KindRunType:       codenode.RunTypeEntry,
	KindTypeFn:        codenode.FnTypeEntry,
	KindPureFn:        codenode.PureFnEntry,
	KindMissing:       codenode.MissingEntry,
	KindRunTypeBundle: codenode.RunTypeBundleEntry,
	KindRunTypeFacade: codenode.RunTypeFacadeEntry,
}

// The member names of each kind's slots from slot 3 on, in slot order. ⚠️ Mirrors the key arrays in
// packages/run-types/src/runtypes/entryTuple.ts (TestObjectKeys_MatchEntryTuple pins them).
var (
	RunTypeFieldKeys = []string{"id", "kind", "subKind", "typeName", "name", "literal", "optional", "readonly", "isAbstract",
		"isStatic", "visibility", "isSafeName", "position", "isCircular", "flags", "description", "defaultVal", "enumVal", "values",
		"notSupported", "nonEnumerable", "jsonMaxBytes", "absent", "fixedWire"}
	RunTypeRelKeys = []string{"child", "children", "index", "return", "indexType", "parameters", "safeUnionChildren",
		"unionDiscriminators", "typeMeta", "typeArguments", "arguments", "extendsArguments", "implements", "extends"}
	FnTypeKeys = []string{"rtFnHash", "typeName", "code", "isNoop", "rtDependencies", "pureFnDependencies", "createRTFn", "alwaysThrowMessage"}
	PureFnKeys = []string{"key", "paramNames", "code", "pureFnDependencies", "createPureFn"}
	objectKeys = map[Kind][]string{
		KindRunType:       RunTypeFieldKeys,
		KindTypeFn:        FnTypeKeys,
		KindPureFn:        PureFnKeys,
		KindRunTypeBundle: {"key"},
		KindRunTypeFacade: {"key"},
	}
)

// entryObject renders an entry as an object literal; a hole is an absent member, read back undefined like the tuple's.
func entryObject(entry *Entry, slot0, depsSlot, iniSlot string) (string, error) {
	var members []string
	if entry.Kind == KindTypeFn {
		members = append(members, "familyTag:"+slot0)
	} else {
		members = append(members, "entryKind:"+slot0)
	}
	if depsSlot != "" {
		members = append(members, "deps:"+depsSlot)
	}
	if iniSlot != "" {
		members = append(members, "ini:"+iniSlot)
	}
	named, err := namedSlots(objectKeys[entry.Kind], entry.Args)
	if err != nil {
		return "", fmt.Errorf("entrymod: entry %q: %w", entry.Key, err)
	}
	members = append(members, named...)
	if entry.Kind == KindRunTypeBundle {
		rows, err := slotObjects(RunTypeFieldKeys, entry.Rows, "{}")
		if err != nil {
			return "", fmt.Errorf("entrymod: entry %q rows: %w", entry.Key, err)
		}
		rels, err := slotObjects(RunTypeRelKeys, entry.Rels, "undefined")
		if err != nil {
			return "", fmt.Errorf("entrymod: entry %q rels: %w", entry.Key, err)
		}
		members = append(members, "rows:["+rows+"]", "rels:["+rels+"]")
	}
	return "{" + strings.Join(members, ",") + "}", nil
}

// namedSlots pairs each present slot with its member name.
func namedSlots(keys, slots []string) ([]string, error) {
	if len(slots) > len(keys) {
		return nil, fmt.Errorf("%d slots, only %d member names", len(slots), len(keys))
	}
	var members []string
	for i, slot := range slots {
		if slot == "" || slot == "undefined" {
			continue
		}
		members = append(members, keys[i]+":"+slot)
	}
	return members, nil
}

// slotObjects renders rows as objects; a slot-less row renders as `empty`, the value the tuple's hole reads back as.
func slotObjects(keys []string, rows [][]string, empty string) (string, error) {
	out := make([]string, len(rows))
	for i, row := range rows {
		if len(row) == 0 {
			out[i] = empty
			continue
		}
		named, err := namedSlots(keys, row)
		if err != nil {
			return "", err
		}
		out[i] = "{" + strings.Join(named, ",") + "}"
	}
	return strings.Join(out, ",\n"), nil
}

// typeImportLines imports each named value, wire and mock settings type module type-only, deduped and sorted.
func typeImportLines(graph Graph, typeIDs, wireTypeIDs, compactTypeIDs, mockValuesIDs []string, typed bool, spell importpath.Speller) string {
	if !typed {
		return ""
	}
	var lines strings.Builder
	writeImportLines(&lines, graph, typeIDs, TypeDeclKey, "import type ", spell)
	writeImportLines(&lines, graph, wireTypeIDs, WireTypeDeclKey, "import type ", spell)
	writeImportLines(&lines, graph, compactTypeIDs, CompactTypeDeclKey, "import type ", spell)
	writeImportLines(&lines, graph, mockValuesIDs, MockValuesDeclKey, "import type ", spell)
	return lines.String()
}

// classImportLines imports registered classes' data types (type-only), typed handlers and class checks (values), sorted.
func classImportLines(graph Graph, dataIDs, handlerIDs, checkIDs []string, typed bool, spell importpath.Speller) string {
	if !typed {
		return ""
	}
	var lines strings.Builder
	writeImportLines(&lines, graph, dataIDs, ClassDataDeclKey, "import type ", spell)
	writeImportLines(&lines, graph, handlerIDs, ClassHandlerDeclKey, "import ", spell)
	writeNamedImportLines(&lines, graph, checkIDs, ClassHandlerDeclKey, "import ", func(id string) string { return constants.ClassCheckRefPrefix + id }, spell)
	return lines.String()
}

func writeImportLines(lines *strings.Builder, graph Graph, ids []string, keyOf func(string) string, clause string, spell importpath.Speller) {
	writeNamedImportLines(lines, graph, ids, keyOf, clause, func(id string) string { return ExportName(graph[keyOf(id)]) }, spell)
}

func writeNamedImportLines(lines *strings.Builder, graph Graph, ids []string, keyOf func(string) string, clause string, nameOf func(string) string, spell importpath.Speller) {
	sorted := slices.Clone(ids)
	sort.Strings(sorted)
	for _, typeID := range slices.Compact(sorted) {
		key := keyOf(typeID)
		if graph[key] == nil {
			continue
		}
		lines.WriteString(clause + "{" + nameOf(typeID) + "} from " + jsquote.Single(spell(importpath.Module(key))) + ";\n")
	}
}

// runtimeTypeModules lists, per module, the run-types types generated text may name.
var runtimeTypeModules = []struct {
	module string
	names  []codenode.TypeName
}{
	{marker.DefaultModule, []codenode.TypeName{codenode.RTValidationError, codenode.RTValidationErrorPathSegment}},
	{marker.DefaultModule + "/runtime", []codenode.TypeName{codenode.FnTypeEntry, codenode.JsonSchemaDoc, codenode.MissingEntry, codenode.PureFnEntry,
		codenode.PureFnId, codenode.RTUtils, codenode.RunTypeBundleEntry, codenode.RunTypeEntry, codenode.RunTypeFacadeEntry}},
	{marker.DefaultModule + "/mocking", []codenode.TypeName{codenode.MockAnswer, codenode.MockCall, codenode.MockMutable, codenode.MockRandom}},
}

var runtimeTypes = func() map[string]codenode.TypeName {
	names := map[string]codenode.TypeName{}
	for _, module := range runtimeTypeModules {
		for _, name := range module.names {
			names[name.ID] = name
		}
	}
	return names
}()

// RuntimeTypeNames is every run-types type a typed module imports by name.
func RuntimeTypeNames() []codenode.TypeName {
	return slices.Collect(maps.Values(runtimeTypes))
}

func RuntimeTypeName(spelled string) (codenode.TypeName, bool) {
	name, ok := runtimeTypes[spelled]
	return name, ok
}

// addRunTypesNames leaves the other names to the type module imports.
func addRunTypesNames(names *codenode.NameList, entryNames []codenode.TypeName) {
	for _, name := range entryNames {
		if name.Module == codenode.RunTypesType {
			names.Add(name)
		}
	}
}

// withTypedHeader prepends the type-only imports of used, plus extra lines, in emitMode ts.
func withTypedHeader(source string, used *codenode.NameList, extra []string, typed bool) string {
	if !typed {
		return source
	}
	for _, name := range used.All() {
		if _, listed := runtimeTypes[name.ID]; !listed {
			panic("entrymodules: runtimeTypeModules lacks the run-types type " + name.ID)
		}
	}
	var header strings.Builder
	for _, module := range runtimeTypeModules {
		var names []string
		for _, name := range module.names {
			if slices.Contains(used.All(), name) {
				names = append(names, name.ID)
			}
		}
		if len(names) > 0 {
			header.WriteString("import type {" + strings.Join(names, ", ") + "} from " + jsquote.Single(module.module) + ";\n")
		}
	}
	for _, line := range extra {
		header.WriteString(line + "\n")
	}
	return header.String() + source
}

// renderTypeDecl renders a type module: its type-only imports, a doc line naming the source type, and the export.
func renderTypeDecl(entry *Entry, spell importpath.Speller) string {
	var body strings.Builder
	selfName := ExportName(entry)
	for _, typeID := range entry.TypeImports {
		name := constants.TypeRefPrefix + typeID
		if name == selfName {
			continue
		}
		body.WriteString("import type {" + name + "} from " + jsquote.Single(spell(importpath.Module(TypeDeclKey(typeID)))) + ";\n")
	}
	for _, typeID := range entry.WireTypeImports {
		name := constants.WireTypeRefPrefix + typeID
		if name == selfName {
			continue
		}
		body.WriteString("import type {" + name + "} from " + jsquote.Single(spell(importpath.Module(WireTypeDeclKey(typeID)))) + ";\n")
	}
	for _, typeID := range entry.CompactTypeImports {
		if name := constants.CompactTypeRefPrefix + typeID; name != selfName {
			body.WriteString("import type {" + name + "} from " + jsquote.Single(spell(importpath.Module(CompactTypeDeclKey(typeID)))) + ";\n")
		}
	}
	for _, typeID := range entry.DataTypeImports {
		if name := constants.ClassDataRefPrefix + typeID; name != selfName {
			body.WriteString("import type {" + name + "} from " + jsquote.Single(spell(importpath.Module(ClassDataDeclKey(typeID)))) + ";\n")
		}
	}
	for _, typeID := range entry.MockValuesImports {
		if name := constants.MockValuesRefPrefix + typeID; name != selfName {
			body.WriteString("import type {" + name + "} from " + jsquote.Single(spell(importpath.Module(MockValuesDeclKey(typeID)))) + ";\n")
		}
	}
	if len(entry.TypeNames) > 0 {
		var names codenode.NameList
		addRunTypesNames(&names, entry.TypeNames)
		body.WriteString(withTypedHeader("", &names, nil, true))
	}
	for _, line := range entry.FormatImports {
		body.WriteString(line + "\n")
	}
	if entry.ModuleBody != "" {
		return body.String() + entry.ModuleBody
	}
	if entry.TypeDoc != "" {
		body.WriteString("/** " + strings.ReplaceAll(entry.TypeDoc, "*/", "*\\/") + " */\n")
	}
	body.WriteString("export type " + selfName + " = " + entry.TypeText + ";\n")
	return body.String()
}

func ambientLines(names []string) []string {
	sorted := slices.Clone(names)
	sort.Strings(sorted)
	var lines []string
	for _, name := range slices.Compact(sorted) {
		lines = append(lines, "declare const "+name+": unknown;")
	}
	return lines
}
