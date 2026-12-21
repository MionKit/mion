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

func TestEnd_FromTheLastByteOfATextNode(t *testing.T) {
	for text, want := range map[string]End{"a;": EndSemicolon, "{a}": EndBrace, "a": EndOther, "v\x02 as T\x02": EndOther} {
		if got := Text(text).End(); got != want {
			t.Errorf("Text(%q).End() = %d, want %d", text, got, want)
		}
	}
}

func TestEnd_OfAGlueFromItsLastPieceOrItsLastChild(t *testing.T) {
	if got := Wrap("(", Text("a;"), ")").End(); got != EndOther {
		t.Errorf("a glue ending in `)` = %d, want other", got)
	}
	if got := Wrap("x = ", Text("{a}"), "").End(); got != EndBrace {
		t.Errorf("a glue with an empty last piece = %d, want its last child's brace", got)
	}
	var builder Builder
	builder.Node(Text("a"))
	builder.Text(";")
	builder.Node(Text("b;"))
	if got := builder.Done().End(); got != EndSemicolon {
		t.Errorf("a glue ending in its child `b;` = %d, want semicolon", got)
	}
}

func TestValue_SetByConstructorsOnly(t *testing.T) {
	var none *Node
	for _, row := range []struct {
		name string
		node *Node
		want Value
	}{
		{"nil", none, ValueEmpty},
		{"Text true", Text("true"), ValueNone},
		{"True", True(), ValueTrue},
		{"False", False(), ValueFalse},
		{"Identity", Identity("v.a"), ValueIdentity},
		{"Return True", Return(True(), "v"), ValueReturnsTrue},
		{"Return the input", Return(Identity("v"), "v"), ValueReturnsInput},
		{"Return another accessor", Return(Identity("v.a"), "v"), ValueNone},
		{"ReturnTrueBlock, no head", ReturnTrueBlock(nil), ValueReturnsTrue},
		{"ReturnTrueBlock with a head", ReturnTrueBlock(Text("a;")), ValueNone},
		{"Wrap around Identity", Wrap("(", Identity("v"), ")"), ValueNone},
	} {
		if got := row.node.Value(); got != row.want {
			t.Errorf("%s: Value() = %d, want %d", row.name, got, row.want)
		}
	}
	if got := Identity("v.a").Accessor(); got != "v.a" {
		t.Errorf("Identity accessor = %q", got)
	}
	if got := Text("v.a").Accessor(); got != "" {
		t.Errorf("a plain text has no accessor, got %q", got)
	}
}

func TestDone_ANodePrintingOnlyItsChildIsTheChild(t *testing.T) {
	child := Identity("v.a")
	if node := Wrap("", child, ""); node != child {
		t.Fatalf("an empty wrap built a new node %q; the child's facts would be lost", node.Src())
	}
}

func TestLeadGuard_FromGuardedAndThroughAnEmptyFirstPiece(t *testing.T) {
	block := Guarded("Array.isArray(v)", Text("a;"))
	if guard, whole := block.LeadGuard(); guard != "Array.isArray(v)" || !whole || block.Src() != "if (Array.isArray(v)) {a;}" {
		t.Fatalf("Guarded = %q (%q, whole %v)", block.Src(), guard, whole)
	}
	if guard, whole := Wrap("", block, ";").LeadGuard(); guard != "Array.isArray(v)" || whole {
		t.Errorf("an empty first piece keeps the guard, not whole: got (%q, %v)", guard, whole)
	}
	if guard, _ := Wrap("x;", block, "").LeadGuard(); guard != "" {
		t.Errorf("text before the block hides the guard, got %q", guard)
	}
	if guard, whole := Guarded("g", nil).LeadGuard(); guard != "g" || !whole {
		t.Errorf("an empty body keeps its guard: got (%q, %v)", guard, whole)
	}
}

func TestReturnTrueBlock_KeepsItsHead(t *testing.T) {
	head := Guarded("g", Text("a;"))
	block := ReturnTrueBlock(head)
	if block.Head() != head || block.Src() != "if (g) {a;}return true" {
		t.Fatalf("ReturnTrueBlock = %q, head %v", block.Src(), block.Head())
	}
	if guard, whole := block.LeadGuard(); guard != "g" || whole {
		t.Errorf("the block keeps its head's lead guard, not whole: got (%q, %v)", guard, whole)
	}
}
