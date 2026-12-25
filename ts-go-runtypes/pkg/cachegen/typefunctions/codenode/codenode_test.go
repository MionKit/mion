package codenode

import (
	"slices"
	"testing"
)

func TestText_EmptyIsNoNode(t *testing.T) {
	if node := Text(""); node != nil {
		t.Fatalf("Text(\"\") = %+v, want nil", node)
	}
	if got := Text("v===null").Src(); got != "v===null" {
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
	node := Code(first, "&&", second)
	if node.Src() != "a&&b" || !slices.Equal(node.Children(), []*Node{first, second}) {
		t.Fatalf("%q lists %v, want [first second]", node.Src(), node.Children())
	}
}

func TestEnd_FromTheLastByteOfATextNode(t *testing.T) {
	for text, want := range map[string]bool{"a;": true, "{a}": true, "a": false} {
		if got := Text(text).Ended(); got != want {
			t.Errorf("Text(%q).Ended() = %v, want %v", text, got, want)
		}
	}
}

func TestEnd_OfAGlueFromItsLastPieceOrItsLastChild(t *testing.T) {
	if Wrap("(", Text("a;"), ")").Ended() {
		t.Error("a glue ending in `)` counts as ended")
	}
	if !Wrap("x=", Text("{a}"), "").Ended() {
		t.Error("a glue with an empty last piece does not end as its last child, a brace")
	}
	var builder Builder
	builder.Node(Text("a"))
	builder.Text(";")
	builder.Node(Text("b;"))
	if !builder.Done().Ended() {
		t.Error("a glue ending in its child `b;` does not count as ended")
	}
}

func TestPrint_DropsTheFullStopBeforeABrace(t *testing.T) {
	statement, v := Text("a();"), Argument("v")
	nested := Code("b();", Code("if(", v, ")", statement))
	body := func(body *Node) *Node { return Function(FunctionCode{Body: body}) }
	for _, row := range []struct {
		name string
		node *Node
		want string
	}{
		{"a statement", Code("{", statement, "}"), "{a()}"},
		{"a statement before a longer text", Code("{", statement, "}else{", statement, "}"), "{a()}else{a()}"},
		{"a deeper one", Code("{", nested, "}"), "{b();if(v)a()}"},
		{"one closed by its parent's text", Code("{", Code("return ", v, ";"), "}"), "{return v}"},
		{"the last of a list", Code("{", statement, statement, "}"), "{a();a()}"},
		{"a function's", body(nested), "function(){b();if(v)a()}"},
		{"a block", Code("{", Code("{", statement, "}"), "}"), "{{a()}}"},
		{"none", Code("{", v, "}"), "{v}"},
		{"no brace after it", Code(statement, v), "a();v"},
		{"a brace inside the next text", Code(statement, "b={}"), "a();b={}"},
		{"no brace at all", Code("", nested, ""), "b();if(v)a();"},
	} {
		if got := row.node.Src(); got != row.want {
			t.Errorf("%s: printed %q, want %q", row.name, got, row.want)
		}
	}
	if own := OwnPieces(Code("{", statement, "}"), JS); !slices.Equal(own, []string{"{", "}"}) {
		t.Errorf("own pieces = %q", own)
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

func TestReturnTrueBlock_KeepsItsHead(t *testing.T) {
	head := Text("if(g){a}")
	block := ReturnTrueBlock(head)
	if block.Head() != head || block.Src() != "if(g){a}return true" {
		t.Fatalf("ReturnTrueBlock = %q, head %v", block.Src(), block.Head())
	}
}

// A print is one allocation; only a path leaf keeps its print.
func TestPrintAs_KeepsNoPrint(t *testing.T) {
	root := Code("if(x){", Cast(Text("y"), WordType("T"), 0), ";f(", Argument("v").As(WordType("T"), 0), ")}")
	var printed string
	for _, row := range []struct {
		mode Mode
		want string
	}{{JS, "if(x){y;f(v)}"}, {TS, "if(x){y as T;f(v as T)}"}} {
		if allocs := testing.AllocsPerRun(100, func() { printed, _ = PrintAs(root, row.mode) }); allocs != 1 || printed != row.want {
			t.Errorf("mode %d prints %q in %v allocations, want %q in 1", row.mode, printed, allocs, row.want)
		}
	}
	if again := root.Src(); again != "if(x){y;f(v)}" || root.text != "" {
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
	if one, two := build("if("), build("if", "("); one != 2 || two != 3 {
		t.Errorf("one part allocates %v times and two parts %v, want 2 and 3", one, two)
	}
	if kept.Src() != "if(x)" {
		t.Errorf("Builder printed %q", kept.Src())
	}
}

func TestGroup_WritesParenthesesOnce(t *testing.T) {
	v, word := Argument("v"), WordType("any")
	either := Code(v, "||", v)
	for _, row := range []struct {
		name   string
		node   *Node
		js, ts string
		// ungrouped is what a place that needs no parentheses prints, in JS.
		ungrouped string
	}{
		{"an expression", Group(either), "(v||v)", "(v||v)", "v||v"},
		{"a group", Group(Group(either)), "(v||v)", "(v||v)", "v||v"},
		{"parts", Group("typeof ", v, "==='string'"), "(typeof v==='string')", "(typeof v==='string')", "typeof v==='string'"},
		{"a text", Group("a+b"), "(a+b)", "(a+b)", "a+b"},
		{"a read", Group(v.Member("a", true).NonNull(true)), "v.a", "v.a!", "v.a"},
		{"a call", Group(Atom("f(", v, ")")), "f(v)", "f(v)", "f(v)"},
		{"a constant", Group(True()), "true", "true", "true"},
		{"a hoisted name", Group(Const("re0", Text("/a/")).Reference()), "re0", "re0", "re0"},
		{"a cast in parentheses", Group(v.As(word, InParens)), "v", "(v as any)", "v"},
		{"a cast without", Group(v.As(word, 0)), "(v)", "(v as any)", "v"},
		{"an asserted call", Group(NonNull(Atom("f()"))), "f()", "f()!", "f()"},
		{"parentheses that must stay", Group(Atom("(a,b)")), "(a,b)", "(a,b)", "(a,b)"},
		{"a denied call", Not(Atom("f(", v, ")")), "!f(v)", "!f(v)", "!f(v)"},
		{"a denied group", Not(Group(either)), "!(v||v)", "!(v||v)", "!(v||v)"},
		{"a denied group of parts", Not(v, "||", v), "!(v||v)", "!(v||v)", "!(v||v)"},
	} {
		if js, ts := row.node.Src(), printTS(row.node); js != row.js || ts != row.ts {
			t.Errorf("%s prints %q and %q, want %q and %q", row.name, js, ts, row.js, row.ts)
		}
		if got := row.node.Ungrouped().Src(); got != row.ungrouped {
			t.Errorf("%s ungrouped prints %q, want %q", row.name, got, row.ungrouped)
		}
	}
	var none *Node
	if Group(none) != nil || Not(none) != nil || none.Ungrouped() != nil {
		t.Error("no node is no group")
	}
	if Group(either).Ungrouped() != either {
		t.Error("a group lost its inner node")
	}
}

// An atom of one node is that node: marking it would drop parentheses wherever else it is used.
func TestAtom_NeverMarksANodeItWasHanded(t *testing.T) {
	either := Code(Text("a"), "||", Text("b"))
	if got := Group(Atom(either)).Src(); got != "(a||b)" {
		t.Errorf("a group of a handed node = %q, want (a || b)", got)
	}
}

func TestReturn_WritesNoParentheses(t *testing.T) {
	if got := Return(Group("a||b"), nil).Src(); got != "return a||b" {
		t.Errorf("Return of a group = %q", got)
	}
}
