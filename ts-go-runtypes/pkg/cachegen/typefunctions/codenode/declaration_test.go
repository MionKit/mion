package codenode

import (
	"cmp"
	"slices"
	"testing"
	"unsafe"
)

func TestNode_StaysInItsSizeClass(t *testing.T) {
	if size := unsafe.Sizeof(Node{}); size != 48 {
		t.Errorf("Node is %d bytes, want 48", size)
	}
	if size := unsafe.Sizeof(rareFacts{}); size != 24 {
		t.Errorf("rareFacts is %d bytes, want 24", size)
	}
	if size := unsafe.Sizeof(TSType{}); size != 56 {
		t.Errorf("TSType is %d bytes, want 56", size)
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

func TestTyped_TypesTheFirstNameAlone(t *testing.T) {
	held := NameType(TypeName{ValueType, "ab"})
	for _, row := range []struct {
		line     *Declaration
		js, ts   string
		spelling []TypeName
	}{
		{Const("cyP", Text("{}")).Typed(held), "const cyP = {}", "const cyP: T_ab = {}", []TypeName{{ValueType, "ab"}}},
		{LetPair("cs", "cs_ep", Text("-1")).Typed(WordType("any")), "let cs, cs_ep = -1", "let cs: any, cs_ep = -1", nil},
		{Const("cyP", Text("{}")).Typed(nil), "const cyP = {}", "const cyP = {}", nil},
	} {
		js, _ := PrintAs(row.line.Node(), JS)
		ts, names := PrintAs(row.line.Node(), TS)
		if js != row.js || ts != row.ts {
			t.Errorf("printed %q and %q, want %q and %q", js, ts, row.js, row.ts)
		}
		if !slices.Equal(names, row.spelling) {
			t.Errorf("%s names %v, want %v", ts, names, row.spelling)
		}
		if use, _ := PrintAs(row.line.Reference(), TS); use != row.line.Name() {
			t.Errorf("a use prints %q, want %q", use, row.line.Name())
		}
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

type kindRow struct {
	build func(declaration *Declaration) *Node
	// text is the JS print; ts is the TypeScript one where it differs.
	text, ts string
	children int
	reaches  int
	// readsLocal is ReadsLocal's answer for el0; pathLocals and calls are what pathReads collects.
	readsLocal bool
	pathLocals []string
	calls      int
	// names is what a TypeScript print names.
	names []TypeName
}

// kindRows: a new kind fails the test until every walk and this table know it.
var kindRows = map[Kind]kindRow{
	KindText:        {build: func(*Declaration) *Node { return Text("x") }, text: "x"},
	KindGlue:        {build: func(declaration *Declaration) *Node { return Wrap("(", declaration.Reference(), ")") }, text: "(name)", children: 1, reaches: 1, calls: 1},
	KindDeclaration: {build: func(declaration *Declaration) *Node { return declaration.Node() }, text: "const name = 1", children: 1, reaches: 1},
	KindReference:   {build: func(declaration *Declaration) *Node { return declaration.Reference() }, text: "name", reaches: 1, calls: 1},
	KindAccessor:    {build: func(*Declaration) *Node { return Element("el0", nil).Member("a", true).Node() }, text: "el0.a", readsLocal: true},
	KindPath:        {build: func(*Declaration) *Node { return Path(Argument("v").Index(Counter("i0", 0))) }, text: "'$['+i0+']'", pathLocals: []string{"i0"}},
	KindTypeName:    {build: func(*Declaration) *Node { return Named(TypeName{WireType, "ab"}) }, text: "W_ab", names: []TypeName{{WireType, "ab"}}},
	KindAnnotation: {build: func(*Declaration) *Node { return Annotation(typeA, true) },
		ts: "?: T_a", names: []TypeName{{ValueType, "a"}}},
	KindCast: {build: func(declaration *Declaration) *Node {
		return Cast(readsEverything(declaration), typeA, InParens|ThroughUnknown)
	},
		text: "name(el0,'$['+i0+']')", ts: "(name(el0,'$['+i0+']') as unknown as T_a)",
		children: 1, reaches: 1, readsLocal: true, pathLocals: []string{"i0"}, calls: 1, names: []TypeName{{ValueType, "a"}}},
	KindNonNull: {build: func(declaration *Declaration) *Node { return NonNull(readsEverything(declaration)) },
		text: "name(el0,'$['+i0+']')", ts: "name(el0,'$['+i0+']')!",
		children: 1, reaches: 1, readsLocal: true, pathLocals: []string{"i0"}, calls: 1},
	KindUnread: {build: func(declaration *Declaration) *Node { return Unread(readsEverything(declaration)) },
		text: "name(el0,'$['+i0+']')", ts: "_name(el0,'$['+i0+']')",
		children: 1, reaches: 1, readsLocal: true, pathLocals: []string{"i0"}, calls: 1},
	KindTypeArguments: {build: func(*Declaration) *Node { return TypeArguments(typeA, NameType(TypeName{WireType, "b"})) },
		ts: "<T_a, W_b>", names: []TypeName{{ValueType, "a"}, {WireType, "b"}}},
	KindFunction: {build: func(declaration *Declaration) *Node {
		return Function(FunctionCode{Name: "fn", Result: NameType(TypeName{WireType, "b"}), Body: readsEverything(declaration), Returns: true,
			Params: []Param{{Local: Argument("v"), Type: typeA, Unread: true}, {Local: Element("el1", nil), Type: WordType("any"), Default: "[]"}, {Local: Argument("w"), Optional: true, Type: typeA}}})
	},
		text:     "function fn(v,el1=[],w){return name(el0,'$['+i0+']')}",
		ts:       "function fn(_v: T_a,el1: any=[],w?: T_a): W_b{return name(el0,'$['+i0+']')}",
		children: 4, reaches: 1, readsLocal: true, pathLocals: []string{"i0"}, calls: 1, names: []TypeName{{ValueType, "a"}, {WireType, "b"}}},
}

var typeA = NameType(TypeName{ValueType, "a"})

func readsEverything(declaration *Declaration) *Node {
	return Code(declaration.Reference(), "(", Element("el0", nil), ",", Path(Argument("v").Index(Counter("i0", 0))), ")")
}

func TestKindWalks_KnowEveryKind(t *testing.T) {
	for kind := range kindCount {
		row, ok := kindRows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		declaration := Const("name", Text("1"))
		node := row.build(declaration)
		if node.kind != kind {
			t.Errorf("row %d builds kind %d", kind, node.kind)
		}
		if got := len(Reached([]*Declaration{declaration}, node)); got != row.reaches {
			t.Errorf("kind %d reaches %d declarations, want %d", kind, got, row.reaches)
		}
		if got := len(node.Children()); got != row.children {
			t.Errorf("kind %d lists %d children, want %d", kind, got, row.children)
		}
		if got, want := SameBuild(node, row.build(Const("name", Text("1")))), kind != KindDeclaration && kind != KindFunction; got != want {
			t.Errorf("kind %d built twice compares as %v, want %v", kind, got, want)
		}
		if got := ReadsLocal(node, Element("el0", nil)); got != row.readsLocal {
			t.Errorf("kind %d reads el0 = %v, want %v", kind, got, row.readsLocal)
		}
		var reads pathReads
		reads.nodeVisitor(node)
		if got := localNames(reads.locals); !slices.Equal(got, row.pathLocals) || len(reads.calls) != row.calls {
			t.Errorf("kind %d's paths read %v and it calls %d lines, want %v and %d", kind, got, len(reads.calls), row.pathLocals, row.calls)
		}
		parent := Wrap("<", node, ">")
		for mode, want := range []string{row.text, cmp.Or(row.ts, row.text)} {
			got, names := PrintAs(parent, Mode(mode))
			if got != "<"+want+">" {
				t.Errorf("kind %d prints %q in mode %d, want %q", kind, got, mode, want)
			}
			if wantNames := [][]TypeName{nil, row.names}[mode]; !slices.Equal(names, wantNames) {
				t.Errorf("kind %d prints the names %v in mode %d, want %v", kind, names, mode, wantNames)
			}
			checkPrintHoldsChildren(t, node, Mode(mode))
		}
		if parent.text != "" || kind == KindFunction && node.text != "" {
			t.Errorf("kind %d: a print was kept", kind)
		}
	}
}

// checkPrintHoldsChildren: a node's print is its own pieces and, in order, each listed child's print between them.
func checkPrintHoldsChildren(t *testing.T, node *Node, mode Mode) {
	t.Helper()
	pieces := OwnPieces(node, mode)
	if pieces == nil {
		if len(node.Children()) > 0 {
			t.Errorf("kind %d is a leaf, but lists children", node.kind)
		}
		return
	}
	want := pieces[0]
	if len(pieces) != len(node.Children())+1 {
		t.Fatalf("kind %d prints %d children, but lists %d", node.kind, len(pieces)-1, len(node.Children()))
	}
	for i, child := range node.Children() {
		text, _ := PrintAs(child, mode)
		want += text + pieces[i+1]
	}
	if got, _ := PrintAs(node, mode); got != want {
		t.Errorf("kind %d prints %q in mode %d, but its children make %q", node.kind, got, mode, want)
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
