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

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// checkPrints: the JS print is plain JavaScript, and the TS one is the same program plus types.
// It gives the TS print's syntax tree, nil for a broken print or an untyped tree.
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
		checkSpacing(jsFile, func(problem string) { fail(root, "the JS print "+problem) })
		return nil
	}
	if at := programDifference(tsFile, tsFile.AsNode(), jsFile, jsFile.AsNode()); at != "" {
		fail(root, "the two prints are different programs: "+at)
	}
	if spelled := typeNamesIn(tsFile.AsNode()); !slices.Equal(names, spelled) {
		fail(root, fmt.Sprintf("the TS print gives the type names %v, but spells %v", names, spelled))
	}
	checkSpacing(jsFile, func(problem string) { fail(root, "the JS print "+problem) })
	checkSpacing(tsFile, func(problem string) { fail(root, "the TS print "+problem) })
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

// programDifference skips what only TypeScript has; "" when nothing else differs.
func programDifference(tsFile *ast.SourceFile, ts *ast.Node, jsFile *ast.SourceFile, js *ast.Node) string {
	const typeOnly = ast.OEKParentheses | ast.OEKAssertions
	ts, js = ast.SkipOuterExpressions(ts, typeOnly), ast.SkipOuterExpressions(js, typeOnly)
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

// operatorOf is the part of a node that is neither its kind nor a child.
func operatorOf(node *ast.Node) ast.Kind {
	switch {
	case node.Kind == ast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator
	case node.Kind == ast.KindPostfixUnaryExpression:
		return node.AsPostfixUnaryExpression().Operator
	case node.Kind == ast.KindVariableDeclarationList && node.Flags&ast.NodeFlagsConst != 0:
		return ast.KindConstKeyword
	case node.Flags&ast.NodeFlagsOptionalChain != 0:
		// `(a?.b as T).c` throws where `a?.b.c` gives undefined.
		return ast.KindQuestionDotToken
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

// typeNamesIn skips a member or a key, which only looks like a type name.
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
		{"a?.b!.c", "a?.b.c", ""},
		{"(a?.b as T_a).c", "a?.b.c", `"(a?.b as T_a).c", want "a?.b.c"`},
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
		{codenode.Code("let x:any=", v), true, "not plain JavaScript"},
		{codenode.Code("f(", v, " as any)"), true, "not plain JavaScript"},
		{codenode.Code("f(", v, "!)"), true, "not plain JavaScript"},
		{codenode.Code("let x:any=", v), false, "not plain JavaScript"},
		{codenode.Code("let x", codenode.Annotation(typeAny, false), "=", v), false, "the untyped tree prints a type"},
		{codenode.Code("let x", codenode.Annotation(codenode.WordType("T_ab"), false), "=", v), true, "gives the type names [], but spells [{0 ab}]"},
		{codenode.Code("let x", codenode.Annotation(typeAny, false), "=(", v), true, "the typed print does not parse"},
	} {
		var problems []string
		checkPrints(row.root, row.typed, func(_ *codenode.Node, problem string) { problems = append(problems, problem) })
		if len(problems) != 1 || !strings.Contains(problems[0], row.want) {
			t.Errorf("problems %q, want one naming %q", problems, row.want)
		}
	}
}

func isTypedFactory(root *codenode.Node) bool {
	factory := root.FunctionCode()
	return factory != nil && factory.Params[0].Type != nil
}

// checkBindings asks the typed print, not the nodes, so it sees text and arrows too.
// A variable needs a type where TypeScript infers one too narrowly.
func checkBindings(sourceFile *ast.SourceFile, fail func(problem string)) {
	checkUnread := func(what string, name *ast.Node, read map[string]bool) {
		text, isUnread := strings.CutPrefix(name.Text(), "_")
		if isRead := read[text] || read["_"+text]; isRead == isUnread {
			fail(fmt.Sprintf("the %s %s is read = %v, but its `_` says %v", what, text, isRead, !isUnread))
		}
	}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindVariableDeclaration && needsType(node) {
			fail("the variable " + node.Name().Text() + " has no type")
		}
		if ast.IsForInOrOfStatement(node) {
			loop := node.AsForInOrOfStatement()
			read := namesReadIn(loop.Statement)
			for _, name := range declaredNames(loop.Initializer) {
				checkUnread("loop variable", name, read)
			}
		}
		if node.Body() != nil {
			read := namesReadIn(node.Body())
			for _, param := range node.Parameters() {
				if ast.IsBindingPattern(param.Name()) {
					continue
				}
				if param.Type() == nil {
					fail("the parameter " + strings.TrimPrefix(param.Name().Text(), "_") + " has no type")
				}
				checkUnread("parameter", param.Name(), read)
			}
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
}

// declaredNames gives each name under a loop head, those of a `[k, v]` pattern too.
func declaredNames(head *ast.Node) []*ast.Node {
	var names []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if name := node.Name(); name != nil && name.Kind == ast.KindIdentifier {
			names = append(names, name)
		}
		return node.ForEachChild(visit)
	}
	visit(head)
	return names
}

// namesReadIn skips what only looks like a read: `a.x`, `{x: 1}`, a declared name, a type.
func namesReadIn(body *ast.Node) map[string]bool {
	read := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if ast.IsTypeNode(node) {
			return false
		}
		if node.Kind == ast.KindIdentifier && (node.Parent.Name() != node || node.Parent.Kind == ast.KindShorthandPropertyAssignment) {
			read[node.Text()] = true
		}
		return node.ForEachChild(visit)
	}
	visit(body)
	return read
}

// needsType: a catch binding stays `unknown`, and a for-in or for-of head takes no type.
func needsType(variable *ast.Node) bool {
	declaration := variable.AsVariableDeclaration()
	if declaration.Type != nil || ast.IsBindingPattern(variable.Name()) || variable.Parent.Kind == ast.KindCatchClause ||
		ast.IsForInOrOfStatement(variable.Parent.Parent) {
		return false
	}
	initializer := declaration.Initializer
	return initializer == nil || initializer.Kind == ast.KindObjectLiteralExpression ||
		initializer.Kind == ast.KindArrayLiteralExpression && len(initializer.AsArrayLiteralExpression().Elements.Nodes) == 0
}

func TestTreeCheck_FailsOnAWrongBinding(t *testing.T) {
	v := codenode.Argument("v")
	for _, row := range []struct {
		param codenode.Param
		body  *codenode.Node
		want  string
	}{
		{codenode.Param{Local: v}, codenode.Code("return[", v, "]"), "the parameter v has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Text("return 1"), "the parameter v is read = false, but its `_` says true"},
		{codenode.Param{Local: v, Type: typeAny, Unread: true}, codenode.Code("return[", v, "]"), "the parameter v is read = true, but its `_` says false"},
		{codenode.Param{Local: v, Type: typeAny, Unread: true}, codenode.Code("return [`a${1}`,", v, "]"), "the parameter v is read = true, but its `_` says false"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, ".map((e", codenode.Annotation(typeAny, false), ")=>1)"), "the parameter e is read = false, but its `_` says true"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, ".map(e=>e)"), "the parameter e has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("const r0={a:", v, "};return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("let r0;r0=", v, ";return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("const r0=[];r0.push(", v, ");return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("for(const _e of ", v, "){e()}"), "the loop variable e is read = true, but its `_` says false"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("for(const[k,e]of ", v, "){e()}"), "the loop variable k is read = false, but its `_` says true"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, "("), "the typed print does not parse"},
	} {
		inner := codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("broken"), Params: []codenode.Param{row.param}, Body: row.body})
		// Function never builds a wrong `_`.
		inner.FunctionCode().Params[0].Unread = row.param.Unread
		expectTreeCheckPanicFor(t, "broken", newFactory("broken", newUtl(), nil, inner, ClosureTypes{Utl: typeRTUtils}).declaration(), row.want)
	}
}

func TestSharedSites_WriteEachTypeAsANode(t *testing.T) {
	allowLeftOutLines(t)
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	walker := NewWalker(str, "val_s1", FamilyByKey("validate").Emitter)
	walker.Typed, walker.FamilyTag = true, "val"
	hoisted := walker.createFnInContext("", textBlock("return v"), paramList("v"), argumentList("v")).Children()[0].Declaration().Node()
	compiled := walker.Compile()
	sig, _ := signatureFor("val")
	for name, site := range map[string]*codenode.Node{
		"lookup":         rtLookup(newUtl(), true, sig, refsOf("s1"), "val_s1"),
		"pure fn fetch":  pureFnFetch(newUtl(), true, purefnids.FindCycle),
		"hoisted":        hoisted,
		"inner function": compiled.inner,
		"factory":        newFactory("val_s1", compiled.utl, nil, compiled.inner, closureTypes(true, "rj", refsOf("s1"), false)).declaration(),
	} {
		checkPrints(site, true, func(_ *codenode.Node, problem string) { t.Errorf("%s: %s", name, problem) })
		if printed := printsOf(site); printed.ts == printed.js {
			t.Errorf("%s holds no type: %s", name, printed.ts)
		}
	}
}

func TestTreeCheck_FailsOnATypeLeftAsTextInEveryFamily(t *testing.T) {
	v := codenode.Argument("v")
	factoryOf := func(argument, utl *codenode.TSType, body *codenode.Node) *codenode.Node {
		function := codenode.Function(codenode.FunctionCode{Name: codenode.FunctionName("broken"), Params: []codenode.Param{{Local: v, Type: argument}}, Body: body})
		return newFactory("broken", newUtl(), nil, function, ClosureTypes{Utl: utl}).declaration()
	}
	for _, spec := range Families {
		frameRecordFor(&Walker{FnName: "broken", Typed: true, Emitter: spec.Emitter})
		checkFactoryTree("broken", factoryOf(typeAny, typeRTUtils,
			codenode.Code("const r0", codenode.Annotation(typeAny, false), "={a:", v.As(typeAny, 0), "};return r0")))
		for _, body := range []*codenode.Node{
			codenode.Code("const r0:any={a:", v, "};return r0"),
			codenode.Code("return(", v, " as any)"),
			codenode.Code("return ", v, "!"),
		} {
			frameRecordFor(&Walker{FnName: "broken", Typed: true, Emitter: spec.Emitter})
			expectTreeCheckPanicFor(t, "broken", factoryOf(typeAny, typeRTUtils, body), "the JS print is not plain JavaScript")
		}
		frameRecordFor(&Walker{FnName: "broken", Emitter: spec.Emitter})
		expectTreeCheckPanicFor(t, "broken", factoryOf(nil, nil, codenode.Code("return ", v.NonNull(true))), "the untyped tree prints a type")
	}
}
