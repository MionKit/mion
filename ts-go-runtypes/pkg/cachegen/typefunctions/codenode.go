package typefunctions

import "strings"

// codeNode is one piece of generated code: a plain text, or a print function that glues its own text pieces and the
// children it lists. Every decision is taken when the node is built; the print function only joins.
// It keeps its first print, so a text read at build time and the final print share one walk of the subtree.
// Lifetime rule: a node lives inside one Walker.Compile. Only the tree and the walker's last result hold it, and
// Compile drops that result once printed; frame slots and pooled contexts never hold one.
// A tree belongs to one walker in one goroutine, so the unsynchronised kept print is safe.
type codeNode struct {
	print    func() string
	children []*codeNode
	// text is the kept print; never "" once printed (a node that adds nothing is no node).
	text string
}

// firstPrintHook stands in for a node's first print in tests (the tree check); nil in production.
var firstPrintHook func(node *codeNode) string

// textNode is plain text; "" is no node.
func textNode(text string) *codeNode {
	if text == "" {
		return nil
	}
	return &codeNode{text: text}
}

// glue builds a node from a print function and every child that function prints. The function must capture only
// finished values: copy a slice that is still being appended to before gluing it.
func glue(print func() string, children ...*codeNode) *codeNode {
	return &codeNode{print: print, children: children}
}

// Src prints the node once and returns the kept text after; nil prints "".
func (node *codeNode) Src() string {
	if node == nil {
		return ""
	}
	if node.text == "" {
		if firstPrintHook != nil {
			node.text = firstPrintHook(node)
		} else {
			node.text = node.print()
		}
	}
	return node.text
}

// Children lists the nodes the print function glues, in order.
func (node *codeNode) Children() []*codeNode {
	if node == nil {
		return nil
	}
	return node.children
}

// codeBuilder writes a node's text and child codes in order. Done glues them, or makes plain text when no child came.
// A builder is spent once Done runs.
type codeBuilder struct {
	pending  strings.Builder
	texts    []string
	children []*codeNode
}

// text appends finished text.
func (builder *codeBuilder) text(parts ...string) {
	for _, part := range parts {
		builder.pending.WriteString(part)
	}
}

// code appends a child; an empty one adds nothing.
func (builder *codeBuilder) code(child RTCode) {
	node := child.AsNode()
	if node == nil {
		return
	}
	builder.texts = append(builder.texts, builder.pending.String())
	builder.pending.Reset()
	builder.children = append(builder.children, node)
}

// done returns what was written as one code of codeType.
// The print joins texts[0], children[0], texts[1], …, the last text.
func (builder *codeBuilder) done(codeType CodeType) RTCode {
	last := builder.pending.String()
	if len(builder.children) == 0 {
		return RTCode{Node: textNode(last), Type: codeType}
	}
	texts, children := append(builder.texts, last), builder.children
	join := func() string {
		var out strings.Builder
		for i, child := range children {
			out.WriteString(texts[i])
			out.WriteString(child.Src())
		}
		out.WriteString(texts[len(children)])
		return out.String()
	}
	return RTCode{Node: glue(join, children...), Type: codeType}
}

// wrapped puts text around one child.
func wrapped(before string, child RTCode, after string, codeType CodeType) RTCode {
	var builder codeBuilder
	builder.text(before)
	builder.code(child)
	builder.text(after)
	return builder.done(codeType)
}
