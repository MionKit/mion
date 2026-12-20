// Package codenode is the generated-code node: text pieces and the child nodes they glue, printed once.
// It imports nothing from typefunctions, so the format emitters can build nodes too.
package codenode

import "strings"

// Node: every decision is taken at build time; print only joins its text pieces and listed children.
// It keeps its first print, so a build-time read and the final print share one walk of the subtree.
// Lives inside one Walker.Compile: held only by the tree and the walker's result, never frame slots or pooled contexts.
// One walker, one goroutine per tree, so the unsynchronised kept print is safe.
type Node struct {
	print    func() string
	children []*Node
	// The kept print; "" means unprinted, since a node that adds nothing is no node.
	text string
}

// FirstPrintHook stands in for a node's first print in tests (the tree check); nil in production.
var FirstPrintHook func(node *Node, print func() string) string

func Text(text string) *Node {
	if text == "" {
		return nil
	}
	return &Node{text: text}
}

// Glue: children are all the nodes print prints; print captures only finished values, so copy a growing slice first.
func Glue(print func() string, children ...*Node) *Node {
	return &Node{print: print, children: children}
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

func (builder *Builder) Done() *Node {
	last := builder.pending.String()
	if len(builder.children) == 0 {
		return Text(last)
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
	return Glue(join, children...)
}

func Wrap(before string, child *Node, after string) *Node {
	var builder Builder
	builder.Text(before)
	builder.Node(child)
	builder.Text(after)
	return builder.Done()
}
