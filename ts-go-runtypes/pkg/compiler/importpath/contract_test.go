package importpath

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// regexpFiles are the only files of the compiler importing regexp; neither looks for anything in generated code.
var regexpFiles = map[string]string{
	"../../cachegen/purefunctions/hash.go": "evens out the spaces of an author's body before its hash",
	"../marker/marker.go":                  "checks a package name",
}

// TestNoRegexpReadsCode pins that the packages writing and rewriting code never match text: imports come from recorded
// names and import paths from data.
func TestNoRegexpReadsCode(t *testing.T) {
	importing := map[string]bool{}
	for _, dir := range []string{"../../cachegen", ".."} {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				if imported, _ := strconv.Unquote(spec.Path.Value); imported != "regexp" {
					continue
				}
				importing[path] = true
				if regexpFiles[filepath.ToSlash(path)] == "" {
					t.Errorf("%s imports regexp", path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for path := range regexpFiles {
		if !importing[filepath.FromSlash(path)] {
			t.Errorf("%s no longer imports regexp: drop its row", path)
		}
	}
}
