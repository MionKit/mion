package resolver

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// findTupleRestNotLast returns the first tuple under typeArgument, the root included, whose rest is not its last element.
func (state scanState) findTupleRestNotLast(typeArgument *checker.Type) (*checker.Type, bool) {
	if typeArgument == nil || state.scanChecker == nil {
		return nil, false
	}
	if restNotLast(typeArgument) {
		return typeArgument, true
	}
	var found *checker.Type
	visited := map[*checker.Type]bool{typeArgument: true}
	state.walkTypeMembers(typeArgument, visited, 0, func(memberType *checker.Type, _ *ast.Symbol) {
		if found == nil && restNotLast(memberType) {
			found = memberType
		}
	})
	return found, found != nil
}

func restNotLast(tsType *checker.Type) bool {
	if !checker.IsTupleType(tsType) {
		return false
	}
	flags := tsType.TargetTupleType().ElementFlags()
	for i, elementFlags := range flags {
		if elementFlags&checker.ElementFlagsVariable != 0 && i != len(flags)-1 {
			return true
		}
	}
	return false
}

// tupleRestNotLastDiag reports marker-tuple-rest-not-last at the call when its type argument holds such a tuple;
// only the fixedTuples wire, which nests the rest in the last slot, cannot write one.
func (state scanState) tupleRestNotLastDiag(file string, sourceFile *ast.SourceFile, call *ast.Node, typeArgument *checker.Type) (diagnostics.Diagnostic, bool) {
	if !state.sess.opts.FixedTuples {
		return diagnostics.Diagnostic{}, false
	}
	tuple, found := state.findTupleRestNotLast(typeArgument)
	if !found || sourceFile == nil {
		return diagnostics.Diagnostic{}, false
	}
	return diagnostics.New(diagnostics.CodeMarkerTupleRestNotLast, textpos.NodeSite(file, sourceFile, call), state.scanChecker.TypeToString(tuple)), true
}
