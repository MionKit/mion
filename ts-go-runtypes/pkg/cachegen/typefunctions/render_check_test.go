package typefunctions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/tsannotate"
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
		checkTypesAreNodes(root, nodes, fail)
	} else if strings.Contains(root.Kept(), tsMark) {
		fail(root, "untyped output holds a mark")
	}
}

// checkTypesAreNodes takes a typed tree: tsannotate must find no binding left to type.
func checkTypesAreNodes(root *codenode.Node, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	checkNoMarkedText(nodes, fail)
	for _, node := range nodes {
		function := node.FunctionCode()
		// The factory's body holds the hoisted functions' parameters, which no family types.
		if function == nil || node == root {
			continue
		}
		body := function.Body
		code, _ := codenode.PrintAs(body, codenode.TS)
		if function.Returns {
			code = "return " + code
		}
		code = "function(){" + code + "}"
		if !tsannotate.Parses(code) {
			fail(body, "a body does not parse: "+preview(code))
		}
		if typed := tsannotate.EmittedFunction(code); typed != code {
			fail(body, "a body leaves a binding for tsannotate to type: "+firstDifference(typed, code))
		}
	}
}

// checkFactoryIsTyped is the parser's answer for a whole typed factory: no binding is left to type.
func checkFactoryIsTyped(root *codenode.Node, fail func(*codenode.Node, string)) {
	if !isTypedFactory(root) {
		return
	}
	code, _ := codenode.PrintAs(root, codenode.TS)
	if !tsannotate.Parses(code) {
		fail(root, "a typed factory does not parse: "+preview(code))
	}
	if typed := tsannotate.EmittedFunction(code); typed != code {
		fail(root, "a typed factory leaves a binding for tsannotate to type: "+firstDifference(typed, code))
	}
}

func isTypedFactory(root *codenode.Node) bool {
	return root.IsFunction() && strings.Contains(root.Kept(), tsMark)
}

// checkParameters asks every function of a typed factory: each parameter has a type, and a `_` exactly when nothing
// reads its name. It asks the print, so it does not trust the walk that set the `_`.
func checkParameters(root *codenode.Node, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	if !isTypedFactory(root) {
		return
	}
	for _, node := range nodes {
		function := node.FunctionCode()
		if function == nil {
			continue
		}
		body, _ := codenode.PrintAs(function.Body, codenode.JS)
		read := namesSpelledIn(body)
		for _, param := range function.Params {
			name := param.Name
			if param.Local != nil {
				name = param.Local.Text()
			}
			if param.Type == nil {
				fail(node, "the parameter "+name+" has no type")
			}
			if isRead := slices.Contains(read, name); isRead == param.Unread {
				fail(node, fmt.Sprintf("the parameter %s is read = %v, but its `_` says %v", name, isRead, !param.Unread))
			}
		}
	}
}

func TestTreeCheck_FailsOnAWrongParameter(t *testing.T) {
	v := codenode.Argument("v")
	for _, row := range []struct {
		param codenode.Param
		body  *codenode.Node
		want  string
	}{
		{codenode.Param{Local: v}, codenode.Code("return [", v, "]"), "leaves a binding for tsannotate to type"},
		{codenode.Param{Local: v, Type: typeAny}, codenode.Text("return 1"), "leaves a binding for tsannotate to type"},
		{codenode.Param{Local: v, Type: typeAny, Unread: true}, codenode.Code("return [", v, "]"), "the parameter v is read = true, but its `_` says false"},
	} {
		inner := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{row.param}, Body: row.body})
		expectTreeCheckPanicFor(t, "broken", newFactory("broken", nil, nil, inner, ClosureTypes{Utl: typeRTUtils}).declaration(), row.want)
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
	params := []codenode.Param{{Name: "v", Type: typeAny}}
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
		function := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{{Name: "v", Type: typeAny}}, Body: body})
		return newFactory("broken", nil, nil, function, ClosureTypes{Utl: typeRTUtils}).declaration()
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
			{codenode.Code("const r0 = {a:", v, "};return r0"), "leaves a binding for tsannotate to type"},
			{codenode.Code("const r0", codenode.Annotation(typeAny, false), "{};return ", v), "a body does not parse"},
		} {
			frameRecordFor(walkerOf(true))
			expectTreeCheckPanicFor(t, "broken", inner(row.body), row.want)
		}
		frameRecordFor(walkerOf(false))
		expectTreeCheckPanicFor(t, "broken", inner(codenode.Code("return ", tsAnnIf(true, "!"), v)), "untyped output holds a mark")
	}
}
