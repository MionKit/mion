package typefunctions

import "strings"

// codeNode: every decision is taken at build time; print only joins its text pieces and listed children.
// It keeps its first print, so a build-time read and the final print share one walk of the subtree.
// Lives inside one Walker.Compile: held only by the tree and the walker's result, never frame slots or pooled contexts.
// One walker, one goroutine per tree, so the unsynchronised kept print is safe.
type codeNode struct {
	print    func() string
	children []*codeNode
	// The kept print; "" means unprinted, since a node that adds nothing is no node.
	text string
}

// firstPrintHook stands in for a node's first print in tests (the tree check); nil in production.
var firstPrintHook func(node *codeNode) string

func textNode(text string) *codeNode {
	if text == "" {
		return nil
	}
	return &codeNode{text: text}
}

// glue: children are all the nodes print prints; print captures only finished values, so copy a growing slice first.
func glue(print func() string, children ...*codeNode) *codeNode {
	return &codeNode{print: print, children: children}
}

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

// Children are the nodes print glues, in print order.
func (node *codeNode) Children() []*codeNode {
	if node == nil {
		return nil
	}
	return node.children
}

// codeBuilder is spent once done runs.
type codeBuilder struct {
	pending  strings.Builder
	texts    []string
	children []*codeNode
}

func (builder *codeBuilder) text(parts ...string) {
	for _, part := range parts {
		builder.pending.WriteString(part)
	}
}

func (builder *codeBuilder) code(child RTCode) {
	node := child.AsNode()
	if node == nil {
		return
	}
	builder.texts = append(builder.texts, builder.pending.String())
	builder.pending.Reset()
	builder.children = append(builder.children, node)
}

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

func wrapped(before string, child RTCode, after string, codeType CodeType) RTCode {
	var builder codeBuilder
	builder.text(before)
	builder.code(child)
	builder.text(after)
	return builder.done(codeType)
}
