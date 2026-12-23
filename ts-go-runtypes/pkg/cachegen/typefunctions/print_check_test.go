package typefunctions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// checkPrints: the JS print is plain JavaScript, and the TS one is the same program plus types.
// It gives the TS print's syntax tree, nil when the prints are no program to walk or hold no type.
func checkPrints(root *codenode.Node, typed bool, fail func(*codenode.Node, string)) *ast.SourceFile {
	js, _ := codenode.PrintAs(root, codenode.JS)
	ts, names := codenode.PrintAs(root, codenode.TS)
	tsFile := parsePrint(ts, core.ScriptKindTS)
	if typed && len(tsFile.Diagnostics()) > 0 {
		fail(root, "the typed print does not parse: "+preview(ts))
		return nil
	}
	jsFile := parsePrint(js, core.ScriptKindJS)
	if len(jsFile.Diagnostics()) > 0 || len(jsFile.JSDiagnostics()) > 0 {
		fail(root, "the JS print is not plain JavaScript: "+preview(js))
		return nil
	}
	if !typed {
		if ts != js {
			fail(root, "the untyped tree prints a type: "+firstDifference(ts, js))
		}
		return nil
	}
	if at := programDifference(tsFile, tsFile.AsNode(), jsFile, jsFile.AsNode()); at != "" {
		fail(root, "the two prints are different programs: "+at)
	}
	if spelled := typeNamesIn(tsFile.AsNode()); !slices.Equal(names, spelled) {
		fail(root, fmt.Sprintf("the TS print gives the type names %v, but spells %v", names, spelled))
	}
	return tsFile
}

func parsePrint(text string, kind core.ScriptKind) *ast.SourceFile {
	path := "/generated.ts"
	if kind == core.ScriptKindJS {
		path = "/generated.js"
	}
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, text, kind)
}

func firstDifference(got, want string) string {
	at := 0
	for at < len(got) && at < len(want) && got[at] == want[at] {
		at++
	}
	return fmt.Sprintf("%q, want %q", preview(got[at:]), preview(want[at:]))
}

// programDifference walks both syntax trees at once, skipping what only TypeScript has; "" when nothing else differs.
func programDifference(tsFile *ast.SourceFile, ts *ast.Node, jsFile *ast.SourceFile, js *ast.Node) string {
	ts, js = withoutCasts(ts), withoutCasts(js)
	tsText, jsText := scanner.GetSourceTextOfNodeFromSourceFile(tsFile, ts, false), scanner.GetSourceTextOfNodeFromSourceFile(jsFile, js, false)
	difference := fmt.Sprintf("%q, want %q", preview(tsText), preview(jsText))
	if ts.Kind != js.Kind || operatorOf(ts) != operatorOf(js) {
		return difference
	}
	tsChildren, jsChildren := programChildren(ts), programChildren(js)
	if len(tsChildren) != len(jsChildren) {
		return difference
	}
	if len(jsChildren) == 0 && tsText != jsText && (ts.Kind != ast.KindIdentifier || tsText != "_"+jsText) {
		return difference
	}
	for i := range jsChildren {
		if at := programDifference(tsFile, tsChildren[i], jsFile, jsChildren[i]); at != "" {
			return at
		}
	}
	return ""
}

func withoutCasts(node *ast.Node) *ast.Node {
	for node.Kind == ast.KindParenthesizedExpression || node.Kind == ast.KindAsExpression || node.Kind == ast.KindNonNullExpression {
		node = node.Expression()
	}
	return node
}

// operatorOf is the part of a node that is neither its kind nor a child.
func operatorOf(node *ast.Node) ast.Kind {
	switch {
	case node.Kind == ast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator
	case node.Kind == ast.KindPostfixUnaryExpression:
		return node.AsPostfixUnaryExpression().Operator
	case node.Kind == ast.KindVariableDeclarationList && node.Flags&ast.NodeFlagsConst != 0:
		return ast.KindConstKeyword
	}
	return ast.KindUnknown
}

func programChildren(node *ast.Node) []*ast.Node {
	var children []*ast.Node
	node.ForEachChild(func(child *ast.Node) bool {
		isOptionalMark := node.Kind == ast.KindParameter && child.Kind == ast.KindQuestionToken
		if !ast.IsTypeNode(child) && !isOptionalMark {
			children = append(children, child)
		}
		return false
	})
	return children
}

// typeNamesIn lists each type name the program spells, once, in its order; a member or a key only looks like one.
func typeNamesIn(program *ast.Node) []codenode.TypeName {
	var names codenode.NameList
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Parent.Name() != node {
			if name, ok := typeNameOf(node.Text()); ok {
				names.Add(name)
			}
		}
		return node.ForEachChild(visit)
	}
	program.ForEachChild(visit)
	return names.All()
}

func TestProgramDifference_SkipsOnlyTypes(t *testing.T) {
	for _, row := range []struct{ ts, js, want string }{
		{"function f(_v?: any, w: T_a = 1): v is T_a {return (w as T_a).b!}", "function f(v, w = 1) {return w.b}", ""},
		{"const x: T_a = new Map<T_a, T_b>() as unknown as T_a", "const x = new Map()", ""},
		{"((a) as T_a) * (b + c)", "a * (b + c)", ""},
		{"(a as T_a) * b + c", "a * (b + c)", `"(a as T_a) * b", want "a"`},
		{"const x: any = 1", "let x = 1", "const x"},
		{"-a", "+a", `"-a", want "+a"`},
		{"a++", "a--", `"a++", want "a--"`},
		{"f(a as any, b)", "f(a)", `"f(a as any, b)", want "f(a)"`},
		{"f(a as any)", "f(b)", `"a", want "b"`},
		{"f('_a')", "f('a')", `"'_a'", want "'a'"`},
		{"a === b", "a == b", `"===", want "=="`},
	} {
		tsFile, jsFile := parsePrint(row.ts, core.ScriptKindTS), parsePrint(row.js, core.ScriptKindJS)
		if got := programDifference(tsFile, tsFile.AsNode(), jsFile, jsFile.AsNode()); !strings.Contains(got, row.want) || (got == "") != (row.want == "") {
			t.Errorf("%s: difference %s, want %s", row.ts, got, row.want)
		}
	}
}

func TestCheckPrints_FailsOnATypeTheTreeDoesNotHold(t *testing.T) {
	v := codenode.Argument("v")
	for _, row := range []struct {
		root  *codenode.Node
		typed bool
		want  string
	}{
		{codenode.Code("let x: any = ", v), true, "not plain JavaScript"},
		{codenode.Code("f(", v, " as any)"), true, "not plain JavaScript"},
		{codenode.Code("f(", v, "!)"), true, "not plain JavaScript"},
		{codenode.Code("let x: any = ", v), false, "not plain JavaScript"},
		{codenode.Code("let x", codenode.Annotation(typeAny, false), " = ", v), false, "the untyped tree prints a type"},
		{codenode.Code("let x", codenode.Annotation(codenode.WordType("T_ab"), false), " = ", v), true, "gives the type names [], but spells [{0 ab}]"},
		{codenode.Code("let x", codenode.Annotation(typeAny, false), " = (", v), true, "the typed print does not parse"},
	} {
		var problems []string
		checkPrints(row.root, row.typed, func(_ *codenode.Node, problem string) { problems = append(problems, problem) })
		if len(problems) != 1 || !strings.Contains(problems[0], row.want) {
			t.Errorf("problems %q, want one naming %q", problems, row.want)
		}
	}
}
