package typefunctions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

const (
	mockEnterRoot = "c=c.visit?c:mockEnter(c,'root');"
	mockNestRoot  = "=function(%){const @=mockEnter(%,'root');return @.pastLimit?undefined:HITP_root(@)};"
)

func mockNested(name, from, to string) string {
	return "const " + name + strings.NewReplacer("%", from, "@", to).Replace(mockNestRoot)
}

var (
	mockPureFnLocal = regexp.MustCompile(`const \w+=utl\.getPureFn(<[^>]*>)?\('[^']*'( as PureFnId)?\)!?;`)
	mockTypeText    = regexp.MustCompile(`:MockCall|:T_\w+(\[number\])?(\[\])?| as T_\w+`)
)

// mockLoopRows: `asserted` counts the past-limit answers at a place that takes no `undefined`.
var mockLoopRows = []struct {
	name     string
	nodes    []*reflection.RunType
	plain    string
	asserted int
}{
	{"type T = T[]", mockGraph(mockArrayOf("root", "root")),
		"function HITP_root(c){" + mockEnterRoot + "const items0=[];const n0=c.o.arrayLength??" + mockListLength +
			";const item0=mockEnter(mockItemContext(c),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?undefined:HITP_root(item0))}return items0}", 1},
	{"{n: boolean; next?: T}", mockObjectGraph(mockMember{"n", "boo", nil}, mockMember{"next?", "root", nil}),
		mockNested("ctxFn0", "call0", "call1") +
			"const ctxFn1=function(c){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('next',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn0(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({n:mockBoolean(c.r),next:ctxFn1(c)})}", 0},
	{"{next: T}", mockObjectGraph(mockMember{"next", "root", nil}),
		mockNested("ctxFn0", "call0", "call1") + "const ctxFn1=function(c){const call0=mockEnter(c,'aroot');return ctxFn0(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({next:ctxFn1(c)})}", 1},
	{"{next: T | undefined}", append(mockObjectGraph(mockMember{"next", "uni", nil}), mockUnionOf("uni", "root", "und"), &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}),
		mockNested("ctxFn0", "call1", "call2") +
			"const ctxFn1=function(call1){switch(mockUnionArm(call1.r,call1.o.unionIndex,2)){case 0:return ctxFn0(call1);default:return undefined}};" +
			"const ctxFn2=function(call0){const call1=mockEnter(call0,'uni');return call1.pastLimit?undefined:ctxFn1(call1)};" +
			"const ctxFn3=function(c){const call0=mockEnter(c,'aroot');return ctxFn2(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({next:ctxFn3(c)})}", 0},
	// `flags` is on no loop: it reads the root's context.
	{"{flags: boolean[]; box?: {back?: T}}", append(mockObjectGraph(mockMember{"flags", "arr", nil}, mockMember{"box?", "in", nil}),
		append(mockObjectOf("in", mockMember{"back?", "root", nil}), mockArrayOf("arr", "boo"))...),
		"const ctxFn0=function(c){const items0=[];const n0=c.o.arrayLength??" + mockListLength + ";" + strings.Replace(mockBooleans, "%", "c", 1) + "return items0};" +
			mockNested("ctxFn1", "call2", "call3") +
			"const ctxFn2=function(call1){const call2=mockEnter(call1,'ain');return call2.r.float()>mockPropertyProbability('back',call2.o.optionalProbability,call2.o.optionalPropertyProbability)?undefined:ctxFn1(call2)};" +
			"const ctxFn3=function(call0){const call1=mockEnter(call0,'in');return call1.pastLimit?undefined:({back:ctxFn2(call1)})};" +
			"const ctxFn4=function(c){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('box',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn3(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({flags:ctxFn0(c),box:ctxFn4(c)})}", 0},
	{"[boolean, T?]", mockGraph(mockTupleOf("root", "boo", "root?")...),
		mockNested("ctxFn0", "slot1", "call0") +
			"function HITP_root(c){" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');" +
			"return [mockBoolean(slot0.r),slot1.pastLimit?undefined:slot1.r.float()>slot1.o.optionalProbability?undefined:ctxFn0(slot1)]}", 0},
	{"[boolean, ...T[], null]", mockGraph(mockTupleOf("root", "boo", "...root", "nul")...),
		"function HITP_root(c){" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');" +
			"const items0=[mockBoolean(slot0.r)];if(slot1.pastLimit)items0.push(undefined);else{const n0=" + mockSlotLength +
			";const item0=mockEnter(mockItemContext(slot1),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?undefined:HITP_root(item0))}}items0.push(null);return items0}", 2},
	{"{[key: string]: T}", mockObjectGraph(mockMember{"[key]", "root", mockIndexed("str")}),
		"function HITP_root(c){" + mockEnterRoot + "const record0={};const call0=mockEnter(c,'aroot');const n0=mockInt(call0.r,0,call0.o.maxRandomItemsLength);" +
			"const item0=mockEnter(mockItemContext(call0),'root');for(let i0=0;i0<n0;i0++){record0['key'+i0]=item0.pastLimit?undefined:HITP_root(item0)}return record0}", 1},
}

// TestMock_LoopBodies: one visit for every node on the loop and for no other; typed is the plain body with its types.
func TestMock_LoopBodies(t *testing.T) {
	body := func(nodes []*reflection.RunType, opts RenderOpts) string {
		_, text, _ := strings.Cut(mockPureFnLocal.ReplaceAllString(mockContainerEntry(t, nodes, opts), ""), "{")
		return text
	}
	for _, row := range mockLoopRows {
		if got := body(row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); got != row.plain {
			t.Errorf("%s, plain:\n got %s\nwant %s", row.name, got, row.plain)
		}
		for name, profile := range map[string]target.Profile{"node": {}, "scriptc": scriptcProfile()} {
			typed := body(row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if got := strings.Count(typed, "undefined!"); got != row.asserted {
				t.Errorf("%s, %s: %d asserted answers, want %d: %s", row.name, name, got, row.asserted, typed)
			}
			if untypedWord.MatchString(typed) {
				t.Errorf("%s, %s is untyped: %s", row.name, name, typed)
			}
			if got := mockTypeText.ReplaceAllString(strings.ReplaceAll(typed, "undefined!", "undefined"), ""); got != row.plain {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, name, got, row.plain)
			}
		}
	}
}

// TestMock_ParentOfALoop is no loop itself: it takes no visit of its own.
func TestMock_ParentOfALoop(t *testing.T) {
	text := mockContainerEntry(t, mockGraph(mockArrayOf("root", "loop"), mockArrayNamed("loop", "loop", "Loop")), RenderOpts{EmitMode: constants.EmitFunctions})
	if strings.Contains(text, "'root'") || !strings.Contains(text, "const item0=mockEnter(mockItemContext(c),'loop');") {
		t.Errorf("only the loop is entered: %s", text)
	}
}

func TestMock_LoopWithAKindOnTheWalker(t *testing.T) {
	date := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"}
	nodes := append(mockObjectGraph(mockMember{"next?", "root", nil}, mockMember{"at", "date", nil}), date)
	if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
		t.Errorf("want no entry: %s", text)
	}
}
