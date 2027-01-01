package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// NativeClassName names the global Map, Set, Date or RegExp behind tsType, "" for any other type: the lib's `ReadonlyMap`
// / `ReadonlySet` are a readonly "Map" / "Set". Any `.d.ts` may declare the global, as a polyfill does on an older `lib`.
func NativeClassName(typeChecker *checker.Checker, tsType *checker.Type) (name string, readonly bool) {
	symbol := tsType.Symbol()
	if symbol == nil {
		return "", false
	}
	switch symbol.Name {
	case "Map", "Set", "Date", "RegExp":
		name = symbol.Name
	case "ReadonlyMap":
		name, readonly = "Map", true
	case "ReadonlySet":
		name, readonly = "Set", true
	default:
		return "", false
	}
	if typeChecker.GetGlobalSymbol(symbol.Name, ast.SymbolFlagsType, nil) != symbol || !slices.ContainsFunc(symbol.Declarations, inDeclarationFile) {
		return "", false
	}
	return name, readonly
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
