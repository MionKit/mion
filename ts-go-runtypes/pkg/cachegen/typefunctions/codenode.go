package typefunctions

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
