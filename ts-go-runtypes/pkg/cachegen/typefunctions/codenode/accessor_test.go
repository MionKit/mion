package codenode

import (
	"slices"
	"strings"
	"testing"
	"unsafe"
)

func TestAccessor_StaysInThe96ByteSizeClass(t *testing.T) {
	if size := unsafe.Sizeof(Accessor{}); size > 96 {
		t.Fatalf("Accessor is %d bytes, want at most 96", size)
	}
}

func noScan(string) []*Accessor { panic("only a raw accessor is scanned") }

func localsOf(accessor *Accessor, scan func(string) []*Accessor) []string {
	var names []string
	for _, local := range accessor.AppendLocals(nil, scan) {
		names = append(names, local.Text())
	}
	return names
}

// accessorRows has a row per step: what it prints and the locals it spells.
var accessorRows = []struct {
	step   Step
	build  func() *Accessor
	text   string
	locals []string
}{
	{StepArgument, func() *Accessor { return Argument("v") }, "v", nil},
	{StepCounter, func() *Accessor { return Counter("i0") }, "i0", []string{"i0"}},
	{StepKey, func() *Accessor { return Key("k0", Argument("v")) }, "k0", []string{"k0"}},
	// What a local was taken from is not a read of it.
	{StepElement, func() *Accessor { return Element("el0", Argument("v").Index(Counter("i0"))) }, "el0", []string{"el0"}},
	{StepMember, func() *Accessor { return Argument("v").Member("a", true) }, "v.a", nil},
	{StepMember, func() *Accessor { return Argument("v").Member("a b", false) }, "v['a b']", nil},
	{StepMember, func() *Accessor { return Argument("v").Member("", true) }, "v['']", nil},
	// A name that looks like a local is no local.
	{StepMember, func() *Accessor { return Argument("v").Member("q-i0", false) }, "v['q-i0']", nil},
	{StepMember, func() *Accessor { return Element("me0", nil).At(1).Member("i0", true) }, "me0[1].i0", []string{"me0"}},
	{StepPosition, func() *Accessor { return Argument("v").At(0) }, "v[0]", nil},
	{StepIndex, func() *Accessor { return Element("el0", nil).Index(Counter("i1")) }, "el0[i1]", []string{"el0", "i1"}},
	{StepIndex, func() *Accessor {
		item := Counter("i0")
		return Argument("v").Index(item).Index(item)
	}, "v[i0][i0]", []string{"i0"}},
	{StepIndex, func() *Accessor { return Argument("v").Index(Key("k0", nil).View("", " as T")) }, "v[k0 as T]", []string{"k0"}},
	{StepFromEnd, func() *Accessor { return Element("el0", nil).FromEnd(2) }, "el0[(el0.length - 2)]", []string{"el0"}},
	{StepUnwrap, func() *Accessor { return Argument("v").Index(Counter("i0")).Unwrapped() }, "v[i0]", []string{"i0"}},
	// Its reader is a note for the error path, no read.
	{StepBeforeUnwrap, func() *Accessor { return Argument("v").Index(Counter("i0")).BeforeUnwrap(Element("dec0", nil)) }, "v[i0]", []string{"i0"}},
	{StepView, func() *Accessor { return Element("el0", nil).View("(", " as any)") }, "(el0 as any)", []string{"el0"}},
	{StepRaw, func() *Accessor { return Raw("v[i7]").Member("a", true) }, "v[i7].a", []string{"i7"}},
	{StepRaw, func() *Accessor { return Raw("v[i7]") }, "v[i7]", []string{"i7"}},
}

func TestAccessor_PrintsItsStepsAndListsItsLocals(t *testing.T) {
	seen := map[Step]bool{}
	for _, row := range accessorRows {
		seen[row.step] = true
		accessor, scan := row.build(), noScan
		if row.step == StepRaw {
			scan = func(string) []*Accessor { return []*Accessor{Raw("i7"), Raw("i7")} }
		} else if accessor.Step() != row.step {
			t.Errorf("%q is step %d, want %d", row.text, accessor.Step(), row.step)
		}
		if accessor.Text() != row.text || accessor.Node().Src() != row.text {
			t.Errorf("printed %q, want %q", accessor.Text(), row.text)
		}
		if got := localsOf(accessor, scan); !slices.Equal(got, row.locals) {
			t.Errorf("%q spells the locals %v, want %v", row.text, got, row.locals)
		}
		if accessor.Node().Accessor() != accessor || accessor.Node().kind != KindAccessor {
			t.Errorf("%q: its leaf does not lead back to it", row.text)
		}
	}
	for step := range stepCount {
		if !seen[step] {
			t.Errorf("step %d has no row", step)
		}
	}
}

func TestAccessor_IsOneAllocationAndItsText(t *testing.T) {
	base, counter := Argument("v"), Counter("i0")
	var kept *Accessor
	if allocs := testing.AllocsPerRun(100, func() { kept = base.Index(counter) }); allocs != 2 {
		t.Errorf("an accessor allocates %v times, want 2", allocs)
	}
	if kept.View("", "") != kept {
		t.Error("a view with no text is a new accessor")
	}
}

func TestSpells_ComparesTheAccessorNotAnyText(t *testing.T) {
	field := Argument("v").Member("a", true)
	if !field.Node().Spells(Argument("v").Member("a", true)) {
		t.Error("the same read built twice differs")
	}
	var none *Node
	for _, node := range []*Node{none, Text("v.a"), Argument("v").Node(), Code("(", field, ")")} {
		if node.Spells(field) {
			t.Errorf("%q spells v.a", node.Src())
		}
	}
}

func TestCode_GluesPartsInOrder(t *testing.T) {
	v := Argument("v")
	check := Code("typeof ", v, " === 'object' && ", v, " !== null")
	if check.Src() != "typeof v === 'object' && v !== null" || !slices.Equal(check.Children(), []*Node{v.Node(), v.Node()}) {
		t.Errorf("printed %q with %d children", check.Src(), len(check.Children()))
	}
	var none *Node
	if got := Code("a", none, "b", "c"); got.Src() != "abc" || got.kind != KindText {
		t.Errorf("missing nodes and text parts make %q of kind %d, want one text", got.Src(), got.kind)
	}
	if Code(v) != v.Node() {
		t.Error("a lone accessor is wrapped in a new node")
	}
	defer func() {
		if problem, _ := recover().(string); !strings.Contains(problem, "a part is") {
			t.Errorf("an int part panics with %q", problem)
		}
	}()
	Code(1)
}

func TestList_AddsPartsBetweenSeparators(t *testing.T) {
	v := Argument("v")
	list := List{Separator: " && "}
	list.Add(v, " > 1")
	list.Item("", nil, "")
	list.Add(v, " < 9")
	if got := list.Done(); got.Src() != "v > 1 && v < 9" || len(got.Children()) != 2 {
		t.Errorf("list = %q with %d children", got.Src(), len(got.Children()))
	}
}
