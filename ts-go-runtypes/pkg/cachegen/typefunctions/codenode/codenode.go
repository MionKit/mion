// Package codenode is the generated-code node: text pieces and the child nodes they glue, printed once.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import "strings"

// Node: every decision is taken at build time; print only joins its text pieces and listed children.
// The node Src is called on keeps its print, so a parent printed later reuses it; the nodes under it keep none.
// Lives inside one entry render: no walker field, cache entry or graph holds it once the factory is printed.
// One walker, one goroutine per tree, so the unsynchronised kept print is safe.
// Its facts are set when it is built, never read from its print.
type Node struct {
	// A leaf's text, or the kept print of the others; "" means none, since a node that adds nothing is no node.
	text string
	// print stands in for the glue's join: tests build broken trees with it (Glue), the tree check replays with it.
	print func() string
	glue  *glue
	rare  *rareFacts
	end   End
	value Value
	kind  Kind
	// reached is Reached's mark, false outside it.
	reached bool
}

// Kind is what a walk over the tree reads to know where a node leads.
type Kind uint8

const (
	// KindText is a leaf mion wrote whole.
	KindText Kind = iota
	KindGlue
	// KindDeclaration is a hoisted line; its one child is the value.
	KindDeclaration
	// KindReference is a leaf spelling a name its declaration introduces.
	KindReference
	kindCount
)

// glue is what a glued node prints: texts[i] before children[i], its last text after them.
type glue struct {
	texts    []string
	children []*Node
}

// End is the class of a node's last printed byte.
type End uint8

const (
	EndOther End = iota
	EndSemicolon
	EndBrace
)

// Value is what a whole node is known to print; only its constructors set it.
type Value uint8

const (
	ValueNone Value = iota
	// ValueEmpty is no node.
	ValueEmpty
	ValueTrue
	ValueFalse
	// ValueIdentity prints the accessor it was given, and nothing else.
	ValueIdentity
	ValueReturnsTrue
	// ValueReturnsInput prints `return ` and the function's input.
	ValueReturnsInput
)

// rareFacts sit behind one pointer, nil on most nodes.
type rareFacts struct {
	// guard is the condition of the `if (guard) {…}` block the node is.
	guard string
	// head is all the node prints before its closing `return true`.
	head *Node
	// declaration is the one a declaration node prints and a reference names.
	declaration *Declaration
}

// FirstPrintHook stands in for a node's first print in tests (the tree check), and makes every node keep its own print;
// nil in production.
var FirstPrintHook func(node *Node, print func() string) string

func Text(text string) *Node {
	if text == "" {
		return nil
	}
	return &Node{text: text, end: endOf(text)}
}

// endOf reads the last byte of text a builder was handed, never a child's print: the one text check behind the facts.
func endOf(text string) End {
	switch text[len(text)-1] {
	case ';':
		return EndSemicolon
	case '}':
		return EndBrace
	}
	return EndOther
}

func True() *Node {
	node := Text("true")
	node.value = ValueTrue
	return node
}

func False() *Node {
	node := Text("false")
	node.value = ValueFalse
	return node
}

// Identity is the accessor a child came back as when it adds nothing.
func Identity(accessor string) *Node {
	node := Text(accessor)
	node.value = ValueIdentity
	return node
}

// Guarded is the block `if (condition) {body}`.
func Guarded(condition string, body *Node) *Node {
	node := Wrap("if ("+condition+") {", body, "}")
	node.rare = &rareFacts{guard: condition}
	return node
}

// Return is `return child`; input names the function's input, so returning its identity returns the input.
func Return(child *Node, input string) *Node {
	node := Wrap("return ", child, "")
	switch {
	case child.Value() == ValueTrue:
		node.value = ValueReturnsTrue
	case child.Accessor() == input:
		node.value = ValueReturnsInput
	}
	return node
}

// ReturnTrueBlock is head then `return true`; a parent embedding the block lists head alone.
func ReturnTrueBlock(head *Node) *Node {
	node := Wrap("", head, "return true")
	if head == nil {
		node.value = ValueReturnsTrue
	} else {
		node.rare = &rareFacts{head: head}
	}
	return node
}

// Glue: children are all the nodes print prints; print captures only finished values, so copy a growing slice first.
// Its facts stay the defaults: only tests build with it.
func Glue(print func() string, children ...*Node) *Node {
	return &Node{kind: KindGlue, print: print, glue: &glue{children: children}}
}

func (node *Node) End() End {
	if node == nil {
		return EndOther
	}
	return node.end
}

func (node *Node) Value() Value {
	if node == nil {
		return ValueEmpty
	}
	return node.value
}

// Accessor is an identity node's accessor, else "".
func (node *Node) Accessor() string {
	if node.Value() != ValueIdentity {
		return ""
	}
	return node.text
}

// Guard is the condition of the `if (…) {…}` block the node is, else "".
func (node *Node) Guard() string {
	if node == nil || node.rare == nil {
		return ""
	}
	return node.rare.guard
}

// Head is all a ReturnTrueBlock prints before its `return true`, else nil.
func (node *Node) Head() *Node {
	if node == nil || node.rare == nil {
		return nil
	}
	return node.rare.head
}

func (node *Node) Src() string {
	if node == nil {
		return ""
	}
	if node.text == "" {
		node.text = node.firstPrint()
	}
	return node.text
}

func (node *Node) firstPrint() string {
	if FirstPrintHook != nil {
		return FirstPrintHook(node, node.printTree)
	}
	return node.printTree()
}

// printTree walks twice, the first time for the length, so a whole tree is one allocation.
func (node *Node) printTree() string {
	if node.print != nil {
		return node.print()
	}
	measure := printer{measuring: true}
	measure.nodeVisitor(node)
	var out printer
	out.text.Grow(measure.length)
	out.nodeVisitor(node)
	return out.text.String()
}

// printer writes a tree's text, or only its length while measuring.
type printer struct {
	text      strings.Builder
	length    int
	measuring bool
}

func (out *printer) write(text string) {
	if out.measuring {
		out.length += len(text)
		return
	}
	out.text.WriteString(text)
}

func (out *printer) child(node *Node) {
	if node.text != "" || node.print != nil || FirstPrintHook != nil {
		out.write(node.Src())
		return
	}
	out.nodeVisitor(node)
}

func (out *printer) nodeVisitor(node *Node) {
	switch node.kind {
	case KindText, KindReference:
		out.write(node.text)
		return
	case KindGlue:
		for i, child := range node.glue.children {
			out.write(node.glue.texts[i])
			out.child(child)
		}
		out.write(node.glue.texts[len(node.glue.children)])
		return
	case KindDeclaration:
		declaration := node.rare.declaration
		if declaration.second == nil {
			out.write("const ")
		} else {
			out.write("let ")
		}
		out.write(declaration.name.text)
		if declaration.second != nil {
			out.write(", ")
			out.write(declaration.second.text)
		}
		out.write(" = ")
		out.child(declaration.value[0])
		return
	}
	panic("unreachable")
}

// Children are the nodes print glues, in print order; a reference does not print its declaration, so it lists none.
func (node *Node) Children() []*Node {
	if node == nil {
		return nil
	}
	switch node.kind {
	case KindText, KindReference:
		return nil
	case KindGlue:
		return node.glue.children
	case KindDeclaration:
		return node.rare.declaration.value[:]
	}
	panic("unreachable")
}

// Kept is the kept print, "" while unprinted; for the tree check only.
func (node *Node) Kept() string {
	return node.text
}

// Reprint re-runs node's own print, each listed child replaying its kept print as a first print; for the tree check only.
func Reprint(node *Node) string {
	if node.kind == KindText || node.kind == KindReference {
		return node.text
	}
	type savedChild struct {
		print func() string
		text  string
	}
	saved := map[*Node]savedChild{}
	for _, child := range node.Children() {
		if _, seen := saved[child]; seen || child == nil {
			continue
		}
		saved[child] = savedChild{print: child.print, text: child.text}
		text := child.text
		child.print, child.text = func() string { return text }, ""
	}
	rerun := node.firstPrint()
	for child, kept := range saved {
		child.print, child.text = kept.print, kept.text
	}
	return rerun
}

// Builder is spent once Done runs.
type Builder struct {
	pending  strings.Builder
	texts    []string
	children []*Node
}

func (builder *Builder) Text(parts ...string) {
	for _, part := range parts {
		builder.pending.WriteString(part)
	}
}

// Node glues child after the text so far; no node adds nothing.
func (builder *Builder) Node(child *Node) {
	if child == nil {
		return
	}
	builder.texts = append(builder.texts, builder.pending.String())
	builder.pending.Reset()
	builder.children = append(builder.children, child)
}

// Done: a node printing exactly its one child is that child, so the child's facts hold.
func (builder *Builder) Done() *Node {
	last := builder.pending.String()
	if len(builder.children) == 0 {
		return Text(last)
	}
	texts, children := append(builder.texts, last), builder.children
	if len(children) == 1 && texts[0] == "" && last == "" {
		return children[0]
	}
	node := &Node{kind: KindGlue, glue: &glue{texts: texts, children: children}}
	if last != "" {
		node.end = endOf(last)
	} else {
		node.end = children[len(children)-1].end
	}
	return node
}

// Wrap is the commonest node, so it is one allocation.
func Wrap(before string, child *Node, after string) *Node {
	if child == nil {
		return Text(before + after)
	}
	if before == "" && after == "" {
		return child
	}
	wrap := &struct {
		node     Node
		glue     glue
		texts    [2]string
		children [1]*Node
	}{texts: [2]string{before, after}, children: [1]*Node{child}}
	wrap.glue.texts, wrap.glue.children = wrap.texts[:], wrap.children[:]
	wrap.node = Node{kind: KindGlue, glue: &wrap.glue, end: child.end}
	if after != "" {
		wrap.node.end = endOf(after)
	}
	return &wrap.node
}

// Join lists the parts that are nodes, separator between them.
func Join(parts []*Node, separator string) *Node {
	list := List{Separator: separator}
	for _, part := range parts {
		list.Item("", part, "")
	}
	return list.Done()
}

// List glues its items with Separator between them; spent once Done runs.
type List struct {
	Separator string
	builder   Builder
	started   bool
}

// Item adds `before child after`; an item that prints nothing is no item.
func (list *List) Item(before string, child *Node, after string) {
	if before == "" && child == nil && after == "" {
		return
	}
	if list.started {
		list.builder.Text(list.Separator)
	}
	list.started = true
	list.builder.Text(before)
	list.builder.Node(child)
	list.builder.Text(after)
}

func (list *List) Done() *Node {
	return list.builder.Done()
}
