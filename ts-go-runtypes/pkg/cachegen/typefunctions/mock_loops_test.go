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
		"function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockEnter(mockItemContext(c),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit&&v?.items===undefined?mockPastLimit(item0.o):HITP_root(item0,v?.items))}return items0}",
		"function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));const items0:T_root[]=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockEnter(mockItemContext(c),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit&&v?.items===undefined?mockPastLimit(item0.o):HITP_root(item0,v?.items))}return items0}"},
	{"{n: boolean; next?: T}", mockObjectGraph(mockMember{"n", "boo", nil}, mockMember{"next?", "root", nil}),
		"const ctxFn0=function(call0,part1){const call1=mockEnter(call0,'root');return call1.pastLimit&&part1===undefined?undefined:HITP_root(call1,part1)};const ctxFn1=function(c,part0){const call0=mockEnter(c,'broot');return call0.pastLimit&&part0===undefined?undefined:typeof part0==='function'?part0(call0.f.context(call0.r)):part0===undefined&&mockIsAbsent(call0.o,call0.r.float(),'next')?undefined:ctxFn0(call0,part0)};function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({n:mockBooleanOf(c,v?.n),next:ctxFn1(c,v?.next)})}",
		"const ctxFn0=function(call0:MockCall,part1:V_root|undefined){const call1=mockEnter(call0,'root');return call1.pastLimit&&part1===undefined?undefined:HITP_root(call1,part1)};const ctxFn1=function(c:MockCall,part0:MockAnswer<T_root|undefined>|V_root|undefined){const call0=mockEnter(c,'broot');return call0.pastLimit&&part0===undefined?undefined:typeof part0==='function'?part0(call0.f.context(call0.r)):part0===undefined&&mockIsAbsent(call0.o,call0.r.float(),'next')?undefined:ctxFn0(call0,part0)};function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({n:mockBooleanOf(c,v?.n),next:ctxFn1(c,v?.next)} as T_root)}"},
	{"{next: T}", mockObjectGraph(mockMember{"next", "root", nil}),
		"const ctxFn0=function(call0,part1){const call1=mockEnter(call0,'root');return call1.pastLimit&&part1===undefined?mockPastLimit(call1.o):HITP_root(call1,part1)};const ctxFn1=function(c,part0){const call0=mockEnter(c,'aroot');return call0.pastLimit&&part0===undefined?mockPastLimit(call0.o):ctxFn0(call0,part0)};function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({next:ctxFn1(c,v?.next)})}",
		"const ctxFn0=function(call0:MockCall,part1:MockAnswer<T_root>|V_root|undefined){const call1=mockEnter(call0,'root');return call1.pastLimit&&part1===undefined?mockPastLimit(call1.o):HITP_root(call1,part1)};const ctxFn1=function(c:MockCall,part0:MockAnswer<T_root>|V_root|undefined){const call0=mockEnter(c,'aroot');return call0.pastLimit&&part0===undefined?mockPastLimit(call0.o):ctxFn0(call0,part0)};function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({next:ctxFn1(c,v?.next)})}"},
	{"{next: T | undefined}", append(mockObjectGraph(mockMember{"next", "uni", nil}), mockUnionOf("uni", "root", "und"), &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}),
		"const ctxFn3=function(c,part0){const call0=mockEnter(c,'aroot');return call0.pastLimit&&part0===undefined?mockPastLimit(call0.o):ctxFn2(call0,part0)};function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({next:ctxFn3(c,v?.next)})}",
		"const ctxFn3=function(c:MockCall,part0:MockAnswer<T_uni>|V_uni|undefined){const call0=mockEnter(c,'aroot');return call0.pastLimit&&part0===undefined?mockPastLimit(call0.o):ctxFn2(call0,part0)};function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({next:ctxFn3(c,v?.next)})}"},
	// `flags` is on no loop: it takes the root's context as it is.
	{"{flags: boolean[]; box?: {back?: T}}", append(mockObjectGraph(mockMember{"flags", "arr", nil}, mockMember{"box?", "in", nil}),
		append(mockObjectOf("in", mockMember{"back?", "root", nil}), mockArrayOf("arr", "boo"))...),
		"const ctxFn1=function(call2,part3){const call3=mockEnter(call2,'root');return call3.pastLimit&&part3===undefined?undefined:HITP_root(call3,part3)};const ctxFn2=function(call1,part2){const call2=mockEnter(call1,'ain');return call2.pastLimit&&part2===undefined?undefined:typeof part2==='function'?part2(call2.f.context(call2.r)):part2===undefined&&mockIsAbsent(call2.o,call2.r.float(),'back')?undefined:ctxFn1(call2,part2)};const ctxFn3=function(call1,v){return ({back:ctxFn2(call1,v?.back)})};const ctxFn4=function(call0,part1){const call1=mockEnter(call0,'in');return call1.pastLimit&&part1===undefined?undefined:ctxFn3(call1,part1)};const ctxFn5=function(c,part0){const call0=mockEnter(c,'broot');return call0.pastLimit&&part0===undefined?undefined:typeof part0==='function'?part0(call0.f.context(call0.r)):part0===undefined&&mockIsAbsent(call0.o,call0.r.float(),'box')?undefined:ctxFn4(call0,part0)};function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({flags:ctxFn0(c,v?.flags),box:ctxFn5(c,v?.box)})}",
		"const ctxFn1=function(call2:MockCall,part3:V_root|undefined){const call3=mockEnter(call2,'root');return call3.pastLimit&&part3===undefined?undefined:HITP_root(call3,part3)};const ctxFn2=function(call1:MockCall,part2:MockAnswer<T_root|undefined>|V_root|undefined){const call2=mockEnter(call1,'ain');return call2.pastLimit&&part2===undefined?undefined:typeof part2==='function'?part2(call2.f.context(call2.r)):part2===undefined&&mockIsAbsent(call2.o,call2.r.float(),'back')?undefined:ctxFn1(call2,part2)};const ctxFn3=function(call1:MockCall,v:V_in|undefined):T_in{return ({back:ctxFn2(call1,v?.back)} as T_in)};const ctxFn4=function(call0:MockCall,part1:V_in|undefined){const call1=mockEnter(call0,'in');return call1.pastLimit&&part1===undefined?undefined:ctxFn3(call1,part1)};const ctxFn5=function(c:MockCall,part0:MockAnswer<T_in|undefined>|V_in|undefined){const call0=mockEnter(c,'broot');return call0.pastLimit&&part0===undefined?undefined:typeof part0==='function'?part0(call0.f.context(call0.r)):part0===undefined&&mockIsAbsent(call0.o,call0.r.float(),'box')?undefined:ctxFn4(call0,part0)};function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));return ({flags:ctxFn0(c,v?.flags),box:ctxFn5(c,v?.box)} as T_root)}"},
	{"[boolean, T?]", mockGraph(mockTupleOf("root", "boo", "root?")...),
		"const ctxFn0=function(slot1,part0){const call0=mockEnter(slot1,'root');return call0.pastLimit&&part0===undefined?undefined:HITP_root(call0,part0)};function HITP_root(c,v){" + mockEnterRoot + mockAnswerBody + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');return [mockBooleanOf(slot0,v?.['0']),slot1.pastLimit&&v?.['1']===undefined?undefined:typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability?undefined:ctxFn0(slot1,v?.['1'])]}",
		"const ctxFn0=function(slot1:MockCall,part0:V_root|undefined){const call0=mockEnter(slot1,'root');return call0.pastLimit&&part0===undefined?undefined:HITP_root(call0,part0)};function HITP_root" + mockTypedParams + ":T_root{" + mockEnterRoot + mockAnswerBody + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');return [mockBooleanOf(slot0,v?.['0']),slot1.pastLimit&&v?.['1']===undefined?undefined:typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability?undefined:ctxFn0(slot1,v?.['1'])] as T_root}"},
	{"[boolean, ...T[], null]", mockGraph(mockTupleOf("root", "boo", "...root", "nul")...),
		"function HITP_root(c,v){" + mockEnterRoot + mockAnswerBody + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');const slot2=mockSlotContext(c,2);const items0=[mockBooleanOf(slot0,v?.['0'])];if(slot1.pastLimit)items0.push(mockPastLimit(slot1.o));else{const n0=" + mockSlotLength + ";const item0=mockEnter(mockItemContext(slot1),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}}items0.push(typeof v?.['2']==='function'?v['2'](slot2.f.context(slot2.r)):null);return items0}",
		"function HITP_root" + mockTypedParams + ":T_root{" + mockEnterRoot + mockAnswerBody + "const slot0=mockSlotContext(c,0);const slot1=mockEnter(mockSlotContext(c,1),'broot');const slot2=mockSlotContext(c,2);const items0:T_root[number][]=[mockBooleanOf(slot0,v?.['0'])];if(slot1.pastLimit)items0.push(mockPastLimit(slot1.o));else{const n0=" + mockSlotLength + ";const item0=mockEnter(mockItemContext(slot1),'root');for(let i0=0;i0<n0;i0++){items0.push(item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0))}}items0.push(typeof v?.['2']==='function'?v['2'](slot2.f.context(slot2.r)):null);return items0 as T_root}"},
	{"{next: T} | boolean", mockGraph(append(mockObjectOf("obj", mockMember{"next", "root", nil}), mockUnionOf("root", "obj", "boo"))...),
		"function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,2,1);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn2(call0);default:return mockBooleanOf(call0)}}catch(e){at0=mockUnionNext(at0,e)}}}",
		"function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,2,1);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn2(call0);default:return mockBooleanOf(call0)}}catch(e){at0=mockUnionNext(at0,e)}}}"},
	{"{next: T} | boolean | string: two arms on no loop", mockGraph(append(mockObjectOf("obj", mockMember{"next", "root", nil}), mockUnionOf("root", "obj", "boo", "str"), mkStr())...),
		"function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,3,1,-1,free0);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn2(call0);case 1:return mockBooleanOf(call0);default:return mockStringOf(call0)}}catch(e){at0=mockUnionNext(at0,e)}}}",
		"function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,3,1,-1,free0);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn2(call0);case 1:return mockBooleanOf(call0);default:return mockStringOf(call0)}}catch(e){at0=mockUnionNext(at0,e)}}}"},
	{"T[] | null | undefined: `values` can name the list", mockGraph(mockArrayOf("arr", "root"), mockUnionOf("root", "arr", "nul", "und"), &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}),
		"function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,3,2,v===undefined?-1:0,free0);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn1(call0,v);case 1:return null;default:return undefined}}catch(e){at0=mockUnionNext(at0,e)}}}",
		"function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));let at0=mockUnionStart(c,3,2,v===undefined?-1:0,free0);for(;;){const call0=at0.call;try{switch(at0.arm){case 0:return ctxFn1(call0,v);case 1:return null;default:return undefined}}catch(e){at0=mockUnionNext(at0,e)}}}"},
	{"{[key: string]: T}", mockObjectGraph(mockMember{"[key]", "root", mockIndexed("str")}),
		"function HITP_root(c,v){" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));const record0={};const call0=mockEnter(c,'aroot');const n0=mockInt(call0.r,0,call0.o.maxRandomItemsLength);const item0=mockEnter(mockItemContext(call0),'root');for(let i0=0;i0<n0;i0++){record0['key'+i0]=item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0)}return record0}",
		"function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + mockEnterRoot + "if(typeof v==='function')return v(c.f.context(c.r));const record0:T_root={};const call0=mockEnter(c,'aroot');const n0=mockInt(call0.r,0,call0.o.maxRandomItemsLength);const item0=mockEnter(mockItemContext(call0),'root');for(let i0=0;i0<n0;i0++){record0['key'+i0]=item0.pastLimit?mockPastLimit(item0.o):HITP_root(item0)}return record0}"},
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
		for name, profile := range map[string]target.Profile{"typed": target.TypedOutput(), "scriptc": scriptcProfile()} {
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

func TestMock_LoopWithoutCode(t *testing.T) {
	date := mockCodeless()
	nodes := append(mockObjectGraph(mockMember{"next?", "root", nil}, mockMember{"at", "fmt", nil}), date)
	checkMockCodeless(t, map[string][]*reflection.RunType{"a loop": nodes})
}
