package typeid

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const checkerFolder = "../../../../third_party/tsgolint/typescript-go/internal/checker"

// TestCheckerShimMatchesChecker: a linked method that is renamed fails the link, but one whose signature changed still
// builds and reads its arguments wrong. So the two declarations are compared.
func TestCheckerShimMatchesChecker(t *testing.T) {
	methods := map[string]*ast.FuncType{}
	files, err := filepath.Glob(filepath.Join(checkerFolder, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no checker source in %s: %v", checkerFolder, err)
	}
	for _, file := range files {
		for _, function := range functionsOf(t, file) {
			if function.Recv == nil {
				continue
			}
			if types.ExprString(function.Recv.List[0].Type) == "*Checker" {
				methods[function.Name.Name] = function.Type
			}
		}
	}
	linked := 0
	for _, function := range functionsOf(t, "checker_shim.go") {
		target := linkTarget(function)
		_, name, found := strings.Cut(target, "internal/checker.(*Checker).")
		if !found {
			t.Fatalf("%s links %q, not a checker method", function.Name.Name, target)
		}
		linked++
		method := methods[name]
		if method == nil {
			t.Errorf("typescript-go has no Checker.%s: find its new name for %s", name, function.Name.Name)
			continue
		}
		want := append([]string{"*checker.Checker"}, typesOf(method.Params, true)...)
		if got := typesOf(function.Type.Params, false); !slices.Equal(got, want) {
			t.Errorf("Checker.%s takes %v, %s declares %v", name, want, function.Name.Name, got)
		}
		if got, want := typesOf(function.Type.Results, false), typesOf(method.Results, true); !slices.Equal(got, want) {
			t.Errorf("Checker.%s returns %v, %s declares %v", name, want, function.Name.Name, got)
		}
	}
	if linked != 2 {
		t.Errorf("want 2 linked methods, got %d", linked)
	}
}

func functionsOf(t *testing.T, file string) []*ast.FuncDecl {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var functions []*ast.FuncDecl
	for _, declaration := range parsed.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok {
			functions = append(functions, function)
		}
	}
	return functions
}

// linkTarget reads the `//go:linkname <local> <target>` line above a function.
func linkTarget(function *ast.FuncDecl) string {
	if function.Doc == nil {
		return ""
	}
	for _, comment := range function.Doc.List {
		if words := strings.Fields(comment.Text); len(words) == 3 && words[0] == "//go:linkname" && words[1] == function.Name.Name {
			return words[2]
		}
	}
	return ""
}

// typesOf spells each parameter's type; insideChecker names the checker's own types as another package does.
func typesOf(fields *ast.FieldList, insideChecker bool) []string {
	var spelled []string
	if fields == nil {
		return nil
	}
	for _, field := range fields.List {
		if insideChecker {
			ast.Inspect(field.Type, func(node ast.Node) bool {
				if _, qualified := node.(*ast.SelectorExpr); qualified {
					return false
				}
				if identifier, ok := node.(*ast.Ident); ok && identifier.IsExported() {
					identifier.Name = "checker." + identifier.Name
				}
				return true
			})
		}
		for range max(1, len(field.Names)) {
			spelled = append(spelled, types.ExprString(field.Type))
		}
	}
	return spelled
}
