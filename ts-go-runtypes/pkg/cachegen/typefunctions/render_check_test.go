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

// typesOnNodes are the families writing every type from the type model; one joins in the change that moves its last type.
var typesOnNodes = []string{"jsonSchema", "validate", "validateStrict", "validateUnionKeys",
	"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys",
	"prepareForJsonMutate", "restoreFromJsonMutate", "removeUnknownKeys", "removeUnknownKeysShared", "removeUnknownKeysRefuse",
	"prepareForJsonClone", "formatTransform", "classSerializerReg"}

func checkTypesOnNodes(walker *Walker, root *codenode.Node, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	if !walker.Typed {
		if strings.Contains(root.Kept(), tsMark) {
			fail(root, "untyped output holds a mark")
		}
		return
	}
	if !slices.ContainsFunc(typesOnNodes, func(key string) bool { return FamilyByKey(key).Emitter == walker.Emitter }) {
		return
	}
	checkTypesAreNodes(root, nodes, fail)
}

// checkTypesAreNodes: a typed tree spells each type from the type model, and leaves tsannotate no binding to type.
func checkTypesAreNodes(root *codenode.Node, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	checkNoMarkedText(nodes, fail)
	for _, node := range nodes {
		if code := node.TypeAsCode(); code != nil {
			fail(node, fmt.Sprintf("a type is written as code: %q", preview(code.Src())))
		}
		body, returns := node.FunctionBody()
		// The factory's body holds the hoisted functions' parameters, which no family types.
		if body == nil || node == root {
			continue
		}
		code, _ := codenode.PrintAs(body, codenode.TS)
		if returns {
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

func checkNoMarkedText(nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		text := codenode.OwnText(node)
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
	hoisted := walker.createFnInContext(textBlock("return v"), argumentList("v"), argumentList("v")).Children()[0].Declaration().Node()
	compiled := walker.Compile()
	sig, _ := signatureFor("val")
	for name, site := range map[string]*codenode.Node{
		"lookup":         rtLookup(true, sig, refsOf("s1"), "val_s1"),
		"pure fn fetch":  pureFnFetch(true, purefnids.FindCycle),
		"hoisted":        hoisted,
		"inner function": compiled.inner,
		"factory":        newFactory("val_s1", nil, compiled.inner, closureTypes(true, "rj", refsOf("s1"), false)).declaration(),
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

func TestTreeCheck_FailsOnATypeLeftAsCodeInAListedFamily(t *testing.T) {
	v := codenode.Argument("v")
	listed := &Walker{FnName: "broken", Typed: true, Emitter: FamilyByKey("validate").Emitter}
	asCode := codenode.CodeType(codenode.Named(valueName("ab")))
	paramType := typeAny
	inner := func(body *codenode.Node) *codenode.Node {
		function := codenode.Function(codenode.FunctionCode{Name: "broken", Params: []codenode.Param{{Name: "v", Type: paramType}}, Body: body})
		return newFactory("broken", nil, function, ClosureTypes{}).declaration()
	}
	typed := inner(codenode.Code("const r0", codenode.Annotation(typeAny, false), " = {a:", v.As(typeAny, 0), "};return r0"))
	typed.Src()
	frameRecordFor(listed)
	checkFactoryTree("broken", typed)
	for _, row := range []struct {
		body *codenode.Node
		want string
	}{
		{codenode.Code("const r0", listed.tsAnn(": any"), " = {a:", v, "};return r0"), "a text holds a mark"},
		{codenode.Code("return ", v.View("(", listed.tsAnn(" as any")+")")), "a text holds a mark"},
		{codenode.Code("const r0 = {a:", v, "};return r0"), "leaves a binding for tsannotate to type"},
		{codenode.Code("const r0", codenode.Annotation(typeAny, false), "{};return ", v), "a body does not parse"},
		{codenode.Code("const r0", codenode.Annotation(asCode, false), " = ", v, ";return r0"), "a type is written as code"},
		{codenode.Code("return ", v.As(asCode.Array(), codenode.InParens).Member("a", true)), "a type is written as code"},
		{codenode.Code("return ", v.Index(codenode.Key("k0", nil).As(asCode, 0))), "a type is written as code"},
	} {
		frameRecordFor(listed)
		expectTreeCheckPanicFor(t, "broken", inner(row.body), row.want)
		listed = &Walker{FnName: "broken", Typed: true, Emitter: FamilyByKey("validate").Emitter}
	}
	frameRecordFor(listed)
	paramType = asCode
	expectTreeCheckPanicFor(t, "broken", inner(codenode.Code("return ", v.Member("a", true))), "a type is written as code")
	untyped := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter}
	frameRecordFor(untyped)
	expectTreeCheckPanicFor(t, "broken", inner(codenode.Code("return ", tsAnnIf(true, "!"), v)), "untyped output holds a mark")
}
