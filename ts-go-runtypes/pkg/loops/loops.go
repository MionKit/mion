// Package loops finds the loops of a directed graph.
package loops

// Find groups the nodes that reach each other (Tarjan): adjacency holds the nodes each node points at, and a group comes
// after every group it points at. Iterative on purpose: the recursion depth would follow the input's length.
func Find(adjacency [][]int) [][]int {
	count := len(adjacency)
	index := make([]int, count)
	low := make([]int, count)
	onStack := make([]bool, count)
	for node := range index {
		index[node] = -1
	}
	var stack []int
	var components [][]int
	next := 0

	type frame struct {
		node int
		edge int
	}
	for root := 0; root < count; root++ {
		if index[root] != -1 {
			continue
		}
		callStack := []frame{{root, 0}}
		index[root], low[root] = next, next
		next++
		stack = append(stack, root)
		onStack[root] = true
		for len(callStack) > 0 {
			top := &callStack[len(callStack)-1]
			if top.edge < len(adjacency[top.node]) {
				child := adjacency[top.node][top.edge]
				top.edge++
				if index[child] == -1 {
					index[child], low[child] = next, next
					next++
					stack = append(stack, child)
					onStack[child] = true
					callStack = append(callStack, frame{child, 0})
					continue
				}
				if onStack[child] && index[child] < low[top.node] {
					low[top.node] = index[child]
				}
				continue
			}
			node := top.node
			callStack = callStack[:len(callStack)-1]
			if len(callStack) > 0 {
				parent := callStack[len(callStack)-1].node
				if low[node] < low[parent] {
					low[parent] = low[node]
				}
			}
			if low[node] != index[node] {
				continue
			}
			var component []int
			for {
				member := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[member] = false
				component = append(component, member)
				if member == node {
					break
				}
			}
			components = append(components, component)
		}
	}
	return components
}
