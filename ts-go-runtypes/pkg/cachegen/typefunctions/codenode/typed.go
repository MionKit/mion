package codenode

import "slices"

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

// CastForm zero is ` as T` alone.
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

// newTyped sets no end: a marked print ends in a mark, or in the unread name.
func newTyped(kind Kind, typed typedCode) *Node {
	construct := &typedNode{typed: typed}
	construct.facts.typed = &construct.typed
	construct.node = Node{kind: kind, rare: &construct.facts}
	return &construct.node
}

// Annotation is `: T` or `?: T`, after the name or parameter list it types.
func Annotation(of *TSType, optional bool) *Node {
	if of == nil {
		return nil
	}
	return newTyped(KindAnnotation, typedCode{of: of, optional: optional})
}

// Cast is for any code but a value of the walk, which takes Accessor.As to stay a value.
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

// Declared is local where a loop or a callback names it: Unread in typed output when body never reads it.
func Declared(local *Accessor, body *Node, typed bool) *Node {
	if typed && !ReadsLocal(body, local) {
		return Unread(&local.node)
	}
	return &local.node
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

func (out *printer) tsText(text string) {
	if out.mode == JS {
		return
	}
	out.mark()
	out.write(text)
	out.mark()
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
	if cast.form&InParens != 0 {
		out.tsText("(")
	}
	if cast.form&GroupsChild != 0 {
		out.tsText("(")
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
			out.tsText("_")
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

// anyChild visits each node a construct prints, in print order, until visit says yes.
func (typed *typedCode) anyChild(visit func(child *Node) bool) bool {
	if typed.child != nil && visit(typed.child) {
		return true
	}
	function := typed.function
	if function == nil {
		return false
	}
	for _, param := range function.Params {
		if param.Local != nil && visit(&param.Local.node) {
			return true
		}
	}
	return function.Body != nil && visit(function.Body)
}

func (typed *typedCode) same(other *typedCode) bool {
	return typed.function == nil && other.function == nil && typed.form == other.form && typed.optional == other.optional &&
		sameType(typed.of, other.of) && SameBuild(typed.child, other.child)
}

func (node *Node) IsFunction() bool { return node != nil && node.kind == KindFunction }

// MarkUnread gives each parameter the body never reads a TS-only `_`, for typed output only, and renames a `name is T`
// result with it. An error path counts as a read, so ask after PassPathLocals. assumedRead are never asked about.
func (node *Node) MarkUnread(assumedRead ...*Accessor) {
	if node.kind != KindFunction || node.text != "" {
		panic("codenode: MarkUnread takes an unprinted function")
	}
	function := node.rare.typed.function
	for i := range function.Params {
		param := &function.Params[i]
		if param.Local == nil || slices.Contains(assumedRead, param.Local) || readsLocal(function.Body, param.Local, true) {
			continue
		}
		param.Unread = true
		if result := function.Result; result != nil && result.kind == TSPredicate && result.text == param.Local.node.text {
			function.Result = PredicateType("_"+result.text, result.inner)
		}
	}
}

// addParam refuses a printed function: it would keep a print without the parameter.
func (node *Node) addParam(param Param) {
	if node.kind != KindFunction || node.text != "" {
		panic("codenode: addParam takes an unprinted function")
	}
	function := node.rare.typed.function
	function.Params = append(function.Params, param)
}
