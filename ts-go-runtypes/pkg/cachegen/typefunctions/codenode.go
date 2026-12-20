package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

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
