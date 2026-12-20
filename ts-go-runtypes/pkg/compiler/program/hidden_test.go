package program

import (
	"slices"
	"testing"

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
