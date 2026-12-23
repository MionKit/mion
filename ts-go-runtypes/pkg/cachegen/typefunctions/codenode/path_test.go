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
	{"key behind a cast", func(v, _, k0 *Accessor) *Accessor { return v.Index(k0.View("", " as T")) }, "'$.'+k0", []string{"k0"}},
	{"key behind an assertion", func(v, _, k0 *Accessor) *Accessor { return v.Index(k0.NonNull(true)) }, "'$.'+k0", []string{"k0"}},
	{"element", func(v, i0, _ *Accessor) *Accessor { return Element("el0", v.Index(i0)).Member("a", true) }, "'$['+i0+'].a'", []string{"i0"}},
	{"from the end", func(v, _, _ *Accessor) *Accessor { return v.FromEnd(2) }, "'$['+(v.length - 2)+']'", nil},
	{"from the end of a local", func(v, i0, _ *Accessor) *Accessor { return Element("el0", v.Index(i0)).FromEnd(1).Member("a", true) },
		"'$['+i0+']['+(el0.length - 1)+'].a'", []string{"i0", "el0"}},
	{"unwrapped", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0).Unwrapped().Member("x", true) }, "'$['+i0+'][1].x'", []string{"i0"}},
	{"unwrapped twice", func(v, _, _ *Accessor) *Accessor { return v.Member("f", true).Unwrapped().Unwrapped() }, "'$.f[1][1]'", nil},
	{"view", func(v, _, _ *Accessor) *Accessor { return v.View("(", " as any)").Member("a", true).NonNull(true) }, "'$.a'", nil},
	{"one local twice", func(v, i0, _ *Accessor) *Accessor { return v.Index(i0).Index(i0) }, "'$['+i0+']['+i0+']'", []string{"i0"}},

	{"replaced member", func(v, _, _ *Accessor) *Accessor { return v.Replaced("data", v.At(1)).Member("data", true) }, "'$[1]'", nil},
	{"another member of a replaced object", func(v, _, _ *Accessor) *Accessor { return v.Replaced("data", v.At(1)).Member("n", true) }, "'$.n'", nil},
	{"replaced object as a whole", func(v, _, _ *Accessor) *Accessor { return v.At(1).Replaced("data", v.At(0)) }, "'$[1]'", nil},
	{"replaced behind locals and views", func(v, _, _ *Accessor) *Accessor {
		return Element("el0", v.Replaced("a", v.At(3)).View("(", " as T)").NonNull(true)).Member("a", true)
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

func TestBind_TellsAPathBuiltEarlier(t *testing.T) {
	item := Element("el0", nil)
	throw := Code("throw utl.invalid('string',", Path(item.Member("a", true)), ");")
	item.Bind(Argument("v").Index(Counter("i0", 0)))
	if got := throw.Src(); got != "throw utl.invalid('string','$['+i0+'].a');" {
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
		{"a view of it", el1.NonNull(true).Node(), true},
		{"a local whose name starts the same", el10.Node(), false},
		{"text spelling it", Text("'el1'"), false},
		{"what it holds", v.Index(i1).Node(), false},
		{"the path to it", Path(el1), false},
		{"a function that reads its own", hoisted.Reference(), false},
		{"that function's line", hoisted.Node(), true},
	} {
		if got := ReadsLocal(row.node, el1); got != row.want {
			t.Errorf("%s: reads el1 = %v, want %v", row.name, got, row.want)
		}
	}
}

// hoist is what the walker builds for a hoisted function: its line and its one call.
func hoist(name, params, args string, body *Node) (*Declaration, *Node) {
	line := Const(name, Function(FunctionCode{Params: []Param{{Local: Element(params, nil)}}, Body: body}))
	call := Code(line.Reference(), "(", Element(args, nil), ")")
	line.MayGrow(call)
	return line, call
}

func typeNamed(local *Accessor) *TSType { return NameType(TypeName{ValueType, local.Text()}) }

func TestPassPathLocals_ThreadsThroughNestedCallers(t *testing.T) {
	v, i0, i1 := Argument("v"), Counter("i0", 0), Counter("i1", 0)
	item := Element("el0", v.Index(i0))
	reader, readerCall := hoist("ctxFn0", "el0", "v[0]", Code("throw ", Path(item.Index(i1)), ";", item))
	caller, callerCall := hoist("ctxFn1", "v", "v", Code("throw ", Path(v.Index(i1)), ";return ", readerCall))
	body := Code("for (let ", i0, " = 0;;) {", callerCall, "}")
	PassPathLocals([]*Declaration{reader, caller}, typeNamed)
	for _, row := range []struct {
		node *Node
		want string
	}{
		{reader.Node(), "const ctxFn0 = function(el0,i0?: T_i0,i1?: T_i1){throw '$['+i0+']['+i1+']';el0}"},
		// Its own path comes first, then what the function it calls needs.
		{caller.Node(), "const ctxFn1 = function(v,i1?: T_i1,i0?: T_i0){throw '$['+i1+']';return ctxFn0(v[0],i0,i1)}"},
		{body, "for (let i0 = 0;;) {ctxFn1(v,i1,i0)}"},
	} {
		if got, _ := PrintAs(row.node, TS); got != row.want {
			t.Errorf("printed %s\nwant    %s", got, row.want)
		}
	}
}

func TestPassPathLocals_LeavesOutWhatTheFunctionDeclares(t *testing.T) {
	v := Argument("v")
	key := Key("k0", v)
	line, call := hoist("ctxFn0", "v", "v", Code("for (const ", key, " in v) throw ", Path(v.Index(key)), ";"))
	plain := Const("re0", Text("/a/"))
	PassPathLocals([]*Declaration{plain, line}, typeNamed)
	if got := line.Node().Src() + ";" + call.Src(); got != "const ctxFn0 = function(v){for (const k0 in v) throw '$.'+k0;};ctxFn0(v)" {
		t.Errorf("printed %s", got)
	}
}

func TestPassPathLocals_PanicsOnAPrintedFunction(t *testing.T) {
	v, i0 := Argument("v"), Counter("i0", 0)
	line, call := hoist("ctxFn0", "v", "v", Path(v.Index(i0)))
	keep := FirstPrintHook
	FirstPrintHook = func(_ *Node, print func() string) string { return print() }
	defer func() { FirstPrintHook = keep }()
	call.Src()
	expectPanic(t, "unprinted", func() { PassPathLocals([]*Declaration{line}, typeNamed) })
}
