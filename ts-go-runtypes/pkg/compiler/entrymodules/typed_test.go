package entrymodules

import (
	"strings"
	"testing"
)

// TestRenderGrouped_TypeModules: a type module exports its printed type and imports the ids it names type-only, a
// type-only cycle renders, and type imports never join the runtime deps.
func TestRenderGrouped_TypeModules(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: TypeDeclKey("tree"), Kind: KindTypeDecl, TypeText: "{children: T_list; value: string}", TypeDoc: "Tree",
		TypeImports: []string{"list"}})
	graph.Add(&Entry{Key: TypeDeclKey("list"), Kind: KindTypeDecl, TypeText: "T_tree[]", TypeImports: []string{"tree"}})
	graph.Add(&Entry{Key: "abcd_tree", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"tree"},
		ArgsText: "'abcd_tree','Tree',,,,,function g_abcd_tree(utl: RTUtils): (v: unknown) => v is T_tree{return (v: any): v is T_tree => true}"})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	tree := out["t/tree"]
	for _, want := range []string{"import type {T_list} from 'rtmod:/t/list.js';", "/** Tree */", "export type T_tree = {children: T_list; value: string};"} {
		if !strings.Contains(tree, want) {
			t.Errorf("t/tree lacks %q:\n%s", want, tree)
		}
	}
	if !strings.Contains(out["t/list"], "import type {T_tree} from 'rtmod:/t/tree.js';") {
		t.Errorf("the cycle's other half:\n%s", out["t/list"])
	}
	fn := out["abcd_tree"]
	for _, want := range []string{
		"import type {FnTypeTuple, RTUtils} from '@mionjs/run-types/runtime';",
		"import type {T_tree} from 'rtmod:/t/tree.js';",
		"export const __rt_abcd_tree: any=['val',undefined,undefined,'abcd_tree'",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("the typed fn module lacks %q:\n%s", want, fn)
		}
	}
	if strings.Contains(fn, "()=>[") {
		t.Errorf("a type import joined the deps thunk:\n%s", fn)
	}
}

// TestRenderGrouped_UntypedIgnoresTypeFields: outside emitMode ts nothing typed renders, even with type fields set.
func TestRenderGrouped_UntypedIgnoresTypeFields(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "abcd_x", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"x"}, Ambient: []string{"Bun"}, ArgsText: "'abcd_x','X'"})
	out, err := RenderGrouped(graph, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := out["abcd_x"]; got != "export const __rt_abcd_x=['val',,,'abcd_x','X'];\n" {
		t.Errorf("untyped module = %q", got)
	}
}

func TestRenderGrouped_AmbientDeclarations(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "@acme/app:x", Kind: KindPureFn, Ambient: []string{"Bun", "Bun"}, ArgsText: "'@acme/app:x',[],'return 1;',[]"})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, module := range out {
		if strings.Count(module, "declare const Bun: unknown;") != 1 {
			t.Errorf("want one ambient declaration:\n%s", module)
		}
	}
}

// TestTypeImports_NeverCascadeNorStub: a type import names no runtime dep, so a type module the graph lacks neither
// drops the entry naming it nor gets a missing-entry stub.
func TestTypeImports_NeverCascadeNorStub(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "abcd_tree", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"gone"}, ArgsText: "'abcd_tree','Tree'"})
	if dropped := graph.Cascade(); len(dropped) != 0 {
		t.Errorf("a type import cascaded: %v", dropped)
	}
	graph.AddMissingStubs(nil)
	if len(graph) != 1 {
		t.Errorf("a type import got a stub: %v", graph)
	}
}

// TestRenderGrouped_WireModules: a wire module imports the `W_` / `WP_` names its texts use, aliases `WP_` when the two
// texts agree, leaves it out when the type has no parse form, and an untyped build writes none.
func TestRenderGrouped_WireModules(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: WireDeclKey("union"), Kind: KindWireDecl, TypeDoc: "Pick",
		TypeText: "[0, W_list] | [1, string]", TypeImports: []string{"list"},
		ParseText: "[number, WP_list | string]", ParseImports: []string{"list"}})
	graph.Add(&Entry{Key: WireDeclKey("list"), Kind: KindWireDecl, TypeText: "W_union[]", TypeImports: []string{"union"},
		ParseText: "WP_union[]", ParseImports: []string{"union"}})
	graph.Add(&Entry{Key: WireDeclKey("leaf"), Kind: KindWireDecl, TypeText: "string[]", ParseText: "string[]"})
	graph.Add(&Entry{Key: WireDeclKey("meta"), Kind: KindWireDecl, TypeText: "{meta: unknown}"})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"w/union": "import type {W_list, WP_list} from 'rtmod:/w/list.js';\n/** wire of T_union (Pick) */\n" +
			"export type W_union = [0, W_list] | [1, string];\nexport type WP_union = [number, WP_list | string];\n",
		"w/list": "import type {W_union, WP_union} from 'rtmod:/w/union.js';\n/** wire of T_list */\n" +
			"export type W_list = W_union[];\nexport type WP_list = WP_union[];\n",
		"w/leaf": "/** wire of T_leaf */\nexport type W_leaf = string[];\nexport type WP_leaf = W_leaf;\n",
		"w/meta": "/** wire of T_meta */\nexport type W_meta = {meta: unknown};\n",
	}
	for name, text := range want {
		if out[name] != text {
			t.Errorf("%s\n got %q\nwant %q", name, out[name], text)
		}
	}
	untyped, err := RenderGrouped(graph, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(untyped) != 0 {
		t.Errorf("an untyped build wrote wire modules: %v", untyped)
	}
	if name := ExportName(graph[WireDeclKey("union")]); name != "W_union" {
		t.Errorf("export name %q", name)
	}
}
