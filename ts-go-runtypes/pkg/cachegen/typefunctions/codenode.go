package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

func textNode(text string) *codenode.Node {
	return codenode.Text(text)
}

// codeBuilder is spent once done runs.
type codeBuilder struct {
	nodes codenode.Builder
}

func (builder *codeBuilder) text(parts ...string) {
	builder.nodes.Text(parts...)
}

// add is codenode.Builder.Add.
func (builder *codeBuilder) add(parts ...any) {
	builder.nodes.Add(parts...)
}

func (builder *codeBuilder) code(child RTCode) {
	builder.node(child.Node)
}

func (builder *codeBuilder) node(child *codenode.Node) {
	builder.nodes.Node(child)
}

func (builder *codeBuilder) ifNode(guard *codenode.Node) {
	builder.add("if (", guard.Ungrouped(), ") ")
}

// letChild binds local to read, then child works on it in place.
func (builder *codeBuilder) letChild(local, read *codenode.Accessor, child RTCode) {
	builder.add("let ", local, " = ", read, ";")
	builder.code(fullStopCode(child))
}

func (builder *codeBuilder) done(codeType CodeType) RTCode {
	return RTCode{Node: builder.nodes.Done(), Type: codeType}
}

// identityExpr is a child that came back as the accessor it was given: it adds nothing.
func identityExpr(accessor *codenode.Accessor) RTCode {
	return RTCode{Node: accessor.Node(), Type: CodeE}
}

// isIdentityOf reports that code is accessor itself, unchanged.
func isIdentityOf(ctx *EmitContext, code RTCode, accessor *codenode.Accessor) bool {
	if identityReadHook != nil && ctx.walker != nil {
		identityReadHook(ctx.walker, code.Node, accessor)
	}
	return code.Node.Spells(accessor)
}

// dropFrame tells the tree check that the caller answers for child without printing it.
func dropFrame(ctx *EmitContext, child RTCode) {
	if frameDropHook != nil && ctx.walker != nil {
		frameDropHook(ctx.walker, child.Node)
	}
}

// returnTrueHead is a return block without its closing `return true`, for a parent that returns later.
func returnTrueHead(ctx *EmitContext, block RTCode) RTCode {
	if headReadHook != nil && ctx.walker != nil {
		headReadHook(ctx.walker, block.Node)
	}
	if head := block.Node.Head(); head != nil {
		return RTCode{Node: head, Type: CodeS}
	}
	return block
}

// textExpr is an expression mion wrote whole, with no child.
func textExpr(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeE}
}

// expr is an expression glued from texts, accessors and nodes.
func expr(parts ...any) RTCode {
	return RTCode{Node: codenode.Code(parts...), Type: CodeE}
}

// statements is expr for statements.
func statements(parts ...any) RTCode {
	return RTCode{Node: codenode.Code(parts...), Type: CodeS}
}

func around(before string, child *codenode.Node, after string, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Wrap(before, child, after), Type: codeType}
}

func wrapped(before string, child RTCode, after string, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Wrap(before, child.Node, after), Type: codeType}
}

func ifCode(guard *codenode.Node, before string, body RTCode, after string) RTCode {
	var branch codeBuilder
	branch.ifNode(guard)
	branch.text(before)
	branch.code(body)
	branch.text(after)
	return branch.done(CodeS)
}

// countLoop is `for (let i = start; i < end; i++) {body}`.
func countLoop(index *codenode.Accessor, end *codenode.Node, body RTCode) RTCode {
	return statements("for (let ", index, " = "+strconv.Itoa(index.Start())+"; ", index, " < ", end, "; ", index, "++) {", body.Node, "}")
}

// allOf joins the conditions there are, nil for none.
func allOf(conditions ...*codenode.Node) *codenode.Node {
	return codenode.Join(conditions, " && ")
}

func lengthOf(v *codenode.Accessor) *codenode.Node {
	return codenode.Wrap("", v.Node(), ".length")
}

// joinStatementCodes writes no empty statement, see codenode.Statements.
func joinStatementCodes(parts ...RTCode) RTCode {
	var statements codenode.Statements
	for _, part := range parts {
		statements.Add(part.Node)
	}
	return RTCode{Node: statements.Done(), Type: CodeS}
}

// joinedCodes is strings.Join over code results.
func joinedCodes(parts []RTCode, separator string) RTCode {
	var join codeBuilder
	for i, part := range parts {
		if i > 0 {
			join.text(separator)
		}
		join.code(part)
	}
	return join.done(CodeS)
}

// commaCodes joins array items, object entries or arguments.
func commaCodes(parts []RTCode) RTCode {
	items := codenode.List{Separator: ","}
	for _, part := range parts {
		items.Add(part.Node.Ungrouped())
	}
	return expr(items.Done())
}

// fullStopCode is codenode.Node.FullStop.
func fullStopCode(child RTCode) RTCode {
	return RTCode{Node: child.Node.FullStop(), Type: child.Type}
}
