// Package codenode is the generated-code node: text pieces and the child nodes they glue.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import (
	"slices"
	"strings"
)

// Node: every decision is taken at build time, so print only joins text and children, and no fact is read from a print.
// No print is kept: slots prints a body once, twice beside a TypeScript factory.
// Lives inside one entry render: no walker field, cache entry or graph holds it once the factory is printed.
type Node struct {
	// text is a leaf's JS print, "" on every other kind.
	text string
	glue *glue
	rare *rareFacts
	// accessor is the one an accessor leaf spells, or a path leaf names.
	accessor *Accessor
	// ended: the last printed byte is `;` or `}`.
	ended bool
	value Value
	kind  Kind
	// module is a type name leaf's.
	module   TypeModule
	grouping grouping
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
	// KindReference is a leaf spelling a name its declaration, or a function, introduces.
	KindReference
	// KindAccessor is a leaf spelling a value of the walked input.
	KindAccessor
	// KindPath is a leaf spelling where a value of the walked input sits.
	KindPath
	// KindTypeName is a leaf spelling a type module's export, which the printed module must import.
	KindTypeName
	// KindAnnotation is TS only: `:T` or `?:T`.
	KindAnnotation
	// KindCast is an expression and its TS-only cast.
	KindCast
	// KindNonNull is an expression and a TS-only `!`.
	KindNonNull
	// KindUnread is a name nothing reads, TS-only `_` before it: `noUnusedLocals` skips it then.
	KindUnread
	// KindTypeArguments is TS only: `<A,B>`.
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

// grouping: does a node need parentheses beside an operator?
type grouping uint8

const (
	groupingUnknown grouping = iota
	// groupingAtom binds tighter than any operator.
	groupingAtom
	// groupingGroup is Group's own parentheses.
	groupingGroup
)

// rareFacts sit behind one pointer, nil on most nodes.
type rareFacts struct {
	// head is all the node prints before its closing `return true`.
	head *Node
	// declaration is the one a declaration node prints and a reference names; a function's own name has none.
	declaration *Declaration
	typed       *typedCode
	path        *pathFacts
}

func Text(text string) *Node {
	if text == "" {
		return nil
	}
	return &Node{text: text, ended: endsStatement(text)}
}

// endsStatement reads text a builder was handed, never a child's print: the one text check behind the facts.
func endsStatement(text string) bool {
	last := text[len(text)-1]
	return last == ';' || last == '}'
}

func True() *Node {
	node := Text("true")
	node.value, node.grouping = ValueTrue, groupingAtom
	return node
}

func False() *Node {
	node := Text("false")
	node.value, node.grouping = ValueFalse, groupingAtom
	return node
}

func Constant(holds bool) *Node {
	if holds {
		return True()
	}
	return False()
}

// Atom is Code no operator beside it can split: a call, a literal, a name.
// Parentheses that must stay, as a comma expression's, are part of an atom.
func Atom(parts ...any) *Node {
	node := Code(parts...)
	if node == nil || slices.ContainsFunc(parts, func(part any) bool { _, isText := part.(string); return !isText && nodeOf(part) == node }) {
		return node
	}
	node.grouping = groupingAtom
	return node
}

// Group is Code in parentheses, or Code alone when it is an atom or a group already.
func Group(parts ...any) *Node {
	node := Code(parts...)
	if node == nil || node.grouping == groupingGroup || node.isAtom() {
		return node
	}
	group := Wrap("(", node, ")")
	group.grouping = groupingGroup
	return group
}

// Not is `!atom` or `!(code)`.
func Not(parts ...any) *Node {
	node := Group(parts...)
	if node == nil {
		return nil
	}
	return Atom("!", node)
}

// Ungrouped is node without Group's parentheses, for a place that needs none: a condition, an argument, a result.
func (node *Node) Ungrouped() *Node {
	if node == nil || node.grouping != groupingGroup {
		return node
	}
	return node.glue.pieces[0].child
}

// isAtom holds in both prints.
func (node *Node) isAtom() bool {
	switch node.kind {
	case KindReference:
		return true
	case KindAccessor:
		at := node.accessor.printed()
		return at.step != StepCast || at.form&InParens != 0
	case KindCast:
		return node.rare.typed.form&InParens != 0 && node.rare.typed.child.isAtom()
	case KindNonNull:
		return node.rare.typed.child.isAtom()
	case KindText, KindGlue:
		return node.grouping == groupingAtom
	case KindDeclaration, KindPath, KindTypeName, KindAnnotation, KindUnread, KindTypeArguments, KindFunction:
		return false
	}
	panic("unreachable")
}

// Return is `return child`; input is the function's input.
func Return(child *Node, input *Accessor) *Node {
	child = child.Ungrouped()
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
		node.rare = &rareFacts{head: head}
	}
	return node
}

func (node *Node) Ended() bool { return node != nil && node.ended }

func (node *Node) Value() Value {
	if node == nil {
		return ValueEmpty
	}
	return node.value
}

// Head is all a ReturnTrueBlock prints before its `return true`, else nil.
func (node *Node) Head() *Node {
	if node == nil || node.rare == nil {
		return nil
	}
	return node.rare.head
}

func (node *Node) Src() string {
	text, _ := PrintAs(node, JS)
	return text
}

type Mode uint8

const (
	JS Mode = iota
	TS
)

// PrintAs also gives the type names a TS print wrote, each once, in print order.
// It measures first, so the text is one allocation.
func PrintAs(root *Node, mode Mode) (string, []TypeName) {
	if root == nil {
		return "", nil
	}
	out := printer{mode: mode}
	out.print(root)
	return out.text.String(), out.names.found
}

// PrintWithBody is the JS of function and, inside it, of its body's statements.
func PrintWithBody(function *Node) (text, body string) {
	out := printer{bodyOf: function.FunctionCode()}
	out.print(function)
	return out.text.String(), out.body
}

func (out *printer) print(root *Node) {
	measure := printer{mode: out.mode, measuring: true}
	measure.nodeVisitor(root)
	out.text.Grow(measure.length)
	out.nodeVisitor(root)
}

type printer struct {
	text   strings.Builder
	length int
	// names are set by a TS print alone.
	names     NameList
	mode      Mode
	measuring bool
	// hidesNames writes `_` for a type name.
	hidesNames bool
	// asserted: the last write was a TS-only `!`.
	asserted bool
	// cutsAtChildren prints no child: pieces is the text around them.
	cutsAtChildren bool
	pieces         []string
	// body is what bodyOf's body printed.
	bodyOf *FunctionCode
	body   string
}

// write keeps a `=` apart from the `!` before it: `a!=b` is another operator.
func (out *printer) write(text string) {
	if out.asserted && text != "" {
		out.asserted = false
		if strings.HasPrefix(text, "=") {
			out.write(" ")
		}
	}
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

//mion:visitor TestKindWalks_KnowEveryKind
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
			out.stepVisitor(node.accessor, false)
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
		out.nonNull()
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
		out.glued(node.glue, false)
		return
	case KindDeclaration:
		declaration := node.rare.declaration
		if declaration.isLet {
			out.write("let ")
		} else {
			out.write("const ")
		}
		out.write(declaration.name.text)
		out.annotation(declaration.of, false)
		if value := declaration.value[0]; value != nil {
			out.write("=")
			out.child(value)
		}
		return
	}
	panic("unreachable")
}

// glued: closes says the caller writes a `}` right after, which makes the last `;` useless.
func (out *printer) glued(glue *glue, closes bool) {
	for i, piece := range glue.pieces {
		out.write(piece.text)
		next, isLast := glue.last, i == len(glue.pieces)-1
		if !isLast {
			next = glue.pieces[i+1].text
		}
		if strings.HasPrefix(next, "}") || closes && isLast && next == "" {
			out.beforeBrace(piece.child)
		} else {
			out.child(piece.child)
		}
	}
	if closes {
		out.write(strings.TrimSuffix(glue.last, ";"))
	} else {
		out.write(glue.last)
	}
}

// beforeBrace prints a child whose closing `;` the `}` after it makes useless.
func (out *printer) beforeBrace(child *Node) {
	if out.cutsAtChildren || !child.ended {
		out.child(child)
		return
	}
	switch child.kind {
	case KindGlue:
		out.glued(child.glue, true)
		return
	case KindText:
		out.write(strings.TrimSuffix(child.text, ";"))
		return
	case KindReference, KindAccessor, KindPath, KindTypeName, KindAnnotation, KindCast, KindNonNull, KindUnread, KindTypeArguments, KindFunction, KindDeclaration:
		out.child(child)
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
		if node.rare.declaration.value[0] == nil {
			return nil
		}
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

// OwnPieces is the text around node's children, nil for a name, a value and a path; for the tree check only.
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

// FunctionCode is nil for any other node.
func (node *Node) FunctionCode() *FunctionCode {
	if node == nil || node.kind != KindFunction {
		return nil
	}
	return node.rare.typed.function
}

// Builder is spent once Done runs.
type Builder struct {
	pending pendingText
	pieces  []piece
}

// pendingText copies nothing while it holds one part, the usual case.
type pendingText struct {
	only   string
	joined strings.Builder
}

func (pending *pendingText) add(part string) {
	if strings.HasPrefix(part, "}") {
		pending.only = strings.TrimSuffix(pending.take(), ";")
	}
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
	ended := glued.glue.pieces[len(glued.glue.pieces)-1].child.ended
	if glued.glue.last != "" {
		ended = endsStatement(glued.glue.last)
	}
	glued.node = Node{kind: KindGlue, glue: &glued.glue, ended: ended}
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

// Statements ends each statement but the last, see FullStop. It is spent once Done runs.
type Statements struct {
	builder Builder
	last    *Node
}

func (statements *Statements) Add(parts ...any) {
	statement := Code(parts...)
	if statement == nil {
		return
	}
	statements.builder.Node(statements.last.FullStop())
	statements.last = statement
}

func (statements *Statements) Done() *Node {
	statements.builder.Node(statements.last)
	return statements.builder.Done()
}

// FullStop lets another statement follow node; one ending in the `}` of an expression must bring its own `;`.
func (node *Node) FullStop() *Node {
	if node == nil || node.ended {
		return node
	}
	return Wrap("", node, ";")
}
