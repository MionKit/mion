package importpath

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestNoRegexpSpellsAnImport pins that the packages writing import paths spell them from data, never by a regex over
// text: none of their non-test files imports regexp.
func TestNoRegexpSpellsAnImport(t *testing.T) {
	for _, dir := range []string{"../resolver", "../sourcerewrite", "../batchcompile", "."} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range file.Imports {
				if path, _ := strconv.Unquote(spec.Path.Value); path == "regexp" {
					t.Errorf("%s imports regexp", filepath.Join(dir, name))
				}
			}
		}
	}
}
