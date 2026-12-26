package codenode

// Declaration is one hoisted line, in one allocation: its node, the reference to its name, and the facts both point at.
type Declaration struct {
	node Node
	// name is the one reference to the name, shared by every use.
	name Node
	// value is nil for a `let` that starts undefined.
	value [1]*Node
	// of is the TS-only type of name, nil where TypeScript infers it.
	of    *TSType
	facts rareFacts
	isLet bool
}

// Const is `const name=value`.
func Const(name string, value *Node) *Declaration {
	declaration := &Declaration{value: [1]*Node{value}}
	declaration.facts.declaration = declaration
	declaration.node = Node{kind: KindDeclaration, rare: &declaration.facts, ended: value.Ended()}
	declaration.name = Node{kind: KindReference, text: name, rare: &declaration.facts, ended: endsStatement(name)}
	return declaration
}

// Let is `let name=value`, or `let name` with no value.
func Let(name string, value *Node) *Declaration {
	declaration := Const(name, value)
	declaration.isLet = true
	return declaration
}

// Typed types the name; nil leaves it untyped.
func (declaration *Declaration) Typed(of *TSType) *Declaration {
	declaration.of = of
	return declaration
}

// Node prints the line, without its closing `;`.
func (declaration *Declaration) Node() *Node { return &declaration.node }

func (declaration *Declaration) Name() string { return declaration.name.text }

func (declaration *Declaration) Reference() *Node { return &declaration.name }

// FunctionName is a function's own name: one node for the function, its calls to itself and the code that hands it out.
func FunctionName(name string) *Node {
	return &Node{kind: KindReference, text: name, ended: endsStatement(name)}
}

// Declaration is the one a declaration node prints or a reference names, else nil.
func (node *Node) Declaration() *Declaration {
	if node == nil || node.rare == nil {
		return nil
	}
	return node.rare.declaration
}

// Reached keeps, in declared order, the declarations roots use, directly or through a kept one's value.
// It panics on a use of one not in declared: that line would be missing from the factory.
func Reached(declared []*Declaration, roots ...*Node) []*Declaration {
	found := 0
	for _, root := range roots {
		found += markVisitor(root, true)
	}
	reached := make([]*Declaration, 0, found)
	for _, declaration := range declared {
		if declaration.node.reached {
			reached = append(reached, declaration)
		}
	}
	if len(reached) != found {
		panic("codenode: a reference names a declaration of another function")
	}
	for _, root := range roots {
		markVisitor(root, false)
	}
	return reached
}

// markVisitor sets the reached mark on all node leads to, once per node, and counts the declarations among them.
func markVisitor(node *Node, mark bool) int {
	if node == nil || node.reached == mark {
		return 0
	}
	node.reached = mark
	switch node.kind {
	case KindText, KindAccessor, KindPath, KindTypeName, KindAnnotation, KindTypeArguments:
		return 0
	case KindCast, KindNonNull, KindUnread, KindFunction:
		found := 0
		node.rare.typed.anyChild(func(child *Node) bool {
			found += markVisitor(child, mark)
			return false
		})
		return found
	case KindGlue:
		found := 0
		for _, piece := range node.glue.pieces {
			found += markVisitor(piece.child, mark)
		}
		return found
	case KindDeclaration:
		return 1 + markVisitor(node.rare.declaration.value[0], mark)
	case KindReference:
		if node.rare == nil {
			return 0
		}
		return markVisitor(&node.rare.declaration.node, mark)
	}
	panic("unreachable")
}
