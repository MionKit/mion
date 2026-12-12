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

// targetReaders may name the compile target; everything else asks the Profile a capability.
// resolver.go only declares Options.Target and hands it to target.New.
var targetReaders = []string{"pkg/target/", "pkg/constants/", "pkg/cli/", "pkg/compiler/resolver/resolver.go"}

// readsTarget names how node reads the compile target: a constants.Target* name, Target.IsScriptc, or a
// "scriptc" literal compared or switched on.
func readsTarget(node ast.Node) string {
	switch node := node.(type) {
	case *ast.SelectorExpr:
		if node.Sel.Name == "IsScriptc" {
			return node.Sel.Name
		}
		if pkg, ok := node.X.(*ast.Ident); ok && pkg.Name == "constants" && strings.HasPrefix(node.Sel.Name, "Target") {
			return "constants." + node.Sel.Name
		}
	case *ast.BinaryExpr:
		if (node.Op == token.EQL || node.Op == token.NEQ) && (isScriptcLiteral(node.X) || isScriptcLiteral(node.Y)) {
			return `a "scriptc" comparison`
		}
	case *ast.CaseClause:
		for _, expr := range node.List {
			if isScriptcLiteral(expr) {
				return `a "scriptc" case`
			}
		}
	}
	return ""
}

func isScriptcLiteral(expr ast.Expr) bool {
	literal, ok := expr.(*ast.BasicLit)
	return ok && literal.Kind == token.STRING && literal.Value == `"scriptc"`
}

func TestProfile_OnlyTargetReadersReadTheTarget(t *testing.T) {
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
				if read := readsTarget(node); read != "" {
					t.Errorf("%s reads the target through %s: ask a Profile capability instead", fileSet.Position(node.Pos()), read)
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

func TestReadsTarget_CatchesEachSpelling(t *testing.T) {
	for _, src := range []string{
		`opts.Target.IsScriptc()`,
		`constants.TargetScriptc`,
		`opts.Target == "scriptc"`,
		`"scriptc" != string(opts.Target)`,
		`func() { switch opts.Target { case "scriptc": } }`,
	} {
		expr, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		ast.Inspect(expr, func(node ast.Node) bool {
			found = found || readsTarget(node) != ""
			return true
		})
		if !found {
			t.Errorf("%s is not caught", src)
		}
	}
	if expr, _ := parser.ParseExpr(`exec.LookPath("scriptc")`); readsTarget(expr) != "" {
		t.Error("a plain scriptc string is caught")
	}
}
