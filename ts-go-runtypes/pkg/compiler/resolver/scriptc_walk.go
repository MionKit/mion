package resolver

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// findScriptcAnyOrUnknown returns the first `any` or `unknown` reachable under typeArgument (root included).
func (state scanState) findScriptcAnyOrUnknown(typeArgument *checker.Type) (kind, location string, found bool) {
	if typeArgument == nil || state.scanChecker == nil {
		return "", "", false
	}
	if rootKind, ok := anyOrUnknownKind(typeArgument); ok {
		return rootKind, "root", true
	}
	visited := map[*checker.Type]bool{typeArgument: true}
	state.walkTypeMembers(typeArgument, visited, 0, func(memberType *checker.Type, memberSymbol *ast.Symbol) {
		if found {
			return
		}
		if memberKind, ok := anyOrUnknownKind(memberType); ok {
			kind = memberKind
			location = "nested type"
			if memberSymbol != nil && memberSymbol.Name != "" {
				location = memberSymbol.Name
			}
			found = true
		}
	})
	return kind, location, found
}

func anyOrUnknownKind(tsType *checker.Type) (string, bool) {
	if tsType == nil {
		return "", false
	}
	flags := checker.Type_flags(tsType)
	if flags&checker.TypeFlagsAny != 0 {
		return "any", true
	}
	if flags&checker.TypeFlagsUnknown != 0 {
		return "unknown", true
	}
	return "", false
}

// scriptcAnyOrUnknownDiag fires only under target `scriptc`, refusing `any` and `unknown` in user data types.
func (state scanState) scriptcAnyOrUnknownDiag(file string, sourceFile *ast.SourceFile, call *ast.Node, typeArgument *checker.Type) (diagnostics.Diagnostic, bool) {
	if !state.sess.opts.Target.IsScriptc() || sourceFile == nil {
		return diagnostics.Diagnostic{}, false
	}
	kind, location, found := state.findScriptcAnyOrUnknown(typeArgument)
	if !found {
		return diagnostics.Diagnostic{}, false
	}
	return diagnostics.New(diagnostics.CodeMarkerScriptcAnyOrUnknown, textpos.NodeSite(file, sourceFile, call), kind, location), true
}

// isMutateOperation reports whether an operation + strategy pair uses the in-place `mutate` strategy.
func isMutateOperation(op operations.Operation, strategy string) bool {
	if op.Axis == operations.AxisJsonStrategy {
		return strategy == "mutate"
	}
	switch op.Name {
	case "prepareForJsonMutate", "restoreFromJsonMutate",
		"parseMutate", "parseMutateStrict", "parseMutateUnionKeys",
		"jsonParseMutate", "jsonParseMutateStrict", "jsonParseMutateUnionKeys":
		return true
	}
	return false
}
