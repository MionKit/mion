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
		var rules liftedRules
		var tupleLabels []string
		var haveTupleLabels bool
		var restMembers []*checker.Type
		for _, objectMember := range objectMembers {
			// `[A, B] & {__rtLabels?: ['x', 'y']}` must share `[x: A, y: B]`'s id; twin of the serialize side's projectTuple.
			if labels, isLabels := TupleLabelsFromMember(computer.typeChecker, objectMember); isLabels && !haveTupleLabels {
				tupleLabels, haveTupleLabels = labels, true
				continue
			}
			if computer.liftRules(objectMember, &rules) && !HasDataProperties(computer.typeChecker, objectMember) {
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
		if restCount == 0 {
			// Every member was a sentinel: TypeScript drops a `{}` beside another object.
			return collectionJoined(int(reflection.KindObjectLiteral), "", false) + rulesKey
		}
		if restCount == 1 && (rulesKey != "" || haveTupleLabels) {
			// The serialize side projects the base node itself here, never a merged objectLiteral, so hash the base as itself.
			// Labels that do not cover a tuple base are a hand-rolled sentinel, ignored on both sides.
			if haveTupleLabels && checker.IsTupleType(soleRest) &&
				len(tupleLabels) == len(computer.typeChecker.GetTypeArguments(soleRest)) {
				return computer.tupleID(soleRest, tupleLabels) + rulesKey
			}
			if soleRest.Flags()&checker.TypeFlagsObject != 0 {
				// In place, not Compute: its own rules are in rulesKey already, and a recursive type is one level, as when mapped.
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
		return collectionJoined(int(reflection.KindObjectLiteral), computer.sortedJoin(ids), false) + rulesKey
	}

	return strconv.Itoa(int(reflection.KindUnknown))
}

// liftedRules are the id parts of the rules one or more objects carry as sentinel properties.
type liftedRules struct {
	containsIDs, patternIDs, propNamesIDs []string
	annotations                           []*reflection.FormatAnnotation
}

// liftRules adds every rule an object carries; false when it carries none.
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
	return lifted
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
	if merged, ok := MergeFormatAnnotations(rules.annotations); !ok {
		// Keeps the id stable until the serialize side fails the build, as in the primitive branch above.
		keys := make([]string, 0, len(rules.annotations))
		for _, annotation := range rules.annotations {
			keys = append(keys, FormatAnnotationStructuralKey(annotation))
		}
		key += computer.sortedJoin(keys)
	} else if merged != nil {
		key += FormatAnnotationStructuralKey(merged)
	}
	return key
}

// ownRulesKey is the key of the rules one object carries itself: a mapped type, an interface or `{}` beside a rule.
// A leaf format says nothing here: `Partial<TF.Email>` is an object of string methods. Twin of runtype's liftOwnRules.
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

// splitBuiltinClassBrandID mirrors the serialize-side splitBuiltinClassBrand, and also returns the brand's id key.
// Contains key then format key is the object branch's order; the key makes brands differing only in params hash apart.
func (computer *Computer) splitBuiltinClassBrandID(objectMembers []*checker.Type) (*checker.Type, string, bool) {
	var classMember *checker.Type
	var rules liftedRules
	hasRules := false
	for _, member := range objectMembers {
		if computer.liftRules(member, &rules) {
			hasRules = true
			continue
		}
		if IsBuiltinClassMember(member) {
			if classMember != nil {
				return nil, "", false // two builtin classes — ambiguous
			}
			classMember = member
		}
	}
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
