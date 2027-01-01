package codenode

import (
	"cmp"
	"slices"
	"testing"
	"unsafe"
)

func TestAccessor_StaysInThe96ByteSizeClass(t *testing.T) {
	if size := unsafe.Sizeof(Accessor{}); size > 96 {
		t.Fatalf("Accessor is %d bytes, want at most 96", size)
	}
}

func printTS(node *Node) string {
	text, _ := PrintAs(node, TS)
	return text
}

// accessorRows has a row per step: what it prints and the locals it spells.
var accessorRows = []struct {
	step   Step
	build  func() *Accessor
	text   string
	locals []string
	// ts is the TypeScript print, "" when it is the text.
	ts string
}{
	{StepArgument, func() *Accessor { return Argument("v") }, "v", []string{"v"}, ""},
	{StepCounter, func() *Accessor { return Counter("i0", 0) }, "i0", []string{"i0"}, ""},
	{StepKey, func() *Accessor { return Key("k0", Argument("v")) }, "k0", []string{"k0"}, ""},
	// What a local was taken from is not a read of it.
	{StepElement, func() *Accessor { return Element("el0", Argument("v").Index(Counter("i0", 0))) }, "el0", []string{"el0"}, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("a", true) }, "v.a", []string{"v"}, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("a b", false) }, "v['a b']", []string{"v"}, ""},
	{StepMember, func() *Accessor { return Argument("v").Member("", true) }, "v['']", []string{"v"}, ""},
	// A name that looks like a local is no local.
	{StepMember, func() *Accessor { return Argument("v").Member("q-i0", false) }, "v['q-i0']", []string{"v"}, ""},
	{StepOptionalMember, func() *Accessor { return Argument("v").OptionalMember("a", true) }, "v?.a", []string{"v"}, ""},
	{StepOptionalMember, func() *Accessor { return Argument("v").OptionalMember("a b", false) }, "v?.['a b']", []string{"v"}, ""},
	{StepMember, func() *Accessor { return Argument("v").OptionalMember("a b", false).Present() }, "v['a b']", []string{"v"}, ""},
	{StepMember, func() *Accessor { return Element("me0", nil).At(1).Member("i0", true) }, "me0[1].i0", []string{"me0"}, ""},
	{StepPosition, func() *Accessor { return Argument("v").At(0) }, "v[0]", []string{"v"}, ""},
	{StepIndex, func() *Accessor { return Element("el0", nil).Index(Counter("i1", 0)) }, "el0[i1]", []string{"el0", "i1"}, ""},
	{StepIndex, func() *Accessor {
		item := Counter("i0", 0)
		return Argument("v").Index(item).Index(item)
	}, "v[i0][i0]", []string{"v", "i0"}, ""},
	{StepIndex, func() *Accessor { return Argument("v").Index(Key("k0", nil).As(WordType("T"), 0)) }, "v[k0]", []string{"v", "k0"}, "v[k0 as T]"},
	{StepFromEnd, func() *Accessor { return Element("el0", nil).FromEnd(2) }, "el0[el0.length-2]", []string{"el0"}, ""},
	{StepUnwrap, func() *Accessor { return Argument("v").Index(Counter("i0", 0)).Unwrapped() }, "v[i0]", []string{"v", "i0"}, ""},
	// The value put in is not spelled.
	{StepReplaced, func() *Accessor { return Element("src0", nil).Replaced("a", Element("sw0", nil).At(1)) }, "src0", []string{"src0"}, ""},
	{StepCast, func() *Accessor { return Element("el0", nil).As(WordType("T"), InParens) }, "el0", []string{"el0"}, "(el0 as T)"},
	{StepCast, func() *Accessor { return Element("el0", nil).As(WordType("T"), 0) }, "el0", []string{"el0"}, "el0 as T"},
	{StepNonNull, func() *Accessor { return Element("el0", nil).Index(Counter("i0", 0)).NonNull(true) }, "el0[i0]", []string{"el0", "i0"}, "el0[i0]!"},
	{StepNumber, func() *Accessor { return Key("k0", nil).AsNumber() }, "(+k0)", []string{"k0"}, ""},
	{StepNumber, func() *Accessor { return bareCast().AsNumber() }, "(+el0)", []string{"el0"}, "(+(el0 as T))"},
	// A step after a cast keeps it in the TypeScript print.
	{StepMember, func() *Accessor { return castElement().Member("a", true).Member("a b", false) }, "el0.a['a b']", []string{"el0"}, "(el0 as T).a['a b']"},
	{StepUnwrap, func() *Accessor { return castElement().Unwrapped() }, "el0", []string{"el0"}, "(el0 as T)"},
	{StepReplaced, func() *Accessor { return castElement().Replaced("a", nil) }, "el0", []string{"el0"}, "(el0 as T)"},
	// A step read off a bare cast puts it in parentheses.
	{StepMember, func() *Accessor { return bareCast().Member("a", true) }, "el0.a", []string{"el0"}, "(el0 as T).a"},
	{StepPosition, func() *Accessor { return bareCast().At(1) }, "el0[1]", []string{"el0"}, "(el0 as T)[1]"},
	{StepFromEnd, func() *Accessor { return bareCast().FromEnd(1) }, "el0[el0.length-1]", []string{"el0"}, "(el0 as T)[(el0 as T).length-1]"},
	{StepIndex, func() *Accessor { return bareCast().Index(Counter("i0", 0)) }, "el0[i0]", []string{"el0", "i0"}, "(el0 as T)[i0]"},
	{StepUnwrap, func() *Accessor { return bareCast().Unwrapped() }, "el0", []string{"el0"}, "el0 as T"},
	{StepMember, func() *Accessor { return bareCast().Unwrapped().Member("a", true) }, "el0.a", []string{"el0"}, "(el0 as T).a"},
	{StepReplaced, func() *Accessor { return bareCast().Replaced("a", nil) }, "el0", []string{"el0"}, "el0 as T"},
	{StepNonNull, func() *Accessor { return bareCast().NonNull(true) }, "el0", []string{"el0"}, "(el0 as T)!"},
	{StepCast, func() *Accessor { return bareCast().As(WordType("U"), 0) }, "el0", []string{"el0"}, "el0 as T as U"},
}

func bareCast() *Accessor { return Element("el0", nil).As(WordType("T"), 0) }

func castElement() *Accessor { return Element("el0", nil).As(WordType("T"), InParens) }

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
		if got, want := printTS(accessor.Node()), cmp.Or(row.ts, row.text); got != want {
			t.Errorf("printed %q in TypeScript, want %q", got, want)
		}
		locals := accessor.AppendLocals(nil)
		if got := localNames(locals); !slices.Equal(got, row.locals) {
			t.Errorf("%q spells the locals %v, want %v", row.text, got, row.locals)
		}
		for _, local := range locals {
			if sameName := Element(local.Text(), nil); !ReadsLocal(accessor.Node(), local) || ReadsLocal(accessor.Node(), sameName) {
				t.Errorf("%q: want a read of its %s and none of another local of that name", row.text, local.Text())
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
	cast := WordType("T")
	if allocs := testing.AllocsPerRun(100, func() { kept = base.As(cast, 0) }); allocs != 1 {
		t.Errorf("a cast value allocates %v times, want 1", allocs)
	}
	if kept.As(nil, InParens) != kept || kept.NonNull(false) != kept {
		t.Error("a cast to no type or an untyped assertion is a new accessor")
	}
}

// TestAccessor_AnswersFromItsSteps also has a row per way a step hides its base's answer.
func TestAccessor_AnswersFromItsSteps(t *testing.T) {
	v, counter, key := Argument("v"), Counter("i0", 0), Key("k0", nil)
	field, item := v.Member("a", true), v.Index(counter)
	seen := map[Step]bool{}
	for _, row := range []struct {
		accessor       *Accessor
		isName, isItem bool
	}{
		{v, true, false},
		{counter, true, false},
		{key, true, false},
		{Element("el0", item.NonNull(true)), true, false},
		{field, false, false},
		{item.Member("a", true), false, false},
		{v.Member("a b", false), false, false},
		{v.OptionalMember("a", true), false, false},
		{v.Member("(a) as b!", false), false, false},
		{v.Member("a]b", false), false, false},
		{v.Member("[", false).Member("a", true), false, false},
		{v.At(0), false, true},
		{item, false, true},
		{v.Index(key.As(WordType("T"), 0)), false, true},
		{v.FromEnd(1), false, true},
		{field.FromEnd(1), false, true},
		{v.At(0).FromEnd(1), false, true},
		{item.Member("a", true).FromEnd(1).Member("b", true), false, false},
		{item.Unwrapped().FromEnd(1), false, true},
		{v.Unwrapped(), true, false},
		{field.Unwrapped(), false, false},
		{item.Unwrapped(), false, true},
		{field.NonNull(true).Unwrapped(), false, false},
		{v.Replaced("a", item), true, false},
		{item.Replaced("a", v), false, true},
		{v.As(WordType("T"), InParens), false, false},
		{item.As(WordType("T"), InParens).Member("a", true), false, false},
		{item.NonNull(true), false, false},
		{item.NonNull(true).Member("a", true), false, false},
		{key.AsNumber(), false, false},
	} {
		accessor := row.accessor
		seen[accessor.Step()] = true
		if accessor.IsName() != row.isName || accessor.IsItem() != row.isItem {
			t.Errorf("%q: name %v, item %v; want %v, %v", accessor.Text(), accessor.IsName(), accessor.IsItem(), row.isName, row.isItem)
		}
	}
	for step := range stepCount {
		if !seen[step] {
			t.Errorf("step %d has no row", step)
		}
	}
}

func TestReadsThroughCast_LooksPastEveryStepToTheLocal(t *testing.T) {
	v, counter := Argument("v"), Counter("i0", 0)
	cast := v.As(WordType("T"), InParens)
	for _, row := range []struct {
		accessor *Accessor
		want     bool
	}{
		{v, false}, {counter, false}, {Key("k0", v), false}, {v.Member("a", true).At(0).NonNull(true), false},
		{Key("k0", v).AsNumber(), false}, {cast.AsNumber(), true},
		{cast, true}, {cast.Member("a", true), true}, {cast.At(0).Index(counter).FromEnd(1), true},
		{cast.Unwrapped().Replaced("a", v).NonNull(true), true},
		// A local taken from a cast read narrows as any local.
		{Element("el0", cast), false},
		{v.Index(counter.As(WordType("T"), 0)), false},
	} {
		if got := row.accessor.ReadsThroughCast(); got != row.want {
			t.Errorf("%q: %v, want %v", row.accessor.Text(), got, row.want)
		}
	}
	field := v.Member("a", true)
	if field.NonNull(true).Unasserted() != field || field.Unasserted() != field {
		t.Errorf("Unasserted must drop its own `!` only")
	}
}

// TestNonNull_AssertsOnce: a value that already ends in `!` is given back.
func TestNonNull_AssertsOnce(t *testing.T) {
	asserted := Argument("v").Member("a", true).NonNull(true)
	for _, already := range []*Accessor{asserted, asserted.Unwrapped(), asserted.Replaced("b", Argument("v")), asserted.Unwrapped().Replaced("b", Argument("v"))} {
		if already.NonNull(true) != already {
			t.Errorf("%q is asserted twice: %q", printTS(already.Node()), printTS(already.NonNull(true).Node()))
		}
	}
	for _, row := range accessorRows {
		accessor := row.build()
		if accessor.Step() == StepNonNull {
			continue
		}
		asserted, want := accessor.NonNull(true), cmp.Or(row.ts, row.text)
		if cast := accessor.printed(); cast.step == StepCast && cast.form&InParens == 0 {
			want = "(" + want + ")"
		}
		want += "!"
		if got := printTS(asserted.Node()); got != want || asserted.Text() != row.text {
			t.Errorf("%q asserted is %q, want %q", asserted.Text(), got, want)
		}
	}
	if member := asserted.Member("b", true).NonNull(true); printTS(member.Node()) != "v.a!.b!" {
		t.Errorf("a member of an asserted value asserted is %q", printTS(member.Node()))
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
		{v.As(WordType("T"), 0), v.As(WordType("T"), InParens)}, {v.As(WordType("T"), 0), v.As(WordType("U"), 0)}, {v.As(WordType("T"), 0), v}, {v.NonNull(true), v}, {Element("el0", v), Element("el1", v)}, {v.Index(Counter("i0", 0)), v.Index(Counter("i1", 0))},
	} {
		if pair[0].Node().Spells(pair[1]) || pair[1].Node().Spells(pair[0]) {
			t.Errorf("%q spells %q", printTS(pair[0].Node()), printTS(pair[1].Node()))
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
		{"a typed cast built twice", v.As(WordType("T"), InParens), Argument("v").As(WordType("T"), InParens), true},
		{"an assertion built twice", v.NonNull(true), Argument("v").NonNull(true), true},
		{"after an unwrap", item.Unwrapped(), item, false},
		{"unwrapped once and twice", item.Unwrapped(), item.Unwrapped().Unwrapped(), false},
		{"a member of the unwrapped value", item.Unwrapped().Member("a", true), item.Member("a", true), false},
		{"a member replaced", item.Replaced("a", v), item, false},
		{"replaced by two values", item.Replaced("a", v.At(0)), item.Replaced("a", v.At(1)), false},
		{"two members replaced", item.Replaced("a", v), item.Replaced("b", v), false},
		{"a counter and a key", v.Index(counter), v.Index(key), false},
		{"casts of two values", item.As(WordType("T"), 0), item.Unwrapped().As(WordType("T"), 0), false},
	} {
		if printsSame := printTS(row.spelled.Node()) == printTS(row.read.Node()); !printsSame {
			t.Fatalf("%s: prints %q and %q, want one print", row.name, printTS(row.spelled.Node()), printTS(row.read.Node()))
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
