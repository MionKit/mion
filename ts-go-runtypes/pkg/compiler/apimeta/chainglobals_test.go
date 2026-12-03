package apimeta

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

func listOf(keys ...string) GlobalList {
	list := GlobalList{}
	for _, key := range keys {
		list = append(list, GlobalMember{Key: key})
	}
	return list
}

func keysOf(list GlobalList) string {
	keys := make([]string, 0, len(list))
	for _, member := range list {
		keys = append(keys, member.Key)
	}
	return strings.Join(keys, ",")
}

// Mirrors `router.ts`: a start call spreads new before existing unless its flag is false, an end call the reverse.
func TestReplay_FollowsTheRouterSpreads(t *testing.T) {
	call := func(start, flag bool, keys ...string) *GlobalCall {
		return &GlobalCall{Start: start, Flag: flag, Members: listOf(keys...)}
	}
	for _, tc := range []struct {
		name       string
		calls      []*GlobalCall
		start, end string
	}{
		{"none", nil, "d", "s"},
		{"start default", []*GlobalCall{call(true, true, "a"), call(true, true, "b")}, "b,a,d", "s"},
		{"start false", []*GlobalCall{call(true, false, "a"), call(true, false, "b")}, "d,a,b", "s"},
		{"end default", []*GlobalCall{call(false, true, "a"), call(false, true, "b")}, "d", "s,a,b"},
		{"end false", []*GlobalCall{call(false, false, "a"), call(false, false, "b")}, "d", "b,a,s"},
		// `{...{a}, ...{a, b}}`: a repeated key keeps its first place
		{"repeated key", []*GlobalCall{call(true, false, "a", "b"), call(true, true, "b", "d")}, "b,d,a", "s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end := Replay(listOf("d"), listOf("s"), tc.calls)
			if keysOf(start) != tc.start || keysOf(end) != tc.end {
				t.Errorf("start %s end %s, want %s / %s", keysOf(start), keysOf(end), tc.start, tc.end)
			}
		})
	}
}

func TestReplay_RepeatedKeyTakesTheLaterSpreadsValue(t *testing.T) {
	first, second := &ChainMember{}, &ChainMember{}
	start, _ := Replay(GlobalList{{Key: "a", Member: first}}, nil, []*GlobalCall{{Start: true, Flag: true, Members: GlobalList{{Key: "a", Member: second}}}})
	// `{...new, ...existing}`: the existing value wins
	if len(start) != 1 || start[0].Member != first {
		t.Errorf("start %+v", start)
	}
}

func sourceFiles(overlay overlayProgram) map[string]*ast.SourceFile {
	files := map[string]*ast.SourceFile{}
	for _, sourceFile := range overlay.prog.TS.GetSourceFiles() {
		if !sourceFile.IsDeclarationFile {
			files[path.Base(sourceFile.FileName())] = sourceFile
		}
	}
	return files
}

func TestModuleOrder_IsEsEvaluationOrderOfTheImportsTheJsKeeps(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{
		"a.ts": `import './b';
import './c';
export {d} from './d';
import type {T} from './t';
import {unused} from './unused';
import {} from './empty';
import {used} from './used';
export {type U} from './u';
export const a = used;
`,
		"b.ts":      "import './c';\nexport const b = 1;\n",
		"c.ts":      "export const c = 1;\n",
		"d.ts":      "export const d = 1;\n",
		"t.ts":      "export type T = 1;\n",
		"u.ts":      "export type U = 1;\n",
		"unused.ts": "export const unused = 1;\n",
		"empty.ts":  "export const empty = 1;\n",
		"used.ts":   "export const used = 1;\n",
	})
	files := sourceFiles(overlay)
	order := func(verbatim bool) string {
		var names []string
		for _, sourceFile := range ModuleOrder(overlay.typeChecker, files["a.ts"], verbatim) {
			names = append(names, strings.TrimSuffix(path.Base(sourceFile.FileName()), ".ts"))
		}
		return strings.Join(names, ",")
	}
	// an import whose bindings are unused, or empty, is dropped from the emitted JS: its module never runs
	if got := order(false); got != "c,b,d,used,a" {
		t.Errorf("order %s", got)
	}
	if got := order(true); got != "c,b,d,unused,empty,used,u,a" {
		t.Errorf("verbatimModuleSyntax keeps every import as written: %s", got)
	}
}

// globalCalls finds each `addStartMiddlewares(...)` call of the given files, named by its single key.
func globalCalls(files map[string]*ast.SourceFile) []*GlobalCall {
	var calls []*GlobalCall
	for _, sourceFile := range files {
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindCallExpression {
				call := node.AsCallExpression()
				if call.Expression.Kind == ast.KindIdentifier && call.Expression.Text() == AddStartMiddlewaresName {
					key := call.Arguments.Nodes[0].AsObjectLiteralExpression().Properties.Nodes[0].Name().Text()
					calls = append(calls, &GlobalCall{Call: node, SourceFile: sourceFile, Callee: AddStartMiddlewaresName, Start: true, Flag: true, Members: listOf(key)})
				}
			}
			return node.ForEachChild(visit)
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	return calls
}

func initCallOf(sourceFile *ast.SourceFile) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindCallExpression && node.AsCallExpression().Expression.Kind == ast.KindIdentifier && node.AsCallExpression().Expression.Text() == "initRoutes" {
			found = node
			return true
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	return found
}

func TestPlaceGlobals_ProvesOnlyCallsThatRunBeforeInitRoutes(t *testing.T) {
	const prelude = "declare function addStartMiddlewares(list: object): void;\ndeclare function initRoutes(routes: object): void;\ndeclare const flag: boolean;\n"
	overlay := setupOverlay(t, map[string]string{
		"imported.ts": prelude + "export {};\naddStartMiddlewares({imported: 1});\n",
		"stray.ts":    prelude + "export {};\naddStartMiddlewares({stray: 1});\n",
		"a.ts": prelude + `import './imported';
addStartMiddlewares({top: 1});
function setup() {
  addStartMiddlewares({inBlock: 1});
  if (flag) addStartMiddlewares({inBranch: 1});
  initRoutes({});
  addStartMiddlewares({afterInBlock: 1});
}
setup();
addStartMiddlewares({afterTop: 1});
`,
	})
	files := sourceFiles(overlay)
	calls := globalCalls(files)
	routerFile := files["a.ts"]
	order := ModuleOrder(overlay.typeChecker, routerFile, false)
	placed := PlaceGlobals(initCallOf(routerFile), routerFile, order, calls, [][]*ast.SourceFile{order}, nil)
	var proven []string
	for _, global := range placed.Calls {
		proven = append(proven, global.Members[0].Key)
	}
	if got := strings.Join(proven, ","); got != "imported,top,inBlock" {
		t.Errorf("proven %s", got)
	}
	reasons := map[string]string{}
	for _, global := range placed.Unproven {
		reasons[global.Members[0].Key] = global.Problem
	}
	want := map[string]string{
		"inBranch":     "it sits inside a function, a branch, a loop or a `try`",
		"afterInBlock": "it sits inside a function, a branch, a loop or a `try`",
		"afterTop":     "it runs after `initRoutes`",
		"stray":        "it sits in a module no `initRoutes` module imports",
	}
	for key, problem := range want {
		if reasons[key] != problem {
			t.Errorf("%s: %q, want %q", key, reasons[key], problem)
		}
	}
	if len(reasons) != len(want) {
		t.Errorf("unproven %v", reasons)
	}
}

func TestPlaceGlobals_AnOutsideImportOfACallModuleLeavesTheOrderUnproven(t *testing.T) {
	const prelude = "declare function addStartMiddlewares(list: object): void;\ndeclare function initRoutes(routes: object): void;\n"
	cases := []struct {
		name     string
		files    map[string]string
		unproven string
	}{
		{"main imports a call module first", map[string]string{
			"g1.ts":   prelude + "export {};\naddStartMiddlewares({g1: 1});\n",
			"g2.ts":   prelude + "export {};\naddStartMiddlewares({g2: 1});\n",
			"a.ts":    prelude + "import './g1';\nimport './g2';\ninitRoutes({});\n",
			"main.ts": "import './g2';\nimport './a';\n",
		}, "g1,g2"},
		{"main reaches a call module through a module without calls", map[string]string{
			"g1.ts":   prelude + "export {};\naddStartMiddlewares({g1: 1});\n",
			"g2.ts":   prelude + "export {};\naddStartMiddlewares({g2: 1});\n",
			"via.ts":  "import './g2';\nexport {};\n",
			"a.ts":    prelude + "import './g1';\nimport './via';\ninitRoutes({});\n",
			"main.ts": "import './via';\nimport './a';\n",
		}, "g1,g2"},
		{"main imports only the router module", map[string]string{
			"g1.ts":   prelude + "export {};\naddStartMiddlewares({g1: 1});\n",
			"g2.ts":   prelude + "export {};\naddStartMiddlewares({g2: 1});\n",
			"a.ts":    prelude + "import './g1';\nimport './g2';\ninitRoutes({});\n",
			"main.ts": "import './a';\n",
		}, ""},
		{"one call module keeps its place", map[string]string{
			"g1.ts":   prelude + "export {};\naddStartMiddlewares({g1: 1});\n",
			"a.ts":    prelude + "import './g1';\naddStartMiddlewares({own: 1});\ninitRoutes({});\n",
			"main.ts": "import './g1';\nimport './a';\n",
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			overlay := setupOverlay(t, tc.files)
			files := sourceFiles(overlay)
			routerFile := files["a.ts"]
			order := ModuleOrder(overlay.typeChecker, routerFile, false)
			var all []*ast.SourceFile
			for _, sourceFile := range files {
				all = append(all, sourceFile)
			}
			imports := ProgramImports(overlay.typeChecker, all, false)
			placed := PlaceGlobals(initCallOf(routerFile), routerFile, order, globalCalls(files), [][]*ast.SourceFile{order}, imports)
			var unproven []string
			for _, global := range placed.Unproven {
				unproven = append(unproven, global.Members[0].Key)
				if !strings.Contains(global.Problem, "also imports") {
					t.Errorf("%s: %q", global.Members[0].Key, global.Problem)
				}
			}
			slices.Sort(unproven)
			if got := strings.Join(unproven, ","); got != tc.unproven {
				t.Errorf("unproven %q, want %q", got, tc.unproven)
			}
		})
	}
}

// moduleStatementSample writes one top-level statement of each kind; each import arm reaches its own module.
const moduleStatementSample = `import './m1';
export * from './m2';
import required = require('./m3');
import unusedRequire = require('./m4');
required;
{}
;
var v = 1;
if (v) {}
do {} while (false);
while (false) {}
for (;;) {}
for (const k in {}) {}
for (const k of []) {}
continue;
break;
return;
with (v) {}
switch (v) {}
label: v;
throw v;
try {} catch {}
debugger;
function f() {}
class C {}
interface I {}
type T = 1;
enum E {}
namespace N {}
export as namespace Global;
export default v;
`

func TestKeptImports_EveryTopLevelStatementKindHasARow(t *testing.T) {
	kinds := []ast.Kind{ast.KindBlock, ast.KindEmptyStatement, ast.KindFunctionDeclaration, ast.KindClassDeclaration,
		ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindEnumDeclaration, ast.KindModuleDeclaration,
		ast.KindNamespaceExportDeclaration, ast.KindImportEqualsDeclaration, ast.KindImportDeclaration,
		ast.KindExportAssignment, ast.KindExportDeclaration, ast.KindMissingDeclaration}
	for kind := ast.KindFirstStatement; kind <= ast.KindLastStatement; kind++ {
		kinds = append(kinds, kind)
	}
	for _, kind := range kinds {
		if _, ok := moduleStatementKinds[kind]; !ok {
			t.Errorf("statement kind %v has no row in moduleStatementKinds", kind)
		}
	}
	overlay := setupOverlay(t, map[string]string{"a.ts": moduleStatementSample, "m1.ts": "export {};\n", "m2.ts": "export const m2 = 1;\n", "m3.ts": "export const m3 = 1;\n", "m4.ts": "export const m4 = 1;\n"})
	files := sourceFiles(overlay)
	seen := map[ast.Kind]bool{}
	for _, statement := range files["a.ts"].Statements.Nodes {
		row, ok := moduleStatementKinds[statement.Kind]
		if !ok {
			t.Errorf("statement kind %v has no row", statement.Kind)
			continue
		}
		seen[statement.Kind] = true
		if strings.HasPrefix(row, "arm:") != (statement.Kind == ast.KindImportDeclaration || statement.Kind == ast.KindExportDeclaration || statement.Kind == ast.KindImportEqualsDeclaration) {
			t.Errorf("%v: row %q", statement.Kind, row)
		}
	}
	for kind := range moduleStatementKinds {
		// a missing declaration is a parse error the sample does not write
		if !seen[kind] && kind != ast.KindMissingDeclaration {
			t.Errorf("statement kind %v has a row but moduleStatementSample never writes one", kind)
		}
	}
	var reached []string
	for _, kept := range keptImports(overlay.typeChecker, files["a.ts"], false) {
		reached = append(reached, path.Base(kept.module.FileName()))
	}
	if got := strings.Join(reached, ","); got != "m1.ts,m2.ts,m3.ts" {
		t.Errorf("the three arms reach %s (an unused import-require is dropped)", got)
	}
}
