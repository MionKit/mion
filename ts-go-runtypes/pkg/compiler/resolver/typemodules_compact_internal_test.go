package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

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
