package typeid

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// readonlyCollectionPrefix turns the lib's `Map` / `Set` name into its read-only twin.
const readonlyCollectionPrefix = "Readonly"

// NativeCollectionOf names the runtime class, "Map" or "Set", a type is read as; readonly marks `ReadonlyMap` / `ReadonlySet`.
// The read-only names count only as the bundled lib declares them: an author's own interface stays a plain object.
func NativeCollectionOf(typeChecker *checker.Checker, tsType *checker.Type) (class string, readonly bool) {
	symbol := tsType.Symbol()
	if symbol == nil {
		return "", false
	}
	class, readonly = strings.CutPrefix(symbol.Name, readonlyCollectionPrefix)
	if class != "Map" && class != "Set" {
		return "", false
	}
	if readonly && !declaredBy(typeChecker, tsType, symbol, isBundledLibDeclaration) {
		return "", false
	}
	return class, readonly
}

func isBundledLibDeclaration(declaration *ast.Node) bool {
	sourceFile := ast.GetSourceFileOfNode(declaration)
	return sourceFile != nil && IsBundledLibFile(sourceFile.FileName())
}
