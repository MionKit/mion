package typeid

import (
	_ "unsafe" // go:linkname

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/jsnum"
)

// Checker methods the tsgolint shim does not export, linked the way it links its own.
// Never spell a type by hand: only the checker's own gets the id, override and node of the same type written out.

//go:linkname checkerFilterType github.com/microsoft/typescript-go/internal/checker.(*Checker).filterType
func checkerFilterType(typeChecker *checker.Checker, tsType *checker.Type, keep func(*checker.Type) bool) *checker.Type

//go:linkname checkerIntersectionProperties github.com/microsoft/typescript-go/internal/checker.(*Checker).getPropertiesOfUnionOrIntersectionType
func checkerIntersectionProperties(typeChecker *checker.Checker, tsType *checker.Type) []*ast.Symbol

//go:linkname checkerModifiersType github.com/microsoft/typescript-go/internal/checker.(*Checker).getModifiersTypeFromMappedType
func checkerModifiersType(typeChecker *checker.Checker, mapped *checker.Type) *checker.Type

//go:linkname checkerHomomorphicVariable github.com/microsoft/typescript-go/internal/checker.(*Checker).getHomomorphicTypeVariable
func checkerHomomorphicVariable(typeChecker *checker.Checker, mapped *checker.Type) *checker.Type

//go:linkname checkerTemplateLiteralType github.com/microsoft/typescript-go/internal/checker.(*Checker).getTemplateLiteralType
func checkerTemplateLiteralType(typeChecker *checker.Checker, texts []string, types []*checker.Type) *checker.Type

//go:linkname checkerIntersectionType github.com/microsoft/typescript-go/internal/checker.(*Checker).getIntersectionType
func checkerIntersectionType(typeChecker *checker.Checker, types []*checker.Type) *checker.Type

//go:linkname checkerStringMappingType github.com/microsoft/typescript-go/internal/checker.(*Checker).getStringMappingType
func checkerStringMappingType(typeChecker *checker.Checker, symbol *ast.Symbol, tsType *checker.Type) *checker.Type

//go:linkname checkerNumberLiteralType github.com/microsoft/typescript-go/internal/checker.(*Checker).getNumberLiteralType
func checkerNumberLiteralType(typeChecker *checker.Checker, value jsnum.Number) *checker.Type

//go:linkname checkerIsStrictSubtype github.com/microsoft/typescript-go/internal/checker.(*Checker).isTypeStrictSubtypeOf
func checkerIsStrictSubtype(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) bool

// ValueFits reports that every value of a type is one of other, as TypeScript counts a strict subtype.
// Where that says no both ways it is plain assignability, which also lets `{a}` beside `Record<string, …>` through.
func ValueFits(typeChecker *checker.Checker, value, other *checker.Type) bool {
	return checkerIsStrictSubtype(typeChecker, value, other) ||
		!checkerIsStrictSubtype(typeChecker, other, value) && typeChecker.IsTypeAssignableTo(value, other)
}
