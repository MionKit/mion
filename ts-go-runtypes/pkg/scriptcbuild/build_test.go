package scriptcbuild

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// realScriptc is the repo's installed scriptc, or a skip when this host has none that runs.
func realScriptc(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := FindBinary(cwd, "")
	if err != nil {
		t.Skipf("no scriptc on this host: %v", err)
	}
	if output, err := exec.Command(binary, "--version").CombinedOutput(); err != nil {
		t.Skipf("scriptc at %s does not run (pnpm rebuild scriptc builds its native compiler): %v %s", binary, err, output)
	}
	return binary
}

// linkRuntimeSource points `@mionjs/run-types` at the repo's TypeScript source the way the scriptc suites do: scriptc
// compiles an installed dist as untyped JavaScript and resolves a package's TypeScript only as the project's own name.
func linkRuntimeSource(t *testing.T, dir string) {
	t.Helper()
	if err := testfixtures.DeclareInputs("packages/run-types/package.json", "packages/run-types/src"); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(testfixtures.RepoRoot(), "packages", "run-types")
	raw, err := os.ReadFile(filepath.Join(pkg, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Exports map[string]struct {
			Source string `json:"source"`
		} `json:"exports"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	exports := map[string]string{}
	for subpath, conditions := range manifest.Exports {
		exports[subpath] = "./runtime-src/" + strings.TrimPrefix(conditions.Source, "./src/")
	}
	linked, err := json.Marshal(map[string]any{"name": "@mionjs/run-types", "type": "module", "exports": exports})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "package.json"), string(linked))
	installed := filepath.Join(dir, "node_modules", "@mionjs", "run-types")
	if err := os.RemoveAll(installed); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", ".."), installed); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(pkg, "src"), filepath.Join(dir, "runtime-src")); err != nil {
		t.Fatal(err)
	}
}

// buildStrict compiles source under target scriptc, then builds it with the real scriptc and reports.
func buildStrict(t *testing.T, binary, source string) (string, []diagnostics.Diagnostic) {
	t.Helper()
	dir, result := compileScriptc(t, source)
	linkRuntimeSource(t, dir)
	entry := emittedEntry(t, dir, result)
	run, err := Run(binary, entry, filepath.Join(dir, "app"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if run.Envelope == nil {
		t.Fatalf("scriptc printed no envelope (exit %d): %s", run.Status, run.Output)
	}
	return dir, Report(run, NewLocator(entry, result))
}

func TestBuild_TypedProjectBuilds(t *testing.T) {
	binary := realScriptc(t)
	source := `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const encodeUser = createJsonEncoderFn<User>();
const isUser = createValidateFn<User>(undefined, {typedInput: true});
const user: User = {id: 1, name: 'Ada'};
console.log(isUser(user), encodeUser(user));
`
	dir, diags := buildStrict(t, binary, source)
	for _, diag := range diags {
		if diag.Level == diagnostics.LevelError {
			t.Errorf("a typed project must build without errors, got: %s", text(diag))
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "app")); err != nil {
		t.Errorf("the native binary must be written: %v", err)
	}
}

// assertShippedPackageBuilds builds source against a copy of `@mionjs/run-types` as its tarball ships it, with no link to
// the repo's source: scriptc must compile the `.ts` beside each dist `.js` (`"scriptc": {"source": true}`) and stay clean.
func assertShippedPackageBuilds(t *testing.T, source, wantOutput string) {
	t.Helper()
	binary := realScriptc(t)
	dir, result := compileScriptc(t, source)
	shipped, err := testfixtures.ShippedMarkerPackage()
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range shipped {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	entry := emittedEntry(t, dir, result)
	app := filepath.Join(dir, "app")
	run, err := Run(binary, entry, app, dir)
	if err != nil {
		t.Fatal(err)
	}
	if run.Envelope == nil {
		t.Fatalf("scriptc printed no envelope (exit %d): %s", run.Status, run.Output)
	}
	for _, diag := range Report(run, NewLocator(entry, result)) {
		if diag.Level == diagnostics.LevelError {
			t.Errorf("the shipped package must build without errors, got %s: %s", diag.Code, text(diag))
		}
	}
	output, err := exec.Command(app).CombinedOutput()
	if err != nil {
		t.Fatalf("the native binary must run: %v %s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != wantOutput {
		t.Errorf("binary printed %q, want %q", got, wantOutput)
	}
}

func TestBuild_ShippedPackageBuilds_StaticForm(t *testing.T) {
	assertShippedPackageBuilds(t, `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const encodeUser = createJsonEncoderFn<User>();
const isUser = createValidateFn<User>(undefined, {typedInput: true});
const user: User = {id: 1, name: 'Ada'};
console.log(isUser(user), encodeUser(user));
`, `true {"id":1,"name":"Ada"}`)
}

func TestBuild_ShippedPackageBuilds_ReflectionForm(t *testing.T) {
	assertShippedPackageBuilds(t, `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const user: User = {id: 1, name: 'Ada'};
const encodeUser = createJsonEncoderFn(user);
const isUser = createValidateFn(user, {typedInput: true});
console.log(isUser(user), encodeUser(user));
`, `true {"id":1,"name":"Ada"}`)
}

// assertPlainValidatorFails expects the plain validator's dynamic-tier error at its call, with the typedInput hint.
func assertPlainValidatorFails(t *testing.T, source, callNeedle string) {
	t.Helper()
	binary := realScriptc(t)
	dir, diags := buildStrict(t, binary, source)
	want := filepath.Join(dir, "src", "index.ts")
	for _, diag := range diags {
		if diag.Code == diagnostics.CodeScriptcGeneratedCodeError && diag.Site.FilePath == want && diag.Site.StartLine == lineOf(t, source, callNeedle) {
			if !strings.Contains(text(diag), "{typedInput: true}") {
				t.Errorf("the error at the call must name {typedInput: true}: %s", text(diag))
			}
			return
		}
	}
	t.Fatalf("want %s at the %q call, got:\n%v", diagnostics.CodeScriptcGeneratedCodeError, callNeedle, diags)
}

func TestBuild_PlainValidatorFailsAtCall_StaticForm(t *testing.T) {
	assertPlainValidatorFails(t, `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const isUser = createValidateFn<User>();
console.log(isUser(JSON.parse('{"id":1,"name":"Ada"}')));
`, "createValidateFn<User>()")
}

func TestBuild_PlainValidatorFailsAtCall_ReflectionForm(t *testing.T) {
	assertPlainValidatorFails(t, `import {createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string }
const sample: User = {id: 1, name: 'Ada'};
const isUser = createValidateFn(sample);
console.log(isUser(JSON.parse('{"id":1,"name":"Ada"}')));
`, "createValidateFn(sample)")
}
