package runtype

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// finalizeUnion runs once the outermost type is complete. A narrower member goes before a wider one,
// which would take its values.
// UnionDiscriminators[i] belongs to SafeUnionChildren[i], nil for a non-object; SafeUnionChildren reuses Children's refs.
func (cache *Cache) finalizeUnion(node *reflection.RunType) {
	if len(node.Children) <= 1 {
		// Degenerate union: nothing to reorder, nothing to discriminate.
		return
	}

	simpleItems, objectRefs, lastItems := cache.splitUnionItems(node.Children)
	sortedObjects := cache.narrowFirst(objectRefs)

	safeOrder := make([]*reflection.RunType, 0, len(node.Children))
	safeOrder = append(safeOrder, cache.narrowFirst(simpleItems)...)
	safeOrder = append(safeOrder, sortedObjects...)
	safeOrder = append(safeOrder, lastItems...)
	node.SafeUnionChildren = safeOrder

	cache.markDiscriminators(node, sortedObjects)
}

// splitUnionItems sends object-like members to objectRefs and atomics to simpleItems. The types that take any object
// go to lastItems: `object`, then the FIRST any/unknown member; later ones are dropped.
//
//mion:kind-subset
func (cache *Cache) splitUnionItems(children []*reflection.RunType) (simpleItems, objectRefs, lastItems []*reflection.RunType) {
	var anyItem []*reflection.RunType
	for _, ref := range children {
		canonical := cache.nodes[ref.ID]
		if canonical == nil {
			simpleItems = append(simpleItems, ref)
			continue
		}
		switch canonical.Kind {
		case reflection.KindAny, reflection.KindUnknown:
			if anyItem == nil {
				anyItem = []*reflection.RunType{ref}
			}
		case reflection.KindObject:
			lastItems = append(lastItems, ref)
		case reflection.KindObjectLiteral, reflection.KindClass:
			objectRefs = append(objectRefs, ref)
		default:
			simpleItems = append(simpleItems, ref)
		}
	}
	return simpleItems, objectRefs, append(lastItems, anyItem...)
}

// narrowFirst puts a member before those it keeps more data than (reflection.HoldsAllOf); id text settles ties.
func (cache *Cache) narrowFirst(members []*reflection.RunType) []*reflection.RunType {
	compared := 0
	for _, ref := range members {
		if cache.declaresData(ref) {
			compared++
		}
	}
	if compared < 2 {
		return members
	}
	return reflection.NarrowFirst(members,
		func(one, other *reflection.RunType) int {
			return compareIDTexts(cache.byID[one.ID], cache.byID[other.ID])
		},
		func(one, other *reflection.RunType) bool {
			return cache.declaresData(one) && cache.declaresData(other) && reflection.HoldsAllOf(one, other, cache.resolveNode, &cache.holds)
		})
}

// declaresData: a scalar member has nothing another could drop.
func (cache *Cache) declaresData(ref *reflection.RunType) bool {
	node := cache.nodes[ref.ID]
	return node != nil && (node.Kind == reflection.KindArray || node.Kind == reflection.KindTuple || node.Kind == reflection.KindObjectLiteral || node.Kind == reflection.KindClass)
}

// discriminatorAssignment is one (object member, chosen property) pair: the object's slot in
// node.SafeUnionChildren receives propRef.
type discriminatorAssignment struct {
	objectRef *reflection.RunType
	propRef   *reflection.RunType
	typeID    string
}

// markDiscriminators fills the union's UnionDiscriminators slot with per-member refs to the discriminator
// property: shared-name first (every member has a property of that name, with distinct type-ids), falling
// back to unique-prop (each member picks a property whose type-id is unique across the union).
func (cache *Cache) markDiscriminators(node *reflection.RunType, objectRefs []*reflection.RunType) {
	if len(objectRefs) < 2 {
		return
	}
	if cache.tryMarkSharedNameDiscriminator(node, objectRefs) {
		return
	}
	cache.tryMarkUniquePropDiscriminator(node, objectRefs)
}

// tryMarkSharedNameDiscriminator finds the lowest-cost property name shared by every object member with
// distinct per-member type-ids, writing one ref per member into UnionDiscriminators. True when one was found.
func (cache *Cache) tryMarkSharedNameDiscriminator(node *reflection.RunType, objectRefs []*reflection.RunType) bool {
	byName := make(map[string][]discriminatorAssignment)
	for _, ref := range objectRefs {
		canonical := cache.nodes[ref.ID]
		if canonical == nil {
			return false
		}
		for _, childRef := range canonical.Children {
			memberNode := cache.nodes[childRef.ID]
			if memberNode == nil {
				continue
			}
			if memberNode.Kind != reflection.KindProperty && memberNode.Kind != reflection.KindPropertySignature {
				continue
			}
			childID := ""
			if memberNode.Child != nil {
				childID = memberNode.Child.ID
			}
			byName[memberNode.Name] = append(byName[memberNode.Name], discriminatorAssignment{objectRef: ref, propRef: childRef, typeID: childID})
		}
	}

	type candidate struct {
		name       string
		entries    []discriminatorAssignment
		complexity int
	}
	var candidates []candidate
	for name, entries := range byName {
		if len(entries) != len(objectRefs) {
			continue
		}
		typeIDCounts := make(map[string]int, len(entries))
		for _, entry := range entries {
			typeIDCounts[entry.typeID]++
		}
		allDistinct := true
		for _, count := range typeIDCounts {
			if count != 1 {
				allDistinct = false
				break
			}
		}
		if !allDistinct {
			continue
		}
		comp := 0
		for _, entry := range entries {
			comp += len(entry.typeID)
		}
		candidates = append(candidates, candidate{name: name, entries: entries, complexity: comp})
	}
	if len(candidates) == 0 {
		return false
	}
	pick := candidates[0]
	for _, cand := range candidates[1:] {
		if cand.complexity < pick.complexity ||
			(cand.complexity == pick.complexity && cand.name < pick.name) {
			pick = cand
		}
	}
	cache.assignUnionDiscriminators(node, pick.entries)
	return true
}

// tryMarkUniquePropDiscriminator picks, per object member, a property whose type-id is unique across the
// union, the shortest type-id winning among several. A member with no unique property leaves its slot nil;
// true when at least one member was assigned.
func (cache *Cache) tryMarkUniquePropDiscriminator(node *reflection.RunType, objectRefs []*reflection.RunType) bool {
	type propCandidate struct {
		propRef *reflection.RunType
		typeID  string
	}
	memberCandidates := make([][]propCandidate, len(objectRefs))
	memberTypeIDs := make([]map[string]struct{}, len(objectRefs))
	for i, ref := range objectRefs {
		canonical := cache.nodes[ref.ID]
		if canonical == nil {
			continue
		}
		ids := make(map[string]struct{})
		var candidates []propCandidate
		for _, childRef := range canonical.Children {
			memberNode := cache.nodes[childRef.ID]
			if memberNode == nil {
				continue
			}
			if memberNode.Kind != reflection.KindProperty && memberNode.Kind != reflection.KindPropertySignature {
				continue
			}
			childID := ""
			if memberNode.Child != nil {
				childID = memberNode.Child.ID
			}
			candidates = append(candidates, propCandidate{propRef: childRef, typeID: childID})
			ids[childID] = struct{}{}
		}
		memberCandidates[i] = candidates
		memberTypeIDs[i] = ids
	}

	var assigned []discriminatorAssignment
	for i, candidates := range memberCandidates {
		var picked *propCandidate
		pickedComplexity := 0
		for k := range candidates {
			cand := &candidates[k]
			unique := true
			for j, otherIDs := range memberTypeIDs {
				if i == j {
					continue
				}
				if _, hit := otherIDs[cand.typeID]; hit {
					unique = false
					break
				}
			}
			if !unique {
				continue
			}
			complexity := len(cand.typeID)
			if picked == nil || complexity < pickedComplexity {
				picked = cand
				pickedComplexity = complexity
			}
		}
		if picked != nil {
			assigned = append(assigned, discriminatorAssignment{
				objectRef: objectRefs[i],
				propRef:   picked.propRef,
				typeID:    picked.typeID,
			})
		}
	}
	if len(assigned) == 0 {
		return false
	}
	cache.assignUnionDiscriminators(node, assigned)
	return true
}

// assignUnionDiscriminators writes each (objectRef, propRef) pair into node.UnionDiscriminators at objectRef's
// position within node.SafeUnionChildren, leaving the simple / any slots nil.
func (cache *Cache) assignUnionDiscriminators(node *reflection.RunType, entries []discriminatorAssignment) {
	if node.UnionDiscriminators == nil {
		node.UnionDiscriminators = make([]*reflection.RunType, len(node.SafeUnionChildren))
	}
	for _, entry := range entries {
		slot := indexOfRef(node.SafeUnionChildren, entry.objectRef)
		if slot >= 0 {
			node.UnionDiscriminators[slot] = entry.propRef
		}
	}
}

// indexOfRef returns the position of ref in refs by POINTER identity, or -1.
func indexOfRef(refs []*reflection.RunType, ref *reflection.RunType) int {
	for i, candidate := range refs {
		if candidate == ref {
			return i
		}
	}
	return -1
}
