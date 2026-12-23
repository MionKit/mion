package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// compiledText is one walker's compile, printed as its cache entry prints it: the tree check sees the factory.
type compiledText struct {
	// lines are the hoisted lines, joined as the factory does.
	lines, inner      string
	noop, unsupported bool
}

func compileText(walker *Walker) compiledText {
	compiled := walker.Compile()
	if compiled.isUnsupported {
		return compiledText{unsupported: true}
	}
	newFactory(walker.FnName, compiled.utl, compiled.declarations, compiled.inner, walker.ClosureTypes()).slots(constants.EmitBoth)
	return compiledText{lines: codenode.Join(compiled.declarations, ";\n").Src(), inner: compiled.inner.Src(), noop: compiled.isNoop}
}

func (compiled compiledText) all() string {
	return compiled.lines + compiled.inner
}

// lineList is every hoisted line, then the inner fn, one a line.
func (compiled compiledText) lineList() string {
	return strings.Join([]string{compiled.lines, compiled.inner}, "\n")
}

// declaredLines are every line walker registered so far, used or not.
func declaredLines(walker *Walker) string {
	var lines codenode.List
	lines.Separator = ";\n"
	for _, declaration := range walker.declarations.ordered {
		lines.Item("", declaration.Node(), "")
	}
	return lines.Done().Src()
}
