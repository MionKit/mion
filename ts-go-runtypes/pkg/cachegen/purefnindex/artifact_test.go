package purefnindex

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// Whatever the body, binding or path, the real renderer's module in each emit mode reads back to the same
// served row, the index round-trips, and two renders give the same bytes.
func FuzzArtifactRoundTrip(f *testing.F) {
	f.Add("slug00000000000", "slugify", "src/slug.ts", "return (s) => s.toLowerCase();", "utl", "@acme/text:other000000000")
	f.Add("x", "", "", "", "", "")
	f.Add("h", "n", "src/a.ts", "return '</script>' + \"\\u2028\" + `\x00`;", "p", "")
	f.Add("h", "n", "src/ü.ts", "return 'é';", "ü", "@acme/text:ß")
	f.Add("h", "n", "src/a.ts", "return function(){ return `}`; }", "p", "")
	// Fuzzer finds: a non-identifier param with an unparsable body, and a dot hash (a legal file name, not a traversal).
	f.Add("0", "0", "0", "\"", "0", "0")
	f.Add(".", "0", "0", "0", "0", "")
	f.Fuzz(func(t *testing.T, hash, binding, file, code, param, dep string) {
		for _, text := range []string{hash, binding, file, code, param, dep} {
			// Real fields come out of parsed TypeScript, so they are valid UTF-8; JSON carries nothing else.
			if !utf8.ValidString(text) {
				t.Skip()
			}
		}
		if strings.Contains(hash, constants.PureFnHashPrefix) {
			// A hash never holds the separator: such an id is not this package's, and the parser must say so.
			id := "@acme/text" + constants.PureFnHashPrefix + hash
			if _, err := ParseArtifactIndex(RenderArtifactIndex("@acme/text", "/pkg", []purefunctions.Entry{{ID: id}}, nil)); err == nil && PackageOfID(id) != "@acme/text" {
				t.Fatalf("an id owned by another package was accepted: %q", id)
			}
			return
		}
		entry := purefunctions.Entry{
			ID:                 "@acme/text" + constants.PureFnHashPrefix + hash,
			BindingName:        binding,
			ParamNames:         []string{param},
			Code:               code,
			PureFnDependencies: []string{dep},
			FilePath:           "/pkg/" + file,
			FactoryArgStart:    7,
			IDInjectText:       ", 'x'",
		}
		if dep == "" {
			entry.PureFnDependencies = nil
		}
		if param == "" {
			entry.ParamNames = nil
		}
		first := RenderArtifactIndex("@acme/text", "/pkg", []purefunctions.Entry{entry}, nil)
		if !bytes.Equal(first, RenderArtifactIndex("@acme/text", "/pkg", []purefunctions.Entry{entry}, nil)) {
			t.Fatal("two index renders differ")
		}
		if !bytes.HasSuffix(first, []byte("\n")) {
			t.Fatal("no trailing newline")
		}
		index, err := ParseArtifactIndex(first)
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, first)
		}
		if len(index.PureFns) != 1 || index.PureFns[0].ID != entry.ID || index.PureFns[0].BindingName != binding {
			t.Fatalf("index = %+v", index)
		}
		if got, want := index.PureFns[0].File, RelativeToRoot("/pkg", entry.FilePath); got != want {
			t.Fatalf("file = %q, want %q", got, want)
		}
		path := ModulePath(entry.ID)
		if !strings.HasSuffix(path, constants.EntryModuleSuffix) || strings.HasPrefix(path, constants.PureFnModuleDir+"/") {
			t.Fatalf("module path = %q", path)
		}
		for _, segment := range strings.Split(path, "/") {
			// No empty or dot-only segment, so the path stays inside the artifact directory.
			if segment == "" || strings.Trim(segment, ".") == "" {
				t.Fatalf("module path %q escapes the directory", path)
			}
		}
		if got, want := constants.PureFnModuleDir+"/"+strings.TrimSuffix(path, constants.EntryModuleSuffix), entrymodules.ModuleName(entry.ID, entrymodules.KindPureFn); got != want {
			t.Fatalf("module path %q is not the cache module %q", path, want)
		}
		want := served(entry)
		want.BindingName = ""
		modes := []constants.EmitMode{constants.EmitCode}
		// A functions-mode module wraps the body in a live function literal, which only a real body (identifier
		// params, a parsing block) survives; the extractor hands the renderer nothing else, so neither does the fuzzer.
		if (param == "" || scanner.IsIdentifierText(param, core.LanguageVariantStandard)) && parsesAsBody(entry.ParamNames, code) {
			modes = append(modes, constants.EmitFunctions, constants.EmitBoth)
		}
		for _, mode := range modes {
			module := moduleFor(entry, mode)
			if module != moduleFor(entry, mode) {
				t.Fatalf("%s: two module renders differ", mode)
			}
			got, err := ReadModule(entry.ID, module)
			if err != nil {
				t.Fatalf("%s: read: %v\n%s", mode, err, module)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: round trip changed the row:\n got %+v\nwant %+v\n%s", mode, got, want, module)
			}
		}
	})
}

func parsesAsBody(paramNames []string, code string) bool {
	source := "(function(" + strings.Join(paramNames, ",") + "){" + code + "});\n"
	file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/body.js", Path: "/body.js"}, source, core.ScriptKindJS)
	return file != nil && len(file.Diagnostics()) == 0
}

// Nothing to write means nothing: an app with no pure fn gets no directory.
func TestRenderArtifactIndex_EmptyIsNil(t *testing.T) {
	if got := RenderArtifactIndex("@acme/app", "/app", nil, nil); got != nil {
		t.Errorf("expected nil, got %q", got)
	}
}

func TestRelativeToRoot_KeepsAPathOutsideTheRootAbsolute(t *testing.T) {
	if got := RelativeToRoot("/app", "/app/src/a.ts"); got != "src/a.ts" {
		t.Fatalf("inside the root: got %q", got)
	}
	if got := RelativeToRoot("/app", "/elsewhere/a.ts"); got != "/elsewhere/a.ts" {
		t.Fatalf("outside the root: got %q", got)
	}
	if got := RelativeToRoot("/app", "/application/a.ts"); got != "/application/a.ts" {
		t.Fatalf("a sibling sharing the prefix: got %q", got)
	}
}

func TestArtifactSignature_ShipsOnlyPublicImports(t *testing.T) {
	// Two types of one source file reach two public entries; a third reaches the same entry as the first.
	public := &entrymodules.TypedPureFn{Sig: "(a: T$a.Opts, b: T$b.Mode, c: T$c.Id) => string", Imports: []entrymodules.TypeImport{
		{Alias: "T$a", Spec: "rtsrc:/abs/pkg/src/opts.ts", Public: "@acme/x/opts"},
		{Alias: "T$b", Spec: "rtsrc:/abs/pkg/src/opts.ts", Public: "@acme/x"},
		{Alias: "T$c", Spec: "rtsrc:/abs/pkg/src/id.ts", Public: "@acme/x/opts"},
	}}
	opts, root := purefunctions.TypeAlias("@acme/x/opts"), purefunctions.TypeAlias("@acme/x")
	sig, imports := artifactSignature("@acme/x", public)
	wantImports := []ArtifactTypeImport{{Alias: opts, Spec: "@acme/x/opts"}, {Alias: root, Spec: "@acme/x"}}
	if want := "(a: " + opts + ".Opts, b: " + root + ".Mode, c: " + opts + ".Id) => string"; sig != want || !reflect.DeepEqual(imports, wantImports) {
		t.Fatalf("public signature: sig=%q imports=%+v", sig, imports)
	}
	if strings.Contains(sig, "/abs/") || strings.Contains(fmt.Sprint(imports), "/abs/") {
		t.Fatal("a shipped row names a path")
	}
	row := ArtifactIndexRow{Sig: sig, TypeImports: imports}
	if back := row.signature(); back == nil || back.Sig != sig || back.Imports[0].Spec != "@acme/x/opts" || back.Imports[0].Public != "@acme/x/opts" {
		t.Fatalf("read back: %+v", back)
	}
	runTypes := &entrymodules.TypedPureFn{Sig: "(a: T$r.RunType) => string", Imports: []entrymodules.TypeImport{{Alias: "T$r", Public: "@mionjs/run-types"}}}
	if sig, _ := artifactSignature("@acme/x", runTypes); sig == "" {
		t.Fatal("a run-types type must ship")
	}
	for name, imports := range map[string][]entrymodules.TypeImport{
		"no public entry":    {{Alias: "T$y", Spec: "rtsrc:/abs/pkg/src/y.ts"}},
		"another package":    {{Alias: "T$y", Spec: "@other/y", Public: "@other/y"}},
		"a prefix lookalike": {{Alias: "T$y", Spec: "@acme/xy", Public: "@acme/xy"}},
	} {
		if sig, imports := artifactSignature("@acme/x", &entrymodules.TypedPureFn{Sig: "(a: T$y.Y) => string", Imports: imports}); sig != "" || imports != nil {
			t.Errorf("%s must ship untyped: sig=%q imports=%+v", name, sig, imports)
		}
	}
	if (ArtifactIndexRow{}).signature() != nil {
		t.Fatal("a row with no sig has no signature")
	}
}

// The rename reads the parsed type: an alias is renamed wherever a type names it, a string literal spelling one is not.
func TestArtifactSignature_RenamesAliasesOnTheType(t *testing.T) {
	imports := []entrymodules.TypeImport{{Alias: "T$a", Spec: "rtsrc:/abs/pkg/src/opts.ts", Public: "@acme/x/opts"}}
	opts := purefunctions.TypeAlias("@acme/x/opts")
	cases := []struct{ sig, want string }{
		{"(a: T$a.Opts, b: 'T$a.x') => string", "(a: " + opts + ".Opts, b: 'T$a.x') => string"},
		{"(a: typeof T$a.value) => void", "(a: typeof " + opts + ".value) => void"},
		{"(a: T$a.Opts[], b: T$a.A | T$a.B) => T$a.Ns.Deep", "(a: " + opts + ".Opts[], b: " + opts + ".A | " + opts + ".B) => " + opts + ".Ns.Deep"},
		{"(a: Map<T$a.Key, `T$a.${T$a.Key}`>) => void", "(a: Map<" + opts + ".Key, `T$a.${" + opts + ".Key}`>) => void"},
		{"(a: { 'T$a.Opts': T$a.Opts }) => void", "(a: { 'T$a.Opts': " + opts + ".Opts }) => void"},
		{"(a: T$a.Opts => void", ""},
	}
	for _, testCase := range cases {
		if sig, _ := artifactSignature("@acme/x", &entrymodules.TypedPureFn{Sig: testCase.sig, Imports: imports}); sig != testCase.want {
			t.Errorf("%s:\n got %s\nwant %s", testCase.sig, sig, testCase.want)
		}
	}
	// With no import there is nothing to rename: the signature ships as written, unparsed.
	if sig, _ := artifactSignature("@acme/x", &entrymodules.TypedPureFn{Sig: "(a: string => void"}); sig != "(a: string => void" {
		t.Errorf("no imports: got %q", sig)
	}
}
