package entrymodules

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
)

// TestRenderGrouped_TypeModules: a type module exports its printed type and imports the ids it names type-only, a
// type-only cycle renders, and type imports never join the runtime deps.
func TestRenderGrouped_TypeModules(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: TypeDeclKey("tree"), Kind: KindTypeDecl, TypeText: "{children: T_list; value: string}", TypeDoc: "Tree",
		TypeImports: []string{"list"}})
	graph.Add(&Entry{Key: TypeDeclKey("list"), Kind: KindTypeDecl, TypeText: "T_tree[]", TypeImports: []string{"tree"}})
	factory := "function g_abcd_tree(utl: RTUtils): (v: unknown) => v is T_tree{return (v: any): v is T_tree => true}"
	graph.Add(&Entry{Key: "abcd_tree", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"tree"},
		TypeNames: []codenode.TypeName{{Module: codenode.ValueType, ID: "tree"}, codenode.RTUtils},
		Args:      []string{"'abcd_tree'", "'Tree'", "", "", "", "", factory}})
	out, err := RenderGrouped(graph, nil, true, importpath.VirtualModules)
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
		"import type {FnTypeEntry, RTUtils} from '@mionjs/run-types/runtime';",
		"import type {T_tree} from 'rtmod:/t/tree.js';",
		"export const __rt_abcd_tree: FnTypeEntry={familyTag:'val',rtFnHash:'abcd_tree',typeName:'Tree',createRTFn:" + factory + "};",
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
	graph.Add(&Entry{Key: "abcd_x", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"x"}, Ambient: []string{"Bun"}, Args: []string{"'abcd_x'", "'X'"}})
	out, err := RenderGrouped(graph, nil, false, importpath.VirtualModules)
	if err != nil {
		t.Fatal(err)
	}
	if got := out["abcd_x"]; got != "export const __rt_abcd_x=['val',,,'abcd_x','X'];\n" {
		t.Errorf("untyped module = %q", got)
	}
}

func TestRenderGrouped_AmbientDeclarations(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "@acme/app:x", Kind: KindPureFn, Ambient: []string{"Bun", "Bun"}, Args: []string{"'@acme/app:x'", "[]", "'return 1;'", "[]"}})
	out, err := RenderGrouped(graph, nil, true, importpath.VirtualModules)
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
	graph.Add(&Entry{Key: "abcd_tree", Kind: KindTypeFn, FamilyTag: "val", TypeImports: []string{"gone"}, Args: []string{"'abcd_tree'", "'Tree'"}})
	if dropped := graph.Cascade(); len(dropped) != 0 {
		t.Errorf("a type import cascaded: %v", dropped)
	}
	graph.AddMissingStubs(nil)
	if len(graph) != 1 {
		t.Errorf("a type import got a stub: %v", graph)
	}
}

// TestRenderGrouped_SchemaFnImportsJsonSchemaDoc: a typed jsc module imports the JsonSchemaDoc its factory names.
func TestRenderGrouped_SchemaFnImportsJsonSchemaDoc(t *testing.T) {
	graph := Graph{}
	factory := "function g_wxyz_doc(utl: RTUtils): () => JsonSchemaDoc{return (v?: undefined): JsonSchemaDoc => ({})}"
	graph.Add(&Entry{Key: "wxyz_doc", Kind: KindTypeFn, FamilyTag: "jsc", TypeNames: []codenode.TypeName{codenode.RTUtils, codenode.JsonSchemaDoc},
		Args: []string{"'wxyz_doc'", "'Doc'", "", "", "", "", factory}})
	out, err := RenderGrouped(graph, nil, true, importpath.VirtualModules)
	if err != nil {
		t.Fatal(err)
	}
	if want := "import type {FnTypeEntry, JsonSchemaDoc, RTUtils} from '@mionjs/run-types/runtime';"; !strings.Contains(out["wxyz_doc"], want) {
		t.Errorf("the typed jsc module lacks %q:\n%s", want, out["wxyz_doc"])
	}
}

func headerLines(module string) string {
	var lines []string
	for _, line := range strings.Split(module, "\n") {
		if strings.HasPrefix(line, "import type {") && strings.Contains(line, "'@mionjs/run-types") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func typedModules(t *testing.T, grouping Grouping, entries ...*Entry) map[string]string {
	t.Helper()
	graph := Graph{}
	for _, entry := range entries {
		graph.Add(entry)
	}
	out, err := RenderGrouped(graph, grouping, true, importpath.VirtualModules)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Only recorded names import: a property, a string, a type's name or a class key spelling one does not.
func TestTypedHeader_ImportsWhatTheEntrySays(t *testing.T) {
	const runtime = "'@mionjs/run-types/runtime';"
	out := typedModules(t, nil,
		&Entry{Key: "fn_text", Kind: KindTypeFn, FamilyTag: "val", TypeNames: []codenode.TypeName{codenode.RTUtils, {Module: codenode.WireType, ID: "x"}},
			Args: []string{"'fn_text'", "'X'", "", "", "", "", "function g(utl: RTUtils){return (v: any) => v.PureFnId === 'JsonSchemaDoc'}"}},
		&Entry{Key: "fn_errors", Kind: KindTypeFn, FamilyTag: "verr", TypeNames: []codenode.TypeName{codenode.RTValidationError, codenode.RTUtils, codenode.RTValidationErrorPathSegment},
			Args: []string{"'fn_errors'", "'X'"}},
		&Entry{Key: "rows", Kind: KindRunTypeBundle, Module: "rts/a", Args: []string{"'rows'"}, Rows: [][]string{{"'a'", "3", "", "'MissingEntry'"}}},
		&Entry{Key: "node", Kind: KindRunType, Args: []string{"'node'", "3"}, InitBody: "c('node').child=1;\n"},
		&Entry{Key: "facade", Kind: KindRunTypeFacade, Args: []string{"'facade'"}},
		&Entry{Key: "gone", Kind: KindMissing},
		&Entry{Key: "@acme/app:x", Kind: KindPureFn, Args: []string{"'@acme/app:x'", "[]", "'return v.RTUtils;'", "[]"}},
		&Entry{Key: ClassHandlerDeclKey("c"), Kind: KindTypeDecl, ModuleBody: "instance.RTUtils = data.RTUtils;\n"},
		&Entry{Key: TypeDeclKey("t"), Kind: KindTypeDecl, TypeText: "{MissingEntry: string}"},
	)
	for module, want := range map[string]string{
		"fn_text": "import type {FnTypeEntry, RTUtils} from " + runtime,
		"fn_errors": "import type {RTValidationError, RTValidationErrorPathSegment} from '@mionjs/run-types';\n" +
			"import type {FnTypeEntry, RTUtils} from " + runtime,
		"rts/a":          "import type {RunTypeBundleEntry} from " + runtime,
		"node":           "import type {RTUtils, RunTypeEntry} from " + runtime,
		"facade":         "import type {RunTypeFacadeEntry} from " + runtime,
		"gone":           "import type {MissingEntry} from " + runtime,
		"pf/@acme/app/x": "import type {PureFnEntry} from " + runtime,
		"h/c":            "",
		"t/t":            "",
	} {
		if text, ok := out[module]; !ok || headerLines(text) != want {
			t.Errorf("%s imports\n%s\nwant\n%s\nin:\n%s", module, headerLines(text), want, text)
		}
	}
}

func TestTypedHeader_ABundleImportsItsMembersNames(t *testing.T) {
	out := typedModules(t, func(*Entry) string { return "all" },
		&Entry{Key: "fn_a", Kind: KindTypeFn, FamilyTag: "jsc", TypeNames: []codenode.TypeName{codenode.JsonSchemaDoc}, Args: []string{"'fn_a'"}},
		&Entry{Key: "fn_b", Kind: KindTypeFn, FamilyTag: "val", TypeNames: []codenode.TypeName{codenode.PureFnId}, Args: []string{"'fn_b'"}},
		&Entry{Key: "gone", Kind: KindMissing},
		&Entry{Key: "rows", Kind: KindRunTypeBundle, Args: []string{"'rows'"}, InitBody: "c('a').child=1;\n"},
	)
	if want := "import type {FnTypeEntry, JsonSchemaDoc, MissingEntry, PureFnId, RTUtils, RunTypeBundleEntry} from '@mionjs/run-types/runtime';"; headerLines(out["all"]) != want {
		t.Errorf("the bundle imports\n%s\nwant\n%s", headerLines(out["all"]), want)
	}
}

// A handler module exports two values, each imported by the entries that call it.
func TestTypedHeader_ImportsTheHandlerAndTheClassCheck(t *testing.T) {
	entries := func() []*Entry {
		return []*Entry{
			{Key: "fn_a", Kind: KindTypeFn, FamilyTag: "pjs", ClassCheckImports: []string{"y", "x", "gone"}, Args: []string{"'fn_a'"}},
			{Key: "fn_b", Kind: KindTypeFn, FamilyTag: "pjs", HandlerImports: []string{"x"}, ClassCheckImports: []string{"x"}, Args: []string{"'fn_b'"}},
			{Key: ClassHandlerDeclKey("x"), Kind: KindTypeDecl, ModuleBody: "export const x=1;\n"},
			{Key: ClassHandlerDeclKey("y"), Kind: KindTypeDecl, ModuleBody: "export const y=1;\n"},
		}
	}
	valueImports := func(text string) string {
		var lines []string
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "import {") {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n")
	}
	perEntry := typedModules(t, nil, entries()...)
	bundle := typedModules(t, func(entry *Entry) string {
		if entry.Kind == KindTypeFn {
			return "all"
		}
		return ""
	}, entries()...)
	const handler, checkX, checkY = "import {__rtcs_x} from 'rtmod:/h/x.js';", "import {__rtcsIs_x} from 'rtmod:/h/x.js';", "import {__rtcsIs_y} from 'rtmod:/h/y.js';"
	for name, row := range map[string][2]string{
		"checks alone":        {valueImports(perEntry["fn_a"]), checkX + "\n" + checkY},
		"handler and check":   {valueImports(perEntry["fn_b"]), handler + "\n" + checkX},
		"a bundle of the two": {valueImports(bundle["all"]), handler + "\n" + checkX + "\n" + checkY},
	} {
		if row[0] != row[1] {
			t.Errorf("%s: imports\n%s\nwant\n%s", name, row[0], row[1])
		}
	}
}

// Otherwise the module would spell a type it does not import.
func TestTypedHeader_FailsOnAnUnlistedName(t *testing.T) {
	defer func() {
		if problem := recover(); problem != "entrymodules: runtimeTypeModules lacks the run-types type RunType" {
			t.Errorf("got %v", problem)
		}
	}()
	typedModules(t, nil, &Entry{Key: "fn_new", Kind: KindTypeFn, FamilyTag: "val", Args: []string{"'fn_new'"},
		TypeNames: []codenode.TypeName{{Module: codenode.RunTypesType, ID: "RunType"}}})
}

// A name outside the table would get no import, so readers refuse it.
func TestRuntimeTypeName_TellsOnlyTheListedNames(t *testing.T) {
	for _, name := range RuntimeTypeNames() {
		if found, ok := RuntimeTypeName(name.ID); !ok || found != name || name.Module != codenode.RunTypesType {
			t.Errorf("%v is read back as %v", name, found)
		}
	}
	for _, spelled := range []string{"", "RunType", "T_ab"} {
		if _, ok := RuntimeTypeName(spelled); ok {
			t.Errorf("%q is a run-types type", spelled)
		}
	}
}
