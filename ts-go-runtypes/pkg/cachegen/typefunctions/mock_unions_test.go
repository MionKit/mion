package typefunctions

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

func mockUnionOf(id string, arms ...string) *reflection.RunType {
	union := &reflection.RunType{ID: id, Kind: reflection.KindUnion}
	for _, arm := range arms {
		union.Children = append(union.Children, makeRef(arm))
	}
	return union
}

// mockUnionGraph adds the arms the rows name: `obj` is {a: null}, `hid` {a: symbol}, `imp` {a: never}.
func mockUnionGraph(nodes ...*reflection.RunType) []*reflection.RunType {
	graph := mockObjectOf("obj", mockMember{name: "a", item: "nul"})
	graph = append(graph, mockObjectOf("hid", mockMember{name: "a", item: "usy"})...)
	graph = append(graph, mockObjectOf("imp", mockMember{name: "a", item: "nvr"})...)
	return mockGraph(append(append(graph, nodes...),
		&reflection.RunType{ID: "usy", Kind: reflection.KindSymbol, NotSupported: true},
		&reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: `it's \`},
		&reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"},
		&reflection.RunType{ID: "fmt", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "email"}})...)
}

func mockPick(call, count string) string {
	return "mockUnionArm(" + call + ".r," + call + ".o.unionIndex," + count + ")"
}

func TestMock_UnionBodies(t *testing.T) {
	reordered := mockUnionOf("root", "nul", "obj", "boo")
	reordered.SafeUnionChildren = []*reflection.RunType{makeRef("obj"), makeRef("boo"), makeRef("nul")}
	list := func(annotation string) string {
		return "const items0" + annotation + "=[];const n0=c.o.arrayLength??" + mockListLength + ";" + strings.Replace(mockBooleans, "%", "c", 1) + "return items0"
	}
	for _, row := range []struct {
		name         string
		nodes        []*reflection.RunType
		plain, typed string
	}{
		{"null | {a: null} | boolean, in the order of Children", mockUnionGraph(reordered),
			"switch(" + mockPick("c", "3") + "){case 0:return null;case 1:return ({a:null});default:return mockBoolean(c.r)}", ""},
		{"a literal with a quote and a backslash", mockUnionGraph(mockUnionOf("root", "lit", "nul")),
			"switch(" + mockPick("c", "2") + `){case 0:return 'it\'s \\';default:return null}`,
			"switch(" + mockPick("c", "2") + `){case 0:return 'it\'s \\' as T_lit;default:return null}`},
		{"symbol | null: one arm", mockUnionGraph(mockUnionOf("root", "usy", "nul")), mockPick("c", "1") + ";return null", ""},
		{"{a: never} | null | boolean: two arms", mockUnionGraph(mockUnionOf("root", "imp", "nul", "boo")),
			"switch(" + mockPick("c", "2") + "){case 0:return null;default:return mockBoolean(c.r)}", ""},
		{"a list arm is a function of its own", mockUnionGraph(mockUnionOf("root", "arr", "nul"), mockArrayOf("arr", "boo")),
			"switch(" + mockPick("c", "2") + "){case 0:return ctxFn0(c);default:return null}", ""},
	} {
		if row.typed == "" {
			row.typed = row.plain
		}
		for _, output := range []struct {
			name, want string
			opts       RenderOpts
		}{
			{"plain", "(c){" + row.plain + "}", RenderOpts{EmitMode: constants.EmitFunctions}},
			{"typed", "(c:MockCall):T_root{" + row.typed + "}", RenderOpts{EmitMode: constants.EmitTS}},
			{"scriptc", "(c:MockCall):T_root{" + row.typed + "}", RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}},
		} {
			if got := mockRootBody(t, row.nodes, output.opts); got != output.want {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, output.name, got, output.want)
			}
		}
	}
	hoisted := mockContainerEntry(t, mockUnionGraph(mockUnionOf("root", "arr", "nul"), mockArrayOf("arr", "boo")), RenderOpts{EmitMode: constants.EmitTS})
	if !strings.Contains(hoisted, "=function(c:MockCall){"+list(":T_boo[]")+"}") {
		t.Errorf("the list arm keeps its own type: %s", hoisted)
	}
	throws := mockRootBody(t, mockUnionGraph(append(mockObjectOf("im2", mockMember{name: "b", item: "nvr"}), mockUnionOf("root", "imp", "im2"))...), RenderOpts{EmitMode: constants.EmitFunctions})
	if !strings.Contains(throws, mockPick("c", "2")) {
		t.Errorf("{a: never} | {b: never} picks among both: %s", throws)
	}
}

// mockUnionParents hold the union `uni` in each place a parent mocks a child.
var mockUnionParents = map[string]func() []*reflection.RunType{
	"property": func() []*reflection.RunType { return mockObjectOf("root", mockMember{name: "a", item: "uni"}) },
	"optional": func() []*reflection.RunType { return mockObjectOf("root", mockMember{name: "a?", item: "uni"}) },
	"item":     func() []*reflection.RunType { return []*reflection.RunType{mockArrayOf("root", "uni")} },
	"slot":     func() []*reflection.RunType { return mockTupleOf("root", "uni") },
	"value": func() []*reflection.RunType {
		return append(mockObjectOf("root", mockMember{item: "uni", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})
	},
	"value beside a member": func() []*reflection.RunType {
		return append(mockObjectOf("root", mockMember{name: "a", item: "boo"}, mockMember{item: "uni", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})
	},
}

// TestMock_UnionsInAParent: typed everywhere, and an arm reads the context its parent gives.
func TestMock_UnionsInAParent(t *testing.T) {
	contexts := map[string]string{"item": "item0", "slot": "slot0", "value": "item0", "value beside a member": "item0"}
	for name, parent := range mockUnionParents {
		nodes := mockUnionGraph(append(parent(), mockUnionOf("uni", "nul", "boo", "obj"))...)
		for _, profile := range []target.Profile{{}, scriptcProfile()} {
			text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if text == "" || untypedWord.MatchString(text) {
				t.Errorf("%s: missing or untyped: %s", name, text)
			}
		}
		call, ok := contexts[name]
		if !ok {
			call = "c"
		}
		want := "ctxFn0=function(" + call + "){switch(" + mockPick(call, "3") + "){case 0:return null;case 1:return mockBoolean(" + call + ".r);default:return ({a:null})}}"
		if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(text, want) {
			t.Errorf("%s:\n got %s\nwant %s", name, text, want)
		}
	}
	lists := mockUnionGraph(mockArrayOf("root", "uni"), mockUnionOf("uni", "arr", "boo"), mockArrayOf("arr", "boo"))
	hoisted, _, _ := strings.Cut(mockContainerEntry(t, lists, RenderOpts{EmitMode: constants.EmitFunctions}), "_root(c){")
	if regexp.MustCompile(`\bc[.,)]`).MatchString(hoisted) {
		t.Errorf("a union in a list reads the root's context: %s", hoisted)
	}
}

// TestMock_UnionsOnTheWalker: no entry and no diagnostic, for the union and for each parent.
func TestMock_UnionsOnTheWalker(t *testing.T) {
	for name, arms := range map[string][]string{
		"a Date arm":                   {"nul", "date"},
		"a formatted arm":              {"boo", "fmt"},
		"{a: symbol} | null":           {"hid", "nul"},
		"{a: symbol} | {a: never}":     {"hid", "imp"},
		"symbol | {a: never}":          {"usy", "imp"},
		"only a symbol":                {"usy"},
		"no arm":                       {},
		"an arm missing from the dump": {"nul", "gone"},
	} {
		rows := map[string][]*reflection.RunType{"root": {mockUnionOf("root", arms...)}}
		for parent, nodes := range mockUnionParents {
			rows[parent] = append(nodes(), mockUnionOf("uni", arms...))
		}
		for place, nodes := range rows {
			if name == "an arm missing from the dump" && place != "root" {
				continue
			}
			if text := mockContainerEntry(t, mockUnionGraph(slices.Clone(nodes)...), RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
				t.Errorf("%s, %s: %s", name, place, text)
			}
		}
	}
}
