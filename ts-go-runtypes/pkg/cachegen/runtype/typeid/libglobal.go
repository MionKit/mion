// Platform classes are non-data by declaration origin, never name; ordinary imports do not make a class platform.
// program.EnvironmentFile covers bundled libs, configured types and type references, including ambient module classes.
// types: ["*"] loads all @types; absent types loads only libs and references.
// Keep this dir's AGENTS.md and validation docs aligned; see platform_declared_test.go and program/environment_test.go.
package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
)

// platformDeclaredGlobalOf finds a lib or environment class; run it AFTER the supported natives.
func platformDeclaredGlobalOf(environment Environment, tsType *checker.Type) (string, bool) {
	if tsType == nil {
		return "", false
	}
	symbol := symbolForLibLookup(tsType)
	if symbol == nil || symbol.Name == "" {
		return "", false
	}
	// Interfaces and classes only: an alias or mapped type is the consumer's shape, even one built from a lib alias.
	if symbol.Flags&(ast.SymbolFlagsInterface|ast.SymbolFlagsClass) == 0 {
		return "", false
	}
	// One platform declaration is enough: a member the project adds to `Error` does not make it data.
	isPlatform := func(declaration *ast.Node) bool { return isPlatformDeclaration(declaration, environment) }
	if !slices.ContainsFunc(symbol.Declarations, isPlatform) || isFilledByProject(symbol, isPlatform) {
		return "", false
	}
	return symbol.Name, true
}

// isFilledByProject: an interface no runtime value has the name of, left open for the project to add members to, as
// `NodeJS.ProcessEnv` is. With such members it is the project's own type.
func isFilledByProject(symbol *ast.Symbol, isPlatform func(*ast.Node) bool) bool {
	return symbol.Flags&ast.SymbolFlagsValue == 0 && slices.ContainsFunc(symbol.Declarations, func(declaration *ast.Node) bool {
		return !isPlatform(declaration) && ast.IsInterfaceDeclaration(declaration) &&
			(declaration.AsInterfaceDeclaration().HeritageClauses != nil || slices.ContainsFunc(declaration.Members(), func(member *ast.Node) bool {
				// The member's own symbol knows its file only; the merged one has every declaration.
				merged := symbol.Members[member.Symbol().Name]
				return merged == nil || !slices.ContainsFunc(merged.Declarations, isPlatform)
			}))
	})
}

// isPlatformDeclaration: lib or environment globals only; a module export of a loaded package stays data.
func isPlatformDeclaration(declaration *ast.Node, environment Environment) bool {
	if declaration == nil {
		return false
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	if sourceFile == nil {
		return false
	}
	fileName := sourceFile.FileName()
	if IsBundledLibFile(fileName) {
		return true
	}
	if environment == nil || !sourceFile.IsDeclarationFile || !environment(sourceFile) {
		return false
	}
	return !ast.IsExternalModule(sourceFile) || InsideGlobalAugmentation(declaration)
}

// IsBundledLibFile is true only for the bundled tsgo lib, not a package file merely named like a default lib.
func IsBundledLibFile(fileName string) bool {
	return strings.HasPrefix(tspath.NormalizePath(fileName), bundledLibPrefix)
}

// DeclaredInLib: the compiler loads the file as its lib, a replacement (`libReplacement`) included.
// The declaration's own symbol holds only that file's declarations, so the answer is per file.
// Hover is only in its name: it is tsgo's one public lib-file check for a symbol.
func DeclaredInLib(typeChecker *checker.Checker, declaration *ast.Node) bool {
	return typeChecker.IsLibSymbolForHoverVerbosity(declaration.Symbol())
}

// InsideGlobalAugmentation: declared in a `declare global` block.
func InsideGlobalAugmentation(declaration *ast.Node) bool {
	for node := declaration.Parent; node != nil; node = node.Parent {
		if ast.IsGlobalScopeAugmentation(node) {
			return true
		}
	}
	return false
}

// symbolForLibLookup resolves the declaration symbol behind a possibly
// instantiated type: a generic reference (`ArrayIterator<number>`) carries the
// instantiation, and only its target names the declaration.
func symbolForLibLookup(tsType *checker.Type) *ast.Symbol {
	if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		if target := tsType.Target(); target != nil && target.Symbol() != nil {
			return target.Symbol()
		}
	}
	return tsType.Symbol()
}

// NotDataBuiltinOf is the one "not data, take it whole" test: binary view, raw-buffer subclass or platform class.
// Run it AFTER the supported natives (`Date`, `URL`, `Map`, `Set`, arrays...), which are lib-declared too.
// The name becomes `globalThis.<name>`, which nothing reads for not-data, so it may be undefined (`EventEmitter`).
func NotDataBuiltinOf(typeChecker *checker.Checker, environment Environment, tsType *checker.Type) (string, bool) {
	if IsBinaryViewShape(typeChecker, tsType) {
		return binaryViewClassRef(typeChecker, tsType), true
	}
	if name, ok := BinaryRootBaseOf(typeChecker, tsType); ok {
		return name, true
	}
	return platformDeclaredGlobalOf(environment, tsType)
}

// IsBinaryBuiltin reports a binary type NotDataBuiltinOf takes whole: a view, a raw buffer or a raw-buffer subclass.
func IsBinaryBuiltin(typeChecker *checker.Checker, tsType *checker.Type) bool {
	if isBinaryRoot(typeChecker, tsType) {
		return true
	}
	_, root := BinaryRootBaseOf(typeChecker, tsType)
	return root || IsBinaryViewShape(typeChecker, tsType)
}

// IsBinaryViewShape is the lib's `ArrayBufferView` test: every typed array, `DataView`, Node's `Buffer`, any subclass.
// By shape: nothing in the lib extends `ArrayBufferView`, and `DataOnlyStripped` tests assignability to it too.
func IsBinaryViewShape(typeChecker *checker.Checker, tsType *checker.Type) bool {
	if typeChecker == nil || tsType == nil || tsType.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	isMember := func(name string, want *checker.Type) bool {
		member := checker.Checker_getPropertyOfType(typeChecker, tsType, name)
		return member != nil && member.Flags&ast.SymbolFlagsOptional == 0 && !isNonPublic(member) &&
			typeChecker.IsTypeAssignableTo(typeChecker.GetTypeOfSymbol(member), want)
	}
	if number := typeChecker.GetNumberType(); !isMember("byteLength", number) || !isMember("byteOffset", number) {
		return false
	}
	buffer := typeChecker.GetGlobalSymbol("ArrayBufferLike", ast.SymbolFlagsType, nil)
	return buffer != nil && isMember("buffer", typeChecker.GetDeclaredTypeOfSymbol(buffer))
}

// isNonPublic: a private or protected member never satisfies `ArrayBufferView`.
func isNonPublic(member *ast.Symbol) bool {
	return member.ValueDeclaration != nil &&
		ast.GetCombinedModifierFlags(member.ValueDeclaration)&(ast.ModifierFlagsPrivate|ast.ModifierFlagsProtected) != 0
}

// binaryViewClassRef is the view's `globalThis.<name>`; `Uint8Array` stands in for a non-lib one.
func binaryViewClassRef(typeChecker *checker.Checker, tsType *checker.Type) string {
	// Lib only: a name a runtime types package declares (`Buffer`) is no global in every runtime.
	if name, ok := platformDeclaredGlobalOf(nil, tsType); ok {
		return name
	}
	return "Uint8Array"
}
