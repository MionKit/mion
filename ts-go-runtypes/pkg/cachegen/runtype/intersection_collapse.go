package runtype

import (
	"fmt"
	"strings"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// collapseIntersection projects a TS intersection into a single non-intersection RunType. The checker eagerly
// collapses many intersections first (`string & number` → never, `string & "x"` → "x", same-shape object
// merges), so what reaches here is typically pure object×object (delegated, the checker already merged the
// property lists), primitive×brand object (`string & {__brand: "X"}`: keep the primitive, attach the object
// literals as decorators), or a combination the checker could not reduce.
func (cache *Cache) collapseIntersection(tsType *checker.Type, node *reflection.RunType) {
	members := tsType.AsUnionOrIntersectionType().Types()

	var (
		primitiveMember *checker.Type
		literalMember   *checker.Type
		objectMembers   []*checker.Type
		hasNever        bool
		// hasIncompatiblePrimitives surfaces `string & number`-style cases that survived the checker's collapse.
		hasIncompatiblePrimitives bool
	)

	for _, member := range members {
		memberFlags := member.Flags()
		switch {
		case memberFlags&checker.TypeFlagsNever != 0:
			hasNever = true
		case memberFlags&checker.TypeFlagsAny != 0,
			memberFlags&checker.TypeFlagsUnknown != 0:
			// Identity under intersection — skip.
		case isLiteralFlags(memberFlags):
			if literalMember == nil {
				literalMember = member
				continue
			}
			// Two literal members are incompatible unless equal, and a repeat was already deduped by the checker.
			if !sameLiteral(literalMember, member, cache.typeChecker) {
				hasIncompatiblePrimitives = true
			}
		case isPrimitiveBaseFlags(memberFlags):
			if primitiveMember == nil {
				primitiveMember = member
				continue
			}
			// Two different primitive bases: `string & number`.
			if !samePrimitiveBase(primitiveMember, member) {
				hasIncompatiblePrimitives = true
			}
		case memberFlags&checker.TypeFlagsObject != 0,
			// The bare `object` keyword is a real base in `object & {sentinel}`: without this case the member is
			// silently DROPPED, the base degrades to unknown and the generated validator loses its kind check.
			memberFlags&checker.TypeFlagsNonPrimitive != 0:
			objectMembers = append(objectMembers, member)
		}
	}

	if hasNever || hasIncompatiblePrimitives {
		node.Kind = reflection.KindNever
		return
	}

	// Primitive narrowing: `string & "x"` is normally reduced by the checker, but if both survive the literal
	// wins, having reached here only when compatible with the primitive.
	if literalMember != nil && primitiveMember != nil {
		if !literalExtendsPrimitive(literalMember, primitiveMember) {
			node.Kind = reflection.KindNever
			return
		}
		// The literal is the narrowed form, so the primitive goes.
		primitiveMember = nil
	}

	// Primitive (or literal) × object literals, the brand case: keep the primitive and attach each object
	// literal as a decorator, unless it is recognised as a TypeFormat brand, which is lifted onto
	// node.FormatAnnotation instead of TypeMeta. Recognition is structural, see typeid.FormatAnnotationFromType.
	primary := primitiveMember
	if literalMember != nil {
		primary = literalMember
	}
	if primary == nil {
		primary = typeid.SoleTemplateLiteral(members)
	}
	if primary != nil && len(objectMembers) > 0 {
		cache.projectPrimitiveInto(primary, node)
		var annotations []*reflection.FormatAnnotation
		for _, objectMember := range objectMembers {
			if annotation := typeid.FormatAnnotationFromType(cache.typeChecker, objectMember); annotation != nil {
				annotations = append(annotations, annotation)
				if !typeid.HasDataProperties(cache.typeChecker, objectMember) {
					continue
				}
			}
			// A pure `{__rtFormatBrand}` member is TS-only: skipping it keeps wire output and id equal to the unbranded twin.
			if typeid.IsFormatBrandMember(cache.typeChecker, objectMember) {
				continue
			}
			node.TypeMeta = append(node.TypeMeta, cache.Serialize(objectMember))
		}
		// Same-family annotations MERGE (a `$ref` to a branded base ∧ a local constraint keyword). Cross-family
		// stacks and param contradictions FAIL THE BUILD here: last-wins silently dropped a declared constraint.
		if merged, ok := typeid.MergeFormatAnnotations(annotations); ok {
			node.FormatAnnotation = merged
		} else {
			names := make([]string, 0, len(annotations))
			for _, annotation := range annotations {
				names = append(names, annotation.Name)
			}
			panic("mion: conflicting format annotations on one intersection (" + strings.Join(names, " & ") +
				") — merging across format families is not supported yet; spell the constraints in one brand")
		}
		return
	}

	// Primitive alone: every object member turned out to be any/unknown.
	if primary != nil {
		cache.projectPrimitiveInto(primary, node)
		return
	}

	// `Date & {brand}` has no primitive member: the object merge below would lose the Date class identity and the brand.
	if classMember, rules := cache.splitBuiltinClassBrand(objectMembers); classMember != nil {
		// projectClass keeps SubKind / ClassRef / classType as on the bare class; a Set's `contains` sits on the class node.
		cache.projectClass(classMember, node)
		node.FormatAnnotation, node.Contains = rules.FormatAnnotation, rules.Contains
		return
	}

	// Never pass the intersection to projectObjectType: its GetTypeArguments calls crash tsgo. projectMembersInto is safe.
	if len(objectMembers) > 0 {
		// Sentinels never become merged properties: projectMembersInto also skips those props by name.
		var restMembers []*checker.Type
		var annotations []*reflection.FormatAnnotation
		var tupleLabels []string
		var haveTupleLabels bool
		for _, objectMember := range objectMembers {
			// `{__rtLabels?: ['x', 'y']}` labels go onto the projected tuple members below. Twin of the typeid label fold.
			if labels, isLabels := typeid.TupleLabelsFromMember(cache.typeChecker, objectMember); isLabels && !haveTupleLabels {
				tupleLabels, haveTupleLabels = labels, true
				continue
			}
			carries, annotation := cache.liftRules(objectMember, node)
			if annotation != nil {
				annotations = append(annotations, annotation)
			}
			if carries && !typeid.HasDataProperties(cache.typeChecker, objectMember) {
				continue
			}
			if typeid.IsFormatBrandMember(cache.typeChecker, objectMember) {
				continue
			}
			restMembers = append(restMembers, objectMember)
		}
		restCount := len(restMembers)
		var soleRest *checker.Type
		if restCount == 1 {
			soleRest = restMembers[0]
		}
		// Same-family merge + loud cross-family failure as in the primitive branch: a brand must never drop.
		if merged, ok := typeid.MergeFormatAnnotations(annotations); ok {
			node.FormatAnnotation = merged
		} else {
			names := make([]string, 0, len(annotations))
			for _, annotation := range annotations {
				names = append(names, annotation.Name)
			}
			panic("mion: conflicting format annotations on one intersection (" + strings.Join(names, " & ") +
				") — merging across format families is not supported yet; spell the constraints in one brand")
		}
		if restCount == 1 && haveTupleLabels && checker.IsTupleType(soleRest) &&
			len(tupleLabels) == len(cache.typeChecker.GetTypeArguments(soleRest)) {
			// The shared id needs the exact node the type-first labeled tuple projects.
			// Labels not covering every element are a hand-rolled sentinel, ignored here and in the id twin.
			cache.projectTuple(soleRest, node, tupleLabels)
			return
		}
		if restCount == 1 &&
			(haveTupleLabels || node.FormatAnnotation != nil || len(node.Contains) > 0 ||
				len(node.PatternProps) > 0 || len(node.PropNames) > 0) {
			// The merged path would turn an array or tuple base into an objectLiteral of its interface members.
			// haveTupleLabels counts too: the id twin hashes a base with ignored labels as the plain base.
			// The bare `object` keyword is not a TypeFlagsObject type: projectObjectType would misroute it.
			if soleRest.Flags()&checker.TypeFlagsNonPrimitive != 0 {
				node.Kind = reflection.KindObject
				return
			}
			cache.projectObjectType(soleRest, node)
			return
		}
		// The merged tuple (typeid/tuplemerge.go) equals the hand-written one, in shape and in id.
		// A conflict is never, which over-rejects: an objectLiteral's validator would pass everything.
		if restCount >= 2 && typeid.AllTupleOrArrayTypes(cache.typeChecker, restMembers) {
			picks, ok := typeid.MergeTupleIntersection(cache.typeChecker, restMembers, cache.idComputer.EqualTypes)
			if !ok {
				node.Kind = reflection.KindNever
				return
			}
			cache.projectMergedTuple(picks, node)
			node.Readonly = typeid.AllReadonlyCollections(cache.typeChecker, restMembers)
			return
		}
		node.Kind = reflection.KindObjectLiteral
		properties := cache.typeChecker.GetPropertiesOfType(tsType)
		callSignatures := cache.typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall)
		cache.projectMembersInto(tsType, node, properties, callSignatures, false)
		return
	}

	// Fully reduced to any/unknown: unknown is the safe fallback.
	node.Kind = reflection.KindUnknown
}

// liftRules returns the format instead of setting it, for the caller to merge. Twin of typeid's liftRules.
func (cache *Cache) liftRules(tsType *checker.Type, node *reflection.RunType) (bool, *reflection.FormatAnnotation) {
	carries := false
	if childType, minCount, maxCount, ok := typeid.ContainsSpecFromMember(cache.typeChecker, tsType); ok {
		node.Contains = append(node.Contains, &reflection.ContainsCheck{Child: cache.Serialize(childType), Min: minCount, Max: maxCount})
		carries = true
	}
	if specs, ok := typeid.PatternPropsFromMember(cache.typeChecker, tsType); ok {
		for _, spec := range specs {
			check := &reflection.PatternPropCheck{Source: spec.Source, Value: cache.Serialize(spec.Value)}
			if spec.Key != nil {
				check.Key = cache.Serialize(spec.Key)
			}
			node.PatternProps = append(node.PatternProps, check)
		}
		carries = true
	}
	// APPEND, never assign: allOf-stacked propertyNames come one member each, and the id folds every arm.
	if childType := typeid.PropNamesChildFromMember(cache.typeChecker, tsType); childType != nil {
		node.PropNames = append(node.PropNames, cache.Serialize(childType))
		carries = true
	}
	annotation := typeid.FormatAnnotationFromType(cache.typeChecker, tsType)
	return carries || annotation != nil, annotation
}

// liftOwnRules is the twin of typeid's ownRulesKey.
func (cache *Cache) liftOwnRules(tsType *checker.Type, node *reflection.RunType) {
	if !typeid.CarriesSentinel(cache.typeChecker, tsType) {
		return
	}
	if _, annotation := cache.liftRules(tsType, node); annotation != nil && annotation.IsStructural() {
		node.FormatAnnotation = annotation
	}
}

// projectMergedTuple must build the node projectTuple would: a merged tuple shares the hand-written one's id.
func (cache *Cache) projectMergedTuple(picks []typeid.TupleMergePick, node *reflection.RunType) {
	node.Kind = reflection.KindTuple
	for i, pick := range picks {
		position := i
		slotType := pick.Type
		if pick.Optional {
			slotType = typeid.OptionalChildType(cache.typeChecker, slotType)
		}
		member := &reflection.RunType{
			Kind:     reflection.KindTupleMember,
			Child:    cache.Serialize(slotType),
			Position: &position,
		}
		if pick.Optional {
			member.Optional = true
		}
		if pick.Rest {
			member.Flags = append(member.Flags, "rest")
		}
		structural := fmt.Sprintf("_tm_%s_%d", node.ID, i)
		memberID := cache.uniqueDict(structural, cache.opts.hashLength())
		member.ID = memberID
		cache.intern(structural, memberID)
		cache.putNode(memberID, member)
		node.Children = append(node.Children, reflection.NewRef(memberID))
	}
}

// projectPrimitiveInto fills `node` with a primitive or literal member's kind + literal, mirroring the matching
// arms of projectType but writing into an already-allocated node, so the caller keeps the id and adds decorators.
func (cache *Cache) projectPrimitiveInto(tsType *checker.Type, node *reflection.RunType) {
	flags := tsType.Flags()
	switch {
	case flags&checker.TypeFlagsStringLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = tsType.AsLiteralType().Value()
	case flags&checker.TypeFlagsNumberLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = parseNumberLiteral(typeid.LiteralString(tsType, cache.typeChecker))
	case flags&checker.TypeFlagsBooleanLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = cache.typeChecker.TypeToString(tsType) == "true"
	case flags&checker.TypeFlagsBigIntLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = fmt.Sprintf("%v", tsType.AsLiteralType().Value())
		node.Flags = append(node.Flags, "bigint")
	case flags&checker.TypeFlagsString != 0:
		node.Kind = reflection.KindString
	case flags&checker.TypeFlagsNumber != 0:
		node.Kind = reflection.KindNumber
	case flags&checker.TypeFlagsBoolean != 0:
		node.Kind = reflection.KindBoolean
	case flags&checker.TypeFlagsBigInt != 0:
		node.Kind = reflection.KindBigInt
	case flags&checker.TypeFlagsESSymbol != 0:
		node.Kind = reflection.KindSymbol
	case flags&checker.TypeFlagsTemplateLiteral != 0:
		node.Kind = reflection.KindTemplateLiteral
		cache.projectTemplateLiteral(tsType, node)
	default:
		node.Kind = typeid.KindOf(cache.typeChecker, tsType)
	}
}

// splitBuiltinClassBrand returns a class and its rules on a scratch node; a nil class sends the caller to the object merge.
// Twin of typeid's splitBuiltinClassBrandID.
func (cache *Cache) splitBuiltinClassBrand(objectMembers []*checker.Type) (*checker.Type, *reflection.RunType) {
	var classMember *checker.Type
	rules := &reflection.RunType{}
	hasRules := false
	for _, member := range objectMembers {
		carries, annotation := cache.liftRules(member, rules)
		if annotation != nil {
			if rules.FormatAnnotation != nil {
				return nil, nil // two brands — not the shape we handle
			}
			rules.FormatAnnotation = annotation
		}
		if carries {
			hasRules = true
			continue
		}
		if typeid.IsBuiltinClassMember(member) {
			if classMember != nil {
				return nil, nil // two builtin classes — ambiguous
			}
			classMember = member
		}
	}
	// The object merge keeps key rules.
	if !hasRules || len(rules.PatternProps) > 0 || len(rules.PropNames) > 0 {
		return nil, nil
	}
	return classMember, rules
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

// samePrimitiveBase reports whether a and b are the same primitive base, so `string & string` short-circuits
// without firing the incompatible-primitive path.
func samePrimitiveBase(a, b *checker.Type) bool {
	mask := checker.TypeFlagsString | checker.TypeFlagsNumber | checker.TypeFlagsBoolean |
		checker.TypeFlagsBigInt | checker.TypeFlagsESSymbol
	return (a.Flags() & mask) == (b.Flags() & mask)
}

func sameLiteral(a, b *checker.Type, typeChecker *checker.Checker) bool {
	if a == b {
		return true
	}
	return typeChecker.TypeToString(a) == typeChecker.TypeToString(b)
}

func literalExtendsPrimitive(literal, primitive *checker.Type) bool {
	literalFlags := literal.Flags()
	primitiveFlags := primitive.Flags()
	switch {
	case literalFlags&checker.TypeFlagsStringLiteral != 0:
		return primitiveFlags&checker.TypeFlagsString != 0
	case literalFlags&checker.TypeFlagsNumberLiteral != 0:
		return primitiveFlags&checker.TypeFlagsNumber != 0
	case literalFlags&checker.TypeFlagsBooleanLiteral != 0:
		return primitiveFlags&checker.TypeFlagsBoolean != 0
	case literalFlags&checker.TypeFlagsBigIntLiteral != 0:
		return primitiveFlags&checker.TypeFlagsBigInt != 0
	}
	return false
}
