package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// literalDepth is how deep a brand's value may nest literals; `0` takes bare literals only, no `Record<string, never>`.
const literalDepth = 4

// Refused refuses what refusedText and refusedCopy do. base is what the type is read as.
func Refused(typeChecker *checker.Checker, tsType *checker.Type) (refused *reflection.FormatAnnotation, base *checker.Type) {
	if refused, base := refusedText(typeChecker, tsType); refused != nil {
		return refused, base
	}
	return refusedCopy(typeChecker, tsType)
}

// RefusedJoin refuses what Refused does, and a non-brand object joined with a primitive or a built-in.
// Both collapse passes ask it. base is what the join is read as, or nil.
func RefusedJoin(typeChecker *checker.Checker, members []*checker.Type) (refused *reflection.FormatAnnotation, base *checker.Type) {
	for _, member := range members {
		if refused, base := Refused(typeChecker, member); refused != nil {
			return refused, base
		}
	}
	return refusedObjects(typeChecker, members)
}

// refusedObjects is RefusedJoin once no member is refused.
func refusedObjects(typeChecker *checker.Checker, members []*checker.Type) (refused *reflection.FormatAnnotation, base *checker.Type) {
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
	// One base in any written order.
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

const textTypeFlags = checker.TypeFlagsTemplateLiteral | checker.TypeFlagsStringMapping

// refusedText refuses a template or a case type holding a format with a rule, or an object that is no brand.
// base is the type without them, which mion can check.
func refusedText(typeChecker *checker.Checker, tsType *checker.Type) (refused *reflection.FormatAnnotation, base *checker.Type) {
	if tsType.Flags()&textTypeFlags == 0 {
		return nil, nil
	}
	held, base := heldInText(typeChecker, tsType)
	if held == nil {
		return nil, nil
	}
	if objects, _ := held.Join(); objects != nil {
		return held, Readable(typeChecker, nil, base)
	}
	text := strings.TrimSuffix(strings.TrimPrefix(typeChecker.TypeToString(base), "`"), "`")
	// TypeScript reads `${string}` alone as `string`.
	if base == typeChecker.GetStringType() {
		text = "${string}"
	}
	return reflection.RefusedFormat(held.Name, "`"+schemadoc.FormatTypeName(held)+"` is inside `"+text+
		"`, and mion cannot check a part of a text. Leave the format out, or give it a field of its own"), Readable(typeChecker, nil, base)
}

// heldInText returns the first refused join or format with a rule in a text or its parts, or nil.
func heldInText(typeChecker *checker.Checker, part *checker.Type) (held *reflection.FormatAnnotation, base *checker.Type) {
	switch flags := part.Flags(); {
	case flags&checker.TypeFlagsTemplateLiteral != 0:
		template := part.AsTemplateLiteralType()
		placeholders, _ := readEach(typeChecker, template.Types(), func(typeChecker *checker.Checker, placeholder *checker.Type) *checker.Type {
			inside, read := heldInText(typeChecker, placeholder)
			if held == nil {
				held = inside
			}
			return read
		})
		if held != nil {
			part = checkerTemplateLiteralType(typeChecker, template.Texts(), placeholders)
		}
	case flags&checker.TypeFlagsStringMapping != 0:
		if held, _ = heldInText(typeChecker, part.AsStringMappingType().Target()); held != nil {
			part = checkerStringMappingType(typeChecker, part.Symbol(), typeChecker.GetStringType())
		}
	case flags&checker.TypeFlagsIntersection != 0:
		members := part.AsUnionOrIntersectionType().Types()
		if held = heldByMembers(typeChecker, members); held != nil {
			if part = PrimaryMember(typeChecker, members); part == nil || part.Flags()&textTypeFlags != 0 {
				part = typeChecker.GetStringType()
			}
		}
	}
	return held, part
}

func heldByMembers(typeChecker *checker.Checker, members []*checker.Type) *reflection.FormatAnnotation {
	// Not RefusedJoin: its answer about a text no longer has the format's params.
	for _, member := range members {
		if held, _ := heldInText(typeChecker, member); held != nil {
			return held
		}
	}
	if refused, _ := refusedObjects(typeChecker, members); refused != nil {
		return refused
	}
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsObject == 0 {
			continue
		}
		if annotation := FormatAnnotationFromType(typeChecker, member); annotation != nil && hasRule(annotation) {
			return annotation
		}
	}
	return nil
}

// hasRule is false for a user's own format, whose params mion never reads, and for `TF.String` without params.
func hasRule(annotation *reflection.FormatAnnotation) bool {
	_, isOurs := schemadoc.FormatParamsByName[annotation.Name]
	return isOurs && (len(annotation.Params) > 0 || schemadoc.FormatFamilies[annotation.Name].Exact)
}

func typeTexts(typeChecker *checker.Checker, types []*checker.Type) []string {
	texts := make([]string, len(types))
	for index, tsType := range types {
		texts[index] = typeChecker.TypeToString(tsType)
	}
	return texts
}

// SplitBuiltins splits an intersection's objects into the built-ins its value is and what is joined to them.
// Several data built-ins are left only for a tuple merge or a refused join.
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

// isDataBuiltin reports a built-in, list or tuple that is data.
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
	return member.Flags()&checker.TypeFlagsObject != 0 && hasOnly(typeChecker, member, func(property *ast.Symbol) bool { return isBrandMember(typeChecker, property) })
}

func isBrandMember(typeChecker *checker.Checker, property *ast.Symbol) bool {
	return strings.HasPrefix(property.Name, "__") || strings.HasPrefix(property.Name, lateBoundNamePrefix) ||
		isLiteralOnly(typeChecker, typeChecker.GetTypeOfSymbol(property), literalDepth)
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
