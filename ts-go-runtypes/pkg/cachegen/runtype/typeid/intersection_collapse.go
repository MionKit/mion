package typeid

import (
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// collapsedIntersectionID must classify as pkg/cachegen/runtype/intersection_collapse.go does, or id and node disagree.
// Brand ids are sorted: their order does not matter, their content does.
func (computer *Computer) collapsedIntersectionID(tsType *checker.Type) string {
	members := tsType.AsUnionOrIntersectionType().Types()

	var (
		primitiveMember *checker.Type
		literalMember   *checker.Type
		objectMembers   []*checker.Type
		hasNever        bool
		hasIncompat     bool
	)

	for _, member := range members {
		memberFlags := member.Flags()
		switch {
		case memberFlags&checker.TypeFlagsNever != 0:
			hasNever = true
		case memberFlags&checker.TypeFlagsAny != 0,
			memberFlags&checker.TypeFlagsUnknown != 0:
			// identity under &
		case IsLiteralFlags(memberFlags):
			if literalMember == nil {
				literalMember = member
				continue
			}
			if literalMember != member {
				hasIncompat = true
			}
		case isPrimitiveBaseFlags(memberFlags):
			if primitiveMember == nil {
				primitiveMember = member
				continue
			}
			if !samePrimitiveBaseFlags(primitiveMember.Flags(), member.Flags()) {
				hasIncompat = true
			}
		case memberFlags&checker.TypeFlagsObject != 0,
			// The bare `object` keyword, as on the serialize side: `object & {sentinel}` must not drop its base.
			memberFlags&checker.TypeFlagsNonPrimitive != 0:
			objectMembers = append(objectMembers, member)
		}
	}

	if hasNever || hasIncompat {
		return strconv.Itoa(int(reflection.KindNever))
	}

	if literalMember != nil && primitiveMember != nil {
		if !LiteralExtendsPrimitiveFlags(literalMember.Flags(), primitiveMember.Flags()) {
			return strconv.Itoa(int(reflection.KindNever))
		}
	}

	primary := PrimaryMember(computer.typeChecker, members)

	if refused := RefusedJoin(computer.typeChecker, members); refused != nil {
		base := strconv.Itoa(int(reflection.KindUnknown))
		if primary != nil {
			base = computer.Compute(primary)
		}
		return base + FormatAnnotationStructuralKey(refused)
	}

	if primary != nil && len(objectMembers) > 0 {
		primaryID := computer.Compute(primary)
		brandIDs := make([]string, 0, len(objectMembers))
		var annotations []*reflection.FormatAnnotation
		for _, objectMember := range objectMembers {
			// Same-family brands merge into canonical params: `A & B`, `B & A` and any param key order fold one key.
			if annotation := FormatAnnotationFromType(computer.typeChecker, objectMember); annotation != nil {
				annotations = append(annotations, annotation)
				if !HasDataProperties(computer.typeChecker, objectMember) {
					continue
				}
			}
			// A pure `{__rtFormatBrand}` member is TS-only: in the id, a branded format would stop deduping with its twin.
			if IsFormatBrandMember(computer.typeChecker, objectMember) {
				continue
			}
			brandIDs = append(brandIDs, computer.Compute(objectMember))
		}
		result := primaryID
		if len(brandIDs) > 0 {
			result += "&{" + computer.sortedJoin(brandIDs) + "}"
		}
		return result + computer.rulesKey(liftedRules{annotations: annotations})
	}

	if primary != nil {
		return computer.Compute(primary)
	}

	// Twin of splitBuiltinClassBrand: the node is the class plus a format, not an object literal holding the brand props.
	if classMember, brandKey, ok := computer.splitBuiltinClassBrandID(objectMembers); ok {
		return computer.Compute(classMember) + brandKey
	}

	if len(objectMembers) > 0 {
		// Sentinels lift out before the merged hash: memberIDs skips their props, so a brand adds only the format key.
		var rules liftedRules
		var tupleLabels []string
		var haveTupleLabels, carriesRules bool
		var restMembers []*checker.Type
		for _, objectMember := range objectMembers {
			// `[A, B] & {__rtLabels?: ['x', 'y']}` must share `[x: A, y: B]`'s id; twin of the serialize side's projectTuple.
			if labels, isLabels := TupleLabelsFromMember(computer.typeChecker, objectMember); isLabels && !haveTupleLabels {
				tupleLabels, haveTupleLabels = labels, true
				continue
			}
			carries := computer.liftRules(objectMember, &rules)
			carriesRules = carriesRules || carries
			if carries && !HasDataProperties(computer.typeChecker, objectMember) {
				continue
			}
			if IsFormatBrandMember(computer.typeChecker, objectMember) {
				continue
			}
			restMembers = append(restMembers, objectMember)
		}
		if computer.outlining && AllTupleOrArrayTypes(computer.typeChecker, restMembers) {
			return mergeOutline
		}
		restCount := len(restMembers)
		var soleRest *checker.Type
		if restCount == 1 {
			soleRest = restMembers[0]
		}
		rulesKey := computer.rulesKey(rules)
		if restCount == 1 && carriesRules && rulesKey == "" && !haveTupleLabels {
			return computer.Compute(soleRest)
		}
		if restCount == 1 && (rulesKey != "" || haveTupleLabels) {
			// The serialize side projects the base node itself here, never a merged objectLiteral, so hash the base as itself.
			// Labels that do not cover a tuple base are a hand-rolled sentinel, ignored on both sides.
			if haveTupleLabels && checker.IsTupleType(soleRest) &&
				len(tupleLabels) == len(computer.typeChecker.GetTypeArguments(soleRest)) {
				return computer.tupleID(soleRest, tupleLabels) + rulesKey
			}
			if soleRest.Flags()&checker.TypeFlagsObject != 0 {
				// Not Compute: rulesKey already holds its own rules, and a recursive type is one level, as when mapped.
				return computer.objectID(soleRest) + rulesKey
			}
			return computer.Compute(soleRest) + rulesKey
		}
		// Twin of the serialize side's merge: the id equals the hand-written tuple's; a conflict is never, which over-rejects.
		if restCount >= 2 && AllTupleOrArrayTypes(computer.typeChecker, restMembers) {
			picks, ok := MergeTupleIntersection(computer.typeChecker, restMembers, computer.EqualTypes)
			if !ok {
				return strconv.Itoa(int(reflection.KindNever))
			}
			ids := make([]string, 0, len(picks))
			for _, pick := range picks {
				// Same per-slot formulas as tupleID (typeid.go), so the merged id is byte-equal to the hand-written tuple's.
				slotType := pick.Type
				if pick.Optional {
					slotType = OptionalChildType(computer.typeChecker, slotType)
				}
				child := computer.Compute(slotType)
				if pick.Optional {
					child += "?"
				}
				if pick.Rest {
					child += "..."
				}
				ids = append(ids, child)
			}
			return collectionID(int(reflection.KindTuple), ids, true) + readonlyBit(AllReadonlyCollections(computer.typeChecker, restMembers)) + rulesKey
		}
		// Not through objectID: an intersection is no Reference or TupleType, and GetTypeArguments crashes on one.
		ids := computer.memberIDs(tsType, false)
		// With its call signatures, `func & {props}` shares the id of the type-first `{(): r; props}`, as their nodes match.
		if callSignatures := computer.typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall); len(callSignatures) > 0 {
			for _, signature := range callSignatures {
				ids = append(ids, computer.signatureID(signature, reflection.KindCallSignature, ""))
			}
		}
		id := collectionJoined(int(reflection.KindObjectLiteral), computer.sortedJoin(ids), false) + rulesKey
		if _, clashes := IntersectionProperties(computer.typeChecker, tsType); clashes {
			return clashPrefix + id
		}
		return id
	}

	return strconv.Itoa(int(reflection.KindUnknown))
}

// IntersectionProperties keeps clashing keys: TypeScript gives `{k: 'x'} & {k: 'y'}` no property at all.
// Read as `{k: never}`, a union keeps its member and the error names the key.
func IntersectionProperties(typeChecker *checker.Checker, tsType *checker.Type) (properties []*ast.Symbol, clashes bool) {
	properties = typeChecker.GetPropertiesOfType(tsType)
	if len(properties) > 0 || tsType.Flags()&checker.TypeFlagsIntersection == 0 {
		return properties, false
	}
	for _, property := range checkerIntersectionProperties(typeChecker, tsType) {
		if property.Flags&ast.SymbolFlagsOptional == 0 && typeChecker.GetTypeOfSymbol(property).Flags()&checker.TypeFlagsNever != 0 {
			properties = append(properties, property)
		}
	}
	return properties, len(properties) > 0
}

// clashPrefix keeps a clash apart from a written `{k: never}`: a union orders the two differently.
const clashPrefix = "clash:"

func IsClash(structural string) bool { return strings.HasPrefix(structural, clashPrefix) }

// liftedRules are the id parts of the rules one or more objects carry as sentinel properties.
type liftedRules struct {
	containsIDs, patternIDs, propNamesIDs []string
	annotations                           []*reflection.FormatAnnotation
}

func (computer *Computer) liftRules(tsType *checker.Type, rules *liftedRules) bool {
	lifted := false
	if childType, minCount, maxCount, ok := ContainsSpecFromMember(computer.typeChecker, tsType); ok {
		rules.containsIDs = append(rules.containsIDs, containsIDKey(computer.Compute(childType), minCount, maxCount))
		lifted = true
	}
	if specs, ok := PatternPropsFromMember(computer.typeChecker, tsType); ok {
		// The key brand only feeds mock pools and its pattern equals the source: source + value pin the id.
		for _, spec := range specs {
			rules.patternIDs = append(rules.patternIDs, strconv.Quote(spec.Source)+":"+computer.Compute(spec.Value))
		}
		lifted = true
	}
	if childType := PropNamesChildFromMember(computer.typeChecker, tsType); childType != nil {
		rules.propNamesIDs = append(rules.propNamesIDs, computer.Compute(childType))
		lifted = true
	}
	if annotation := FormatAnnotationFromType(computer.typeChecker, tsType); annotation != nil {
		rules.annotations = append(rules.annotations, annotation)
		lifted = true
	}
	return lifted || CarriesFormat(computer.typeChecker, tsType)
}

func (computer *Computer) rulesKey(rules liftedRules) string {
	key := ""
	if len(rules.containsIDs) > 0 {
		key = "c{" + computer.sortedJoin(rules.containsIDs) + "}"
	}
	if len(rules.patternIDs) > 0 {
		key += "pp{" + computer.sortedJoin(rules.patternIDs) + "}"
	}
	if len(rules.propNamesIDs) > 0 {
		key += "pn{" + computer.sortedJoin(rules.propNamesIDs) + "}"
	}
	if merged := MergeFormatAnnotations(rules.annotations); merged != nil {
		key += FormatAnnotationStructuralKey(merged)
	}
	return key
}

// ownRulesKey is for rules one object carries itself: a mapped type, an interface or `{}` beside a rule.
// It skips a leaf format: `Partial<TF.Email>` is an object of string methods. Twin of runtype's liftOwnRules.
func (computer *Computer) ownRulesKey(tsType *checker.Type) string {
	if !CarriesSentinel(computer.typeChecker, tsType) {
		return ""
	}
	var rules liftedRules
	computer.liftRules(tsType, &rules)
	if len(rules.annotations) > 0 && !rules.annotations[0].IsStructural() {
		rules.annotations = nil
	}
	return computer.rulesKey(rules)
}

// builtinClassNamesID are the lib.d.ts interfaces both collapse passes treat as builtin-class bases.
var builtinClassNamesID = map[string]bool{"Date": true, "Map": true, "Set": true, "RegExp": true}

// splitBuiltinClassBrandID mirrors the serialize-side splitBuiltinClassBrand.
// The returned key makes brands differing only in params hash apart.
func (computer *Computer) splitBuiltinClassBrandID(objectMembers []*checker.Type) (*checker.Type, string, bool) {
	var classMember *checker.Type
	var rules liftedRules
	for _, member := range objectMembers {
		if computer.liftRules(member, &rules) {
			continue
		}
		if IsBuiltinClassMember(computer.typeChecker, member) {
			if classMember = KeepClassMember(computer.typeChecker, classMember, member); classMember == nil {
				return nil, "", false
			}
		}
	}
	hasRules := len(rules.annotations) > 0 || len(rules.containsIDs) > 0
	// Two brands are not the shape we handle, and the object merge keeps key rules.
	if classMember == nil || !hasRules || len(rules.annotations) > 1 || len(rules.patternIDs) > 0 || len(rules.propNamesIDs) > 0 {
		return nil, "", false
	}
	return classMember, computer.rulesKey(rules), true
}

// containsIDKey is one contains check's contribution to an id: the child id
// and the occurrence bounds.
func containsIDKey(childID string, minCount, maxCount float64) string {
	return childID + ":" + strconv.FormatFloat(minCount, 'g', -1, 64) + ":" + strconv.FormatFloat(maxCount, 'g', -1, 64)
}

// IsBuiltinClassMember reports a brandable builtin class for both collapse passes: Date/Map/Set/RegExp, URL or Temporal.X.
func IsBuiltinClassMember(typeChecker *checker.Checker, member *checker.Type) bool {
	if _, ok := TemporalInfoForType(member); ok {
		return true
	}
	if IsNativeUrl(member) {
		return true
	}
	className, _ := NativeClassName(typeChecker, member)
	return builtinClassNamesID[className]
}

// textBase is plain text for two templates: a node holds one pattern, and picking one would follow the written order.
func textBase(typeChecker *checker.Checker, members []*checker.Type) *checker.Type {
	var base *checker.Type
	templates := 0
	for _, member := range members {
		switch flags := member.Flags(); {
		case flags&checker.TypeFlagsTemplateLiteral != 0:
			base = member
			templates++
		case flags&checker.TypeFlagsStringMapping != 0 && base == nil:
			base = typeChecker.GetStringType()
		}
	}
	if templates > 1 {
		return typeChecker.GetStringType()
	}
	return base
}

// PrimaryMember is the literal, primitive or text an intersection narrows, nil without one.
func PrimaryMember(typeChecker *checker.Checker, members []*checker.Type) *checker.Type {
	var primitive *checker.Type
	for _, member := range members {
		if IsLiteralFlags(member.Flags()) {
			return member
		}
		if primitive == nil && isPrimitiveBaseFlags(member.Flags()) {
			primitive = member
		}
	}
	if primitive != nil {
		return primitive
	}
	return textBase(typeChecker, members)
}

func brandedPrimitive(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	if tsType.Flags()&checker.TypeFlagsIntersection == 0 {
		return nil
	}
	return PrimaryMember(typeChecker, tsType.AsUnionOrIntersectionType().Types())
}

// Readable is the type both walks read tsType as: `x-${Id}` without the brand of `Id`, `Partial<Id>` as `Id`.
func Readable(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	switch flags := tsType.Flags(); {
	case flags&checker.TypeFlagsTemplateLiteral != 0:
		template := tsType.AsTemplateLiteralType()
		if placeholders, isNew := readEach(typeChecker, template.Types(), unbranded); isNew {
			return checkerTemplateLiteralType(typeChecker, template.Texts(), placeholders)
		}
	case flags&checker.TypeFlagsStringMapping != 0:
		target := tsType.AsStringMappingType().Target()
		if text := unbranded(typeChecker, target); text != target {
			return checkerStringMappingType(typeChecker, tsType.Symbol(), text)
		}
	case flags&checker.TypeFlagsIntersection != 0:
		if members, isNew := readEach(typeChecker, tsType.AsUnionOrIntersectionType().Types(), Readable); isNew {
			return checkerIntersectionType(typeChecker, members)
		}
	case flags&checker.TypeFlagsEnum != 0:
		return countedMember(typeChecker, tsType)
	case flags&checker.TypeFlagsObject != 0 && tsType.ObjectFlags()&checker.ObjectFlagsMapped != 0:
		return mappedSource(typeChecker, tsType)
	}
	return tsType
}

// IndexKey is the index key both walks read: no key rule is a single text, so `x-${'red' & Brand}` is `x-${string}`.
func IndexKey(typeChecker *checker.Checker, keyType *checker.Type) *checker.Type {
	stringType := typeChecker.GetStringType()
	switch flags := keyType.Flags(); {
	case !IsLiteralFlags(unbranded(typeChecker, keyType).Flags()):
		return keyType
	case flags&checker.TypeFlagsIntersection != 0:
		members, _ := readEach(typeChecker, keyType.AsUnionOrIntersectionType().Types(), IndexKey)
		return checkerIntersectionType(typeChecker, members)
	case flags&checker.TypeFlagsTemplateLiteral != 0:
		template := keyType.AsTemplateLiteralType()
		return checkerTemplateLiteralType(typeChecker, template.Texts(), slices.Repeat([]*checker.Type{stringType}, len(template.Types())))
	}
	return stringType
}

type typeReader func(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type

func readEach(typeChecker *checker.Checker, types []*checker.Type, read typeReader) ([]*checker.Type, bool) {
	out := make([]*checker.Type, len(types))
	for i, tsType := range types {
		out[i] = read(typeChecker, tsType)
	}
	return out, !slices.Equal(out, types)
}

// unbranded is tsType as read, without its own brand.
func unbranded(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	readable := Readable(typeChecker, tsType)
	if base := brandedPrimitive(typeChecker, readable); base != nil {
		return base
	}
	return readable
}

// mappedSource reads `Partial<Id>` as `Id`: TypeScript keeps a plain primitive, but maps a branded one to its methods.
// Only where the source fits the mapped type: `{[K in keyof T]: boolean}` stays an object.
func mappedSource(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	source := Readable(typeChecker, checkerModifiersType(typeChecker, tsType))
	// TypeScript keeps a primitive only when the written keys are `keyof T` of a type parameter.
	written := tsType.Target()
	if written == nil || brandedPrimitive(typeChecker, source) == nil || checkerHomomorphicVariable(typeChecker, written) == nil {
		return tsType
	}
	for _, property := range typeChecker.GetPropertiesOfType(tsType) {
		from := checker.Checker_getPropertyOfType(typeChecker, source, property.Name)
		if from == nil {
			return tsType
		}
		fromType := OptionalChildType(typeChecker, typeChecker.GetTypeOfSymbol(from))
		if !checker.Checker_isTypeAssignableTo(typeChecker, fromType, typeChecker.GetTypeOfSymbol(property)) {
			return tsType
		}
	}
	return source
}

// IsLiteralFlags counts an enum member without a value: TypeFlagsEnum is never the whole enum.
func IsLiteralFlags(flags checker.TypeFlags) bool {
	return flags&checker.TypeFlagsEnum != 0 ||
		flags&checker.TypeFlagsStringLiteral != 0 ||
		flags&checker.TypeFlagsNumberLiteral != 0 ||
		flags&checker.TypeFlagsBooleanLiteral != 0 ||
		flags&checker.TypeFlagsBigIntLiteral != 0
}

func isPrimitiveBaseFlags(flags checker.TypeFlags) bool {
	if IsLiteralFlags(flags) {
		return false
	}
	return flags&checker.TypeFlagsString != 0 ||
		flags&checker.TypeFlagsNumber != 0 ||
		flags&checker.TypeFlagsBoolean != 0 ||
		flags&checker.TypeFlagsBigInt != 0 ||
		flags&checker.TypeFlagsESSymbol != 0
}

func samePrimitiveBaseFlags(a, b checker.TypeFlags) bool {
	mask := checker.TypeFlagsString | checker.TypeFlagsNumber | checker.TypeFlagsBoolean |
		checker.TypeFlagsBigInt | checker.TypeFlagsESSymbol
	return (a & mask) == (b & mask)
}

func LiteralExtendsPrimitiveFlags(literal, primitive checker.TypeFlags) bool {
	switch {
	case literal&checker.TypeFlagsStringLiteral != 0:
		return primitive&checker.TypeFlagsString != 0
	case literal&(checker.TypeFlagsNumberLiteral|checker.TypeFlagsEnum) != 0:
		return primitive&checker.TypeFlagsNumber != 0
	case literal&checker.TypeFlagsBooleanLiteral != 0:
		return primitive&checker.TypeFlagsBoolean != 0
	case literal&checker.TypeFlagsBigIntLiteral != 0:
		return primitive&checker.TypeFlagsBigInt != 0
	}
	return false
}
