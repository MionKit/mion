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

func TestGuard_OnlyTheGuardedBlockItself(t *testing.T) {
	block := Guarded("Array.isArray(v)", Text("a;"))
	if guard := block.Guard(); guard != "Array.isArray(v)" || block.Src() != "if (Array.isArray(v)) {a;}" {
		t.Fatalf("Guarded = %q, guard %q", block.Src(), guard)
	}
	if node := Wrap("", block, ""); node.Guard() != "Array.isArray(v)" {
		t.Errorf("an empty wrap is the block, got guard %q", node.Guard())
	}
	for _, node := range []*Node{Wrap("", block, ";"), Wrap("x;", block, "")} {
		if guard := node.Guard(); guard != "" {
			t.Errorf("%q is more than the block, got guard %q", node.Src(), guard)
		}
	}
	if guard := Guarded("g", nil).Guard(); guard != "g" {
		t.Errorf("an empty body keeps its guard: got %q", guard)
	}
}

func TestReturnTrueBlock_KeepsItsHead(t *testing.T) {
	head := Guarded("g", Text("a;"))
	block := ReturnTrueBlock(head)
	if block.Head() != head || block.Src() != "if (g) {a;}return true" {
		t.Fatalf("ReturnTrueBlock = %q, head %v", block.Src(), block.Head())
	}
	if guard := block.Guard(); guard != "" {
		t.Errorf("the block is more than its head's guarded block, got guard %q", guard)
	}
}

// A child read while building is not walked again, and the children no one read keep no print of their own.
func TestSrc_KeepsOnlyThePrintsAskedFor(t *testing.T) {
	read, unread := Wrap("(", Text("a"), ")"), Wrap("[", Text("b"), "]")
	line := Const("k", unread)
	if read.Src() != "(a)" {
		t.Fatalf("read child printed %q", read.Src())
	}
	root := Join([]*Node{read, line.Node(), line.Reference()}, ";")
	if got := root.Src(); got != "(a);const k = [b];k" {
		t.Errorf("root printed %q", got)
	}
	if read.Kept() != "(a)" || unread.Kept() != "" || line.Node().Kept() != "" {
		t.Errorf("kept prints: read %q, unread %q, line %q; want only the read one", read.Kept(), unread.Kept(), line.Node().Kept())
	}
}

// The first-print hook makes every node keep its print; the text must not depend on it.
func TestSrc_SameTextWithAndWithoutTheHook(t *testing.T) {
	build := func() *Node {
		pair := LetPair("cs", "cs_ep", Text("-1"))
		return Join([]*Node{pair.Node(), Wrap("f(", pair.Second(), ")"), Wrap("if (x) {", Text("y"), "}")}, ";\n")
	}
	plain := build().Src()
	printed := 0
	FirstPrintHook = func(_ *Node, print func() string) string {
		printed++
		return print()
	}
	defer func() { FirstPrintHook = nil }()
	if hooked := build().Src(); hooked != plain || printed != 4 {
		t.Errorf("hooked print %q after %d first prints, want %q after 4", hooked, printed, plain)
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
