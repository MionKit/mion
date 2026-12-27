package reflection

import "github.com/mionkit/mion/ts-go-runtypes/pkg/loops"

// MockLoopIDs says for every node root reaches whether a mock of that node reaches it again.
// The answers hold for any other root too: a loop's nodes all reach each other.
// Must agree with the walker's `isRecursive` (packages/run-types/src/mocking/recursion.ts), or their values differ.
func MockLoopIDs(root *RunType, resolve func(ref *RunType) *RunType) map[string]bool {
	var nodes []*RunType
	indexOf := map[string]int{}
	WalkGraphResolved(root, resolve, func(node *RunType) WalkAction {
		indexOf[node.ID] = len(nodes)
		nodes = append(nodes, node)
		return WalkContinue
	})
	adjacency := make([][]int, len(nodes))
	pointsAtItself := map[int]bool{}
	for from, node := range nodes {
		node.eachMockedSlot(func(slot *RunType) {
			if to, ok := indexOf[slot.ID]; ok && !nodes[to].IsStatic {
				adjacency[from] = append(adjacency[from], to)
				pointsAtItself[from] = pointsAtItself[from] || to == from
			}
		})
	}
	answers := make(map[string]bool, len(nodes))
	for _, group := range loops.Find(adjacency) {
		for _, index := range group {
			answers[nodes[index].ID] = len(group) > 1 || pointsAtItself[index]
		}
	}
	return answers
}

// MockReaches: a mock of root holds a node that matches, root included.
func MockReaches(root *RunType, resolve func(ref *RunType) *RunType, matches func(node *RunType) bool) bool {
	pending := []*RunType{root}
	seen := map[string]bool{}
	for len(pending) > 0 {
		node := resolve(pending[len(pending)-1])
		pending = pending[:len(pending)-1]
		if node == nil || seen[node.ID] {
			continue
		}
		if matches(node) {
			return true
		}
		seen[node.ID] = true
		node.eachMockedSlot(func(slot *RunType) {
			if part := resolve(slot); part != nil && !part.IsStatic {
				pending = append(pending, part)
			}
		})
	}
	return false
}
