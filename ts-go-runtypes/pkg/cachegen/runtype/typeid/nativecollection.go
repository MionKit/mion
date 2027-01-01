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

// IsGlobalBuiltIn accepts any `.d.ts`, not only the lib: a polyfill declares the global on an older `lib`.
// Every built-in known by name goes through here. Compare the name first: the lookup is slow.
func IsGlobalBuiltIn(typeChecker *checker.Checker, symbol *ast.Symbol, meaning ast.SymbolFlags) bool {
	return typeChecker.GetGlobalSymbol(symbol.Name, meaning, nil) == symbol && slices.ContainsFunc(symbol.Declarations, inDeclarationFile)
}

// IsNativePromise covers PromiseLike too, and only a type reference: callers read its type argument.
func IsNativePromise(typeChecker *checker.Checker, tsType *checker.Type) bool {
	symbol := tsType.Symbol()
	return symbol != nil && reflection.IsPromiseSymbol(symbol.Name) && tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 && IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType)
}

// isBinaryRoot reports the global ArrayBuffer or SharedArrayBuffer.
func isBinaryRoot(typeChecker *checker.Checker, tsType *checker.Type) bool {
	symbol := tsType.Symbol()
	return symbol != nil && reflection.IsBinaryRootSymbol(symbol.Name) && IsGlobalBuiltIn(typeChecker, symbol, ast.SymbolFlagsType)
}

// isReadonlyTwin reports a `ReadonlyMap`, `ReadonlySet` or readonly list whose every rule the writable other one meets.
func isReadonlyTwin(typeChecker *checker.Checker, member, other *checker.Type) bool {
	name, readonly := collectionName(typeChecker, member)
	otherName, otherReadonly := collectionName(typeChecker, other)
	return name != "" && name == otherName && readonly && !otherReadonly && typeChecker.IsTypeAssignableTo(other, member)
}

// collectionName is NativeClassName that also names a list.
func collectionName(typeChecker *checker.Checker, tsType *checker.Type) (name string, readonly bool) {
	if checker.Checker_isArrayType(typeChecker, tsType) {
		return "Array", IsReadonlyCollection(typeChecker, tsType)
	}
	return NativeClassName(typeChecker, tsType)
}
