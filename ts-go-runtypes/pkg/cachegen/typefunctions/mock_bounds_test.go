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

func mockBound(params mockParams, nodes ...*reflection.RunType) []*reflection.RunType {
	name := "formattedArray"
	if root := nodes[0]; root.SubKind == reflection.SubKindSet {
		name = "formattedSet"
	} else if root.SubKind == reflection.SubKindMap {
		name = "formattedMap"
	} else if root.Kind == reflection.KindObjectLiteral || root.Kind == reflection.KindObject || params["closed"] != nil {
		name = "formattedObject"
	}
	nodes[0].FormatAnnotation = &reflection.FormatAnnotation{Name: name, Params: params}
	return mockGraph(nodes...)
}

var mockBoundRows = []struct {
	name  string
	nodes []*reflection.RunType
	// accepts is the test of a value, `@`; draw is the text before the root function.
	accepts, draw string
}{
	{"minItems, maxItems", mockBound(mockParams{"minItems": 1.0, "maxItems": 3.0}, mockArrayOf("root", "boo")),
		"Array.isArray(@)&&@.length>=1&&@.length<=3",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const items0:T_boo[]=[];const n0=v?.length===undefined?Math.max(1,Math.min(3,c.o.arrayLength??" + mockListLength + ")):c.f.length(v,v.length,1,3);const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(mockBooleanOf(item0,v?.items))}return items0};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(Array.isArray(value1)&&value1.length>=1&&value1.length<=3)return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"uniqueItems", mockBound(mockParams{"minItems": 1.0, "uniqueItems": true}, mockArrayOf("root", "boo")),
		"Array.isArray(@)&&@.length>=1&&(given0===undefined||isUnique0(@))",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const items0:T_boo[]=[];const n0=v?.length===undefined?Math.max(1,c.o.arrayLength??" + mockListLength + "):c.f.length(v,v.length,1,Infinity);const item0=mockItemContext(c);const isNew0=mockIsNew();for(let i0=0;items0.length<n0&&i0<n0*32;i0++){const value0=mockBooleanOf(item0,v?.items);if(isNew0(value0))items0.push(value0)}if(v)c.f.reached(v,v.length,items0.length);if(items0.length<1)throw mockSamplingError('Cannot mock a uniqueItems array: the element type cannot produce 1 distinct values. Supply enough distinct values with the `values` option.');return items0};const isUnique0=function(v:T_root){const isNew1=mockIsNew();for(const item1 of v)if(!isNew1(item1))return false;return true};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value2=ask0(call1.f.context(call1.r));if(value2===undefined)return undefined!;if(Array.isArray(value2)&&value2.length>=1&&isUnique0(value2))return value2}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"closed list", mockBound(mockParams{"minItems": 1.0, "closed": []any{"0"}}, mockArrayOf("root", "boo")),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const allowed0=function(k:string){return k==='0'};const ctxFn0=function(c:MockCall,v:V_root|undefined){const items0:T_boo[]=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){if(!allowed0(String(i0))){break}items0.push(mockBooleanOf(item0,v?.items))}if(v)c.f.reached(v,v.length,items0.length);return items0};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.every((key0:string)=>allowed0(key0))};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"tuple min", mockBound(mockParams{"minItems": 2.0}, mockTupleOf("root", "boo", "boo?")...),
		"Array.isArray(@)&&@.length>=2",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);return [mockBooleanOf(slot0,v?.['0']),typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability?undefined:mockBooleanOf(slot1)] as T_root};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(Array.isArray(value1)&&value1.length>=2)return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"tuple max", mockBound(mockParams{"maxItems": 2.0}, mockTupleOf("root", "boo", "...boo", "nul")...),
		"Array.isArray(@)&&@.length<=2",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){" + mockSlots2 + "const slot2=mockSlotContext(c,2);let items0:T_root[number][]=[mockBooleanOf(slot0,v?.['0'])];let rest0:T_root[number][]=[];const n0=" + mockSlotLength + ";const item0=mockItemContext(slot1);for(let i0=0;i0<n0;i0++){rest0.push(mockBooleanOf(item0))}const last0:T_root[number][]=[typeof v?.['2']==='function'?v['2'](slot2.f.context(slot2.r)):null];rest0=rest0.slice(0,Math.max(0,2-items0.length-1));return items0.concat(rest0,last0) as T_root};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(Array.isArray(value1)&&value1.length<=2)return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"tuple unique", mockBound(mockParams{"uniqueItems": true}, mockTupleOf("root", "boo", "boo?")...),
		"Array.isArray(@)&&isUnique0(@)",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);let items0:T_root[number][]=[mockBooleanOf(slot0,v?.['0']),typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability?undefined:mockBooleanOf(slot1)];let held0=1;if(v?.['1']!==undefined&&items0[1]!==undefined)held0=2;const isNew0=mockIsNew();let kept0=held0;for(let i0=0;i0<items0.length;i0++)if(isNew0(items0[i0])&&i0>=held0)kept0=i0+1;items0=items0.slice(0,kept0);return items0 as T_root};const isUnique0=function(v:T_root){const isNew1=mockIsNew();for(const item1 of v)if(!isNew1(item1))return false;return true};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(Array.isArray(value1)&&isUnique0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"Set", mockBound(mockParams{"minItems": 1.0, "maxItems": 2.0}, mockIterableOf("root", reflection.SubKindSet, "boo")...),
		"@ instanceof Set&&@.size>=1&&@.size<=2",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const n0=Math.max(1,Math.min(2,c.o.arrayLength??" + mockListLength + ")),entries0=new Set<T_boo>();const item0=mockItemContext(c);" + mockEntryLoop + "mockBooleanOf(item0,v?.items);if(!entries0.has(key0))entries0.add(key0)}return entries0};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(value1 instanceof Set&&value1.size>=1&&value1.size<=2)return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedSet constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"Map unique", mockBound(mockParams{"uniqueItems": true}, mockIterableOf("root", reflection.SubKindMap, "boo", "nul")...),
		"@ instanceof Map&&(given0===undefined||isUnique0(@))",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){" + mockEntries + "Map<T_boo,T_nul>();const item0=mockItemContext(c);" + mockEntryLoop + "mockBooleanOf(item0,v?.keys);const value0=typeof v?.values==='function'?v.values(item0.f.context(item0.r)):null;if(!entries0.has(key0))entries0.set(key0,value0)}return entries0};const isUnique0=function(v:T_root){const isNew0=mockIsNew();for(const item1 of v)if(!isNew0(item1))return false;return true};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value2=ask0(call1.f.context(call1.r));if(value2===undefined)return undefined!;if(value2 instanceof Map&&isUnique0(value2))return value2}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedMap constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"object max", mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{name: "b", item: "nul"})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const record0:MockMutable<T_root>={a:typeof v?.a==='function'?v.a(c.f.context(c.r)):v?.a===undefined&&mockIsAbsent(c.o,c.r.float(),'a')?undefined:mockBooleanOf(c),b:typeof v?.b==='function'?v.b(c.f.context(c.r)):null} as T_root;let left0=Object.keys(record0).length;if(left0>1&&record0.a===undefined){delete record0.a;left0--}if(left0>1&&record0.a!==undefined&&v?.a===undefined){delete record0.a;left0--}return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length<=1};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"object max, an inherited name", mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "toString?", item: "boo"}, mockMember{name: "b", item: "nul"})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall,v:V_root|undefined){const part0=v&&Object.keys(v).includes('toString')?v.toString:undefined;const record0:MockMutable<T_root>={toString:typeof part0==='function'?part0(c.f.context(c.r)):part0===undefined&&mockIsAbsent(c.o,c.r.float(),'toString')?undefined:mockBooleanOf(c),b:typeof v?.b==='function'?v.b(c.f.context(c.r)):null} as T_root;let left0=Object.keys(record0).length;if(left0>1&&record0.toString===undefined){delete record0.toString;left0--}if(left0>1&&record0.toString!==undefined&&Object.keys(record0).includes('toString')&&part0===undefined){delete record0.toString;left0--}return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length<=1};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"bare object", mockBound(mockParams{"minProperties": 1.0, "maxProperties": 2.0}, &reflection.RunType{ID: "root", Kind: reflection.KindObject}),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const record0:Record<string,unknown>={...c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]!};for(const key0 of Object.keys(record0))if(Object.keys(record0).length>2)delete record0[key0];for(let i0=0;Object.keys(record0).length<1&&i0<1;i0++)record0['key'+i0]=i0;return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length>=1&&keys0.length<=2};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"record min", mockBound(mockParams{"minProperties": 1.0}, append(mockObjectOf("root", mockMember{item: "nul", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const indexed0:Record<string,T_nul>={};for(let round0=0;round0<1||Object.keys(indexed0).length<1&&round0<=32;round0++){const n0=mockInt(c.r,0,round0>0?Math.max(c.o.maxRandomItemsLength??0,1):c.o.maxRandomItemsLength);for(let i0=0;i0<n0;i0++){indexed0['key'+i0]=null}}return indexed0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length>=1};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
	{"record closed", mockBound(mockParams{"closed": []any{"a", "key0"}}, append(mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{item: "nul", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const allowed0=function(k:string){return k==='a'||k==='key0'};const ctxFn0=function(c:MockCall,v:V_root|undefined){const record0:MockMutable<T_root>={a:typeof v?.a==='function'?v.a(c.f.context(c.r)):v?.a===undefined&&mockIsAbsent(c.o,c.r.float(),'a')?undefined:mockBooleanOf(c)} as T_root;const indexed0:Record<string,T_nul>={};" + mockKeyCount + "indexed0['key'+i0]=null};for(const key0 of Object.keys(indexed0))if(!allowed0(key0))delete indexed0[key0];for(const key1 of Object.keys(indexed0))Reflect.set(record0,key1,indexed0[key1]);return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.every((key2:string)=>allowed0(key2))};const answer0=function(ask0:MockAnswer<T_root>,call1:MockCall):T_root{for(let attempt1=0;attempt1<32;attempt1++){const value1=ask0(call1.f.context(call1.r));if(value1===undefined)return undefined!;if(typeof value1==='object'&&value1!==null&&keysFit0(value1))return value1}throw mockSamplingError('Cannot mock a structural format: 32 candidates all failed the formattedObject constraints. Supply its values with the `values` option, so that they satisfy them.')};"},
}

// mockBoundDraw is the text before the root function, its getPureFn lines left out.
func mockBoundDraw(text string) string {
	draw, _, _ := strings.Cut(text, "function HITP_root")
	_, draw, _ = strings.Cut(draw, "{")
	return mockPureFnLine.ReplaceAllString(draw, "")
}

var mockPureFnLine = regexp.MustCompile(`const [\w$]+=utl\.getPureFn[^;]*;`)

func mockBoundName(nodes []*reflection.RunType) string {
	root := nodes[slices.IndexFunc(nodes, func(node *reflection.RunType) bool { return node.ID == "root" })]
	return root.FormatAnnotation.Name
}

const mockBoundRoot = "function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{if(typeof v==='function')return answer0(v,c);for(let attempt0=0;attempt0<32;attempt0++){const call0=mockAttemptContext(c,attempt0)," +
	"given0=call0.f.format?.<T_root>(call0,'root'),@=given0===undefined?ctxFn0(call0,v):given0;if(#)return @}throw mockSamplingError(" +
	"'Cannot mock a structural format: 32 candidates all failed the % constraints. Supply its values with the `values` option, so that they satisfy them.')}"

func TestMock_BoundBodies(t *testing.T) {
	for _, row := range mockBoundRows {
		text := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
		if draw := mockBoundDraw(text); draw != row.draw {
			t.Errorf("%s, the draw:\n got %s\nwant %s", row.name, draw, row.draw)
		}
		value := "value0"
		if !strings.Contains(text, "value0=given0") {
			value = "value1"
		}
		want := strings.NewReplacer("%", mockBoundName(row.nodes), "#", strings.ReplaceAll(row.accepts, "@", value), "@", value).Replace(mockBoundRoot)
		if !strings.Contains(text, "const ctxFn0=function(c:MockCall,v:") {
			want = strings.Replace(want, "ctxFn0(call0,v)", "ctxFn0(call0)", 1)
		}
		if !strings.HasSuffix(text, want) {
			t.Errorf("%s, the loop:\n got %s\nwant %s", row.name, text, want)
		}
	}
}

// TestMock_BoundSuppliedRewrite: only a value the user supplies still needs the rewrite of the strings inside.
func TestMock_BoundSuppliedRewrite(t *testing.T) {
	low := mockFormatted("low", reflection.KindString, "stringFormat", mockParams{"transform": mockParams{"lowercase": true}})
	nodes := mockBound(mockParams{"minItems": 1.0}, mockArrayOf("root", "low"), low)
	text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
	if want := "return given1!==undefined?c.f.rewrite<T_root>(value0,'root'):value0}"; !strings.Contains(text, want) {
		t.Errorf("got %s, want %s in it", text, want)
	}
}

// TestMock_BoundNativeGap: a key that a native program drops is no part of the count there.
func TestMock_BoundNativeGap(t *testing.T) {
	nodes := mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{name: "go", change: mockMethodMember})...)
	for name, opts := range map[string]RenderOpts{
		"plain":   {EmitMode: constants.EmitFunctions},
		"typed":   {EmitMode: constants.EmitTS, Profile: target.TypedOutput()},
		"scriptc": {EmitMode: constants.EmitTS, Profile: scriptcProfile()},
	} {
		if text := mockContainerEntry(t, nodes, opts); text == "" || strings.Contains(text, mockGapCount.what) != (name == "scriptc") {
			t.Errorf("%s: %q", name, text)
		}
	}
}

// TestMock_BoundOverriddenItem: the item runs its own rewrite, the list rewrites only a supplied value.
func TestMock_BoundOverriddenItem(t *testing.T) {
	item := mockObjectOf("item", mockMember{name: "a", item: "boo"})
	item[0].Overrides = map[string]string{overrideOpKeyForTag("fmt"): "abc"}
	nodes := mockBound(mockParams{"minItems": 1.0}, append([]*reflection.RunType{mockArrayOf("root", "item")}, item...)...)
	if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); strings.Count(text, "c.f.rewrite(") != 1 {
		t.Errorf("got %s", text)
	}
}
