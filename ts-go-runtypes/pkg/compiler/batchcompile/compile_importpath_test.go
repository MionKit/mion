package batchcompile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// importLines returns the emitted import statements naming the gen dir, in order.
func importLines(js string) []string {
	var lines []string
	for _, line := range strings.Split(js, "\n") {
		if strings.Contains(line, ".mion/") || strings.Contains(line, "rtmod:") {
			lines = append(lines, line)
		}
	}
	return lines
}

func assertLines(t *testing.T, name string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s import lines:\n got %q\nwant %q", name, got, want)
	}
}

func assertNoDiagnostics(t *testing.T, result *Result) {
	t.Helper()
	for _, diag := range result.Diagnostics {
		t.Errorf("diagnostic: %+v", diag)
	}
}

func compileCode(t *testing.T, tmp string) *Result {
	t.Helper()
	result, err := Run(Options{
		Cwd: tmp, TsconfigPath: "tsconfig.json", GenDir: filepath.Join(tmp, ".mion"),
		ResolverOpts: resolver.Options{Cwd: tmp, EmitMode: constants.EmitCode, ModuleMode: constants.ModuleModeDefault,
			InlineMode: constants.InlineModeDefault, CacheDir: filepath.Join(tmp, ".cache")},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return result
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}

// TestCompile_JsLaneImportPaths pins the emitted import lines of a flat and a nested source.
func TestCompile_JsLaneImportPaths(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	writeFile(t, filepath.Join(tmp, "src", "nested", "bar.ts"), fooTS)
	compileCode(t, tmp)
	assertLines(t, "foo.js", importLines(readFile(t, filepath.Join(tmp, "dist", "foo.js"))),
		"import { __rt_s8c5Emr } from '../.mion/types/rt/V4R7Ulw7ne.js';")
	assertLines(t, "nested/bar.js", importLines(readFile(t, filepath.Join(tmp, "dist", "nested", "bar.js"))),
		"import { __rt_s8c5Emr } from '../../.mion/types/rt/WtXKCOny9X.js';")
}

// TestCompile_CommonJsRequiresTheRealPath: CommonJS output names the gen module by its real path.
func TestCompile_CommonJsRequiresTheRealPath(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), strings.Replace(tsconfigJSON, `"module": "ESNext"`, `"module": "CommonJS"`, 1))
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	compileCode(t, tmp)
	assertLines(t, "foo.js", importLines(readFile(t, filepath.Join(tmp, "dist", "foo.js"))),
		`const V4R7Ulw7ne_js_1 = require("../.mion/types/rt/V4R7Ulw7ne.js");`)
}

// allowJsTsconfig puts dist/a.js at the depth of src/a.ts, so an import spelled for dist resolves from src too.
const allowJsTsconfig = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler",
    "rootDir": "src", "outDir": "dist", "allowJs": true, "strict": true
  },
  "include": ["src"]
}
`

// distFiles lists every file under dist, relative to it.
func distFiles(t *testing.T, tmp string) []string {
	t.Helper()
	var files []string
	filepath.WalkDir(filepath.Join(tmp, "dist"), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(filepath.Join(tmp, "dist"), path)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files
}

// TestCompile_AllowJsKeepsTheGenDirOut: the spelled import resolves from the source's dir onto the gen module, which
// allowJs would pull into the program and emit into dist. The second program hides it.
func TestCompile_AllowJsKeepsTheGenDirOut(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), allowJsTsconfig)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	assertNoDiagnostics(t, compileCode(t, tmp))
	if got := strings.Join(distFiles(t, tmp), ","); got != "foo.js" {
		t.Fatalf("dist holds %s, want foo.js alone", got)
	}
	assertLines(t, "foo.js", importLines(readFile(t, filepath.Join(tmp, "dist", "foo.js"))),
		"import { __rt_s8c5Emr } from '../.mion/types/rt/V4R7Ulw7ne.js';")
}

// TestCompile_IncludedGenDirStaysVisible: a config including the gen dir lists the modules a fresh build just
// generated, which the first program never saw. They stay in the second program and are emitted as before.
func TestCompile_IncludedGenDirStaysVisible(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), strings.NewReplacer(`"rootDir": "src", `, "", `["src"]`, `["src", "gen"]`).Replace(allowJsTsconfig))
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	_, err := Run(Options{
		Cwd: tmp, TsconfigPath: "tsconfig.json", GenDir: filepath.Join(tmp, "gen"),
		ResolverOpts: resolver.Options{Cwd: tmp, EmitMode: constants.EmitCode, ModuleMode: constants.ModuleModeDefault,
			InlineMode: constants.InlineModeDefault, CacheDir: filepath.Join(tmp, ".cache")},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	js := readFile(t, filepath.Join(tmp, "dist", "src", "foo.js"))
	if !strings.Contains(js, "from '../../gen/types/rt/") {
		t.Errorf("dist/src/foo.js should import the gen module from two levels up:\n%s", js)
	}
	if emitted, _ := filepath.Glob(filepath.Join(tmp, "dist", "gen", "types", "rt", "*.js")); len(emitted) == 0 {
		t.Errorf("the included gen modules were not emitted, dist holds %v", distFiles(t, tmp))
	}
}

// TestCompile_TsModeKeepsAnUntouchedFileAsRead: the TypeScript tree writes a file mion did not rewrite byte for
// byte, a fake path in the developer's own text included.
func TestCompile_TsModeKeepsAnUntouchedFileAsRead(t *testing.T) {
	tmp := t.TempDir()
	const note = "export const note = \"import {x} from 'rtmod:/x.js'\";\n"
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	writeFile(t, filepath.Join(tmp, "src", "note.ts"), note)
	if _, err := Run(Options{
		Cwd: tmp, TsconfigPath: "tsconfig.json", GenDir: filepath.Join(tmp, ".mion"),
		ResolverOpts: resolver.Options{Cwd: tmp, EmitMode: constants.EmitTS, ModuleMode: constants.ModuleModeDefault,
			InlineMode: constants.InlineModeDefault, CacheDir: filepath.Join(tmp, ".cache")},
	}); err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := readFile(t, filepath.Join(tmp, "dist", "note.ts")); got != note {
		t.Errorf("note.ts changed:\n got %q\nwant %q", got, note)
	}
}

// TestCheckPredictedOutputs_NamesBothPaths: a prediction tsgo did not follow fails, naming the source and the path.
func TestCheckPredictedOutputs_NamesBothPaths(t *testing.T) {
	outputs := &jsOutputs{cwd: "/app", outDir: "/app/dist", commonDir: "/app/src/"}
	rewritten := []string{"/app/src/a.ts"}
	if err := checkPredictedOutputs(outputs, rewritten, map[string]string{"/app/dist/a.js": ""}); err != nil {
		t.Fatalf("a right prediction failed: %v", err)
	}
	err := checkPredictedOutputs(outputs, rewritten, map[string]string{"/app/dist/src/a.js": "", "/app/dist/a.d.ts": ""})
	if err == nil || !strings.Contains(err.Error(), "/app/src/a.ts") || !strings.Contains(err.Error(), "/app/dist/a.ts") {
		t.Fatalf("want an error naming /app/src/a.ts and /app/dist/a.ts, got %v", err)
	}
}

// TestCompile_RewrittenPackageFileIsNotEmitted: a `.ts` file of an installed package can hold sites mion rewrites,
// yet tsgo never emits it, so the output check skips it.
func TestCompile_RewrittenPackageFileIsNotEmitted(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS+"export {libId} from 'lib';\n")
	writeFile(t, filepath.Join(tmp, "node_modules", "lib", "package.json"), `{"name": "lib", "types": "./index.ts"}`)
	writeFile(t, filepath.Join(tmp, "node_modules", "lib", "index.ts"), strings.Replace(fooTS, "userId", "libId", 1))
	assertNoDiagnostics(t, compileCode(t, tmp))
	if got := strings.Join(distFiles(t, tmp), ","); got != "foo.js,foo.js.map" {
		t.Errorf("dist holds %s, want foo.js and its map", got)
	}
}
