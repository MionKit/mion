package typefunctions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// checkRenders: the JS and TS prints are the kept print's two halves; the TS one writes just the recorded type names.
// Text a family still marks itself is split in both.
func checkRenders(root *codenode.Node, fail func(*codenode.Node, string)) {
	kept := root.Src()
	js, _ := codenode.PrintAs(root, codenode.JS)
	if got, want := JsText(js), JsText(kept); got != want {
		fail(root, "the JS print is not the kept one's: "+firstDifference(got, want))
	}
	ts, printed := codenode.PrintAs(root, codenode.TS)
	if got, want := TsText(ts), TsText(kept); got != want {
		fail(root, "the TS print is not the kept one's: "+firstDifference(got, want))
	}
	if recorded := codenode.TypeNames(root); !slices.Equal(printed, recorded) {
		fail(root, fmt.Sprintf("prints the type names %v, but records %v", printed, recorded))
	}
}

func firstDifference(got, want string) string {
	at := 0
	for at < len(got) && at < len(want) && got[at] == want[at] {
		at++
	}
	return fmt.Sprintf("%q, want %q", preview(got[at:]), preview(want[at:]))
}

func checkTypesOnNodes(walker *Walker, root *codenode.Node, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	if walker.Typed {
		checkNoMarkedText(nodes, fail)
	} else if strings.Contains(root.Kept(), tsMark) {
		fail(root, "untyped output holds a mark")
	}
}

func isTypedFactory(root *codenode.Node) bool {
	factory := root.FunctionCode()
	return factory != nil && factory.Params[0].Type != nil
}

// checkBindings asks the typed print, not the nodes, so it sees text and arrows too.
// A variable needs a type where TypeScript infers one too narrowly.
func checkBindings(root *codenode.Node, fail func(*codenode.Node, string)) {
	if !isTypedFactory(root) {
		return
	}
	printed, _ := codenode.PrintAs(root, codenode.TS)
	const path = "/generated.ts"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, printed, core.ScriptKindTS)
	if len(sourceFile.Diagnostics()) > 0 {
		fail(root, "the typed print does not parse: "+preview(printed))
		return
	}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindVariableDeclaration && needsType(node) {
			fail(root, "the variable "+node.Name().Text()+" has no type")
		}
		if node.Body() != nil {
			read := namesReadIn(node.Body())
			for _, param := range node.Parameters() {
				if ast.IsBindingPattern(param.Name()) {
					continue
				}
				name, isUnread := strings.CutPrefix(param.Name().Text(), "_")
				if param.Type() == nil {
					fail(root, "the parameter "+name+" has no type")
				}
				if isRead := read[name] || read["_"+name]; isRead == isUnread {
					fail(root, fmt.Sprintf("the parameter %s is read = %v, but its `_` says %v", name, isRead, !isUnread))
				}
			}
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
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
		{codenode.Param{Local: v}, codenode.Code("return [", v, "]"), "the parameter v has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Text("return 1"), "the parameter v is read = false, but its `_` says true"},
		{codenode.Param{Local: v, Type: typeAny, Unread: true}, codenode.Code("return [", v, "]"), "the parameter v is read = true, but its `_` says false"},
		{codenode.Param{Local: v, Type: typeAny, Unread: true}, codenode.Code("return [`a${1}`,", v, "]"), "the parameter v is read = true, but its `_` says false"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, ".map((e: any) => 1)"), "the parameter e is read = false, but its `_` says true"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, ".map(e => e)"), "the parameter e has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("const r0 = {a:", v, "};return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("let r0;r0 = ", v, ";return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("const r0 = [];r0.push(", v, ");return r0"), "the variable r0 has no type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, "("), "the typed print does not parse"},
	} {
		inner := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{row.param}, Body: row.body})
		expectTreeCheckPanicFor(t, "broken", newFactory("broken", newUtl(), nil, inner, ClosureTypes{Utl: typeRTUtils}).declaration(), row.want)
	}
}

func checkNoMarkedText(nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		text := codenode.OwnText(node, codenode.TS)
		if accessor := node.Accessor(); accessor != nil {
			text, _ = codenode.PrintAs(node, codenode.TS)
		}
		if strings.Contains(text, tsMark) {
			fail(node, fmt.Sprintf("a text holds a mark: %q", text))
		}
	}
}

func TestSharedSites_WriteNoMarkedText(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	walker := NewWalker(str, "val_s1", FamilyByKey("validate").Emitter)
	walker.Typed, walker.FamilyTag = true, "val"
	hoisted := walker.createFnInContext(textBlock("return v"), paramList("v"), argumentList("v")).Children()[0].Declaration().Node()
	compiled := walker.Compile()
	sig, _ := signatureFor("val")
	for name, site := range map[string]*codenode.Node{
		"lookup":         rtLookup(newUtl(), true, sig, refsOf("s1"), "val_s1"),
		"pure fn fetch":  pureFnFetch(newUtl(), true, purefnids.FindCycle),
		"hoisted":        hoisted,
		"inner function": compiled.inner,
		"factory":        newFactory("val_s1", compiled.utl, nil, compiled.inner, closureTypes(true, "rj", refsOf("s1"), false)).declaration(),
	} {
		nodes, _ := walkTree(site)
		checkNoMarkedText(nodes, func(_ *codenode.Node, problem string) { t.Errorf("%s: %s", name, problem) })
		if ts, _ := codenode.PrintAs(site, codenode.TS); ts == JsText(site.Src()) {
			t.Errorf("%s holds no type: %s", name, ts)
		}
	}
}

func TestTreeCheck_FailsOnRendersThatDisagree(t *testing.T) {
	// A mark written by hand around a typed construct cuts the construct's own span in two.
	expectTreeCheckPanic(t, codenode.Code(tsMark, codenode.Annotation(typeAny, false), tsMark), "the JS print is not the kept one's")
	// No construct can build the other two, so each is broken after its print or by a print of its own.
	params := []codenode.Param{{Local: codenode.Argument("v"), Type: typeAny}}
	retyped := codenode.Function(codenode.FunctionCode{Params: params})
	retyped.Src()
	params[0].Type = typeUnknown
	unnamed := codenode.Glue(func() string { return "T_ab" }, codenode.Named(valueName("ab")))
	for _, row := range []struct {
		root *codenode.Node
		want string
	}{{retyped, "the TS print is not the kept one's"}, {unnamed, "prints the type names []"}} {
		var problems []string
		checkRenders(row.root, func(_ *codenode.Node, problem string) { problems = append(problems, problem) })
		if len(problems) != 1 || !strings.Contains(problems[0], row.want) {
			t.Errorf("problems %q, want one naming %q", problems, row.want)
		}
	}
}

func TestTreeCheck_FailsOnATypeLeftAsTextInEveryFamily(t *testing.T) {
	v := codenode.Argument("v")
	inner := func(body *codenode.Node) *codenode.Node {
		function := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{{Local: codenode.Argument("v"), Type: typeAny}}, Body: body})
		return newFactory("broken", newUtl(), nil, function, ClosureTypes{Utl: typeRTUtils}).declaration()
	}
	for _, spec := range Families {
		walkerOf := func(typed bool) *Walker { return &Walker{FnName: "broken", Typed: typed, Emitter: spec.Emitter} }
		mark := walkerOf(true).tsAnn
		typed := inner(codenode.Code("const r0", codenode.Annotation(typeAny, false), " = {a:", v.As(typeAny, 0), "};return r0"))
		typed.Src()
		frameRecordFor(walkerOf(true))
		checkFactoryTree("broken", typed)
		for _, row := range []struct {
			body *codenode.Node
			want string
		}{
			{codenode.Code("const r0", mark(": any"), " = {a:", v, "};return r0"), "a text holds a mark"},
			{codenode.Code("return ", v.View("(", mark(" as any")+")")), "a text holds a mark"},
		} {
			frameRecordFor(walkerOf(true))
			expectTreeCheckPanicFor(t, "broken", inner(row.body), row.want)
		}
		frameRecordFor(walkerOf(false))
		expectTreeCheckPanicFor(t, "broken", inner(codenode.Code("return ", tsAnnIf(true, "!"), v)), "untyped output holds a mark")
	}
}
