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

// eachSource parses the packages writing and rewriting code, tests aside.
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

// regexpFiles may import regexp: none reads generated code.
var regexpFiles = map[string]string{
	"../../cachegen/purefunctions/hash.go":                            "evens out the spaces of an author's body before its hash",
	"../../cachegen/typefunctions/formats/datetime/temporalLimits.go": "reads a Temporal date or time",
	"../../cachegen/typefunctions/mock_impossible.go":                 "runs the pattern of a rule on a name",
	"../../cachegen/typefunctions/template_rules.go":                  "runs the pattern of a template on allowed values",

	"../marker/marker.go": "checks a package name",
}

// No code is matched as text: imports come from recorded names, import paths from data.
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

// printCalls are the codenode calls giving a tree's text.
var printCalls = map[string]bool{"Src": true, "PrintAs": true, "PrintWithBody": true, "OwnText": true, "OwnPieces": true}

// printSites counts the prints in each function allowed to print a code tree.
var printSites = map[string]int{
	"../../cachegen/typefunctions/printclosure.go slots":                   4, // one per emit mode, and the entry's function beside a TypeScript factory
	"../../cachegen/typefunctions/formats/formatstest/context.go Hoist":    2, // the name of a hoisted line, for a test
	"../../cachegen/typefunctions/formats/rewrite_check.go Hoist":          1, // a hoisted line of the sample check
	"../../cachegen/typefunctions/formats/rewrite_check.go RewriteCheck":   2, // the rewrite and the check of a sample
	"../../cachegen/typefunctions/formats/rewrite_check.go LiteralCheck":   2, // the rewrite and the check of a fixed value
	"../../cachegen/typefunctions/remove_unknown_keys.go emitTuple":        1, // a slot's number, in a diagnostic
	"../../cachegen/typefunctions/mock_values.go mockRewrite":              1, // the sharing key of a string rewrite
	"../../cachegen/typefunctions/mock_values.go Text":                     1, // the type a `v/<id>` module declares
	"../../cachegen/typefunctions/class_handler.go ClassHandlerModuleBody": 1, // the handler module
}

// A print anywhere else gives code to read back, which the tree already answers.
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
