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

// RefusedJoin refuses an object joined with a primitive or a built-in, nil when every object is a brand.
// base is what the join is read as, nil without one. Both collapse passes ask it.
func RefusedJoin(typeChecker *checker.Checker, members []*checker.Type) (refused *reflection.FormatAnnotation, base *checker.Type) {
	var objects, primitives []*checker.Type
	for _, member := range members {
		flags := member.Flags()
		switch {
		case IsLiteralFlags(flags), isPrimitiveBaseFlags(flags), flags&(checker.TypeFlagsTemplateLiteral|checker.TypeFlagsStringMapping|checker.TypeFlagsUniqueESSymbol|checker.TypeFlagsVoid) != 0:
			// TypeScript splits a boolean or an enum into its values, which the user never wrote.
			if flags&(checker.TypeFlagsBooleanLiteral|checker.TypeFlagsEnumLike) != 0 {
				member = typeChecker.GetBaseTypeOfLiteralType(member)
			}
			primitives = append(primitives, member)
		case flags&(checker.TypeFlagsObject|checker.TypeFlagsNonPrimitive) != 0:
			objects = append(objects, member)
		}
	}
	marksOnly := func(object *checker.Type) bool { return isBrand(typeChecker, object) }
	if len(primitives) > 0 {
		joined := typeTexts(typeChecker, slices.DeleteFunc(objects, marksOnly))
		if len(joined) == 0 {
			return nil, nil
		}
		return reflection.RefusedJoin(reflection.JoinedWithPrimitive, joined, typeTexts(typeChecker, primitives)), PrimaryMember(typeChecker, members)
	}
	builtins, others, _ := SplitBuiltins(typeChecker, objects)
	if len(builtins) == 0 || !isDataBuiltin(typeChecker, builtins[0]) {
		return nil, nil
	}
	joined := typeTexts(typeChecker, slices.DeleteFunc(others, marksOnly))
	// One base whatever order they were written in.
	slices.SortFunc(builtins, func(left, right *checker.Type) int {
		return strings.Compare(typeChecker.TypeToString(left), typeChecker.TypeToString(right))
	})
	if len(builtins) > 1 && !AllTupleOrArrayTypes(typeChecker, builtins) {
		joined = append(joined, typeTexts(typeChecker, builtins[1:])...)
	}
	if len(joined) == 0 {
		return nil, nil
	}
	return reflection.RefusedJoin(reflection.JoinedWithBuiltin, joined, typeTexts(typeChecker, builtins[:1])), builtins[0]
}

func typeTexts(typeChecker *checker.Checker, types []*checker.Type) []string {
	texts := make([]string, len(types))
	for index, tsType := range types {
		texts[index] = typeChecker.TypeToString(tsType)
	}
	return texts
}

// SplitBuiltins splits an intersection's objects into the built-ins its value is and what is joined to them.
// Without a built-in every object is its value. Several are left only for a tuple merge or a refused join.
func SplitBuiltins(typeChecker *checker.Checker, objects []*checker.Type) (values, joined []*checker.Type, isBuiltin bool) {
	for _, isKind := range []func(*checker.Checker, *checker.Type) bool{isDataBuiltin, isDroppedBuiltin} {
		for _, object := range objects {
			switch {
			case isKind(typeChecker, object):
				values = append(values, object)
			// The bare `object` keyword adds nothing to a built-in.
			case object.Flags()&checker.TypeFlagsObject != 0:
				joined = append(joined, object)
			}
		}
		if len(values) > 0 {
			all := slices.Clone(values)
			values = slices.DeleteFunc(values, func(value *checker.Type) bool {
				return slices.ContainsFunc(all, func(other *checker.Type) bool { return isReadonlyTwin(typeChecker, value, other) })
			})
			return values, joined, true
		}
		joined = nil
	}
	return objects, nil, false
}

// isDataBuiltin reports a built-in that is data, a list and a tuple included.
func isDataBuiltin(typeChecker *checker.Checker, object *checker.Type) bool {
	return isMetadataBase(typeChecker, object) && !isDroppedBuiltin(typeChecker, object)
}

// isDroppedBuiltin reports a built-in that is no data, so whatever is joined with it is lost anyway.
func isDroppedBuiltin(typeChecker *checker.Checker, object *checker.Type) bool {
	name, _ := NativeClassName(typeChecker, object)
	return name == "RegExp" || IsNativePromise(typeChecker, object) || IsBinaryBuiltin(typeChecker, object)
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
