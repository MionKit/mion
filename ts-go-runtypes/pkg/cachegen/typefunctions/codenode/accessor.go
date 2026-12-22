package codenode

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// Accessor is a value of the walked input as the code spells it: `v`, `v.arr[i0]`, `el0`. Immutable but for one Bind.
// Every place that spells it shares its leaf node, so a walk over the tree finds which locals the code reads.
type Accessor struct {
	node Node
	// base is what it is read from: for an element, the value it holds; for a key, the object (nil: not known).
	base *Accessor
	// index is what StepIndex reads at, or the value StepReplaced put in.
	index *Accessor
	// cast is kept as a node: it may spell a type name. As's is the whole cast value, Cast's only what follows the base.
	cast *Node
	// name is StepMember's and StepReplaced's property.
	name string
	// position is also the length of the text StepView puts before its base.
	position int32
	step     Step
	brackets bool
}

// Step is how an accessor is made from its base.
type Step uint8

const (
	// StepArgument is a parameter of the function being built.
	StepArgument Step = iota
	// StepCounter is a loop's index local.
	StepCounter
	// StepKey is a for-in loop's key local.
	StepKey
	// StepElement is a local holding a value of the input.
	StepElement
	// StepMember is `base.name`.
	StepMember
	// StepPosition is `base[2]`.
	StepPosition
	// StepIndex is `base[i0]`.
	StepIndex
	// StepFromEnd is `base[(base.length - 2)]`.
	StepFromEnd
	// StepUnwrap spells its base, after an in-place `base = base[1]`.
	StepUnwrap
	// StepReplaced spells its base, an object whose member the code since set to another value.
	StepReplaced
	// StepView is fixed text around its base that reads the same value: a TS-only cast, parentheses.
	StepView
	// StepNonNull is its base and a TS-only `!`.
	StepNonNull
	stepCount
)

func newAccessor(text string, step Step, base *Accessor) *Accessor {
	accessor := &Accessor{step: step, base: base}
	accessor.node = Node{kind: KindAccessor, text: text, accessor: accessor, end: endOf(text)}
	return accessor
}

func Argument(name string) *Accessor { return newAccessor(name, StepArgument, nil) }

func Counter(name string, start int) *Accessor {
	counter := newAccessor(name, StepCounter, nil)
	counter.position = int32(start)
	return counter
}

func Key(name string, of *Accessor) *Accessor { return newAccessor(name, StepKey, of) }

func Element(name string, of *Accessor) *Accessor { return newAccessor(name, StepElement, of) }

// Bind says, once, what an element holds, when that is known only after the code reading it is built.
func (accessor *Accessor) Bind(to *Accessor) {
	if accessor.step != StepElement || accessor.base != nil {
		panic("codenode: only an element bound to nothing yet can be bound: " + accessor.node.text)
	}
	accessor.base = to
}

// Member is `.name`, or `['name']` for a name that is no identifier.
func (accessor *Accessor) Member(name string, safe bool) *Accessor {
	var member *Accessor
	if safe && name != "" {
		member = newAccessor(accessor.node.text+"."+name, StepMember, accessor)
	} else {
		member = newAccessor(accessor.node.text+"["+jsquote.Single(name)+"]", StepMember, accessor)
		member.brackets = true
	}
	member.name = name
	return member
}

// At is a fixed position.
func (accessor *Accessor) At(position int) *Accessor {
	item := newAccessor(accessor.node.text+"["+strconv.Itoa(position)+"]", StepPosition, accessor)
	item.position = int32(position)
	item.brackets = true
	return item
}

// Index reads at a counter or key, or at a view of one.
func (accessor *Accessor) Index(index *Accessor) *Accessor {
	item := newAccessor(accessor.node.text+"["+index.node.text+"]", StepIndex, accessor)
	item.index = index
	item.brackets = true
	return item
}

// FromEnd counts back from the length: 1 is the last item.
func (accessor *Accessor) FromEnd(back int) *Accessor {
	item := newAccessor(accessor.node.text+"["+fromEnd(accessor.node.text, back)+"]", StepFromEnd, accessor)
	item.position = int32(back)
	item.brackets = true
	return item
}

func fromEnd(base string, back int) string {
	return "(" + base + ".length - " + strconv.Itoa(back) + ")"
}

// Unwrapped is the accessor after the code replaced it in place by its item 1.
func (accessor *Accessor) Unwrapped() *Accessor {
	unwrapped := newAccessor(accessor.node.text, StepUnwrap, accessor)
	unwrapped.brackets = accessor.brackets
	return unwrapped
}

// Replaced is the object after the code set its member name to value.
func (accessor *Accessor) Replaced(name string, value *Accessor) *Accessor {
	replaced := newAccessor(accessor.node.text, StepReplaced, accessor)
	replaced.name = name
	replaced.index = value
	replaced.brackets = accessor.brackets
	return replaced
}

// View is the same value inside fixed text; no text is the accessor itself.
func (accessor *Accessor) View(before, after string) *Accessor {
	if before == "" && after == "" {
		return accessor
	}
	view := newAccessor(before+accessor.node.text+after, StepView, accessor)
	view.position = int32(len(before))
	return view
}

// As is the value cast to a type, TS only; no type is the accessor itself.
func (accessor *Accessor) As(of *TSType, form CastForm) *Accessor {
	if of == nil {
		return accessor
	}
	cast := Cast(&accessor.node, of, form)
	view := newAccessor(cast.Src(), StepView, accessor)
	view.cast = cast
	return view
}

// Cast is View with a TS-only cast that may spell type names; no cast is the accessor itself.
func (accessor *Accessor) Cast(before string, cast *Node) *Accessor {
	if cast == nil {
		return accessor
	}
	view := accessor.View(before, cast.Src())
	view.cast = cast
	return view
}

// castHoldsBase reports As built the view, so its cast prints the base too.
func (accessor *Accessor) castHoldsBase() bool {
	return accessor.cast != nil && accessor.cast.kind == KindCast
}

// NonNull asserts the value once, TS only; untyped output takes the accessor itself.
func (accessor *Accessor) NonNull(typed bool) *Accessor {
	if !typed || accessor.printed().step == StepNonNull {
		return accessor
	}
	return newAccessor(accessor.node.text+Mark+"!"+Mark, StepNonNull, accessor)
}

// spelled is the accessor's text in a mode.
func (accessor *Accessor) spelled(mode Mode) string {
	if mode == Marked {
		return accessor.node.text
	}
	out := printer{mode: mode}
	out.stepVisitor(accessor)
	return out.text.String()
}

// stepVisitor writes an accessor from its steps, since its kept text is the marked one.
func (out *printer) stepVisitor(at *Accessor) {
	switch at.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		out.write(at.node.text)
		return
	case StepMember:
		out.stepVisitor(at.base)
		if at.brackets {
			out.write("[" + jsquote.Single(at.name) + "]")
		} else {
			out.write("." + at.name)
		}
		return
	case StepPosition:
		out.stepVisitor(at.base)
		out.write("[" + strconv.Itoa(int(at.position)) + "]")
		return
	case StepIndex:
		out.stepVisitor(at.base)
		out.write("[")
		out.stepVisitor(at.index)
		out.write("]")
		return
	case StepFromEnd:
		out.stepVisitor(at.base)
		out.write("[")
		out.write(fromEnd(at.base.spelled(out.mode), int(at.position)))
		out.write("]")
		return
	case StepUnwrap, StepReplaced:
		out.stepVisitor(at.base)
		return
	case StepNonNull:
		out.stepVisitor(at.base)
		out.tsText("!")
		return
	case StepView:
		if at.castHoldsBase() {
			out.nodeVisitor(at.cast)
			return
		}
		out.write(at.node.text[:at.position])
		out.stepVisitor(at.base)
		if at.cast != nil {
			out.nodeVisitor(at.cast)
		} else {
			out.write(at.node.text[int(at.position)+len(at.base.node.text):])
		}
		return
	}
	panic("unreachable")
}

// printed skips the steps that spell their base.
func (accessor *Accessor) printed() *Accessor {
	for accessor.step == StepUnwrap || accessor.step == StepReplaced {
		accessor = accessor.base
	}
	return accessor
}

func (accessor *Accessor) Node() *Node { return &accessor.node }

func (accessor *Accessor) Text() string { return accessor.node.text }

func (accessor *Accessor) Step() Step { return accessor.step }

func (accessor *Accessor) Base() *Accessor { return accessor.base }

// Item is what StepIndex reads at, or the value StepReplaced put in, else nil.
func (accessor *Accessor) Item() *Accessor { return accessor.index }

// Name is StepMember's and StepReplaced's property name.
func (accessor *Accessor) Name() string { return accessor.name }

func (accessor *Accessor) Start() int {
	if accessor.step != StepCounter {
		panic("codenode: only a counter starts: " + accessor.node.text)
	}
	return int(accessor.position)
}

// Position is StepPosition's index, or how far StepFromEnd counts back.
func (accessor *Accessor) Position() int { return int(accessor.position) }

// InBrackets reports the accessor's last step is spelled `[…]`, so TypeScript may type it as undefined.
func (accessor *Accessor) InBrackets() bool { return accessor.brackets }

// IsName reports the accessor prints one bare name.
func (accessor *Accessor) IsName() bool {
	step := accessor.printed().step
	return step == StepArgument || step == StepCounter || step == StepKey || step == StepElement
}

// IsDirectRead reports a name and plain reads from it, which takes ` as T` with no parentheses.
// Brackets inside brackets need none either: saying no only keeps the generated text stable.
func (accessor *Accessor) IsDirectRead() bool { return accessor.isDirectRead(false) }

func (accessor *Accessor) isDirectRead(insideBrackets bool) bool {
	if insideBrackets && accessor.brackets {
		return false
	}
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return true
	case StepView, StepNonNull:
		return false
	case StepMember:
		if accessor.brackets && strings.ContainsAny(accessor.name, "[]") {
			return false
		}
		return accessor.base.isDirectRead(insideBrackets)
	case StepFromEnd:
		return accessor.base.isDirectRead(true)
	case StepPosition, StepIndex, StepUnwrap, StepReplaced:
		return accessor.base.isDirectRead(insideBrackets)
	}
	panic("unreachable")
}

// AppendLocals adds the locals the accessor spells, left to right.
// A local is its own only read, never what it was taken from.
func (accessor *Accessor) AppendLocals(into []*Accessor) []*Accessor {
	switch accessor.step {
	case StepArgument:
		return into
	case StepCounter, StepKey, StepElement:
		return appendNew(into, accessor)
	case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepReplaced, StepView, StepNonNull:
		return accessor.base.AppendLocals(into)
	case StepIndex:
		return accessor.index.AppendLocals(accessor.base.AppendLocals(into))
	}
	panic("unreachable")
}

func appendNew(into []*Accessor, local *Accessor) []*Accessor {
	for _, known := range into {
		if known.node.text == local.node.text {
			return into
		}
	}
	return append(into, local)
}

// Accessor is the one a leaf spells, else nil.
func (node *Node) Accessor() *Accessor {
	if node == nil || node.kind != KindAccessor {
		return nil
	}
	return node.accessor
}

// Spells reports node is accessor and nothing more.
func (node *Node) Spells(accessor *Accessor) bool {
	spelled := node.Accessor()
	return spelled != nil && spelled.same(accessor)
}

// same: built by the same steps means the same value; a local is its name alone, unique in a walk.
func (accessor *Accessor) same(other *Accessor) bool {
	for accessor != other {
		if accessor == nil || other == nil || accessor.step != other.step ||
			accessor.name != other.name || accessor.position != other.position || accessor.brackets != other.brackets {
			return false
		}
		switch accessor.step {
		case StepArgument, StepCounter, StepKey, StepElement:
			return accessor.node.text == other.node.text
		case StepView:
			// The text around the base is kept in the print alone.
			if accessor.node.text != other.node.text {
				return false
			}
		case StepIndex, StepReplaced:
			if !accessor.index.same(other.index) {
				return false
			}
		case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepNonNull:
		}
		accessor, other = accessor.base, other.base
	}
	return true
}
