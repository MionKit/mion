package apimeta

import (
	"path"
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

func TestModuleOrder_IsEsEvaluationOrder(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{
		"a.ts":    "import './b';\nimport './c';\nexport {d} from './d';\nimport type {T} from './t';\nexport const a = 1;\n",
		"b.ts":    "import './c';\nexport const b = 1;\n",
		"c.ts":    "export const c = 1;\n",
		"d.ts":    "export const d = 1;\n",
		"t.ts":    "export type T = 1;\n",
		"late.ts": "export const late = 1;\n",
	})
	files := sourceFiles(overlay)
	var names []string
	for _, sourceFile := range ModuleOrder(overlay.typeChecker, files["a.ts"]) {
		names = append(names, path.Base(sourceFile.FileName()))
	}
	if got := strings.Join(names, ","); got != "c.ts,b.ts,d.ts,a.ts" {
		t.Errorf("order %s", got)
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
	closures := [][]*ast.SourceFile{ModuleOrder(overlay.typeChecker, routerFile)}
	placed := PlaceGlobals(overlay.typeChecker, initCallOf(routerFile), routerFile, calls, closures)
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
