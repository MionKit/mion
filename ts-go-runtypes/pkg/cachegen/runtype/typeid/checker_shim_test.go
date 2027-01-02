package typeid

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

// A renamed method fails the link, but one whose signature changed still builds and reads its arguments wrong.
// On a failure, fix the declaration in checker_shim.go, then this list.
func TestCheckerShimMatchesChecker(t *testing.T) {
	linked := map[string]string{
		"filterType":                     "func(t *Type, f func(*Type) bool) *Type",
		"getIntersectionType":            "func(types []*Type) *Type",
		"getModifiersTypeFromMappedType": "func(t *Type) *Type",
		"getHomomorphicTypeVariable":     "func(t *Type) *Type",
		"getTemplateLiteralType":         "func(texts []string, types []*Type) *Type",
		"getStringMappingType":           "func(symbol *ast.Symbol, t *Type) *Type",
		"isTypeStrictSubtypeOf":          "func(source *Type, target *Type) bool",
		"getUnionType":                   "func(types []*Type) *Type",
		"getLiteralTypeFromProperty":     "func(prop *ast.Symbol, include TypeFlags, includeNonPublic bool) *Type",
		"getTypeAliasInstantiation":      "func(symbol *ast.Symbol, typeArguments []*Type, alias *TypeAlias) *Type",
		"instantiateType":                "func(t *Type, m *TypeMapper) *Type",
		"newTypeMapper":                  "func(sources []*Type, targets []*Type) *TypeMapper",
	}
	const folder = "../../../../third_party/tsgolint/typescript-go/internal/checker/"
	var declarations []ast.Decl
	for _, name := range []string{"checker.go", "relater.go", "mapper.go"} {
		parsed, err := parser.ParseFile(token.NewFileSet(), folder+name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		declarations = append(declarations, parsed.Decls...)
	}
	for _, declaration := range declarations {
		method, ok := declaration.(*ast.FuncDecl)
		if !ok || linked[method.Name.Name] == "" {
			continue
		}
		if got := types.ExprString(method.Type); got != linked[method.Name.Name] {
			t.Errorf("%s is now %s, was %s", method.Name.Name, got, linked[method.Name.Name])
		}
		delete(linked, method.Name.Name)
	}
	for name := range linked {
		t.Errorf("the checker has no function %s", name)
	}
}
