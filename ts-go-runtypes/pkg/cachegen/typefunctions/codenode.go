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

func (builder *codeBuilder) done(codeType CodeType) RTCode {
	return RTCode{Node: builder.nodes.Done(), Type: codeType}
}

func wrapped(before string, child RTCode, after string, codeType CodeType) RTCode {
	return RTCode{Node: codenode.Wrap(before, child.AsNode(), after), Type: codeType}
}

// joinStatementCodes is joinStatements over code results: empty parts drop unprinted, a lone part comes back as is.
// It prints each part but the last now, to read its last byte.
func joinStatementCodes(codeType CodeType, parts ...RTCode) RTCode {
	kept := make([]RTCode, 0, len(parts))
	for _, part := range parts {
		if !part.IsEmpty() {
			kept = append(kept, part)
		}
	}
	switch len(kept) {
	case 0:
		return RTCode{Type: codeType}
	case 1:
		kept[0].Type = codeType
		return kept[0]
	}
	var join codeBuilder
	for _, part := range kept[:len(kept)-1] {
		join.code(part)
		join.text(missingStatementEnd(part.Src()))
	}
	join.code(kept[len(kept)-1])
	return join.done(codeType)
}

// endStatementCode is child plus the `;` endStatement adds; child itself when it adds none.
func endStatementCode(child RTCode) RTCode {
	return withEnd(child, missingStatementEnd(child.Src()))
}

// fullStopCode is child plus the `;` addFullStop adds; child itself when it adds none.
func fullStopCode(child RTCode) RTCode {
	return withEnd(child, missingFullStop(child.Src()))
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
