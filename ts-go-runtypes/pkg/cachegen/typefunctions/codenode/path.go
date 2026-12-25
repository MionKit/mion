package codenode

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// Path is a leaf spelling where a parse error's value sits, as scriptc spells it: `'$.arr['+i0+'].name'`.
// Written here, so every value between at and the root must already say what it holds.
func Path(at *Accessor) *Node {
	path := &Node{kind: KindPath, accessor: at}
	written := writePath(at, JS)
	path.text = written.code.String()
	if len(written.locals) == 0 {
		return path
	}
	facts := &pathFacts{locals: written.locals}
	if written.typed {
		typed := writePath(at, TS)
		facts.ts = typed.code.String()
	}
	path.rare = &rareFacts{path: facts}
	return path
}

// pathFacts are nil for a path that reads no local.
type pathFacts struct {
	// locals are what the path reads, arguments too, left to right.
	locals []*Accessor
	// ts is the TS print of a path that spells a cast or a `!`, else "".
	ts string
}

// PathOf is the value a path leaf names, else nil.
func (node *Node) PathOf() *Accessor {
	if node == nil || node.kind != KindPath {
		return nil
	}
	return node.accessor
}

func writePath(at *Accessor, mode Mode) *pathWriter {
	path := &pathWriter{mode: mode}
	path.stepVisitor(at)
	if path.fixed.Len() > 0 || path.code.Len() == 0 {
		path.quote()
	}
	return path
}

func (node *Node) pathText(mode Mode) string {
	if mode == TS && node.rare != nil && node.rare.path.ts != "" {
		return node.rare.path.ts
	}
	return node.text
}

// AppendPathLocals adds to into, left to right, each new local the path to accessor reads, arguments too.
func (accessor *Accessor) AppendPathLocals(into []*Accessor) []*Accessor {
	path := pathWriter{onlyReads: true, locals: into}
	path.stepVisitor(accessor)
	return path.locals
}

type pathWriter struct {
	code strings.Builder
	// fixed is the text since the last local, quoted as one string.
	fixed strings.Builder
	mode  Mode
	// typed: the path spells a cast or a `!`.
	typed bool
	// onlyReads writes no text.
	onlyReads bool
	locals    []*Accessor
}

func (path *pathWriter) text(parts ...string) {
	if path.onlyReads {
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

// read adds code that reads spelled.
func (path *pathWriter) read(code string, spelled *Accessor) {
	path.locals = spelled.AppendLocals(path.locals)
	if path.onlyReads {
		return
	}
	path.typed = path.typed || spelled.typed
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
	case StepElement, StepReplaced, StepParens, StepCast, StepNonNull:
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
		for index.step == StepParens || index.step == StepCast || index.step == StepNonNull {
			index = index.base
		}
		if index.step == StepKey {
			path.text(".")
			path.read(index.spelled(path.mode), index)
			return
		}
		path.text("[")
		path.read(index.spelled(path.mode), index)
		path.text("]")
		return
	case StepFromEnd:
		path.stepVisitor(at.base)
		path.text("[")
		path.read(fromEnd(at.base.spelled(path.mode), int(at.position)), at.base)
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
	case StepElement, StepParens, StepCast, StepNonNull:
		return accessor.base.replacement(name)
	case StepArgument, StepCounter, StepKey, StepMember, StepPosition, StepIndex, StepFromEnd, StepUnwrap:
		return nil
	}
	panic("unreachable")
}

// PassPathLocals makes each local a hoisted function's paths read, and its scope lacks, a parameter its call passes.
// declarations are in hoist order, so a function comes after those it calls.
func PassPathLocals(declarations []*Declaration, typeOf func(local *Accessor) *TSType) {
	type grown struct {
		declaration *Declaration
		added       []*Accessor
	}
	var functions []grown
	for _, declaration := range declarations {
		if declaration.call == nil {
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
	// Inserted last: a local passed in a call would read as one its caller has.
	for _, function := range functions {
		var args []any
		for _, local := range function.added {
			function.declaration.value[0].addParam(Param{Local: local, Type: typeOf(local), Optional: true})
			args = append(args, ",", local)
		}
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
	case KindText, KindAccessor, KindTypeName, KindAnnotation, KindTypeArguments:
		return
	case KindCast, KindNonNull, KindUnread, KindFunction:
		node.rare.typed.anyChild(func(child *Node) bool {
			reads.nodeVisitor(child)
			return false
		})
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

// ReadsLocal reports node's code spells local, an argument or a loop's; a hoisted function it calls is not node's code.
// A path is skipped: the throw around it spells the same value.
func ReadsLocal(node *Node, local *Accessor) bool {
	return readsLocal(node, local, false)
}

func readsLocal(node *Node, local *Accessor, inPaths bool) bool {
	if node == nil {
		return false
	}
	switch node.kind {
	case KindText, KindReference, KindTypeName, KindAnnotation, KindTypeArguments:
		return false
	case KindCast, KindNonNull, KindUnread, KindFunction:
		return node.rare.typed.anyChild(func(child *Node) bool { return readsLocal(child, local, inPaths) })
	case KindPath:
		return inPaths && node.rare != nil &&
			slices.ContainsFunc(node.rare.path.locals, func(read *Accessor) bool { return read.spellsLocal(local) })
	case KindAccessor:
		return node.accessor.spellsLocal(local)
	case KindGlue:
		for _, piece := range node.glue.pieces {
			if readsLocal(piece.child, local, inPaths) {
				return true
			}
		}
		return false
	case KindDeclaration:
		return readsLocal(node.rare.declaration.value[0], local, inPaths)
	}
	panic("unreachable")
}
