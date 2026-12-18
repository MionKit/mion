package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// SplitMetadata splits an intersection into the members a plain type keeps and the metadata both collapse passes lift.
// ok=false on a type parameter: a generic definition's base is not known yet.
func SplitMetadata(typeChecker *checker.Checker, members []*checker.Type) (kept, metadata []*checker.Type, ok bool) {
	hasBase := false
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsInstantiable != 0 {
			return nil, nil, false
		}
		if isMetadataBase(typeChecker, member) {
			hasBase = true
		}
	}
	for _, member := range members {
		flags := member.Flags()
		switch {
		case flags&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0:
		case isMetadataBase(typeChecker, member):
			kept = append(kept, member)
		case isSentinelMember(typeChecker, member),
			hasBase && flags&(checker.TypeFlagsObject|checker.TypeFlagsNonPrimitive) != 0:
			metadata = append(metadata, member)
		default:
			kept = append(kept, member)
		}
	}
	return kept, metadata, len(metadata) > 0 && len(kept) > 0
}

// isMetadataBase reports a member every other object member of its intersection is metadata of.
func isMetadataBase(typeChecker *checker.Checker, member *checker.Type) bool {
	flags := member.Flags()
	return isLiteralFlags(flags) || isPrimitiveBaseFlags(flags) || IsBuiltinClassMember(member) ||
		checker.Checker_isArrayOrTupleType(typeChecker, member)
}

// isSentinelMember reports an object carrying a run-types sentinel and nothing else once the sentinels are removed.
// A mapped type over a branded object (`Readonly<Row>`) flattens data and sentinels into one object: it stays kept.
func isSentinelMember(typeChecker *checker.Checker, member *checker.Type) bool {
	if member.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	properties := typeChecker.GetPropertiesOfType(member)
	return carriesSentinel(properties) && !hasData(properties)
}

// HasDataProperties reports an object with a property that is no run-types sentinel. A mapped type over a branded
// object (`Readonly<Row>`) carries both: the collapse lifts its brand and keeps its data.
func HasDataProperties(typeChecker *checker.Checker, member *checker.Type) bool {
	return hasData(typeChecker.GetPropertiesOfType(member))
}

// carriesSentinel reports an object with any run-types sentinel key.
func carriesSentinel(properties []*ast.Symbol) bool {
	return slices.ContainsFunc(properties, func(property *ast.Symbol) bool { return IsSentinelPropName(property.Name) })
}

// hasData reports a property left once the run-types sentinels are removed.
func hasData(properties []*ast.Symbol) bool {
	return slices.ContainsFunc(properties, func(property *ast.Symbol) bool { return !IsSentinelPropName(property.Name) })
}
