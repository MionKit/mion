package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// literalDepth is how deep a brand's value may nest literals; `0` takes bare literals only, no `Record<string, never>`.
const literalDepth = 4

// RefusedJoin refuses an object joined with a primitive, nil when every object is a brand. Both collapse passes ask it.
func RefusedJoin(typeChecker *checker.Checker, members []*checker.Type) *reflection.FormatAnnotation {
	var objects, primitives []string
	for _, member := range members {
		flags := member.Flags()
		switch {
		case IsLiteralFlags(flags), isPrimitiveBaseFlags(flags), flags&(checker.TypeFlagsTemplateLiteral|checker.TypeFlagsStringMapping|checker.TypeFlagsUniqueESSymbol|checker.TypeFlagsVoid) != 0:
			// TypeScript splits a boolean or an enum into its values, which the user never wrote.
			if flags&(checker.TypeFlagsBooleanLiteral|checker.TypeFlagsEnumLike) != 0 {
				member = typeChecker.GetBaseTypeOfLiteralType(member)
			}
			primitives = append(primitives, typeChecker.TypeToString(member))
		case flags&(checker.TypeFlagsObject|checker.TypeFlagsNonPrimitive) != 0 && !isBrand(typeChecker, member):
			objects = append(objects, typeChecker.TypeToString(member))
		}
	}
	if len(objects) == 0 || len(primitives) == 0 {
		return nil
	}
	return reflection.RefusedJoin(objects, primitives)
}

// isBrand: every member is named `__…`, keyed by a symbol (as a mion format is), or holds only literal values.
func isBrand(typeChecker *checker.Checker, member *checker.Type) bool {
	return member.Flags()&checker.TypeFlagsObject != 0 && hasOnly(typeChecker, member, func(property *ast.Symbol) bool {
		return strings.HasPrefix(property.Name, "__") || strings.HasPrefix(property.Name, lateBoundNamePrefix) ||
			isLiteralOnly(typeChecker, typeChecker.GetTypeOfSymbol(property), literalDepth)
	})
}

// hasOnly accepts `Record<string, never>`, an editor hint for an object without members.
func hasOnly(typeChecker *checker.Checker, object *checker.Type, allows func(*ast.Symbol) bool) bool {
	return len(typeChecker.GetSignaturesOfType(object, checker.SignatureKindCall)) == 0 &&
		len(typeChecker.GetSignaturesOfType(object, checker.SignatureKindConstruct)) == 0 &&
		!slices.ContainsFunc(typeChecker.GetIndexInfosOfType(object), func(info *checker.IndexInfo) bool {
			return literalDepth == 0 || info.ValueType().Flags()&checker.TypeFlagsNever == 0
		}) &&
		!slices.ContainsFunc(typeChecker.GetPropertiesOfType(object), func(property *ast.Symbol) bool { return !allows(property) })
}

func isLiteralOnly(typeChecker *checker.Checker, value *checker.Type, depth int) bool {
	flags := value.Flags()
	allLiteral := func(parts []*checker.Type) bool {
		return !slices.ContainsFunc(parts, func(part *checker.Type) bool { return !isLiteralOnly(typeChecker, part, depth-1) })
	}
	switch {
	case flags&checker.TypeFlagsBoolean != 0:
		return false
	case flags&(checker.TypeFlagsLiteral|checker.TypeFlagsEnum|checker.TypeFlagsUniqueESSymbol|checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
		return true
	case flags&checker.TypeFlagsUnion != 0:
		booleans := 0
		return !slices.ContainsFunc(value.AsUnionOrIntersectionType().Types(), func(part *checker.Type) bool {
			if part.Flags()&checker.TypeFlagsBooleanLiteral != 0 {
				booleans++
			}
			// `boolean` beside another part is listed as `true` and `false`.
			return booleans == 2 || !isLiteralOnly(typeChecker, part, depth)
		})
	case depth == 0:
		return false
	case checker.IsTupleType(value):
		return allLiteral(typeChecker.GetTypeArguments(value))
	case flags&checker.TypeFlagsObject != 0:
		return hasOnly(typeChecker, value, func(property *ast.Symbol) bool {
			return isLiteralOnly(typeChecker, typeChecker.GetTypeOfSymbol(property), depth-1)
		})
	}
	return false
}
