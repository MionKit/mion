package visitorcontract

import (
	"go/ast"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every package holding a RunType-kind switch or a ...Visitor calls Check from its tests, so a new one cannot skip it.
func TestModule_EveryPackageWithWalksCallsTheContract(t *testing.T) {
	_, root := locate(t)
	problems, err := guardProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// The guard itself, on a fixture module: only pkg/walks holds a walk and skips Check (pkg/checked calls it, pkg/plain
// holds none).
func TestGuard_FlagsAPackageThatSkipsTheContract(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("testdata", "guardmodule"))
	if err != nil {
		t.Fatal(err)
	}
	problems, err := guardProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"pkg/walks holds a RunType-kind switch or a ...Visitor: call visitorcontract.Check(t, nil) from a test in it",
	}
	if !slices.Equal(problems, want) {
		t.Errorf("guard problems:\n%s\nwant:\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
}

func guardProblems(root string) ([]string, error) {
	mod, err := loadModule(root)
	if err != nil {
		return nil, err
	}
	dirs, err := mod.packageDirs()
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, dir := range dirs {
		loaded, err := mod.load(dir)
		if err != nil {
			return nil, err
		}
		if mod.holdsWalks(loaded) && !mod.callsCheck(loaded) {
			rel, _ := filepath.Rel(mod.root, dir)
			problems = append(problems, filepath.ToSlash(rel)+" holds a RunType-kind switch or a ...Visitor: call "+
				"visitorcontract.Check(t, nil) from a test in it")
		}
	}
	return problems, nil
}

func (mod *module) holdsWalks(loaded *pkg) bool {
	for _, file := range loaded.files {
		if file.test {
			continue
		}
		for _, decl := range file.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if strings.HasSuffix(fn.Name.Name, "Visitor") {
				return true
			}
			for _, found := range mod.enumSwitches(loaded, file, fn.Body) {
				if mod.isRunTypeKind(found.key) {
					return true
				}
			}
		}
	}
	return false
}

func (mod *module) callsCheck(loaded *pkg) bool {
	self := mod.path + "/pkg/testfixtures/visitorcontract"
	for _, file := range loaded.files {
		if !file.test {
			continue
		}
		found := false
		ast.Inspect(file.ast, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return !found
			}
			if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Check" {
				if local, ok := selector.X.(*ast.Ident); ok && mod.importsOf(file)[local.Name] == self {
					found = true
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}
