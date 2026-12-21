// Package codenode is the generated-code node: text pieces and the child nodes they glue, printed once.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import "strings"

// Node: every decision is taken at build time; print only joins its text pieces and listed children.
// It keeps its first print, so a build-time read and the final print share one walk of the subtree.
// Lives inside one Walker.Compile: held only by the tree and the walker's result, never frame slots or pooled contexts.
// One walker, one goroutine per tree, so the unsynchronised kept print is safe.
// Its facts are set when it is built, never read from its print.
type Node struct {
	print    func() string
	children []*Node
	// The kept print; "" means unprinted, since a node that adds nothing is no node.
	text  string
	rare  *rareFacts
	end   End
	value Value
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
	accessor string
	// guard is the condition of the `if (guard) {…}` block the node opens with; whole when that block is the node.
	guard string
	whole bool
	// head is all the node prints before its closing `return true`.
	head *Node
}

// FirstPrintHook stands in for a node's first print in tests (the tree check); nil in production.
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
	node.rare = &rareFacts{accessor: accessor}
	return node
}

// Guarded is the block `if (condition) {body}`.
func Guarded(condition string, body *Node) *Node {
	node := Wrap("if ("+condition+") {", body, "}")
	node.rare = &rareFacts{guard: condition, whole: true}
	return node
}

// Return is `return child`; input names the function's input, so returning its identity returns the input.
func Return(child *Node, input string) *Node {
	node := Wrap("return ", child, "")
	switch {
	case child.Value() == ValueTrue:
		node.value = ValueReturnsTrue
	case child.Value() == ValueIdentity && child.rare.accessor == input:
		node.value = ValueReturnsInput
	}
	return node
}

// ReturnTrueBlock is head then `return true`; a parent embedding the block lists head alone.
func ReturnTrueBlock(head *Node) *Node {
	node := Wrap("", head, "return true")
	switch {
	case head == nil:
		node.value = ValueReturnsTrue
	case node.rare != nil:
		node.rare.head = head
	default:
		node.rare = &rareFacts{head: head}
	}
	return node
}

// Glue: children are all the nodes print prints; print captures only finished values, so copy a growing slice first.
// Its facts are the defaults: tests build broken trees with it, Builder sets the facts of the nodes mion builds.
func Glue(print func() string, children ...*Node) *Node {
	return &Node{print: print, children: children}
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
	return node.rare.accessor
}

// LeadGuard is the condition of the `if (…) {…}` block the node opens with ("" for none), and whether it is the node.
func (node *Node) LeadGuard() (condition string, whole bool) {
	if node == nil || node.rare == nil {
		return "", false
	}
	return node.rare.guard, node.rare.whole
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
		return FirstPrintHook(node, node.print)
	}
	return node.print()
}

// Children are the nodes print glues, in print order.
func (node *Node) Children() []*Node {
	if node == nil {
		return nil
	}
	return node.children
}

// Kept is the kept print, "" while unprinted; for the tree check only.
func (node *Node) Kept() string {
	return node.text
}

// Reprint re-runs node's own print, each listed child replaying its kept print as a first print; for the tree check only.
func Reprint(node *Node) string {
	if node.print == nil {
		return node.text
	}
	type savedChild struct {
		print func() string
		text  string
	}
	saved := map[*Node]savedChild{}
	for _, child := range node.children {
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
	join := func() string {
		var out strings.Builder
		for i, child := range children {
			out.WriteString(texts[i])
			out.WriteString(child.Src())
		}
		out.WriteString(texts[len(children)])
		return out.String()
	}
	node := Glue(join, children...)
	if last != "" {
		node.end = endOf(last)
	} else {
		node.end = children[len(children)-1].end
	}
	if guard, _ := children[0].LeadGuard(); texts[0] == "" && guard != "" {
		node.rare = &rareFacts{guard: guard}
	}
	return node
}

func Wrap(before string, child *Node, after string) *Node {
	var builder Builder
	builder.Text(before)
	builder.Node(child)
	builder.Text(after)
	return builder.Done()
}
