package resolver

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
)

// TestDropUnresolvedWireModules: a module naming a missing module goes, and so does one naming it in turn; a `WP_`
// naming a type with no parse form is left out while its exact type stays.
func TestDropUnresolvedWireModules(t *testing.T) {
	graph := entrymodules.Graph{}
	add := func(id, text string, imports []string, parseText string, parseImports []string) {
		graph.Add(&entrymodules.Entry{Key: entrymodules.WireDeclKey(id), Kind: entrymodules.KindWireDecl,
			TypeText: text, TypeImports: imports, ParseText: parseText, ParseImports: parseImports})
	}
	add("lost", "W_missing[]", []string{"missing"}, "WP_missing[]", []string{"missing"})
	add("chain", "W_lost", []string{"lost"}, "WP_lost", []string{"lost"})
	add("list", "W_meta[]", []string{"meta"}, "WP_meta[]", []string{"meta"})
	add("meta", "{meta: unknown}", nil, "", nil)
	dropUnresolvedWireModules(graph)
	for _, id := range []string{"lost", "chain"} {
		if graph[entrymodules.WireDeclKey(id)] != nil {
			t.Errorf("%s names a module that is not written, yet stayed", id)
		}
	}
	list := graph[entrymodules.WireDeclKey("list")]
	if list == nil || list.TypeText != "W_meta[]" || list.ParseText != "" || list.ParseImports != nil {
		t.Errorf("list should keep W_ and lose WP_: %+v", list)
	}
	if graph[entrymodules.WireDeclKey("meta")] == nil {
		t.Error("meta has an exact wire and must stay")
	}
}
