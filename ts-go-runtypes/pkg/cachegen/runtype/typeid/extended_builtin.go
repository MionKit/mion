package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// joinedWithBase reads `interface Day extends Date {…}` as the join with `&`, so one rule answers both spellings.
// A class, or any added member but a brand, gives `Date & Day`, which the build refuses.
func joinedWithBase(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	if tsType.Flags()&checker.TypeFlagsObject == 0 {
		return tsType
	}
	var bases []*checker.Type
	for _, base := range instantiatedBasesOf(typeChecker, tsType) {
		if base = joinedWithBase(typeChecker, base); holdsBuiltin(typeChecker, base, isMetadataBase) {
			bases = append(bases, base)
		}
	}
	// A built-in can extend another one, as Node's `Buffer` does.
	if len(bases) == 0 || isMetadataBase(typeChecker, tsType) {
		return tsType
	}
	inherited := checkerIntersectionType(typeChecker, bases)
	added := addedProperties(typeChecker, tsType, inherited)
	if isClass(tsType) || addsSignatures(typeChecker, tsType, inherited) ||
		slices.ContainsFunc(added, func(property *ast.Symbol) bool { return !isBrandMember(typeChecker, property) }) {
		return checkerIntersectionType(typeChecker, append(bases, tsType))
	}
	if len(added) == 0 {
		return inherited
	}
	return checkerIntersectionType(typeChecker, append(bases, pickOf(typeChecker, tsType, added)))
}

// holdsBuiltin asks isKind of tsType, or of each member of an intersection.
func holdsBuiltin(typeChecker *checker.Checker, tsType *checker.Type, isKind func(*checker.Checker, *checker.Type) bool) bool {
	if tsType.Flags()&checker.TypeFlagsIntersection != 0 {
		return slices.ContainsFunc(tsType.AsUnionOrIntersectionType().Types(), func(member *checker.Type) bool { return holdsBuiltin(typeChecker, member, isKind) })
	}
	return tsType.Flags()&checker.TypeFlagsObject != 0 && isKind(typeChecker, tsType)
}

// addedProperties leaves out a restated member: `length: 3` is added, `readonly size: number` is not.
func addedProperties(typeChecker *checker.Checker, tsType, inherited *checker.Type) []*ast.Symbol {
	return slices.DeleteFunc(slices.Clone(typeChecker.GetPropertiesOfType(tsType)), func(property *ast.Symbol) bool {
		base := typeChecker.GetPropertyOfType(inherited, property.Name)
		return base != nil && (slices.Equal(base.Declarations, property.Declarations) ||
			typeChecker.GetTypeOfSymbol(base) == typeChecker.GetTypeOfSymbol(property))
	})
}

func addsSignatures(typeChecker *checker.Checker, tsType, inherited *checker.Type) bool {
	return len(typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall)) > 0 ||
		len(typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindConstruct)) > 0 ||
		slices.ContainsFunc(typeChecker.GetIndexInfosOfType(tsType), func(info *checker.IndexInfo) bool {
			return !slices.ContainsFunc(typeChecker.GetIndexInfosOfType(inherited), func(base *checker.IndexInfo) bool {
				return info.KeyType() == base.KeyType() && info.ValueType() == base.ValueType()
			})
		})
}

// pickOf is `Pick<tsType, 'a' | 'b'>` as the checker makes it.
func pickOf(typeChecker *checker.Checker, tsType *checker.Type, properties []*ast.Symbol) *checker.Type {
	keys := make([]*checker.Type, len(properties))
	for index, property := range properties {
		keys[index] = checkerPropertyKeyType(typeChecker, property, checker.TypeFlagsStringOrNumberLiteralOrUnique, true)
	}
	pick := typeChecker.GetGlobalSymbol("Pick", ast.SymbolFlagsTypeAlias, nil)
	return checkerAliasInstantiation(typeChecker, pick, []*checker.Type{tsType, checkerUnionType(typeChecker, keys)}, nil)
}

// instantiatedBasesOf is BaseTypesOf with the type arguments filled in: `Array<string>` for `Page<string>`.
func instantiatedBasesOf(typeChecker *checker.Checker, tsType *checker.Type) []*checker.Type {
	bases := BaseTypesOf(typeChecker, tsType)
	if len(bases) == 0 || tsType.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return bases
	}
	parameters := tsType.Target().AsInterfaceType().TypeParameters()
	arguments := typeChecker.GetTypeArguments(tsType)
	if len(parameters) == 0 || len(arguments) < len(parameters) {
		return bases
	}
	mapper := checkerTypeMapper(parameters, arguments[:len(parameters)])
	out := make([]*checker.Type, len(bases))
	for index, base := range bases {
		out[index] = checkerInstantiateType(typeChecker, base, mapper)
	}
	return out
}
