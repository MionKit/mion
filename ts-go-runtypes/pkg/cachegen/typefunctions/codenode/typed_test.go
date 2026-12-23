package codenode

import (
	"slices"
	"testing"
)

// typeRows: a new type kind fails the test until the printer, the names walk and this table know it.
var typeRows = map[TSKind]struct {
	build func(a, b *TSType) *TSType
	text  string
	names []TypeName
}{
	TSName:   {func(a, _ *TSType) *TSType { return a }, "T_a", namesA},
	TSWord:   {func(_, _ *TSType) *TSType { return WordType("unknown") }, "unknown", nil},
	TSNumber: {func(_, _ *TSType) *TSType { return NumberType(-1) }, "-1", nil},
	TSSuffix: {func(a, _ *TSType) *TSType { return a.At(2).Items().Array() }, "T_a[2][number][]", namesA},
	TSUnion:  {func(a, b *TSType) *TSType { return UnionType(b, a) }, "W_b | T_a", namesBA},
	TSTuple: {func(a, b *TSType) *TSType {
		return TupleType(TSItem{Type: b}, TSItem{Type: a, Optional: true}, TSItem{Type: a.Array(), Rest: true})
	}, "[W_b, T_a?, ...T_a[]]", namesBA},
	TSParens: {func(a, _ *TSType) *TSType { return a.Parens() }, "(T_a)", namesA},
	TSFunction: {func(a, b *TSType) *TSType {
		return FunctionType(a, TSItem{Name: "v", Type: b}, TSItem{Name: "w", Type: a, Optional: true}, TSItem{Name: "rest", Type: a.Array(), Rest: true})
	}, "(v: W_b, w?: T_a, ...rest: T_a[]) => T_a", namesBA},
	TSConstructor: {func(a, b *TSType) *TSType {
		return AbstractConstructorType(a, TSItem{Name: "args", Type: b.Array(), Rest: true})
	},
		"abstract new (...args: W_b[]) => T_a", namesBA},
	TSPredicate: {func(a, _ *TSType) *TSType { return PredicateType("v", a) }, "v is T_a", namesA},
	TSGeneric:   {func(a, b *TSType) *TSType { return GenericType("Record", b, a) }, "Record<W_b, T_a>", namesBA},
	TSObject: {func(a, b *TSType) *TSType {
		return ObjectType(TSItem{Name: "a", Type: b, Optional: true}, TSItem{Name: "[k: string]", Type: a})
	}, "{a?: W_b; [k: string]: T_a}", namesBA},
}

var (
	namesA  = []TypeName{{ValueType, "a"}}
	namesBA = []TypeName{{WireType, "b"}, {ValueType, "a"}}
)

func TestConstructorType_IsNotAbstract(t *testing.T) {
	if got, _ := PrintAs(Annotation(ConstructorType(WordType("Date")), false), TS); got != ": new () => Date" {
		t.Errorf("got %q", got)
	}
}

func TestTypeWalks_KnowEveryKind(t *testing.T) {
	names := func() (*TSType, *TSType) {
		return NameType(TypeName{ValueType, "a"}), NameType(TypeName{WireType, "b"})
	}
	built := map[TSKind]*TSType{}
	for kind := range tsKindCount {
		row, ok := typeRows[kind]
		if !ok {
			t.Errorf("type kind %d has no row", kind)
			continue
		}
		of := row.build(names())
		built[kind] = of
		if of.kind != kind {
			t.Errorf("row %d builds kind %d", kind, of.kind)
		}
		node := Annotation(of, false)
		got, printed := PrintAs(node, TS)
		if got != ": "+row.text || node.Src() != Mark+": "+row.text+Mark {
			t.Errorf("type kind %d prints %q, want %q", kind, got, row.text)
		}
		if walked := TypeNames(node); !slices.Equal(walked, row.names) || !slices.Equal(printed, row.names) {
			t.Errorf("type kind %d names %v and prints %v, want %v", kind, walked, printed, row.names)
		}
		if again := row.build(names()); !sameType(of, again) {
			t.Errorf("type kind %d built twice differs", kind)
		}
	}
	for one, of := range built {
		for other, with := range built {
			if (one == other) != sameType(of, with) {
				t.Errorf("type kinds %d and %d compare as %v", one, other, one != other)
			}
		}
	}
}

// Each pair prints apart, so a parent may not keep one for the other.
func TestSameType_ReadsEveryField(t *testing.T) {
	a := NameType(TypeName{ValueType, "a"})
	word := WordType("any")
	for _, pair := range [][2]*TSType{
		{a, NameType(TypeName{WireType, "a"})}, {a, NameType(TypeName{ValueType, "b"})}, {a.At(1), a.At(2)}, {a.Array(), word.Array()},
		{UnionType(a), UnionType(a, a)}, {UnionType(a), UnionType(word)}, {a, nil},
		{TupleType(TSItem{Type: a}), TupleType(TSItem{Type: a, Optional: true})}, {TupleType(TSItem{Type: a}), TupleType(TSItem{Type: a, Rest: true})},
		{ObjectType(TSItem{Name: "x", Type: a}), ObjectType(TSItem{Name: "y", Type: a})},
	} {
		if sameType(pair[0], pair[1]) || sameType(pair[1], pair[0]) {
			t.Errorf("%v and %v compare as one type", pair[0], pair[1])
		}
	}
	child := Text("x")
	for _, pair := range [][2]*Node{
		{Cast(child, a, 0), Cast(child, a, InParens)}, {Cast(child, a, 0), Cast(Text("y"), a, 0)}, {Cast(child, a, 0), Cast(child, word, 0)},
		{Annotation(a, true), Annotation(a, false)}, {NonNull(child), NonNull(Text("y"))},
	} {
		if SameBuild(pair[0], pair[1]) {
			t.Errorf("%q and %q compare as one build", pair[0].Src(), pair[1].Src())
		}
	}
}

// An untyped walk names no type, so nothing typed is built around it.
func TestTypes_NoTypeBuildsNothing(t *testing.T) {
	var none *TSType
	word := WordType("any")
	for i, of := range []*TSType{
		NameType(TypeName{}), none.At(1), none.Items(), none.Array(), none.Parens(), PredicateType("v", none), UnionType(word, none),
		TupleType(TSItem{Type: none}), FunctionType(none), FunctionType(word, TSItem{Name: "v"}), ConstructorType(none), AbstractConstructorType(none), GenericType("Record", word, none),
		ObjectType(TSItem{Name: "a"}),
	} {
		if of != nil {
			t.Errorf("type %d is built from no type", i)
		}
	}
	child := Text("x")
	if Annotation(nil, true) != nil || TypeArguments() != nil || TypeArguments(word, nil) != nil || Cast(child, nil, InParens) != child ||
		Cast(nil, word, 0) != nil || NonNull(nil) != nil {
		t.Error("a construct with nothing to say is a node")
	}
}

func TestCast_WritesItsForm(t *testing.T) {
	child, any := Text("x"), WordType("any")
	for form, want := range []string{"x as any", "(x as any)", "x as unknown as any", "(x as unknown as any)", "(x) as any",
		"((x) as any)", "(x) as unknown as any", "((x) as unknown as any)"} {
		if got, _ := PrintAs(Cast(child, any, CastForm(form)), TS); got != want {
			t.Errorf("form %d prints %q, want %q", form, got, want)
		}
		if got, _ := PrintAs(Argument("x").As(any, CastForm(form)).Node(), TS); got != want {
			t.Errorf("form %d of a value prints %q, want %q", form, got, want)
		}
	}
}

// The path to a value cast in the middle of it has no cast in untyped code.
func TestPrintAs_WritesAPathInItsMode(t *testing.T) {
	local := Element("el0", Argument("v").Index(Counter("i0", 0)))
	path := Path(local.As(WordType("any"), InParens).FromEnd(1))
	for mode, want := range map[Mode]string{JS: "'$['+i0+']['+(el0.length - 1)+']'", TS: "'$['+i0+']['+((el0 as any).length - 1)+']'"} {
		if got, _ := PrintAs(path, mode); got != want {
			t.Errorf("mode %d prints %q, want %q", mode, got, want)
		}
	}
}

func TestMarkUnread_AsksWhatTheBodyReads(t *testing.T) {
	v, item, index := Argument("v"), Element("el0", nil), Counter("i0", 0)
	at := Element("el0", v.Index(index))
	isValue := PredicateType("v", WordType("string"))
	for _, row := range []struct {
		name   string
		params []Param
		result *TSType
		body   *Node
		want   string
	}{
		{"read", []Param{{Local: v}}, isValue, v.Member("a", true).Node(), "function(v): v is string{v.a}"},
		{"unread, the result named with it", []Param{{Local: v}}, isValue, Text("false"), "function(_v): _v is string{false}"},
		{"unread, the result names another", []Param{{Local: v}, {Local: item}}, isValue, v.Node(), "function(v,_el0): v is string{v}"},
		{"read by an error path alone", []Param{{Local: item}, {Local: index}}, nil, Path(at), "function(_el0,i0){'$['+i0+']'}"},
		{"read by the length in an error path alone", []Param{{Local: v}, {Local: item}}, nil, Path(v.FromEnd(1)), "function(v,_el0){'$['+(v.length - 1)+']'}"},
		{"no body", []Param{{Local: v}}, nil, nil, "function(_v){}"},
		{"assumed read", []Param{{Local: item}, {Local: v}}, nil, Text("1"), "function(_el0,v){1}"},
	} {
		function := Function(FunctionCode{Params: row.params, Result: row.result, Body: row.body})
		if row.name == "assumed read" {
			function.MarkUnread(v)
		} else {
			function.MarkUnread()
		}
		if got, _ := PrintAs(function, TS); got != row.want {
			t.Errorf("%s: printed %q, want %q", row.name, got, row.want)
		}
		function.Src()
		expectPanic(t, "unprinted function", func() { function.MarkUnread() })
	}
	expectPanic(t, "unprinted function", func() { Text("function(){}").MarkUnread() })
}

func TestAddParam_TakesAnUnprintedFunction(t *testing.T) {
	function := Function(FunctionCode{Body: Text("a;")})
	function.addParam(Param{Local: Argument("v"), Optional: true, Type: WordType("any")})
	if got := function.Src(); got != "function(v"+Mark+"?: any"+Mark+"){a;}" {
		t.Errorf("printed %q", got)
	}
	if function.End() != EndBrace {
		t.Error("a function does not end in a brace")
	}
	for _, refused := range []*Node{function, Text("function(){}")} {
		expectPanic(t, "unprinted function", func() { refused.addParam(Param{Local: Argument("w")}) })
	}
}
