package typefunctions

import (
	"slices"
	"testing"
)

func TestTextNode_EmptyIsNoNode(t *testing.T) {
	if node := textNode(""); node != nil {
		t.Fatalf("textNode(\"\") = %+v, want nil", node)
	}
	if got := textNode("v === null").Src(); got != "v === null" {
		t.Fatalf("textNode Src = %q", got)
	}
}

func TestCodeNode_NilPrintsEmpty(t *testing.T) {
	var node *codeNode
	if got := node.Src(); got != "" {
		t.Fatalf("nil Src = %q, want empty", got)
	}
	if node.Children() != nil {
		t.Fatal("nil node lists children")
	}
}

func TestGlue_PrintsOnceAndKeeps(t *testing.T) {
	child := textNode("x")
	calls := 0
	node := glue(func() string { calls++; return "(" + child.Src() + ")" }, child)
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
	first, second := textNode("a"), textNode("b")
	node := glue(func() string { return first.Src() + " && " + second.Src() }, first, second)
	if !slices.Equal(node.Children(), []*codeNode{first, second}) {
		t.Fatalf("children = %v, want [first second]", node.Children())
	}
}

func TestRTCode_ReadersOnBothForms(t *testing.T) {
	text := RTCode{Code: "a", Type: CodeE}
	node := RTCode{Node: textNode("b"), Type: CodeE}
	empty := RTCode{Type: CodeE}
	if text.Src() != "a" || node.Src() != "b" || empty.Src() != "" {
		t.Fatalf("Src = %q / %q / %q", text.Src(), node.Src(), empty.Src())
	}
	if text.IsEmpty() || node.IsEmpty() || !empty.IsEmpty() {
		t.Fatal("IsEmpty must be true only with no node and no text")
	}
	if text.AsNode().Src() != "a" || node.AsNode() != node.Node || empty.AsNode() != nil {
		t.Fatal("AsNode must wrap text, pass a node through and give nil for empty")
	}
}

func TestRTCode_IsEmptyDoesNotPrint(t *testing.T) {
	printed := false
	code := RTCode{Node: glue(func() string { printed = true; return "x" })}
	if code.IsEmpty() || printed {
		t.Fatalf("IsEmpty = %v, printed = %v: a node is never empty and is not printed to decide", code.IsEmpty(), printed)
	}
}
