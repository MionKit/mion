package typeid

// Merges tuple ∩ tuple slot by slot, the shape JSON Schema's `allOf` over prefixItems produces; merged as plain objects,
// it got a validator that checks nothing. The merged id must equal the hand-written tuple's, and both collapse halves
// must reach the same verdict, or a cache entry parts from its id. What the merge cannot express reports ok=false and
// projects never: over-rejecting is allowed, silently under-validating is not. Labels are dropped, so a labeled merge
// may differ.

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// TupleMergePick can still hold `undefined` if optional and taken from a rest type: callers apply OptionalChildType.
type TupleMergePick struct {
	Type     *checker.Type
	Optional bool
	Rest     bool
}

// foldSlotTypes joins the contenders arm by arm: `{min: 3}` with `{max: 5}` keeps both limits.
// A pair it cannot express is dropped: that narrows the slot, so it can only over-reject.
func foldSlotTypes(typeChecker *checker.Checker, contenders [][]*checker.Type, equalTypes func(a, b *checker.Type) bool) (*checker.Type, bool) {
	if len(contenders) < 2 {
		return nil, false
	}
	accumulated := contenders[0]
	folded := false
	for _, contender := range contenders[1:] {
		var next []*checker.Type
		for _, left := range accumulated {
			for _, right := range contender {
				pair, isFold, ok := foldArmPair(typeChecker, left, right, equalTypes)
				if !ok {
					continue // cross-kind or inexpressible — the pair is never
				}
				folded = folded || isFold
				if !slices.ContainsFunc(next, func(arm *checker.Type) bool { return equalTypes(arm, pair) }) {
					next = append(next, pair)
				}
			}
		}
		if len(next) == 0 {
			return nil, false // every pair pruned: the slot is never
		}
		accumulated = next
	}
	// Nothing merged: the contenders differ for a reason no fold expresses, so report the conflict, never widen silently.
	if !folded {
		return nil, false
	}
	return typeChecker.GetUnionType(accumulated), true
}

// armsOf relies on the checker never nesting a union in another.
func armsOf(tsType *checker.Type) []*checker.Type {
	if tsType.Flags()&checker.TypeFlagsUnion != 0 {
		return tsType.Types()
	}
	return []*checker.Type{tsType}
}

// foldArmPair's isFold marks a real merge, not identical arms passing through: without one the slot is still a conflict.
func foldArmPair(
	typeChecker *checker.Checker,
	left *checker.Type,
	right *checker.Type,
	equalTypes func(a, b *checker.Type) bool,
) (pair *checker.Type, isFold bool, ok bool) {
	if equalTypes(left, right) {
		return left, false, true // identical arms — one survives
	}
	leftBase, leftAnnotations, leftOK := slotParts(typeChecker, left)
	rightBase, rightAnnotations, rightOK := slotParts(typeChecker, right)
	if !leftOK || !rightOK || leftBase == nil || rightBase == nil {
		return nil, false, false
	}
	if !equalTypes(leftBase, rightBase) {
		return nil, false, false
	}
	annotations := slices.Concat(leftAnnotations, rightAnnotations)
	if len(annotations) == 0 {
		return leftBase, false, true
	}
	if slices.ContainsFunc(annotations, func(annotation *reflection.FormatAnnotation) bool {
		return schemadoc.FormatTypeName(annotation) != schemadoc.FormatTypeName(annotations[0])
	}) {
		return nil, false, false
	}
	// The collapse of the intersection merges the annotations, or refuses them.
	return checkerIntersectionType(typeChecker, []*checker.Type{left, right}), true, true
}

// slotParts is not ok on any other member (a real object, another sentinel): no annotation merge expresses it.
func slotParts(typeChecker *checker.Checker, tsType *checker.Type) (*checker.Type, []*reflection.FormatAnnotation, bool) {
	if tsType.Flags()&checker.TypeFlagsIntersection == 0 {
		if !isFoldableBaseFlags(tsType.Flags()) {
			return nil, nil, false
		}
		return tsType, nil, true
	}
	var base *checker.Type
	var annotations []*reflection.FormatAnnotation
	for _, member := range tsType.AsUnionOrIntersectionType().Types() {
		memberFlags := member.Flags()
		switch {
		case memberFlags&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0:
			// Identity under intersection — skip.
		case isFoldableBaseFlags(memberFlags):
			if base != nil && base != member {
				return nil, nil, false
			}
			base = member
		case memberFlags&checker.TypeFlagsObject != 0:
			annotation := FormatAnnotationFromType(typeChecker, member)
			if annotation == nil || HasDataProperties(typeChecker, member) {
				if IsFormatBrandMember(typeChecker, member) {
					continue // an unbranded format carries no params
				}
				return nil, nil, false
			}
			annotations = append(annotations, annotation)
		default:
			return nil, nil, false
		}
	}
	return base, annotations, true
}

// isFoldableBaseFlags reports the primitive and literal bases a folded slot may sit on. Twin of the
// collapse's isPrimitiveBaseFlags / isLiteralFlags pair, kept here so the fold needs nothing from runtype.
func isFoldableBaseFlags(flags checker.TypeFlags) bool {
	return flags&(checker.TypeFlagsString|checker.TypeFlagsStringMapping|checker.TypeFlagsNumber|checker.TypeFlagsBoolean|
		checker.TypeFlagsBigInt|checker.TypeFlagsESSymbol|checker.TypeFlagsStringLiteral|
		checker.TypeFlagsNumberLiteral|checker.TypeFlagsBooleanLiteral|checker.TypeFlagsBigIntLiteral) != 0
}

type tupleShape struct {
	slots    []*checker.Type // an optional one without its `undefined`
	restType *checker.Type
	required int
}

// AllTupleOrArrayTypes is the gate both collapse halves use before attempting the merge. It covers
// `tuple ∩ array` too — the shape JSON Schema produces whenever a `prefixItems` in one applicator meets an
// `items` in another — since a plain array reads as a tuple with NO fixed slots and an open tail of its
// element type. At least one member must be a real tuple: array ∩ array is already handled upstream
// (single-base + sentinels) and re-routing it here would change ids for no gain.
func AllTupleOrArrayTypes(typeChecker *checker.Checker, members []*checker.Type) bool {
	if len(members) == 0 {
		return false
	}
	tuples := 0
	for _, member := range members {
		switch {
		case member == nil:
			return false
		case checker.IsTupleType(member):
			tuples++
		case arrayElementType(typeChecker, member) != nil:
		default:
			return false
		}
	}
	return tuples > 0
}

// arrayElementType returns the element type of a plain (non-tuple) array reference, or nil. The Reference
// gate mirrors serialize.go / typeid.go: an array-LIKE mapped hybrid passes IsArrayLikeType with no
// reference target and would segfault GetTypeArguments.
func arrayElementType(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	if tsType == nil || checker.IsTupleType(tsType) {
		return nil
	}
	if !typeChecker.IsArrayLikeType(tsType) || tsType.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return nil
	}
	typeArguments := typeChecker.GetTypeArguments(tsType)
	if len(typeArguments) == 0 {
		return nil
	}
	return typeArguments[0]
}

// MergeTupleIntersection gets Computer.EqualTypes from both halves, so they stay twins by construction.
func MergeTupleIntersection(
	typeChecker *checker.Checker,
	tuples []*checker.Type,
	equalTypes func(a, b *checker.Type) bool,
) ([]TupleMergePick, bool) {
	shapes := make([]tupleShape, 0, len(tuples))
	for _, tupleType := range tuples {
		shape, ok := readTupleShape(typeChecker, tupleType)
		if !ok {
			return nil, false
		}
		shapes = append(shapes, shape)
	}

	// Every tuple's required prefix must fit inside every closed tuple's fixed length.
	minRequired := 0
	maxAllowed := -1 // -1 = unbounded
	maxFixed := 0
	for _, shape := range shapes {
		if shape.required > minRequired {
			minRequired = shape.required
		}
		if len(shape.slots) > maxFixed {
			maxFixed = len(shape.slots)
		}
		if shape.restType == nil && (maxAllowed < 0 || len(shape.slots) < maxAllowed) {
			maxAllowed = len(shape.slots)
		}
	}
	if maxAllowed >= 0 && minRequired > maxAllowed {
		return nil, false
	}
	mergedFixed := maxFixed
	if maxAllowed >= 0 && maxAllowed < mergedFixed {
		mergedFixed = maxAllowed
	}

	picks := make([]TupleMergePick, 0, mergedFixed+1)
	for i := 0; i < mergedFixed; i++ {
		var winner *checker.Type
		var fallback *checker.Type
		var neverType *checker.Type
		// Every real contender is kept, so a disagreement can try the fold before the merge gives up.
		var contenders [][]*checker.Type
		contended := false
		for _, shape := range shapes {
			var contribution *checker.Type
			if i < len(shape.slots) {
				contribution = shape.slots[i]
			} else if shape.restType != nil {
				contribution = shape.restType
			} else {
				// Unreachable: maxAllowed caps mergedFixed.
				return nil, false
			}
			if contribution == nil {
				return nil, false
			}
			if isUnknownOrAny(contribution) {
				if fallback == nil {
					fallback = contribution
				}
				continue
			}
			// T ∧ never is never: a JSON Schema `false` subschema says this position must be absent.
			if contribution.Flags()&checker.TypeFlagsNever != 0 {
				neverType = contribution
				continue
			}
			contenders = append(contenders, armsOf(contribution))
			if winner == nil {
				winner = contribution
				continue
			}
			// The fold needs every contender: settling the first disagreement early would drop a third shape's constraint.
			if !equalTypes(winner, contribution) {
				// `readonly T[] & T[]` has push, so readonly twins agree on the mutable one.
				if mutable, twins := readonlyTwin(typeChecker, winner, contribution, equalTypes); twins {
					winner = mutable
					continue
				}
				contended = true
			}
		}
		optional := i >= minRequired
		// First, as `T ∧ never` is never whatever the contenders say: such a slot is no fold candidate.
		if neverType != nil {
			// No array length satisfies a required never slot, so the whole merge is exactly never.
			if !optional {
				return nil, false
			}
			picks = append(picks, TupleMergePick{Type: neverType, Optional: true})
			continue
		}
		if contended {
			fold, ok := foldSlotTypes(typeChecker, contenders, equalTypes)
			if !ok {
				return nil, false
			}
			picks = append(picks, TupleMergePick{Type: fold, Optional: optional})
			continue
		}
		if winner == nil {
			winner = fallback
		}
		if winner == nil {
			return nil, false
		}
		picks = append(picks, TupleMergePick{Type: winner, Optional: optional})
	}

	// Open tail only when every tuple is open.
	if maxAllowed < 0 {
		var pick *checker.Type
		var fallback *checker.Type
		var contenders [][]*checker.Type
		contended := false
		for _, shape := range shapes {
			if shape.restType == nil {
				return nil, false // defensive — maxAllowed < 0 implies all open
			}
			if isUnknownOrAny(shape.restType) {
				if fallback == nil {
					fallback = shape.restType
				}
				continue
			}
			contenders = append(contenders, armsOf(shape.restType))
			if pick == nil {
				pick = shape.restType
				continue
			}
			if !equalTypes(pick, shape.restType) {
				contended = true
			}
		}
		if contended {
			fold, ok := foldSlotTypes(typeChecker, contenders, equalTypes)
			if !ok {
				return nil, false
			}
			return append(picks, TupleMergePick{Type: fold, Rest: true}), true
		}
		if pick == nil {
			pick = fallback
		}
		if pick == nil {
			return nil, false
		}
		picks = append(picks, TupleMergePick{Type: pick, Rest: true})
	}
	return picks, true
}

func readTupleShape(typeChecker *checker.Checker, tupleType *checker.Type) (tupleShape, bool) {
	if element := arrayElementType(typeChecker, tupleType); element != nil {
		// No fixed slots, no required prefix, every index typed by the element.
		return tupleShape{restType: Readable(typeChecker, element)}, true
	}
	if !checker.IsTupleType(tupleType) {
		return tupleShape{}, false
	}
	elementInfos := tupleType.TargetTupleType().ElementInfos()
	typeArguments := typeChecker.GetTypeArguments(tupleType)
	shape := tupleShape{}
	seenTail := false
	for i, info := range elementInfos {
		if i >= len(typeArguments) {
			return tupleShape{}, false
		}
		elementFlags := info.TupleElementFlags()
		if elementFlags&checker.ElementFlagsVariadic != 0 {
			// A `...T` spread of a non-array — out of the bounded merge.
			return tupleShape{}, false
		}
		if elementFlags&checker.ElementFlagsRest != 0 {
			if seenTail {
				return tupleShape{}, false
			}
			seenTail = true
			shape.restType = Readable(typeChecker, typeArguments[i])
			continue
		}
		if seenTail {
			return tupleShape{}, false // fixed slot after a rest — not mergeable here
		}
		optional := elementFlags&checker.ElementFlagsOptional != 0
		slot := typeArguments[i]
		if optional {
			slot = OptionalChildType(typeChecker, slot)
		}
		shape.slots = append(shape.slots, Readable(typeChecker, slot))
		if !optional {
			if len(shape.slots)-1 != shape.required {
				return tupleShape{}, false // required after optional — malformed
			}
			shape.required = len(shape.slots)
		}
	}
	return shape, true
}

func isUnknownOrAny(tsType *checker.Type) bool {
	return tsType != nil && tsType.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsAny) != 0
}

// readonlyTwin reports two arrays or tuples that differ only in readonly, and returns the mutable one.
func readonlyTwin(typeChecker *checker.Checker, left, right *checker.Type, equalTypes func(a, b *checker.Type) bool) (*checker.Type, bool) {
	if IsReadonlyCollection(typeChecker, left) == IsReadonlyCollection(typeChecker, right) {
		return nil, false
	}
	if checker.IsTupleType(left) != checker.IsTupleType(right) || !typeChecker.IsArrayLikeType(left) || !typeChecker.IsArrayLikeType(right) {
		return nil, false
	}
	leftArguments, rightArguments := typeChecker.GetTypeArguments(left), typeChecker.GetTypeArguments(right)
	if len(leftArguments) != len(rightArguments) {
		return nil, false
	}
	if checker.IsTupleType(left) {
		leftInfos, rightInfos := left.TargetTupleType().ElementInfos(), right.TargetTupleType().ElementInfos()
		if len(leftInfos) != len(rightInfos) {
			return nil, false
		}
		for i := range leftInfos {
			if leftInfos[i].TupleElementFlags() != rightInfos[i].TupleElementFlags() || TupleElementLabel(leftInfos[i]) != TupleElementLabel(rightInfos[i]) {
				return nil, false
			}
		}
	}
	for i := range leftArguments {
		if !equalTypes(leftArguments[i], rightArguments[i]) {
			return nil, false
		}
	}
	if IsReadonlyCollection(typeChecker, left) {
		return right, true
	}
	return left, true
}
