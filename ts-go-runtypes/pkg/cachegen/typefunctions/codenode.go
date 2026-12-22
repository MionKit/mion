package typefunctions

import (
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
	builder.text("if (")
	builder.node(guard)
	builder.text(") ")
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

// guardedCode is the block `if (condition) {body}`.
func guardedCode(condition *codenode.Node, body RTCode, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Guarded(condition, body.Node), Type: codeType}
}

// isGuardedBy reports that code is the block `if (condition) {…}` and nothing more.
func isGuardedBy(ctx *EmitContext, code RTCode, condition *codenode.Node) bool {
	if guardReadHook != nil && ctx.walker != nil {
		guardReadHook(ctx.walker, code.Node, condition)
	}
	guard := code.Node.Guard()
	return guard != nil && codenode.SameBuild(guard, condition)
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

// textStatements is statements mion wrote whole, with no child.
func textStatements(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeS}
}

// textBlock is a return block mion wrote whole, with no child.
func textBlock(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeRB}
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
func countLoop(index *codenode.Accessor, start string, end *codenode.Node, body RTCode) RTCode {
	return statements("for (let ", index, " = "+start+"; ", index, " < ", end, "; ", index, "++) {", body.Node, "}")
}

// allOf joins the conditions there are, nil for none.
func allOf(conditions ...*codenode.Node) *codenode.Node {
	return codenode.Join(conditions, " && ")
}

func lengthOf(v *codenode.Accessor) *codenode.Node {
	return codenode.Wrap("", v.Node(), ".length")
}

// joinStatementCodes never writes `;;`.
func joinStatementCodes(parts ...RTCode) RTCode {
	kept := make([]RTCode, 0, len(parts))
	for _, part := range parts {
		if !part.IsEmpty() {
			kept = append(kept, part)
		}
	}
	switch len(kept) {
	case 0:
		return RTCode{Type: CodeS}
	case 1:
		kept[0].Type = CodeS
		return kept[0]
	}
	var join codeBuilder
	for _, part := range kept[:len(kept)-1] {
		join.code(part)
		join.text(missingEnd(part))
	}
	join.code(kept[len(kept)-1])
	return join.done(CodeS)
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

// endStatementCode, unlike fullStopCode, also adds `;` after `}`.
func endStatementCode(child RTCode) RTCode {
	return withEnd(child, missingEnd(child))
}

// fullStopCode ends a snippet with `;` unless it already ends in `;` or `}`, so the next statement can follow it.
func fullStopCode(child RTCode) RTCode {
	return withEnd(child, fullStop(child))
}

// missingEnd, unlike fullStop, is also `;` after `}`, and for no child.
func missingEnd(child RTCode) string {
	if child.Node.End() == codenode.EndSemicolon {
		return ""
	}
	return ";"
}

// fullStop is the `;` a statement needs before the next one: none after `;` or `}`, none for no child.
func fullStop(child RTCode) string {
	if child.IsEmpty() || child.Node.End() != codenode.EndOther {
		return ""
	}
	return ";"
}

func withEnd(child RTCode, end string) RTCode {
	if end == "" {
		return child
	}
	return wrapped("", child, end, child.Type)
}
