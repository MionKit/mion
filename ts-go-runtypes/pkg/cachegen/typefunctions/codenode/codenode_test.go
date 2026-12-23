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

func TestGlue_ListsChildrenInOrder(t *testing.T) {
	first, second := Text("a"), Text("b")
	node := Code(first, " && ", second)
	if node.Src() != "a && b" || !slices.Equal(node.Children(), []*Node{first, second}) {
		t.Fatalf("%q lists %v, want [first second]", node.Src(), node.Children())
	}
}

func TestEnd_FromTheLastByteOfATextNode(t *testing.T) {
	for text, want := range map[string]End{"a;": EndSemicolon, "{a}": EndBrace, "a": EndOther} {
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
	input := Argument("v")
	for _, row := range []struct {
		name string
		node *Node
		want Value
	}{
		{"nil", none, ValueEmpty},
		{"Text true", Text("true"), ValueNone},
		{"True", True(), ValueTrue},
		{"False", False(), ValueFalse},
		{"an accessor", input.Member("a", true).Node(), ValueNone},
		{"Return True", Return(True(), input), ValueReturnsTrue},
		{"Return the input", Return(input.Node(), input), ValueReturnsInput},
		{"Return another accessor", Return(input.Member("a", true).Node(), input), ValueNone},
		{"ReturnTrueBlock, no head", ReturnTrueBlock(nil), ValueReturnsTrue},
		{"ReturnTrueBlock with a head", ReturnTrueBlock(Text("a;")), ValueNone},
	} {
		if got := row.node.Value(); got != row.want {
			t.Errorf("%s: Value() = %d, want %d", row.name, got, row.want)
		}
	}
}

func TestDone_ANodePrintingOnlyItsChildIsTheChild(t *testing.T) {
	child := Argument("v").Node()
	if node := Wrap("", child, ""); node != child {
		t.Fatalf("an empty wrap built a new node %q; the child's facts would be lost", node.Src())
	}
}

func TestGuard_OnlyTheGuardedBlockItself(t *testing.T) {
	condition := Wrap("Array.isArray(", Argument("v").Node(), ")")
	block := Guarded(condition, Text("a;"))
	if block.Guard() != condition || block.Src() != "if (Array.isArray(v)) {a;}" {
		t.Fatalf("Guarded = %q, guard %q", block.Src(), block.Guard().Src())
	}
	if head := block.Head(); head != nil {
		t.Errorf("a guarded block has the head %q", head.Src())
	}
	if node := Wrap("", block, ""); node.Guard() != condition {
		t.Errorf("an empty wrap is the block, got guard %q", node.Guard().Src())
	}
	for _, node := range []*Node{Wrap("", block, ";"), Wrap("x;", block, "")} {
		if guard := node.Guard(); guard != nil {
			t.Errorf("%q is more than the block, got guard %q", node.Src(), guard.Src())
		}
	}
	if guard := Guarded(condition, nil).Guard(); guard != condition {
		t.Errorf("an empty body keeps its guard: got %q", guard.Src())
	}
}

// Two conditions built apart answer without a print; the same print from other pieces does not count.
func TestSameBuild_ComparesPieces(t *testing.T) {
	arrayTest := func(accessor *Accessor) *Node {
		return Code("Array.isArray(", accessor, ") && !(", Wrap("", accessor.Node(), ".length < 2"), ")")
	}
	one, other := arrayTest(Argument("v").Member("a", true)), arrayTest(Argument("v").Member("a", true))
	if !SameBuild(one, other) {
		t.Error("two conditions built alike must compare equal")
	}
	for name, different := range map[string]*Node{
		"another accessor": arrayTest(Argument("v").Member("b", true)),
		"no node":          nil,
		"plain text":       Text("Array.isArray(v.a) && !(v.a.length < 2)"),
		"a longer tail":    Code("Array.isArray(", Argument("v").Member("a", true), ") && !(", Wrap("", Argument("v.a").Node(), ".length < 2"), ") "),
	} {
		if SameBuild(one, different) {
			t.Errorf("%s: compared equal", name)
		}
	}
}

func TestReturnTrueBlock_KeepsItsHead(t *testing.T) {
	head := Guarded(Text("g"), Text("a;"))
	block := ReturnTrueBlock(head)
	if block.Head() != head || block.Src() != "if (g) {a;}return true" {
		t.Fatalf("ReturnTrueBlock = %q, head %v", block.Src(), block.Head())
	}
	if guard := block.Guard(); guard != nil {
		t.Errorf("the block is more than its head's guarded block, got guard %q", guard.Src())
	}
}

// A print is made anew each time, in one allocation; a path leaf's text is the one print a node keeps.
func TestPrintAs_KeepsNoPrint(t *testing.T) {
	root := Code("if (x) {", Cast(Text("y"), WordType("T"), 0), ";f(", Argument("v").As(WordType("T"), 0), ")}")
	var printed string
	for _, row := range []struct {
		mode Mode
		want string
	}{{JS, "if (x) {y;f(v)}"}, {TS, "if (x) {y as T;f(v as T)}"}} {
		if allocs := testing.AllocsPerRun(100, func() { printed, _ = PrintAs(root, row.mode) }); allocs != 1 || printed != row.want {
			t.Errorf("mode %d prints %q in %v allocations, want %q in 1", row.mode, printed, allocs, row.want)
		}
	}
	if again := root.Src(); again != "if (x) {y;f(v)}" || root.text != "" {
		t.Errorf("printed %q again, and the root kept %q", again, root.text)
	}
}

func TestWrap_IsOneAllocation(t *testing.T) {
	child := Text("x")
	var kept *Node
	if allocs := testing.AllocsPerRun(100, func() { kept = Wrap("(", child, ")") }); allocs != 1 {
		t.Errorf("Wrap allocates %v times, want 1", allocs)
	}
	if kept.Src() != "(x)" || len(kept.Children()) != 1 || kept.Children()[0] != child {
		t.Errorf("Wrap printed %q with children %v", kept.Src(), kept.Children())
	}
}

func TestBuilder_CopiesOnlyJoinedText(t *testing.T) {
	child := Text("x")
	var kept *Node
	build := func(before ...string) float64 {
		return testing.AllocsPerRun(100, func() {
			var builder Builder
			builder.Text(before...)
			builder.Node(child)
			builder.Text(")")
			kept = builder.Done()
		})
	}
	// The pieces and the node; joining the text is the third.
	if one, two := build("if ("), build("if ", "("); one != 2 || two != 3 {
		t.Errorf("one part allocates %v times and two parts %v, want 2 and 3", one, two)
	}
	if kept.Src() != "if (x)" {
		t.Errorf("Builder printed %q", kept.Src())
	}
}
