package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// NativeClassName is the symbol's name, but the lib's `ReadonlyMap` / `ReadonlySet` are a readonly "Map" / "Set".
// An author's own type of that name, or a merge of theirs that adds members, keeps it: it is not a Map or Set.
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

// KeepClassMember picks one class from kept (nil at first) and member, nil when ambiguous.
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
