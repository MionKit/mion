// Package codenode is the generated-code node: text pieces and the child nodes they glue.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import (
	"slices"
	"strings"
)

// Node: every decision is taken at build time, so print only joins text and children, and no fact is read from a print.
// No print is kept, a path leaf's aside: a factory tree is printed once as JS and once as TypeScript.
// Lives inside one entry render: no walker field, cache entry or graph holds it once the factory is printed.
// One walker, one goroutine per tree, so a path leaf keeps its text unsynchronised.
type Node struct {
	// text is a leaf's: a value's is its JS spelling, a path's is set by its first print. "" on every other kind.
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
}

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
	case KindText, KindReference, KindTypeName:
		return one.text == other.text
	case KindAccessor:
		// The text is JS alone, so a value with a cast or a `!` is compared by its steps too.
		isTyped := one.accessor.typed || other.accessor.typed
		return one.text == other.text && (!isTyped || one.accessor.same(other.accessor))
	case KindPath:
		return one.accessor.same(other.accessor)
	case KindGlue:
		if one.glue.last != other.glue.last || len(one.glue.pieces) != len(other.glue.pieces) {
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

// Src is the JS print.
func (node *Node) Src() string {
	text, _ := PrintAs(node, JS)
	return text
}

type Mode uint8

const (
	JS Mode = iota
	TS
)

// PrintAs prints root anew; a TS print also gives the type names it wrote, each once, in print order.
// It measures first, so the text is one allocation.
func PrintAs(root *Node, mode Mode) (string, []TypeName) {
	if root == nil {
		return "", nil
	}
	measure := printer{mode: mode, measuring: true}
	measure.nodeVisitor(root)
	out := printer{mode: mode}
	out.text.Grow(measure.length)
	out.nodeVisitor(root)
	return out.text.String(), out.names.found
}

type printer struct {
	text   strings.Builder
	length int
	// names are the type names a TS print wrote.
	names     NameList
	mode      Mode
	measuring bool
	// hidesNames writes `_` for a type name.
	hidesNames bool
	// cutsAtChildren ends a piece where each child would print, and prints no child.
	cutsAtChildren bool
	pieces         []string
}

func (out *printer) write(text string) {
	if out.measuring {
		out.length += len(text)
		return
	}
	out.text.WriteString(text)
}

func (out *printer) child(node *Node) {
	if out.cutsAtChildren {
		out.pieces = append(out.pieces, out.text.String())
		out.text.Reset()
		return
	}
	out.nodeVisitor(node)
}

func (out *printer) typeName(name TypeName) {
	if out.hidesNames {
		out.write("_")
		return
	}
	if out.mode == TS && !out.measuring {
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
		if out.mode == JS {
			out.write(node.text)
		} else {
			out.stepVisitor(node.accessor)
		}
		return
	case KindPath:
		out.write(node.pathText(out.mode))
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
		if out.mode == TS {
			out.typeVisitor(node.rare.typed.of)
		}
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
		out.annotation(declaration.of, false)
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

// OwnText is the text node writes itself, with `_` for each child and each name in a type; for the tree check only.
func OwnText(node *Node, mode Mode) string {
	return strings.Join(ownPieces(node, printer{mode: mode, hidesNames: true}), "_")
}

// OwnPieces is the text node writes itself, cut where each child prints, nil for a name, a value and a path; for the tree check only.
func OwnPieces(node *Node, mode Mode) []string {
	return ownPieces(node, printer{mode: mode})
}

func ownPieces(node *Node, out printer) []string {
	switch node.kind {
	case KindReference, KindAccessor, KindPath, KindTypeName:
		return nil
	case KindText, KindGlue, KindDeclaration, KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments, KindFunction:
		out.cutsAtChildren = true
		out.nodeVisitor(node)
		return append(out.pieces, out.text.String())
	}
	panic("unreachable")
}

// FunctionCode is nil for any other node; for the tree check only.
func (node *Node) FunctionCode() *FunctionCode {
	if !node.IsFunction() {
		return nil
	}
	return node.rare.typed.function
}

// Builder is spent once Done runs.
type Builder struct {
	pending pendingText
	pieces  []piece
}

// insert adds parts before a list's closing `)`.
func (node *Node) insert(parts ...any) {
	if node.kind != KindGlue || node.glue.last != ")" {
		panic("codenode: insert takes a list closed by its own `)`")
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
