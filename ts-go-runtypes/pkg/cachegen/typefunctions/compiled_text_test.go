package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

type printedText struct{ js, ts string }

func (text printedText) in(mode codenode.Mode) string {
	if mode == codenode.JS {
		return text.js
	}
	return text.ts
}

// String is what a failing test shows.
func (text printedText) String() string { return text.js }

func (text printedText) plus(more printedText) printedText {
	return printedText{js: text.js + more.js, ts: text.ts + more.ts}
}

func printsOf(node *codenode.Node) (text printedText) {
	text.js, _ = codenode.PrintAs(node, codenode.JS)
	text.ts, _ = codenode.PrintAs(node, codenode.TS)
	return text
}

// compiledText is one walker's compile, printed as its cache entry prints it: the tree check sees the factory.
type compiledText struct {
	// lines are the hoisted lines, joined as the factory does.
	lines, inner      printedText
	noop, unsupported bool
}

func compileText(walker *Walker) compiledText {
	compiled := walker.Compile()
	if compiled.isUnsupported {
		return compiledText{unsupported: true}
	}
	newFactory(walker.FnName, compiled.utl, compiled.declarations, compiled.inner).slots(emitModeOf(walker.Typed))
	return compiledText{lines: printsOf(codenode.Join(compiled.declarations, ";\n")), inner: printsOf(compiled.inner), noop: compiled.isNoop}
}

func emitModeOf(typed bool) constants.EmitMode {
	if typed {
		return constants.EmitTS
	}
	return constants.EmitBoth
}

func (compiled compiledText) all() printedText {
	return compiled.lines.plus(compiled.inner)
}

// lineList is every hoisted line, then the inner fn, one a line.
func (compiled compiledText) lineList() printedText {
	return compiled.lines.plus(printedText{js: "\n", ts: "\n"}).plus(compiled.inner)
}

// declaredLines are every line walker registered so far, used or not.
func declaredLines(walker *Walker) printedText {
	var lines codenode.List
	lines.Separator = ";\n"
	for _, declaration := range walker.declarations.ordered {
		lines.Item("", declaration.Node(), "")
	}
	return printsOf(lines.Done())
}
