package codenode

import (
	"slices"
	"testing"
)

// typeRows: a new type kind fails the test until the printer and this table know it.
var typeRows = map[TSKind]struct {
	build func(a, b *TSType) *TSType
	text  string
	names []TypeName
}{
	TSName:   {func(a, _ *TSType) *TSType { return a }, "T_a", namesA},
	TSWord:   {func(_, _ *TSType) *TSType { return WordType("unknown") }, "unknown", nil},
	TSNumber: {func(_, _ *TSType) *TSType { return NumberType(-1) }, "-1", nil},
	TSSuffix: {func(a, _ *TSType) *TSType { return a.At(2).Items().Array() }, "T_a[2][number][]", namesA},
	TSUnion:  {func(a, b *TSType) *TSType { return UnionType(b, a) }, "W_b|T_a", namesBA},
	TSTuple: {func(a, b *TSType) *TSType {
		return TupleType(TSItem{Type: b}, TSItem{Type: a, Optional: true}, TSItem{Type: a.Array(), Rest: true})
	}, "[W_b,T_a?,...T_a[]]", namesBA},
	TSParens: {func(a, _ *TSType) *TSType { return a.Parens() }, "(T_a)", namesA},
	TSFunction: {func(a, b *TSType) *TSType {
		return FunctionType(a, TSItem{Name: "v", Type: b}, TSItem{Name: "w", Type: a, Optional: true}, TSItem{Name: "rest", Type: a.Array(), Rest: true})
	}, "(v:W_b,w?:T_a,...rest:T_a[])=>T_a", namesBA},
	TSConstructor: {func(a, b *TSType) *TSType {
		return AbstractConstructorType(a, TSItem{Name: "args", Type: b.Array(), Rest: true})
	},
		"abstract new(...args:W_b[])=>T_a", namesBA},
	TSPredicate: {func(a, _ *TSType) *TSType { return PredicateType("v", a) }, "v is T_a", namesA},
	TSGeneric:   {func(a, b *TSType) *TSType { return GenericType("Record", b, a) }, "Record<W_b,T_a>", namesBA},
	TSObject: {func(a, b *TSType) *TSType {
		return ObjectType(TSItem{Name: "a", Type: b, Optional: true}, TSItem{Name: "[k:string]", Type: a})
	}, "{a?:W_b;[k:string]:T_a}", namesBA},
}

var (
	namesA  = []TypeName{{ValueType, "a"}}
	namesBA = []TypeName{{WireType, "b"}, {ValueType, "a"}}
)

func TestConstructorType_IsNotAbstract(t *testing.T) {
	if got, _ := PrintAs(Annotation(ConstructorType(WordType("Date")), false), TS); got != ":new()=>Date" {
		t.Errorf("got %q", got)
	}
}

func TestGenericNameType_ImportsItsName(t *testing.T) {
	got, names := PrintAs(Annotation(GenericNameType(MockMutable, NameType(TypeName{ValueType, "a"})), false), TS)
	if want := []TypeName{MockMutable, {ValueType, "a"}}; got != ":MockMutable<T_a>" || !slices.Equal(names, want) {
		t.Errorf("got %q naming %v", got, names)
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
		if got != ":"+row.text || node.Src() != "" {
			t.Errorf("type kind %d prints %q, want %q", kind, got, row.text)
		}
		if !slices.Equal(printed, row.names) {
			t.Errorf("type kind %d names %v, want %v", kind, printed, row.names)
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

// A path is written when it is built; one that spells a cast has a TypeScript text of its own.
func TestPrintAs_WritesAPathInItsMode(t *testing.T) {
	local := Element("el0", Argument("v").Index(Counter("i0", 0)))
	cast := local.As(WordType("any"), InParens)
	for _, row := range []struct {
		at     *Accessor
		js, ts string
	}{
		{cast.FromEnd(1), "'$['+i0+']['+(el0.length-1)+']'", "'$['+i0+']['+((el0 as any).length-1)+']'"},
		{local.As(WordType("any"), 0).FromEnd(1), "'$['+i0+']['+(el0.length-1)+']'", "'$['+i0+']['+((el0 as any).length-1)+']'"},
		{cast.Member("a", true), "'$['+i0+'].a'", "'$['+i0+'].a'"},
		{local.FromEnd(1), "'$['+i0+']['+(el0.length-1)+']'", "'$['+i0+']['+(el0.length-1)+']'"},
	} {
		path := Path(row.at)
		if path.text != row.js {
			t.Errorf("%s: before any print the path's text is %q", row.js, path.text)
		}
		for mode, want := range []string{row.js, row.ts} {
			if got, _ := PrintAs(path, Mode(mode)); got != want {
				t.Errorf("mode %d prints %q, want %q", mode, got, want)
			}
		}
	}
}

func TestFunction_MarksWhatItsBodyNeverReads(t *testing.T) {
	v, item, index := Argument("v"), Element("el0", nil), Counter("i0", 0)
	at := Element("el0", v.Index(index))
	anyType := WordType("any")
	isValue := PredicateType("v", WordType("string"))
	for _, row := range []struct {
		name   string
		params []Param
		result *TSType
		body   *Node
		want   string
	}{
		{"read", []Param{{Local: v, Type: anyType}}, isValue, v.Member("a", true).Node(), "function(v:any):v is string{v.a}"},
		{"unread, the result named with it", []Param{{Local: v, Type: anyType}}, isValue, Text("false"), "function(_v:any):_v is string{false}"},
		{"unread, the result names another", []Param{{Local: v, Type: anyType}, {Local: item, Type: anyType}}, isValue, v.Node(), "function(v:any,_el0:any):v is string{v}"},
		{"read by an error path alone", []Param{{Local: item, Type: anyType}, {Local: index, Type: anyType}}, nil, Path(at), "function(_el0:any,i0:any){'$['+i0+']'}"},
		{"read by the length in an error path alone", []Param{{Local: v, Type: anyType}, {Local: item, Type: anyType}}, nil, Path(v.FromEnd(1)), "function(v:any,_el0:any){'$['+(v.length-1)+']'}"},
		{"no body", []Param{{Local: v, Type: anyType}}, nil, nil, "function(_v:any){}"},
		{"a pattern keeps its names", []Param{{Pattern: []*Accessor{v, item}, Type: anyType}, {Local: index, Type: anyType}}, nil, v.Node(), "function([v,el0]:any,_i0:any){v}"},
		{"untyped", []Param{{Local: v}}, nil, Text("1"), "function(v){1}"},
	} {
		function := Function(FunctionCode{Params: row.params, Result: row.result, Body: row.body})
		if got := printTS(function); got != row.want {
			t.Errorf("%s: printed %q, want %q", row.name, got, row.want)
		}
		if !function.Ended() {
			t.Errorf("%s: a function does not end in a brace", row.name)
		}
	}
}

func TestFunction_PrintsEveryForm(t *testing.T) {
	v, key, value := Argument("v"), Element("uk0", nil), Element("uv0", nil)
	anyType, call := WordType("any"), Code("f(", v, ")")
	one, pair := []Param{{Local: v, Type: anyType}}, []Param{{Pattern: []*Accessor{key, value}, Type: TupleType(TSItem{Type: typeA}, TSItem{Type: anyType})}}
	for _, row := range []struct {
		name     string
		function FunctionCode
		js, ts   string
		ended    bool
	}{
		{"keyword", FunctionCode{Name: FunctionName("g"), Params: one, Result: anyType, Body: call, Returns: true},
			"function g(v){return f(v)}", "function g(v:any):any{return f(v)}", true},
		{"arrow of an expression", FunctionCode{Form: ArrowForm, Params: one, Result: anyType, Body: call, Returns: true},
			"(v)=>f(v)", "(v:any):any=>f(v)", false},
		{"arrow of an expression that ends in a brace", FunctionCode{Form: ArrowForm, Params: one, Body: Function(FunctionCode{Body: call}), Returns: true},
			"(v)=>function(){f(v)}", "(v:any)=>function(){f(v)}", true},
		{"arrow of statements", FunctionCode{Form: ArrowForm, Params: one, Body: call}, "(v)=>{f(v)}", "(v:any)=>{f(v)}", true},
		{"arrow that reads nothing", FunctionCode{Form: ArrowForm, Params: one, Body: Text("1"), Returns: true}, "(v)=>1", "(_v:any)=>1", false},
		{"method", FunctionCode{Form: MethodForm, Name: FunctionName("ser"), Params: one, Result: anyType, Body: call, Returns: true},
			"ser(v){return f(v)}", "ser(v:any):any{return f(v)}", true},
		{"pattern", FunctionCode{Form: ArrowForm, Params: pair, Body: value.Node(), Returns: true}, "([uk0,uv0])=>uv0", "([uk0,uv0]:[T_a,any])=>uv0", false},
		{"optional parameter", FunctionCode{Form: ArrowForm, Params: []Param{{Local: v, Type: anyType, Optional: true}}, Body: call, Returns: true},
			"(v)=>f(v)", "(v?:any)=>f(v)", false},
		{"optional parameter nobody reads", FunctionCode{Form: ArrowForm, Params: []Param{{Local: key, Type: anyType, Optional: true}}, Body: Text("1"), Returns: true},
			"(uk0)=>1", "(_uk0?:any)=>1", false},
	} {
		node := Function(row.function)
		if js, ts := node.Src(), printTS(node); js != row.js || ts != row.ts {
			t.Errorf("%s: printed %q and %q, want %q and %q", row.name, js, ts, row.js, row.ts)
		}
		if node.Ended() != row.ended {
			t.Errorf("%s: ended = %v, want %v", row.name, node.Ended(), row.ended)
		}
		checkPrintHoldsChildren(t, node, JS)
		checkPrintHoldsChildren(t, node, TS)
	}
}

func TestReadsLocal_SeesInsideAnArrowAndItsPattern(t *testing.T) {
	outer, key := Argument("v"), Element("uk0", nil)
	arrow := Code("f(", Function(FunctionCode{Form: ArrowForm, Params: []Param{{Pattern: []*Accessor{key}}}, Body: outer.Node(), Returns: true}), ")")
	if !ReadsLocal(arrow, outer) || !ReadsLocal(arrow, key) || ReadsLocal(arrow, Argument("w")) {
		t.Error("an arrow hides what it spells")
	}
}

func TestPrintWithBody_GivesTheBodyAsItPrintsAlone(t *testing.T) {
	v := Argument("v")
	inner := Function(FunctionCode{Name: FunctionName("k1"), Params: []Param{{Local: v}}, Body: Code("g(", v, ");")})
	for _, body := range []*Node{Code("const a=1;", inner, "return k1"), inner, Text("return 1")} {
		function := Function(FunctionCode{Name: FunctionName("g_k1"), Params: []Param{{Local: Argument("utl")}}, Body: body})
		text, printed := PrintWithBody(function)
		if text != function.Src() || printed != body.Src() {
			t.Errorf("printed %q with the body %q, want %q with %q", text, printed, function.Src(), body.Src())
		}
	}
}
