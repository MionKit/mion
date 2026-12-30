package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// TestMock_AnswersFirst: a function in `values` answers before anything is drawn.
func TestMock_AnswersFirst(t *testing.T) {
	kind := func(kind reflection.ReflectionKind) []*reflection.RunType {
		return []*reflection.RunType{{ID: "root", Kind: kind}}
	}
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		want  string
	}{
		{"null", kind(reflection.KindNull), mockAnswerExpr},
		{"symbol", kind(reflection.KindSymbol), mockAnswerExpr},
		{"any", kind(reflection.KindAny), mockAnswerBody},
		{"string, in its own draw", kind(reflection.KindString), "return mockStringOf(c,v)"},
		{"object", mockObjectGraph(mockMember{name: "a", item: "boo"}), mockAnswerExpr},
		{"list", mockGraph(mockArrayOf("root", "boo")), mockAnswerBody},
		{"tuple", mockGraph(mockTupleOf("root", "boo")...), mockAnswerBody},
		{"union", mockUnionGraph(mockUnionOf("root", "boo", "nul")), mockAnswerBody},
	} {
		for _, output := range []struct {
			head string
			opts RenderOpts
		}{
			{"(c,v){", RenderOpts{EmitMode: constants.EmitFunctions}},
			{mockTypedParams + ":T_root{", RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}},
		} {
			_, got, _ := strings.Cut(mockContainerEntry(t, row.nodes, output.opts), "function HITP_root")
			want := output.head + row.want
			if output.opts.Profile.SettlesAnswersFirst() {
				want = mockAnswerInStatement(want)
			}
			if !strings.HasPrefix(got, want) {
				t.Errorf("%s:\n got %s\nwant %s", row.name, got, want)
			}
		}
	}
}

// mockAnswerInStatement is how a typed root answers, where plain JavaScript does it in one expression.
func mockAnswerInStatement(text string) string {
	return strings.Replace(text, mockAnswerExpr, mockAnswerBody+"return ", 1)
}

// TestMock_SettlesAnswersFirst: typed, all but the answer reads the settings from a constant without the function.
func TestMock_SettlesAnswersFirst(t *testing.T) {
	graph := func(nodes []*reflection.RunType, opts RenderOpts) string {
		return purefnLocalNames.Replace(joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, opts, []ExtraRoot{{ID: "root"}})))
	}
	const settled = mockAnswerBody + "const settings0:V_root|undefined=v;return "
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		want  string
	}{
		{"object", mockObjectGraph(mockMember{name: "a", item: "boo"}), settled + "({a:mockBooleanOf(c,settings0?.a)})"},
		{"tuple", mockGraph(mockTupleOf("root", "boo")...), mockAnswerBody + "const settings0:V_root|undefined=v;const slot0=mockSlotContext(c,0);return [mockBooleanOf(slot0,settings0?.['0'])] as T_root"},
		{"a union without settings", mockUnionGraph(mockUnionOf("root", "boo", "nul")), mockAnswerBody + "let at0=mockUnionStart(c,2,-1,v===undefined?-1:0);"},
		{"nothing to read", mockObjectGraph(mockMember{name: "go", item: "boo", change: func(member *reflection.RunType) { member.Kind = reflection.KindMethod }}), mockAnswerBody + "return "},
	} {
		if got := graph(row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: target.TypedOutput()}); !strings.Contains(got, row.want) {
			t.Errorf("%s:\n got %s\nwant %s", row.name, got, row.want)
		}
		if got := graph(row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); strings.Contains(got, "settings0") {
			t.Errorf("%s: only typed output needs the constant: %s", row.name, got)
		}
	}
}

// TestMockValues_Text pins the settings of each kind; `undefined` takes a function only.
func TestMockValues_Text(t *testing.T) {
	str, num := &reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		want  string
	}{
		{"string", []*reflection.RunType{{ID: "root", Kind: reflection.KindString}}, "undefined"},
		{"number", []*reflection.RunType{{ID: "root", Kind: reflection.KindNumber}}, "{min?:number;max?:number}"},
		{"Date", []*reflection.RunType{mockClassOf("root", reflection.SubKindDate, "")}, "{min?:Date;max?:Date}"},
		{"list", mockGraph(mockArrayOf("root", "num"), num), "{items?:MockAnswer<T_num>|{min?:number;max?:number};length?:number}"},
		{"tuple with a rest", mockGraph(append(mockTupleOf("root", "boo", "str?", "...num"), str, num)...),
			"{0?:MockAnswer<T_boo>;1?:MockAnswer<T_str|undefined>}"},
		{"object", mockObjectGraph(mockMember{name: "a", item: "num"}, mockMember{name: "is-on?", item: "boo"}),
			"{a?:MockAnswer<T_num>|{min?:number;max?:number};'is-on'?:MockAnswer<T_boo|undefined>}"},
		{"nested object", mockUnionGraph(mockObjectOf("root", mockMember{name: "in", item: "obj"})...), "{in?:MockAnswer<T_obj>|V_obj}"},
		{"Set", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "str")...), "{items?:MockAnswer<T_str>}"},
		{"Map", mockNativesGraph(append(mockIterableOf("root", reflection.SubKindMap, "str", "num"), num)...),
			"{keys?:MockAnswer<T_str>;values?:MockAnswer<T_num>|{min?:number;max?:number}}"},
		{"a Set class of the user's own", []*reflection.RunType{mockClassOf("root", reflection.SubKindSet, "")}, "{items?:MockAnswer<unknown>}"},
		{"a Map class of the user's own", []*reflection.RunType{mockClassOf("root", reflection.SubKindMap, "")}, "{keys?:MockAnswer<unknown>;values?:MockAnswer<unknown>}"},
		{"object or null", mockUnionGraph(mockUnionOf("root", "obj", "nul")), "V_obj"},
		{"two objects", mockUnionGraph(append(mockObjectOf("two", mockMember{name: "b", item: "nul"}), mockUnionOf("root", "obj", "two"))...), "undefined"},
	} {
		byID := map[string]*reflection.RunType{}
		for _, node := range row.nodes {
			byID[node.ID] = node
		}
		got, _ := NewMockValuesPrinter(func(id string) *reflection.RunType { return byID[id] }).Text(byID["root"])
		if got != row.want {
			t.Errorf("%s:\n got %s\nwant %s", row.name, got, row.want)
		}
	}
}
