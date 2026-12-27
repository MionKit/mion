package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

const (
	mockEnterRoot = "c=c.visit?c:mockEnter(c,'root');"
	mockNestRoot  = "=function(%){const @=mockEnter(%,'root');return @.pastLimit?#:HITP_root(@)};"
)

func mockNested(name, from, to, pastLimit string) string {
	return "const " + name + strings.NewReplacer("%", from, "@", to, "#", pastLimit).Replace(mockNestRoot)
}

// mockLoopRows: a place that takes no `undefined` throws past the limit.
var mockLoopRows = []struct {
	name         string
	nodes        []*reflection.RunType
	plain, typed string
}{
	{"type T = T[]", mockGraph(mockArrayOf("root", "root")),
		"function HITP_root(c){" + mockEnterRoot + "const items0=[];const n0=c.o.arrayLength??" + mockListLength +
			";const item0=mockEnter(mockItemContext(c),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}return items0}",
		"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "const items0:T_root[]=[];const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength);const item0=mockEnter(mockItemContext(c),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}return items0}"},
	{"{n: boolean; next?: T}", mockObjectGraph(mockMember{"n", "boo", nil}, mockMember{"next?", "root", nil}),
		mockNested("ctxFn0", "call0", "call1", "undefined") +
			"const ctxFn1=function(c){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('next',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn0(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({n:mockBoolean(c.r),next:ctxFn1(c)})}",
		"const ctxFn0=function(call0:MockCall){const call1=mockEnter(call0,'root');return call1.pastLimit?undefined:HITP_root(call1)};" +
			"const ctxFn1=function(c:MockCall){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('next',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn0(call0)};" +
			"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "return ({n:mockBoolean(c.r),next:ctxFn1(c)} as T_root)}"},
	{"{next: T}", mockObjectGraph(mockMember{"next", "root", nil}),
		mockNested("ctxFn0", "call0", "call1", "mockPastLimit(call1.o)") + "const ctxFn1=function(c){const call0=mockEnter(c,'aroot');return ctxFn0(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({next:ctxFn1(c)})}",
		"const ctxFn0=function(call0:MockCall){const call1=mockEnter(call0,'root');return call1.pastLimit?mockPastLimit(call1.o):HITP_root(call1)};" +
			"const ctxFn1=function(c:MockCall){const call0=mockEnter(c,'aroot');return ctxFn0(call0)};" +
			"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "return ({next:ctxFn1(c)})}"},
	{"{next: T | undefined}", append(mockObjectGraph(mockMember{"next", "uni", nil}), mockUnionOf("uni", "root", "und"), &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}),
		"const ctxFn1=function(call1){let call2=call1;for(;;){const arm0=mockLoopArm(call2,2,1);" +
			"try{switch(arm0){case 0:return ctxFn0(call2);default:return undefined}}catch(e){call2=mockLoopRetry(call2,e,arm0,1)}}};" +
			"const ctxFn2=function(call0){const call1=mockEnter(call0,'uni');return call1.pastLimit?undefined:ctxFn1(call1)};" +
			"const ctxFn3=function(c){const call0=mockEnter(c,'aroot');return ctxFn2(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({next:ctxFn3(c)})}",
		"const ctxFn1=function(call1:MockCall){let call2=call1;for(;;){const arm0=mockLoopArm(call2,2,1);" +
			"try{switch(arm0){case 0:return ctxFn0(call2);default:return undefined}}catch(e){call2=mockLoopRetry(call2,e,arm0,1)}}};" +
			"const ctxFn2=function(call0:MockCall){const call1=mockEnter(call0,'uni');return call1.pastLimit?undefined:ctxFn1(call1)};" +
			"const ctxFn3=function(c:MockCall){const call0=mockEnter(c,'aroot');return ctxFn2(call0)};" +
			"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "return ({next:ctxFn3(c)})}"},
	// `flags` is on no loop: it takes the root's context as it is.
	{"{flags: boolean[]; box?: {back?: T}}", append(mockObjectGraph(mockMember{"flags", "arr", nil}, mockMember{"box?", "in", nil}),
		append(mockObjectOf("in", mockMember{"back?", "root", nil}), mockArrayOf("arr", "boo"))...),
		mockNested("ctxFn1", "call2", "call3", "undefined") +
			"const ctxFn2=function(call1){const call2=mockEnter(call1,'ain');return call2.r.float()>mockPropertyProbability('back',call2.o.optionalProbability,call2.o.optionalPropertyProbability)?undefined:ctxFn1(call2)};" +
			"const ctxFn3=function(call0){const call1=mockEnter(call0,'in');return call1.pastLimit?undefined:({back:ctxFn2(call1)})};" +
			"const ctxFn4=function(c){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('box',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn3(call0)};" +
			"function HITP_root(c){" + mockEnterRoot + "return ({flags:ctxFn0(c),box:ctxFn4(c)})}",
		"const ctxFn1=function(call2:MockCall){const call3=mockEnter(call2,'root');return call3.pastLimit?undefined:HITP_root(call3)};" +
			"const ctxFn2=function(call1:MockCall){const call2=mockEnter(call1,'ain');return call2.r.float()>mockPropertyProbability('back',call2.o.optionalProbability,call2.o.optionalPropertyProbability)?undefined:ctxFn1(call2)};" +
			"const ctxFn3=function(call0:MockCall){const call1=mockEnter(call0,'in');return call1.pastLimit?undefined:({back:ctxFn2(call1)} as T_in)};" +
			"const ctxFn4=function(c:MockCall){const call0=mockEnter(c,'broot');return call0.r.float()>mockPropertyProbability('box',call0.o.optionalProbability,call0.o.optionalPropertyProbability)?undefined:ctxFn3(call0)};" +
			"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "return ({flags:ctxFn0(c),box:ctxFn4(c)} as T_root)}"},
	{"[boolean, T?]", mockGraph(mockTupleOf("root", "boo", "root?")...),
		mockNested("ctxFn0", "slot1", "call0", "undefined") +
			"function HITP_root(c){" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');" +
			"return [mockBoolean(slot0.r),slot1.pastLimit?undefined:slot1.r.float()>slot1.o.optionalProbability?undefined:ctxFn0(slot1)]}",
		"const ctxFn0=function(slot1:MockCall){const call0=mockEnter(slot1,'root');return call0.pastLimit?undefined:HITP_root(call0)};" +
			"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');return [mockBoolean(slot0.r),slot1.pastLimit?undefined:slot1.r.float()>slot1.o.optionalProbability?undefined:ctxFn0(slot1)] as T_root}"},
	{"[boolean, ...T[], null]", mockGraph(mockTupleOf("root", "boo", "...root", "nul")...),
		"function HITP_root(c){" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');" +
			"const items0=[mockBoolean(slot0.r)];if(slot1.pastLimit)items0.push(mockPastLimit(slot1.o));else{const n0=" + mockSlotLength +
			";const item0=mockEnter(mockItemContext(slot1),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}}items0.push(null);return items0}",
		"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');const items0:T_root[number][]=[mockBoolean(slot0.r)];if(slot1.pastLimit)items0.push(mockPastLimit(slot1.o));else{const n0=mockInt(slot1.r,0,slot1.o.maxRandomItemsLength);const item0=mockEnter(mockItemContext(slot1),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}}items0.push(null);return items0 as T_root}"},
	{"{next: T} | boolean", mockGraph(append(mockObjectOf("obj", mockMember{"next", "root", nil}), mockUnionOf("root", "obj", "boo"))...),
		"function HITP_root(c){" + mockEnterRoot + "let call0=c;for(;;){const arm0=mockLoopArm(call0,2,1);" +
			"try{switch(arm0){case 0:return ctxFn2(call0);default:return mockBoolean(call0.r)}}catch(e){call0=mockLoopRetry(call0,e,arm0,1)}}}",
		"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "let call0=c;for(;;){const arm0=mockLoopArm(call0,2,1);" +
			"try{switch(arm0){case 0:return ctxFn2(call0);default:return mockBoolean(call0.r)}}catch(e){call0=mockLoopRetry(call0,e,arm0,1)}}}"},
	{"{[key: string]: T}", mockObjectGraph(mockMember{"[key]", "root", mockIndexed("str")}),
		"function HITP_root(c){" + mockEnterRoot + "const record0={};const call0=mockEnter(c,'aroot');const n0=mockInt(call0.r,0,call0.o.maxRandomItemsLength);" +
			"const item0=mockEnter(mockItemContext(call0),'root');for(let i0=0;i0<n0;i0++){record0['key'+i0]=item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0)}return record0}",
		"function HITP_root(c:MockCall):T_root{" + mockEnterRoot + "const record0:T_root={};const call0=mockEnter(c,'aroot');const n0=mockInt(call0.r,0,call0.o.maxRandomItemsLength);const item0=mockEnter(mockItemContext(call0),'root');for(let i0=0;i0<n0;i0++){record0['key'+i0]=item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0)}return record0}"},
}

// TestMock_LoopBodies: one visit per node on the loop, none for others. The text starts after the last pure function.
func TestMock_LoopBodies(t *testing.T) {
	body := func(nodes []*reflection.RunType, opts RenderOpts) string {
		text := mockContainerEntry(t, nodes, opts)
		_, text, _ = strings.Cut(text[strings.LastIndex(text, "utl.getPureFn"):], ";")
		return text
	}
	for _, row := range mockLoopRows {
		if got := body(row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); got != row.plain {
			t.Errorf("%s, plain:\n got %s\nwant %s", row.name, got, row.plain)
		}
		for name, profile := range map[string]target.Profile{"node": {}, "scriptc": scriptcProfile()} {
			typed := body(row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if untypedWord.MatchString(typed) {
				t.Errorf("%s, %s is untyped: %s", row.name, name, typed)
			}
			if typed != row.typed {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, name, typed, row.typed)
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
	email := &reflection.RunType{ID: "fmt", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "email"}}
	nodes := append(mockObjectGraph(mockMember{"next?", "root", nil}, mockMember{"at", "fmt", nil}), email)
	if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
		t.Errorf("want no entry: %s", text)
	}
}
