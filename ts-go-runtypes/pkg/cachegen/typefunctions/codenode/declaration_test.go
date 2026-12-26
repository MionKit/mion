package codenode

import (
	"cmp"
	"slices"
	"testing"
	"unsafe"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

func TestNode_StaysInItsSizeClass(t *testing.T) {
	if size := unsafe.Sizeof(Node{}); size != 48 {
		t.Errorf("Node is %d bytes, want 48", size)
	}
	if size := unsafe.Sizeof(rareFacts{}); size != 32 {
		t.Errorf("rareFacts is %d bytes, want 32", size)
	}
	if size := unsafe.Sizeof(TSType{}); size != 56 {
		t.Errorf("TSType is %d bytes, want 56", size)
	}
}

func TestConst_PrintsTheLineAndItsName(t *testing.T) {
	value := Text(`new RegExp("a")`)
	declaration := Const("re0", value)
	if got := declaration.Node().Src(); got != `const re0=new RegExp("a")` {
		t.Errorf("line = %q", got)
	}
	reference := declaration.Reference()
	if reference.Src() != "re0" || reference.Declaration() != declaration {
		t.Errorf("reference prints %q and names %p, want re0 and %p", reference.Src(), reference.Declaration(), declaration)
	}
	if !slices.Equal(declaration.Node().Children(), []*Node{value}) || reference.Children() != nil {
		t.Error("the line lists its value alone, the reference lists nothing")
	}
}

func TestDeclaration_TypesItsName(t *testing.T) {
	held := NameType(TypeName{ValueType, "ab"})
	for _, row := range []struct {
		line     *Declaration
		js, ts   string
		spelling []TypeName
	}{
		{Const("cyP", Text("{}")).Typed(held), "const cyP={}", "const cyP:T_ab={}", []TypeName{{ValueType, "ab"}}},
		{Let("cs", nil).Typed(WordType("any")), "let cs", "let cs:any", nil},
		{Let("cs_ep", Text("-1")), "let cs_ep=-1", "let cs_ep=-1", nil},
		{Const("cyP", Text("{}")).Typed(nil), "const cyP={}", "const cyP={}", nil},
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

// With no value it has no child to walk.
func TestLet_WithNoValuePassesEveryWalk(t *testing.T) {
	declaration := Let("cs", nil)
	node := declaration.Node()
	if node.Ended() || node.Children() != nil || ReadsLocal(node, rowElement) || !slices.Equal(OwnPieces(node, JS), []string{"let cs"}) {
		t.Errorf("ended %v, children %v, pieces %q", node.Ended(), node.Children(), OwnPieces(node, JS))
	}
	if got := Reached([]*Declaration{declaration}, declaration.Reference()); !slices.Equal(got, []*Declaration{declaration}) {
		t.Errorf("reached = %v", got)
	}
}

func TestConst_EndFactIsItsValues(t *testing.T) {
	if !Const("fn", Text("function(){}")).Node().Ended() {
		t.Error("a const does not end as its value, a brace")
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
	atom     bool
	// reads is what LocalsRead keeps of el0, spelled in code, and i0, in a path.
	reads []string
	// names is what a TS print names.
	names []TypeName
}

// kindRows: a new kind fails the test until every walk and this table know it.
var kindRows = map[Kind]kindRow{
	KindText:        {build: func(*Declaration) *Node { return Text("x") }, text: "x"},
	KindGlue:        {build: func(declaration *Declaration) *Node { return Wrap("(", declaration.Reference(), ")") }, text: "(name)", children: 1, reaches: 1},
	KindDeclaration: {build: func(declaration *Declaration) *Node { return declaration.Node() }, text: "const name=1", children: 1, reaches: 1},
	KindReference:   {build: func(declaration *Declaration) *Node { return declaration.Reference() }, text: "name", reaches: 1, atom: true},
	KindAccessor:    {build: func(*Declaration) *Node { return rowElement.Member("a", true).Node() }, text: "el0.a", atom: true, reads: []string{"el0"}},
	KindPath:        {build: func(*Declaration) *Node { return Path(Argument("v").Index(rowCounter)) }, text: "'$['+i0+']'", reads: []string{"i0"}},
	KindTypeName:    {build: func(*Declaration) *Node { return Named(TypeName{WireType, "ab"}) }, text: "W_ab", names: []TypeName{{WireType, "ab"}}},
	KindAnnotation: {build: func(*Declaration) *Node { return Annotation(typeA, true) },
		ts: "?:T_a", names: []TypeName{{ValueType, "a"}}},
	KindCast: {build: func(declaration *Declaration) *Node {
		return Cast(readsEverything(declaration), typeA, InParens|ThroughUnknown)
	},
		text: "name(el0,'$['+i0+']')", ts: "(name(el0,'$['+i0+']') as unknown as T_a)",
		children: 1, reaches: 1, reads: []string{"el0", "i0"}, names: []TypeName{{ValueType, "a"}}},
	KindNonNull: {build: func(declaration *Declaration) *Node { return NonNull(readsEverything(declaration)) },
		text: "name(el0,'$['+i0+']')", ts: "name(el0,'$['+i0+']')!",
		children: 1, reaches: 1, reads: []string{"el0", "i0"}},
	KindUnread: {build: func(declaration *Declaration) *Node { return Unread(readsEverything(declaration)) },
		text: "name(el0,'$['+i0+']')", ts: "_name(el0,'$['+i0+']')",
		children: 1, reaches: 1, reads: []string{"el0", "i0"}},
	KindTypeArguments: {build: func(*Declaration) *Node { return TypeArguments(typeA, NameType(TypeName{WireType, "b"})) },
		ts: "<T_a,W_b>", names: []TypeName{{ValueType, "a"}, {WireType, "b"}}},
	KindFunction: {build: func(declaration *Declaration) *Node {
		return Function(FunctionCode{Name: FunctionName("fn"), Result: NameType(TypeName{WireType, "b"}), Body: readsEverything(declaration), Returns: true,
			Params: []Param{{Local: Argument("v"), Type: typeA}, {Local: Element("el1", nil), Type: WordType("any"), Default: "[]"}, {Local: Argument("w"), Type: typeA}}})
	},
		text:     "function fn(v,el1=[],w){return name(el0,'$['+i0+']')}",
		ts:       "function fn(_v:T_a,_el1:any=[],_w:T_a):W_b{return name(el0,'$['+i0+']')}",
		children: 5, reaches: 1, reads: []string{"el0", "i0"}, names: []TypeName{{ValueType, "a"}, {WireType, "b"}}},
}

var rowElement, rowCounter = Element("el0", nil), Counter("i0", 0)

var typeA = NameType(TypeName{ValueType, "a"})

func readsEverything(declaration *Declaration) *Node {
	return Code(declaration.Reference(), "(", rowElement, ",", Path(Argument("v").Index(rowCounter)), ")")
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
		if got := node.isAtom(); got != row.atom {
			t.Errorf("kind %d is an atom = %v, want %v", kind, got, row.atom)
		}
		if got := len(Reached([]*Declaration{declaration}, node)); got != row.reaches {
			t.Errorf("kind %d reaches %d declarations, want %d", kind, got, row.reaches)
		}
		if got := len(node.Children()); got != row.children {
			t.Errorf("kind %d lists %d children, want %d", kind, got, row.children)
		}
		if got := localNames(LocalsRead(node, []*Accessor{rowElement, rowCounter})); !slices.Equal(got, row.reads) {
			t.Errorf("kind %d reads %v, want %v", kind, got, row.reads)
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

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}
