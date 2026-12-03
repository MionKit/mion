package apimeta

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

// takeArgument parses files and returns the argument of the last `take(<expression>)` call of a.ts.
func takeArgument(t *testing.T, files map[string]string) (overlayProgram, *ast.Node) {
	t.Helper()
	overlay := setupOverlay(t, files)
	for _, sourceFile := range overlay.prog.TS.GetSourceFiles() {
		if !strings.HasSuffix(sourceFile.FileName(), "/a.ts") {
			continue
		}
		var argument *ast.Node
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindCallExpression && node.Expression().Kind == ast.KindIdentifier && node.Expression().Text() == "take" {
				argument = node.AsCallExpression().Arguments.Nodes[0]
			}
			return node.ForEachChild(visit)
		}
		sourceFile.AsNode().ForEachChild(visit)
		return overlay, argument
	}
	t.Fatalf("no a.ts")
	return overlay, nil
}

const orderPrelude = `declare function take(value: unknown): void;
declare function make(): object;
declare function tag(strings: TemplateStringsArray): object;
declare const flag: boolean;
declare const promise: Promise<object>;
const x = {a: 1, b: 2};
const holder = {x};
let count = 0;
`

func readOrderOf(t *testing.T, expression string) ([]string, string) {
	t.Helper()
	overlay, argument := takeArgument(t, map[string]string{"a.ts": orderPrelude + "take(" + expression + ");\n"})
	level, problem := ReadOrder(overlay.typeChecker, argument)
	if problem != "" {
		return nil, problem
	}
	return level.Keys, ""
}

// One written expression per kind orderExpressionKinds names: an arm reads the keys, a refused kind gives its reason.
var orderKindCases = map[ast.Kind]string{
	ast.KindObjectLiteralExpression:       "{a: 1, b: 2}",
	ast.KindIdentifier:                    "x",
	ast.KindShorthandPropertyAssignment:   "{x}",
	ast.KindParenthesizedExpression:       "(x)",
	ast.KindAsExpression:                  "x as object",
	ast.KindSatisfiesExpression:           "x satisfies object",
	ast.KindNonNullExpression:             "x!",
	ast.KindTypeAssertionExpression:       "<object>x",
	ast.KindCallExpression:                "make()",
	ast.KindConditionalExpression:         "flag ? x : x",
	ast.KindPropertyAccessExpression:      "holder.x",
	ast.KindElementAccessExpression:       "holder['x']",
	ast.KindBinaryExpression:              "x || x",
	ast.KindAwaitExpression:               "await promise",
	ast.KindNewExpression:                 "new Object()",
	ast.KindArrayLiteralExpression:        "[]",
	ast.KindFunctionExpression:            "function () {}",
	ast.KindArrowFunction:                 "() => x",
	ast.KindTaggedTemplateExpression:      "tag`x`",
	ast.KindNoSubstitutionTemplateLiteral: "`x`",
	ast.KindTemplateExpression:            "`a${count}`",
	ast.KindClassExpression:               "class {}",
	ast.KindNumericLiteral:                "1",
	ast.KindBigIntLiteral:                 "1n",
	ast.KindStringLiteral:                 "'x'",
	ast.KindRegularExpressionLiteral:      "/x/",
	ast.KindTrueKeyword:                   "true",
	ast.KindFalseKeyword:                  "false",
	ast.KindNullKeyword:                   "null",
	ast.KindThisKeyword:                   "this",
	ast.KindDeleteExpression:              "delete holder.x",
	ast.KindTypeOfExpression:              "typeof x",
	ast.KindVoidExpression:                "void x",
	ast.KindPrefixUnaryExpression:         "!x",
	ast.KindPostfixUnaryExpression:        "count++",
	ast.KindYieldExpression:               "x);\nfunction* g() { take(yield x",
	ast.KindSpreadElement:                 "...[x]",
	ast.KindExpressionWithTypeArguments:   "make<object>",
	ast.KindMetaProperty:                  "import.meta",
}

// orderUnwritableKinds are expression kinds no argument can be: each says why it has no row.
var orderUnwritableKinds = map[ast.Kind]string{
	ast.KindOmittedExpression:   "only a hole in an array literal or binding",
	ast.KindSyntheticExpression: "made by the checker, never parsed",
}

// orderExpressionKindRange is every expression kind the parser makes outside JSX (a .ts file holds none).
func orderExpressionKindRange() []ast.Kind {
	kinds := []ast.Kind{ast.KindIdentifier, ast.KindShorthandPropertyAssignment, ast.KindThisKeyword, ast.KindNullKeyword, ast.KindTrueKeyword, ast.KindFalseKeyword}
	for kind := ast.KindFirstLiteralToken; kind <= ast.KindLastLiteralToken; kind++ {
		if kind != ast.KindJsxText && kind != ast.KindJsxTextAllWhiteSpaces {
			kinds = append(kinds, kind)
		}
	}
	for kind := ast.KindArrayLiteralExpression; kind <= ast.KindSatisfiesExpression; kind++ {
		kinds = append(kinds, kind)
	}
	return kinds
}

func TestReadOrder_EveryExpressionKindHasARow(t *testing.T) {
	for _, kind := range orderExpressionKindRange() {
		_, row := orderExpressionKinds[kind]
		_, unwritable := orderUnwritableKinds[kind]
		if row == unwritable {
			t.Errorf("%s needs exactly one of a row in orderExpressionKinds or an entry in orderUnwritableKinds", kind)
		}
	}
	for kind := range orderExpressionKinds {
		if _, ok := orderKindCases[kind]; !ok {
			t.Errorf("%s has a row but no case", kind)
		}
	}
	for kind, expression := range orderKindCases {
		row, ok := orderExpressionKinds[kind]
		if !ok {
			t.Errorf("%s has a case but no row", kind)
			continue
		}
		overlay, argument := takeArgument(t, map[string]string{"a.ts": orderPrelude + "take(" + expression + ");\n"})
		if kind == ast.KindShorthandPropertyAssignment {
			// a shorthand is reached as a level's value: `{x}` holds `x`'s object at key `x`
			level, problem := ReadOrder(overlay.typeChecker, argument)
			if problem != "" {
				t.Fatalf("shorthand outer: %s", problem)
			}
			argument = level.Values["x"]
		}
		if argument.Kind != kind {
			t.Errorf("%q parses as %s, not %s", expression, argument.Kind, kind)
			continue
		}
		level, problem := ReadOrder(overlay.typeChecker, argument)
		if strings.HasPrefix(row, "arm:") {
			if problem != "" || strings.Join(level.Keys, ",") != "a,b" {
				t.Errorf("%s (%q): keys %v, problem %q", kind, expression, level, problem)
			}
			continue
		}
		if want := strings.TrimPrefix(row, "refused: "); problem != want {
			t.Errorf("%s (%q): problem %q, want %q", kind, expression, problem, want)
		}
	}
}

func TestReadOrder_SpreadsKeepJsOrderAcrossModules(t *testing.T) {
	overlay, argument := takeArgument(t, map[string]string{
		"shared.ts": "export const a = {m1: 1};\n",
		"a.ts": `import {a} from './shared';
declare function take(value: unknown): void;
const b = {m2: 2};
take({...b, ...a, r: 3});
`,
	})
	level, problem := ReadOrder(overlay.typeChecker, argument)
	if problem != "" {
		t.Fatal(problem)
	}
	if got := strings.Join(level.Keys, ","); got != "m2,m1,r" {
		t.Errorf("keys %s, want m2,m1,r", got)
	}
}

func TestReadOrder_RepeatedKeyKeepsItsPlaceAndTakesTheLastValue(t *testing.T) {
	overlay, argument := takeArgument(t, map[string]string{"a.ts": orderPrelude + "take({a: 1, b: 2, ...{a: 3}});\n"})
	level, problem := ReadOrder(overlay.typeChecker, argument)
	if problem != "" {
		t.Fatal(problem)
	}
	if got := strings.Join(level.Keys, ","); got != "a,b" {
		t.Errorf("keys %s", got)
	}
	if value := level.Values["a"]; value == nil || value.Text() != "3" {
		t.Errorf("a should hold the spread's value")
	}
}

func TestReadOrder_KeysAsJsWritesThem(t *testing.T) {
	keys, problem := readOrderOf(t, "{'s': 1, 1.50: 2, [`t`]: 3, ['u' as const]: 4, [7]: 5}")
	if problem != "" {
		t.Fatal(problem)
	}
	if got := strings.Join(keys, ","); got != "s,1.5,t,u,7" {
		t.Errorf("keys %s", got)
	}
}

func TestReadOrder_RefusesWhatSourceCannotProve(t *testing.T) {
	for _, tc := range []struct{ name, prelude, expression, problem string }{
		{"computed key", "declare const key: string;\n", "{[key]: 1}", "a computed key that is not a literal"},
		{"method", "", "{m() {}}", "a method or accessor in the object"},
		{"let", "let l = {a: 1};\n", "l", "`l` is not a const with an initializer"},
		{"parameter-free declare", "declare const d: {a: 1};\n", "d", "`d` is not a const with an initializer"},
		{"self spread", "// @ts-ignore\nconst loop = {...loop};\n", "loop", "`loop` spreads itself"},
		{"spread of a call", "", "{...make()}", "a call result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			overlay, argument := takeArgument(t, map[string]string{"a.ts": orderPrelude + tc.prelude + "take(" + tc.expression + ");\n"})
			if _, problem := ReadOrder(overlay.typeChecker, argument); problem != tc.problem {
				t.Errorf("problem %q, want %q", problem, tc.problem)
			}
		})
	}
}

func TestIsFreshObject_FollowsConstsToALiteral(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{
		"def.ts": "declare function mark<T>(def: T): T;\nexport const marked = mark({a: 1});\nexport const copy = {...marked};\n",
		"a.ts": `import {marked, copy} from './def';
const local = {...marked};
const viaLocal = local;
let changing = {...marked};
const fromCall = marked;
export const values = {
  literal: {...marked},
  wrapped: ({...marked} as typeof marked),
  local,
  viaLocal,
  imported: copy,
  changing,
  fromCall,
  marked,
};
`,
	})
	files := sourceFiles(overlay)
	var literal *ast.Node
	for _, statement := range files["a.ts"].Statements.Nodes {
		if statement.Kind == ast.KindVariableStatement {
			declaration := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0]
			if declaration.Name().Text() == "values" {
				literal = declaration.Initializer()
			}
		}
	}
	want := map[string]bool{"literal": true, "wrapped": true, "local": true, "viaLocal": true, "imported": true, "changing": false, "fromCall": false, "marked": false}
	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		name := property.Name().Text()
		value := property
		if property.Kind == ast.KindPropertyAssignment {
			value = property.AsPropertyAssignment().Initializer
		}
		if got := IsFreshObject(overlay.typeChecker, value); got != want[name] {
			t.Errorf("%s: fresh %v, want %v", name, got, want[name])
		}
	}
}
