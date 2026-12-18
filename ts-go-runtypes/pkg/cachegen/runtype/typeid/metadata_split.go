package typeid

import (
	"github.com/microsoft/typescript-go/shim/checker"
)

// SplitMetadata splits one intersection's members into the members a plain type keeps and the metadata both
// collapse passes lift off it. Next to a primitive, literal, built-in class or array base every object member
// is metadata; with no such base only the sentinel members are. ok=false when nothing is metadata, or when a
// member is a type parameter (a generic definition, whose base is not known yet).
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

// isSentinelMember reports an object whose every property is a brand or check sentinel the collapse lifts.
func isSentinelMember(typeChecker *checker.Checker, member *checker.Type) bool {
	if member.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	properties := typeChecker.GetPropertiesOfType(member)
	if len(properties) == 0 {
		return false
	}
	for _, property := range properties {
		if !IsFormatSentinelPropName(property.Name) && !IsContainsSentinelPropName(property.Name) && !IsLabelsSentinelPropName(property.Name) {
			return false
		}
	}
	return true
}
