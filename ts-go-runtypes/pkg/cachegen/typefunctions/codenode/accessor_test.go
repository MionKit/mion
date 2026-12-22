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

// assertion is a marked `!`.
const assertion = Mark + "!" + Mark

// accessorRows has a row per step: what it prints and the locals it spells.
var accessorRows = []struct {
	step   Step
	build  func() *Accessor
	text   string
	locals []string
	// js is the text less its marked spans, "" when it has none.
	js string
}{
	{StepArgument, func() *Accessor { return Argument("v") }, "v", nil, ""},
	{StepCounter, func() *Accessor { return Counter("i0", 0) }, "i0", []string{"i0"}, ""},
	{StepKey, func() *Accessor { return Key("k0", Argument("v")) }, "k0", []string{"k0"}, ""},
	// What a local was taken from is not a read of it.
	{StepElement, func() *Accessor { return Element("el0", Argument("v").Index(Counter("i0", 0))) }, "el0", []string{"el0"}, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("a", true) }, "v.a", nil, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("a b", false) }, "v['a b']", nil, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("", true) }, "v['']", nil, ""},
	// A name that looks like a local is no local.
	{StepMember, func() *Accessor { return Argument("v").Member("q-i0", false) }, "v['q-i0']", nil, ""},
	{StepMember, func() *Accessor { return Element("me0", nil).At(1).Member("i0", true) }, "me0[1].i0", []string{"me0"}, ""},
	{StepPosition, func() *Accessor { return Argument("v").At(0) }, "v[0]", nil, ""},
	{StepIndex, func() *Accessor { return Element("el0", nil).Index(Counter("i1", 0)) }, "el0[i1]", []string{"el0", "i1"}, ""},
	{StepIndex, func() *Accessor {
		item := Counter("i0", 0)
		return Argument("v").Index(item).Index(item)
	}, "v[i0][i0]", []string{"i0"}, ""},
	{StepIndex, func() *Accessor { return Argument("v").Index(Key("k0", nil).View("", " as T")) }, "v[k0 as T]", []string{"k0"}, ""},
	{StepFromEnd, func() *Accessor { return Element("el0", nil).FromEnd(2) }, "el0[(el0.length - 2)]", []string{"el0"}, ""},
	{StepUnwrap, func() *Accessor { return Argument("v").Index(Counter("i0", 0)).Unwrapped() }, "v[i0]", []string{"i0"}, ""},
	// The value put in is not spelled.
	{StepReplaced, func() *Accessor { return Element("src0", nil).Replaced("a", Element("sw0", nil).At(1)) }, "src0", []string{"src0"}, ""},
	{StepView, func() *Accessor { return Element("el0", nil).View("(", " as any)") }, "(el0 as any)", []string{"el0"}, ""},
	{StepView, func() *Accessor { return Element("el0", nil).As(WordType("T"), InParens) }, Mark + "(" + Mark + "el0" + Mark + " as T)" + Mark, []string{"el0"}, "el0"},
	{StepNonNull, func() *Accessor { return Element("el0", nil).Index(Counter("i0", 0)).NonNull(true) }, "el0[i0]" + assertion, []string{"el0", "i0"}, "el0[i0]"},
}

func TestAccessor_PrintsItsStepsAndListsItsLocals(t *testing.T) {
	seen := map[Step]bool{}
	for _, row := range accessorRows {
		seen[row.step] = true
		accessor := row.build()
		if accessor.Step() != row.step {
			t.Errorf("%q is step %d, want %d", row.text, accessor.Step(), row.step)
		}
		if accessor.Text() != row.text || accessor.Node().Src() != row.text {
			t.Errorf("printed %q, want %q", accessor.Text(), row.text)
		}
		js := row.js
		if js == "" {
			js = row.text
		}
		if got, _ := PrintAs(accessor.Node(), JS); got != js {
			t.Errorf("printed %q in JS, want %q", got, js)
		}
		if got, _ := PrintAs(accessor.Node(), TS); got != strings.ReplaceAll(row.text, Mark, "") {
			t.Errorf("printed %q in TypeScript for %q", got, row.text)
		}
		if got := localNames(accessor.AppendLocals(nil)); !slices.Equal(got, row.locals) {
			t.Errorf("%q spells the locals %v, want %v", row.text, got, row.locals)
		}
		for _, name := range []string{"i0", "i1", "k0", "el0", "me0", "src0", "sw0"} {
			if got, want := ReadsLocal(accessor.Node(), Element(name, nil)), slices.Contains(row.locals, name); got != want {
				t.Errorf("%q reads %s = %v, want %v", row.text, name, got, want)
			}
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
	base, counter := Argument("v"), Counter("i0", 0)
	var kept *Accessor
	if allocs := testing.AllocsPerRun(100, func() { kept = base.Index(counter) }); allocs != 2 {
		t.Errorf("an accessor allocates %v times, want 2", allocs)
	}
	if kept.View("", "") != kept || kept.As(nil, InParens) != kept || kept.NonNull(false) != kept {
		t.Error("a view or an assertion with no text is a new accessor")
	}
}

// TestAccessor_AnswersFromItsSteps also has a row per way a step hides its base's answer.
func TestAccessor_AnswersFromItsSteps(t *testing.T) {
	v, counter, key := Argument("v"), Counter("i0", 0), Key("k0", nil)
	field, item := v.Member("a", true), v.Index(counter)
	seen := map[Step]bool{}
	for _, row := range []struct {
		accessor                         *Accessor
		isName, isDirectRead, inBrackets bool
	}{
		{v, true, true, false},
		{counter, true, true, false},
		{key, true, true, false},
		{Element("el0", item.NonNull(true)), true, true, false},
		{field, false, true, false},
		{item.Member("a", true), false, true, false},
		{v.Member("a b", false), false, true, true},
		{v.Member("(a) as b!", false), false, true, true},
		{v.Member("a]b", false), false, false, true},
		{v.Member("[", false).Member("a", true), false, false, false},
		{v.At(0), false, true, true},
		{item, false, true, true},
		{v.Index(key.View("", " as T")), false, true, true},
		{v.FromEnd(1), false, true, true},
		{field.FromEnd(1), false, true, true},
		{v.At(0).FromEnd(1), false, false, true},
		{item.Member("a", true).FromEnd(1).Member("b", true), false, false, false},
		{item.Unwrapped().FromEnd(1), false, false, true},
		{v.Unwrapped(), true, true, false},
		{field.Unwrapped(), false, true, false},
		{item.Unwrapped(), false, true, true},
		{field.NonNull(true).Unwrapped(), false, false, false},
		{v.Replaced("a", item), true, true, false},
		{item.Replaced("a", v), false, true, true},
		{v.View("(", " as T)"), false, false, false},
		{item.View("(", " as T)").Member("a", true), false, false, false},
		{item.NonNull(true), false, false, false},
		{item.NonNull(true).Member("a", true), false, false, false},
	} {
		accessor := row.accessor
		seen[accessor.Step()] = true
		if accessor.IsName() != row.isName || accessor.IsDirectRead() != row.isDirectRead || accessor.InBrackets() != row.inBrackets {
			t.Errorf("%q: name %v, direct read %v, in brackets %v; want %v, %v, %v", accessor.Text(),
				accessor.IsName(), accessor.IsDirectRead(), accessor.InBrackets(), row.isName, row.isDirectRead, row.inBrackets)
		}
	}
	for step := range stepCount {
		if !seen[step] {
			t.Errorf("step %d has no row", step)
		}
	}
}

// TestNonNull_AssertsOnce: a value that already ends in `!` is given back.
func TestNonNull_AssertsOnce(t *testing.T) {
	asserted := Argument("v").Member("a", true).NonNull(true)
	for _, already := range []*Accessor{asserted, asserted.Unwrapped(), asserted.Replaced("b", Argument("v")), asserted.Unwrapped().Replaced("b", Argument("v"))} {
		if already.NonNull(true) != already {
			t.Errorf("%q is asserted twice: %q", already.Text(), already.NonNull(true).Text())
		}
	}
	for _, row := range accessorRows {
		accessor := row.build()
		if got := accessor.NonNull(true); accessor.Step() != StepNonNull && got.Text() != row.text+assertion {
			t.Errorf("%q asserted is %q", row.text, got.Text())
		}
	}
	if member := asserted.Member("b", true).NonNull(true); member.Text() != "v.a"+assertion+".b"+assertion {
		t.Errorf("a member of an asserted value asserted is %q", member.Text())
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
	v := Argument("v")
	for _, pair := range [][2]*Accessor{
		{v, Argument("u")}, {field, v.Member("b", true)}, {v.At(0), v.At(1)}, {v.FromEnd(1), v.FromEnd(2)},
		{v.View("", " as T"), v.View("(", ")")}, {v.NonNull(true), v.View("(", ")")}, {v.NonNull(true), v}, {Element("el0", v), Element("el1", v)}, {v.Index(Counter("i0", 0)), v.Index(Counter("i1", 0))},
	} {
		if pair[0].Node().Spells(pair[1]) || pair[1].Node().Spells(pair[0]) {
			t.Errorf("%q spells %q", pair[0].Text(), pair[1].Text())
		}
	}
}

// TestSpells_TellsValuesWithOnePrintApart: a parent keeps the child unchanged on a yes, so a yes must mean the same value.
func TestSpells_TellsValuesWithOnePrintApart(t *testing.T) {
	v, counter, key := Argument("v"), Counter("i0", 0), Key("i0", nil)
	item := v.Index(counter)
	for _, row := range []struct {
		name          string
		spelled, read *Accessor
		want          bool
	}{
		{"built twice", v.Member("a", true).Index(Counter("i0", 0)), Argument("v").Member("a", true).Index(counter), true},
		{"a local taken from another value", Element("el0", v), Element("el0", nil), true},
		{"a view built twice", v.View("", " as T"), Argument("v").View("", " as T"), true},
		{"a typed cast built twice", v.As(WordType("T"), InParens), Argument("v").As(WordType("T"), InParens), true},
		{"an assertion built twice", v.NonNull(true), Argument("v").NonNull(true), true},
		{"after an unwrap", item.Unwrapped(), item, false},
		{"unwrapped once and twice", item.Unwrapped(), item.Unwrapped().Unwrapped(), false},
		{"a member of the unwrapped value", item.Unwrapped().Member("a", true), item.Member("a", true), false},
		{"a member replaced", item.Replaced("a", v), item, false},
		{"replaced by two values", item.Replaced("a", v.At(0)), item.Replaced("a", v.At(1)), false},
		{"two members replaced", item.Replaced("a", v), item.Replaced("b", v), false},
		{"a counter and a key", v.Index(counter), v.Index(key), false},
		{"views of two values", item.View("(", ")"), item.Unwrapped().View("(", ")"), false},
	} {
		if printsSame := row.spelled.Text() == row.read.Text(); !printsSame {
			t.Fatalf("%s: prints %q and %q, want one print", row.name, row.spelled.Text(), row.read.Text())
		}
		if got := row.spelled.Node().Spells(row.read); got != row.want {
			t.Errorf("%s: spells = %v, want %v", row.name, got, row.want)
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
	expectPanic(t, "a part is", func() { Code(1) })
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
