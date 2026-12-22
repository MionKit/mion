package codenode

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// Accessor is a value of the walked input as the code spells it: `v`, `v.arr[i0]`, `el0`. Immutable.
// Every place that spells it shares its leaf node, so a walk over the tree finds which locals the code reads.
type Accessor struct {
	node Node
	// base is what it is read from; for a key or element, what it was taken from (nil: not known).
	base *Accessor
	// index is what StepIndex reads at, or the local StepBeforeUnwrap's unwrap filled.
	index    *Accessor
	name     string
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
	// StepBeforeUnwrap spells its base, as it was before that in-place unwrap.
	StepBeforeUnwrap
	// StepView is fixed text around its base that reads the same value: a TS-only `!` or cast, parentheses.
	StepView
	stepCount
)

func newAccessor(text string, step Step, base *Accessor) *Accessor {
	accessor := &Accessor{step: step, base: base}
	accessor.node = Node{kind: KindAccessor, text: text, accessor: accessor, end: endOf(text)}
	return accessor
}

func Argument(name string) *Accessor { return newAccessor(name, StepArgument, nil) }

func Counter(name string) *Accessor { return newAccessor(name, StepCounter, nil) }

func Key(name string, of *Accessor) *Accessor { return newAccessor(name, StepKey, of) }

func Element(name string, of *Accessor) *Accessor { return newAccessor(name, StepElement, of) }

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
	base := accessor.node.text
	item := newAccessor(base+"[("+base+".length - "+strconv.Itoa(back)+")]", StepFromEnd, accessor)
	item.position = int32(back)
	item.brackets = true
	return item
}

// Unwrapped is the accessor after the code replaced it in place by its item 1.
func (accessor *Accessor) Unwrapped() *Accessor {
	unwrapped := newAccessor(accessor.node.text, StepUnwrap, accessor)
	unwrapped.brackets = accessor.brackets
	return unwrapped
}

// BeforeUnwrap is the accessor as reader read its item 0, just before the code unwrapped it in place.
func (accessor *Accessor) BeforeUnwrap(reader *Accessor) *Accessor {
	before := newAccessor(accessor.node.text, StepBeforeUnwrap, accessor)
	before.index = reader
	before.brackets = accessor.brackets
	return before
}

// View is the same value inside fixed text; no text is the accessor itself.
func (accessor *Accessor) View(before, after string) *Accessor {
	if before == "" && after == "" {
		return accessor
	}
	return newAccessor(before+accessor.node.text+after, StepView, accessor)
}

func (accessor *Accessor) Node() *Node { return &accessor.node }

func (accessor *Accessor) Text() string { return accessor.node.text }

func (accessor *Accessor) Step() Step { return accessor.step }

func (accessor *Accessor) Base() *Accessor { return accessor.base }

// Item is what StepIndex reads at, or StepBeforeUnwrap's reader, else nil.
func (accessor *Accessor) Item() *Accessor { return accessor.index }

// Name is StepMember's property name.
func (accessor *Accessor) Name() string { return accessor.name }

// Position is StepPosition's index, or how far StepFromEnd counts back.
func (accessor *Accessor) Position() int { return int(accessor.position) }

// InBrackets reports the accessor's last step is spelled `[…]`, so TypeScript may type it as undefined.
func (accessor *Accessor) InBrackets() bool { return accessor.brackets }

// AppendLocals adds the locals the accessor spells to into, left to right, skipping those already there.
// A local is its own only read, never what it was taken from.
func (accessor *Accessor) AppendLocals(into []*Accessor) []*Accessor {
	switch accessor.step {
	case StepArgument:
		return into
	case StepCounter, StepKey, StepElement:
		return appendNew(into, accessor)
	case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepBeforeUnwrap, StepView:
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
	if node == nil {
		return nil
	}
	return node.accessor
}

// Spells reports node is accessor and nothing more.
func (node *Node) Spells(accessor *Accessor) bool {
	spelled := node.Accessor()
	return spelled != nil && spelled.same(accessor)
}

// same reports two accessors are the same value, built by the same steps. A local is its name alone: names are unique in
// a walk.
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
		case StepIndex, StepBeforeUnwrap:
			if !accessor.index.same(other.index) {
				return false
			}
		case StepMember, StepPosition, StepFromEnd, StepUnwrap:
		}
		accessor, other = accessor.base, other.base
	}
	return true
}
