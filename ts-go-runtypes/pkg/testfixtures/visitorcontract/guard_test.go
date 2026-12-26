package visitorcontract

import (
	"go/ast"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// pendingPackages hold RunType-kind walks but join the contract in a later part; an entry that calls Check fails.
var pendingPackages = map[string]bool{
	"pkg/cachegen/typefunctions":          true,
	"pkg/cachegen/typefunctions/codenode": true,
}

// Every package holding a RunType-kind switch or a ...Visitor calls Check from its tests, so a new one cannot skip it.
func TestModule_EveryPackageWithWalksCallsTheContract(t *testing.T) {
	_, root := locate(t)
	problems, err := guardProblems(root, pendingPackages)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

// The guard itself, on a fixture module that breaks each of its four rules once.
func TestGuard_FlagsEachBrokenRule(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("testdata", "guardmodule"))
	if err != nil {
		t.Fatal(err)
	}
	pending := map[string]bool{"pkg/checked": true, "pkg/plain": true, "pkg/gone": true}
	problems, err := guardProblems(root, pending)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"pkg/checked calls visitorcontract.Check now: delete it from pendingPackages",
		"pkg/plain holds no RunType-kind walk: delete it from pendingPackages",
		"pkg/walks holds a RunType-kind switch or a ...Visitor: call visitorcontract.Check(t, nil) from a test in it",
		"pendingPackages names pkg/gone, which is no package: delete the entry",
	}
	if !slices.Equal(problems, want) {
		t.Errorf("guard problems:\n%s\nwant:\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
}

func guardProblems(root string, pending map[string]bool) ([]string, error) {
	mod, err := loadModule(root)
	if err != nil {
		return nil, err
	}
	dirs, err := mod.packageDirs()
	if err != nil {
		return nil, err
	}
	var problems []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		rel, _ := filepath.Rel(mod.root, dir)
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		loaded, err := mod.load(dir)
		if err != nil {
			return nil, err
		}
		needs, calls := mod.holdsWalks(loaded), mod.callsCheck(loaded)
		switch {
		case pending[rel] && calls:
			problems = append(problems, rel+" calls visitorcontract.Check now: delete it from pendingPackages")
		case pending[rel] && !needs:
			problems = append(problems, rel+" holds no RunType-kind walk: delete it from pendingPackages")
		case needs && !calls && !pending[rel]:
			problems = append(problems, rel+" holds a RunType-kind switch or a ...Visitor: call visitorcontract.Check(t, nil) "+
				"from a test in it")
		}
	}
	var gone []string
	for rel := range pending {
		if !seen[rel] {
			gone = append(gone, "pendingPackages names "+rel+", which is no package: delete the entry")
		}
	}
	sort.Strings(gone)
	return append(problems, gone...), nil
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
