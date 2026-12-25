package codenode

import (
	"slices"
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
	// cast is StepCast's node, its base inside: its type may spell a type name.
	cast *Node
	// name is StepMember's and StepReplaced's property.
	name     string
	position int32
	step     Step
	brackets bool
	// typed: it spells a cast or a `!`, so its TS print is not its text.
	typed bool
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
	// StepParens is its base in parentheses.
	StepParens
	// StepCast is its base and a TS-only cast.
	StepCast
	// StepNonNull is its base and a TS-only `!`.
	StepNonNull
	stepCount
)

func newAccessor(text string, step Step, base *Accessor) *Accessor {
	accessor := &Accessor{step: step, base: base}
	accessor.node = Node{kind: KindAccessor, text: text, accessor: accessor, end: endOf(text)}
	return accessor
}

// spelledFrom is newAccessor for a step that spells its base.
func (accessor *Accessor) spelledFrom(text string, step Step) *Accessor {
	made := newAccessor(text, step, accessor)
	made.typed = accessor.typed
	return made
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
		member = accessor.spelledFrom(accessor.node.text+"."+name, StepMember)
	} else {
		member = accessor.spelledFrom(accessor.node.text+"["+jsquote.Single(name)+"]", StepMember)
		member.brackets = true
	}
	member.name = name
	return member
}

// At is a fixed position.
func (accessor *Accessor) At(position int) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+strconv.Itoa(position)+"]", StepPosition)
	item.position = int32(position)
	item.brackets = true
	return item
}

// Index reads at a counter or key, cast or not.
func (accessor *Accessor) Index(index *Accessor) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+index.node.text+"]", StepIndex)
	item.index = index
	item.typed = item.typed || index.typed
	item.brackets = true
	return item
}

// FromEnd counts back from the length: 1 is the last item.
func (accessor *Accessor) FromEnd(back int) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+fromEnd(accessor.node.text, back)+"]", StepFromEnd)
	item.position = int32(back)
	item.brackets = true
	return item
}

func fromEnd(base string, back int) string {
	return "(" + base + ".length - " + strconv.Itoa(back) + ")"
}

// Unwrapped is the accessor after the code replaced it in place by its item 1.
func (accessor *Accessor) Unwrapped() *Accessor {
	unwrapped := accessor.spelledFrom(accessor.node.text, StepUnwrap)
	unwrapped.brackets = accessor.brackets
	return unwrapped
}

// Replaced is the object after the code set its member name to value.
func (accessor *Accessor) Replaced(name string, value *Accessor) *Accessor {
	replaced := accessor.spelledFrom(accessor.node.text, StepReplaced)
	replaced.name = name
	replaced.index = value
	replaced.brackets = accessor.brackets
	return replaced
}

func (accessor *Accessor) Parens() *Accessor {
	return accessor.spelledFrom("("+accessor.node.text+")", StepParens)
}

// As is the value cast to a type, TS only.
func (accessor *Accessor) As(of *TSType, form CastForm) *Accessor {
	if of == nil {
		return accessor
	}
	cast := newAccessor(accessor.node.text, StepCast, accessor)
	cast.cast, cast.typed = Cast(&accessor.node, of, form), true
	return cast
}

// NonNull asserts the value once, TS only.
func (accessor *Accessor) NonNull(typed bool) *Accessor {
	if !typed || accessor.printed().step == StepNonNull {
		return accessor
	}
	asserted := newAccessor(accessor.node.text, StepNonNull, accessor)
	asserted.typed = true
	return asserted
}

// Unasserted is the value without its own `!`.
func (accessor *Accessor) Unasserted() *Accessor {
	if accessor.step == StepNonNull {
		return accessor.base
	}
	return accessor
}

func (accessor *Accessor) spelled(mode Mode) string {
	if mode == JS || !accessor.typed {
		return accessor.node.text
	}
	out := printer{mode: mode}
	out.stepVisitor(accessor)
	return out.text.String()
}

// stepVisitor goes by the steps: the text is the JS print.
func (out *printer) stepVisitor(at *Accessor) {
	if !at.typed {
		out.write(at.node.text)
		return
	}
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
	case StepCast:
		out.nodeVisitor(at.cast)
		return
	case StepParens:
		out.write("(")
		out.stepVisitor(at.base)
		out.write(")")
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
	case StepParens, StepCast, StepNonNull:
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

// ReadsThroughCast reports a cast on the way from the local to the value: TypeScript narrows no such read.
func (accessor *Accessor) ReadsThroughCast() bool {
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return false
	case StepCast:
		return true
	case StepMember, StepPosition, StepIndex, StepFromEnd, StepUnwrap, StepReplaced, StepParens, StepNonNull:
		return accessor.base.ReadsThroughCast()
	}
	panic("unreachable")
}

// AppendLocals adds the locals the accessor spells, arguments too, left to right; never what a local was taken from.
// Every place that spells a local shares its accessor, so two locals of one name are told apart.
func (accessor *Accessor) AppendLocals(into []*Accessor) []*Accessor {
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return appendNew(into, accessor)
	case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepReplaced, StepParens, StepCast, StepNonNull:
		return accessor.base.AppendLocals(into)
	case StepIndex:
		return accessor.index.AppendLocals(accessor.base.AppendLocals(into))
	}
	panic("unreachable")
}

func appendNew(into []*Accessor, local *Accessor) []*Accessor {
	if slices.Contains(into, local) {
		return into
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
		case StepCast:
			// The cast's own child is the base, compared by this loop.
			if one, two := accessor.cast.rare.typed, other.cast.rare.typed; one.form != two.form || !sameType(one.of, two.of) {
				return false
			}
		case StepIndex, StepReplaced:
			if !accessor.index.same(other.index) {
				return false
			}
		case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepParens, StepNonNull:
		}
		accessor, other = accessor.base, other.base
	}
	return true
}
