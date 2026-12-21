package codenode

import (
	"slices"
	"testing"
	"unsafe"
)

func TestNode_StaysInThe48ByteSizeClass(t *testing.T) {
	if size := unsafe.Sizeof(Node{}); size != 48 {
		t.Fatalf("Node is %d bytes, want 48", size)
	}
}

func TestConst_PrintsTheLineAndItsName(t *testing.T) {
	value := Text(`new RegExp("a")`)
	declaration := Const("re0", value)
	if got := declaration.Node().Src(); got != `const re0 = new RegExp("a")` {
		t.Errorf("line = %q", got)
	}
	reference := declaration.Reference()
	if reference.Src() != "re0" || reference.Declaration() != declaration {
		t.Errorf("reference prints %q and names %p, want re0 and %p", reference.Src(), reference.Declaration(), declaration)
	}
	if !slices.Equal(declaration.Node().Children(), []*Node{value}) || reference.Children() != nil {
		t.Error("the line lists its value alone, the reference lists nothing")
	}
	if declaration.Second() != nil {
		t.Error("a const has no second name")
	}
}

func TestLetPair_EachReferencePrintsItsOwnName(t *testing.T) {
	declaration := LetPair("cs_x", "cs_x_ep", Text("-1"))
	if got := declaration.Node().Src(); got != "let cs_x, cs_x_ep = -1" {
		t.Errorf("line = %q", got)
	}
	if first, second := declaration.Reference(), declaration.Second(); first.Src() != "cs_x" || second.Src() != "cs_x_ep" ||
		first.Declaration() != declaration || second.Declaration() != declaration {
		t.Errorf("references print %q and %q", first.Src(), second.Src())
	}
}

func TestConst_EndFactIsItsValues(t *testing.T) {
	if got := Const("fn", Text("function(){}")).Node().End(); got != EndBrace {
		t.Errorf("end = %d, want brace", got)
	}
}

func TestReached_KeepsWhatTheBodyUsesInTheirOrder(t *testing.T) {
	lookup := Const("val_x", Text("utl.getRT('val_x')"))
	unused := Const("k_x", Text("['a']"))
	helper := Const("ctxFn0", Wrap("function(v){return ", lookup.Reference(), ".fn(v)}"))
	declared := []*Declaration{lookup, unused, helper}
	for range 2 {
		if got := Reached(declared, Wrap("return ", helper.Reference(), "(v)")); !slices.Equal(got, []*Declaration{lookup, helper}) {
			t.Fatalf("reached = %v, want the lookup and the helper", got)
		}
	}
	if got := Reached(declared, Text("return 'val_x'"), nil); len(got) != 0 {
		t.Fatalf("a string spelling a name reached %v", got)
	}
}

// A function that calls itself, or a subtree under many parents, must not send the walk round again.
func TestReached_WalksASharedSubtreeOnce(t *testing.T) {
	declaration := Const("fn", Text("1"))
	shared := Wrap("(", declaration.Reference(), ")")
	for range 64 {
		shared = Join([]*Node{shared, shared}, "+")
	}
	if got := Reached([]*Declaration{declaration}, shared); len(got) != 1 {
		t.Fatalf("reached = %v", got)
	}
}

func TestReached_PanicsOnAnotherFunctionsDeclaration(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for a reference to a declaration that is not listed")
		}
	}()
	Reached(nil, Const("re0", Text("1")).Reference())
}

// kindRows says where each kind leads: a new kind fails the test until markVisitor and this table know it.
var kindRows = map[Kind]func(declaration *Declaration) *Node{
	KindText:        func(*Declaration) *Node { return Text("x") },
	KindGlue:        func(declaration *Declaration) *Node { return Wrap("(", declaration.Reference(), ")") },
	KindDeclaration: func(declaration *Declaration) *Node { return declaration.Node() },
	KindReference:   func(declaration *Declaration) *Node { return declaration.Reference() },
}

func TestMarkVisitor_KnowsEveryKind(t *testing.T) {
	for kind := range kindCount {
		build, ok := kindRows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		declaration := Const("name", Text("1"))
		node := build(declaration)
		if node.kind != kind {
			t.Errorf("row %d builds kind %d", kind, node.kind)
		}
		want := 1
		if kind == KindText {
			want = 0
		}
		if got := len(Reached([]*Declaration{declaration}, node)); got != want {
			t.Errorf("kind %d reaches %d declarations, want %d", kind, got, want)
		}
	}
}

func TestJoin_SkipsMissingParts(t *testing.T) {
	first, last := Text("a"), Text("b")
	joined := Join([]*Node{nil, first, nil, last}, " && ")
	if joined.Src() != "a && b" || !slices.Equal(joined.Children(), []*Node{first, last}) {
		t.Errorf("join = %q", joined.Src())
	}
	if Join([]*Node{nil}, ",") != nil || Join([]*Node{first}, ",") != first {
		t.Error("no part is no node, one part is that node")
	}
}
