package target

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// targetReaders may name the scriptc target: the profile itself, the target's own constant, the CLI that
// validates it and the native build that runs it. Everything else asks the Profile a capability.
var targetReaders = []string{"pkg/target/", "pkg/constants/", "pkg/cli/", "pkg/scriptcbuild/"}

func TestProfile_OnlyTargetReadersNameTheScriptcTarget(t *testing.T) {
	root := filepath.Join("..", "..")
	fileSet := token.NewFileSet()
	for _, dir := range []string{"pkg", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			for _, allowed := range targetReaders {
				if strings.HasPrefix(rel, allowed) {
					return nil
				}
			}
			file, err := parser.ParseFile(fileSet, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok && (selector.Sel.Name == "IsScriptc" || selector.Sel.Name == "TargetScriptc") {
					t.Errorf("%s reads %s: ask a Profile capability instead", fileSet.Position(selector.Pos()), selector.Sel.Name)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
