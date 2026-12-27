package typefunctions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// mockMember is a member of an object: `name` or `name?`, item being the id of its type.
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
	mockAbsentB   = "c.r.float()>mockPropertyProbability('b',c.o.optionalProbability,c.o.optionalPropertyProbability)"
	mockSymbolArg = "c.r,c.o.symbolName,c.o.symbolLength,c.o.symbolCharSet??c.d.stringCharSet"
	mockKeyCount  = "const n0=" + mockListLength + ";for(let i0=0;i0<n0;i0++){"
	mockIDKey     = "'id-'+mockNumber(c.r,c.o.minNumber,c.o.maxNumber)"
	mockKeyFree   = ";while(attempt0++<5&&used0.has(key0));used0.add(key0);"
)

// TestMock_ObjectBodies: typed is the plain body with its types, and scriptc the body where only data is written.
func TestMock_ObjectBodies(t *testing.T) {
	for _, row := range []struct {
		name                  string
		nodes                 []*reflection.RunType
		plain, typed, scriptc string
	}{
		{"{}", mockObjectGraph(),
			"return {}",
			"return {}", ""},
		{"{a, 'is-on'}", mockObjectGraph(mockMember{name: "a", item: "boo"}, mockMember{name: "is-on", item: "nul"}),
			"return {a:mockBoolean(c.r),'is-on':null}",
			"return {a:mockBoolean(c.r),'is-on':null}", ""},
		{"{a, b?}", mockObjectGraph(mockMember{name: "a", item: "boo"}, mockMember{name: "b?", item: "boo"}),
			"return {a:mockBoolean(c.r),b:" + mockAbsentB + "?undefined:mockBoolean(c.r)}",
			"return {a:mockBoolean(c.r),b:" + mockAbsentB + "?undefined:mockBoolean(c.r)} as T_root", ""},
		{"{b?: never}", mockObjectGraph(mockMember{name: "b?", item: "nvr"}),
			"return {...({b:(void(" + mockAbsentB + "),undefined)})}",
			"return {...({b:(void(" + mockAbsentB + "),undefined!)} as object)}", "const record0:T_root={};(void(" + mockAbsentB + "),undefined!);return record0"},
		{"{b?}, hidden from a spread", mockObjectGraph(mockMember{name: "b?", item: "boo", change: mockHiddenMember}),
			"return {...ctxFn0(c)}",
			"return {...ctxFn0(c)} as T_root", ""},
		{"{toString?}, hidden from a spread", mockObjectGraph(mockMember{name: "toString?", item: "boo", change: mockHiddenMember}),
			"return {toString:" + strings.Replace(mockAbsentB, "'b'", "'toString'", 1) + "?undefined:mockBoolean(c.r)}",
			"return {toString:" + strings.Replace(mockAbsentB, "'b'", "'toString'", 1) + "?undefined:mockBoolean(c.r)} as T_root", ""},
		{"{b?: symbol, a}, b hidden from a spread", mockObjectGraph(mockMember{name: "b?", item: "sym", change: mockHiddenMember}, mockMember{name: "a", item: "nul"}),
			"return {...(ctxFn0(c)),a:null}", "return {...(ctxFn0(c) as object),a:null}",
			"return {a:(void(" + mockAbsentB + "?undefined:mockSymbol(" + mockSymbolArg + ")),(null))}"},
		{"names with a quote, a backslash and a digit", mockObjectGraph(mockMember{name: "it's", item: "nul"}, mockMember{name: "\\", item: "nul"}, mockMember{name: "1", item: "nul"}),
			`return {'it\'s':null,'\\':null,'1':null}`, `return {'it\'s':null,'\\':null,'1':null}`, ""},
		{"{go(): void, b: symbol, a}", mockObjectGraph(mockMember{name: "go", change: mockMethodMember}, mockMember{name: "b", item: "sym"}, mockMember{name: "a", item: "nul"}),
			"return {...((c.o.nonDataTypes?{go:()=>undefined}:{})),...({b:mockSymbol(" + mockSymbolArg + ")}),a:null}",
			"return {...((c.o.nonDataTypes?{go:()=>undefined}:{}) as object),...({b:mockSymbol(" + mockSymbolArg + ")} as object),a:null}", "return {a:(void(mockSymbol(" + mockSymbolArg + ")),(null))}"},
		{"{[tag], __proto__, a}", mockObjectGraph(mockMember{name: "\xFE@tag", item: "boo"}, mockMember{name: "__proto__", item: "boo"}, mockMember{name: "a", item: "nul"}),
			"return {a:(void(mockBoolean(c.r)),void(mockBoolean(c.r)),(null))}",
			"return {a:(void(mockBoolean(c.r)),void(mockBoolean(c.r)),(null))}", ""},
		{"{a, [tag]}", mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{name: "\xFE@tag", item: "boo"}),
			"const record0={a:null};mockBoolean(c.r);return record0",
			"const record0:T_root={a:null};mockBoolean(c.r);return record0", ""},
		{"{[tag]: never}", mockObjectGraph(mockMember{name: "\xFE@tag", item: "nvr"}),
			"return {}",
			"return {}", ""},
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
			"const record0={};const used0=new Set();" + mockKeyCount + "let key0,attempt0=0;do key0=" + mockIDKey + mockKeyFree + "record0[key0]=null}return record0",
			"const record0:T_root={};const used0=new Set<string>();" + mockKeyCount + "let key0:string,attempt0=0;do key0=(" + mockIDKey + ") as T_tpl" + mockKeyFree + "record0[key0]=null}return record0", ""},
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

// TestMock_ObjectsOnTheWalker: a member the family has no code for leaves the whole object without entry or diagnostic.
func TestMock_ObjectsOnTheWalker(t *testing.T) {
	childless := func(member *reflection.RunType) { member.Child = nil }
	date := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"}
	formatted := &reflection.RunType{ID: "fmt", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "email"}}
	rows := map[string][]*reflection.RunType{
		"{a: Date}":                    append(mockObjectGraph(mockMember{name: "a", item: "date"}), date),
		"{a: null, b?: Date}":          append(mockObjectGraph(mockMember{name: "a", item: "nul"}, mockMember{name: "b?", item: "date"}), date),
		"Record<string, Date>":         append(mockObjectGraph(mockMember{item: "date", change: mockIndexed("str")}), date),
		"Record<Email, null>":          append(mockObjectGraph(mockMember{item: "nul", change: mockIndexed("fmt")}), formatted),
		"a property with no child":     mockObjectGraph(mockMember{name: "a", change: childless}),
		"a key kind with no numbering": mockObjectGraph(mockMember{item: "nul", change: mockIndexed("boo")}),
		"{a: boolean | null}": append(mockObjectGraph(mockMember{name: "a", item: "uni"}),
			&reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("boo"), makeRef("nul")}}),
		"{'': null}":       mockObjectGraph(mockMember{name: "", item: "nul"}),
		"{'þ@x': null}":    mockObjectGraph(mockMember{name: "þ@x", item: "nul"}),
		"{'þ@x'(): void}":  mockObjectGraph(mockMember{name: "þ@x", change: mockMethodMember}),
		"{a?: () => void}": mockObjectGraph(mockMember{name: "a?", item: "fun"}),
	}
	for name, add := range map[string]func(node *reflection.RunType){
		"format": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject"}
		},
		"patternProperties": func(node *reflection.RunType) {
			node.PatternProps = []*reflection.PatternPropCheck{{Value: makeRef("boo")}}
		},
		"propertyNames": func(node *reflection.RunType) { node.PropNames = []*reflection.RunType{makeRef("boo")} },
	} {
		object := mockObjectOf("root", mockMember{name: "a", item: "boo"})
		add(object[0])
		rows["object, "+name] = mockGraph(object...)
	}
	for name, nodes := range rows {
		if text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions}); text != "" {
			t.Errorf("%s: %s", name, text)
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
		!strings.HasSuffix(text, "return {...record0,...indexed0} as T_root}") {
		t.Errorf("mixed-index-signature-write keeps the index keys apart: %s", text)
	}
}

// TestMock_ObjectContexts: a member reads its object's context, an index value the item's; `c` is the root's.
func TestMock_ObjectContexts(t *testing.T) {
	object := mockObjectOf("in", mockMember{name: "a", item: "boo"}, mockMember{name: "b?", item: "boo"}, mockMember{name: "row", item: "row"},
		mockMember{name: "hid?", item: "boo", change: mockHiddenMember}, mockMember{name: "\xFE@tag", item: "row"}, mockMember{item: "row", change: mockIndexed("str")})
	nodes := append(mockGraph(append(object, mockArrayOf("root", "in"), mockArrayNamed("row", "boo", "Row"))...), &reflection.RunType{ID: "str", Kind: reflection.KindString})
	text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitFunctions})
	hoisted, root, _ := strings.Cut(text, "_root(c){")
	if regexp.MustCompile(`\bc[.,)]`).MatchString(hoisted) {
		t.Errorf("a nested object reads the root's context: %s", hoisted)
	}
	for _, want := range []string{"a:mockBoolean(item0.r)", "item0.r.float()>mockPropertyProbability('b',item0.o.", "mockInt(item0.r,0,item0.o.maxRandomItemsLength)",
		"=mockItemContext(item0)", "row:HITP_row.fn(item0)", "=function(item0){const own0=item0.r.float()>", "};HITP_row.fn(item0);", "indexed0['key'+i0]=HITP_row.fn(item1)"} {
		if !strings.Contains(hoisted+root, want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
}

// TestMock_IndexKeyKinds: a key kind with no code leaves the record on the walker.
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
