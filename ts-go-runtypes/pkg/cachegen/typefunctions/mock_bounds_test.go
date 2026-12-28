package typefunctions

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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
		"const ctxFn0=function(c:MockCall){const items0:T_boo[]=[];const n0=Math.max(1,Math.min(3,c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength)));const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(mockBoolean(item0.r))}return items0};"},
	{"uniqueItems", mockBound(mockParams{"minItems": 1.0, "uniqueItems": true}, mockArrayOf("root", "boo")),
		"Array.isArray(@)&&@.length>=1&&(given0===undefined||isUnique0(@))",
		"const ctxFn0=function(c:MockCall){const items0:T_boo[]=[];const n0=Math.max(1,c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength));const item0=mockItemContext(c);const isNew0=mockIsNew();for(let i0=0;items0.length<n0&&i0<n0*32;i0++){const value0=mockBoolean(item0.r);if(isNew0(value0))items0.push(value0)}if(items0.length<1)throw mockSamplingError('Cannot mock a uniqueItems array: the element type cannot produce 1 distinct values. Supply enough distinct values with a mock hook.');return items0};const isUnique0=function(v:T_root){const isNew1=mockIsNew();for(const item1 of v)if(!isNew1(item1))return false;return true};"},
	{"closed list", mockBound(mockParams{"minItems": 1.0, "closed": []any{"0"}}, mockArrayOf("root", "boo")),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const allowed0=function(k:string){return k==='0'};const ctxFn0=function(c:MockCall){const items0:T_boo[]=[];const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength);const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){if(!allowed0(String(i0))){break}items0.push(mockBoolean(item0.r))}return items0};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.every((key0:string)=>allowed0(key0))};"},
	{"tuple min", mockBound(mockParams{"minItems": 2.0}, mockTupleOf("root", "boo", "boo?")...),
		"Array.isArray(@)&&@.length>=2",
		"const ctxFn0=function(c:MockCall){const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);return [mockBoolean(slot0.r),slot1.r.float()>slot1.o.optionalProbability?undefined:mockBoolean(slot1.r)] as T_root};"},
	{"tuple max", mockBound(mockParams{"maxItems": 2.0}, mockTupleOf("root", "boo", "...boo", "nul")...),
		"Array.isArray(@)&&@.length<=2",
		"const ctxFn0=function(c:MockCall){const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);let items0:T_root[number][]=[mockBoolean(slot0.r)];let rest0:T_root[number][]=[];const n0=mockInt(slot1.r,0,slot1.o.maxRandomItemsLength);const item0=mockItemContext(slot1);for(let i0=0;i0<n0;i0++){rest0.push(mockBoolean(item0.r))}const last0:T_root[number][]=[null];rest0=rest0.slice(0,Math.max(0,2-items0.length-1));return items0.concat(rest0,last0) as T_root};"},
	{"tuple unique", mockBound(mockParams{"uniqueItems": true}, mockTupleOf("root", "boo", "boo?")...),
		"Array.isArray(@)&&isUnique0(@)",
		"const ctxFn0=function(c:MockCall){const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);let items0:T_root[number][]=[mockBoolean(slot0.r),slot1.r.float()>slot1.o.optionalProbability?undefined:mockBoolean(slot1.r)];const isNew0=mockIsNew();let kept0=1;for(let i0=0;i0<items0.length;i0++)if(isNew0(items0[i0])&&i0>=1)kept0=i0+1;items0=items0.slice(0,kept0);return items0 as T_root};const isUnique0=function(v:T_root){const isNew1=mockIsNew();for(const item1 of v)if(!isNew1(item1))return false;return true};"},
	{"Set", mockBound(mockParams{"minItems": 1.0, "maxItems": 2.0}, mockIterableOf("root", reflection.SubKindSet, "boo")...),
		"@ instanceof Set&&@.size>=1&&@.size<=2",
		"const ctxFn0=function(c:MockCall){const n0=Math.max(1,Math.min(2,c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength))),entries0=new Set<T_boo>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=mockBoolean(item0.r);if(!entries0.has(key0))entries0.add(key0)}return entries0};"},
	{"Map unique", mockBound(mockParams{"uniqueItems": true}, mockIterableOf("root", reflection.SubKindMap, "boo", "nul")...),
		"@ instanceof Map&&(given0===undefined||isUnique0(@))",
		"const ctxFn0=function(c:MockCall){const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength),entries0=new Map<T_boo,T_nul>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=mockBoolean(item0.r);const value0=null;if(!entries0.has(key0))entries0.set(key0,value0)}return entries0};const isUnique0=function(v:T_root){const isNew0=mockIsNew();for(const item1 of v)if(!isNew0(item1))return false;return true};"},
	{"object max", mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{name: "b", item: "nul"})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const record0:MockMutable<T_root>={a:c.r.float()>mockPropertyProbability('a',c.o.optionalProbability,c.o.optionalPropertyProbability)?undefined:mockBoolean(c.r),b:null} as T_root;let left0=Object.keys(record0).length;if(left0>1&&record0.a===undefined){delete record0.a;left0--}if(left0>1&&record0.a!==undefined){delete record0.a;left0--}return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length<=1};"},
	{"object max, an inherited name", mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "toString?", item: "boo"}, mockMember{name: "b", item: "nul"})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const record0:MockMutable<T_root>={toString:c.r.float()>mockPropertyProbability('toString',c.o.optionalProbability,c.o.optionalPropertyProbability)?undefined:mockBoolean(c.r),b:null} as T_root;let left0=Object.keys(record0).length;if(left0>1&&record0.toString===undefined){delete record0.toString;left0--}if(left0>1&&record0.toString!==undefined&&Object.keys(record0).includes('toString')){delete record0.toString;left0--}return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length<=1};"},
	{"bare object", mockBound(mockParams{"minProperties": 1.0, "maxProperties": 2.0}, &reflection.RunType{ID: "root", Kind: reflection.KindObject}),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const record0:Record<string,unknown>={...c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]!};for(const key0 of Object.keys(record0))if(Object.keys(record0).length>2)delete record0[key0];for(let i0=0;Object.keys(record0).length<1&&i0<1;i0++)record0['key'+i0]=i0;return record0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length>=1&&keys0.length<=2};"},
	{"record min", mockBound(mockParams{"minProperties": 1.0}, append(mockObjectOf("root", mockMember{item: "nul", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const ctxFn0=function(c:MockCall){const indexed0:Record<string,T_nul>={};for(let round0=0;round0<1||Object.keys(indexed0).length<1&&round0<=32;round0++){const n0=mockInt(c.r,0,round0>0?Math.max(c.o.maxRandomItemsLength??0,1):c.o.maxRandomItemsLength);for(let i0=0;i0<n0;i0++){indexed0['key'+i0]=null}}return indexed0 as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.length>=1};"},
	{"record closed", mockBound(mockParams{"closed": []any{"a", "key0"}}, append(mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{item: "nul", change: mockIndexed("str")}), &reflection.RunType{ID: "str", Kind: reflection.KindString})...),
		"typeof @==='object'&&@!==null&&keysFit0(@)",
		"const allowed0=function(k:string){return k==='a'||k==='key0'};const ctxFn0=function(c:MockCall){const record0:MockMutable<T_root>={a:c.r.float()>mockPropertyProbability('a',c.o.optionalProbability,c.o.optionalPropertyProbability)?undefined:mockBoolean(c.r)} as T_root;const indexed0:Record<string,T_nul>={};const n0=mockInt(c.r,0,c.o.maxRandomItemsLength);for(let i0=0;i0<n0;i0++){indexed0['key'+i0]=null};for(const key0 of Object.keys(indexed0))if(!allowed0(key0))delete indexed0[key0];return {...record0,...indexed0} as T_root};const keysFit0=function(v:T_root){const keys0=Object.keys(v);return keys0.every((key1:string)=>allowed0(key1))};"},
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

const mockBoundRoot = "function HITP_root(c:MockCall):T_root{for(let attempt0=0;attempt0<32;attempt0++){const call0=mockAttemptContext(c,attempt0)," +
	"given0=call0.f.format?.<T_root>(call0,'root'),@=given0===undefined?ctxFn0(call0):given0;if(#)return @}throw mockSamplingError(" +
	"'Cannot mock a structural format: 32 candidates all failed the % constraints. Supply its values with a mock hook that satisfies them.')}"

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

// TestMock_BoundWithKeyRules: a count beside `contains`, `patternProperties` or `propertyNames` has no code.
func TestMock_BoundWithKeyRules(t *testing.T) {
	for name, add := range map[string]func(node *reflection.RunType){
		"contains": func(node *reflection.RunType) { node.Contains = []*reflection.ContainsCheck{{Child: makeRef("boo")}} },
		"patternProperties": func(node *reflection.RunType) {
			node.PatternProps = []*reflection.PatternPropCheck{{Value: makeRef("boo")}}
		},
		"propertyNames": func(node *reflection.RunType) { node.PropNames = []*reflection.RunType{makeRef("boo")} },
	} {
		array := mockBound(mockParams{"maxItems": 2.0}, mockArrayOf("root", "boo"))
		object := mockBound(mockParams{"maxProperties": 2.0}, mockObjectOf("root", mockMember{name: "a?", item: "boo"})...)
		for _, nodes := range [][]*reflection.RunType{array, object} {
			add(nodes[slices.IndexFunc(nodes, func(node *reflection.RunType) bool { return node.ID == "root" })])
			if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
				t.Errorf("%s: %s", name, text)
			}
		}
	}
}

// TestMock_BoundOnTheWalker: an override of a part, or a key a native program cannot hold.
func TestMock_BoundOnTheWalker(t *testing.T) {
	item := mockObjectOf("item", mockMember{name: "a", item: "boo"})
	item[0].Overrides = map[string]string{overrideOpKeyForTag("fmt"): "abc"}
	overridden := mockBound(mockParams{"minItems": 1.0}, append([]*reflection.RunType{mockArrayOf("root", "item")}, item...)...)
	withMethod := mockBound(mockParams{"maxProperties": 1.0}, mockObjectOf("root", mockMember{name: "a?", item: "boo"}, mockMember{name: "go", change: mockMethodMember})...)
	plain, typed := RenderOpts{EmitMode: constants.EmitFunctions}, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		opts  RenderOpts
		want  bool
	}{
		{"an overridden item", overridden, plain, false},
		{"a method, JavaScript", withMethod, plain, true},
		{"a method, TypeScript", withMethod, typed, false},
	} {
		if text := mockContainerEntry(t, row.nodes, row.opts); (text != "") != row.want {
			t.Errorf("%s: generated %v, want %v", row.name, text != "", row.want)
		}
	}
}
