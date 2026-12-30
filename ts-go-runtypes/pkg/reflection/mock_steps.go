package reflection

import (
	"math"
	"slices"
)

// MockNeverEnds is the MockSteps answer of a type no finite value fits.
const MockNeverEnds = math.MaxInt32

// MockSteps counts the levels of each node's smallest value: past `maxMockRecursion` a union takes the arm with the fewest.
func MockSteps(nodes map[string]*RunType) map[string]int {
	walk := &mockStepsWalk{nodes: nodes, steps: make(map[string]int, len(nodes)), noValue: NoValueIDs(nodes)}
	for id := range nodes {
		walk.steps[id] = MockNeverEnds
	}
	// Every loop adds a level, so one answer fits, whatever the order.
	for changed := true; changed; {
		changed = false
		for id, node := range nodes {
			if steps := walk.mockStepsVisitor(node); steps != walk.steps[id] {
				walk.steps[id] = steps
				changed = true
			}
		}
	}
	return walk.steps
}

type mockStepsWalk struct {
	nodes map[string]*RunType
	steps map[string]int
	// noValue are the ids no value fits.
	noValue map[string]bool
}

func (walk *mockStepsWalk) of(node *RunType) int {
	if node == nil {
		return 0
	}
	if node.Kind == KindRef {
		return walk.steps[node.ID]
	}
	return walk.mockStepsVisitor(node)
}

// longest is the level above the parts, all of them needed.
func (walk *mockStepsWalk) longest(parts []*RunType) int {
	most := 0
	for _, part := range parts {
		most = max(most, walk.of(part))
	}
	return min(most+1, MockNeverEnds)
}

//mion:visitor TestMockSteps_EveryKindHasARow
func (walk *mockStepsWalk) mockStepsVisitor(node *RunType) int {
	switch node.Kind {
	case KindNever:
		return MockNeverEnds
	case KindUnion:
		least := MockNeverEnds
		for _, arm := range MockArms(node, walk.noValue, walk.resolve) {
			least = min(least, walk.of(arm))
		}
		return least
	case KindProperty, KindPropertySignature, KindTupleMember, KindParameter:
		if node.Optional || slices.Contains(node.Flags, "rest") {
			return 0
		}
		return walk.of(node.Child)
	case KindArray, KindTuple, KindObjectLiteral, KindIntersection, KindClass:
		return walk.longest(walk.needed(node))
	case KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindSymbol, KindBigInt,
		KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindMethod, KindFunction,
		KindTypeParameter, KindEnum, KindEnumMember, KindRest, KindIndexSignature, KindMethodSignature, KindInfer,
		KindCallSignature, KindPromise, KindRef:
		return 0
	}
	panic("unreachable")
}

func (walk *mockStepsWalk) resolve(ref *RunType) *RunType { return ResolveRef(ref, walk.nodes) }

// MockArms are the arms a union mock picks from. Their order and count set the seeded values.
// A union whose data arms all have no value keeps those: its mock throws what they throw.
func MockArms(union *RunType, noValue map[string]bool, resolve func(*RunType) *RunType) []*RunType {
	data := slices.DeleteFunc(slices.Clone(union.Children), func(ref *RunType) bool {
		arm := resolve(ref)
		return arm == nil || ValueNonData(arm, resolve) != Data
	})
	arms := slices.DeleteFunc(slices.Clone(data), func(ref *RunType) bool { return noValue[resolve(ref).ID] })
	if len(arms) == 0 {
		return data
	}
	return arms
}

// MockLeavesOut: the value holds no data. A `never` is no such value, it says that what holds it cannot exist.
func MockLeavesOut(value *RunType, resolve func(*RunType) *RunType) bool {
	class := ValueNonData(value, resolve)
	return class != Data && class != NonDataNever
}

// MockDrops: a mock has no key for the member, the way every family drops it.
func MockDrops(member *RunType, resolve func(*RunType) *RunType) bool {
	return member.IsStatic || mockDropsVisitor(member, resolve)
}

//mion:visitor TestMockDrops_EveryKindHasARow
func mockDropsVisitor(member *RunType, resolve func(*RunType) *RunType) bool {
	switch member.Kind {
	case KindFunction, KindMethod, KindMethodSignature, KindCallSignature:
		return true
	case KindIndexSignature:
		return NonDataOf(resolve(member.Index), resolve) == NonDataSymbol || MockLeavesOut(member.Child, resolve)
	case KindProperty, KindPropertySignature:
		return IsSymbolKeyedName(member.Name) || IsUnsafePropertyName(member.Name) || MockLeavesOut(member.Child, resolve)
	case KindNever, KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindSymbol, KindBigInt,
		KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindParameter, KindPromise, KindClass,
		KindTypeParameter, KindEnum, KindUnion, KindIntersection, KindArray, KindTuple, KindTupleMember, KindEnumMember,
		KindRest, KindObjectLiteral, KindInfer, KindRef:
		return false
	}
	panic("unreachable")
}

// needed leaves out what a record needs for `minProperties`.
func (walk *mockStepsWalk) needed(node *RunType) []*RunType {
	parts := slices.DeleteFunc(slices.Clone(node.Children), func(ref *RunType) bool {
		member := ResolveRef(ref, walk.nodes)
		return member != nil && MockDrops(member, walk.resolve)
	})
	for _, check := range node.Contains {
		if check.Min > 0 {
			parts = append(parts, check.Child)
		}
	}
	if node.FormatAnnotation != nil {
		if minItems, _ := node.FormatAnnotation.Params["minItems"].(float64); minItems > 0 {
			parts = append(append(parts, node.Child), node.Arguments...)
		}
	}
	return parts
}
