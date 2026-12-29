package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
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

// mockUnionGraph adds the arms the rows name: `obj` is {a: null}, `imp` {a: never}.
func mockUnionGraph(nodes ...*reflection.RunType) []*reflection.RunType {
	graph := mockObjectOf("obj", mockMember{name: "a", item: "nul"})
	graph = append(graph, mockObjectOf("imp", mockMember{name: "a", item: "nvr"})...)
	return mockGraph(append(append(graph, nodes...), mkStr(),
		&reflection.RunType{ID: "usy", Kind: reflection.KindSymbol, NotSupported: true},
		&reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: `it's \`},
		mockWalked())...)
}

// mockTried is a union that reaches no loop: `pick` reads its arm.
func mockTried(call, count, pick, cases string) string {
	return "let at0=mockUnionStart(" + call + "," + count + ",-1);for(;;){try{switch(" + pick + "){" + cases + "}}catch(e){at0=mockUnionNext(at0,e)}}"
}

func mockPick(call, count string) string {
	return "mockUnionArm(" + call + ".r," + call + ".o.unionIndex," + count + ")"
}

func TestMock_UnionBodies(t *testing.T) {
	reordered := mockUnionOf("root", "nul", "obj", "boo")
	reordered.SafeUnionChildren = []*reflection.RunType{makeRef("obj"), makeRef("boo"), makeRef("nul")}
	for _, row := range []struct {
		name         string
		nodes        []*reflection.RunType
		plain, typed string
	}{
		{"null | {a: null} | boolean, in the order of Children", mockUnionGraph(reordered),
			mockTried("c", "3", "at0.arm", "case 0:return null;case 1:return ({a:null});default:return mockBooleanOf(c)"), ""},
		{"a literal with a quote and a backslash", mockUnionGraph(mockUnionOf("root", "lit", "nul")),
			`let at0=mockUnionStart(c,2,-1,v===undefined?-1:0);for(;;){try{switch(at0.arm){case 0:return 'it\'s \\';default:return null}}catch(e){at0=mockUnionNext(at0,e)}}`,
			`let at0=mockUnionStart(c,2,-1,v===undefined?-1:0);for(;;){try{switch(at0.arm){case 0:return 'it\'s \\' as T_lit;default:return null}}catch(e){at0=mockUnionNext(at0,e)}}`},
		{"symbol | null: one arm", mockUnionGraph(mockUnionOf("root", "usy", "nul")), mockPick("c", "1") + ";return null", ""},
		{"{a: never} | null | boolean: two arms", mockUnionGraph(mockUnionOf("root", "imp", "nul", "boo")),
			"let at0=mockUnionStart(c,2,-1,v===undefined?-1:1);for(;;){try{switch(at0.arm){case 0:return null;default:return mockBooleanOf(c,v)}}catch(e){at0=mockUnionNext(at0,e)}}", ""},
		{"a list arm is a function of its own", mockUnionGraph(mockUnionOf("root", "arr", "nul"), mockArrayOf("arr", "boo")),
			"let at0=mockUnionStart(c,2,-1,v===undefined?-1:0);for(;;){try{switch(at0.arm){case 0:return ctxFn0(c,v);default:return null}}catch(e){at0=mockUnionNext(at0,e)}}", ""},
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
	if !strings.Contains(hoisted, "=function(c:MockCall,v:MockAnswer<T_arr>|V_arr|undefined):T_arr{"+mockAnswerBody+"const items0:T_boo[]=[];const n0=v?.length??c.o.arrayLength??"+mockListLength+";"+strings.Replace(mockBooleans, "%", "c", 1)+"return items0}") {
		t.Errorf("the list arm keeps its own type: %s", hoisted)
	}
	throws := mockRootBody(t, mockUnionGraph(append(mockObjectOf("im2", mockMember{name: "b", item: "nvr"}), mockUnionOf("root", "imp", "im2"))...), RenderOpts{EmitMode: constants.EmitFunctions})
	if !strings.Contains(throws, "mockUnionStart(c,2,-1)") {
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
		return mockObjectOf("root", mockMember{item: "uni", change: mockIndexed("str")})
	},
	"value beside a member": func() []*reflection.RunType {
		return mockObjectOf("root", mockMember{name: "a", item: "boo"}, mockMember{item: "uni", change: mockIndexed("str")})
	},
}

// TestMock_UnionsInAParent: an arm reads the context its parent gives.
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
		want := "ctxFn0=function(" + call + "){" + mockTried(call, "3", "at0.arm", "case 0:return null;case 1:return mockBooleanOf("+call+");default:return ({a:null})") + "}"
		if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(text, want) {
			t.Errorf("%s:\n got %s\nwant %s", name, text, want)
		}
	}
	lists := mockUnionGraph(mockArrayOf("root", "uni"), mockUnionOf("uni", "arr", "boo"), mockArrayOf("arr", "boo"))
	want := "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockUnionStart=utl.getPureFn('" + purefnids.MockUnionStart + "');" +
		"const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockItemContext=utl.getPureFn('" + purefnids.MockItemContext + "');" +
		"const ctxFn0=function(item0){const items1=[];const n1=item0.o.arrayLength??mockInt(item0.r,0,item0.o.maxRandomItemsLength);" +
		"const item1=mockItemContext(item0);for(let i0=0;i0<n1;i0++){items1.push(mockBooleanOf(item1))}return items1};const mockUnionNext=utl.getPureFn('_rt:mockUnionNext');" +
		"const ctxFn1=function(item0){" + mockTried("item0", "2", "at0.arm", "case 0:return ctxFn0(item0);default:return mockBooleanOf(item0)") + "};" +
		"function HITP_root(c,v){" + mockAnswerBody + "const items0=[];const n0=v?.length??c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength);" +
		"const item0=mockItemContext(c);for(let i1=0;i1<n0;i1++){items0.push(typeof v?.items==='function'?v.items(item0.f.context(item0.r)):ctxFn1(item0))}return items0}"
	// An id of letters and digits only is its own alias, so the helper renamed it in the text too.
	want = purefnLocalNames.Replace(want)
	if text := mockContainerEntry(t, lists, RenderOpts{EmitMode: constants.EmitFunctions}); text != want {
		t.Errorf("a union in a list never reads the root's context:\n got %s\nwant %s", text, want)
	}
}

// TestMock_UnionsOnTheWalker: no entry and no diagnostic.
func TestMock_UnionsOnTheWalker(t *testing.T) {
	for name, arms := range map[string][]string{
		"a formatted arm":              {"boo", "fmt"},
		"no arm":                       {},
		"an arm missing from the dump": {"nul", "gone"},
	} {
		rows := map[string][]*reflection.RunType{"root": {mockUnionOf("root", arms...)}}
		for parent, nodes := range mockUnionParents {
			rows[parent] = append(nodes(), mockUnionOf("uni", arms...))
		}
		for place, nodes := range rows {
			if text := mockContainerEntry(t, mockUnionGraph(nodes...), RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
				t.Errorf("%s, %s: %s", name, place, text)
			}
		}
	}
}
