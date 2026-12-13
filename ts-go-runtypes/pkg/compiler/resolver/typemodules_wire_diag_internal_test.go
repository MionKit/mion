package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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
