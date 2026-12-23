package typefunctions

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func isTypedFactory(root *codenode.Node) bool {
	factory := root.FunctionCode()
	return factory != nil && factory.Params[0].Type != nil
}

// checkBindings asks the typed print, not the nodes, so it sees text and arrows too.
// A variable needs a type where TypeScript infers one too narrowly.
func checkBindings(sourceFile *ast.SourceFile, fail func(problem string)) {
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindVariableDeclaration && needsType(node) {
			fail("the variable " + node.Name().Text() + " has no type")
		}
		if node.Body() != nil {
			read := namesReadIn(node.Body())
			for _, param := range node.Parameters() {
				if ast.IsBindingPattern(param.Name()) {
					continue
				}
				name, isUnread := strings.CutPrefix(param.Name().Text(), "_")
				if param.Type() == nil {
					fail("the parameter " + name + " has no type")
				}
				if isRead := read[name] || read["_"+name]; isRead == isUnread {
					fail(fmt.Sprintf("the parameter %s is read = %v, but its `_` says %v", name, isRead, !isUnread))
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
		{codenode.Param{Local: v, Type: typeAny}, codenode.Code("return ", v, ".map((e", codenode.Annotation(typeAny, false), ") => 1)"), "the parameter e is read = false, but its `_` says true"},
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

func TestSharedSites_WriteEachTypeAsANode(t *testing.T) {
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
		checkPrints(site, true, func(_ *codenode.Node, problem string) { t.Errorf("%s: %s", name, problem) })
		if printed := printsOf(site); printed.ts == printed.js {
			t.Errorf("%s holds no type: %s", name, printed.ts)
		}
	}
}

func TestTreeCheck_FailsOnATypeLeftAsTextInEveryFamily(t *testing.T) {
	v := codenode.Argument("v")
	factoryOf := func(argument, utl *codenode.TSType, body *codenode.Node) *codenode.Node {
		function := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{{Local: v, Type: argument}}, Body: body})
		return newFactory("broken", newUtl(), nil, function, ClosureTypes{Utl: utl}).declaration()
	}
	for _, spec := range Families {
		frameRecordFor(&Walker{FnName: "broken", Typed: true, Emitter: spec.Emitter})
		checkFactoryTree("broken", factoryOf(typeAny, typeRTUtils,
			codenode.Code("const r0", codenode.Annotation(typeAny, false), " = {a:", v.As(typeAny, 0), "};return r0")))
		for _, body := range []*codenode.Node{
			codenode.Code("const r0: any = {a:", v, "};return r0"),
			codenode.Code("return (", v, " as any)"),
			codenode.Code("return ", v, "!"),
		} {
			frameRecordFor(&Walker{FnName: "broken", Typed: true, Emitter: spec.Emitter})
			expectTreeCheckPanicFor(t, "broken", factoryOf(typeAny, typeRTUtils, body), "the JS print is not plain JavaScript")
		}
		frameRecordFor(&Walker{FnName: "broken", Emitter: spec.Emitter})
		expectTreeCheckPanicFor(t, "broken", factoryOf(nil, nil, codenode.Code("return ", v.NonNull(true))), "the untyped tree prints a type")
	}
}
