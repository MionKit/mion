package program

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"
)

// TestHiddenFS_AnswersAsAbsent: under the hidden dir only the visible files and their directories exist.
func TestHiddenFS_AnswersAsAbsent(t *testing.T) {
	base := newOverlayFS(osvfs.FS(), map[string]string{
		"/virtual/src/a.ts":           "a",
		"/virtual/gen/types/kept.js":  "kept",
		"/virtual/gen/types/new.js":   "new",
		"/virtual/gen/rpc/batches.js": "batches",
	})
	hidden := newHiddenFS(base, "/virtual/gen", []string{"/virtual/gen/types/kept.js", "/virtual/src/a.ts"})

	for path, want := range map[string]bool{
		"/virtual/src/a.ts": true, "/virtual/gen/types/kept.js": true,
		"/virtual/gen/types/new.js": false, "/virtual/gen/rpc/batches.js": false,
	} {
		if got := hidden.FileExists(path); got != want {
			t.Errorf("FileExists(%s) = %v, want %v", path, got, want)
		}
		if _, got := hidden.ReadFile(path); got != want {
			t.Errorf("ReadFile(%s) ok = %v, want %v", path, got, want)
		}
	}
	for path, want := range map[string]bool{"/virtual/gen": true, "/virtual/gen/types": true, "/virtual/gen/rpc": false} {
		if got := hidden.DirectoryExists(path); got != want {
			t.Errorf("DirectoryExists(%s) = %v, want %v", path, got, want)
		}
	}
	if got := hidden.GetAccessibleEntries("/virtual/gen"); !slices.Equal(got.Directories, []string{"types"}) || len(got.Files) != 0 {
		t.Errorf("entries of gen = %+v, want the types dir alone", got)
	}
	if got := hidden.GetAccessibleEntries("/virtual/gen/types"); !slices.Equal(got.Files, []string{"kept.js"}) {
		t.Errorf("entries of gen/types = %+v, want kept.js alone", got)
	}
	if got := hidden.GetAccessibleEntries("/virtual"); !slices.Contains(got.Directories, "gen") || !slices.Contains(got.Directories, "src") {
		t.Errorf("entries of /virtual = %+v, want gen and src", got)
	}

	empty := newHiddenFS(base, "/virtual/gen", nil)
	if empty.DirectoryExists("/virtual/gen") || slices.Contains(empty.GetAccessibleEntries("/virtual").Directories, "gen") {
		t.Errorf("a hidden dir with no visible file should not exist")
	}
	var _ vfs.FS = hidden
}

// TestHiddenFS_StatWalkAndConfigFiles: Stat and WalkDir skip what is hidden, and a non-code file stays readable,
// so a gen dir holding the whole project keeps its package.json files.
func TestHiddenFS_StatWalkAndConfigFiles(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"gen/types/kept.js": "kept", "gen/types/new.js": "new", "gen/rpc/batches.js": "batches", "gen/package.json": "{}",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := tspath.NormalizePath(filepath.Join(root, "gen"))
	hidden := newHiddenFS(osvfs.FS(), dir, []string{dir + "/types/kept.js"})

	if hidden.Stat(dir+"/types") == nil || hidden.Stat(dir+"/types/kept.js") == nil {
		t.Errorf("Stat should see the visible dir and file")
	}
	if hidden.Stat(dir+"/types/new.js") != nil || hidden.Stat(dir+"/rpc") != nil {
		t.Errorf("Stat should not see a hidden file or a dir holding none visible")
	}
	if _, ok := hidden.ReadFile(dir + "/package.json"); !ok {
		t.Errorf("package.json under the hidden dir should stay readable")
	}
	var walked []string
	err := hidden.WalkDir(dir, func(path string, entry vfs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			walked = append(walked, strings.TrimPrefix(path, dir+"/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(walked)
	if want := []string{"package.json", "types/kept.js"}; !slices.Equal(walked, want) {
		t.Errorf("walked %v, want %v", walked, want)
	}
}
