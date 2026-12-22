package typefunctions

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// printSites are the functions printing a tree, with how many prints each holds.
var printSites = map[string]int{
	"printclosure.go slots":            3, // the entry's factory, once per form it ships
	"codenode/codenode.go child":       1, // a node with a kept text or its own print
	"codenode/accessor.go Cast":        1, // the TS-only cast of an accessor, whose text is kept
	"remove_unknown_keys.go emitTuple": 1, // a slot's number, in a diagnostic
}

// TestPrintSites pins where a tree becomes text: a print anywhere else gives code to read back, which the tree answers.
func TestPrintSites(t *testing.T) {
	found := map[string]int{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			name := ""
			if fn, ok := declaration.(*ast.FuncDecl); ok {
				name = fn.Name.Name
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok && selector.Sel.Name == "Src" {
					found[filepath.ToSlash(path)+" "+name]++
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(found, printSites) {
		t.Errorf("trees are printed at %v, want %v", found, printSites)
	}
}
