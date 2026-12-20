package program

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
)

// A workspace package reached both through its name (a symlink in node_modules) and through a direct path: the
// files it shares must be project sources in every build. Before mion's loader patch, a file first reached
// through the package kept the package depth in ~86% of builds with this shape, so 64 builds all pass only fixed.
func TestNew_SharedPackageFilesAreProjectSourcesEveryBuild(t *testing.T) {
	const pairs = 8
	const builds = 64
	// Real path: macOS's temp dir is a symlink, which would split the two routes into different files.
	tempDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cwd := tspath.NormalizePath(tempDir)
	var index, direct strings.Builder
	files := map[string]string{
		"tsconfig.json": `{
  "compilerOptions": {"module": "ESNext", "moduleResolution": "bundler", "target": "ESNext", "noEmit": true, "types": []},
  "include": ["byName.ts", "byPath.ts"]
}`,
		"byName.ts":        `export * from 'lib';`,
		"lib/package.json": `{"name": "lib", "exports": {".": {"types": "./src/index.ts"}}}`,
	}
	want := []string{"/byName.ts", "/byPath.ts"}
	for i := range pairs {
		fmt.Fprintf(&index, "export * from './server%d';\nexport * from './csrf%d';\n", i, i)
		fmt.Fprintf(&direct, "export * from './lib/src/server%d';\n", i)
		files[fmt.Sprintf("lib/src/server%d.ts", i)] = fmt.Sprintf("import {csrf%d} from './csrf%d';\nexport const server%d = csrf%d;\n", i, i, i, i)
		files[fmt.Sprintf("lib/src/csrf%d.ts", i)] = fmt.Sprintf("export const csrf%d = %d;\n", i, i)
		want = append(want, fmt.Sprintf("/lib/src/server%d.ts", i), fmt.Sprintf("/lib/src/csrf%d.ts", i))
	}
	files["lib/src/index.ts"] = index.String()
	files["byPath.ts"] = direct.String()
	slices.Sort(want)
	// On disk, not an overlay: the package must be a symlink, as pnpm links a workspace package.
	for name, text := range files {
		writeConfigFile(t, tspath.ResolvePath(cwd, name), text)
	}
	if err := os.Mkdir(tspath.ResolvePath(cwd, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tspath.ResolvePath(cwd, "lib"), tspath.ResolvePath(cwd, "node_modules/lib")); err != nil {
		t.Fatal(err)
	}

	results := make([]string, builds)
	var wg sync.WaitGroup
	for build := range builds {
		wg.Go(func() {
			prog, err := New(Options{Cwd: cwd, TsconfigPath: "tsconfig.json"})
			if err != nil {
				results[build] = err.Error()
				return
			}
			var projectSources []string
			for _, sourceFile := range prog.TS.GetSourceFiles() {
				if !prog.TS.IsSourceFileDefaultLibrary(sourceFile.Path()) && !prog.TS.IsSourceFileFromExternalLibrary(sourceFile) {
					projectSources = append(projectSources, strings.TrimPrefix(sourceFile.FileName(), cwd))
				}
			}
			slices.Sort(projectSources)
			results[build] = strings.Join(projectSources, "\n")
		})
	}
	wg.Wait()

	wantText := strings.Join(want, "\n")
	for build, got := range results {
		if got != wantText {
			t.Fatalf("build %d of %d: project sources differ\ngot:\n%s\nwant:\n%s", build+1, builds, got, wantText)
		}
	}
}
