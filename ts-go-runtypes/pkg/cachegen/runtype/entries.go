package runtype

import (
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/hashid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/jsonsize"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// bundleKeyLength sizes the bundle's content-hash key: it only has to be unique within one runtime registry,
// and it changes whenever the row set does, so 10 dictionary chars is plenty.
const bundleKeyLength = 10

// RowHomes is where each runtype row is written: the one module reaching it, or the shared module of every row
// reached by the same set of modules, so a row ships once and a module imports only rows it reaches itself. A
// group too small to pay for a module is copied instead.
type RowHomes struct {
	home     map[string]string
	copied   map[string]bool
	roots    map[string]bool
	closures map[string][]string
}

// PlanRowHomes plans the homes over a whole program; a planner fed one file would keep every row in that file.
// A row's owner set always contains its parent's, so shared modules import only larger sets and never cycle.
func PlanRowHomes(dump protocol.Dump, moduleOf func(protocol.Site) string, fixedTuples bool) *RowHomes {
	nodes := indexNodes(dump.RunTypes)
	sitesByModule := groupReflectionSites(dump, moduleOf)
	homes := &RowHomes{home: map[string]string{}, copied: map[string]bool{}, roots: map[string]bool{}, closures: map[string][]string{}}
	owners := map[string][]string{}
	for _, module := range slices.Sorted(maps.Keys(sitesByModule)) {
		roots := reflectionRoots(sitesByModule[module])
		for _, root := range roots {
			homes.roots[root] = true
		}
		// Kept for the collector: a module's closure is the same in a one-file dump, which holds that file's types.
		homes.closures[module] = closureRows(roots, nodes)
		for _, id := range homes.closures[module] {
			owners[id] = append(owners[id], module)
		}
	}
	rowsBySet := map[string][]string{}
	for id, modules := range owners {
		if len(modules) == 1 {
			homes.home[id] = modules[0]
			continue
		}
		set := strings.Join(modules, "\x00")
		rowsBySet[set] = append(rowsBySet[set], id)
	}
	for _, rows := range rowsBySet {
		owned := len(owners[rows[0]])
		if rowBytes(rows, nodes, fixedTuples)*(owned-1) < sharedModuleBytes+sharedImportBytes*owned {
			for _, id := range rows {
				homes.copied[id] = true
			}
			continue
		}
		sort.Strings(rows)
		shared := sharedModuleDir + hashid.QuickHash(strings.Join(rows, ","), sharedModuleHashLength)
		for _, id := range rows {
			homes.home[id] = shared
		}
	}
	return homes
}

// sharedModuleDir prefixes a shared module's name, a hash of its row ids sized by sharedModuleHashLength.
const (
	sharedModuleDir        = constants.RunTypesFileModuleDir + "/shared/"
	sharedModuleHashLength = 10
)

// A copied group costs its rows once per extra owner, a shared module its wrapper plus one import line per owner.
const (
	sharedModuleBytes = 48
	sharedImportBytes = 64
)

// rowBytes is the rendered size of rows in the build's tuple wire mode, without a root size limit or a mock mark.
func rowBytes(rows []string, nodes map[string]*reflection.RunType, fixedTuples bool) int {
	size := 0
	for _, id := range rows {
		size += len(strings.Join(renderFactoryArgs(nodes[id], rootFacts{}, nil, nodes, fixedTuples), ",")) + 3
	}
	return size
}

// withCopies adds to rows the copied rows they or roots reach through other copied rows, never past a row with a
// module of its own; every one of them is in the closure of each module writing it, so a copy never leaks.
func (homes *RowHomes) withCopies(rows, roots []string, nodes map[string]*reflection.RunType) []string {
	seen := make(map[string]bool, len(rows))
	for _, id := range rows {
		seen[id] = true
	}
	out := slices.Clone(rows)
	queue := slices.Clone(rows)
	visit := func(id string) {
		if homes.copied[id] && nodes[id] != nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
			queue = append(queue, id)
		}
	}
	for _, root := range roots {
		visit(root)
	}
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, child := range collectRefDeps(nodes[id]) {
			visit(child)
		}
	}
	sort.Strings(out)
	return out
}

// directImports is the sorted set of modules other than self holding the roots or a child of rows; the runtime
// and the bundler follow each import's own imports for the rest.
func (homes *RowHomes) directImports(self string, rows, roots []string, nodes map[string]*reflection.RunType) []string {
	seen := map[string]bool{}
	add := func(id string) {
		if home := homes.home[id]; home != "" && home != self && nodes[id] != nil {
			seen[home] = true
		}
	}
	for _, root := range roots {
		add(root)
	}
	for _, id := range rows {
		for _, child := range collectRefDeps(nodes[id]) {
			add(child)
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// CollectEntries emits per module (nil moduleOf means one) a data entry of the rows it owns, importing the shared
// modules holding the rest of its closure, and a facade per root. Nil homes plans them from dump itself.
// The tuple key hashes the row ids and root size limits, so an evolved module re-registers after an HMR reload.
// JSONMaxBytes false leaves slot 21 off every root row, so a consumer not deriving request limits pays nothing.
func CollectEntries(dump protocol.Dump, opts RowOptions, moduleOf func(protocol.Site) string, homes *RowHomes) entrymodules.Graph {
	if homes == nil {
		homes = PlanRowHomes(dump, moduleOf, opts.FixedTuples)
	}
	graph := entrymodules.Graph{}
	nodes := indexNodes(dump.RunTypes)
	// A row is written once, so it carries its size limit when it is a root anywhere in the program.
	args := rowArgs{
		roots:       rootRowFacts(slices.Sorted(maps.Keys(homes.roots)), nodes, opts),
		marks:       mockMarks(nodes),
		fixedTuples: opts.FixedTuples,
	}
	sitesByModule := groupReflectionSites(dump, moduleOf)
	emittedShared := map[string]bool{}
	// Sorted, so the graph is deterministic.
	for _, module := range slices.Sorted(maps.Keys(sitesByModule)) {
		collectModule(graph, module, sitesByModule[module], nodes, args, homes, emittedShared)
	}
	return graph
}

// groupReflectionSites buckets the reflection-only sites by the module their file maps to.
func groupReflectionSites(dump protocol.Dump, moduleOf func(protocol.Site) string) map[string][]protocol.Site {
	sitesByModule := map[string][]protocol.Site{}
	for _, site := range dump.Sites {
		// Circular createX types add no rows: their guard is a path skeleton baked into the armed factory.
		if site.ID == "" || site.FnId != "" {
			continue
		}
		module := constants.RunTypesBundleBasename
		if moduleOf != nil {
			module = moduleOf(site)
		}
		sitesByModule[module] = append(sitesByModule[module], site)
	}
	return sitesByModule
}

// collectModule adds one module's data entry and facades to graph, plus every shared module its closure reaches.
func collectModule(graph entrymodules.Graph, module string, sites []protocol.Site, nodes map[string]*reflection.RunType,
	args rowArgs, homes *RowHomes, emittedShared map[string]bool) {
	roots := reflectionRoots(sites)
	closure := homes.closures[module]
	rowsByHome := map[string][]string{}
	for _, id := range closure {
		rowsByHome[homes.home[id]] = append(rowsByHome[homes.home[id]], id)
	}
	// Every row of a shared module is in the closure of each module reaching it, so the slice is the whole module.
	// Copied rows have no home ("") and ride withCopies instead.
	for _, shared := range slices.Sorted(maps.Keys(rowsByHome)) {
		if shared == "" || shared == module || emittedShared[shared] {
			continue
		}
		emittedShared[shared] = true
		rows := homes.withCopies(rowsByHome[shared], nil, nodes)
		addDataEntry(graph, shared, "rts_"+path.Base(shared), rows, nodes, args, homes.directImports(shared, rows, nil, nodes))
	}
	dataKey := module + moduleKeySeparator + dataEntryName
	// A root missing from the dump still gets a facade so the injected import resolves; the runtime sees a registry miss.
	var facadeDeps []string
	if len(closure) > 0 {
		rows := homes.withCopies(rowsByHome[module], roots, nodes)
		addDataEntry(graph, module, "", rows, nodes, args, homes.directImports(module, rows, roots, nodes))
		facadeDeps = []string{dataKey}
	}
	extraDeps := reflectionSiteDemandKeys(sites)
	for _, root := range roots {
		graph.Add(&entrymodules.Entry{
			Key:      module + moduleKeySeparator + root,
			Kind:     entrymodules.KindRunTypeFacade,
			Module:   module,
			Export:   root,
			Args:     []string{quoteJS(root)},
			Deps:     facadeDeps,
			SoftDeps: extraDeps[root],
		})
	}
}

// addDataEntry adds module's data entry holding rows, importing the data entries of the modules in imports.
// A file whose rows are all shared still gets one, with no rows, so each facade keeps a single data dep.
func addDataEntry(graph entrymodules.Graph, module, export string, rows []string, nodes map[string]*reflection.RunType,
	args rowArgs, imports []string) {
	sort.Strings(rows)
	indexOf := make(map[string]int, len(rows))
	for i, id := range rows {
		indexOf[id] = i
	}
	var footer strings.Builder
	rowSlots := make([][]string, len(rows))
	relSlots := make([][]string, len(rows))
	keyParts := make([]string, len(rows))
	for i, id := range rows {
		rowSlots[i] = renderFactoryArgs(nodes[id], args.roots[id], args.marks, nodes, args.fixedTuples)
		// Refs ride the parallel `rels` array as row indices, or as ids for a row another module holds; only
		// expression-specials need the footer, so ini is mostly a hole.
		relSlots[i] = relationSlots(nodes[id], indexOf)
		if hasBundleSpecials(nodes[id]) {
			writeBundleSpecials(&footer, nodes[id])
		}
		keyParts[i] = id
		if facts := args.roots[id]; facts.jsonMax > 0 {
			keyParts[i] += ":" + strconv.Itoa(facts.jsonMax)
		}
		if args.roots[id].encoderOnly {
			keyParts[i] += ":e"
		}
	}
	// Trailing leaf rows carry no relations: trimmed, the runtime's `rels[i]` read returns undefined for them.
	relEnd := len(relSlots)
	for relEnd > 0 && len(relSlots[relEnd-1]) == 0 {
		relEnd--
	}
	deps := make([]string, len(imports))
	for i, imported := range imports {
		deps[i] = imported + moduleKeySeparator + dataEntryName
	}
	// The imports join the key: the runtime skips a key it has seen, so two files owning no rows of their own
	// must still differ by the shared modules they load. A module importing nothing keeps its rows-only key.
	keyText := strings.Join(keyParts, ",")
	if len(imports) > 0 {
		keyText += ">" + strings.Join(imports, ",")
	}
	tupleKey := "rts_" + hashid.QuickHash(keyText, bundleKeyLength)
	graph.Add(&entrymodules.Entry{
		Key:      module + moduleKeySeparator + dataEntryName,
		Kind:     entrymodules.KindRunTypeBundle,
		Module:   module,
		Export:   export,
		Args:     []string{quoteJS(tupleKey)},
		Rows:     rowSlots,
		Rels:     relSlots[:relEnd],
		InitBody: footer.String(),
		Deps:     deps,
	})
}

// moduleKeySeparator joins a module to an entry name in a graph key; no module path or type id contains it.
const moduleKeySeparator = "#"

const dataEntryName = "rts"

// reflectionSiteDemandKeys maps each reflection root id to the deduped, sorted cache-entry keys its sites demand
// BEYOND the runtype graph: today the fmt (formatTransform) entry a createMockDataFn-shaped site needs so
// generated mocks apply declared format transforms (see scan.go mockFormatTransformDemand). They ride the
// facade's SoftDeps; an entry the emitter dropped degrades to a KindMissing stub, so the import still resolves
// and the mock walker simply finds no transform.
func reflectionSiteDemandKeys(sites []protocol.Site) map[string][]string {
	byRoot := map[string]map[string]bool{}
	for _, site := range sites {
		if site.ID == "" || site.FnId != "" || len(site.Demand) == 0 {
			continue
		}
		for _, demand := range site.Demand {
			if demand.FnHash == "" {
				continue
			}
			if byRoot[site.ID] == nil {
				byRoot[site.ID] = map[string]bool{}
			}
			byRoot[site.ID][demand.FnHash+"_"+site.ID] = true
		}
	}
	if len(byRoot) == 0 {
		return nil
	}
	out := make(map[string][]string, len(byRoot))
	for id, keys := range byRoot {
		list := make([]string, 0, len(keys))
		for key := range keys {
			list = append(list, key)
		}
		sort.Strings(list)
		out[id] = list
	}
	return out
}

// indexNodes maps every dumped RunType by its id, skipping nil / id-less nodes.
func indexNodes(runTypes []*reflection.RunType) map[string]*reflection.RunType {
	nodes := make(map[string]*reflection.RunType, len(runTypes))
	for _, runType := range runTypes {
		if runType != nil && runType.ID != "" {
			nodes[runType.ID] = runType
		}
	}
	return nodes
}

// RowOptions are the build options a reflection row renders from.
type RowOptions struct {
	// JSONMaxBytes computes the root rows' compact-JSON maximum (slot 21).
	JSONMaxBytes bool
	// FixedTuples sizes and marks tuples for the fixed-length tuple wire (slots 22 and 23).
	FixedTuples bool
}

// mockMarks is the flag a row carries for the mock, by id: `noValue` when no value can exist, `nonDataValue` when
// `validate` drops such a value from a union though the node itself is data (`{a: symbol}`).
func mockMarks(nodes map[string]*reflection.RunType) map[string]string {
	marks := map[string]string{}
	resolve := func(node *reflection.RunType) *reflection.RunType {
		if node != nil && node.Kind == reflection.KindRef {
			return nodes[node.ID]
		}
		return node
	}
	for id, node := range nodes {
		if !node.NotSupported && reflection.ValueNonData(node, resolve) != reflection.Data {
			marks[id] = "nonDataValue"
		}
	}
	for id := range reflection.NoValueIDs(nodes) {
		marks[id] = "noValue"
	}
	return marks
}

// rowArgs is what a data entry's rows render from besides the nodes.
type rowArgs struct {
	roots       map[string]rootFacts
	marks       map[string]string
	fixedTuples bool
}

// CollectEntriesPerNode is the allModules-mode collector: one entrymodules.Entry per cached RunType, its Deps
// the KindRef ids the footer references so the assembler imports each child's module. Every interned runtype
// gets an entry, demand scoping happening at the dump layer. Measured slower than the bundle on dense
// reflection graphs, which is why the bundle replaced it; kept as the allModules escape hatch.
func CollectEntriesPerNode(dump protocol.Dump, opts RowOptions) entrymodules.Graph {
	graph := make(entrymodules.Graph, len(dump.RunTypes))
	// As on the bundle path, a mock-shaped site's fmt entries ride the root node's own module as SoftDeps.
	extraDeps := reflectionSiteDemandKeys(dump.Sites)
	nodes := indexNodes(dump.RunTypes)
	roots := rootRowFacts(reflectionRoots(dump.Sites), nodes, opts)
	marks := mockMarks(nodes)
	for _, runType := range dump.RunTypes {
		if runType == nil || runType.ID == "" {
			continue
		}
		var footer strings.Builder
		// Per-node footers wire ref slots through `c('<id>')` registry lookups, each child riding its own module
		// dep, unlike the data bundle's row indices.
		writeFooter(&footer, runType)
		args := renderFactoryArgs(runType, roots[runType.ID], marks, nodes, opts.FixedTuples)
		graph.Add(&entrymodules.Entry{
			Key:      runType.ID,
			Kind:     entrymodules.KindRunType,
			Args:     args,
			InitBody: footer.String(),
			Deps:     collectRefDeps(runType),
			SoftDeps: extraDeps[runType.ID],
		})
	}
	return graph
}

// rootFacts ride only root rows: mion reads them off the params / return roots; on nested rows they bloat every bundle.
type rootFacts struct {
	// jsonMax is the compact-JSON maximum (cachegen/jsonsize, slot 21), 0 when unbounded or off (a hole).
	jsonMax int
	// encoderOnly (typefunctions.NewEncoderOnlyCheck) makes the router refuse a call sent without the rows.
	encoderOnly bool
}

// rootRowFacts computes the rootFacts of every root, keyed by id; a root with none is absent.
func rootRowFacts(roots []string, nodes map[string]*reflection.RunType, opts RowOptions) map[string]rootFacts {
	out := make(map[string]rootFacts, len(roots))
	encoderOnly := typefunctions.NewEncoderOnlyCheck(nodes, opts.FixedTuples)
	for _, root := range roots {
		node := nodes[root]
		if node == nil {
			continue
		}
		var facts rootFacts
		if opts.JSONMaxBytes {
			if result := jsonsize.MaxBytes(node, nodes, opts.FixedTuples); result.Bounded {
				facts.jsonMax = result.Bytes
			}
		}
		facts.encoderOnly = encoderOnly(node)
		if facts != (rootFacts{}) {
			out[root] = facts
		}
	}
	return out
}

// reflectionRoots returns the deduped, sorted ids of every reflection-only site, one injecting the bare id
// (FnId empty): getRunTypeId / value-first builders / createMockDataFn. createX sites demand fn entries instead.
func reflectionRoots(sites []protocol.Site) []string {
	var roots []string
	seen := make(map[string]bool)
	for _, site := range sites {
		if site.ID == "" || site.FnId != "" || seen[site.ID] {
			continue
		}
		seen[site.ID] = true
		roots = append(roots, site.ID)
	}
	sort.Strings(roots)
	return roots
}

// closureRows walks the ref-bearing slots from every root and returns the reachable ids, sorted alphabetically:
// row order is registration order and footers run only after every row registered, so any deterministic order
// works. Refs to ids absent from the dump are skipped, the footer still referencing them and the runtime
// registry surfacing the miss.
func closureRows(roots []string, nodes map[string]*reflection.RunType) []string {
	visited := make(map[string]bool, len(nodes))
	queue := make([]string, 0, len(roots))
	for _, root := range roots {
		if nodes[root] != nil && !visited[root] {
			visited[root] = true
			queue = append(queue, root)
		}
	}
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, dep := range collectRefDeps(nodes[id]) {
			if nodes[dep] != nil && !visited[dep] {
				visited[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	rows := make([]string, 0, len(visited))
	for id := range visited {
		rows = append(rows, id)
	}
	sort.Strings(rows)
	return rows
}

// collectRefDeps gathers the distinct KindRef ids in runType's ref-bearing slots, the ones writeFooter patches;
// an inline non-ref child embeds as a JSON literal and contributes no row.
func collectRefDeps(runType *reflection.RunType) []string {
	var deps []string
	seen := make(map[string]bool)
	runType.EachRefSlot(func(child *reflection.RunType) {
		if child.Kind != reflection.KindRef || child.ID == "" || seen[child.ID] {
			return
		}
		seen[child.ID] = true
		deps = append(deps, child.ID)
	})
	return deps
}
