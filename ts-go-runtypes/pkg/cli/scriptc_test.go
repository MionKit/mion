package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

func TestMergeBuildOptions_ScriptcEntryFromTsconfig(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc", ScriptcEntry: "src/main.ts", ScriptcOut: "/bin/app"}, "/proj")
	if got.scriptcEntry != filepath.Join("/proj", "src", "main.ts") || got.scriptcOut != "/bin/app" {
		t.Fatalf("tsconfig keys: entry=%q out=%q", got.scriptcEntry, got.scriptcOut)
	}
	if err := validateTargetConfig(got); err != nil {
		t.Fatalf("entry with target scriptc must validate: %v", err)
	}
}

func TestMergeBuildOptions_ScriptcFlagsWinOverTsconfig(t *testing.T) {
	flags := baseFlags()
	flags.set["scriptc-entry"], flags.scriptcEntry = true, "other.ts"
	flags.set["scriptc-out"], flags.scriptcOut = true, "out/app"
	got := mergeBuildOptions(flags, tsRuntypesPlugin{Target: "scriptc", ScriptcEntry: "src/main.ts", ScriptcOut: "app"}, "/proj")
	if got.scriptcEntry != filepath.Join("/proj", "other.ts") || got.scriptcOut != filepath.Join("/proj", "out", "app") {
		t.Fatalf("flags must win: entry=%q out=%q", got.scriptcEntry, got.scriptcOut)
	}
}

func TestValidateTargetConfig_ScriptcEntryNeedsTarget(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{ScriptcEntry: "src/main.ts"}, "/proj")
	if err := validateTargetConfig(got); err == nil || !strings.Contains(err.Error(), "scriptc-entry builds a native binary, which needs target") {
		t.Errorf("entry without target scriptc must fail, got %v", err)
	}
}

func TestValidateTargetConfig_ScriptcOutNeedsEntry(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc", ScriptcOut: "app"}, "/proj")
	if err := validateTargetConfig(got); err == nil || !strings.Contains(err.Error(), "scriptc-out names the native binary, which needs a scriptc-entry") {
		t.Errorf("out without entry must fail, got %v", err)
	}
}

// scriptcProject writes a target-scriptc project with the real marker package and a fake scriptc printing stdout.
func scriptcProject(t *testing.T, fakeStdout string) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "tsconfig.json"), `{
  "compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler", "strict": true,
    "rootDir": "src", "outDir": "dist",
    "plugins": [{"name": "mion", "target": "scriptc", "scriptcEntry": "src/index.ts"}]},
  "include": ["src"]
}`)
	marker, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package: %v", err)
	}
	for rel, content := range marker {
		writeTestFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	writeTestFile(t, filepath.Join(dir, "src", "index.ts"), "import {createValidateFn} from '@mionjs/run-types';\nconst count: number = 1;\nexport const isCount = createValidateFn<number>();\nexport {count};\n")
	writeTestFile(t, filepath.Join(dir, "fake-stdout.txt"), fakeStdout)
	// The fake prints its recorded output with the emitted entry (scriptc's 7th argument) in place of ENTRY, and the
	// generated validator module (fnHash Eq2V) in place of VALIDATOR.
	writeTestFile(t, filepath.Join(dir, "fake-scriptc"), "#!/bin/sh\nhere=\"$(dirname \"$0\")\"\necho \"$@\" > \"$here/fake-args.txt\"\n"+
		"validator=\"$(find \"$here\" -path '*/types/Eq2V_*.ts' | head -1)\"\nsed -e \"s|ENTRY|$7|g\" -e \"s|VALIDATOR|$validator|g\" \"$here/fake-stdout.txt\"\nexit 1\n")
	if err := os.Chmod(filepath.Join(dir, "fake-scriptc"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runCompileChild runs `mion compile` in a child process (os.Exit ends it) and returns its exit code and output.
func runCompileChild(t *testing.T, testName, dir string) (int, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+testName+"$")
	cmd.Env = append(os.Environ(), "MION_SCRIPTC_CLI_DIR="+dir)
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(output)
}

// compileInChild is the child side: it compiles the project the parent named with the fake scriptc and exits.
func compileInChild(extra ...string) bool {
	dir := os.Getenv("MION_SCRIPTC_CLI_DIR")
	if dir == "" {
		return false
	}
	args := []string{"--tsconfig", filepath.Join(dir, "tsconfig.json"), "--cwd", dir, "--log-style", "lines", "--scriptc", filepath.Join(dir, "fake-scriptc")}
	runCompile(append(args, extra...))
	os.Exit(0)
	return true
}

const userFileEnvelope = `{"schema": "scriptc-diagnostics", "schemaVersion": 1, "success": false, "phase": "compile", "diagnostics": [
  {"code": "SC6001", "severity": "error", "message": "a conversion copies", "hint": "keep the value at its own type", "file": "ENTRY", "line": 3, "column": 7}
]}`

func TestCompile_ScriptcFindingReportedAtSource(t *testing.T) {
	if compileInChild("--scriptc-out", "app") {
		return
	}
	dir := scriptcProject(t, userFileEnvelope)
	code, output := runCompileChild(t, "TestCompile_ScriptcFindingReportedAtSource", dir)
	if code != 1 {
		t.Fatalf("a scriptc error must exit 1, got %d:\n%s", code, output)
	}
	want := filepath.Join(dir, "src", "index.ts") + "(2,7): error scriptc-build-error: scriptc SC6001: a conversion copies. scriptc hint: keep the value at its own type."
	if !strings.Contains(output, want) {
		t.Errorf("want %q in:\n%s", want, output)
	}
	args, err := os.ReadFile(filepath.Join(dir, "fake-args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := "build --strict --tier static-only --print diagnostics " + filepath.Join(dir, "dist", "index.ts") + " -o " + filepath.Join(dir, "app")
	if strings.TrimSpace(string(args)) != wantArgs {
		t.Errorf("scriptc args = %q, want %q", strings.TrimSpace(string(args)), wantArgs)
	}
}

const generatedEnvelope = `{"schema": "scriptc-diagnostics", "schemaVersion": 1, "success": false, "phase": "compile", "diagnostics": [
  {"code": "SC6107", "severity": "error", "message": "1 function compiles to the dynamic tier", "hint": "add types", "file": "VALIDATOR", "line": 1, "column": 1}
]}`

func TestCompile_ScriptcGeneratedFindingReportedAtCall(t *testing.T) {
	if compileInChild() {
		return
	}
	dir := scriptcProject(t, generatedEnvelope)
	code, output := runCompileChild(t, "TestCompile_ScriptcGeneratedFindingReportedAtCall", dir)
	want := filepath.Join(dir, "src", "index.ts") + "(3,49): error scriptc-generated-code-error: scriptc SC6107 in the `createValidateFn` code mion generated for this call's type, which this call runs: 1 function compiles to the dynamic tier. This validator takes `unknown` input"
	if code != 1 || !strings.Contains(output, want) || !strings.Contains(output, "{typedInput: true}") {
		t.Errorf("want exit 1 and %q with the typedInput hint, got %d:\n%s", want, code, output)
	}
}

func TestCompile_ScriptcCrashReportsItsOutput(t *testing.T) {
	if compileInChild() {
		return
	}
	dir := scriptcProject(t, "thread 'main' panicked at lower.rs:12\n")
	code, output := runCompileChild(t, "TestCompile_ScriptcCrashReportsItsOutput", dir)
	if code != 1 || !strings.Contains(output, "error scriptc-build-crashed: `scriptc build` stopped without printing its diagnostics (exit code 1): thread 'main' panicked at lower.rs:12") {
		t.Errorf("want the crash error with scriptc's output and exit 1, got %d:\n%s", code, output)
	}
}

func TestCompile_ScriptcEntryMustBeEmitted(t *testing.T) {
	if compileInChild("--scriptc-entry", "src/missing.ts") {
		return
	}
	dir := scriptcProject(t, userFileEnvelope)
	code, output := runCompileChild(t, "TestCompile_ScriptcEntryMustBeEmitted", dir)
	if code == 0 || !strings.Contains(output, "scriptc-entry "+filepath.Join(dir, "src", "missing.ts")+" is not a project source this compile emitted") {
		t.Errorf("want a config error naming the entry, got %d:\n%s", code, output)
	}
}

func TestCompile_MissingScriptcIsAConfigError(t *testing.T) {
	if compileInChild("--scriptc", "no-such-scriptc") {
		return
	}
	dir := scriptcProject(t, userFileEnvelope)
	code, output := runCompileChild(t, "TestCompile_MissingScriptcIsAConfigError", dir)
	if code == 0 || !strings.Contains(output, "scriptc binary "+filepath.Join(dir, "no-such-scriptc")+" not found (--scriptc)") {
		t.Errorf("want the missing-binary error, got %d:\n%s", code, output)
	}
}
