package typefunctions

import (
	"strings"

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

func (builder *codeBuilder) code(child RTCode) {
	builder.nodes.Node(child.Node)
}

func (builder *codeBuilder) letChild(elVar, src string, child RTCode) {
	builder.text("let ", elVar, " = ", src, ";")
	builder.code(fullStopCode(child))
}

func (builder *codeBuilder) done(codeType CodeType) RTCode {
	return RTCode{Node: builder.nodes.Done(), Type: codeType}
}

// constantCode is a constant `true` or `false` expression, a fact parents read instead of its print.
func constantCode(value bool) RTCode {
	if value {
		return RTCode{Node: codenode.True(), Type: CodeE}
	}
	return RTCode{Node: codenode.False(), Type: CodeE}
}

// identityExpr is a child that came back as the accessor it was given: it adds nothing.
func identityExpr(accessor string) RTCode {
	return RTCode{Node: codenode.Identity(accessor), Type: CodeE}
}

// isIdentityOf reports that code is accessor itself, unchanged.
func isIdentityOf(code RTCode, accessor string) bool {
	return code.Node.Accessor() == accessor
}

// guardedCode is the block `if (condition) {body}`.
func guardedCode(condition string, body RTCode, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Guarded(condition, body.Node), Type: codeType}
}

// isGuardedBy reports that code is the block `if (condition) {…}` and nothing more.
func isGuardedBy(ctx *EmitContext, code RTCode, condition string) bool {
	if guardReadHook != nil && ctx.walker != nil {
		guardReadHook(ctx.walker, code.Node, condition)
	}
	return code.Node.Guard() == condition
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

// textStatements is statements mion wrote whole, with no child.
func textStatements(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeS}
}

// textBlock is a return block mion wrote whole, with no child.
func textBlock(text string) RTCode {
	return RTCode{Node: textNode(text), Type: CodeRB}
}

func wrapped(before string, child RTCode, after string, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Wrap(before, child.Node, after), Type: codeType}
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

// trimmedCode is strings.TrimSpace over a code result: the child stays listed unless the trim changes its print.
func trimmedCode(child RTCode) RTCode {
	printed := child.Src()
	trimmed := strings.TrimSpace(printed)
	if trimmed == printed {
		return child
	}
	return RTCode{Node: textNode(trimmed), Type: child.Type}
}

func withEnd(child RTCode, end string) RTCode {
	if end == "" {
		return child
	}
	return wrapped("", child, end, child.Type)
}

func textCodes(parts []string) []RTCode {
	codes := make([]RTCode, len(parts))
	for i, part := range parts {
		codes[i] = RTCode{Node: textNode(part), Type: CodeS}
	}
	return codes
}
