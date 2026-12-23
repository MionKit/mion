package codenode

// Declaration is one hoisted line, in one allocation: its node, the reference to its name, and the facts both point at.
type Declaration struct {
	node Node
	// name is the one reference to the name, shared by every use.
	name Node
	// second is the reference to the second name of a `let` pair, else nil.
	second *Node
	value  [1]*Node
	// of is the TS-only type of name, nil where TypeScript infers it.
	of    *TSType
	facts rareFacts
	// call is a hoisted function's one call, whose arguments PassPathLocals may extend; nil for a line it leaves alone.
	call *Node
}

// Const is `const name = value`.
func Const(name string, value *Node) *Declaration {
	declaration := &Declaration{value: [1]*Node{value}}
	declaration.facts.declaration = declaration
	declaration.node = Node{kind: KindDeclaration, rare: &declaration.facts, end: value.End()}
	declaration.name = declaration.newReference(name)
	return declaration
}

// LetPair is `let name, second = value`: name starts undefined, value is second's.
func LetPair(name, second string, value *Node) *Declaration {
	declaration := Const(name, value)
	reference := declaration.newReference(second)
	declaration.second = &reference
	return declaration
}

func (declaration *Declaration) newReference(name string) Node {
	return Node{kind: KindReference, text: name, rare: &declaration.facts, end: endOf(name)}
}

// Typed is the line with its first name typed; no type leaves it as it is.
func (declaration *Declaration) Typed(of *TSType) *Declaration {
	declaration.of = of
	return declaration
}

// MayGrow hands over the one call of a hoisted function, before either is printed.
func (declaration *Declaration) MayGrow(call *Node) {
	declaration.call = call
}

// Node prints the line, without its closing `;`.
func (declaration *Declaration) Node() *Node { return &declaration.node }

// Name is the declared name, the first of a pair.
func (declaration *Declaration) Name() string { return declaration.name.text }

// Value is what the line declares its name as.
func (declaration *Declaration) Value() *Node { return declaration.value[0] }

func (declaration *Declaration) Reference() *Node { return &declaration.name }

// Second is nil for a const.
func (declaration *Declaration) Second() *Node { return declaration.second }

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
		return markVisitor(&node.rare.declaration.node, mark)
	}
	panic("unreachable")
}
