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
	builder.nodes.Node(child.AsNode())
}

func (builder *codeBuilder) letChild(elVar, src string, child RTCode) {
	builder.text("let ", elVar, " = ", src, ";")
	builder.code(fullStopCode(child))
}

func (builder *codeBuilder) done(codeType CodeType) RTCode {
	return RTCode{Node: builder.nodes.Done(), Type: codeType}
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
	return RTCode{Node: codenode.Wrap(before, child.AsNode(), after), Type: codeType}
}

// joinStatementCodes is joinStatements over code results; it prints each part but the last now, to read its last byte.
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
		join.text(missingStatementEnd(part.Src()))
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

// endStatementCode is endStatement over a code result.
func endStatementCode(child RTCode) RTCode {
	return withEnd(child, missingStatementEnd(child.Src()))
}

// fullStopCode ends a snippet with `;` unless it already ends in `;` or `}`, so the next statement can follow it.
func fullStopCode(child RTCode) RTCode {
	return withEnd(child, missingFullStop(child.Src()))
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

// codeForWalker prints a node for a text-mode walker, whose emitters still read Code; a shared entry point's exit.
func (ctx *EmitContext) codeForWalker(code RTCode) RTCode {
	if code.Node == nil || (ctx.walker != nil && ctx.walker.options.returnsNodes) {
		return code
	}
	return RTCode{Code: code.Src(), Type: code.Type}
}

func withEnd(child RTCode, end string) RTCode {
	if end == "" {
		return child
	}
	return wrapped("", child, end, child.Type)
}

// missingStatementEnd, unlike missingFullStop, also adds `;` after `}`; it reads the last byte mion wrote, never a user string.
func missingStatementEnd(code string) string {
	if strings.HasSuffix(code, ";") {
		return ""
	}
	return ";"
}

func textCodes(parts []string) []RTCode {
	codes := make([]RTCode, len(parts))
	for i, part := range parts {
		codes[i] = RTCode{Node: textNode(part), Type: CodeS}
	}
	return codes
}
