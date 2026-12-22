package entrymodules

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// tsKeyArray matches one `const NAME = [...] as const;` or `const NAME: T[] = [...];` key array in entryTuple.ts.
var tsKeyArray = regexp.MustCompile(`(?s)const ([A-Z_]+)(?:: [^=]+)? = \[(.*?)\](?: as const)?;`)

// tsKeyArrays reads every key array in entryTuple.ts, spreads resolved.
func tsKeyArrays(t *testing.T) map[string][]string {
	t.Helper()
	source, err := os.ReadFile(testfixtures.Repo("packages/run-types/src/runtypes/entryTuple.ts"))
	if err != nil {
		t.Fatal(err)
	}
	arrays := map[string][]string{}
	for _, match := range tsKeyArray.FindAllStringSubmatch(string(source), -1) {
		var keys []string
		for _, line := range strings.Split(match[2], "\n") {
			if comment := strings.Index(line, "//"); comment >= 0 {
				line = line[:comment]
			}
			for _, item := range strings.Split(line, ",") {
				item = strings.TrimSpace(item)
				switch {
				case item == "":
				case strings.HasPrefix(item, "..."):
					spread, ok := arrays[item[3:]]
					if !ok {
						t.Fatalf("%s spreads %s, which is not declared above it", match[1], item[3:])
					}
					keys = append(keys, spread...)
				default:
					keys = append(keys, strings.Trim(item, "'"))
				}
			}
		}
		arrays[match[1]] = keys
	}
	return arrays
}

// TestObjectKeys_MatchEntryTuple: emitMode ts names each slot after the key array the runtime reads it by.
func TestObjectKeys_MatchEntryTuple(t *testing.T) {
	arrays := tsKeyArrays(t)
	if got := arrays["ENTRY_HEAD_KEYS"]; !slices.Equal(got, []string{"entryKind", "deps", "ini"}) {
		t.Fatalf("ENTRY_HEAD_KEYS = %v: entryObject writes entryKind, deps, ini", got)
	}
	head := len(arrays["ENTRY_HEAD_KEYS"])
	for _, pair := range []struct {
		goKeys []string
		tsName string
		skip   int
	}{
		{RunTypeFieldKeys, "RUN_TYPE_FIELD_KEYS", 0},
		{RunTypeRelKeys, "RUN_TYPE_REL_KEYS", 0},
		{RunTypeFieldKeys, "RUN_TYPE_TUPLE_KEYS", head},
		{FnTypeKeys, "FN_TYPE_TUPLE_KEYS", head},
		{PureFnKeys, "PURE_FN_TUPLE_KEYS", head},
		{objectKeys[KindRunTypeFacade], "RUN_TYPE_FACADE_TUPLE_KEYS", head},
		{[]string{"key"}, "MISSING_TUPLE_KEYS", head},
	} {
		tsKeys, ok := arrays[pair.tsName]
		if !ok || len(tsKeys) < pair.skip {
			t.Fatalf("entryTuple.ts has no %s", pair.tsName)
		}
		if got := tsKeys[pair.skip:]; !slices.Equal(pair.goKeys, got) {
			t.Errorf("%s from slot %d = %v, Go names them %v", pair.tsName, pair.skip, got, pair.goKeys)
		}
	}
	if bundle := arrays["RUN_TYPE_BUNDLE_TUPLE_KEYS"]; !slices.Equal(bundle[head:], []string{"key", "rows", "rels"}) {
		t.Errorf("RUN_TYPE_BUNDLE_TUPLE_KEYS = %v: entryObject writes key, rows, rels", bundle)
	}
}

// TestEntryExport_ObjectPerKind: emitMode ts writes each kind as an object, the head first, then a member per present
// slot; a hole is an absent member.
func TestEntryExport_ObjectPerKind(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry *Entry
		deps  string
		ini   string
		want  string
	}{
		{"runtype", &Entry{Key: "abc", Kind: KindRunType, Args: []string{"'abc'", "13", "", "", "", "'x'"}}, "", "ini0",
			"export const N: RunTypeEntry={entryKind:0,ini:ini0,id:'abc',kind:13,literal:'x'};\n"},
		{"type fn", &Entry{Key: "h_abc", Kind: KindTypeFn, FamilyTag: "val", Args: []string{"'h_abc'", "'X'", "'code'", "", "['d']"}},
			"()=>[__rt_d]", "", "export const N: FnTypeEntry={familyTag:'val',deps:()=>[__rt_d],rtFnHash:'h_abc',typeName:'X',code:'code',rtDependencies:['d']};\n"},
		{"pure fn", &Entry{Key: "ns:f", Kind: KindPureFn, Args: []string{"'ns:f'", "['a']", "'return a'", "[]"}}, "", "",
			"export type N = (...args: any[]) => any;\nexport const N: PureFnEntry={entryKind:2,key:'ns:f',paramNames:['a'],code:'return a',pureFnDependencies:[]};\n"},
		{"bundle", &Entry{Key: "rts_x", Kind: KindRunTypeBundle, Args: []string{"'rts_x'"},
			Rows: [][]string{{"'a'", "3"}, nil}, Rels: [][]string{{"", "['a']"}, nil}}, "", "ini0",
			"export const N: RunTypeBundleEntry={entryKind:4,ini:ini0,key:'rts_x',rows:[{id:'a',kind:3},\n{}],rels:[{children:['a']},\nundefined]};\n"},
		{"facade", &Entry{Key: "abc", Kind: KindRunTypeFacade, Args: []string{"'abc'"}}, "()=>[__rt_runtypes]", "",
			"export const N: RunTypeFacadeEntry={entryKind:5,deps:()=>[__rt_runtypes],key:'abc'};\n"},
	} {
		got, err := entryExport(tc.entry, "N", tc.deps, tc.ini, new(codenode.NameList), true)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
	missing := missingExport(&Entry{Key: "gone", Kind: KindMissing}, new(codenode.NameList), true)
	if want := "export const " + ExportName(&Entry{Key: "gone", Kind: KindMissing}) + ": MissingEntry={entryKind:3,key:'gone'};\n"; missing != want {
		t.Errorf("missing:\n got %s\nwant %s", missing, want)
	}
	if _, err := entryExport(&Entry{Key: "ns:f", Kind: KindPureFn, Args: make([]string, len(PureFnKeys)+1)}, "N", "", "", new(codenode.NameList), true); err == nil {
		t.Error("a slot past the last member name rendered")
	}
}

// typedPureFnEntry is a pure fn whose signature names alias.P, imported from target.
func typedPureFnEntry(key, alias string, target importpath.Target) *Entry {
	return &Entry{Key: key, Kind: KindPureFn, Args: []string{"'" + key + "'", "[]", "'return 1'", "[]"},
		TypedPureFn: &TypedPureFn{Sig: "(p: " + alias + ".P) => number", Imports: []TypeImport{{Alias: alias, Target: target}}}}
}

// One alias per specifier, so same-named types from two modules never clash in one allSingle module.
// Every pure fn, a missing one too, exports a same-name fn type.
func TestRenderGrouped_PureFnTypeImports(t *testing.T) {
	graph := Graph{}
	for _, entry := range []*Entry{
		typedPureFnEntry("_rt:a", "T$a", importpath.PackageSpec("@acme/p")),
		typedPureFnEntry("_rt:b", "T$a", importpath.PackageSpec("@acme/p")),
		typedPureFnEntry("_rt:c", "T$c", importpath.SourceFile("/src/p.ts")),
		{Key: "_rt:g", Kind: KindPureFn, Args: []string{"'_rt:g'", "[]", "'return 1'", "[]"}},
		{Key: "_rt:gone", Kind: KindMissing},
	} {
		graph.Add(entry)
	}
	modules, err := RenderGrouped(graph, func(*Entry) string { return "pf" }, true, importpath.VirtualModules)
	if err != nil {
		t.Fatal(err)
	}
	module := modules["pf"]
	if strings.Count(module, "import type * as T$a from '@acme/p';\n") != 1 || strings.Count(module, "import type * as T$c from 'rtsrc://src/p.ts';\n") != 1 {
		t.Errorf("type imports:\n%s", module)
	}
	for key, sig := range map[string]string{"_rt:a": "(p: T$a.P) => number", "_rt:c": "(p: T$c.P) => number", "_rt:g": untypedPureFn, "_rt:gone": untypedPureFn} {
		name := ExportName(graph[key])
		if !strings.Contains(module, "export type "+name+" = "+sig+";\nexport const "+name+": ") {
			t.Errorf("%s: no `export type %s = %s`\n%s", key, name, sig, module)
		}
	}
	untyped, err := RenderGrouped(graph, func(*Entry) string { return "pf" }, false, importpath.VirtualModules)
	if err != nil || strings.Contains(untyped["pf"], "import type") || strings.Contains(untyped["pf"], "export type") {
		t.Errorf("a JS module names types:\n%s", untyped["pf"])
	}
}
