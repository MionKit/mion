// Package codenode is the generated-code node: text pieces and the child nodes they glue, printed once.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import (
	"slices"
	"strings"
)

// Node: every decision is taken at build time, so print only joins text and children, and no fact is read from a print.
// The node Src is called on keeps its print for a parent printed later; nodes under it keep none, path leaves aside.
// Lives inside one entry render: no walker field, cache entry or graph holds it once the factory is printed.
// One walker, one goroutine per tree, so the unsynchronised kept print is safe.
type Node struct {
	// A leaf's text, or the kept print of the others; "" means none, since a node that adds nothing is no node.
	text string
	glue *glue
	rare *rareFacts
	// accessor is the one an accessor leaf spells, or a path leaf names.
	accessor *Accessor
	end      End
	value    Value
	kind     Kind
	// module is a type name leaf's.
	module TypeModule
	// reached is Reached's mark, false outside it.
	reached bool
	// guarded says rare.guardOrHead is a guard, not a head.
	guarded bool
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
	// KindAccessor is a leaf spelling a value of the walked input.
	KindAccessor
	// KindPath is a leaf spelling where a value of the walked input sits.
	KindPath
	// KindTypeName is a leaf spelling a type module's export, which the printed module must import.
	KindTypeName
	// KindAnnotation is TS only: `: T` or `?: T`.
	KindAnnotation
	// KindCast is an expression and its TS-only cast.
	KindCast
	// KindNonNull is an expression and a TS-only `!`.
	KindNonNull
	// KindUnread is a name nothing reads, TS-only `_` before it: `noUnusedLocals` skips it then.
	KindUnread
	// KindTypeArguments is TS only: `<A, B>`.
	KindTypeArguments
	// KindFunction is a function whose parameters and result may have TS-only types.
	KindFunction
	kindCount
)

// glue is what a glued node prints: its pieces, then last.
type glue struct {
	pieces []piece
	last   string
}

// piece prints its text, then its child.
type piece struct {
	text  string
	child *Node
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
	ValueReturnsTrue
	// ValueReturnsInput prints `return ` and the function's input.
	ValueReturnsInput
)

// rareFacts sit behind one pointer, nil on most nodes.
type rareFacts struct {
	// guardOrHead is a guarded node's condition, else all the node prints before its closing `return true`.
	guardOrHead *Node
	// declaration is the one a declaration node prints and a reference names.
	declaration *Declaration
	typed       *typedCode
	// print stands in for the glue's join: tests build broken trees with it (Glue), the tree check replays with it.
	print func() string
}

// FirstPrintHook stands in for each first print and makes every node keep its own (the tree check); nil in production.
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

// Guarded is the block `if (condition) {body}`.
func Guarded(condition, body *Node) *Node {
	node := Code("if (", condition, ") {", body, "}")
	node.rare, node.guarded = &rareFacts{guardOrHead: condition}, true
	return node
}

// Return is `return child`; input is the function's input.
func Return(child *Node, input *Accessor) *Node {
	node := Wrap("return ", child, "")
	switch {
	case child.Value() == ValueTrue:
		node.value = ValueReturnsTrue
	case child.Spells(input):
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
		node.rare = &rareFacts{guardOrHead: head}
	}
	return node
}

// Glue: children are all the nodes print prints; print captures only finished values, so copy a growing slice first.
// Its facts stay the defaults: only tests build with it.
func Glue(print func() string, children ...*Node) *Node {
	pieces := make([]piece, len(children))
	for i, child := range children {
		pieces[i].child = child
	}
	return &Node{kind: KindGlue, glue: &glue{pieces: pieces}, rare: &rareFacts{print: print}}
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

// Guard is the condition of the `if (…) {…}` block the node is, else nil.
func (node *Node) Guard() *Node {
	if node == nil || !node.guarded {
		return nil
	}
	return node.rare.guardOrHead
}

// SameBuild reports two nodes built the same way from the same texts and accessors, so they print the same.
// Nothing is printed: false says nothing about their prints.
func SameBuild(one, other *Node) bool {
	if one == other {
		return true
	}
	if one == nil || other == nil || one.kind != other.kind {
		return false
	}
	switch one.kind {
	case KindText, KindReference, KindAccessor, KindTypeName:
		return one.text == other.text
	case KindPath:
		return one.accessor.same(other.accessor)
	case KindGlue:
		if one.printsItself() || other.printsItself() || one.glue.last != other.glue.last || len(one.glue.pieces) != len(other.glue.pieces) {
			return false
		}
		for i, piece := range one.glue.pieces {
			if piece.text != other.glue.pieces[i].text || !SameBuild(piece.child, other.glue.pieces[i].child) {
				return false
			}
		}
		return true
	case KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments:
		return one.rare.typed.same(other.rare.typed)
	case KindDeclaration, KindFunction:
		return false
	}
	panic("unreachable")
}

// Head is all a ReturnTrueBlock prints before its `return true`, else nil.
func (node *Node) Head() *Node {
	if node == nil || node.rare == nil || node.guarded {
		return nil
	}
	return node.rare.guardOrHead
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

func (node *Node) printsItself() bool { return node.rare != nil && node.rare.print != nil }

// printTree measures first, so a whole tree is one allocation.
func (node *Node) printTree() string {
	if node.printsItself() {
		return node.rare.print()
	}
	measure := printer{measuring: true}
	measure.nodeVisitor(node)
	var out printer
	out.text.Grow(measure.length)
	out.nodeVisitor(node)
	return out.text.String()
}

type Mode uint8

const (
	// Marked is JS with each TS-only text between two marks, the one print a node keeps.
	Marked Mode = iota
	JS
	TS
)

// PrintAs keeps no print, and also gives the type names it wrote; for the tree check only.
// Text a family marked itself stays marked.
func PrintAs(root *Node, mode Mode) (string, []TypeName) {
	var names NameList
	out := printer{mode: mode, names: &names}
	if root != nil {
		out.child(root)
	}
	return out.text.String(), names.found
}

type printer struct {
	text   strings.Builder
	length int
	// names records each type name written, nil when nobody asks.
	names     *NameList
	mode      Mode
	measuring bool
	// ownText writes `_` for each child and type name.
	ownText bool
}

func (out *printer) write(text string) {
	if out.measuring {
		out.length += len(text)
		return
	}
	out.text.WriteString(text)
}

func (out *printer) child(node *Node) {
	switch {
	case out.ownText:
		out.write("_")
	case node.printsItself() || out.mode == Marked && (node.text != "" || FirstPrintHook != nil):
		out.write(node.Src())
	default:
		out.nodeVisitor(node)
	}
}

func (out *printer) typeName(name TypeName) {
	if out.ownText {
		out.write("_")
		return
	}
	if out.names != nil {
		out.names.Add(name)
	}
	out.write(name.Module.Prefix())
	out.write(name.ID)
}

func (out *printer) nodeVisitor(node *Node) {
	switch node.kind {
	case KindText, KindReference:
		out.write(node.text)
		return
	case KindTypeName:
		out.typeName(node.typeName())
		return
	case KindAccessor:
		if out.mode == Marked {
			out.write(node.text)
		} else {
			out.stepVisitor(node.accessor)
		}
		return
	case KindPath:
		if out.mode != Marked {
			out.write(pathText(node.accessor, out.mode))
			return
		}
		if node.text == "" {
			node.text = pathText(node.accessor, Marked)
		}
		out.write(node.text)
		return
	case KindAnnotation:
		out.annotation(node.rare.typed.of, node.rare.typed.optional)
		return
	case KindCast:
		out.cast(node.rare.typed)
		return
	case KindNonNull:
		out.child(node.rare.typed.child)
		out.tsText("!")
		return
	case KindUnread:
		out.tsText("_")
		out.child(node.rare.typed.child)
		return
	case KindTypeArguments:
		out.typeArguments(node.rare.typed.of)
		return
	case KindFunction:
		out.function(node.rare.typed.function)
		return
	case KindGlue:
		for _, piece := range node.glue.pieces {
			out.write(piece.text)
			out.child(piece.child)
		}
		out.write(node.glue.last)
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

// Children are in print order, listed anew on each call; a reference lists none, as it does not print its declaration.
func (node *Node) Children() []*Node {
	if node == nil {
		return nil
	}
	switch node.kind {
	case KindText, KindReference, KindAccessor, KindPath, KindTypeName:
		return nil
	case KindGlue:
		children := make([]*Node, len(node.glue.pieces))
		for i, piece := range node.glue.pieces {
			children[i] = piece.child
		}
		return children
	case KindDeclaration:
		return node.rare.declaration.value[:]
	case KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments, KindFunction:
		var children []*Node
		node.rare.typed.anyChild(func(child *Node) bool {
			children = append(children, child)
			return false
		})
		return children
	}
	panic("unreachable")
}

// Kept is the kept print, "" while unprinted; for the tree check only.
func (node *Node) Kept() string {
	return node.text
}

// OwnText is the text node writes itself, with `_` for each child and each name in a type; for the tree check only.
func OwnText(node *Node) string {
	switch node.kind {
	case KindText:
		return node.text
	case KindReference, KindAccessor, KindPath, KindDeclaration, KindTypeName:
		return ""
	case KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments, KindFunction:
		out := printer{mode: TS, ownText: true}
		out.nodeVisitor(node)
		return out.text.String()
	case KindGlue:
	}
	var own strings.Builder
	for _, piece := range node.glue.pieces {
		own.WriteString(piece.text)
		own.WriteString("_")
	}
	own.WriteString(node.glue.last)
	return own.String()
}

// FunctionBody is nil for any other node; for the tree check only.
func (node *Node) FunctionBody() (body *Node, returns bool) {
	if node == nil || node.kind != KindFunction {
		return nil, false
	}
	function := node.rare.typed.function
	return function.Body, function.Returns
}

// HoldsCast reports a value built from cast, which it keeps and does not list as a child; for the tree check only.
func (node *Node) HoldsCast(cast *Node) bool {
	for at := node.Accessor(); at != nil; at = at.base {
		if at.cast == cast || at.index != nil && at.index.node.HoldsCast(cast) {
			return true
		}
	}
	return false
}

// TypeAsCode is the first type node writes as code, casts its value holds included, nil for none; for the tree check only.
func (node *Node) TypeAsCode() *Node {
	if node == nil {
		return nil
	}
	var found *Node
	keep := func(code *Node) bool {
		found = code
		return true
	}
	switch node.kind {
	case KindText, KindGlue, KindDeclaration, KindReference, KindPath, KindTypeName:
		return nil
	case KindAccessor:
		for at := node.Accessor(); at != nil && found == nil; at = at.base {
			if at.index != nil {
				found = at.index.node.TypeAsCode()
			}
			if found == nil {
				found = at.cast.TypeAsCode()
			}
		}
		return found
	case KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments:
		node.rare.typed.of.anyCode(keep)
		return found
	case KindFunction:
		function := node.rare.typed.function
		for _, param := range function.Params {
			if param.Type.anyCode(keep) {
				return found
			}
		}
		function.Result.anyCode(keep)
		return found
	}
	panic("unreachable")
}

// Reprint re-runs node's own print, its children replaying their kept prints as first prints; for the tree check only.
func Reprint(node *Node) string {
	switch node.kind {
	case KindText, KindReference, KindAccessor, KindTypeName:
		return node.text
	case KindPath:
		return pathText(node.accessor, Marked)
	case KindGlue, KindDeclaration, KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments, KindFunction:
	}
	type savedChild struct {
		rare *rareFacts
		text string
	}
	saved := map[*Node]savedChild{}
	for _, child := range node.Children() {
		if _, seen := saved[child]; seen || child == nil {
			continue
		}
		saved[child] = savedChild{rare: child.rare, text: child.text}
		text := child.text
		child.rare, child.text = &rareFacts{print: func() string { return text }}, ""
	}
	rerun := node.firstPrint()
	for child, kept := range saved {
		child.rare, child.text = kept.rare, kept.text
	}
	return rerun
}

// Builder is spent once Done runs.
type Builder struct {
	pending pendingText
	pieces  []piece
}

// insert adds parts before a list's closing `)`; a list already printed would keep a print without them.
func (node *Node) insert(parts ...any) {
	if node.kind != KindGlue || node.glue.last != ")" || node.text != "" {
		panic("codenode: insert takes an unprinted list, closed by its own `)`")
	}
	builder := Builder{pieces: node.glue.pieces}
	builder.Add(parts...)
	node.glue.last = builder.pending.take() + node.glue.last
	node.glue.pieces = builder.pieces
}

// pendingText copies nothing while it holds one part, the usual case.
type pendingText struct {
	only   string
	joined strings.Builder
}

func (pending *pendingText) add(part string) {
	switch {
	case part == "":
	case pending.joined.Len() > 0:
		pending.joined.WriteString(part)
	case pending.only == "":
		pending.only = part
	default:
		pending.joined.Grow(len(pending.only) + len(part))
		pending.joined.WriteString(pending.only)
		pending.joined.WriteString(part)
	}
}

// take empties it.
func (pending *pendingText) take() string {
	text := pending.only
	if pending.joined.Len() > 0 {
		text = pending.joined.String()
		pending.joined.Reset()
	}
	pending.only = ""
	return text
}

func (builder *Builder) Text(parts ...string) {
	for _, part := range parts {
		builder.pending.add(part)
	}
}

// Add glues parts in order: a string is text, an accessor its leaf, a node a child; no node adds nothing.
func (builder *Builder) Add(parts ...any) {
	children := 0
	for _, part := range parts {
		if _, isText := part.(string); !isText {
			children++
		}
	}
	builder.pieces = slices.Grow(builder.pieces, children)
	for _, part := range parts {
		switch part := part.(type) {
		case string:
			builder.pending.add(part)
		default:
			builder.Node(nodeOf(part))
		}
	}
}

func nodeOf(part any) *Node {
	switch part := part.(type) {
	case *Accessor:
		return &part.node
	case *Node:
		return part
	}
	panic("codenode: a part is a string, an accessor or a node")
}

// Node glues child after the text so far; no node adds nothing.
func (builder *Builder) Node(child *Node) {
	if child == nil {
		return
	}
	builder.pieces = append(builder.pieces, piece{text: builder.pending.take(), child: child})
}

// Done: a node printing exactly its one child is that child, so the child's facts hold.
func (builder *Builder) Done() *Node {
	last, pieces := builder.pending.take(), builder.pieces
	if len(pieces) == 0 {
		return Text(last)
	}
	if len(pieces) == 1 && pieces[0].text == "" && last == "" {
		return pieces[0].child
	}
	glued := &gluedNode{glue: glue{pieces: pieces, last: last}}
	return glued.finish()
}

// gluedNode is a glued node and its glue in one allocation.
type gluedNode struct {
	node Node
	glue glue
}

func (glued *gluedNode) finish() *Node {
	end := glued.glue.pieces[len(glued.glue.pieces)-1].child.end
	if glued.glue.last != "" {
		end = endOf(glued.glue.last)
	}
	glued.node = Node{kind: KindGlue, glue: &glued.glue, end: end}
	return &glued.node
}

// Code is the parts in order, see Builder.Add.
func Code(parts ...any) *Node {
	children, last := 0, 0
	for i, part := range parts {
		if _, isText := part.(string); !isText {
			children, last = children+1, i
		}
	}
	if children == 1 {
		var before, after Builder
		before.Add(parts[:last]...)
		after.Add(parts[last+1:]...)
		return Wrap(before.pending.take(), nodeOf(parts[last]), after.pending.take())
	}
	var builder Builder
	builder.Add(parts...)
	return builder.Done()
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
		gluedNode
		pieces [1]piece
	}{pieces: [1]piece{{text: before, child: child}}}
	wrap.glue = glue{pieces: wrap.pieces[:], last: after}
	return wrap.finish()
}

// Join skips nil parts.
func Join(parts []*Node, separator string) *Node {
	list := List{Separator: separator}
	for _, part := range parts {
		list.Item("", part, "")
	}
	return list.Done()
}

// List is spent once Done runs.
type List struct {
	Separator string
	builder   Builder
	started   bool
}

// Item adds no separator for an item that prints nothing.
func (list *List) Item(before string, child *Node, after string) {
	if before == "" && child == nil && after == "" {
		return
	}
	list.separate()
	list.builder.Text(before)
	list.builder.Node(child)
	list.builder.Text(after)
}

// Add is Item over any parts, see Builder.Add.
func (list *List) Add(parts ...any) {
	list.separate()
	list.builder.Add(parts...)
}

func (list *List) separate() {
	if list.started {
		list.builder.Text(list.Separator)
	}
	list.started = true
}

func (list *List) Done() *Node {
	return list.builder.Done()
}
