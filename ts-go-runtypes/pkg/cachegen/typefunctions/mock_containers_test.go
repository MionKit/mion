package typefunctions

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// mockSlot is a tuple slot: `boo`, `boo?` or `...boo`, boo being the id of its type.
func mockSlot(id, slot string, position int) *reflection.RunType {
	member := &reflection.RunType{ID: id, Kind: reflection.KindTupleMember, Position: &position}
	if name, ok := strings.CutPrefix(slot, "..."); ok {
		slot, member.Flags = name, []string{"rest"}
	} else if name, ok := strings.CutSuffix(slot, "?"); ok {
		slot, member.Optional = name, true
	}
	member.Child = makeRef(slot)
	return member
}

// mockGraph adds the atomic nodes the rows name.
func mockGraph(nodes ...*reflection.RunType) []*reflection.RunType {
	return append([]*reflection.RunType{
		{ID: "boo", Kind: reflection.KindBoolean}, {ID: "nul", Kind: reflection.KindNull}, {ID: "nvr", Kind: reflection.KindNever},
		{ID: "any", Kind: reflection.KindAny},
	}, nodes...)
}

func mockArrayOf(id, item string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: makeRef(item)}
}

func mockTupleOf(id string, slots ...string) []*reflection.RunType {
	tuple := &reflection.RunType{ID: id, Kind: reflection.KindTuple}
	nodes := []*reflection.RunType{tuple}
	for i, slot := range slots {
		member := mockSlot(string(rune('a'+i))+id, slot, i)
		tuple.Children = append(tuple.Children, makeRef(member.ID))
		nodes = append(nodes, member)
	}
	return nodes
}

func mockReadonly(nodes []*reflection.RunType) []*reflection.RunType {
	nodes[0].Readonly = true
	return nodes
}

func mockArrayNamed(id, item, name string) *reflection.RunType {
	array := mockArrayOf(id, item)
	array.TypeName = name
	return array
}

// mockContainerEntry is root's function with the functions hoisted for it, "" for no entry.
func mockContainerEntry(t *testing.T, nodes []*reflection.RunType, opts RenderOpts) string {
	t.Helper()
	var sink []diagnostics.Diagnostic
	opts.DiagSink = &sink
	graph := FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, opts, []ExtraRoot{{ID: "root"}})
	graph.Cascade()
	if len(sink) > 0 {
		t.Errorf("a mock reports nothing: %v", sink)
	}
	_, text, _ := strings.Cut(joinEntries(t, graph), "_root',")
	_, text, _ = strings.Cut(text, "function g_")
	text, _, _ = strings.Cut(text, "return HITP_root}")
	if text != "" && opts.EmitMode == constants.EmitTS {
		for _, read := range mockUnionReads(t, text) {
			t.Errorf("a member is read before the function is out of the union: %s in %s", read, text)
		}
	}
	return purefnLocalNames.Replace(mockSettled(text))
}

// mockUnionReads are the members read from a parameter that can be a function of `values` or its settings.
func mockUnionReads(t *testing.T, factory string) []string {
	t.Helper()
	const path = "/mock.ts"
	file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, "function "+factory+"}", core.ScriptKindTS)
	if len(file.Diagnostics()) > 0 {
		t.Fatalf("does not parse: %s", factory)
	}
	var reads, unions []string
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		outer := len(unions)
		if ast.IsFunctionLike(node) {
			for _, param := range node.Parameters() {
				if of := param.Type(); of != nil && of.Kind == ast.KindUnionType && slices.ContainsFunc(of.AsUnionTypeNode().Types.Nodes, isMockAnswerType) {
					unions = append(unions, param.Name().Text())
				}
			}
		}
		if node.Kind == ast.KindPropertyAccessExpression || node.Kind == ast.KindElementAccessExpression {
			if from := node.Expression(); from.Kind == ast.KindIdentifier && slices.Contains(unions, from.Text()) {
				reads = append(reads, file.Text()[node.Pos():node.End()])
			}
		}
		node.ForEachChild(visit)
		unions = unions[:outer]
		return false
	}
	file.AsNode().ForEachChild(visit)
	return reads
}

func isMockAnswerType(of *ast.Node) bool {
	return of.Kind == ast.KindTypeReference && of.AsTypeReferenceNode().TypeName.Text() == "MockAnswer"
}

// TestMock_UnionReadsAreFound: the check every typed text goes through sees both forms of a read.
func TestMock_UnionReadsAreFound(t *testing.T) {
	factory := func(body string) string {
		return "g_HITP_root(utl){function HITP_root(c:MockCall,v?:MockAnswer<T_root>|V_root):T_root{" + body + "}"
	}
	for body, want := range map[string]int{
		"return [v?.a,v?.['0'],v['b']]":            3,
		"const s0:V_root|undefined=v;return s0?.a": 0,
	} {
		if got := mockUnionReads(t, factory(body)); len(got) != want {
			t.Errorf("%s: got %v, want %d reads", body, got, want)
		}
	}
}

// mockSettled drops the constant that holds the settings, which TestMock_SettlesAnswersFirst pins.
func mockSettled(text string) string {
	return mockSettingsName.ReplaceAllString(mockSettingsLine.ReplaceAllString(text, ""), "v")
}

var (
	mockSettingsLine = regexp.MustCompile(`const s\d+(:V_\w+\|undefined)?=v;`)
	mockSettingsName = regexp.MustCompile(`\bs\d+\b`)
)

// mockCodeless is a kind no type holds.
func mockCodeless() *reflection.RunType {
	return &reflection.RunType{ID: "fmt", Kind: reflection.KindInfer}
}

func mockRootBody(t *testing.T, nodes []*reflection.RunType, opts RenderOpts) string {
	t.Helper()
	_, text, _ := strings.Cut(mockContainerEntry(t, nodes, opts), "function HITP_root")
	return mockDrawOf(text)
}

// mockDrawOf cuts the part of `values` and the answer of a user's function, which TestMock_AnswersFirst pins.
func mockDrawOf(text string) string {
	return strings.NewReplacer("(c,v){", "(c){", mockTypedParams, "(c:MockCall)", mockAnswerBody, "").Replace(text)
}

const (
	mockTypedParams = "(c:MockCall,v?:MockAnswer<T_root>|V_root)"
	mockAnswerBody  = "if(typeof v==='function')return v(c.f.context(c.r));"
)

const (
	mockListLength = "mockInt(c.r,0,c.o.maxRandomItemsLength)"
	mockSlotLength = "mockInt(slot1.r,0,slot1.o.maxRandomItemsLength)"
	mockSlots2     = "const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);"
	mockBooleans   = "const item0=mockItemContext(%);for(let i0=0;i0<n0;i0++){items0.push(mockBooleanOf(item0,v?.items))}"
)

func TestMock_ContainerBodies(t *testing.T) {
	booleansOf := func(call string) string { return strings.Replace(mockBooleans, "%", call, 1) }
	for _, row := range []struct {
		name         string
		nodes        []*reflection.RunType
		plain, typed string
	}{
		{"boolean[]", mockGraph(mockArrayOf("root", "boo")),
			"const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";" + booleansOf("c") + "return items0",
			"const items0:T_boo[]=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";" + booleansOf("c") + "return items0"},
		// The items read no context, so none is made.
		{"null[]", mockGraph(mockArrayOf("root", "nul")),
			"const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(typeof v?.items==='function'?v.items(item0.f.context(item0.r)):null)}return items0",
			"const items0:T_nul[]=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){items0.push(typeof v?.items==='function'?v.items(item0.f.context(item0.r)):null)}return items0"},
		{"never[]", mockGraph(mockArrayOf("root", "nvr")),
			"const items0=[];v?.length??c.o.arrayLength??" + mockListLength + ";if(v)c.f.reached(v,v.length,items0.length);return items0",
			"const items0:T_nvr[]=[];v?.length??c.o.arrayLength??" + mockListLength + ";if(v)c.f.reached(v,v.length,items0.length);return items0"},
		{"[]", mockGraph(mockTupleOf("root")...), "return []", "return [] as T_root"},
		{"[boolean, null]", mockGraph(mockTupleOf("root", "boo", "nul")...),
			"const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);return [mockBooleanOf(slot0,v?.['0']),typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):null]",
			"const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);return [mockBooleanOf(slot0,v?.['0']),typeof v?.['1']==='function'?v['1'](slot1.f.context(slot1.r)):null] as T_root"},
		{"[boolean?, never?]", mockGraph(mockTupleOf("root", "boo?", "nvr?")...),
			"const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);const items0=[typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):v?.['0']===undefined&&slot0.r.float()>slot0.o.optionalProbability?undefined:mockBooleanOf(slot0),v?.['1']===undefined?(void(v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability),undefined):slot1.f.impossible(0)];return items0",
			"const slot0=mockSlotContext(c,0);const slot1=mockSlotContext(c,1);const items0:T_root[number][]=[typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):v?.['0']===undefined&&slot0.r.float()>slot0.o.optionalProbability?undefined:mockBooleanOf(slot0),v?.['1']===undefined?(void(v?.['1']===undefined&&slot1.r.float()>slot1.o.optionalProbability),undefined):slot1.f.impossible(0)];return items0 as T_root"},
		{"[boolean?]", mockGraph(mockTupleOf("root", "boo?")...),
			"const slot0=mockSlotContext(c,0);return [typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):v?.['0']===undefined&&slot0.r.float()>slot0.o.optionalProbability?undefined:mockBooleanOf(slot0)]",
			"const slot0=mockSlotContext(c,0);return [typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):v?.['0']===undefined&&slot0.r.float()>slot0.o.optionalProbability?undefined:mockBooleanOf(slot0)] as T_root"},
		{"[boolean, ...boolean[], null]", mockGraph(mockTupleOf("root", "boo", "...boo", "nul")...),
			"" + mockSlots2 + "const slot2=mockSlotContext(c,2);const items0=[mockBooleanOf(slot0,v?.['0'])];const n0=" + mockSlotLength + ";const item0=mockItemContext(slot1);for(let i0=0;i0<n0;i0++){items0.push(mockBooleanOf(item0))}items0.push(typeof v?.['2']==='function'?v['2'](slot2.f.context(slot2.r)):null);return items0",
			"" + mockSlots2 + "const slot2=mockSlotContext(c,2);const items0:T_root[number][]=[mockBooleanOf(slot0,v?.['0'])];const n0=" + mockSlotLength + ";const item0=mockItemContext(slot1);for(let i0=0;i0<n0;i0++){items0.push(mockBooleanOf(item0))}items0.push(typeof v?.['2']==='function'?v['2'](slot2.f.context(slot2.r)):null);return items0 as T_root"},
		{"readonly [null, ...never[]]", mockGraph(mockReadonly(mockTupleOf("root", "nul", "...nvr"))...),
			"" + mockSlots2 + "const items0=[typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):null];" + mockSlotLength + ";return items0",
			"" + mockSlots2 + "const items0:T_root[number][]=[typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):null];" + mockSlotLength + ";return items0 as ReadonlyArray<T_root[number]> as T_root"},
	} {
		if got := mockRootBody(t, row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); got != "(c){"+row.plain+"}" {
			t.Errorf("%s, plain:\n got %s\nwant (c){%s}", row.name, got, row.plain)
		}
		// optional-rest-tuple-value changes nothing here, fixed or not.
		for name, profile := range map[string]target.Profile{"typed": target.TypedOutput(), "scriptc": scriptcProfile(), "scriptc fixed": scriptcProfile().WithFixed("optional-rest-tuple-value")} {
			got := mockRootBody(t, row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if got != "(c:MockCall):T_root{"+row.typed+"}" && got != "(_c:MockCall):T_root{"+row.typed+"}" {
				t.Errorf("%s, %s:\n got %s\nwant %s", row.name, name, got, row.typed)
			}
		}
	}
}

// mockContainerRows are types with an entry.
var mockContainerRows = map[string][]*reflection.RunType{
	"any[]":                          mockGraph(mockArrayOf("root", "any")),
	"boolean[][]":                    mockGraph(mockArrayOf("root", "arr"), mockArrayOf("arr", "boo")),
	"[never]":                        mockGraph(mockTupleOf("root", "nvr")...),
	"[boolean, never][]":             mockGraph(append(mockTupleOf("in", "boo", "nvr"), mockArrayOf("root", "in"))...),
	"[...boolean[], null]":           mockGraph(mockTupleOf("root", "...boo", "nul")...),
	"[boolean?, ...any[]]":           mockGraph(mockTupleOf("root", "boo?", "...any")...),
	"[boolean[], [any]][]":           mockGraph(append(append(mockTupleOf("in", "arr", "tup"), mockTupleOf("tup", "any")...), mockArrayOf("arr", "boo"), mockArrayOf("root", "in"))...),
	"[Row, Row]":                     mockGraph(append(mockTupleOf("root", "row", "row"), mockArrayNamed("row", "boo", "Row"))...),
	"readonly [any, ...[boolean][]]": mockGraph(append(mockReadonly(mockTupleOf("root", "any", "...in")), mockTupleOf("in", "boo")...)...),
}

// TestMock_ContainersTyped: no untyped word, a hoisted item function's context included.
func TestMock_ContainersTyped(t *testing.T) {
	for name, nodes := range mockContainerRows {
		for _, profile := range []target.Profile{{}, scriptcProfile()} {
			text := mockContainerEntry(t, nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: profile})
			if text == "" || untypedWord.MatchString(strings.ReplaceAll(text, "T_any", "")) {
				t.Errorf("%s: missing or untyped: %s", name, text)
			}
		}
	}
}

// TestMock_ContainerContexts: an inlined child reads its own context; `c` is the root's.
func TestMock_ContainerContexts(t *testing.T) {
	text := mockContainerEntry(t, mockContainerRows["[boolean[], [any]][]"], RenderOpts{EmitMode: constants.EmitFunctions})
	hoisted, root, _ := strings.Cut(mockDrawOf(text), "_root(c){")
	if regexp.MustCompile(`\bc[.,)]`).MatchString(hoisted) {
		t.Errorf("a nested mock reads the root's context: %s", hoisted)
	}
	want := "const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);"
	if !strings.HasPrefix(root, want) || strings.Contains(strings.TrimPrefix(root, want), "c.") {
		t.Errorf("got %s, want only %s to read the root's context", root, want)
	}
	named := mockContainerEntry(t, mockContainerRows["[Row, Row]"], RenderOpts{EmitMode: constants.EmitFunctions})
	if !strings.Contains(named, "_row.fn(slot0,v?.['0'])") || !strings.Contains(named, "_row.fn(slot1,v?.['1'])") {
		t.Errorf("a named array is called with its slot's context: %s", named)
	}
}

// TestMock_ContainersWithoutCode: an item no type can hold is an internal error, as in every family.
func TestMock_ContainersWithoutCode(t *testing.T) {
	none := mockCodeless()
	checkMockCodeless(t, map[string][]*reflection.RunType{
		"infer[]":                mockGraph(none, mockArrayOf("root", "fmt")),
		"[boolean, infer?]":      mockGraph(append(mockTupleOf("root", "boo", "fmt?"), none)...),
		"[boolean, ...infer[]]":  mockGraph(append(mockTupleOf("root", "boo", "...fmt"), none)...),
		"an array with no child": mockGraph(&reflection.RunType{ID: "root", Kind: reflection.KindArray}),
	})
}

func checkMockCodeless(t *testing.T, rows map[string][]*reflection.RunType) {
	t.Helper()
	for name, nodes := range rows {
		graph := FamilyByKey("mock").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitFunctions}, []ExtraRoot{{ID: "root"}})
		graph.Cascade()
		if entry := graph[operations.PlainHash("mock")+"_root"]; entry == nil || entry.Throw == nil || entry.Throw.Code != diagnostics.CodeUnsupportedLeafNoCode {
			t.Errorf("%s: %+v, want a throw with %s", name, entry, diagnostics.CodeUnsupportedLeafNoCode)
		}
	}
}

func checkMockWrongRules(t *testing.T, rows map[string][]*reflection.RunType) {
	t.Helper()
	for name, nodes := range rows {
		for _, opts := range []RenderOpts{{EmitMode: constants.EmitFunctions}, {EmitMode: constants.EmitTS, Profile: scriptcProfile()}} {
			if text := mockContainerEntry(t, nodes, opts); !strings.HasSuffix(text, "throw new Error("+quoteJS(mockWrongRules)+")}") {
				t.Errorf("%s: %s", name, text)
			}
		}
	}
}

func TestMock_ContainersOfWrongRules(t *testing.T) {
	rows := map[string][]*reflection.RunType{}
	rule := map[string]func(node *reflection.RunType){
		"counts no value meets": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"minItems": 3.0, "maxItems": 1.0}}
		},
		"count that is a text": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"maxItems": "2"}}
		},
		"uniqueItems that is a number": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: map[string]any{"uniqueItems": 1.0}}
		},
		"format of another kind": func(node *reflection.RunType) {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedSet"}
		},
		"contains more than its own limit": func(node *reflection.RunType) {
			node.Contains = []*reflection.ContainsCheck{{Child: makeRef("boo"), Min: 2, Max: 1}}
		},
	}
	for name, add := range rule {
		array, tuple := mockArrayOf("root", "boo"), mockTupleOf("root", "boo")
		add(array)
		add(tuple[0])
		maps.Copy(rows, map[string][]*reflection.RunType{"array, " + name: mockGraph(array), "tuple, " + name: mockGraph(tuple...)})
	}
	checkMockWrongRules(t, rows)
}

// TestMock_NotANumber: an enum whose only value is NaN is mocked as NaN.
func TestMock_NotANumber(t *testing.T) {
	notANumber := &reflection.RunType{ID: "nan", Kind: reflection.KindLiteral, Literal: math.NaN()}
	if got := mockRootBody(t, mockGraph(notANumber, mockArrayOf("root", "nan")), RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(got, ":NaN)}") {
		t.Errorf("got %s", got)
	}
}
