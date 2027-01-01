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
	path := pathWriter{locals: into}
	path.stepVisitor(accessor)
	return path.locals
}

type pathWriter struct {
	code strings.Builder
	// fixed is the text since the last local, quoted as one string.
	fixed strings.Builder
	mode  Mode
	// typed: the path spells a cast or a `!`.
	typed  bool
	locals []*Accessor
}

func (path *pathWriter) text(parts ...string) {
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
	path.typed = path.typed || spelled.typed
	path.quote()
	path.code.WriteByte('+')
	path.code.WriteString(code)
}

//mion:visitor TestPath_WalksEveryStep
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
	case StepElement, StepReplaced, StepCast, StepNonNull, StepNumber:
		path.stepVisitor(at.base)
		return
	case StepMember, StepOptionalMember:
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
		for index.step == StepCast || index.step == StepNonNull {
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
		path.read("("+fromEnd(at.base.spelled(path.mode), int(at.position))+")", at.base)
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
	case StepElement, StepCast, StepNonNull, StepNumber:
		return accessor.base.replacement(name)
	case StepArgument, StepCounter, StepKey, StepMember, StepOptionalMember, StepPosition, StepIndex, StepFromEnd, StepUnwrap:
		return nil
	}
	panic("unreachable")
}

// ReadsLocal reports node's code or error paths read local; a hoisted function it calls is not node's code.
func ReadsLocal(node *Node, local *Accessor) bool {
	return len(LocalsRead(node, []*Accessor{local})) > 0
}

// LocalsRead keeps, in their order, the locals node reads as ReadsLocal says.
func LocalsRead(node *Node, locals []*Accessor) []*Accessor {
	if node == nil || len(locals) == 0 {
		return nil
	}
	reads := localReads{locals: locals, isRead: make([]bool, len(locals)), unread: len(locals)}
	if reads.nodeVisitor(node) {
		return locals
	}
	var read []*Accessor
	for i, local := range locals {
		if reads.isRead[i] {
			read = append(read, local)
		}
	}
	return read
}

type localReads struct {
	locals []*Accessor
	isRead []bool
	unread int
	// spelled is reused by every accessor of the walk.
	spelled []*Accessor
}

// nodeVisitor stops, answering true, once every local is read.
//
//mion:visitor TestKindWalks_KnowEveryKind
func (reads *localReads) nodeVisitor(node *Node) bool {
	switch node.kind {
	case KindText, KindReference, KindTypeName, KindAnnotation, KindTypeArguments:
		return false
	case KindCast, KindNonNull, KindUnread, KindFunction:
		return node.rare.typed.anyChild(reads.nodeVisitor)
	case KindPath:
		if node.rare == nil {
			return false
		}
		return reads.mark(node.rare.path.locals)
	case KindAccessor:
		reads.spelled = node.accessor.AppendLocals(reads.spelled[:0])
		return reads.mark(reads.spelled)
	case KindGlue:
		for _, piece := range node.glue.pieces {
			if reads.nodeVisitor(piece.child) {
				return true
			}
		}
		return false
	case KindDeclaration:
		value := node.rare.declaration.value[0]
		return value != nil && reads.nodeVisitor(value)
	}
	panic("unreachable")
}

func (reads *localReads) mark(spelled []*Accessor) bool {
	for i, local := range reads.locals {
		if !reads.isRead[i] && slices.Contains(spelled, local) {
			reads.isRead[i] = true
			reads.unread--
		}
	}
	return reads.unread == 0
}
