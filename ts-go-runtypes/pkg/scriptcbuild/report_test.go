package scriptcbuild

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/batchcompile"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const testTsconfig = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler",
    "rootDir": "src", "outDir": "dist", "strict": true, "allowImportingTsExtensions": true
  },
  "include": ["src"]
}
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// compileScriptc compiles src/index.ts under target scriptc with the real `@mionjs/run-types` installed.
func compileScriptc(t *testing.T, index string) (string, *batchcompile.Result) {
	t.Helper()
	return compileScriptcIn(t, index, constants.ModuleModeDefault)
}

func compileScriptcIn(t *testing.T, index, moduleMode string) (string, *batchcompile.Result) {
	t.Helper()
	marker, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package: %v", err)
	}
	return compileScriptcWith(t, index, moduleMode, marker)
}

// compileScriptcWith compiles index against the given marker package files.
func compileScriptcWith(t *testing.T, index, moduleMode string, marker map[string]string) (string, *batchcompile.Result) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tsconfig.json"), testTsconfig)
	for rel, content := range marker {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	writeFile(t, filepath.Join(dir, "src", "index.ts"), index)
	result, err := batchcompile.Run(batchcompile.Options{
		Cwd:          dir,
		TsconfigPath: "tsconfig.json",
		GenDir:       filepath.Join(dir, "dist", ".mion"),
		ResolverOpts: resolver.Options{
			Cwd:         dir,
			EmitMode:    constants.EmitTS,
			ModuleMode:  moduleMode,
			InlineMode:  constants.InlineModeDefault,
			CacheDir:    filepath.Join(dir, ".cache"),
			Target:      constants.TargetScriptc,
			FixedTuples: true,
		},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, diag := range result.Diagnostics {
		if diag.Level == diagnostics.LevelError {
			t.Fatalf("compile error: %s %s", diag.Code, text(diag))
		}
	}
	return dir, result
}

// emittedEntry is the outDir file the compile wrote for src/index.ts.
func emittedEntry(t *testing.T, dir string, result *batchcompile.Result) string {
	t.Helper()
	source := filepath.Join(dir, "src", "index.ts")
	for emitted, info := range result.EmittedSources {
		if info.Source == source {
			return emitted
		}
	}
	t.Fatalf("no emitted file for %s in %v", source, result.EmittedSources)
	return ""
}

// generatedFile is the module under types/ holding the first entry of family tag that a call reaches.
func generatedFile(t *testing.T, dir string, result *batchcompile.Result, familyTag string) string {
	t.Helper()
	for module, entries := range result.GeneratedModules {
		for _, entry := range entries {
			if entry.FamilyTag == familyTag && len(entry.Reached) > 0 {
				return filepath.Join(dir, "dist", ".mion", "types", filepath.FromSlash(module)+".ts")
			}
		}
	}
	t.Fatalf("no reached %q entry in %v", familyTag, result.GeneratedModules)
	return ""
}

func envelopeOf(findings ...Finding) Result {
	return Result{Envelope: &Envelope{Schema: envelopeSchema, SchemaVersion: envelopeVersion, Diagnostics: findings}, Status: 1}
}

// lineOf is the 1-based line of the first line of text that contains needle.
func lineOf(t *testing.T, text, needle string) int {
	t.Helper()
	for index, line := range strings.Split(text, "\n") {
		if strings.Contains(line, needle) {
			return index + 1
		}
	}
	t.Fatalf("%q not in %q", needle, text)
	return 0
}

const userSource = `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const label: string = 'x';
export const isUser = createValidateFn<User>();
export {label};
`

func TestReport_ProjectFileMapsToSource(t *testing.T) {
	dir, result := compileScriptc(t, userSource)
	entry := emittedEntry(t, dir, result)
	line := lineOf(t, userSource, "const label")
	diags := Report(envelopeOf(Finding{Code: "SC6001", Severity: "error", Message: "a conversion copies", File: entry, Line: emittedLine(t, entry, "const label"), Column: 7}), NewLocator(entry, result))
	if len(diags) != 1 {
		t.Fatalf("want 1 diagnostic, got %v", diags)
	}
	diag := diags[0]
	if diag.Code != diagnostics.CodeScriptcBuildError || diag.Site.FilePath != filepath.Join(dir, "src", "index.ts") || diag.Site.StartLine != line || diag.Site.StartCol != 7 {
		t.Errorf("want %s at src/index.ts:%d:7, got %s at %+v", diagnostics.CodeScriptcBuildError, line, diag.Code, diag.Site)
	}
	if !strings.Contains(text(diag), "SC6001") || !strings.Contains(text(diag), "a conversion copies") {
		t.Errorf("message must carry scriptc's code and text: %q", text(diag))
	}
}

// assertValidatorFindingAtCall feeds a dynamic-tier finding in the validator's generated module and expects it at the call.
func assertValidatorFindingAtCall(t *testing.T, source, callNeedle string) {
	t.Helper()
	dir, result := compileScriptc(t, source)
	entry := emittedEntry(t, dir, result)
	module := generatedFile(t, dir, result, "val")
	diags := Report(envelopeOf(Finding{Code: "SC6107", Severity: "error", Message: "1 function compiles to the dynamic tier", Hint: "add types", File: module, Line: 1, Column: 1}), NewLocator(entry, result))
	if len(diags) != 1 {
		t.Fatalf("want 1 diagnostic at the one call, got %v", diags)
	}
	diag := diags[0]
	if diag.Code != diagnostics.CodeScriptcGeneratedCodeError {
		t.Fatalf("want %s, got %s", diagnostics.CodeScriptcGeneratedCodeError, diag.Code)
	}
	if diag.Site.FilePath != filepath.Join(dir, "src", "index.ts") || diag.Site.StartLine != lineOf(t, source, callNeedle) {
		t.Errorf("want the finding at the %q call, got %+v", callNeedle, diag.Site)
	}
	for _, want := range []string{"createValidateFn", "this call's type", "{typedInput: true}"} {
		if !strings.Contains(text(diag), want) {
			t.Errorf("message lacks %q: %q", want, text(diag))
		}
	}
	if strings.Contains(text(diag), "add types") {
		t.Errorf("scriptc's hint asks for edits to generated code, it must be dropped: %q", text(diag))
	}
}

func TestReport_GeneratedModuleAtCall_StaticForm(t *testing.T) {
	assertValidatorFindingAtCall(t, userSource, "createValidateFn<User>()")
}

func TestReport_GeneratedModuleAtCall_ReflectionForm(t *testing.T) {
	source := `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const sample: User = {id: 1, name: 'a'};
export const isUser = createValidateFn(sample);
`
	assertValidatorFindingAtCall(t, source, "createValidateFn(sample)")
}

// TestReport_BothFormsReachOneEntry: the static and the reflection call build the same validator entry.
func TestReport_BothFormsReachOneEntry(t *testing.T) {
	reflection := `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const sample: User = {id: 1, name: 'a'};
export const isUser = createValidateFn(sample);
`
	reachedKey := func(source string) string {
		_, result := compileScriptc(t, source)
		for _, entries := range result.GeneratedModules {
			for _, entry := range entries {
				if entry.FamilyTag == "val" && len(entry.Reached) > 0 {
					return entry.Key
				}
			}
		}
		t.Fatalf("no reached val entry in %v", result.GeneratedModules)
		return ""
	}
	if static, reflected := reachedKey(userSource), reachedKey(reflection); static != reflected {
		t.Errorf("static form reaches %s, reflection form %s", static, reflected)
	}
}

func TestReport_TypedInputValidatorGetsNoHint(t *testing.T) {
	source := `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
export const isUser = createValidateFn<User>(undefined, {typedInput: true});
`
	dir, result := compileScriptc(t, source)
	entry := emittedEntry(t, dir, result)
	module := generatedFile(t, dir, result, "val")
	diags := Report(envelopeOf(Finding{Code: "SC6107", Severity: "error", Message: "dynamic", File: module, Line: 1, Column: 1}), NewLocator(entry, result))
	if len(diags) != 1 || strings.Contains(text(diags[0]), "typedInput") || strings.Contains(text(diags[0]), "`unknown` input") {
		t.Errorf("a typedInput validator already takes T: want 1 diagnostic without the hint, got %v", diags)
	}
}

// TestReport_JsonParseCallReportedOnce: createJsonParseFn roots its JSON parse and the parse it runs at one call; a
// finding in the inner parse is reported once there, without the hint to use the function the call already uses.
func TestRootHint_NamesTheTypedEntry(t *testing.T) {
	const dynamicTier = "SC6101"
	hints := map[string]int{}
	for _, variant := range operations.AllFnVariants() {
		typedInput := slices.Contains(variant.Options, constants.TypedInputOption)
		want := ""
		switch {
		case variant.Op.SupportsTypedInput() && !typedInput:
			want = "{typedInput: true}"
		case variant.Op.Name == "restoreFromJsonMutate":
			want = "createJsonParseFn<T>()"
		case !typedInput:
			continue
		}
		got := rootHint(dynamicTier, variant.FnHash+"_abc1234")
		if !strings.Contains(got, want) || want == "" && got != "" {
			t.Errorf("%s %v: hint %q, want %q", variant.Op.Name, variant.Options, got, want)
		}
		if other := rootHint("SC1000", variant.FnHash+"_abc1234"); other != "" {
			t.Errorf("%s: a finding of another kind gets the hint %q", variant.Op.Name, other)
		}
		hints[want]++
	}
	if len(hints) != 3 {
		t.Errorf("reached the branches %v, want all three", hints)
	}
}

func TestReport_JsonParseCallReportedOnce(t *testing.T) {
	source := `import {createJsonParseFn} from '@mionjs/run-types';
interface User { id: number; name: string }
export const parseUser = createJsonParseFn<User>();
`
	dir, result := compileScriptc(t, source)
	entry := emittedEntry(t, dir, result)
	module := generatedFile(t, dir, result, "prs")
	diags := Report(envelopeOf(Finding{Code: "SC6107", Severity: "error", Message: "dynamic", File: module, Line: 1, Column: 1}), NewLocator(entry, result))
	if len(diags) != 1 {
		t.Fatalf("want the one call once, got %v", diags)
	}
	if strings.Contains(text(diags[0]), "createJsonParseFn<T>()") || !strings.Contains(text(diags[0]), "this call's type") {
		t.Errorf("message: %q", text(diags[0]))
	}
}

func TestReport_GroupedFindingSplitsPerFunction(t *testing.T) {
	dir, result := compileScriptc(t, userSource)
	entry := emittedEntry(t, dir, result)
	module := generatedFile(t, dir, result, "val")
	relModule, err := filepath.Rel(filepath.Dir(entry), module)
	if err != nil {
		t.Fatal(err)
	}
	line := emittedLine(t, entry, "const label")
	message := "7 functions compile to the dynamic tier because their values are untyped:\n" +
		"  label (index.ts:" + strconv.Itoa(line) + "): `label` is `any`\n" +
		"  g_val (" + relModule + ":2): `v` is `any`\n" +
		"  and 5 more"
	diags := Report(envelopeOf(Finding{Code: "SC6107", Severity: "error", Message: message, File: entry, Line: line, Column: 7}), NewLocator(entry, result))
	if len(diags) != 2 {
		t.Fatalf("want one diagnostic per named function, got %v", diags)
	}
	if diags[0].Code != diagnostics.CodeScriptcBuildError || diags[0].Site.StartCol != 7 || !strings.Contains(text(diags[0]), "`label`: `label` is `any`. 7 functions compile") || !strings.Contains(text(diags[0]), "5 more functions scriptc does not name") {
		t.Errorf("first function: %s %+v %q", diags[0].Code, diags[0].Site, text(diags[0]))
	}
	if diags[1].Code != diagnostics.CodeScriptcGeneratedCodeError || diags[1].Site.StartLine != lineOf(t, userSource, "createValidateFn<User>()") {
		t.Errorf("listed generated function must land at the call: %s %+v", diags[1].Code, diags[1].Site)
	}
}

func TestReport_RuntimeFileIsInternal(t *testing.T) {
	dir, result := compileScriptc(t, userSource)
	entry := emittedEntry(t, dir, result)
	runtime := filepath.Join(dir, "node_modules", "@mionjs", "run-types", "dist", "index.js")
	diags := Report(envelopeOf(Finding{Code: "SC6107", Severity: "error", Message: "untyped JavaScript file", File: runtime, Line: 3, Column: 1}), NewLocator(entry, result))
	if len(diags) != 1 || diags[0].Code != diagnostics.CodeScriptcRuntimeError || diags[0].Site.FilePath != runtime {
		t.Errorf("want %s at %s, got %v", diagnostics.CodeScriptcRuntimeError, runtime, diags)
	}
}

func TestReport_OnlyErrorsReported(t *testing.T) {
	dir, result := compileScriptc(t, userSource)
	entry := emittedEntry(t, dir, result)
	diags := Report(envelopeOf(
		Finding{Code: "SC6001", Severity: "warning", Message: "w", File: entry, Line: 1, Column: 1},
		Finding{Code: "SC6001", Severity: "note", Message: "n", File: entry, Line: 1, Column: 1},
	), NewLocator(entry, result))
	if len(diags) != 0 {
		t.Errorf("scriptc's warnings and notes never fail its build, want none, got %v", diags)
	}
}

const bundledSource = `import {createValidateFn} from '@mionjs/run-types';
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
interface User { id: number; name: string }
interface Item { n: number }
export const isUser = createValidateFn<User>();
export const isItem = createValidateFn<Item>();
export const doubler = registerPureFnFactory(function (utl) {
  return function double(x: number): number { return x * 2; };
});
`

// TestReport_BundledModules: under allSingle one module holds every entry of a family, and pf every pure function.
func TestReport_BundledModules(t *testing.T) {
	dir, result := compileScriptcIn(t, bundledSource, constants.ModuleModeAllSingle)
	entry := emittedEntry(t, dir, result)
	types := filepath.Join(dir, "dist", ".mion", "types")
	val := filepath.Join(types, "fns", "val.ts")
	raw, err := os.ReadFile(val)
	if err != nil {
		t.Fatal(err)
	}
	var itemLine int
	for _, entries := range result.GeneratedModules {
		for _, generated := range entries {
			if generated.FamilyTag == "val" && generated.TypeName == "Item" {
				itemLine = lineOf(t, string(raw), "rtFnHash:'"+generated.Key+"'")
			}
		}
	}
	if itemLine < 2 {
		t.Fatalf("want the Item validator inside %s, got line %d", val, itemLine)
	}
	diags := Report(envelopeOf(
		Finding{Code: "SC6107", Severity: "error", Message: "dynamic", File: val, Line: itemLine, Column: 1},
		Finding{Code: "SC6107", Severity: "error", Message: "dynamic", File: filepath.Join(types, "pf.ts"), Line: 2, Column: 1},
	), NewLocator(entry, result))
	if len(diags) != 2 {
		t.Fatalf("want 2 diagnostics, got %v", diags)
	}
	if diags[0].Code != diagnostics.CodeScriptcGeneratedCodeError || diags[0].Site.StartLine != lineOf(t, bundledSource, "createValidateFn<Item>()") {
		t.Errorf("the Item validator's finding must land at its call: %s %+v", diags[0].Code, diags[0].Site)
	}
	if diags[1].Code != diagnostics.CodeScriptcUnreachedGeneratedError || !strings.Contains(text(diags[1]), "`pf`") {
		t.Errorf("a pure function no call reaches is mion's bug: %s %q", diags[1].Code, text(diags[1]))
	}
}

func TestReport_CrashWithoutEnvelope(t *testing.T) {
	diags := Report(Result{Status: 101, Output: "thread 'main' panicked"}, Locator{})
	if len(diags) != 1 || diags[0].Code != diagnostics.CodeScriptcBuildCrashed || !strings.Contains(text(diags[0]), "thread 'main' panicked") || !strings.Contains(text(diags[0]), "101") {
		t.Errorf("want one %s carrying the output and status, got %v", diagnostics.CodeScriptcBuildCrashed, diags)
	}
}

func TestParseEnvelope(t *testing.T) {
	for name, input := range map[string]string{
		"not json":      "error: unknown flag --print",
		"other schema":  `{"schema": "scriptc-coverage", "schemaVersion": 1}`,
		"newer version": `{"schema": "scriptc-diagnostics", "schemaVersion": 2}`,
	} {
		if _, ok := parseEnvelope([]byte(input)); ok {
			t.Errorf("%s: must not parse as an envelope", name)
		}
	}
	envelope, ok := parseEnvelope([]byte(`{"schema": "scriptc-diagnostics", "schemaVersion": 1, "diagnostics": [{"code": "SC6107", "file": "/a.ts", "line": 2}]}`))
	if !ok || len(envelope.Diagnostics) != 1 || envelope.Diagnostics[0].Line != 2 {
		t.Errorf("valid envelope: %+v %v", envelope, ok)
	}
}

func TestFindBinary(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	binary := filepath.Join(dir, "node_modules", ".bin", "scriptc")
	writeFile(t, binary, "#!/bin/sh\n")
	if got, err := FindBinary(nested, ""); err != nil || got != binary {
		t.Errorf("upward search: got %q, %v; want %q", got, err, binary)
	}
	if got, err := FindBinary(dir, "node_modules/.bin/scriptc"); err != nil || got != binary {
		t.Errorf("relative flag: got %q, %v", got, err)
	}
	if _, err := FindBinary(dir, "missing/scriptc"); err == nil {
		t.Error("a flag naming no file must fail")
	}
	t.Setenv("PATH", "")
	empty := t.TempDir()
	if _, err := FindBinary(empty, ""); err == nil || !strings.Contains(err.Error(), "node_modules/.bin/scriptc upward from "+empty) {
		t.Errorf("missing binary must name the search path, got %v", err)
	}
}

// text is the diagnostic's rendered line.
func text(diag diagnostics.Diagnostic) string {
	return diagnostics.Format(diag, false)
}

// emittedLine is the line of needle in the emitted file: the compile adds an import line on top.
func emittedLine(t *testing.T, file, needle string) int {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return lineOf(t, string(raw), needle)
}
