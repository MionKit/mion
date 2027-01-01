package typeid

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// NativeUrlName is the runtime global the native URL class is reached through (`globalThis.URL`).
const NativeUrlName = "URL"

// IsNativeUrl reports whether tsType is the platform `URL`: the global one, or the class of `node:url`.
// A `.ts` merge that adds a member makes it the author's, as in declaredByPlatform.
func IsNativeUrl(typeChecker *checker.Checker, tsType *checker.Type) bool {
	if tsType == nil {
		return false
	}
	symbol := symbolForLibLookup(tsType)
	if symbol == nil || symbol.Name != NativeUrlName || len(symbol.Declarations) == 0 {
		return false
	}
	if symbol.Flags&(ast.SymbolFlagsInterface|ast.SymbolFlagsClass) == 0 {
		return false
	}
	if !IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType) && !inNodeUrlModule(symbol) {
		return false
	}
	return declaredBy(nil, tsType, symbol, inDeclarationFile)
}

// inNodeUrlModule: declared in an ambient `declare module "node:url"` (or "url"), which only Node's types write.
func inNodeUrlModule(symbol *ast.Symbol) bool {
	return symbol.Parent != nil && (symbol.Parent.Name == `"node:url"` || symbol.Parent.Name == `"url"`)
}

func inDeclarationFile(declaration *ast.Node) bool {
	sourceFile := ast.GetSourceFileOfNode(declaration)
	return sourceFile != nil && sourceFile.IsDeclarationFile
}
