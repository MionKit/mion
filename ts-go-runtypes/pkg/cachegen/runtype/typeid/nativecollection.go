package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// NativeClassName names the global Map, Set, Date or RegExp behind tsType, "" for any other type.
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
	if !IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType) {
		return "", false
	}
	return name, readonly
}

// IsGlobalBuiltIn: symbol is the global of its name and a `.d.ts` declares it, as a polyfill does on an older `lib`.
// Every built-in known by name is asked through here. Compare the name first: the lookup is the slow part.
func IsGlobalBuiltIn(typeChecker *checker.Checker, symbol *ast.Symbol, meaning ast.SymbolFlags) bool {
	return typeChecker.GetGlobalSymbol(symbol.Name, meaning, nil) == symbol && slices.ContainsFunc(symbol.Declarations, inDeclarationFile)
}

// IsNativePromise reports the global Promise or PromiseLike. Only a type reference has the type argument callers read.
func IsNativePromise(typeChecker *checker.Checker, tsType *checker.Type) bool {
	symbol := tsType.Symbol()
	return symbol != nil && reflection.IsPromiseSymbol(symbol.Name) && tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 && IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType)
}

// isBinaryRoot reports the global ArrayBuffer or SharedArrayBuffer.
func isBinaryRoot(typeChecker *checker.Checker, tsType *checker.Type) bool {
	symbol := tsType.Symbol()
	return symbol != nil && reflection.IsBinaryRootSymbol(symbol.Name) && IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType)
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
