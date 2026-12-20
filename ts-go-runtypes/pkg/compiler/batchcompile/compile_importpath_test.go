package batchcompile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// developerNote is a developer's own string spelling a virtual path, which no lane rewrites.
const developerNote = "export const note = \"import {x} from 'rtmod:/x.js'\";\n"

// TestCompile_JsLaneImportPaths pins the emitted import lines of a flat and a nested source, and keeps a
// developer's own text as written.
func TestCompile_JsLaneImportPaths(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	writeFile(t, filepath.Join(tmp, "src", "nested", "bar.ts"), fooTS)
	writeFile(t, filepath.Join(tmp, "src", "note.ts"), developerNote)
	compileProject(t, tmp, nil)
	assertLines(t, "foo.js", importLines(readEmitted(t, tmp, "foo.js")),
		"import { __rt_s8c5Emr } from '../.mion/types/rt/V4R7Ulw7ne.js';")
	assertLines(t, "nested/bar.js", importLines(readEmitted(t, tmp, "nested/bar.js")),
		"import { __rt_s8c5Emr } from '../../.mion/types/rt/WtXKCOny9X.js';")
	if js := readEmitted(t, tmp, "note.js"); !strings.Contains(js, "import {x} from 'rtmod:/x.js'") {
		t.Errorf("the developer's string was rewritten:\n%s", js)
	}
}

// TestCompile_JsLaneImportPathsReflection: the reflection call shape gets the same relative import lines.
func TestCompile_JsLaneImportPathsReflection(t *testing.T) {
	tmp := t.TempDir()
	reflected := strings.Replace(fooTS, "getRunTypeId<User>()", "getRunTypeId(user)", 1) + "const user: User = {id: 1, name: 'a'};\n"
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), reflected)
	writeFile(t, filepath.Join(tmp, "src", "nested", "bar.ts"), reflected)
	compileProject(t, tmp, nil)
	assertLines(t, "foo.js", importLines(readEmitted(t, tmp, "foo.js")),
		"import { __rt_s8c5Emr } from '../.mion/types/rt/V4R7Ulw7ne.js';")
	assertLines(t, "nested/bar.js", importLines(readEmitted(t, tmp, "nested/bar.js")),
		"import { __rt_s8c5Emr } from '../../.mion/types/rt/WtXKCOny9X.js';")
}

// TestCompile_CommonJsRequiresTheRealPath: CommonJS output names the gen module by its real path.
func TestCompile_CommonJsRequiresTheRealPath(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), strings.Replace(tsconfigJSON, `"module": "ESNext"`, `"module": "CommonJS"`, 1))
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	compileProject(t, tmp, nil)
	assertLines(t, "foo.js", importLines(readEmitted(t, tmp, "foo.js")),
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
	assertNoDiagnostics(t, compileProject(t, tmp, nil))
	if got := strings.Join(distFiles(t, tmp), ","); got != "foo.js" {
		t.Fatalf("dist holds %s, want foo.js alone", got)
	}
	assertLines(t, "foo.js", importLines(readEmitted(t, tmp, "foo.js")),
		"import { __rt_s8c5Emr } from '../.mion/types/rt/V4R7Ulw7ne.js';")
}

// TestCompile_IncludedGenDirStaysVisible: a config including the gen dir lists the modules a fresh build just
// generated, which the first program never saw. They stay in the second program and are emitted as before.
func TestCompile_IncludedGenDirStaysVisible(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), strings.NewReplacer(`"rootDir": "src", `, "", `["src"]`, `["src", "gen"]`).Replace(allowJsTsconfig))
	writeFile(t, filepath.Join(tmp, "src", "runtypes.d.ts"), runtypesDTS)
	writeFile(t, filepath.Join(tmp, "src", "foo.ts"), fooTS)
	compileProject(t, tmp, func(opts *Options) { opts.GenDir = filepath.Join(tmp, "gen") })
	js := readEmitted(t, tmp, "src/foo.js")
	if !strings.Contains(js, "from '../../gen/types/rt/") {
		t.Errorf("dist/src/foo.js should import the gen module from two levels up:\n%s", js)
	}
	if emitted, _ := filepath.Glob(filepath.Join(tmp, "dist", "gen", "types", "rt", "*.js")); len(emitted) == 0 {
		t.Errorf("the included gen modules were not emitted, dist holds %v", distFiles(t, tmp))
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
	assertNoDiagnostics(t, compileProject(t, tmp, nil))
	if got := strings.Join(distFiles(t, tmp), ","); got != "foo.js,foo.js.map" {
		t.Errorf("dist holds %s, want foo.js and its map", got)
	}
}
