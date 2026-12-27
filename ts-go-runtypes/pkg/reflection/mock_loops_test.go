package reflection

import (
	"maps"
	"slices"
	"testing"
)

func loopNode(id string, change func(node *RunType)) *RunType {
	node := &RunType{ID: id, Kind: KindObjectLiteral}
	if change != nil {
		change(node)
	}
	return node
}

func childOf(id string) func(node *RunType) { return func(node *RunType) { node.Child = NewRef(id) } }

func childrenOf(ids ...string) func(node *RunType) {
	return func(node *RunType) {
		for _, id := range ids {
			node.Children = append(node.Children, NewRef(id))
		}
	}
}

func TestMockLoopIDs(t *testing.T) {
	static := loopNode("static", childOf("root"))
	static.IsStatic = true
	for name, row := range map[string]struct {
		nodes  []*RunType
		onLoop []string
	}{
		"T[]":                        {[]*RunType{loopNode("root", childOf("root"))}, []string{"root"}},
		"an object through a member": {[]*RunType{loopNode("root", childrenOf("next")), loopNode("next", childOf("root"))}, []string{"next", "root"}},
		"a pair": {[]*RunType{loopNode("root", childrenOf("b", "end")), loopNode("b", childOf("root")), loopNode("end", nil)},
			[]string{"b", "root"}},
		"a parent of a loop": {[]*RunType{loopNode("root", childOf("loop")), loopNode("loop", childOf("loop"))}, []string{"loop"}},
		"two loops with a shared type": {[]*RunType{loopNode("root", childrenOf("a", "shared")), loopNode("a", childrenOf("root", "shared")),
			loopNode("shared", childOf("shared"))}, []string{"a", "root", "shared"}},
		"no loop, one type twice": {[]*RunType{loopNode("root", childrenOf("a", "b")), loopNode("a", childOf("end")), loopNode("b", childOf("end")), loopNode("end", nil)}, nil},
		"a static member":         {[]*RunType{loopNode("root", childrenOf("static")), static}, nil},
		"a function result": {[]*RunType{loopNode("root", func(node *RunType) {
			node.Return, node.Parameters = NewRef("root"), []*RunType{NewRef("root")}
		})}, nil},
		"a Map value":     {[]*RunType{loopNode("root", func(node *RunType) { node.Arguments = []*RunType{NewRef("root")} })}, []string{"root"}},
		"a type argument": {[]*RunType{loopNode("root", func(node *RunType) { node.TypeArguments = []*RunType{NewRef("root")} })}, nil},
		"a parent type": {[]*RunType{loopNode("root", func(node *RunType) {
			node.Extends, node.Implements = []*RunType{NewRef("root")}, []*RunType{NewRef("root")}
		})}, nil},
	} {
		table := map[string]*RunType{}
		for _, node := range row.nodes {
			table[node.ID] = node
		}
		resolve := func(ref *RunType) *RunType { return table[ref.ID] }
		// Asked from any node, the ones it reaches get the same answer.
		for _, from := range row.nodes {
			for id, got := range MockLoopIDs(from, resolve) {
				if want := slices.Contains(row.onLoop, id); got != want {
					t.Errorf("%s, asked from %s: %s on a loop = %v, want %v", name, from.ID, id, got, want)
				}
			}
		}
		if answers := MockLoopIDs(row.nodes[0], resolve); len(answers) != len(row.nodes) {
			t.Errorf("%s: answers for %v only", name, slices.Sorted(maps.Keys(answers)))
		}
	}
}
