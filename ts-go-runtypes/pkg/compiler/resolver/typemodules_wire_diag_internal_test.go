package resolver

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
			TypeNames: []codenode.TypeName{{Module: codenode.WireType, ID: "bad"}, {Module: codenode.ValueType, ID: "bad"}}})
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
		TypeNames: []codenode.TypeName{{Module: codenode.CompactType, ID: "outer"}, {Module: codenode.CompactType, ID: "list"}, {Module: codenode.ValueType, ID: "outer"}}})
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
		TypeNames: []codenode.TypeName{{Module: codenode.CompactType, ID: "ser"}, {Module: codenode.CompactType, ID: "plain"}, {Module: codenode.ValueType, ID: "ser"}}})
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

// TestAddTypeModules_ClassHandlerImportsItsNames: the names a handler module lists are the type modules it imports.
func TestAddTypeModules_ClassHandlerImportsItsNames(t *testing.T) {
	class := &reflection.RunType{ID: "point", Kind: reflection.KindClass, TypeName: "Point", ClassRef: &reflection.ClassRef{Name: "Point"}}
	resolve := func(string) *reflection.RunType { return class }
	for _, registration := range []typefunctions.ClassRegistration{
		{}, {HasDeserialize: true}, {HasSerialize: true}, {HasSerialize: true, SerializeOptional: true, HasDeserialize: true},
	} {
		graph := entrymodules.Graph{}
		addTypeModules(graph, resolve, typefunctions.RenderOpts{ClassRegistrations: map[string]typefunctions.ClassRegistration{"point": registration}})
		handler := graph[entrymodules.ClassHandlerDeclKey("point")]
		listed := map[codenode.TypeModule][]string{}
		for _, name := range handler.TypeNames {
			listed[name.Module] = append(listed[name.Module], name.ID)
		}
		for module, imported := range map[codenode.TypeModule][]string{codenode.ValueType: handler.TypeImports, codenode.WireType: handler.WireTypeImports,
			codenode.CompactType: handler.CompactTypeImports, codenode.ClassData: handler.DataTypeImports, codenode.ClassHandler: handler.HandlerImports} {
			if !slices.Equal(listed[module], imported) {
				t.Errorf("%+v: module %v lists %v, but imports %v", registration, module, listed[module], imported)
			}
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
		TypeNames: []codenode.TypeName{{Module: codenode.CompactType, ID: "bad"}}})
	var sink []diagnostics.Diagnostic
	addTypeModules(graph, resolve, typefunctions.RenderOpts{DiagSink: &sink})
	if len(sink) != 1 || sink[0].Code != diagnostics.CodeWireTypeUnprintable {
		t.Errorf("want one wire diagnostic, got %+v", sink)
	}
	if graph[entrymodules.CompactTypeDeclKey("bad")] != nil || len(graph["aaaa_bad"].CompactTypeImports) != 0 {
		t.Errorf("an unprintable compact type got a module or an import")
	}
}

// TestAddTypeModules_AlwaysPlain: T_ modules hold no brand or metadata on any target, whatever the scriptc registry says.
func TestAddTypeModules_AlwaysPlain(t *testing.T) {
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
			TypeNames: []codenode.TypeName{{Module: codenode.ValueType, ID: "user"}}})
		addTypeModules(graph, resolve, typefunctions.RenderOpts{Profile: profile})
		return graph[entrymodules.TypeDeclKey("user")]
	}
	scriptc := target.MustNew(constants.TargetScriptc, constants.EmitTS, true)
	for name, profile := range map[string]target.Profile{
		"scriptc":                 scriptc,
		"node ts":                 target.MustNew(constants.TargetJS, constants.EmitTS, true),
		"every scriptc bug fixed": scriptc.WithEveryFixed(),
	} {
		if plain := typeText(profile); plain == nil || plain.TypeText != "{email: string; id: string}" || len(plain.FormatImports) != 0 {
			t.Errorf("%s: T_user is not plain, got %+v", name, plain)
		}
	}
}
