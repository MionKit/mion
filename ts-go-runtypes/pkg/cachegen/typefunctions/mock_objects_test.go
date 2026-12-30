package typefunctions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// mockMember: name is `name` or `name?`, item is the id of its type.
type mockMember struct {
	name, item string
	change     func(member *reflection.RunType)
}

func mockIndexed(index string) func(member *reflection.RunType) {
	return func(member *reflection.RunType) {
		member.Kind, member.Index = reflection.KindIndexSignature, makeRef(index)
	}
}

func mockHiddenMember(member *reflection.RunType) { member.NonEnumerable = true }

func mockMethodMember(member *reflection.RunType) {
	member.Kind, member.Child = reflection.KindMethodSignature, nil
}

func mockReadonlyIndex(member *reflection.RunType) {
	mockIndexed("str")(member)
	member.Readonly = true
}

func mockObjectOf(id string, members ...mockMember) []*reflection.RunType {
	object := &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
	nodes := []*reflection.RunType{object}
	for i, row := range members {
		name, optional := strings.CutSuffix(row.name, "?")
		member := &reflection.RunType{ID: string(rune('a'+i)) + id, Kind: reflection.KindPropertySignature, Name: name,
			IsSafeName: reflection.IsSafeName(name), Optional: optional, Child: makeRef(row.item)}
		if row.change != nil {
			row.change(member)
		}
		object.Children = append(object.Children, makeRef(member.ID))
		nodes = append(nodes, member)
	}
	return nodes
}

func mockObjectGraph(members ...mockMember) []*reflection.RunType {
	return mockGraph(append(mockObjectOf("root", members...),
		&reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "num", Kind: reflection.KindNumber},
		&reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}, &reflection.RunType{ID: "fun", Kind: reflection.KindFunction},
		mockKeyTemplate("tpl", "id-", reflection.KindNumber), mockKeyTemplate("any text", "", reflection.KindString))...)
}

func mockKeyTemplate(id, text string, placeholder reflection.ReflectionKind) *reflection.RunType {
	template := mockTemplateFixture([]any{text, ""}, map[string]any{"kind": int(placeholder)})[0]
	template.ID = id
	return template
}

const (
	mockAbsentB   = "typeof v?.b==='function'?v.b(c.f.context(c.r)):v?.b===undefined&&mockIsAbsent(c.o,c.r.float(),'b')"
	mockSymbolArg = "c.r,c.o.symbolName,c.o.symbolLength,c.o.symbolCharSet??c.d.stringCharSet"
	mockKeyCount  = "const n0=" + mockListLength + ";for(let i0=0;i0<n0;i0++){"
	mockIDKey     = "'id-'+mockNumberOf(c)"
	mockKeyFree   = ";while(attempt0++<5&&used0.has(key0));used0.add(key0);"
)

// TestMock_ObjectBodies: typed is the plain body with its types, scriptc writes only data.
func TestMock_ObjectBodies(t *testing.T) {
	for _, row := range []struct {
		name                  string
		nodes                 []*reflection.RunType
		plain, typed, scriptc string
	}{
		{"{}", mockObjectGraph(),
			"return ({})",
			"return ({})", ""},
		{"{a, 'is-on'}", mockObjectGraph(mockMember{name: "a", item: "boo"}, mockMember{name: "is-on", item: "nul"}),
			"return ({a:mockBooleanOf(c,v?.a),'is-on':typeof v?.['is-on']==='function'?v['is-on'](c.f.context(c.r)):null})",
			"return ({a:mockBooleanOf(c,v?.a),'is-on':typeof v?.['is-on']==='function'?v['is-on'](c.f.context(c.r)):null})", ""},
		{"{a, b?}", mockObjectGraph(mockMember{name: "a", item: "boo"}, mockMember{name: "b?", item: "boo"}),
			"return ({a:mockBooleanOf(c,v?.a),b:" + mockAbsentB + "?undefined:mockBooleanOf(c)})",
			"return ({a:mockBooleanOf(c,v?.a),b:" + mockAbsentB + "?undefined:mockBooleanOf(c)} as T_root)", ""},
		{"{b?: never}", mockObjectGraph(mockMember{name: "b?", item: "nvr"}),
			"return ({...({b:v?.b===undefined?(void(v?.b===undefined&&mockIsAbsent(c.o,c.r.float(),'b')),undefined):c.f.impossible(0)})})",
			"return ({...({b:v?.b===undefined?(void(v?.b===undefined&&mockIsAbsent(c.o,c.r.float(),'b')),undefined!):c.f.impossible(0)} as object)})", "const record0:T_root={};v?.b===undefined?(void(v?.b===undefined&&mockIsAbsent(c.o,c.r.float(),'b')),undefined!):c.f.impossible(0);return record0"},
		{"{b?}, hidden from a spread", mockObjectGraph(mockMember{name: "b?", item: "boo", change: mockHiddenMember}),
			"return ({...ctxFn0(c,v)})",
			"return ({...ctxFn0(c,v)} as T_root)", ""},
		{"{toString?}, hidden from a spread", mockObjectGraph(mockMember{name: "toString?", item: "boo", change: mockHiddenMember}),
			"const part0=v&&Object.keys(v).includes('toString')?v.toString:undefined;return ({toString:typeof part0==='function'?part0(c.f.context(c.r)):part0===undefined&&mockIsAbsent(c.o,c.r.float(),'toString')?undefined:mockBooleanOf(c)})",
			"const part0=v&&Object.keys(v).includes('toString')?v.toString:undefined;return ({toString:typeof part0==='function'?part0(c.f.context(c.r)):part0===undefined&&mockIsAbsent(c.o,c.r.float(),'toString')?undefined:mockBooleanOf(c)} as T_root)", ""},
		{"{b?: symbol, a}, b hidden from a spread", mockObjectGraph(mockMember{name: "b?", item: "sym", change: mockHiddenMember}, mockMember{name: "a", item: "nul"}),
			"return ({...(ctxFn0(c,v)),a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null})", "return ({...(ctxFn0(c,v) as object),a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null})",
			"return ({a:(void(" + mockAbsentB + "?undefined:mockSymbol(" + mockSymbolArg + ")),(typeof v?.a==='function'?v.a(c.f.context(c.r)):null))})"},
		{"names with a quote, a backslash and a digit", mockObjectGraph(mockMember{name: "it's", item: "nul"}, mockMember{name: "\\", item: "nul"}, mockMember{name: "1", item: "nul"}),
			`return ({'it\'s':typeof v?.['it\'s']==='function'?v['it\'s'](c.f.context(c.r)):null,'\\':typeof v?.['\\']==='function'?v['\\'](c.f.context(c.r)):null,'1':typeof v?.['1']==='function'?v['1'](c.f.context(c.r)):null})`, `return ({'it\'s':typeof v?.['it\'s']==='function'?v['it\'s'](c.f.context(c.r)):null,'\\':typeof v?.['\\']==='function'?v['\\'](c.f.context(c.r)):null,'1':typeof v?.['1']==='function'?v['1'](c.f.context(c.r)):null})`, ""},
		{"{go(): void, b: symbol, a}", mockObjectGraph(mockMember{name: "go", change: mockMethodMember}, mockMember{name: "b", item: "sym"}, mockMember{name: "a", item: "nul"}),
			"return ({...((c.o.nonDataTypes?{go:mockFunction()}:{})),...({b:typeof v?.b==='function'?v.b(c.f.context(c.r)):mockSymbol(" + mockSymbolArg + ")}),a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null})",
			"return ({...((c.o.nonDataTypes?{go:mockFunction()}:{}) as object),...({b:typeof v?.b==='function'?v.b(c.f.context(c.r)):mockSymbol(" + mockSymbolArg + ")} as object),a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null})", "return ({a:(void(typeof v?.b==='function'?v.b(c.f.context(c.r)):mockSymbol(" + mockSymbolArg + ")),(typeof v?.a==='function'?v.a(c.f.context(c.r)):null))})"},
		{"{[tag], __proto__, a}", mockObjectGraph(mockMember{name: "\xFE@tag", item: "boo"}, mockMember{name: "__proto__", item: "boo"}, mockMember{name: "a", item: "nul"}),
			"return ({a:(void(mockBooleanOf(c)),void(mockBooleanOf(c)),(typeof v?.a==='function'?v.a(c.f.context(c.r)):null))})",
			"return ({a:(void(mockBooleanOf(c)),void(mockBooleanOf(c)),(typeof v?.a==='function'?v.a(c.f.context(c.r)):null))})", ""},
		{"{a, [tag]}", mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{name: "\xFE@tag", item: "boo"}),
			"const record0={a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null};mockBooleanOf(c);return record0",
			"const record0:T_root={a:typeof v?.a==='function'?v.a(c.f.context(c.r)):null};mockBooleanOf(c);return record0", ""},
		{"{[tag]: never}", mockObjectGraph(mockMember{name: "\xFE@tag", item: "nvr"}),
			"return ({})",
			"return ({})", ""},
		{"Record<string, null>", mockObjectGraph(mockMember{item: "nul", change: mockIndexed("str")}),
			"const record0={};" + mockKeyCount + "record0['key'+i0]=null}return record0",
			"const record0:T_root={};" + mockKeyCount + "record0['key'+i0]=null}return record0", ""},
		{"Readonly<Record<string, null>>", mockObjectGraph(mockMember{item: "nul", change: mockReadonlyIndex}),
			"const record0={};" + mockKeyCount + "record0['key'+i0]=null}return record0",
			"const record0:MockMutable<T_root>={};" + mockKeyCount + "record0['key'+i0]=null}return record0", ""},
		{"Record<number, null>", mockObjectGraph(mockMember{item: "nul", change: mockIndexed("num")}),
			"const record0={};" + mockKeyCount + "record0[i0]=null}return record0",
			"const record0:T_root={};" + mockKeyCount + "record0[i0]=null}return record0", ""},
		{"Record<symbol, null>", mockObjectGraph(mockMember{item: "nul", change: mockIndexed("sym")}),
			"const record0={};" + mockKeyCount + "record0[Symbol.for('key'+i0)]=null}return record0",
			"const record0:T_root={};" + mockKeyCount + "record0[Symbol.for('key'+i0)]=null}return record0", ""},
		{"Record<string, never>", mockObjectGraph(mockMember{item: "nvr", change: mockIndexed("str")}),
			"const record0={};" + mockListLength + ";return record0",
			"const record0:T_root={};" + mockListLength + ";return record0", ""},
		{"Record<`id-${number}`, null>", mockObjectGraph(mockMember{item: "nul", change: mockIndexed("tpl")}),
			"const record0={};const used0=new Set();" + mockKeyCount + "let key0,attempt0=0;do key0='id-'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)" + mockKeyFree + "record0[key0]=null}return record0",
			"const record0:T_root={};const used0=new Set<string>();" + mockKeyCount + "let key0:string,attempt0=0;do key0=('id-'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)) as T_tpl" + mockKeyFree + "record0[key0]=null}return record0", ""},
	} {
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
			_, got, _ := strings.Cut(mockRootBody(t, row.nodes, output.opts), "{")
			if got != output.want+"}" {
				t.Errorf("%s, %s:\n got %s\nwant %s}", row.name, output.name, got, output.want)
			}
		}
	}
}

// TestMock_IndexKeySkipsDeclaredNames: a declared member keeps its value, and a compare too many changes nothing else.
func TestMock_IndexKeySkipsDeclaredNames(t *testing.T) {
	for _, row := range []struct{ index, name, want string }{
		{"str", "key1", "const value0=null;if('key'+i0!=='key1')record0['key'+i0]=value0"},
		{"str", "key01", "record0['key'+i0]=null"},
		{"str", "id", "record0['key'+i0]=null"},
		{"num", "7", "const value0=null;if(i0!==7)record0[i0]=value0"},
		{"num", "07", "record0[i0]=null"},
		{"num", "key1", "record0[i0]=null"},
		{"sym", "key1", "record0[Symbol.for('key'+i0)]=null"},
		{"tpl", "id-1", "const value0=null;if(key0!=='id-1')record0[key0]=value0"},
		{"tpl", "id-x", "const value0=null;if(key0!=='id-x')record0[key0]=value0"}, // the template never makes it
		{"tpl", "is-1", "record0[key0]=null"},
		{"any text", "a", "const value0=null;if(key0!=='a'&&key0!=='__proto__')record0[key0]=value0"},
	} {
		nodes := mockObjectGraph(mockMember{name: row.name, item: "nul"}, mockMember{item: "nul", change: mockIndexed(row.index)})
		body := mockRootBody(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
		if !strings.HasSuffix(body, row.want+"}return record0}") {
			t.Errorf("a %s index next to %s: got %s, want %s", row.index, row.name, body, row.want)
		}
	}
}

// TestMock_ObjectsWithoutCode: a member the family has no code for leaves the whole object without entry or diagnostic.
func TestMock_ObjectsWithoutCode(t *testing.T) {
	childless := func(member *reflection.RunType) { member.Child = nil }
	none := mockCodeless()
	checkMockCodeless(t, map[string][]*reflection.RunType{
		"{a: infer}":                   append(mockObjectGraph(mockMember{name: "a", item: "fmt"}), none),
		"{a: null, b?: infer}":         append(mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{name: "b?", item: "fmt"}), none),
		"Record<string, infer>":        append(mockObjectGraph(mockMember{item: "fmt", change: mockIndexed("str")}), none),
		"a property with no child":     mockObjectGraph(mockMember{name: "a", change: childless}),
		"a key kind with no numbering": mockObjectGraph(mockMember{item: "nul", change: mockIndexed("boo")}),
	})
}

func TestMock_ObjectsOfWrongRules(t *testing.T) {
	rows := map[string][]*reflection.RunType{}
	for name, add := range map[string]func(node *reflection.RunType){
		"counts no value meets": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject", Params: map[string]any{"minProperties": 3.0, "maxProperties": 1.0}}
		},
		"format of another kind": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedSet"}
		},
	} {
		object := mockObjectOf("root", mockMember{name: "a", item: "boo"})
		add(object[0])
		rows["object, "+name] = mockGraph(object...)
	}
	checkMockWrongRules(t, rows)
}

// TestMock_OddNames: an empty name is a name, and only the byte 0xFE marks a symbol key.
func TestMock_OddNames(t *testing.T) {
	for want, member := range map[string]mockMember{
		"{'':typeof v?.['']===":                               {name: "", item: "nul"},
		"{'þ@x':typeof v?.['þ@x']===":                         {name: "þ@x", item: "nul"},
		"{...((c.o.nonDataTypes?{'þ@x':mockFunction()}:{}))}": {name: "þ@x", change: mockMethodMember},
	} {
		if got := mockRootBody(t, mockObjectGraph(member), RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(got, want) {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// TestMock_ObjectsTyped: no untyped word, a hoisted member's function included.
func TestMock_ObjectsTyped(t *testing.T) {
	for name, nodes := range map[string][]*reflection.RunType{
		"nested":               append(mockObjectGraph(mockMember{name: "a", item: "in"}, mockMember{name: "b?", item: "in"}), mockObjectOf("in", mockMember{name: "c?", item: "boo", change: mockHiddenMember})...),
		"record of objects":    append(mockObjectGraph(mockMember{item: "in", change: mockIndexed("str")}), mockObjectOf("in", mockMember{name: "c", item: "boo"})...),
		"object with an index": mockObjectGraph(mockMember{name: "a", item: "boo"}, mockMember{item: "boo", change: mockIndexed("str")}),
		"values of two types":  mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{item: "boo", change: mockIndexed("str")}),
	} {
		for _, profile := range []target.Profile{{}, scriptcProfile()} {
			text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if text == "" || untypedWord.MatchString(text) {
				t.Errorf("%s: missing or untyped: %s", name, text)
			}
		}
	}
	mixed := mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{item: "boo", change: mockIndexed("str")})
	if text := mockRootBody(t, mixed, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}); !strings.Contains(text, "const indexed0:Record<string,T_boo>={};") ||
		!strings.HasSuffix(text, "for(const key0 of Object.keys(indexed0))Reflect.set(record0,key0,indexed0[key0]);return record0}") {
		t.Errorf("mixed-index-signature-write keeps the index keys apart: %s", text)
	}
}

// TestMock_ObjectContexts: a member reads its object's context, an index value the item's; `c` is the root's.
func TestMock_ObjectContexts(t *testing.T) {
	object := mockObjectOf("in", mockMember{name: "a", item: "boo"}, mockMember{name: "b?", item: "boo"}, mockMember{name: "row", item: "row"},
		mockMember{name: "hid?", item: "boo", change: mockHiddenMember}, mockMember{name: "\xFE@tag", item: "row"}, mockMember{item: "row", change: mockIndexed("str")})
	nodes := append(mockGraph(append(object, mockArrayOf("root", "in"), mockArrayNamed("row", "boo", "Row"))...), &reflection.RunType{ID: "str", Kind: reflection.KindString})
	text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	hoisted, root, _ := strings.Cut(mockDrawOf(text), "_root(c){")
	if regexp.MustCompile(`\bc[.,)]`).MatchString(hoisted) {
		t.Errorf("a nested object reads the root's context: %s", hoisted)
	}
	for _, want := range []string{"a:mockBooleanOf(item0,v?.a)", "v?.b===undefined&&mockIsAbsent(item0.o,item0.r.float(),'b')", "mockInt(item0.r,0,item0.o.maxRandomItemsLength)",
		"=mockItemContext(item0)", "row:HITP_row.fn(item0,v?.row)", "v?.hid===undefined&&mockIsAbsent(item0.o,item0.r.float(),'hid')", "};HITP_row.fn(item0);", "indexed0['key'+i0]=HITP_row.fn(item1)"} {
		if !strings.Contains(hoisted+root, want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
}

// TestMock_IndexKeyKinds: a key kind TypeScript has no signature for has no code.
func TestMock_IndexKeyKinds(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		key := mockKeyTemplate("key", "id-", reflection.KindNumber)
		if key.Kind = kind; kind != reflection.KindTemplateLiteral {
			key.Literal = nil
		}
		nodes := append(mockObjectGraph(mockMember{item: "nul", change: mockIndexed("key")}), key)
		text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
		covered := kind == reflection.KindString || kind == reflection.KindNumber || kind == reflection.KindSymbol || kind == reflection.KindTemplateLiteral
		if covered != (text != "") {
			t.Errorf("a key of kind %d: %q", kind, text)
		}
	}
}
