package runtype

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

// emit collects + renders the runtype modules (the bundle plus one facade per
// root) demanding every listed node as a reflection root, and returns the
// concatenated sources in sorted-basename order (deterministic, so the
// byte-equality tests below stay stable).
func emit(t *testing.T, runTypes []*reflection.RunType) string {
	t.Helper()
	modules := emitModules(t, allIDs(runTypes), runTypes)
	basenames := make([]string, 0, len(modules))
	for basename := range modules {
		basenames = append(basenames, basename)
	}
	sort.Strings(basenames)
	var all strings.Builder
	for _, basename := range basenames {
		all.WriteString(modules[basename])
		all.WriteString("\n")
	}
	return all.String()
}

// emitModules runs CollectEntries with the given reflection roots (one bare-id
// site per root) and renders the resulting graph.
func emitModules(t *testing.T, roots []string, runTypes []*reflection.RunType) map[string]string {
	t.Helper()
	return emitModulesWith(t, roots, runTypes, true)
}

// emitModulesWith is emitModules with the project's jsonMaxBytes switch explicit.
func emitModulesWith(t *testing.T, roots []string, runTypes []*reflection.RunType, jsonMaxBytes bool) map[string]string {
	t.Helper()
	return emitModulesOpts(t, roots, runTypes, RowOptions{JSONMaxBytes: jsonMaxBytes})
}

// emitModulesOpts is emitModules with every row option explicit.
func emitModulesOpts(t *testing.T, roots []string, runTypes []*reflection.RunType, opts RowOptions) map[string]string {
	t.Helper()
	sites := make([]protocol.Site, 0, len(roots))
	for _, root := range roots {
		sites = append(sites, protocol.Site{ID: root})
	}
	graph := CollectEntries(protocol.Dump{RunTypes: runTypes, Sites: sites}, opts, nil, nil)
	modules, err := entrymodules.RenderGrouped(graph, nil, false, importpath.VirtualModules)
	if err != nil {
		t.Fatalf("entrymodules.Render: %v", err)
	}
	return modules
}

// bundleOf returns the single data-bundle module source.
func bundleOf(t *testing.T, modules map[string]string) string {
	t.Helper()
	source, ok := modules[constants.RunTypesBundleBasename]
	if !ok {
		t.Fatalf("no %q bundle module rendered, got %v", constants.RunTypesBundleBasename, keysOfModules(modules))
	}
	return source
}

func allIDs(runTypes []*reflection.RunType) []string {
	ids := make([]string, 0, len(runTypes))
	for _, runType := range runTypes {
		ids = append(ids, runType.ID)
	}
	return ids
}

func keysOfModules(modules map[string]string) []string {
	keys := make([]string, 0, len(modules))
	for key := range modules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func intPtr(n int) *int { return &n }

// TestBundleShape — a module holds the data tuple [4,<hole>,<ini|hole>,'rts_<hash>',[rows…],[rels…]].
// Each root's facade export, [5,()=>[__rt_runtypes],<hole>,'<rootId>'], references that tuple directly.
func TestBundleShape(t *testing.T) {
	modules := emitModules(t, []string{"x1"}, []*reflection.RunType{{ID: "x1", Kind: reflection.KindString}})
	bundle := bundleOf(t, modules)
	if !strings.Contains(bundle, "export const __rt_runtypes=[4,,,'rts_") {
		t.Errorf("expected bundle tuple head [4,,,'rts_…'], got:\n%s", bundle)
	}
	if !strings.Contains(bundle, ",[['x1',5]],[]];") {
		t.Errorf("expected single row [['x1',5]] + empty rels, got:\n%s", bundle)
	}
	if strings.Contains(bundle, "import ") {
		t.Errorf("a module's facades reference its data tuple directly, so it imports nothing:\n%s", bundle)
	}
	if !strings.Contains(bundle, "export const __rt_x1=[5,()=>[__rt_runtypes],,'x1'];") {
		t.Errorf("facade tuple mismatch, got:\n%s", bundle)
	}
	if len(modules) != 1 {
		t.Errorf("the facades fold into the module, got %v", keysOfModules(modules))
	}
}

// emitFileModules renders one dump whose reflection sites sit in the files named by siteFiles (root → file).
func emitFileModules(t *testing.T, siteFiles map[string]string, runTypes []*reflection.RunType, jsonMaxBytes bool) map[string]string {
	t.Helper()
	sites := make([]protocol.Site, 0, len(siteFiles))
	for root, file := range siteFiles {
		sites = append(sites, protocol.Site{ID: root, File: file})
	}
	return emitFileModulesSites(t, sites, runTypes, jsonMaxBytes)
}

// TestCollectEntries_PerFileGroups — each file's module holds only its own roots' closure, never another file's rows.
func TestCollectEntries_PerFileGroups(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"clientRoot": "client", "serverRoot": "server"}, []*reflection.RunType{
		{ID: "clientRoot", Kind: reflection.KindProperty, Name: "c", Child: reflection.NewRef("clientChild")},
		{ID: "clientChild", Kind: reflection.KindString},
		{ID: "serverRoot", Kind: reflection.KindProperty, Name: "s", Child: reflection.NewRef("serverChild")},
		{ID: "serverChild", Kind: reflection.KindNumber},
	}, false)
	client, server := modules["rt/client"], modules["rt/server"]
	if !strings.Contains(client, "'clientChild'") || strings.Contains(client, "server") {
		t.Errorf("the client module carries only its own closure:\n%s", client)
	}
	if !strings.Contains(server, "'serverChild'") || strings.Contains(server, "client") {
		t.Errorf("the server module carries only its own closure:\n%s", server)
	}
}

// wide pads a property name so its row group outweighs a shared module and gets one.
func wide(name string) string { return name + strings.Repeat("_", 200) }

// rowModules lists the modules whose data rows carry the row id.
func rowModules(modules map[string]string, id string) []string {
	var out []string
	for name, source := range modules {
		if strings.Contains(source, "['"+id+"',") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// importedModules follows a module's imports to every module it loads, itself included.
func importedModules(modules map[string]string, start string) map[string]bool {
	seen := map[string]bool{}
	stack := []string{start}
	for len(stack) > 0 {
		name := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[name] {
			continue
		}
		seen[name] = true
		for _, line := range strings.Split(modules[name], "\n") {
			if from := strings.Index(line, "'rtmod:/"); strings.HasPrefix(line, "import ") && from >= 0 {
				stack = append(stack, strings.TrimSuffix(line[from+len("'rtmod:/"):], ".js';"))
			}
		}
	}
	return seen
}

// TestCollectEntries_SharedRowWrittenOnce — a row two files reach is written once, in a shared module both import.
func TestCollectEntries_SharedRowWrittenOnce(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"aRoot": "a", "bRoot": "b"}, []*reflection.RunType{
		{ID: "aRoot", Kind: reflection.KindProperty, Name: "a", Child: reflection.NewRef("shared")},
		{ID: "bRoot", Kind: reflection.KindProperty, Name: "b", Child: reflection.NewRef("shared")},
		{ID: "shared", Kind: reflection.KindProperty, Name: wide("shared"), Child: reflection.NewRef("str")},
		{ID: "str", Kind: reflection.KindString},
	}, false)
	homes := rowModules(modules, "shared")
	if len(homes) != 1 || !strings.HasPrefix(homes[0], "rt/shared/") {
		t.Fatalf("the shared row must be written once, in rt/shared/, got %v", homes)
	}
	for _, module := range []string{"rt/a", "rt/b"} {
		if !importedModules(modules, module)[homes[0]] {
			t.Errorf("%s must import %s:\n%s", module, homes[0], modules[module])
		}
	}
	if got := rowModules(modules, "aRoot"); len(got) != 1 || got[0] != "rt/a" {
		t.Errorf("a row only one file reaches stays in that file, got %v", got)
	}
}

// TestCollectEntries_NoRowLeaksAcrossFiles — a client loads only rows its own roots reach, through every import.
func TestCollectEntries_NoRowLeaksAcrossFiles(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"clientRoot": "client", "serverRoot": "server"}, []*reflection.RunType{
		{ID: "clientRoot", Kind: reflection.KindProperty, Name: "c", Child: reflection.NewRef("sharedObj")},
		{ID: "serverRoot", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("serverProp"), reflection.NewRef("serverObj")}},
		{ID: "serverObj", Kind: reflection.KindProperty, Name: "o", Child: reflection.NewRef("sharedObj")},
		{ID: "serverProp", Kind: reflection.KindProperty, Name: "serverSecret", Child: reflection.NewRef("str")},
		{ID: "sharedObj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("sharedProp")}},
		{ID: "sharedProp", Kind: reflection.KindProperty, Name: wide("both"), Child: reflection.NewRef("str")},
		{ID: "str", Kind: reflection.KindString},
	}, false)
	var loaded strings.Builder
	for name := range importedModules(modules, "rt/client") {
		loaded.WriteString(modules[name])
	}
	if strings.Contains(loaded.String(), "serverSecret") || strings.Contains(loaded.String(), "'serverObj'") {
		t.Errorf("the client must load no server-only row, got:\n%s", loaded.String())
	}
	for _, id := range []string{"clientRoot", "serverRoot", "serverObj", "serverProp", "sharedObj", "sharedProp", "str"} {
		if got := rowModules(modules, id); len(got) != 1 {
			t.Errorf("row %s must be written exactly once, got %v", id, got)
		}
	}
}

// TestCollectEntries_SharedModulesNest — rows three files reach and rows two reach land in two modules, the smaller
// set importing the larger, so shared modules never form a cycle.
func TestCollectEntries_SharedModulesNest(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"aRoot": "a", "bRoot": "b", "cRoot": "c"}, []*reflection.RunType{
		{ID: "aRoot", Kind: reflection.KindProperty, Name: "a", Child: reflection.NewRef("pair")},
		{ID: "bRoot", Kind: reflection.KindProperty, Name: "b", Child: reflection.NewRef("pair")},
		{ID: "cRoot", Kind: reflection.KindProperty, Name: "c", Child: reflection.NewRef("leaf")},
		{ID: "pair", Kind: reflection.KindProperty, Name: wide("p"), Child: reflection.NewRef("leaf")},
		{ID: "leaf", Kind: reflection.KindProperty, Name: wide("l"), Child: reflection.NewRef("str")},
		{ID: "str", Kind: reflection.KindString},
	}, false)
	pairHome, leafHome := rowModules(modules, "pair"), rowModules(modules, "leaf")
	if len(pairHome) != 1 || len(leafHome) != 1 || pairHome[0] == leafHome[0] {
		t.Fatalf("pair and leaf must each be written once, apart, got %v and %v", pairHome, leafHome)
	}
	if !importedModules(modules, pairHome[0])[leafHome[0]] || importedModules(modules, leafHome[0])[pairHome[0]] {
		t.Errorf("the {a,b} module imports the {a,b,c} one, never the reverse:\n%s\n%s", modules[pairHome[0]], modules[leafHome[0]])
	}
	// a reaches leaf only through pair, so it imports pair alone and loads leaf through it.
	if strings.Contains(modules["rt/a"], "'rtmod:/"+leafHome[0]+".js'") {
		t.Errorf("rt/a must import only the shared module its own rows point into:\n%s", modules["rt/a"])
	}
}

// TestCollectEntries_SharedRootKeepsSizeLimit — a root another file reaches nested is written once, with its limit.
func TestCollectEntries_SharedRootKeepsSizeLimit(t *testing.T) {
	flagRow := func(jsonMaxBytes bool) (string, []string) {
		// The holder's file sorts first and writes the shared module, so the limit must come from the whole program.
		modules := emitFileModules(t, map[string]string{"flag": "b", "holder": "a"}, []*reflection.RunType{
			{ID: "flag", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("flagProp")}},
			{ID: "flagProp", Kind: reflection.KindProperty, Name: wide("on"), Child: reflection.NewRef("bool")},
			{ID: "bool", Kind: reflection.KindBoolean},
			{ID: "holder", Kind: reflection.KindProperty, Name: "h", Child: reflection.NewRef("flag")},
		}, jsonMaxBytes)
		homes := rowModules(modules, "flag")
		if len(homes) != 1 {
			t.Fatalf("the shared root must be written once, got %v", homes)
		}
		for _, line := range strings.Split(modules[homes[0]], "\n") {
			if start := strings.Index(line, "['flag',"); start >= 0 {
				return line[start:], homes
			}
		}
		return "", homes
	}
	limited, homes := flagRow(true)
	plain, _ := flagRow(false)
	if !strings.HasPrefix(homes[0], "rt/shared/") || limited == plain {
		t.Errorf("the shared root row in %v must carry its size limit:\nwith: %s\nwithout: %s", homes, limited, plain)
	}
}

// TestCollectEntries_KeyCoversImports — two files owning no rows of their own still get distinct tuple keys when
// they load different shared modules, since the runtime skips a key it has already seen.
func TestCollectEntries_KeyCoversImports(t *testing.T) {
	// c and d reflect the same roots as a and b, so a and b own no rows and import one shared module each.
	modules := emitFileModulesSites(t, []protocol.Site{{ID: "x1", File: "a"}, {ID: "x1", File: "c"}, {ID: "y1", File: "b"}, {ID: "y1", File: "d"}}, []*reflection.RunType{
		{ID: "x1", Kind: reflection.KindProperty, Name: wide("x"), Child: reflection.NewRef("str")},
		{ID: "y1", Kind: reflection.KindProperty, Name: wide("y"), Child: reflection.NewRef("num")},
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
	}, false)
	keyOf := func(module string) string {
		start := strings.Index(modules[module], "'rts_")
		if start < 0 {
			t.Fatalf("%s has no data tuple:\n%s", module, modules[module])
		}
		return modules[module][start : start+16]
	}
	if keyOf("rt/a") == keyOf("rt/b") {
		t.Errorf("files loading different shared modules must not share a tuple key, both %s:\n%s\n%s", keyOf("rt/a"), modules["rt/a"], modules["rt/b"])
	}
}

// emitFileModulesSites renders a dump from explicit sites, for a root several files reflect.
func emitFileModulesSites(t *testing.T, sites []protocol.Site, runTypes []*reflection.RunType, jsonMaxBytes bool) map[string]string {
	t.Helper()
	graph := CollectEntries(protocol.Dump{RunTypes: runTypes, Sites: sites}, RowOptions{JSONMaxBytes: jsonMaxBytes}, func(site protocol.Site) string { return "rt/" + site.File }, nil)
	modules, err := entrymodules.RenderGrouped(graph, nil, false, importpath.VirtualModules)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return modules
}

// TestCollectEntries_TinySharedGroupCopied — a group smaller than a module plus its import lines is copied into
// each module using it, and no shared module is written for it.
func TestCollectEntries_TinySharedGroupCopied(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"aRoot": "a", "bRoot": "b"}, []*reflection.RunType{
		{ID: "aRoot", Kind: reflection.KindProperty, Name: "a", Child: reflection.NewRef("str")},
		{ID: "bRoot", Kind: reflection.KindProperty, Name: "b", Child: reflection.NewRef("str")},
		{ID: "str", Kind: reflection.KindString},
	}, false)
	if got := rowModules(modules, "str"); len(got) != 2 || got[0] != "rt/a" || got[1] != "rt/b" {
		t.Errorf("the tiny row must be copied into both files, got %v", got)
	}
	for name, source := range modules {
		if strings.HasPrefix(name, "rt/shared/") || strings.Contains(source, "import ") {
			t.Errorf("no shared module and no import for a tiny group, got %s:\n%s", name, source)
		}
	}
}

// TestCollectEntries_CopiesReachEachOther — a copied row reached only through another copied row is copied too.
func TestCollectEntries_CopiesReachEachOther(t *testing.T) {
	modules := emitFileModules(t, map[string]string{"aRoot": "a", "bRoot": "b"}, []*reflection.RunType{
		{ID: "aRoot", Kind: reflection.KindProperty, Name: "a", Child: reflection.NewRef("tiny")},
		{ID: "bRoot", Kind: reflection.KindProperty, Name: "b", Child: reflection.NewRef("tiny")},
		{ID: "tiny", Kind: reflection.KindProperty, Name: "t", Child: reflection.NewRef("str")},
		{ID: "str", Kind: reflection.KindString},
	}, false)
	for _, id := range []string{"tiny", "str"} {
		if got := rowModules(modules, id); len(got) != 2 || got[0] != "rt/a" || got[1] != "rt/b" {
			t.Errorf("%s must be copied into both files, got %v", id, got)
		}
	}
}

// TestCollectEntries_Deterministic — the same dump renders the same modules, shared names included.
func TestCollectEntries_Deterministic(t *testing.T) {
	render := func() map[string]string {
		return emitFileModules(t, map[string]string{"aRoot": "a", "bRoot": "b", "cRoot": "c"}, []*reflection.RunType{
			{ID: "aRoot", Kind: reflection.KindProperty, Name: "a", Child: reflection.NewRef("shared")},
			{ID: "bRoot", Kind: reflection.KindProperty, Name: "b", Child: reflection.NewRef("shared")},
			{ID: "cRoot", Kind: reflection.KindProperty, Name: "c", Child: reflection.NewRef("other")},
			{ID: "shared", Kind: reflection.KindProperty, Name: wide("shared"), Child: reflection.NewRef("str")},
			{ID: "other", Kind: reflection.KindProperty, Name: wide("other"), Child: reflection.NewRef("str")},
			{ID: "str", Kind: reflection.KindString},
		}, false)
	}
	first, second := render(), render()
	if len(rowModules(first, "shared")) != 1 || !strings.HasPrefix(rowModules(first, "shared")[0], "rt/shared/") {
		t.Fatalf("the fixture must produce a shared module, got %v", keysOfModules(first))
	}
	if len(first) != len(second) {
		t.Fatalf("module sets differ: %v vs %v", keysOfModules(first), keysOfModules(second))
	}
	for name, source := range first {
		if second[name] != source {
			t.Errorf("%s differs between runs", name)
		}
	}
}

// TestCollectEntries_SameRootInTwoFiles — one root reflected in two files gets a facade in each module.
func TestCollectEntries_SameRootInTwoFiles(t *testing.T) {
	graph := CollectEntries(protocol.Dump{
		RunTypes: []*reflection.RunType{{ID: "root1", Kind: reflection.KindString}},
		Sites:    []protocol.Site{{ID: "root1", File: "a"}, {ID: "root1", File: "b"}},
	}, RowOptions{}, func(site protocol.Site) string { return "rt/" + site.File }, nil)
	modules, err := entrymodules.RenderGrouped(graph, nil, false, importpath.VirtualModules)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, module := range []string{"rt/a", "rt/b"} {
		if !strings.Contains(modules[module], "export const __rt_root1=[5,") {
			t.Errorf("%s must export the root's facade:\n%s", module, modules[module])
		}
	}
}

// TestCollectEntries_KeyCoversJSONMax — a moved root size limit changes the tuple key, so HMR re-registers the module.
func TestCollectEntries_KeyCoversJSONMax(t *testing.T) {
	key := func(jsonMaxBytes bool) string {
		module := emitFileModules(t, map[string]string{"x1": "a"}, []*reflection.RunType{{ID: "x1", Kind: reflection.KindBoolean}}, jsonMaxBytes)["rt/a"]
		start := strings.Index(module, "'rts_")
		return module[start : start+16]
	}
	if key(true) == key(false) {
		t.Errorf("a size limit change must move the tuple key, both %s", key(true))
	}
}

// TestCollectEntries_SoftDepsScopedToFile — a mock-data demand rides only the facade of the file that made it.
func TestCollectEntries_SoftDepsScopedToFile(t *testing.T) {
	graph := CollectEntries(protocol.Dump{
		RunTypes: []*reflection.RunType{{ID: "root1", Kind: reflection.KindString}},
		Sites: []protocol.Site{
			{ID: "root1", File: "mocks", Demand: []protocol.SiteDemand{{FnHash: "fmtx", LoadedByTypeEntry: true}}},
			{ID: "root1", File: "plain"},
		},
	}, RowOptions{}, func(site protocol.Site) string { return "rt/" + site.File }, nil)
	if deps := graph["rt/mocks#root1"].SoftDeps; len(deps) != 1 {
		t.Errorf("the mocking file's facade carries its demand, got %v", deps)
	}
	if deps := graph["rt/plain#root1"].SoftDeps; len(deps) != 0 {
		t.Errorf("the plain file's facade carries nothing, got %v", deps)
	}
}

// TestCollectEntries_EmptyClosureExportsOnly — a root missing from the dump gets its facade but no empty data tuple.
func TestCollectEntries_EmptyClosureExportsOnly(t *testing.T) {
	module := emitFileModules(t, map[string]string{"gone1": "a"}, nil, false)["rt/a"]
	if !strings.Contains(module, "export const __rt_gone1=[5,,,'gone1'];") || strings.Contains(module, "[4,") {
		t.Errorf("expected a dep-less facade and no data tuple, got:\n%s", module)
	}
}

// TestBundleRowsLineSeparated — a multi-row data array puts each row on its
// own line (readability); a single-row bundle stays on one line. The rows
// remain comma-joined inside the array, so this is whitespace-only.
func TestBundleRowsLineSeparated(t *testing.T) {
	multi := bundleOf(t, emitModules(t, []string{"aaa111", "bbb222"}, []*reflection.RunType{
		{ID: "aaa111", Kind: reflection.KindString},
		{ID: "bbb222", Kind: reflection.KindNumber},
	}))
	if !strings.Contains(multi, "],\n[") {
		t.Errorf("expected one row per line (`],\\n[`), got:\n%s", multi)
	}
	single := bundleOf(t, emitModules(t, []string{"aaa111"}, []*reflection.RunType{
		{ID: "aaa111", Kind: reflection.KindString},
	}))
	if strings.Contains(single, "],\n[") {
		t.Errorf("single-row bundle must not carry a row separator, got:\n%s", single)
	}
}

// TestNoReflectionRoots — a dump without reflection sites emits NO runtype
// modules at all (createX-only files pay zero reflection payload).
func TestNoReflectionRoots(t *testing.T) {
	graph := CollectEntries(protocol.Dump{
		RunTypes: []*reflection.RunType{{ID: "x1", Kind: reflection.KindString}},
		Sites:    []protocol.Site{{ID: "x1", FnId: "Qm3p"}}, // createX site, not reflection
	}, RowOptions{JSONMaxBytes: true}, nil, nil)
	if len(graph) != 0 {
		t.Fatalf("expected empty graph for fn-only sites, got %d entries", len(graph))
	}
}

// TestClosureScopedToRoots — only nodes reachable from the demanded roots
// become rows; unrelated dumped nodes stay out of the bundle.
func TestClosureScopedToRoots(t *testing.T) {
	modules := emitModules(t, []string{"root1"}, []*reflection.RunType{
		{ID: "root1", Kind: reflection.KindProperty, Name: "p", Child: reflection.NewRef("chld1")},
		{ID: "chld1", Kind: reflection.KindString},
		{ID: "lone1", Kind: reflection.KindNumber},
	})
	bundle := bundleOf(t, modules)
	if !strings.Contains(bundle, "['chld1',5]") {
		t.Errorf("closure row chld1 missing:\n%s", bundle)
	}
	if strings.Contains(bundle, "lone1") {
		t.Errorf("unreachable node lone1 must not be a row:\n%s", bundle)
	}
	if _, ok := modules["lone1"]; ok {
		t.Errorf("no facade for an undemanded node")
	}
}

// TestSimpleAtomic — a single KindString node emits row `['id',5]` with
// all trailing hole args trimmed.
func TestSimpleAtomic(t *testing.T) {
	out := emit(t, []*reflection.RunType{{ID: "LrjxT1", Kind: reflection.KindString}})
	if !strings.Contains(out, `[['LrjxT1',5]]`) {
		t.Errorf("expected row `['LrjxT1',5]` (trailing u trimmed), got:\n%s", out)
	}
}

// TestStaticForm — Property with IsSafeName=true and Child set: the child ref
// is wired through the parallel `rels` array by ROW INDEX (not a c('<id>')
// footer), and the child is a row of the same bundle.
func TestStaticForm(t *testing.T) {
	runTypes := []*reflection.RunType{
		{ID: "LrjxT1", Kind: reflection.KindString},
		{
			ID:         "BxzL39",
			Kind:       reflection.KindProperty,
			Name:       "kind",
			IsSafeName: true,
			Child:      reflection.NewRef("LrjxT1"),
		},
	}
	modules := emitModules(t, []string{"BxzL39"}, runTypes)
	bundle := bundleOf(t, modules)
	if !strings.Contains(bundle, `['BxzL39',15,,,'kind',,,,,,,!0]`) {
		t.Errorf("expected Property row `['BxzL39',15,…,!0]`, got:\n%s", bundle)
	}
	if !strings.Contains(bundle, `['LrjxT1',5]`) {
		t.Errorf("expected child row in the same bundle, got:\n%s", bundle)
	}
	// Sorted rows: BxzL39(0), LrjxT1(1). BxzL39.child → row index 1, so the
	// bundle's `rels` slot is [[1]] (LrjxT1 is a leaf, trailing-trimmed).
	if !strings.Contains(bundle, `],[[1]]];`) {
		t.Errorf("expected index-based child relation `rels=[[1]]`, got:\n%s", bundle)
	}
	if strings.Contains(bundle, "function ini(") || strings.Contains(bundle, "useRunType") {
		t.Errorf("a relation-only bundle must not emit an ini / c('<id>') footer, got:\n%s", bundle)
	}
}

// TestReflectionForm — the same Property reached via the reflection-style
// resolution path must produce byte-equal output to the static form.
func TestReflectionForm(t *testing.T) {
	staticRunTypes := []*reflection.RunType{
		{ID: "LrjxT1", Kind: reflection.KindString},
		{ID: "BxzL39", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: reflection.NewRef("LrjxT1")},
	}
	reflectionRunTypes := []*reflection.RunType{
		{ID: "LrjxT1", Kind: reflection.KindString},
		{ID: "BxzL39", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: reflection.NewRef("LrjxT1")},
	}
	if got := emit(t, reflectionRunTypes); got != emit(t, staticRunTypes) {
		t.Errorf("static and reflection forms emit different bytes:\nstatic:\n%s\nreflection:\n%s", emit(t, staticRunTypes), got)
	}
}

// TestPositionZeroIsPreserved — Position is *int; a value of 0 must
// round-trip as `0` (not a hole) because the slot is meaningful at
// position 0.
func TestPositionZeroIsPreserved(t *testing.T) {
	out := emit(t, []*reflection.RunType{{
		ID:       "sCSEqy",
		Kind:     reflection.KindParameter,
		Name:     "name",
		Position: intPtr(0),
	}})
	if !strings.Contains(out, `['sCSEqy',18,,,'name',,,,,,,,0]`) {
		t.Errorf("expected position 0 to render as `0`, got:\n%s", out)
	}
}

// TestFooterLiteralPassesHoleForLiteralArg — bigint literal: the `literal`
// row arg is a hole (the ini body handles the construction).
func TestFooterLiteralPassesUForLiteralArg(t *testing.T) {
	out := emit(t, []*reflection.RunType{{
		ID:      "bigID",
		Kind:    reflection.KindLiteral,
		Literal: "42",
		Flags:   []string{"bigint"},
	}})
	if !strings.Contains(out, `['bigID',13,,,,,`) {
		t.Errorf("expected bigint literal to pass a hole at the literal slot, got:\n%s", out)
	}
	if !strings.Contains(out, `c('bigID').literal = BigInt('42');`) {
		t.Errorf("expected ini BigInt assignment via cache ref, got:\n%s", out)
	}
}

// TestClassBuiltinUnchanged — a class with ClassRef.Builtin emits the
// `c('X').classType = globalThis.<Name>;` ini line.
func TestClassBuiltinUnchanged(t *testing.T) {
	out := emit(t, []*reflection.RunType{{
		ID:       "dateID",
		Kind:     reflection.KindClass,
		TypeName: "Date",
		ClassRef: &reflection.ClassRef{Builtin: "Date"},
	}})
	if !strings.Contains(out, `['dateID',20,,'Date']`) {
		t.Errorf("expected class row with typeName, got:\n%s", out)
	}
	if !strings.Contains(out, `c('dateID').classType = globalThis.Date;`) {
		t.Errorf("expected ini classType assignment via cache ref, got:\n%s", out)
	}
}

// TestCycle — two nodes referencing each other via Child are rows of the same
// bundle; the cycle is wired by ROW INDEX in `rels` (index refs have no TDZ, so
// no back-edge special-casing is needed).
func TestCycle(t *testing.T) {
	a := &reflection.RunType{ID: "A1", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: reflection.NewRef("B1")}
	b := &reflection.RunType{ID: "B1", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: reflection.NewRef("A1")}
	modules := emitModules(t, []string{"A1"}, []*reflection.RunType{a, b})
	bundle := bundleOf(t, modules)
	if !strings.Contains(bundle, "['A1',15,") || !strings.Contains(bundle, "['B1',15,") {
		t.Errorf("both cycle members must be rows of the bundle:\n%s", bundle)
	}
	// Sorted rows: A1(0), B1(1). A1.child → 1, B1.child → 0.
	if !strings.Contains(bundle, `,[[1],[0]]];`) {
		t.Errorf("expected index-based cycle relations `rels=[[1],[0]]`, got:\n%s", bundle)
	}
}

// TestRelationsAreIndexBased — ref relations ride the bundle's parallel `rels`
// array as ROW INDICES, not `c('<id>')` footer lookups. A child shared by
// several parents is referenced by its single row index from each, and a
// relation-only bundle emits no residual ini.
func TestRelationsAreIndexBased(t *testing.T) {
	runTypes := []*reflection.RunType{
		{ID: "shrd1", Kind: reflection.KindString},
		{ID: "p1", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: reflection.NewRef("shrd1")},
		{ID: "p2", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: reflection.NewRef("shrd1")},
	}
	bundle := bundleOf(t, emitModules(t, []string{"p1", "p2"}, runTypes))
	// Sorted rows: p1(0), p2(1), shrd1(2). Both p1 and p2 point child → index 2;
	// shrd1 is a leaf (trailing-trimmed). So `rels` is [[2],[2]].
	if !strings.Contains(bundle, `,[[2],[2]]];`) {
		t.Errorf("expected index-based rels `[[2],[2]]`, got:\n%s", bundle)
	}
	// No repeated id strings, no footer lookups, no ini for a relation-only bundle.
	if strings.Contains(bundle, "useRunType") || strings.Contains(bundle, "c('shrd1')") {
		t.Errorf("relations must not emit c('<id>') footer lookups:\n%s", bundle)
	}
	if strings.Contains(bundle, "function ini") {
		t.Errorf("no expression-specials → no ini fn expected:\n%s", bundle)
	}
}

// TestBundleKeyTracksContent — the bundle's tuple key is a content hash:
// different row sets must produce different keys (the runtime's
// processed-keys guard relies on this across HMR evolutions).
func TestBundleKeyTracksContent(t *testing.T) {
	keyOf := func(modules map[string]string) string {
		t.Helper()
		bundle := bundleOf(t, modules)
		start := strings.Index(bundle, "'rts_")
		if start < 0 {
			t.Fatalf("no bundle key in:\n%s", bundle)
		}
		end := strings.Index(bundle[start+1:], "'")
		return bundle[start+1 : start+1+end]
	}
	one := keyOf(emitModules(t, []string{"a"}, []*reflection.RunType{{ID: "a", Kind: reflection.KindString}}))
	two := keyOf(emitModules(t, []string{"b"}, []*reflection.RunType{{ID: "b", Kind: reflection.KindNumber}}))
	same := keyOf(emitModules(t, []string{"a"}, []*reflection.RunType{{ID: "a", Kind: reflection.KindString}}))
	if one == two {
		t.Errorf("different row sets share bundle key %q", one)
	}
	if one != same {
		t.Errorf("same row set produced different keys: %q vs %q", one, same)
	}
}

// TestDeterministic — same input must produce byte-identical output.
func TestDeterministic(t *testing.T) {
	runTypes := []*reflection.RunType{
		{ID: "a", Kind: reflection.KindString},
		{ID: "b", Kind: reflection.KindNumber},
		{ID: "c", Kind: reflection.KindProperty, Name: "x", Child: reflection.NewRef("a")},
	}
	if first, second := emit(t, runTypes), emit(t, runTypes); first != second {
		t.Errorf("non-deterministic output:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

// TestKnownFieldsCovered is the defensive guardrail against forgetting a
// scalar slot when a new field is added to RunType.
func TestKnownFieldsCovered(t *testing.T) {
	out := emit(t, []*reflection.RunType{{
		ID:           "FULL",
		Kind:         reflection.KindClass,
		SubKind:      reflection.SubKindNonSerializable,
		TypeName:     "TN",
		Name:         "NM",
		Literal:      "L",
		Optional:     true,
		Readonly:     true,
		IsAbstract:   true,
		IsStatic:     true,
		Visibility:   intPtr(2),
		IsSafeName:   true,
		Position:     intPtr(7),
		IsCircular:   true,
		Flags:        []string{"f1"},
		Description:  "D",
		DefaultVal:   "DEF",
		EnumVal:      map[string]any{"k": 1.0},
		Values:       []any{"v"},
		NotSupported: true,
	}})
	// slot 20 (nonEnumerable) is false, a hole; slot 21 is the jsonMaxBytes of a
	// non-serializable class root, which serializes as `null` (4 bytes)
	expected := `['FULL',20,2004,'TN','NM','L',!0,!0,!0,!0,2,!0,7,!0,['f1'],'D','DEF',{'k':1},['v'],!0,,4]`
	if !strings.Contains(out, expected) {
		t.Errorf("expected fully-populated row:\n  %s\ngot:\n%s", expected, out)
	}
}

// TestSubKindRendered — a class node with a non-zero SubKind must place
// the numeric value at the subKind slot.
func TestSubKindRendered(t *testing.T) {
	out := emit(t, []*reflection.RunType{{
		ID:       "mapID",
		Kind:     reflection.KindClass,
		SubKind:  reflection.SubKindMap,
		TypeName: "Map",
		ClassRef: &reflection.ClassRef{Builtin: "Map"},
	}})
	if !strings.Contains(out, `['mapID',20,2002,'Map']`) {
		t.Errorf("expected class row with subKind, got:\n%s", out)
	}
}

// TestJSONMaxBytesSlot — slot 21 carries the compact-JSON maximum of a
// reflection ROOT whose type is fully bounded; a nested row never carries it
// and an unbounded root renders the slot as a hole (trimmed away).
func TestJSONMaxBytesSlot(t *testing.T) {
	boundedString := &reflection.RunType{ID: "s36", Kind: reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 36.0}}}
	member := &reflection.RunType{ID: "m0", Kind: reflection.KindTupleMember, Child: reflection.NewRef("s36")}
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{reflection.NewRef("m0")}}
	plain := &reflection.RunType{ID: "plain", Kind: reflection.KindString}
	nodes := []*reflection.RunType{tuple, member, boundedString, plain}
	modules := emitModules(t, []string{"tup", "plain"}, nodes)
	bundle := modules[constants.RunTypesBundleBasename]
	// root: `[` + (2 + 6*36) + `]` = 220 at slot 21, after 17 holes
	if !strings.Contains(bundle, "['tup',26,,,,,,,,,,,,,,,,,,,,220]") {
		t.Errorf("expected the bounded root row to carry jsonMaxBytes 220, got:\n%s", bundle)
	}
	if !strings.Contains(bundle, "['s36',5]") {
		t.Errorf("expected the nested row without the slot, got:\n%s", bundle)
	}
	if !strings.Contains(bundle, "['plain',5]") {
		t.Errorf("expected the unbounded root row without the slot, got:\n%s", bundle)
	}
	// allModules mode: the per-node module of the root carries the same number
	perNode := CollectEntriesPerNode(protocol.Dump{RunTypes: nodes, Sites: []protocol.Site{{ID: "tup"}, {ID: "plain"}}}, RowOptions{JSONMaxBytes: true})
	if got := perNode["tup"].ArgsText(); !strings.HasSuffix(got, ",220") {
		t.Errorf("per-node root args should end with the jsonMaxBytes slot, got: %s", got)
	}
	if got := perNode["s36"].ArgsText(); got != "'s36',5" {
		t.Errorf("per-node nested args should carry no slot, got: %s", got)
	}
	// the project switch off: no root carries the slot, in either module mode
	bundleOff := bundleOf(t, emitModulesWith(t, []string{"tup", "plain"}, nodes, false))
	if !strings.Contains(bundleOff, "['tup',26]") || strings.Contains(bundleOff, "220") {
		t.Errorf("jsonMaxBytes off: expected the root row without the slot, got:\n%s", bundleOff)
	}
	perNodeOff := CollectEntriesPerNode(protocol.Dump{RunTypes: nodes, Sites: []protocol.Site{{ID: "tup"}, {ID: "plain"}}}, RowOptions{})
	if got := perNodeOff["tup"].ArgsText(); got != "'tup',26" {
		t.Errorf("jsonMaxBytes off: per-node root args should carry no slot, got: %s", got)
	}
}

// TestCollectEntries_FixedTuplesRowSlots — slot 22 holds the encoders' absent marker, so a hand-written client agrees
// with them, and slot 23 marks the tuple; off, both stay holes.
func TestCollectEntries_FixedTuplesRowSlots(t *testing.T) {
	pos0, pos1 := 0, 1
	nodes := []*reflection.RunType{
		{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{reflection.NewRef("first"), reflection.NewRef("second")}},
		{ID: "first", Kind: reflection.KindTupleMember, Position: &pos0, Child: reflection.NewRef("str")},
		{ID: "second", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: reflection.NewRef("num")},
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
	}
	rowOf := func(bundle, id string) string {
		for _, line := range strings.Split(bundle, "\n") {
			if strings.Contains(line, "['"+id+"',") {
				return line
			}
		}
		t.Fatalf("no row %s in:\n%s", id, bundle)
		return ""
	}
	on := bundleOf(t, emitModulesOpts(t, []string{"pair"}, nodes, RowOptions{FixedTuples: true}))
	if row := rowOf(on, "second"); !strings.HasSuffix(strings.TrimRight(row, ","), ",null]") {
		t.Errorf("the optional `number` member must carry the `null` marker in slot 22: %s", row)
	}
	if row := rowOf(on, "pair"); !strings.HasSuffix(strings.TrimRight(row, ","), ",1]") || strings.Count(row, ",") < 23 {
		t.Errorf("the tuple must carry fixedWire in slot 23: %s", row)
	}
	if row := rowOf(on, "first"); strings.Count(row, ",") > 20 {
		t.Errorf("a required member must not carry slot 22: %s", row)
	}
	off := bundleOf(t, emitModulesOpts(t, []string{"pair"}, nodes, RowOptions{}))
	for _, id := range []string{"pair", "first", "second"} {
		if row := rowOf(off, id); strings.Count(row, ",") > 21 {
			t.Errorf("off: row %s must carry neither slot 22 nor 23: %s", id, row)
		}
	}
}

// TestRowBytes_FollowsTupleWireMode: sharing is planned on the rows the build writes, so fixedTuples slots 22-23 count.
func TestRowBytes_FollowsTupleWireMode(t *testing.T) {
	pos0, pos1 := 0, 1
	nodes := indexNodes([]*reflection.RunType{
		{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{reflection.NewRef("first"), reflection.NewRef("second")}},
		{ID: "first", Kind: reflection.KindTupleMember, Position: &pos0, Child: reflection.NewRef("str")},
		{ID: "second", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: reflection.NewRef("num")},
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
	})
	rows := []string{"pair", "first", "second", "str", "num"}
	off, on := rowBytes(rows, nodes, false), rowBytes(rows, nodes, true)
	if on <= off {
		t.Errorf("fixedTuples rows carry slots 22 and 23, so must be bigger: on %d, off %d", on, off)
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}

// TestInlineNode_ShipsNoInternalField — an enum's index type is written in place, in both layouts, with the fields
// `RunType` declares.
func TestInlineNode_ShipsNoInternalField(t *testing.T) {
	indexType := &reflection.RunType{ID: "_enumIdx_number", Kind: reflection.KindNumber}
	reflection.PopulateFamily(indexType, func(ref *reflection.RunType) *reflection.RunType { return ref })
	const want = "{'id':'_enumIdx_number','kind':6}"
	if got := derefExpr(indexType); got != want {
		t.Errorf("per-node module: got %s, want %s", got, want)
	}
	if got := relRef(indexType, nil); got != want {
		t.Errorf("bundle: got %s, want %s", got, want)
	}
	if indexType.Family != reflection.FamilyAtomic {
		t.Errorf("rendering changed the node: family %q", indexType.Family)
	}
}

// TestQuoteJS_CharactersJavaScriptReads — Go's `\a` and `\U000e0067` are plain letters to JavaScript, `\xed\xa0\x80` three characters.
func TestQuoteJS_CharactersJavaScriptReads(t *testing.T) {
	for _, row := range []struct{ value, want string }{
		{"\a", `'\u0007'`},
		{"\U000E0067", "'\U000E0067'"},
		{"\U0010FFFF", "'\U0010FFFF'"},
		{"\xed\xa0\x80", `'\ud800'`},
		{"it's\xed\xbf\xbf\n", `'it\'s\udfff\n'`},
		{"it's\a\\a\\U\n\U000E0067!", `'it\'s\u0007\\a\\U\n` + "\U000E0067" + `!'`},
	} {
		if got := quoteJS(row.value); got != row.want {
			t.Errorf("quoteJS(%q) = %s, want %s", row.value, got, row.want)
		}
	}
}

// TestQuoteJS_OtherTextsKeepTheirBytes — every other character keeps strconv.Quote's form, alone and between others.
func TestQuoteJS_OtherTextsKeepTheirBytes(t *testing.T) {
	goForm := func(value string) string {
		quoted := strconv.Quote(value)
		inner := strings.ReplaceAll(quoted[1:len(quoted)-1], `\"`, `"`)
		return "'" + strings.ReplaceAll(inner, `'`, `\'`) + "'"
	}
	respelled := 0
	for char := rune(0); char <= utf8.MaxRune; char++ {
		if !utf8.ValidRune(char) {
			continue
		}
		changed := char == '\a' || char > 0xffff && !strconv.IsPrint(char)
		if changed {
			respelled++
		}
		for _, value := range []string{string(char), `x"\` + string(char) + `'é`} {
			if got := quoteJS(value); (got == goForm(value)) == changed {
				t.Fatalf("quoteJS(%q) = %s, strconv form %s", value, got, goForm(value))
			}
		}
	}
	if respelled == 0 {
		t.Error("no character was respelled")
	}
	for _, value := range []string{"", "\xff", "\uFFFD", "\xed\x9f\xbf"} {
		if got := quoteJS(value); got != goForm(value) {
			t.Errorf("quoteJS(%q) = %s, want %s", value, got, goForm(value))
		}
	}
}

// TestWriteJSLiteral_Numbers — an infinite number is a literal JavaScript reads as one, and every other keeps its JSON form.
func TestWriteJSLiteral_Numbers(t *testing.T) {
	for _, row := range []struct {
		value any
		want  string
	}{
		{math.Inf(1), "1e999"},
		{math.Inf(-1), "-1e999"},
		{[]any{math.Inf(1), int64(2)}, "[1e999,2]"},
		{map[string]any{"Up": math.Inf(1)}, "{'Up':1e999}"},
		{1.5, "1.5"},
		{float64(1000000), "1000000"},
		{1e21, "1e+21"},
		{1e-7, "1e-7"},
		{math.Copysign(0, -1), "-0"},
	} {
		if got := mustJSLiteral(row.value); got != row.want {
			t.Errorf("mustJSLiteral(%v) = %s, want %s", row.value, got, row.want)
		}
	}
}
