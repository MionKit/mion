package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var patchableGlobals = []string{"Date", "Map", "ReadonlyMap", "Set", "ReadonlySet", "Array", "ReadonlyArray", NativeUrlName}

// PatchedBuiltins lists, by reflection.BuiltinName, the data members isOwnFile files add to the built-ins mion reads.
func PatchedBuiltins(typeChecker *checker.Checker, isOwnFile func(*ast.SourceFile) bool) map[string][]string {
	patched := map[string][]string{}
	isOthers := func(declaration *ast.Node) bool { return !isOwnFile(ast.GetSourceFileOfNode(declaration)) }
	add := func(name string, symbol *ast.Symbol) {
		// The project can declare the whole built-in itself, as a stand-in for a missing lib.
		if symbol == nil || !slices.ContainsFunc(symbol.Declarations, isOthers) {
			return
		}
		for _, property := range typeChecker.GetPropertiesOfType(typeChecker.GetDeclaredTypeOfSymbol(symbol)) {
			if !slices.ContainsFunc(property.Declarations, isOthers) && !isBrandMember(typeChecker, property) && !isMethod(typeChecker, property) {
				patched[name] = append(patched[name], property.Name)
			}
		}
	}
	for _, name := range patchableGlobals {
		add(name, typeChecker.GetGlobalSymbol(name, ast.SymbolFlagsInterface|ast.SymbolFlagsClass, nil))
	}
	if namespace := typeChecker.GetGlobalSymbol(reflection.TemporalNamespace, ast.SymbolFlagsNamespace, nil); namespace != nil {
		for _, exported := range typeChecker.GetExportsOfModule(namespace) {
			if info, ok := reflection.TemporalInfoByName(exported.Name); ok {
				add(info.Builtin, exported)
			}
		}
	}
	return patched
}

func isMethod(typeChecker *checker.Checker, property *ast.Symbol) bool {
	value := typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(property))
	return property.Flags&ast.SymbolFlagsMethod != 0 || len(typeChecker.GetSignaturesOfType(value, checker.SignatureKindCall)) > 0
}
