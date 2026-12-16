package resolver

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// TestReportUnprintable: the error names the type, or its id when it has no name.
func TestReportUnprintable(t *testing.T) {
	var sink []diagnostics.Diagnostic
	reportUnprintable(diagnostics.CodeWireTypeUnprintable, "abc", &reflection.RunType{TypeName: "Odd"}, &sink)
	reportUnprintable(diagnostics.CodeValueTypeUnprintable, "xyz", &reflection.RunType{Kind: reflection.KindTuple}, &sink)
	reportUnprintable(diagnostics.CodeWireTypeUnprintable, "abc", &reflection.RunType{}, nil)
	if len(sink) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", sink)
	}
	if sink[0].Code != diagnostics.CodeWireTypeUnprintable || sink[0].Args[0] != "Odd" {
		t.Errorf("the wire error should name Odd: %+v", sink[0])
	}
	if sink[1].Code != diagnostics.CodeValueTypeUnprintable || sink[1].Args[0] != "tuple xyz" {
		t.Errorf("the value error should name an unnamed type by kind and id: %+v", sink[1])
	}
}

// TestAddTypeModules_UnprintableFailsLoudly: on a plain typed target an unprintable W_ / T_ gets no module and one
// diagnostic per id, however many functions name it; the reference stays so the type check fails beside it.
func TestAddTypeModules_UnprintableFailsLoudly(t *testing.T) {
	good := &reflection.RunType{ID: "good", Kind: reflection.KindString}
	bad := &reflection.RunType{ID: "bad", Kind: reflection.KindParameter, Name: "p", Child: good}
	nodes := map[string]*reflection.RunType{"good": good, "bad": bad}
	resolve := func(id string) *reflection.RunType { return nodes[id] }
	graph := entrymodules.Graph{}
	for _, key := range []string{"aaaa_bad", "bbbb_bad"} {
		graph.Add(&entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeFn, FamilyTag: "jdCL",
			Args: []string{"function(v: W_bad): T_bad{return v as never}"}})
	}
	var sink []diagnostics.Diagnostic
	addTypeModules(graph, resolve, typefunctions.RenderOpts{DiagSink: &sink})
	codes := map[string]int{}
	for _, diag := range sink {
		codes[diag.Code]++
	}
	if codes[diagnostics.CodeWireTypeUnprintable] != 1 || codes[diagnostics.CodeValueTypeUnprintable] != 1 {
		t.Errorf("want one wire and one value diagnostic, got %v", codes)
	}
	for key := range graph {
		if key == entrymodules.WireTypeDeclKey("bad") || key == entrymodules.TypeDeclKey("bad") {
			t.Errorf("an unprintable type got a module: %s", key)
		}
	}
	for _, key := range []string{"aaaa_bad", "bbbb_bad"} {
		if len(graph[key].WireTypeImports) != 0 {
			t.Errorf("%s imports a wire module that does not exist: %v", key, graph[key].WireTypeImports)
		}
	}
}

// TestAddTypeModules_CompactModules: a positional object gets its own c/ module naming its nested C_ types; a type
// whose compact wire is its clone wire aliases W_<id>.
func TestAddTypeModules_CompactModules(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: num},
		{Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Optional: true, Child: str}}}
	outer := &reflection.RunType{ID: "outer", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "inner", IsSafeName: true, Child: inner}}}
	list := &reflection.RunType{ID: "list", Kind: reflection.KindArray, Child: str}
	nodes := map[string]*reflection.RunType{"str": str, "num": num, "inner": inner, "outer": outer, "list": list}
	resolve := func(id string) *reflection.RunType { return nodes[id] }
	graph := entrymodules.Graph{}
	graph.Add(&entrymodules.Entry{Key: "aaaa_outer", Kind: entrymodules.KindTypeFn, FamilyTag: "jdCO",
		Args: []string{"function(v: C_outer, l: C_list): T_outer{return v as never}"}})
	var sink []diagnostics.Diagnostic
	addTypeModules(graph, resolve, typefunctions.RenderOpts{DiagSink: &sink})
	if len(sink) != 0 {
		t.Fatalf("no diagnostics expected, got %+v", sink)
	}
	for key, want := range map[string]string{
		entrymodules.CompactTypeDeclKey("outer"): "[C_inner]",
		entrymodules.CompactTypeDeclKey("inner"): "[number, string | 0]",
		entrymodules.CompactTypeDeclKey("list"):  "W_list",
	} {
		entry := graph[key]
		if entry == nil {
			t.Errorf("%s: no module", key)
			continue
		}
		if entry.TypeText != want {
			t.Errorf("%s = %q, want %q", key, entry.TypeText, want)
		}
	}
	if imports := graph["aaaa_outer"].CompactTypeImports; len(imports) != 2 {
		t.Errorf("the function imports both compact types, got %v", imports)
	}
	if graph[entrymodules.WireTypeDeclKey("list")] == nil {
		t.Errorf("the C_list alias needs its w/ module")
	}
}

// TestAddTypeModules_CompactRegisteredClasses: a class with `serialize` writes its serialize wire in both forms, so
// its C_ aliases W_; a class registered without it is encoded positionally like any object.
func TestAddTypeModules_CompactRegisteredClasses(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	classOf := func(id, name string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, TypeName: name, ClassRef: &reflection.ClassRef{Name: name},
			Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "n", IsSafeName: true, Child: num}}}
	}
	nodes := map[string]*reflection.RunType{"num": num, "str": str, "ser": classOf("ser", "Ser"), "plain": classOf("plain", "Plain")}
	resolve := func(id string) *reflection.RunType { return nodes[id] }
	graph := entrymodules.Graph{}
	graph.Add(&entrymodules.Entry{Key: "aaaa_ser", Kind: entrymodules.KindTypeFn, FamilyTag: "jdCO",
		Args: []string{"function(v: C_ser, p: C_plain): T_ser{return v as never}"}})
	var sink []diagnostics.Diagnostic
	addTypeModules(graph, resolve, typefunctions.RenderOpts{DiagSink: &sink, ClassRegistrations: map[string]typefunctions.ClassRegistration{
		"ser":   {HasSerialize: true, SerializeID: "str", TypeImport: "import type {Ser as C_ser} from '../ser.ts';"},
		"plain": {TypeImport: "import type {Plain as C_plain} from '../plain.ts';"},
	}, ClassWires: map[string]string{"ser": "str"}})
	if len(sink) != 0 {
		t.Fatalf("no diagnostics expected, got %+v", sink)
	}
	for key, want := range map[string]string{
		entrymodules.CompactTypeDeclKey("ser"):   "W_ser",
		entrymodules.CompactTypeDeclKey("plain"): "[number]",
	} {
		if entry := graph[key]; entry == nil || entry.TypeText != want {
			t.Errorf("%s = %+v, want %q", key, entry, want)
		}
	}
}

// TestAddTypeModules_UnprintableCompactFailsLoudly: a C_ the compact printer refuses gets no module and one diagnostic.
func TestAddTypeModules_UnprintableCompactFailsLoudly(t *testing.T) {
	good := &reflection.RunType{ID: "good", Kind: reflection.KindString}
	bad := &reflection.RunType{ID: "bad", Kind: reflection.KindParameter, Name: "p", Child: good}
	nodes := map[string]*reflection.RunType{"good": good, "bad": bad}
	resolve := func(id string) *reflection.RunType { return nodes[id] }
	graph := entrymodules.Graph{}
	graph.Add(&entrymodules.Entry{Key: "aaaa_bad", Kind: entrymodules.KindTypeFn, FamilyTag: "jdCO",
		Args: []string{"function(v: C_bad): string{return v as never}"}})
	var sink []diagnostics.Diagnostic
	addTypeModules(graph, resolve, typefunctions.RenderOpts{DiagSink: &sink})
	if len(sink) != 1 || sink[0].Code != diagnostics.CodeWireTypeUnprintable {
		t.Errorf("want one wire diagnostic, got %+v", sink)
	}
	if graph[entrymodules.CompactTypeDeclKey("bad")] != nil || len(graph["aaaa_bad"].CompactTypeImports) != 0 {
		t.Errorf("an unprintable compact type got a module or an import")
	}
}

// TestAddTypeModules_BareWhileBug2IsOpen: typed T_ modules stay bare until tuple-branded-string-members is fixed.
func TestAddTypeModules_BareWhileBug2IsOpen(t *testing.T) {
	email := &reflection.RunType{ID: "email", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{
		Name: "stringFormat", Params: map[string]any{"mockSamples": []any{"a"}}}}
	meta := &reflection.RunType{ID: "meta", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "tag", IsSafeName: true, Optional: true, Child: &reflection.RunType{ID: "one", Kind: reflection.KindLiteral, Literal: 1.0}}}}
	user := &reflection.RunType{ID: "user", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "email", IsSafeName: true, Child: email},
		{Kind: reflection.KindPropertySignature, Name: "id", IsSafeName: true, Child: &reflection.RunType{ID: "id", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{meta}}},
	}}
	nodes := map[string]*reflection.RunType{"user": user, "email": email, "meta": meta}
	resolve := func(id string) *reflection.RunType { return nodes[id] }
	typeText := func(profile target.Profile) *entrymodules.Entry {
		graph := entrymodules.Graph{}
		graph.Add(&entrymodules.Entry{Key: "aaaa_user", Kind: entrymodules.KindTypeFn, FamilyTag: "vλl",
			Args: []string{"function(v: T_user): boolean{return true}"}})
		addTypeModules(graph, resolve, typefunctions.RenderOpts{Profile: profile})
		return graph[entrymodules.TypeDeclKey("user")]
	}
	open := target.MustNew(constants.TargetScriptc, constants.EmitTS, true)
	if bare := typeText(open); bare == nil || bare.TypeText != "{email: string; id: string}" || len(bare.FormatImports) != 0 {
		t.Errorf("while bug 2 is open T_user is bare, got %+v", bare)
	}
	// A Node TS emit is a typed build too, so its T_ modules are bare as well.
	node := target.MustNew(constants.TargetJS, constants.EmitTS, true)
	if bare := typeText(node); bare == nil || bare.TypeText != "{email: string; id: string}" || len(bare.FormatImports) != 0 {
		t.Errorf("a Node TS emit prints T_user bare too, got %+v", bare)
	}
	branded := typeText(open.WithFixed("tuple-branded-string-members"))
	if branded == nil || !strings.Contains(branded.TypeText, "TF.String<{mockSamples: ['a']}>") || !strings.Contains(branded.TypeText, "id: string & T_meta") {
		t.Errorf("once bug 2 is fixed T_user keeps its brands, got %+v", branded)
	}
}
