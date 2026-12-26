package codenode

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

// FunctionCode is a function, an arrow or a method, as Form says.
type FunctionCode struct {
	// Name is a FunctionName, nil for a hoisted or inline function and an arrow.
	Name   *Node
	Params []Param
	Result *TSType
	Body   *Node
	Form   FunctionForm
	// Returns says Body is the expression returned. An arrow's may not be an object literal: `=>{` opens a block.
	Returns bool
}

// FunctionForm zero is `function Name(Params):Result{Body}`.
type FunctionForm uint8

const (
	KeywordForm FunctionForm = iota
	// ArrowForm is `(Params):Result=>Body`, or `=>{Body}` for a body of statements.
	ArrowForm
	// MethodForm is `Name(Params):Result{Body}`, in an object literal.
	MethodForm
)

type Param struct {
	Local *Accessor
	// Pattern is `[a,b]` in place of Local; its names never get a `_`.
	Pattern []*Accessor
	Type    *TSType
	Default string
	// Optional is a TS-only `?`.
	Optional bool
	// TypedByContext: TypeScript infers the type from where the function stands, so none is printed.
	TypedByContext bool
	// Unread writes a TS-only `_` before the name; Function sets it.
	Unread bool
}

// typedNode is one allocation.
type typedNode struct {
	node  Node
	facts rareFacts
	typed typedCode
}

// newTyped sets no end: a cast's and a `!`'s differs by print, and nothing asks for the others'.
func newTyped(kind Kind, typed typedCode) *Node {
	construct := &typedNode{typed: typed}
	construct.facts.typed = &construct.typed
	construct.node = Node{kind: kind, rare: &construct.facts}
	return &construct.node
}

// Annotation is `:T` or `?:T`, after the name or parameter list it types.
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

// TypeArguments is `<A,B>` after a callee or a class.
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

// Function gives a typed output's unread parameter a TS-only `_`, in a `name is T` result too.
func Function(function FunctionCode) *Node {
	for i := range function.Params {
		param := &function.Params[i]
		param.Unread = (param.Type != nil || param.TypedByContext) && param.Local != nil && !ReadsLocal(function.Body, param.Local)
		if result := function.Result; param.Unread && result != nil && result.kind == TSPredicate && result.text == param.Local.node.text {
			function.Result = PredicateType("_"+result.text, result.inner)
		}
	}
	construct := &struct {
		typedNode
		function FunctionCode
	}{function: function}
	construct.typed.function = &construct.function
	construct.facts.typed = &construct.typed
	construct.node = Node{kind: KindFunction, rare: &construct.facts, ended: !function.endsInBody() || function.Body.Ended()}
	return &construct.node
}

// endsInBody: no `}` closes it.
func (function *FunctionCode) endsInBody() bool {
	return function.Form == ArrowForm && function.Returns
}

func (out *printer) tsText(text string) {
	if out.mode == JS {
		return
	}
	out.write(text)
}

func (out *printer) nonNull() {
	out.tsText("!")
	out.asserted = out.mode == TS
}

func (out *printer) annotation(of *TSType, optional bool) {
	if of == nil || out.mode == JS {
		return
	}
	if optional {
		out.write("?")
	}
	out.write(":")
	out.typeVisitor(of)
}

func (out *printer) cast(cast *typedCode) {
	if out.mode == JS {
		out.child(cast.child)
		return
	}
	out.openCast(cast.form)
	out.child(cast.child)
	out.closeCast(cast.of, cast.form)
}

func (out *printer) openCast(form CastForm) {
	if form&InParens != 0 {
		out.write("(")
	}
	if form&GroupsChild != 0 {
		out.write("(")
	}
}

func (out *printer) closeCast(of *TSType, form CastForm) {
	if form&GroupsChild != 0 {
		out.write(")")
	}
	if form&ThroughUnknown != 0 {
		out.write(" as unknown")
	}
	out.write(" as ")
	out.typeVisitor(of)
	if form&InParens != 0 {
		out.write(")")
	}
}

func (out *printer) function(function *FunctionCode) {
	if function.Form == KeywordForm {
		out.write("function")
		if function.Name != nil {
			out.write(" ")
		}
	}
	if function.Name != nil {
		out.child(function.Name)
	}
	out.write("(")
	for i, param := range function.Params {
		if i > 0 {
			out.write(",")
		}
		if param.Unread {
			out.tsText("_")
		}
		out.paramName(param)
		out.annotation(param.Type, param.Optional)
		if param.Default != "" {
			out.write("=")
			out.write(param.Default)
		}
	}
	out.write(")")
	out.annotation(function.Result, false)
	if function.Form == ArrowForm {
		out.write("=>")
	}
	if function.endsInBody() {
		out.child(function.Body)
		return
	}
	out.write("{")
	if function.Returns {
		out.write("return ")
	}
	if function.Body != nil {
		start := out.text.Len()
		out.beforeBrace(function.Body)
		if function == out.bodyOf {
			out.body = out.text.String()[start:]
		}
	}
	out.write("}")
}

func (out *printer) paramName(param Param) {
	if param.Local != nil {
		out.child(&param.Local.node)
		return
	}
	out.write("[")
	for i, local := range param.Pattern {
		if i > 0 {
			out.write(",")
		}
		out.child(&local.node)
	}
	out.write("]")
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
	if function.Name != nil && visit(function.Name) {
		return true
	}
	for _, param := range function.Params {
		if param.Local != nil && visit(&param.Local.node) {
			return true
		}
		for _, local := range param.Pattern {
			if visit(&local.node) {
				return true
			}
		}
	}
	return function.Body != nil && visit(function.Body)
}
