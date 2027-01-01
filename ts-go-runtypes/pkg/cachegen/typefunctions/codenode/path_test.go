package codenode

import (
	"slices"
	"strings"
	"testing"
)

func pathOf(at *Accessor) string { return Path(at).Src() }

// pathRows has a row per step; the locals are those the path reads, left to right.
var pathRows = []struct {
	name   string
	at     func(v, i0, k0 *Accessor) *Accessor
	path   string
	locals []string
}{
	{"argument", func(v, _, _ *Accessor) *Accessor { return v }, "'$'", nil},
	{"member", func(v, _, _ *Accessor) *Accessor { return v.Member("arr", true).Member("name", true) }, "'$.arr.name'", nil},
	{"unsafe key", func(v, _, _ *Accessor) *Accessor { return v.Member("a b", false) }, "'$.a b'", nil},
	{"key to escape", func(v, _, _ *Accessor) *Accessor { return v.Member("line\nbreak\r\t\u2028's", false) },
		`'$.line\nbreak\r\t\u2028\'s'`, nil},
	{"position", func(v, _, _ *Accessor) *Accessor { return v.At(2) }, "'$[2]'", nil},
	{"counter last", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0) }, "'$['+i0+']'", []string{"i0"}},
	{"counter", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0).Member("name", true) }, "'$['+i0+'].name'", []string{"i0"}},
	{"key last", func(v, _, k0 *Accessor) *Accessor { return v.Member("index", true).Index(k0) }, "'$.index.'+k0", []string{"k0"}},
	{"key then member", func(v, _, k0 *Accessor) *Accessor { return v.Index(k0).Member("a", true) }, "'$.'+k0+'.a'", []string{"k0"}},
	{"key then counter", func(v, i0, k0 *Accessor) *Accessor { return v.Index(k0).Index(i0) }, "'$.'+k0+'['+i0+']'", []string{"k0", "i0"}},
	{"key behind a cast", func(v, _, k0 *Accessor) *Accessor { return v.Index(k0.As(WordType("T"), 0)) }, "'$.'+k0", []string{"k0"}},
	{"key behind an assertion", func(v, _, k0 *Accessor) *Accessor { return v.Index(k0.NonNull(true)) }, "'$.'+k0", []string{"k0"}},
	{"element", func(v, i0, _ *Accessor) *Accessor { return Element("el0", v.Index(i0)).Member("a", true) }, "'$['+i0+'].a'", []string{"i0"}},
	{"from the end", func(v, _, _ *Accessor) *Accessor { return v.FromEnd(2) }, "'$['+(v.length-2)+']'", []string{"v"}},
	{"from the end of a local", func(v, i0, _ *Accessor) *Accessor { return Element("el0", v.Index(i0)).FromEnd(1).Member("a", true) },
		"'$['+i0+']['+(el0.length-1)+'].a'", []string{"i0", "el0"}},
	{"unwrapped", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0).Unwrapped().Member("x", true) }, "'$['+i0+'][1].x'", []string{"i0"}},
	{"unwrapped twice", func(v, _, _ *Accessor) *Accessor { return v.Member("f", true).Unwrapped().Unwrapped() }, "'$.f[1][1]'", nil},
	{"cast and assertion", func(v, _, _ *Accessor) *Accessor {
		return v.As(WordType("any"), InParens).Member("a", true).NonNull(true)
	}, "'$.a'", nil},
	{"as a number", func(v, _, _ *Accessor) *Accessor { return v.Member("a", true).AsNumber() }, "'$.a'", nil},
	{"one local twice", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0).Index(i0) }, "'$['+i0+']['+i0+']'", []string{"i0"}},

	{"optional member", func(v, _, _ *Accessor) *Accessor { return v.OptionalMember("a", true) }, "'$.a'", nil},
	{"replaced member", func(v, _, _ *Accessor) *Accessor { return v.Replaced("data", v.At(1)).Member("data", true) }, "'$[1]'", nil},
	{"another member of a replaced object", func(v, _, _ *Accessor) *Accessor { return v.Replaced("data", v.At(1)).Member("n", true) }, "'$.n'", nil},
	{"replaced object as a whole", func(v, _, _ *Accessor) *Accessor { return v.At(1).Replaced("data", v.At(0)) }, "'$[1]'", nil},
	{"replaced behind locals and casts", func(v, _, _ *Accessor) *Accessor {
		return Element("el0", v.Replaced("a", v.At(3)).As(WordType("T"), InParens).NonNull(true)).Member("a", true)
	}, "'$[3]'", nil},
	{"a name replaced further up is another object's", func(v, _, _ *Accessor) *Accessor {
		return v.Replaced("a", v.At(3)).Member("b", true).Member("a", true)
	}, "'$.b.a'", nil},
	{"slots copied into an empty object", func(v, _, _ *Accessor) *Accessor {
		slots := Element("obj0", v.At(1))
		source := slots.Replaced("a b", slots.At(0)).Replaced("data", Element("sw0", slots.At(1)).At(1))
		return Element("el0", Element("src0", source).Member("data", true)).Member("x", true)
	}, "'$[1][1][1].x'", nil},
}

func TestPath_WalksEveryStep(t *testing.T) {
	seen := map[Step]bool{}
	for _, row := range pathRows {
		v, i0 := Argument("v"), Counter("i0", 0)
		at := row.at(v, i0, Key("k0", v))
		for step := at; step != nil; step = step.base {
			seen[step.step] = true
		}
		if got := pathOf(at); got != row.path {
			t.Errorf("%s: path %s, want %s", row.name, got, row.path)
		}
		if got := localNames(at.AppendPathLocals(nil)); !slices.Equal(got, row.locals) {
			t.Errorf("%s: reads %v, want %v", row.name, got, row.locals)
		}
	}
	for step := range stepCount {
		if isLoopVariable := step == StepCounter || step == StepKey; !seen[step] && !isLoopVariable {
			t.Errorf("step %d has no row", step)
		}
	}
}

func localNames(locals []*Accessor) []string {
	var names []string
	for _, local := range locals {
		names = append(names, local.Text())
	}
	return names
}

func expectPanic(t *testing.T, want string, run func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if problem, _ := recover().(string); !strings.Contains(problem, want) {
			t.Errorf("panic = %q, want one naming %q", problem, want)
		}
	}()
	run()
}

func TestPath_PanicsWithoutARoot(t *testing.T) {
	expectPanic(t, "no root", func() { pathOf(Element("el0", nil).Member("a", true)) })
	expectPanic(t, "loop variable, not a value: i0", func() { pathOf(Counter("i0", 0)) })
	expectPanic(t, "loop variable, not a value: k0", func() { pathOf(Key("k0", Argument("v"))) })
}

// A path is a leaf that names a value, never the value's own code.
func TestPath_IsNoAccessorLeaf(t *testing.T) {
	v := Argument("v")
	path := Path(v)
	if path.Accessor() != nil || path.Spells(v) || path.PathOf() != v || v.Node().PathOf() != nil {
		t.Error("a path leaf passes for the accessor it names")
	}
}

func TestBind_TellsWhatAnElementHoldsOnce(t *testing.T) {
	item := Element("el0", nil)
	item.Bind(Argument("v").Index(Counter("i0", 0)))
	if got := pathOf(item.Member("a", true)); got != "'$['+i0+'].a'" {
		t.Errorf("printed %s", got)
	}
	expectPanic(t, "can be bound: el0", func() { item.Bind(Argument("v")) })
	expectPanic(t, "can be bound: v", func() { Argument("v").Bind(Argument("v")) })
}

func TestReadsLocal_SeesAnArgument(t *testing.T) {
	v, utl, index := Argument("v"), Argument("utl"), Counter("i0", 0)
	for _, row := range []struct {
		text        string
		node        *Node
		readsV      bool
		readsHelper bool
	}{
		{"v", v.Node(), true, false},
		{"v.a[i0]", v.Member("a", true).Index(index).Node(), true, false},
		{"o[v]", Argument("o").Index(v).Node(), true, false},
		{"el0", Element("el0", v).Node(), false, false},
		{"utl.isInvalid(v)", Code(utl, ".isInvalid(", v, ")"), true, true},
		{"'utl'", Text("'utl'"), false, false},
	} {
		if got := row.node.Src(); got != row.text {
			t.Errorf("printed %q, want %q", got, row.text)
		}
		if readsV, readsHelper := ReadsLocal(row.node, v), ReadsLocal(row.node, utl); readsV != row.readsV || readsHelper != row.readsHelper {
			t.Errorf("%s: reads v = %v, utl = %v, want %v, %v", row.text, readsV, readsHelper, row.readsV, row.readsHelper)
		}
	}
}

func TestReadsLocal_WalksToTheLeaves(t *testing.T) {
	v, i1 := Argument("v"), Counter("i1", 0)
	el1, el10 := Element("el1", v.Index(i1)), Element("el10", nil)
	hoisted := Const("ctxFn0", Wrap("function(v){return ", el1.Node(), "}"))
	for _, row := range []struct {
		name string
		node *Node
		want bool
	}{
		{"nothing", nil, false},
		{"the local", el1.Node(), true},
		{"a member of it, deep in a tree", Code("(", Code("typeof ", el1.Member("a", true)), ")"), true},
		{"its length", el1.FromEnd(1).Node(), true},
		{"used as an index", v.Index(el1).Node(), true},
		{"it, asserted", el1.NonNull(true).Node(), true},
		{"a local whose name starts the same", el10.Node(), false},
		{"text spelling it", Text("'el1'"), false},
		{"what it holds", v.Index(i1).Node(), false},
		{"the path to it", Path(el1), false},
		{"a value it was put into", v.Replaced("a", el1).Node(), false},
		{"a function that reads its own", hoisted.Reference(), false},
		{"that function's line", hoisted.Node(), true},
	} {
		if got := ReadsLocal(row.node, el1); got != row.want {
			t.Errorf("%s: reads el1 = %v, want %v", row.name, got, row.want)
		}
	}
}

func TestLocalsRead_KeepsTheAskedOrder(t *testing.T) {
	v, i0, k0 := Argument("v"), Counter("i0", 0), Key("k0", nil)
	item := Element("el0", v.Index(i0))
	asked := []*Accessor{v, item, i0, k0}
	for _, row := range []struct {
		name string
		node *Node
		want []string
	}{
		{"nothing", nil, nil},
		{"text", Text("v"), nil},
		{"a path and code", Code("throw ", Path(item.Member("a", true)), ";", item), []string{"el0", "i0"}},
		{"a key a path reads", Path(v.Index(k0)), []string{"k0"}},
		{"what a path reads the length of", Path(v.FromEnd(1)), []string{"v"}},
		{"all of them", Code(k0, i0, item, v), []string{"v", "el0", "i0", "k0"}},
		{"a call's arguments", Code(Const("ctxFn0", Text("1")).Reference(), "(", i0, ")"), []string{"i0"}},
		{"other locals of those names", Code(Argument("v"), Counter("i0", 0)), nil},
	} {
		if got := localNames(LocalsRead(row.node, asked)); !slices.Equal(got, row.want) {
			t.Errorf("%s: reads %v, want %v", row.name, got, row.want)
		}
	}
}
