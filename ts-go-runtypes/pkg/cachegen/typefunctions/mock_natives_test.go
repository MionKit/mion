package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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
		&reflection.RunType{ID: "fun", Kind: reflection.KindFunction}, &reflection.RunType{ID: "reg", Kind: reflection.KindRegexp},
		mockClassOf("buf", reflection.SubKindNonSerializable, "ArrayBuffer"))...)
}

const (
	mockTemporalReady = "mockNeedsTemporal(globalThis.Temporal);return globalThis.Temporal."
	mockEntries       = "const n0=c.o.arrayLength??" + mockListLength + ",entries0=new "
	mockEntryLoop     = "for(let i0=0;entries0.size<n0&&i0<Math.max(n0,1)*32;i0++){const key0="
	mockText          = "mockString(item0.r,item0.o.stringLength??mockInt(item0.r,1,item0.o.maxRandomStringLength),item0.o.stringCharSet||item0.d.stringCharSet)"
	mockBufferRefused = "if(!c.o.nonDataTypes)throw new Error('Mock is disabled for non-serializable types.');return "
)

// TestMock_EveryClassSubKindHasARow pins each class sub kind; "" is a type left to the walker.
func TestMock_EveryClassSubKindHasARow(t *testing.T) {
	rows := map[reflection.ReflectionSubKind]string{
		reflection.SubKindNone:                   "return {}",
		reflection.SubKindMapKey:                 "",
		reflection.SubKindMapValue:               "",
		reflection.SubKindSetItem:                "",
		reflection.SubKindDate:                   "return mockDate(c.r,c.o.minDate,c.o.maxDate)",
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

// TestMock_NativeBodies: "-" in typed or scriptc is a type left to the walker there, "" the plain body.
func TestMock_NativeBodies(t *testing.T) {
	const reject = "if(c.o.promiseReject)return reject(c.o.promiseReject);try{resolve("
	const settled = ")}catch(e){reject(e)}};if(wait0>0)setTimeout(settle,wait0);else settle()});return promise0"
	for _, row := range []struct {
		name                  string
		nodes                 []*reflection.RunType
		plain, typed, scriptc string
	}{
		{"Map<string, boolean>", mockNativesGraph(mockIterableOf("root", reflection.SubKindMap, "str", "boo")...),
			mockEntries + "Map();const item0=mockItemContext(c);" + mockEntryLoop + mockText + ";const value0=mockBoolean(item0.r);if(!entries0.has(key0))entries0.set(key0,value0)}return entries0",
			mockEntries + "Map<T_str,T_boo>();const item0=mockItemContext(c);" + mockEntryLoop + mockText + ";const value0=mockBoolean(item0.r);if(!entries0.has(key0))entries0.set(key0,value0)}return entries0", ""},
		{"Set<string>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "str")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + mockText + ";if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockEntries + "Set<T_str>();const item0=mockItemContext(c);" + mockEntryLoop + mockText + ";if(!entries0.has(key0))entries0.add(key0)}return entries0", ""},
		{"Set<null>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "nul")...),
			mockEntries + "Set();" + mockEntryLoop + "null;if(!entries0.has(key0))entries0.add(key0)}return entries0",
			mockEntries + "Set<T_nul>();" + mockEntryLoop + "null;if(!entries0.has(key0))entries0.add(key0)}return entries0", ""},
		{"Set<never>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "nvr")...),
			"c.o.arrayLength??" + mockListLength + ";return new Set()", "c.o.arrayLength??" + mockListLength + ";return new Set<T_nvr>()", ""},
		{"Set<undefined>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "und")...),
			mockEntries + "Set();" + mockEntryLoop + "undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0", "-", ""},
		{"Set<RegExp>", mockNativesGraph(mockIterableOf("root", reflection.SubKindSet, "reg")...),
			mockEntries + "Set();const item0=mockItemContext(c);" + mockEntryLoop + "item0.o.nonDataTypes?mockRegExp(item0.r,item0.o.regexpList??item0.d.regexpList):undefined;if(!entries0.has(key0))entries0.add(key0)}return entries0", "-", ""},
		{"a class with a method and a static member", mockNativesGraph(mockUserClassOf("root", "User", mockMember{name: "a", item: "boo"}, mockMember{name: "go", change: mockMethodMember},
			mockMember{name: "all", item: "boo", change: func(member *reflection.RunType) { member.IsStatic = true }})...),
			"const cls0=utl.getClassSerializer('root','User'),data0=({a:mockBoolean(c.r),...((c.o.nonDataTypes?{go:()=>undefined}:{}))});return cls0?mockInstance(cls0,data0,['go'],Reflect.set):data0",
			"const cls0=utl.getClassSerializer('root','User'),data0:T_root=({a:mockBoolean(c.r),...((c.o.nonDataTypes?{go:()=>undefined}:{}) as object)});return cls0?mockInstance(cls0,data0,['go'],Reflect.set) as T_root:data0",
			"return {a:mockBoolean(c.r)}"},
		{"SharedArrayBuffer", mockGraph(mockClassOf("root", reflection.SubKindNonSerializable, "SharedArrayBuffer")),
			mockBufferRefused + "typeof SharedArrayBuffer!=='undefined'?new SharedArrayBuffer(8):new ArrayBuffer(8)",
			mockBufferRefused + "(typeof SharedArrayBuffer!=='undefined'?new SharedArrayBuffer(8):new ArrayBuffer(8)) as object as T_root", "-"},
		{"object", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindObject}),
			"return c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]", "return c.o.objectList[mockInt(c.r,0,c.o.objectList.length-1)]!", ""},
		{"RegExp", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindRegexp}),
			"return c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined",
			"return c.o.nonDataTypes?(mockRegExp(c.r,c.o.regexpList??c.d.regexpList)) as object as T_root:(undefined) as object|undefined as T_root", "-"},
		{"() => void", mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindFunction}),
			"return c.o.nonDataTypes?(()=>undefined):undefined",
			"return c.o.nonDataTypes?((()=>undefined)) as object as T_root:(undefined) as object|undefined as T_root", "-"},
		{"a unique symbol", mockGraph(mockSymbolLiteral("root", "it's")), "return uniqueSymbol0", "", ""},
		{"Promise<boolean>", mockGraph(mockPromiseOf("root", "boo")),
			"const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "mockBoolean(inner0.r)" + settled,
			"const wait0=c.o.promiseTimeOut||0;const inner0=wait0>0?{...c,itemLevel:0}:c;const promise0=new Promise<unknown>((resolve,reject)=>{const settle=()=>{" + reject + "mockBoolean(inner0.r)" + settled + " as T_root", ""},
		{"Promise<null>", mockGraph(mockPromiseOf("root", "nul")),
			"const wait0=c.o.promiseTimeOut||0;const promise0=new Promise((resolve,reject)=>{const settle=()=>{" + reject + "null" + settled,
			"const wait0=c.o.promiseTimeOut||0;const promise0=new Promise<unknown>((resolve,reject)=>{const settle=()=>{" + reject + "null" + settled + " as T_root", ""},
		{"{a: () => void, b?: RegExp}", mockNativesGraph(mockObjectOf("root", mockMember{name: "a", item: "fun"}, mockMember{name: "b?", item: "reg"})...),
			"return {...({a:(c.o.nonDataTypes?(()=>undefined):undefined)}),...({b:" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined)})}",
			"return {...({a:(c.o.nonDataTypes?(()=>undefined):undefined)} as object),...({b:" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined)} as object)}",
			"const record0:T_root={};(c.o.nonDataTypes?(()=>undefined):undefined);" + mockAbsentB + "?undefined:(c.o.nonDataTypes?mockRegExp(c.r,c.o.regexpList??c.d.regexpList):undefined);return record0"},
		{"{a: ArrayBuffer, b?: ArrayBuffer}", mockNativesGraph(mockObjectOf("root", mockMember{name: "a", item: "buf"}, mockMember{name: "b?", item: "buf"})...),
			"return {...((c.o.nonDataTypes?{a:HITP_buf.fn(c)}:{})),...({b:" + mockAbsentB + "||!c.o.nonDataTypes?undefined:HITP_buf.fn(c)})}",
			"return {...((c.o.nonDataTypes?{a:HITP_buf.fn(c)}:{}) as object),...({b:" + mockAbsentB + "||!c.o.nonDataTypes?undefined:HITP_buf.fn(c)} as object)}", "-"},
		{"null | (() => void), picked with nonDataTypes", mockNativesGraph(mockUnionOf("root", "nul", "fun")),
			"const arms0=c.o.nonDataTypes?[0,1]:[0];switch(arms0[" + mockPick("c", "arms0.length") + "]){case 0:return null;default:return c.o.nonDataTypes?(()=>undefined):undefined}", "-", ""},
		{"only () => void", mockNativesGraph(mockUnionOf("root", "fun")),
			mockPick("c", "1") + ";return c.o.nonDataTypes?(()=>undefined):undefined", "-", ""},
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
			{"typed", row.typed, RenderOpts{EmitMode: constants.EmitTS}},
			{"scriptc", row.scriptc, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}},
		} {
			want := output.want + "}"
			if output.want == "-" {
				want = ""
			}
			_, got, _ := strings.Cut(mockRootBody(t, row.nodes, output.opts), "{")
			if got != want {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, output.name, got, want)
			}
		}
	}
}

// TestMock_PromiseOnALoop: a loop is refused by the caller, not by a promise nobody holds yet.
func TestMock_PromiseOnALoop(t *testing.T) {
	loop := func(member string) string {
		nodes := mockObjectOf("root", mockMember{name: member, item: "pro"})
		return mockContainerEntry(t, mockGraph(append(nodes, mockPromiseOf("pro", "root"))...), RenderOpts{EmitMode: constants.EmitFunctions})
	}
	const refused = "if(wait0>0&&!call1.o.promiseReject)mockPastLimit(call1.o);"
	if text := loop("a"); !strings.Contains(text, refused) || !strings.Contains(text, "if(pastLimit0)throw pastLimit0;return promise0") {
		t.Errorf("{a: Promise<T>} never ends: %s", text)
	}
	if text := loop("a?"); strings.Contains(text, refused) || !strings.Contains(text, "if(pastLimit0)throw pastLimit0;return promise0") {
		t.Errorf("{a?: Promise<T>} can end: %s", text)
	}
}

// TestMock_IterableOnALoop: scriptc hands no such Map or Set to typed code.
func TestMock_IterableOnALoop(t *testing.T) {
	nodes := mockNativesGraph(append(mockObjectOf("root", mockMember{name: "a", item: "set"}), mockIterableOf("set", reflection.SubKindSet, "root")...)...)
	if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); text == "" {
		t.Error("no plain entry")
	}
	if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS}); text != "" {
		t.Errorf("want no typed entry: %s", text)
	}
}

// TestMock_RegisteredClassNative: scriptc builds an instance through the handler of the class.
func TestMock_RegisteredClassNative(t *testing.T) {
	readonly := func(member *reflection.RunType) { member.Readonly = true }
	private := func(member *reflection.RunType) {
		visibility := reflection.VisibilityPrivate
		member.Visibility = &visibility
	}
	nodes := mockGraph(mockUserClassOf("root", "User", mockMember{name: "a", item: "boo"}, mockMember{name: "b", item: "boo", change: readonly}, mockMember{name: "c", item: "boo", change: private})...)
	for _, row := range []struct {
		name         string
		registration ClassRegistration
		want, not    []string
	}{
		{"no handler", ClassRegistration{}, []string{"({a:mockBoolean(c.r),b:mockBoolean(c.r),c:mockBoolean(c.r)}"}, []string{"data0"}},
		{"deserialize", ClassRegistration{HasDeserialize: true}, []string{"if(data0.a!==undefined)ci0.a=data0.a;return ci0"}, []string{"ci0.b", "ci0.c"}},
		{"serialize", ClassRegistration{HasSerialize: true, HasDeserialize: true}, nil, []string{"HITP_root"}},
	} {
		opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile(), ClassRegistrations: map[string]ClassRegistration{"root": row.registration}}
		text := joinEntries(t, FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, opts, nil))
		_, text, _ = strings.Cut(purefnLocalNames.Replace(text), "function g_")
		lacks := func(part string) bool { return !strings.Contains(text, part) }
		if slices.ContainsFunc(row.want, lacks) {
			t.Errorf("%s: %s", row.name, text)
		}
		for _, not := range row.not {
			if !lacks(not) {
				t.Errorf("%s: %s must not be in %s", row.name, not, text)
			}
		}
	}
}

func hasPanic(run func()) (did bool) {
	defer func() { did = recover() != nil }()
	run()
	return false
}
