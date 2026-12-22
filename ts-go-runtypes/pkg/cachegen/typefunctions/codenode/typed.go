package codenode

// Mark brackets TS-only text in a marked print.
const Mark = "\x02"

// typedCode is what a typed construct prints; the constructs with no type to say are not built.
type typedCode struct {
	// child is the expression a cast or a `!` follows, or the unread name.
	child *Node
	// of is the annotation's, the cast's or the type arguments' type.
	of       *TSType
	function *FunctionCode
	form     CastForm
	optional bool
}

// CastForm is how a cast is written; zero is ` as T` alone.
type CastForm uint8

const (
	// InParens puts TS-only parentheses around the expression and its cast, `(e as T)`.
	InParens CastForm = 1 << iota
	// ThroughUnknown is ` as unknown as T`.
	ThroughUnknown
	// GroupsChild puts TS-only parentheses around the expression alone, `(e) as T`.
	GroupsChild
)

// FunctionCode is `function Name(Params): Result{Body}`.
type FunctionCode struct {
	Name   string
	Params []Param
	Result *TSType
	Body   *Node
	// Returns says Body is the expression returned.
	Returns bool
}

type Param struct {
	// Local is the value of the walk the parameter is; nil for a plain Name.
	Local    *Accessor
	Name     string
	Type     *TSType
	Default  string
	Optional bool
	// Unread writes a TS-only `_` before the name, for typed output only.
	Unread bool
}

// typedNode is one allocation.
type typedNode struct {
	node  Node
	facts rareFacts
	typed typedCode
}

// Its end is never read off the type or the child: a marked print ends in a mark.
func newTyped(kind Kind, typed typedCode) *Node {
	construct := &typedNode{typed: typed}
	construct.facts.typed = &construct.typed
	construct.node = Node{kind: kind, rare: &construct.facts}
	return &construct.node
}

// Annotation is `: T`, or `?: T`, after the name or the parameter list it types; no type is no node.
func Annotation(of *TSType, optional bool) *Node {
	if of == nil {
		return nil
	}
	return newTyped(KindAnnotation, typedCode{of: of, optional: optional})
}

// Cast is child cast to of; no type is child itself. A value of the walk takes Accessor.As, which keeps it a value.
func Cast(child *Node, of *TSType, form CastForm) *Node {
	if child == nil || of == nil {
		return child
	}
	return newTyped(KindCast, typedCode{child: child, of: of, form: form})
}

// NonNull is `child!`. A value of the walk takes Accessor.NonNull.
func NonNull(child *Node) *Node {
	if child == nil {
		return nil
	}
	return newTyped(KindNonNull, typedCode{child: child})
}

// Unread is the name of a loop variable or a local nothing reads, `_name` in TypeScript.
func Unread(name *Node) *Node {
	if name == nil {
		return nil
	}
	return newTyped(KindUnread, typedCode{child: name})
}

// TypeArguments is `<A, B>` after a callee or a class.
func TypeArguments(types ...*TSType) *Node {
	if len(types) == 0 {
		return nil
	}
	arguments := GenericType("", types...)
	if arguments == nil {
		return nil
	}
	return newTyped(KindTypeArguments, typedCode{of: arguments})
}

func Function(function FunctionCode) *Node {
	construct := &struct {
		typedNode
		function FunctionCode
	}{function: function}
	construct.typed.function = &construct.function
	construct.facts.typed = &construct.typed
	construct.node = Node{kind: KindFunction, rare: &construct.facts, end: EndBrace}
	return &construct.node
}

func (out *printer) mark() {
	if out.mode == Marked {
		out.write(Mark)
	}
}

func (out *printer) annotation(of *TSType, optional bool) {
	if of == nil || out.mode == JS {
		return
	}
	out.mark()
	if optional {
		out.write("?")
	}
	out.write(": ")
	out.typeVisitor(of)
	out.mark()
}

func (out *printer) typeArguments(of *TSType) {
	if out.mode == JS {
		return
	}
	out.mark()
	out.typeVisitor(of)
	out.mark()
}

func (out *printer) cast(cast *typedCode) {
	if out.mode == JS {
		out.child(cast.child)
		return
	}
	if cast.form&(InParens|GroupsChild) != 0 {
		out.mark()
		out.write("(")
		out.mark()
	}
	out.child(cast.child)
	out.mark()
	if cast.form&GroupsChild != 0 {
		out.write(")")
	}
	if cast.form&ThroughUnknown != 0 {
		out.write(" as unknown")
	}
	out.write(" as ")
	out.typeVisitor(cast.of)
	if cast.form&InParens != 0 {
		out.write(")")
	}
	out.mark()
}

func (out *printer) nonNull() {
	if out.mode != JS {
		out.mark()
		out.write("!")
		out.mark()
	}
}

func (out *printer) unread() {
	if out.mode != JS {
		out.mark()
		out.write("_")
		out.mark()
	}
}

func (out *printer) function(function *FunctionCode) {
	out.write("function")
	if function.Name != "" {
		out.write(" ")
		out.write(function.Name)
	}
	out.write("(")
	for i, param := range function.Params {
		if i > 0 {
			out.write(",")
		}
		if param.Unread {
			out.unread()
		}
		if param.Local != nil {
			out.child(&param.Local.node)
		} else {
			out.write(param.Name)
		}
		out.annotation(param.Type, param.Optional)
		if param.Default != "" {
			out.write("=")
			out.write(param.Default)
		}
	}
	out.write(")")
	out.annotation(function.Result, false)
	out.write("{")
	if function.Returns {
		out.write("return ")
	}
	if function.Body != nil {
		out.child(function.Body)
	}
	out.write("}")
}

// anyChild asks visit about each node a construct prints, a type's code nodes included, in print order, until one says yes.
func (typed *typedCode) anyChild(visit func(child *Node) bool) bool {
	if typed.child != nil && visit(typed.child) || typed.of.anyCode(visit) {
		return true
	}
	function := typed.function
	if function == nil {
		return false
	}
	for _, param := range function.Params {
		if param.Local != nil && visit(&param.Local.node) || param.Type.anyCode(visit) {
			return true
		}
	}
	return function.Result.anyCode(visit) || function.Body != nil && visit(function.Body)
}

func (typed *typedCode) same(other *typedCode) bool {
	return typed.function == nil && other.function == nil && typed.form == other.form && typed.optional == other.optional &&
		sameType(typed.of, other.of) && SameBuild(typed.child, other.child)
}

// addParam gives a hoisted function one more parameter; one already printed would keep a print without it.
func (node *Node) addParam(param Param) {
	if node.kind != KindFunction || node.text != "" {
		panic("codenode: addParam takes an unprinted function")
	}
	function := node.rare.typed.function
	function.Params = append(function.Params, param)
}
