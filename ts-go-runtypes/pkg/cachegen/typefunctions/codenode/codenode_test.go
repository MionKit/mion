package codenode

import (
	"slices"
	"testing"
)

func TestText_EmptyIsNoNode(t *testing.T) {
	if node := Text(""); node != nil {
		t.Fatalf("Text(\"\") = %+v, want nil", node)
	}
	if got := Text("v === null").Src(); got != "v === null" {
		t.Fatalf("Text Src = %q", got)
	}
}

func TestNode_NilPrintsEmpty(t *testing.T) {
	var node *Node
	if got := node.Src(); got != "" {
		t.Fatalf("nil Src = %q, want empty", got)
	}
	if node.Children() != nil {
		t.Fatal("nil node lists children")
	}
}

func TestGlue_PrintsOnceAndKeeps(t *testing.T) {
	child := Text("x")
	calls := 0
	node := Glue(func() string { calls++; return "(" + child.Src() + ")" }, child)
	for range 3 {
		if got := node.Src(); got != "(x)" {
			t.Fatalf("Src = %q, want (x)", got)
		}
	}
	if calls != 1 {
		t.Fatalf("print ran %d times, want 1", calls)
	}
}

func TestGlue_ListsChildrenInOrder(t *testing.T) {
	first, second := Text("a"), Text("b")
	node := Glue(func() string { return first.Src() + " && " + second.Src() }, first, second)
	if !slices.Equal(node.Children(), []*Node{first, second}) {
		t.Fatalf("children = %v, want [first second]", node.Children())
	}
}
