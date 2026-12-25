package typeid

import (
	_ "unsafe" // go:linkname

	"github.com/microsoft/typescript-go/shim/checker"
)

// Checker methods the tsgolint shim does not export, linked the way it links its own. A type the walk needs is always the
// checker's, never one spelled by hand: so it gets the id, override and node of the same type written out.

//go:linkname checkerFilterType github.com/microsoft/typescript-go/internal/checker.(*Checker).filterType
func checkerFilterType(typeChecker *checker.Checker, tsType *checker.Type, keep func(*checker.Type) bool) *checker.Type

//go:linkname checkerIntersectionType github.com/microsoft/typescript-go/internal/checker.(*Checker).getIntersectionType
func checkerIntersectionType(typeChecker *checker.Checker, types []*checker.Type) *checker.Type
