package program

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
)

// Windows spells an absolute path with backslashes, which tsgo refuses with a panic.
func TestConfigChain_TakesAPathWithBackslashes(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"tsconfig.json": `{"extends": "./base.json"}`, "base.json": `{}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := tspath.NormalizePath(dir)
	want := []string{root + "/tsconfig.json", root + "/base.json"}
	if got := ConfigChain(dir + `\tsconfig.json`); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
