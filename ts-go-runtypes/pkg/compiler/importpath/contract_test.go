package importpath

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// eachSource parses every file of the packages writing and rewriting code, tests aside.
func eachSource(t *testing.T, mode parser.Mode, visit func(path string, file *ast.File)) {
	t.Helper()
	for _, dir := range []string{"../../cachegen", ".."} {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, mode)
			if err == nil {
				visit(filepath.ToSlash(path), file)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// regexpFiles are the only files of the compiler importing regexp; neither looks for anything in generated code.
var regexpFiles = map[string]string{
	"../../cachegen/purefunctions/hash.go": "evens out the spaces of an author's body before its hash",
	"../marker/marker.go":                  "checks a package name",
}

// TestNoRegexpReadsCode pins that no code is matched as text: imports come from recorded names, import paths from data.
func TestNoRegexpReadsCode(t *testing.T) {
	importing := map[string]bool{}
	eachSource(t, parser.ImportsOnly, func(path string, file *ast.File) {
		for _, spec := range file.Imports {
			if imported, _ := strconv.Unquote(spec.Path.Value); imported != "regexp" {
				continue
			}
			importing[path] = true
			if regexpFiles[path] == "" {
				t.Errorf("%s imports regexp", path)
			}
		}
	})
	for path := range regexpFiles {
		if !importing[path] {
			t.Errorf("%s no longer imports regexp: drop its row", path)
		}
	}
}

// printCalls are the methods of a code tree's node giving its text.
var printCalls = map[string]bool{"Src": true, "Kept": true, "OwnText": true, "Reprint": true}

// printSites are the functions printing a code tree, with how many prints each holds.
var printSites = map[string]int{
	"../../cachegen/typefunctions/printclosure.go slots":            3, // the entry's factory, once per form it ships
	"../../cachegen/typefunctions/codenode/codenode.go child":       1, // a node with a kept text or its own print
	"../../cachegen/typefunctions/codenode/accessor.go Cast":        1, // the TS-only cast of an accessor, whose text is kept
	"../../cachegen/typefunctions/remove_unknown_keys.go emitTuple": 1, // a slot's number, in a diagnostic
}

// TestPrintSites pins where a tree becomes text: a print anywhere else gives code to read back, which the tree answers.
func TestPrintSites(t *testing.T) {
	found := map[string]int{}
	eachSource(t, 0, func(path string, file *ast.File) {
		for _, declaration := range file.Decls {
			name := ""
			if fn, ok := declaration.(*ast.FuncDecl); ok {
				name = fn.Name.Name
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if selector, ok := call.Fun.(*ast.SelectorExpr); ok && printCalls[selector.Sel.Name] {
						found[path+" "+name]++
					}
				}
				return true
			})
		}
	})
	if !maps.Equal(found, printSites) {
		t.Errorf("trees are printed at %v, want %v", found, printSites)
	}
}
