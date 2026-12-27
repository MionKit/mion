package reflection

import (
	"math"
	"slices"
)

// MockNeverEnds is the MockSteps answer of a type whose every value holds another of its own type, or that has no value.
const MockNeverEnds = math.MaxInt32

// MockSteps counts the levels of the smallest value of every node; a union past `maxMockRecursion` takes the arm with the fewest.
// Must agree with the walker's `mockSteps` (packages/run-types/src/mocking/recursion.ts), or their values differ.
func MockSteps(nodes map[string]*RunType) map[string]int {
	walk := &mockStepsWalk{nodes: nodes, steps: make(map[string]int, len(nodes))}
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
		for _, arm := range node.Children {
			if resolved := ResolveRef(arm, walk.nodes); resolved != nil && !resolved.NotSupported {
				least = min(least, walk.of(arm))
			}
		}
		return least
	case KindProperty, KindPropertySignature, KindTupleMember, KindParameter:
		if node.Optional || slices.Contains(node.Flags, "rest") {
			return 0
		}
		return walk.of(node.Child)
	case KindPromise:
		return walk.longest([]*RunType{node.Child})
	case KindArray, KindTuple, KindObjectLiteral, KindIntersection, KindClass:
		return walk.longest(walk.needed(node))
	case KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindSymbol, KindBigInt,
		KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindMethod, KindFunction,
		KindTypeParameter, KindEnum, KindEnumMember, KindRest, KindIndexSignature, KindMethodSignature, KindInfer,
		KindCallSignature, KindRef:
		return 0
	}
	panic("unreachable")
}

// needed lists what every value of an object or a collection holds, not what a record needs for `minProperties`.
func (walk *mockStepsWalk) needed(node *RunType) []*RunType {
	parts := slices.DeleteFunc(slices.Clone(node.Children), func(ref *RunType) bool {
		member := ResolveRef(ref, walk.nodes)
		return member != nil && member.IsStatic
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
