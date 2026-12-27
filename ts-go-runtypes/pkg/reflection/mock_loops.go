package reflection

import "github.com/mionkit/mion/ts-go-runtypes/pkg/loops"

// MockLoopIDs says for every node a mock of root can reach whether a mock of that node reaches it again.
// The answers hold for any other root too: a loop's nodes all reach each other.
// Twin of the mock walker's `isRecursive` (packages/run-types/src/mocking/recursion.ts): a node they disagree on mocks another value.
func MockLoopIDs(root *RunType, resolve func(ref *RunType) *RunType) map[string]bool {
	var nodes []*RunType
	var adjacency [][]int
	known := map[string]int{}
	add := func(node *RunType) (index int, ok bool) {
		if node != nil && node.Kind == KindRef {
			node = resolve(node)
		}
		if node == nil || node.IsStatic {
			return 0, false
		}
		if index, seen := known[node.ID]; seen && node.ID != "" {
			return index, true
		}
		known[node.ID] = len(nodes)
		nodes = append(nodes, node)
		return len(nodes) - 1, true
	}
	add(root)
	pointsAtItself := map[int]bool{}
	for from := 0; from < len(nodes); from++ {
		var edges []int
		nodes[from].eachMockedSlot(func(slot *RunType) {
			if to, ok := add(slot); ok {
				edges = append(edges, to)
				pointsAtItself[from] = pointsAtItself[from] || to == from
			}
		})
		adjacency = append(adjacency, edges)
	}
	answers := make(map[string]bool, len(nodes))
	for _, group := range loops.Find(adjacency) {
		for _, index := range group {
			answers[nodes[index].ID] = len(group) > 1 || pointsAtItself[index]
		}
	}
	return answers
}
