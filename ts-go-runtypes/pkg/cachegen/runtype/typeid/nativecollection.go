package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// NativeClassName is the symbol's name, except the lib's `ReadonlyMap` / `ReadonlySet`: they are "Map" / "Set" plus readonly.
// An author's own interface of that name keeps it, so it stays a plain object.
func NativeClassName(typeChecker *checker.Checker, tsType *checker.Type) (name string, readonly bool) {
	symbol := tsType.Symbol()
	if symbol == nil {
		return "", false
	}
	name, readonly = strings.CutPrefix(symbol.Name, "Readonly")
	if readonly && (name == "Map" || name == "Set") && slices.ContainsFunc(symbol.Declarations, inBundledLib) &&
		declaredBy(typeChecker, tsType, symbol, inDeclarationFile) {
		return name, true
	}
	return symbol.Name, false
}

func inBundledLib(declaration *ast.Node) bool {
	return isPlatformDeclaration(declaration, nil)
}

// KeepClassMember picks the class of an intersection from the one kept so far (nil at first) and the next, nil when ambiguous.
// `Map & ReadonlyMap` is one runtime class, so the writable one stays.
func KeepClassMember(typeChecker *checker.Checker, kept, member *checker.Type) *checker.Type {
	if kept == nil {
		return member
	}
	keptName, keptReadonly := NativeClassName(typeChecker, kept)
	name, readonly := NativeClassName(typeChecker, member)
	switch {
	case keptName != name || keptReadonly == readonly:
		return nil
	case readonly:
		return kept
	}
	return member
}
