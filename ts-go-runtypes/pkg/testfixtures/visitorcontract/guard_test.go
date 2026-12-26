package visitorcontract

import (
	"go/ast"
	"path/filepath"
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
	mod, err := loadModule(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	mod.mu.Lock()
	defer mod.mu.Unlock()
	seen := map[string]bool{}
	for _, dir := range mod.packageDirs() {
		rel, _ := filepath.Rel(mod.root, dir)
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		loaded, err := mod.loadLocked(dir)
		if err != nil {
			t.Fatal(err)
		}
		needs, calls := mod.holdsWalks(loaded), mod.callsCheck(loaded)
		switch {
		case pendingPackages[rel] && calls:
			t.Errorf("%s calls visitorcontract.Check now: delete it from pendingPackages", rel)
		case pendingPackages[rel] && !needs:
			t.Errorf("%s holds no RunType-kind walk: delete it from pendingPackages", rel)
		case needs && !calls && !pendingPackages[rel]:
			t.Errorf("%s holds a RunType-kind switch or a ...Visitor: call visitorcontract.Check(t, visitorcontract.Options{}) "+
				"from a test in it", rel)
		}
	}
	for rel := range pendingPackages {
		if !seen[rel] {
			t.Errorf("pendingPackages names %s, which is no package: delete the entry", rel)
		}
	}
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
