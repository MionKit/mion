package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

func mockClassOf(id string, subKind reflection.ReflectionSubKind, name string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: subKind, TypeName: name}
}

func mockIterableOf(id string, subKind reflection.ReflectionSubKind, items ...string) []*reflection.RunType {
	iterable := mockClassOf(id, subKind, "")
	nodes := []*reflection.RunType{iterable}
	for i, item := range items {
		wrapper := &reflection.RunType{ID: string(rune('p'+i)) + id, Kind: reflection.KindParameter, Child: makeRef(item)}
		iterable.Arguments = append(iterable.Arguments, makeRef(wrapper.ID))
		nodes = append(nodes, wrapper)
	}
	return nodes
}

func mockUserClassOf(id, name string, members ...mockMember) []*reflection.RunType {
	nodes := mockObjectOf(id, members...)
	nodes[0].Kind, nodes[0].TypeName = reflection.KindClass, name
	return nodes
}

func mockPromiseOf(id, child string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindPromise, Child: makeRef(child)}
}

func mockSymbolLiteral(id, description string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindLiteral, Flags: []string{"symbol"}, Literal: map[string]any{"symbol": description}}
}

func mockNativesGraph(nodes ...*reflection.RunType) []*reflection.RunType {
	return mockGraph(append(nodes, mkStr(), &reflection.RunType{ID: "und", Kind: reflection.KindUndefined},
		mkFn(), mkRegexp(), &reflection.RunType{ID: "voi", Kind: reflection.KindVoid},
		mockClassOf("buf", reflection.SubKindNonSerializable, "ArrayBuffer"))...)
}

const (
	mockTemporalReady = "mockNeedsTemporal(globalThis.Temporal);return globalThis.Temporal."
	mockEntries       = "const n0=c.o.arrayLength??" + mockListLength + ",entries0=new "
	mockEntryLoop     = "for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0="
	mockText          = "mockStringOf(item0)"
	mockBufferRefused = "if(!c.o.nonDataTypes)throw new Error('Mock is disabled for non-serializable types.');return "
)

// TestMock_EveryClassSubKindHasARow pins each class sub kind; "" is one no mock starts from.
func TestMock_EveryClassSubKindHasARow(t *testing.T) {
	rows := map[reflection.ReflectionSubKind]string{
		reflection.SubKindNone:                   "return ({})",
		reflection.SubKindMapKey:                 "",
		reflection.SubKindMapValue:               "",
		reflection.SubKindSetItem:                "",
		reflection.SubKindDate:                   "return mockDateOf(c,v)",
		reflection.SubKindMap:                    "return new Map()",
		reflection.SubKindSet:                    "return new Set()",
		reflection.SubKindNonSerializable:        mockBufferRefused + "new Uint8Array([1,2,3])",
		reflection.SubKindUrl:                    "return new URL('https://example.com')",
		reflection.SubKindTemporalInstant:        mockTemporalReady + "Instant.fromEpochMilliseconds(mockInt(c.r,0,4102444800000))",
		reflection.SubKindTemporalZonedDateTime:  mockTemporalReady + "ZonedDateTime.from(mockDateText(c.r)+'T'+mockTimeText(c.r)+'[UTC]')",
		reflection.SubKindTemporalPlainDate:      mockTemporalReady + "PlainDate.from(mockDateText(c.r))",
		reflection.SubKindTemporalPlainTime:      mockTemporalReady + "PlainTime.from(mockTimeText(c.r))",
		reflection.SubKindTemporalPlainDateTime:  mockTemporalReady + "PlainDateTime.from(mockDateText(c.r)+'T'+mockTimeText(c.r))",
		reflection.SubKindTemporalPlainYearMonth: mockTemporalReady + "PlainYearMonth.from(mockDateText(c.r).slice(0,7))",
		reflection.SubKindTemporalPlainMonthDay:  mockTemporalReady + "PlainMonthDay.from(mockDateText(c.r).slice(5))",
		reflection.SubKindTemporalDuration:       mockTemporalReady + "Duration.from(mockDurationText(c.r))",
	}
	// Past the last sub kind.
	for subKind := reflection.SubKindNone; subKind < 3000; subKind++ {
		want, hasRow := rows[subKind]
		hasCase := !hasPanic(func() {
			ctx := &EmitContext{walker: &Walker{}, accessor: codenode.Argument("c")}
			mockClass(&reflection.RunType{ID: "n", Kind: reflection.KindClass, SubKind: subKind}, ctx)
		})
		if hasCase != hasRow {
			t.Errorf("sub kind %d: a case in mockClass %v, a row here %v", subKind, hasCase, hasRow)
		}
		if !hasCase || !hasRow {
			continue
		}
		if want != "" {
			want = "(c){" + want + "}"
		}
		if got := mockRootBody(t, mockGraph(mockClassOf("root", subKind, "")), RenderOpts{EmitMode: constants.EmitFunctions}); got != want {
			t.Errorf("sub kind %d:\n got %s\nwant %s", subKind, got, want)
		}
	}
}

func mockGapText(place string, gap mockGap) string {
	return "throw mockSamplingError('Cannot mock `" + place + "` in a native program, which cannot hold " + gap.what + ". " + gap.wayOut + "')"
}

// TestMock_NativeBodies: "" in typed is the plain body, in scriptc the typed one.
func TestMock_NativeBodies(t *testing.T) {
	const reject = "if(c.o.promiseReject)return reject(c.o.promiseReject);try{resolve("
	const settled = ")}catch(e){reject(e)}};if(wait0>0)setTimeout(settle,wait0);else settle()});return promise0"
	// A loop is refused by the caller, not by a promise nobody holds yet.
	const loopStart = "c=c.visit?c:mockEnter(c,'root');const wait0=c.o.promiseTimeOut||0;"
	const refusedAtOnce = "if(wait0>0&&!c.o.promiseReject)mockPastLimit(c.o);"
	const loopPlain = "const inner0=wait0>0?{...c,itemLevel:0}:c;let pastLimit0;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "ctxFn2(inner0))}catch(e){if(wait0<=0&&e instanceof Error&&e.name==='MockRecursionError')pastLimit0=e;else reject(e)}};if(wait0>0)setTimeout(settle,wait0);else settle()});if(pastLimit0)throw pastLimit0;return promise0"
	loopTyped := strings.NewReplacer("let pastLimit0", "let pastLimit0:Error|undefined", "new Promise(", "new Promise<unknown>(").Replace(loopPlain) + " as T_root"
	for _, row := range []struct {
		name                  string
		nodes                 []*reflection.RunType
		plain, typed, scriptc string
	}{
		{"Map<string, boolean>", mockNativesGraph(mockIterableOf("root", reflection.SubKindMap, "str", "boo")...),
			mockEntries + "Map();const item0=mockItemContext(c);" + mockEntryLoop + "mockStringOf(item0,v?.keys);const value0=mockBooleanOf(item0,v?.values);if(!entries0.has(key0))entries0.set(key0,value0)}return entries0",
			mockEntries + "Map<T_str,T_boo>();const item0=mockItemContext(c);" + mockEntryLoop + "mockStringOf(item0,v?.keys);const value0=mockBooleanOf(item0,v?.values);if(!entries0.has(key0))entries0.set(key0,value0)}return entries0", ""},
		{"Set<string>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "str")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "mockStringOf(item0,v?.items);if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockEntries + "Set<T_str>();const item0=mockItemContext(c);" + mockEntryLoop + "mockStringOf(item0,v?.items);if(!entries0.has(key0))entries0.add(key0)}return entries0", ""},
		{"Set<null>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "nul")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.items==='function'?v.items(item0.f.context(item0.r)):null;if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockEntries + "Set<T_nul>();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.items==='function'?v.items(item0.f.context(item0.r)):null;if(!entries0.has(key0))entries0.add(key0)}return entries0", ""},
		{"Set<never>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "nvr")...),
			"c.o.arrayLength??" + mockListLength + ";return new Set()", "c.o.arrayLength??" + mockListLength + ";return new Set<T_nvr>()", ""},
		{"Set<undefined>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "und")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.items==='function'?v.items(item0.f.context(item0.r)):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0", "const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength),entries0=new Set<T_und>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=typeof v?.items==='function'?v.items(item0.f.context(item0.r)):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockGapText("set<undefined>", mockGapKey)},
		{"Set<RegExp>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "re")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.items==='function'?v.items(item0.f.context(item0.r)):item0.o.nonDataTypes?mockRegExp(item0.r,item0.o.regexpList??item0.d.regexpList):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0", "const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength),entries0=new Set<T_re>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=typeof v?.items==='function'?v.items(item0.f.context(item0.r)):(item0.o.nonDataTypes?mockRegExp(item0.r,item0.o.regexpList??item0.d.regexpList):undefined) as object|undefined as T_re;if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockGapText("set<regexp>", mockGapKey)},
		{"Set<void>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "voi")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.items==='function'?v.items(item0.f.context(item0.r)):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0", "const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength),entries0=new Set<T_voi>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=typeof v?.items==='function'?v.items(item0.f.context(item0.r)):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockGapText("set<void>", mockGapKey)},
		{"Map<undefined, null>", mockNativesGraph(mockIterableOf("root", reflection.SubKindMap, "und", "nul")...),
			mockEntries + "Map();const item0=mockItemContext(c);" + mockEntryLoop + "typeof v?.keys==='function'?v.keys(item0.f.context(item0.r)):undefined;const value0=typeof v?.values==='function'?v.values(item0.f.context(item0.r)):null;if(!entries0.has(key0))entries0.set(key0,value0)}return entries0", "const n0=c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength),entries0=new Map<T_und,T_nul>();const item0=mockItemContext(c);for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0=typeof v?.keys==='function'?v.keys(item0.f.context(item0.r)):undefined;const value0=typeof v?.values==='function'?v.values(item0.f.context(item0.r)):null;if(!entries0.has(key0))entries0.set(key0,value0)}return entries0",
			mockGapText("map<undefined, null>", mockGapKey)},
		{"a class with a method and a static member", mockNativesGraph(mockUserClassOf("root", "User", mockMember{name: "a", item: "boo"},
			mockMember{name: "go", change: func(member *reflection.RunType) { member.Kind, member.Child = reflection.KindMethod, nil }},
			mockMember{name: "all", item: "boo", change: func(member *reflection.RunType) { member.IsStatic = true }})...),
			"const cls0=utl.getClassSerializer('root','User'),data0=({a:mockBooleanOf(c,v?.a),...((c.o.nonDataTypes?{go:mockFunction()}:{}))});return cls0?mockInstance(cls0,data0,['go'],Reflect.set):data0",
			"const cls0=utl.getClassSerializer('root','User'),data0:T_root=({a:mockBooleanOf(c,v?.a),...((c.o.nonDataTypes?{go:mockFunction()}:{}) as object)});return cls0?mockInstance(cls0,data0,['go'],Reflect.set) as T_root:data0",
			"return ({a:mockBooleanOf(c,v?.a)})"},
		{"SharedArrayBuffer", mockGraph(mockClassOf("root", reflection.SubKindNonSerializable, "SharedArrayBuffer")),
			mockBufferRefused + "typeof SharedArrayBuffer!=='undefined'?new SharedArrayBuffer(8):new ArrayBuffer(8)",
			mockBufferRefused + "(typeof SharedArrayBuffer!=='undefined'?new SharedArrayBuffer(8):new ArrayBuffer(8)) as object as T_root", "if(!c.o.nonDataTypes)throw new Error('Mock is disabled for non-serializable types.');" + mockGapText("SharedArrayBuffer", mockGapNoData)},
		{"object", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindObject}),
			"return c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]", "return c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]!", ""},
		{"RegExp", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindRegexp}),
			"return c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined",
			"return (c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined) as object|undefined as T_root",
			mockGapText("regexp", mockGapBare)},
		{"() => void", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindFunction}),
			"return c.o.nonDataTypes?(()=>undefined):undefined",
			"if(typeof v==='function')return v(c.f.context(c.r)) as T_root;return (c.o.nonDataTypes?(()=>undefined) as object as T_root:undefined) as object|undefined as T_root",
			"if(typeof v==='function')return v(c.f.context(c.r)) as T_root;" + mockGapText("function", mockGapBare)},
		{"RegExp[]", mockNativesGraph(mockArrayOf("root", "re")),
			"const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(typeof v?.items==='function'?v.items(item0.f.context(item0.r)):item0.o.nonDataTypes?mockRegExp(item0.r,item0.o.regexpList??item0.d.regexpList):undefined)}return items0", "const items0:T_re[]=[];const n0=v?.length??c.o.arrayLength??mockInt(c.r,0,c.o.maxRandomItemsLength);const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(typeof v?.items==='function'?v.items(item0.f.context(item0.r)):(item0.o.nonDataTypes?mockRegExp(item0.r,item0.o.regexpList??item0.d.regexpList):undefined) as object|undefined as T_re)}return items0",
			"const items0:T_re[]=[];v?.length??c.o.arrayLength??" + mockListLength + ";return items0"},
		{"Promise<RegExp>", mockNativesGraph(mockPromiseOf("root", "re")),
			"const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "inner0.o.nonDataTypes?mockRegExp(inner0.r,inner0.o.regexpList??inner0.d.regexpList):undefined" + settled, "const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise<unknown>((resolve,reject)=>{const settle=()=>{if(c.o.promiseReject)return reject(c.o.promiseReject);try{resolve((inner0.o.nonDataTypes?mockRegExp(inner0.r,inner0.o.regexpList??inner0.d.regexpList):undefined) as object|undefined as T_re)}catch(e){reject(e)}};if(wait0>0)setTimeout(settle,wait0);else settle()});return promise0 as T_root",
			mockGapText("promise", mockGapBare)},
		{"{a: RegExp[]}", mockNativesGraph(append(mockObjectOf("root", mockMember{name: "a", item: "list"}), mockArrayOf("list", "re"))...),
			"return ({...({a:ctxFn0(c,v?.a)})})", "return ({...({a:ctxFn0(c,v?.a)} as object)})",
			mockGapText("objectLiteral", mockGap{"its member `a`, which is no data", mockToOptional})},
		{"a unique symbol", mockGraph(mockSymbolLiteral("root", "it's")), "return uniqueSymbol0", "", ""},
		{"Promise<boolean>", mockGraph(mockPromiseOf("root", "boo")),
			"const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "mockBooleanOf(inner0)" + settled,
			"const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise<unknown>((resolve,reject)=>{const settle=()=>{" + reject + "mockBooleanOf(inner0)" + settled + " as T_root", ""},
		{"Promise<null>", mockGraph(mockPromiseOf("root", "nul")),
			"const wait0=c.o.promiseTimeOut||0;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "null" + settled,
			"const wait0=c.o.promiseTimeOut||0;const promise0=new Promise<unknown>((resolve,reject)=>{const settle=()=>{" + reject + "null" + settled + " as T_root", ""},
		{"{a: () => void, b?: RegExp}", mockNativesGraph(mockObjectOf("root", mockMember{name: "a", item: "fn"}, mockMember{name: "b?", item: "re"})...),
			"return ({...({a:typeof v?.a==='function'?v.a(c.f.context(c.r)):(c.o.nonDataTypes?(()=>undefined):undefined)}),...({b:" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined)})})",
			"return ({...({a:typeof v?.a==='function'?v.a(c.f.context(c.r)):(c.o.nonDataTypes?(()=>undefined):undefined)} as object),...({b:" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined)} as object)})",
			"const record0:T_root={};typeof v?.a==='function'?v.a(c.f.context(c.r)):(c.o.nonDataTypes?(()=>undefined):undefined);" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined);return record0"},
		{"{a: ArrayBuffer, b?: ArrayBuffer}", mockNativesGraph(mockObjectOf("root", mockMember{name: "a", item: "buf"}, mockMember{name: "b?", item: "buf"})...),
			"return ({...((c.o.nonDataTypes||v?.a!==undefined?{a:v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a)}:{})),...({b:v?.b!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'b'):" + mockAbsentB + "||!c.o.nonDataTypes?undefined:HITP_buf.fn(c,v?.b)})})",
			"return ({...((c.o.nonDataTypes||v?.a!==undefined?{a:v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a)}:{}) as object),...({b:v?.b!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'b'):" + mockAbsentB + "||!c.o.nonDataTypes?undefined:HITP_buf.fn(c,v?.b)} as object)})", "const record0:T_root={};c.o.nonDataTypes?v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a):undefined;v?.b!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'b'):typeof v?.b==='function'?v.b(c.f.context(c.r)):v?.b===undefined&&mockIsAbsent(c.o,c.r.float(),'b')||!c.o.nonDataTypes?undefined:HITP_buf.fn(c,v?.b);return record0"},
		{"{[tag]: boolean, a: ArrayBuffer, b: boolean}", mockNativesGraph(mockObjectOf("root", mockMember{name: "\xFE@tag", item: "boo"}, mockMember{name: "a", item: "buf"}, mockMember{name: "b", item: "boo"})...),
			"return ({...((void(mockBooleanOf(c)),((c.o.nonDataTypes||v?.a!==undefined?{a:v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a)}:{})))),b:mockBooleanOf(c,v?.b)})",
			"return ({...((void(mockBooleanOf(c)),((c.o.nonDataTypes||v?.a!==undefined?{a:v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a)}:{}))) as object),b:mockBooleanOf(c,v?.b)})", "return ({b:(void(mockBooleanOf(c)),void(c.o.nonDataTypes?v?.a!==undefined&&!c.o.nonDataTypes?c.f.noData(v,'a'):HITP_buf.fn(c,v?.a):undefined),mockBooleanOf(c,v?.b))})"},
		{"Promise<{a: T}>, which never ends", mockNativesGraph(append(mockObjectOf("obj", mockMember{name: "a", item: "root"}), mockPromiseOf("root", "obj"))...),
			loopStart + refusedAtOnce + loopPlain, loopStart + refusedAtOnce + loopTyped, loopStart + refusedAtOnce + strings.Replace(loopTyped, "ctxFn2", "ctxFn3", 1)},
		{"Promise<{a?: T}>, which can end", mockNativesGraph(append(mockObjectOf("obj", mockMember{name: "a?", item: "root"}), mockPromiseOf("root", "obj"))...),
			loopStart + loopPlain, loopStart + loopTyped, loopStart + strings.Replace(loopTyped, "ctxFn2", "ctxFn3", 1)},
		{"null | (() => void), picked with nonDataTypes", mockNativesGraph(mockUnionOf("root", "nul", "fn")),
			"const arms0=c.o.nonDataTypes?[0,1]:[0];" + mockTried("c", "arms0.length", "arms0[at0.arm]", "case 0:return null;default:return c.o.nonDataTypes?(()=>undefined):undefined"), "const arms0=c.o.nonDataTypes?[0,1]:[0];let at0=mockUnionStart(c,arms0.length,-1);for(;;){try{switch(arms0[at0.arm]){case 0:return null;default:return ((c.o.nonDataTypes?(()=>undefined) as object as T_fn:undefined) as object|undefined as T_fn) as unknown as T_root}}catch(e){at0=mockUnionNext(at0,e)}}",
			"mockUnionArm(c.r,c.o.unionIndex,1);return null"},
		{"only () => void", mockNativesGraph(mockUnionOf("root", "fn")),
			"if(v===undefined)mockUnionArm(c.r,c.o.unionIndex,1);return c.o.nonDataTypes?(()=>undefined):undefined", "if(v===undefined)mockUnionArm(c.r,c.o.unionIndex,1);return ((c.o.nonDataTypes?(()=>undefined) as object as T_fn:undefined) as object|undefined as T_fn) as unknown as T_root",
			mockGapText("union", mockGapArms)},
	} {
		if row.typed == "" {
			row.typed = row.plain
		}
		if row.scriptc == "" {
			row.scriptc = row.typed
		}
		for _, output := range []struct {
			name, want string
			opts       RenderOpts
		}{
			{"plain", row.plain, RenderOpts{EmitMode: constants.EmitFunctions}},
			{"typed", row.typed, RenderOpts{EmitMode: constants.EmitTS, Profile: target.TypedOutput()}},
			{"scriptc", row.scriptc, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}},
		} {
			_, got, _ := strings.Cut(mockRootBody(t, row.nodes, output.opts), "{")
			if want := output.want + "}"; got != want {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, output.name, got, want)
			}
		}
	}
}

// TestMock_IterableOnALoop: the wrapper of an item (`pset`) counts no visit, as in the walker.
func TestMock_IterableOnALoop(t *testing.T) {
	nodes := mockNativesGraph(append(mockObjectOf("root", mockMember{name: "a", item: "set"}), mockIterableOf("set", reflection.SubKindSet, "root")...)...)
	const want = "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockPastLimit=utl.getPureFn('_rt:mockPastLimit');const mockEnter=utl.getPureFn('_rt:mockEnter');" +
		"const ctxFn0=function(item0,part2){const call2=mockEnter(item0,'root');return call2.pastLimit&&part2===undefined?mockPastLimit(call2.o):HITP_root(call2,part2)};" +
		"const mockItemContext=utl.getPureFn('_rt:mockItemContext');const ctxFn1=function(call1,v){if(typeof v==='function')return v(call1.f.context(call1.r));const n0=call1.o.arrayLength??mockInt(call1.r,0,call1.o.maxRandomItemsLength),entries0=new Set();const item0=mockItemContext(call1);" +
		mockEntryLoop + "ctxFn0(item0,v?.items);if(!entries0.has(key0))entries0.add(key0)}return entries0};" +
		"const ctxFn2=function(call0,part1){const call1=mockEnter(call0,'set');return call1.pastLimit&&part1===undefined?mockPastLimit(call1.o):ctxFn1(call1,part1)};" +
		"const ctxFn3=function(c,part0){const call0=mockEnter(c,'aroot');return call0.pastLimit&&part0===undefined?mockPastLimit(call0.o):ctxFn2(call0,part0)};function HITP_root(c){c=c.visit?c:mockEnter(c,'root');return ({a:ctxFn3(c,v?.a)})}"
	if got := mockDrawOf(mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: target.TypedOutput()}); !strings.Contains(got, "new Set<T_root>()") || strings.Contains(got, "mockSamplingError") {
		t.Errorf("typed: got %s", got)
	}
	if got := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}); !strings.Contains(got, mockGapText("objectLiteral.a", mockGapLoop)) {
		t.Errorf("scriptc: got %s", got)
	}
}

// TestMock_IterableOfAHiddenMember: a native program cannot hold a Map or Set of a class with a hidden member.
func TestMock_IterableOfAHiddenMember(t *testing.T) {
	for _, visibility := range []int{reflection.VisibilityPublic, reflection.VisibilityProtected, reflection.VisibilityPrivate} {
		hidden := func(member *reflection.RunType) { member.Visibility = &visibility }
		class := mockUserClassOf("user", "User", mockMember{name: "a", item: "boo", change: hidden})
		held := mockNativesGraph(append(mockObjectOf("held", mockMember{name: "u", item: "user"}), class...)...)
		for name, nodes := range map[string][]*reflection.RunType{
			"Set of the class":    append(mockIterableOf("root", reflection.SubKindSet, "user"), held...),
			"Map of an object":    append(mockIterableOf("root", reflection.SubKindMap, "str", "held"), held...),
			"object of the class": append(mockObjectOf("root", mockMember{name: "u", item: "user"}), held...),
		} {
			gap := mockGapHidden.what
			native := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
			if want := visibility != reflection.VisibilityPublic && name != "object of the class"; strings.Contains(native, gap) != want {
				t.Errorf("%s, visibility %d: want a throw %v, got %s", name, visibility, want, native)
			}
			for output, opts := range map[string]RenderOpts{"plain": {EmitMode: constants.EmitFunctions}, "typed": {EmitMode: constants.EmitTS, Profile: target.TypedOutput()}} {
				if text := mockContainerEntry(t, nodes, opts); text == "" || strings.Contains(text, gap) {
					t.Errorf("%s, visibility %d, %s: %q", name, visibility, output, text)
				}
			}
		}
	}
}

// TestMock_RegisteredClassNative: scriptc builds an instance through the handler of the class.
func TestMock_RegisteredClassNative(t *testing.T) {
	readonly := func(member *reflection.RunType) { member.Readonly = true }
	private := func(member *reflection.RunType) {
		visibility := reflection.VisibilityPrivate
		member.Visibility = &visibility
	}
	const data = "{a:mockBooleanOf(c,v?.a),b:mockBooleanOf(c,v?.b),c:mockBooleanOf(c,v?.c)}"
	nodes := mockGraph(mockUserClassOf("root", "User", mockMember{name: "a", item: "boo"}, mockMember{name: "b", item: "boo", change: readonly}, mockMember{name: "c", item: "boo", change: private})...)
	for _, row := range []struct {
		name         string
		registration ClassRegistration
		want         string
	}{
		{"no handler", ClassRegistration{}, "(c:MockCall):T_root{return __rtcs_root.des((" + data + "))}"},
		{"deserialize", ClassRegistration{HasDeserialize: true}, "(c:MockCall):T_root{const data0:D_root=(" + data + "),ci0=__rtcs_root.des(data0);if(data0.a!==undefined)ci0.a=data0.a;return ci0}"},
		{"serialize", ClassRegistration{HasSerialize: true, HasDeserialize: true}, "(c:MockCall):T_root{" + mockGapText("User", mockGapSerialize) + "}"},
	} {
		opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile(), ClassRegistrations: map[string]ClassRegistration{"root": row.registration}}
		if got := mockRootBody(t, nodes, opts); got != row.want {
			t.Errorf("%s:\n got %s\nwant %s", row.name, got, row.want)
		}
	}
}

func hasPanic(run func()) (did bool) {
	defer func() { did = recover() != nil }()
	run()
	return false
}

// TestMock_CastsScriptcTakes pins two type-only texts: without them scriptc refuses to build the module.
func TestMock_CastsScriptcTakes(t *testing.T) {
	for _, row := range []struct {
		name, want string
		nodes      []*reflection.RunType
	}{
		{"null | symbol[]", "return items0 as object}", mockNativesGraph(mockUnionOf("root", "nul", "arr"), mockArrayOf("arr", "sym"), &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol})},
		{"[any] with at most 1 boolean", "filled0.filter((item0:T_root[number]):boolean=>", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 0, 1)}}, mockTupleOf("root", "any")...)},
	} {
		if got := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitTS}); !strings.Contains(got, row.want) {
			t.Errorf("%s: no %q in %q", row.name, row.want, got)
		}
	}
}
