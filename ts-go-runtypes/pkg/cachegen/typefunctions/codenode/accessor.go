package codenode

import (
	"slices"
	"strconv"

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
	// castTo and form are StepCast's.
	castTo *TSType
	// name is a member step's and StepReplaced's property.
	name     string
	position int32
	step     Step
	form     CastForm
	// brackets: a member step is `['name']`.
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
	// StepOptionalMember is `base?.name`.
	StepOptionalMember
	// StepPosition is `base[2]`.
	StepPosition
	// StepIndex is `base[i0]`.
	StepIndex
	// StepFromEnd is `base[base.length - 2]`.
	StepFromEnd
	// StepUnwrap spells its base, after an in-place `base = base[1]`.
	StepUnwrap
	// StepReplaced spells its base, an object whose member the code since set to another value.
	StepReplaced
	// StepCast is its base and a TS-only cast.
	StepCast
	// StepNonNull is its base and a TS-only `!`.
	StepNonNull
	// StepNumber is a key read as a number, `(+k0)`.
	StepNumber
	stepCount
)

func newAccessor(text string, step Step, base *Accessor) *Accessor {
	accessor := &Accessor{step: step, base: base}
	accessor.node = Node{kind: KindAccessor, text: text, accessor: accessor, ended: endsStatement(text)}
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
	return accessor.member(StepMember, name, safe)
}

// OptionalMember is `?.name`: undefined when the value itself is.
func (accessor *Accessor) OptionalMember(name string, safe bool) *Accessor {
	return accessor.member(StepOptionalMember, name, safe)
}

func (accessor *Accessor) member(step Step, name string, safe bool) *Accessor {
	inBrackets := !safe || name == ""
	member := accessor.spelledFrom(accessor.node.text+memberRead(step, name, inBrackets), step)
	member.name, member.brackets = name, inBrackets
	return member
}

func memberRead(step Step, name string, inBrackets bool) string {
	switch {
	case !inBrackets && step == StepOptionalMember:
		return "?." + name
	case !inBrackets:
		return "." + name
	case step == StepOptionalMember:
		return "?.[" + jsquote.Single(name) + "]"
	}
	return "[" + jsquote.Single(name) + "]"
}

// Present is a StepOptionalMember as a plain member, for code that runs only when it is there; any other is itself.
func (accessor *Accessor) Present() *Accessor {
	if accessor.step != StepOptionalMember {
		return accessor
	}
	return accessor.base.Member(accessor.name, !accessor.brackets)
}

// At is a fixed position.
func (accessor *Accessor) At(position int) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+strconv.Itoa(position)+"]", StepPosition)
	item.position = int32(position)
	return item
}

// Index reads at a counter or key, cast or not.
func (accessor *Accessor) Index(index *Accessor) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+index.node.text+"]", StepIndex)
	item.index = index
	item.typed = item.typed || index.typed
	return item
}

// FromEnd counts back from the length: 1 is the last item.
func (accessor *Accessor) FromEnd(back int) *Accessor {
	item := accessor.spelledFrom(accessor.node.text+"["+fromEnd(accessor.node.text, back)+"]", StepFromEnd)
	item.position = int32(back)
	return item
}

func fromEnd(base string, back int) string {
	return base + ".length-" + strconv.Itoa(back)
}

// Unwrapped is the accessor after the code replaced it in place by its item 1.
func (accessor *Accessor) Unwrapped() *Accessor {
	return accessor.spelledFrom(accessor.node.text, StepUnwrap)
}

// Replaced is the object after the code set its member name to value.
func (accessor *Accessor) Replaced(name string, value *Accessor) *Accessor {
	replaced := accessor.spelledFrom(accessor.node.text, StepReplaced)
	replaced.name = name
	replaced.index = value
	return replaced
}

// As is the value cast to a type, TS only; a step read off it adds its own parentheses.
// InParens is for code that may glue text around the value, `typeof ` or `.length`.
func (accessor *Accessor) As(of *TSType, form CastForm) *Accessor {
	if of == nil {
		return accessor
	}
	cast := newAccessor(accessor.node.text, StepCast, accessor)
	cast.castTo, cast.form, cast.typed = of, form, true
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

// AsNumber is a key read as a number.
func (accessor *Accessor) AsNumber() *Accessor {
	return accessor.spelledFrom("(+"+accessor.node.text+")", StepNumber)
}

// Unasserted is the value without its own `!`.
func (accessor *Accessor) Unasserted() *Accessor {
	if accessor.step == StepNonNull {
		return accessor.base
	}
	return accessor
}

// spelled is the print where a read may follow it.
func (accessor *Accessor) spelled(mode Mode) string {
	if mode == JS || !accessor.typed {
		return accessor.node.text
	}
	out := printer{mode: mode}
	out.stepVisitor(accessor, true)
	return out.text.String()
}

// stepVisitor goes by the steps: the text is the JS print. readFrom says a read follows it.
//
//mion:visitor TestAccessor_PrintsItsStepsAndListsItsLocals
func (out *printer) stepVisitor(at *Accessor, readFrom bool) {
	if !at.typed {
		out.write(at.node.text)
		return
	}
	switch at.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		out.write(at.node.text)
		return
	case StepMember, StepOptionalMember:
		out.stepVisitor(at.base, true)
		out.write(memberRead(at.step, at.name, at.brackets))
		return
	case StepPosition:
		out.stepVisitor(at.base, true)
		out.write("[" + strconv.Itoa(int(at.position)) + "]")
		return
	case StepIndex:
		out.stepVisitor(at.base, true)
		out.write("[")
		out.stepVisitor(at.index, false)
		out.write("]")
		return
	case StepFromEnd:
		out.stepVisitor(at.base, true)
		out.write("[")
		out.write(fromEnd(at.base.spelled(out.mode), int(at.position)))
		out.write("]")
		return
	case StepUnwrap, StepReplaced:
		out.stepVisitor(at.base, readFrom)
		return
	case StepNonNull:
		out.stepVisitor(at.base, true)
		out.nonNull()
		return
	case StepNumber:
		out.write("(+")
		out.stepVisitor(at.base, true)
		out.write(")")
		return
	case StepCast:
		form := at.form
		if readFrom {
			form |= InParens
		}
		out.openCast(form)
		out.stepVisitor(at.base, false)
		out.closeCast(at.castTo, form)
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

// Name is a member step's and StepReplaced's property name.
func (accessor *Accessor) Name() string { return accessor.name }

func (accessor *Accessor) Start() int {
	if accessor.step != StepCounter {
		panic("codenode: only a counter starts: " + accessor.node.text)
	}
	return int(accessor.position)
}

// Position is StepPosition's index, or how far StepFromEnd counts back.
func (accessor *Accessor) Position() int { return int(accessor.position) }

// IsItem reports the accessor prints an indexed read, which TypeScript may type as undefined.
func (accessor *Accessor) IsItem() bool {
	step := accessor.printed().step
	return step == StepPosition || step == StepIndex || step == StepFromEnd
}

// InBrackets reports a member step is spelled `['name']`.
func (accessor *Accessor) InBrackets() bool { return accessor.brackets }

// IsName reports the accessor prints one bare name.
func (accessor *Accessor) IsName() bool {
	step := accessor.printed().step
	return step == StepArgument || step == StepCounter || step == StepKey || step == StepElement
}

// ReadsThroughCast reports a cast on the way from the local to the value: TypeScript narrows no such read.
func (accessor *Accessor) ReadsThroughCast() bool {
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return false
	case StepCast:
		return true
	case StepMember, StepOptionalMember, StepPosition, StepIndex, StepFromEnd, StepUnwrap, StepReplaced, StepNonNull, StepNumber:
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
	case StepMember, StepOptionalMember, StepPosition, StepFromEnd, StepUnwrap, StepReplaced, StepCast, StepNonNull, StepNumber:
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
			if accessor.form != other.form || !sameType(accessor.castTo, other.castTo) {
				return false
			}
		case StepIndex, StepReplaced:
			if !accessor.index.same(other.index) {
				return false
			}
		case StepMember, StepOptionalMember, StepPosition, StepFromEnd, StepUnwrap, StepNonNull, StepNumber:
		}
		accessor, other = accessor.base, other.base
	}
	return true
}
