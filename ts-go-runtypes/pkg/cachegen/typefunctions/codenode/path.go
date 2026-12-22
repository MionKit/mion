package codenode

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// Path is a leaf spelling where a parse error's value sits, as scriptc spells it: `'$.arr['+i0+'].name'`.
// Written on the first print: some loops name their counter only after the code inside them is built.
func Path(at *Accessor) *Node {
	return &Node{kind: KindPath, accessor: at}
}

// PathOf is the value a path leaf names, else nil.
func (node *Node) PathOf() *Accessor {
	if node == nil || node.kind != KindPath {
		return nil
	}
	return node.accessor
}

// pathText spells the path from the function's argument, `$`, down to accessor.
func pathText(accessor *Accessor) string {
	var path pathWriter
	path.stepVisitor(accessor)
	if path.fixed.Len() > 0 || path.code.Len() == 0 {
		path.quote()
	}
	return path.code.String()
}

// AppendPathLocals adds the locals the path to accessor reads to into, left to right, skipping those already there.
func (accessor *Accessor) AppendPathLocals(into []*Accessor) []*Accessor {
	path := pathWriter{onlyLocals: true, locals: into}
	path.stepVisitor(accessor)
	return path.locals
}

type pathWriter struct {
	code strings.Builder
	// fixed is the text since the last local, quoted as one string.
	fixed      strings.Builder
	locals     []*Accessor
	onlyLocals bool
}

func (path *pathWriter) text(parts ...string) {
	if path.onlyLocals {
		return
	}
	for _, part := range parts {
		path.fixed.WriteString(part)
	}
}

func (path *pathWriter) quote() {
	if path.code.Len() > 0 {
		path.code.WriteByte('+')
	}
	path.code.WriteString(jsquote.Single(path.fixed.String()))
	path.fixed.Reset()
}

// read adds code that reads the locals of spelled.
func (path *pathWriter) read(code string, spelled *Accessor) {
	if path.onlyLocals {
		path.locals = spelled.AppendLocals(path.locals)
		return
	}
	path.quote()
	path.code.WriteByte('+')
	path.code.WriteString(code)
}

func (path *pathWriter) stepVisitor(at *Accessor) {
	if at == nil {
		panic("codenode: an error path has no root: an element local does not say what it holds")
	}
	switch at.step {
	case StepArgument:
		path.text("$")
		return
	case StepCounter, StepKey:
		panic("codenode: an error path names a loop variable, not a value: " + at.node.text)
	case StepElement, StepReplaced, StepView:
		path.stepVisitor(at.base)
		return
	case StepMember:
		if replacement := at.base.replacement(at.name); replacement != nil {
			path.stepVisitor(replacement)
			return
		}
		path.stepVisitor(at.base)
		// Even an unsafe key is bare, as scriptc prints it.
		path.text(".", at.name)
		return
	case StepPosition:
		path.stepVisitor(at.base)
		path.text("[", strconv.Itoa(int(at.position)), "]")
		return
	case StepIndex:
		path.stepVisitor(at.base)
		index := at.index
		for index.step == StepView {
			index = index.base
		}
		if index.step == StepKey {
			path.text(".")
			path.read(index.node.text, index)
			return
		}
		path.text("[")
		path.read(index.node.text, index)
		path.text("]")
		return
	case StepFromEnd:
		path.stepVisitor(at.base)
		path.text("[")
		path.read(fromEnd(at.base, int(at.position)), at.base)
		path.text("]")
		return
	case StepUnwrap:
		path.stepVisitor(at.base)
		path.text("[1]")
		return
	}
	panic("unreachable")
}

// replacement is the value member name of the object was last set to, nil while it is the object's own.
func (accessor *Accessor) replacement(name string) *Accessor {
	if accessor == nil {
		return nil
	}
	switch accessor.step {
	case StepReplaced:
		if accessor.name == name {
			return accessor.index
		}
		return accessor.base.replacement(name)
	case StepElement, StepView:
		return accessor.base.replacement(name)
	case StepArgument, StepCounter, StepKey, StepMember, StepPosition, StepIndex, StepFromEnd, StepUnwrap:
		return nil
	}
	panic("unreachable")
}

// PassPathLocals gives each hoisted function the loop variables its paths read and its scope lacks, as parameters
// its call passes on. declarations are in hoist order, so a function comes after those it calls.
func PassPathLocals(declarations []*Declaration, annotation func(local *Accessor) string) {
	type grown struct {
		declaration *Declaration
		added       []*Accessor
	}
	var functions []grown
	for _, declaration := range declarations {
		if declaration.params == nil {
			continue
		}
		reads := pathReads{}
		reads.nodeVisitor(declaration.value[0])
		wanted := reads.locals
		for _, callee := range functions {
			if slices.Contains(reads.calls, callee.declaration) {
				for _, local := range callee.added {
					wanted = appendNew(wanted, local)
				}
			}
		}
		// A local in scope is a parameter or declared by the function, so its code spells it.
		added := slices.DeleteFunc(wanted, func(local *Accessor) bool { return ReadsLocal(declaration.value[0], local) })
		if len(added) > 0 {
			functions = append(functions, grown{declaration: declaration, added: added})
		}
	}
	// Only now: a call that passes a local on spells it, as if its caller had it.
	for _, function := range functions {
		var params, args []any
		for _, local := range function.added {
			params = append(params, ",", local, annotation(local))
			args = append(args, ",", local)
		}
		function.declaration.params.insert(params...)
		function.declaration.call.insert(args...)
	}
}

// pathReads is what the paths in a function's code read, and the hoisted lines the code names.
type pathReads struct {
	locals []*Accessor
	calls  []*Declaration
}

func (reads *pathReads) nodeVisitor(node *Node) {
	switch node.kind {
	case KindText, KindAccessor:
		return
	case KindPath:
		reads.locals = node.accessor.AppendPathLocals(reads.locals)
		return
	case KindReference:
		reads.calls = append(reads.calls, node.rare.declaration)
		return
	case KindGlue:
		for _, piece := range node.glue.pieces {
			reads.nodeVisitor(piece.child)
		}
		return
	case KindDeclaration:
		reads.nodeVisitor(node.rare.declaration.value[0])
		return
	}
	panic("unreachable")
}

// ReadsLocal reports node's code spells local; a hoisted function it calls is not node's code.
// A path is skipped: the throw around it spells the same value.
func ReadsLocal(node *Node, local *Accessor) bool {
	if node == nil {
		return false
	}
	switch node.kind {
	case KindText, KindReference, KindPath:
		return false
	case KindAccessor:
		return slices.ContainsFunc(node.accessor.AppendLocals(nil), func(read *Accessor) bool { return read.node.text == local.node.text })
	case KindGlue:
		for _, piece := range node.glue.pieces {
			if ReadsLocal(piece.child, local) {
				return true
			}
		}
		return false
	case KindDeclaration:
		return ReadsLocal(node.rare.declaration.value[0], local)
	}
	panic("unreachable")
}
