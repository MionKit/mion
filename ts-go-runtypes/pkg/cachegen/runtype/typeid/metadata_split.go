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
	return IsLiteralFlags(flags) || isPrimitiveBaseFlags(flags) || IsBuiltinClassMember(typeChecker, member) ||
		checker.Checker_isArrayOrTupleType(typeChecker, member) || isDroppedBuiltin(typeChecker, member)
}

// isSentinelMember reports an object of run-types sentinels only; a mapped `Readonly<Row>` mixing in data stays kept.
func isSentinelMember(typeChecker *checker.Checker, member *checker.Type) bool {
	if member.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	return CarriesSentinel(typeChecker, member) && !HasDataProperties(typeChecker, member)
}

// HasDataProperties counts index signatures too: `Readonly<Row>` of a branded Row lifts its brand, keeps data.
func HasDataProperties(typeChecker *checker.Checker, member *checker.Type) bool {
	return len(typeChecker.GetIndexInfosOfType(member)) > 0 ||
		slices.ContainsFunc(typeChecker.GetPropertiesOfType(member), func(property *ast.Symbol) bool { return !IsSentinelPropName(property.Name) })
}

func CarriesSentinel(typeChecker *checker.Checker, member *checker.Type) bool {
	return slices.ContainsFunc(typeChecker.GetPropertiesOfType(member), func(property *ast.Symbol) bool { return IsSentinelPropName(property.Name) })
}
