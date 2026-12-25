package typeid

import (
	"strconv"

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
		case isLiteralFlags(memberFlags):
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
		if !literalExtendsPrimitiveFlags(literalMember.Flags(), primitiveMember.Flags()) {
			return strconv.Itoa(int(reflection.KindNever))
		}
		primitiveMember = nil
	}

	primary := primitiveMember
	if literalMember != nil {
		primary = literalMember
	}

	if primary != nil && len(objectMembers) > 0 {
		primaryID := computer.Compute(primary)
		brandIDs := make([]string, 0, len(objectMembers))
		var annotations []*reflection.FormatAnnotation
		var formatKey string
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
		if merged, ok := MergeFormatAnnotations(annotations); ok {
			if merged != nil {
				formatKey = FormatAnnotationStructuralKey(merged)
			}
		} else {
			// The serialize side fails the build on an unmergeable stack; the sorted keys keep this id stable in the meantime.
			keys := make([]string, 0, len(annotations))
			for _, annotation := range annotations {
				keys = append(keys, FormatAnnotationStructuralKey(annotation))
			}
			formatKey = computer.sortedJoin(keys)
		}
		result := primaryID
		if len(brandIDs) > 0 {
			result += "&{" + computer.sortedJoin(brandIDs) + "}"
		}
		return result + formatKey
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
		var containsIDs []string
		var patternIDs []string
		var propNamesIDs []string
		var tupleLabels []string
		var haveTupleLabels bool
		var annotations []*reflection.FormatAnnotation
		var restMembers []*checker.Type
		for _, objectMember := range objectMembers {
			// `[A, B] & {__rtLabels?: ['x', 'y']}` must share `[x: A, y: B]`'s id; twin of the serialize side's projectTuple.
			if labels, isLabels := TupleLabelsFromMember(computer.typeChecker, objectMember); isLabels && !haveTupleLabels {
				tupleLabels, haveTupleLabels = labels, true
				continue
			}
			if childType, minCount, maxCount, ok := ContainsSpecFromMember(computer.typeChecker, objectMember); ok {
				containsIDs = append(containsIDs, containsIDKey(computer.Compute(childType), minCount, maxCount))
				continue
			}
			if specs, ok := PatternPropsFromMember(computer.typeChecker, objectMember); ok {
				// The key brand only feeds mock pools and its pattern equals the source: source + value pin the id.
				for _, spec := range specs {
					patternIDs = append(patternIDs, strconv.Quote(spec.Source)+":"+computer.Compute(spec.Value))
				}
				continue
			}
			if childType := PropNamesChildFromMember(computer.typeChecker, objectMember); childType != nil {
				propNamesIDs = append(propNamesIDs, computer.Compute(childType))
				continue
			}
			if annotation := FormatAnnotationFromType(computer.typeChecker, objectMember); annotation != nil {
				annotations = append(annotations, annotation)
				if !HasDataProperties(computer.typeChecker, objectMember) {
					continue
				}
			}
			if IsFormatBrandMember(computer.typeChecker, objectMember) {
				continue
			}
			restMembers = append(restMembers, objectMember)
		}
		restCount := len(restMembers)
		var soleRest *checker.Type
		if restCount == 1 {
			soleRest = restMembers[0]
		}
		formatKey := ""
		if merged, ok := MergeFormatAnnotations(annotations); ok {
			if merged != nil {
				formatKey = FormatAnnotationStructuralKey(merged)
			}
		} else {
			// Keeps the id stable until the serialize side fails the build, as in the primitive branch above.
			keys := make([]string, 0, len(annotations))
			for _, annotation := range annotations {
				keys = append(keys, FormatAnnotationStructuralKey(annotation))
			}
			formatKey = computer.sortedJoin(keys)
		}
		containsKey := ""
		if len(containsIDs) > 0 {
			containsKey = "c{" + computer.sortedJoin(containsIDs) + "}"
		}
		if len(patternIDs) > 0 {
			containsKey += "pp{" + computer.sortedJoin(patternIDs) + "}"
		}
		if len(propNamesIDs) > 0 {
			containsKey += "pn{" + computer.sortedJoin(propNamesIDs) + "}"
		}
		if restCount == 0 {
			// Every member was a sentinel — the base is `unknown`.
			return strconv.Itoa(int(reflection.KindUnknown)) + containsKey + formatKey
		}
		if restCount == 1 && (formatKey != "" || containsKey != "" || haveTupleLabels) {
			// The serialize side projects the base node itself here, never a merged objectLiteral, so hash the base as itself.
			// Labels that do not cover a tuple base are a hand-rolled sentinel, ignored on both sides.
			if haveTupleLabels && checker.IsTupleType(soleRest) &&
				len(tupleLabels) == len(computer.typeChecker.GetTypeArguments(soleRest)) {
				return computer.tupleID(soleRest, tupleLabels) + containsKey + formatKey
			}
			return computer.Compute(soleRest) + containsKey + formatKey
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
			return collectionID(int(reflection.KindTuple), ids, true) + readonlyBit(AllReadonlyCollections(computer.typeChecker, restMembers)) + containsKey + formatKey
		}
		// Not through objectID: an intersection is no Reference or TupleType, and GetTypeArguments crashes on one.
		ids := computer.memberIDs(tsType, false)
		// With its call signatures, `func & {props}` shares the id of the type-first `{(): r; props}`, as their nodes match.
		if callSignatures := computer.typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall); len(callSignatures) > 0 {
			for _, signature := range callSignatures {
				ids = append(ids, computer.signatureID(signature, reflection.KindCallSignature, ""))
			}
		}
		return collectionJoined(int(reflection.KindObjectLiteral), computer.sortedJoin(ids), false) + containsKey + formatKey
	}

	return strconv.Itoa(int(reflection.KindUnknown))
}

// builtinClassNamesID are the lib.d.ts interfaces both collapse passes treat as builtin-class bases.
var builtinClassNamesID = map[string]bool{"Date": true, "Map": true, "Set": true, "RegExp": true}

// splitBuiltinClassBrandID detects the `Builtin & {brand}` shape among an intersection's object members:
// exactly one recognised builtin-class member plus at most one TypeFormat-brand member and any number of
// `__rtContains` sentinel members (a FormattedSet's `contains` slot). Returns the class member and the key
// folded into the id — contains key then canonical format key, the order the object branch uses, so two
// brands differing only in params hash distinctly. Mirrors the serialize-side splitBuiltinClassBrand.
func (computer *Computer) splitBuiltinClassBrandID(objectMembers []*checker.Type) (*checker.Type, string, bool) {
	var classMember *checker.Type
	var formatKey string
	var containsIDs []string
	var brandCount int
	for _, member := range objectMembers {
		if annotation := FormatAnnotationFromType(computer.typeChecker, member); annotation != nil {
			brandCount++
			if brandCount > 1 {
				return nil, "", false // two brands — not the shape we handle
			}
			formatKey += FormatAnnotationStructuralKey(annotation)
			continue
		}
		if childType, minCount, maxCount, ok := ContainsSpecFromMember(computer.typeChecker, member); ok {
			containsIDs = append(containsIDs, containsIDKey(computer.Compute(childType), minCount, maxCount))
			continue
		}
		if IsKeyRuleMember(computer.typeChecker, member) {
			return nil, "", false // the object merge keeps key rules
		}
		if IsBuiltinClassMember(member) {
			if classMember != nil {
				return nil, "", false // two builtin classes — ambiguous
			}
			classMember = member
		}
	}
	if classMember == nil || (brandCount == 0 && len(containsIDs) == 0) {
		return nil, "", false
	}
	containsKey := ""
	if len(containsIDs) > 0 {
		containsKey = "c{" + computer.sortedJoin(containsIDs) + "}"
	}
	return classMember, containsKey + formatKey, true
}

// containsIDKey is one contains check's contribution to an id: the child id
// and the occurrence bounds.
func containsIDKey(childID string, minCount, maxCount float64) string {
	return childID + ":" + strconv.FormatFloat(minCount, 'g', -1, 64) + ":" + strconv.FormatFloat(maxCount, 'g', -1, 64)
}

// IsBuiltinClassMember reports a brandable builtin class for both collapse passes: Date/Map/Set/RegExp, URL or Temporal.X.
func IsBuiltinClassMember(member *checker.Type) bool {
	if _, ok := TemporalInfoForType(member); ok {
		return true
	}
	if IsNativeUrl(member) {
		return true
	}
	symbol := member.Symbol()
	return symbol != nil && builtinClassNamesID[symbol.Name]
}

func isLiteralFlags(flags checker.TypeFlags) bool {
	return flags&checker.TypeFlagsStringLiteral != 0 ||
		flags&checker.TypeFlagsNumberLiteral != 0 ||
		flags&checker.TypeFlagsBooleanLiteral != 0 ||
		flags&checker.TypeFlagsBigIntLiteral != 0
}

func isPrimitiveBaseFlags(flags checker.TypeFlags) bool {
	if isLiteralFlags(flags) {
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

func literalExtendsPrimitiveFlags(literal, primitive checker.TypeFlags) bool {
	switch {
	case literal&checker.TypeFlagsStringLiteral != 0:
		return primitive&checker.TypeFlagsString != 0
	case literal&checker.TypeFlagsNumberLiteral != 0:
		return primitive&checker.TypeFlagsNumber != 0
	case literal&checker.TypeFlagsBooleanLiteral != 0:
		return primitive&checker.TypeFlagsBoolean != 0
	case literal&checker.TypeFlagsBigIntLiteral != 0:
		return primitive&checker.TypeFlagsBigInt != 0
	}
	return false
}
