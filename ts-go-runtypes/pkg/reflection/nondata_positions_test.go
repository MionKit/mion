package reflection

import (
	"slices"
	"strings"
	"testing"
)

func TestNonDataPositions_EveryKindHasARow(t *testing.T) {
	for kind := KindNever; kind < NumKinds; kind++ {
		if panicked(func() { NonDataPositions(&RunType{Kind: kind}, nil, 0, nil) }) {
			t.Errorf("kind %d has no case in nonDataPositionVisitor: say which of its slots hold data", kind)
		}
	}
}

// TestNonDataPositions_EveryArmReports runs each arm that descends on one non-data value in its slot, so a broken
// row fails here. Leaf rows must find nothing below themselves.
func TestNonDataPositions_EveryArmReports(t *testing.T) {
	fn := func() *RunType { return &RunType{Kind: KindFunction} }
	parents := map[ReflectionKind]*RunType{
		KindProperty:          object(&RunType{Kind: KindProperty, Name: "f", Child: fn()}),
		KindPropertySignature: object(prop("f", fn())),
		KindMethod:            object(&RunType{Kind: KindMethod, Name: "f"}),
		KindMethodSignature:   object(&RunType{Kind: KindMethodSignature, Name: "f"}),
		KindIndexSignature:    object(&RunType{Kind: KindIndexSignature, Index: &RunType{Kind: KindString}, Child: fn()}),
		KindTupleMember:       &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: fn()}}},
		KindRest:              &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindRest, Child: fn()}}},
		KindClass:             &RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "f", Child: fn()}}},
		KindObjectLiteral:     object(prop("f", fn())),
		KindUnion:             &RunType{Kind: KindUnion, Children: []*RunType{{Kind: KindString}, fn()}},
		KindIntersection:      &RunType{Kind: KindIntersection, Children: []*RunType{object(prop("f", fn()))}},
		KindArray:             &RunType{Kind: KindArray, Child: fn()},
		KindTuple:             &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: fn()}}},
	}
	for kind := KindNever; kind < NumKinds; kind++ {
		// A function in every slot an arm reads: a kind that descends reports one, a leaf none.
		probe := &RunType{Kind: kind, Name: "f", Index: &RunType{Kind: KindString}, Child: fn(),
			Children: []*RunType{fn(), {Kind: KindTupleMember, Child: fn()}, prop("g", fn())}}
		descends := len(inBudget(probe, nil)) != 0
		root, hasRow := parents[kind]
		switch {
		case !descends && hasRow:
			t.Errorf("kind %d is a leaf but has a row here", kind)
		case !descends:
		case !hasRow:
			t.Errorf("kind %d descends but has no row here", kind)
		case len(inBudget(root, nil)) != 1:
			t.Errorf("kind %d: want one position, got %+v", kind, inBudget(root, nil))
		}
	}
}

// inBudget is NonDataPositions at the default depth, without the past-depth list.
func inBudget(root *RunType, refTable map[string]*RunType) []NonDataPosition {
	positions, _, _ := NonDataPositions(root, refTable, 0, noneDead)
	return positions
}

func paths(positions []NonDataPosition) []string {
	var out []string
	for _, position := range positions {
		out = append(out, position.Path)
	}
	return out
}

func prop(name string, value *RunType) *RunType {
	return &RunType{Kind: KindPropertySignature, Name: name, Child: value}
}

func object(members ...*RunType) *RunType {
	return &RunType{Kind: KindObjectLiteral, Children: members}
}

// nest wraps inner in depth objects, each holding the next under `l`.
func nest(depth int, inner *RunType) *RunType {
	for range depth {
		inner = object(prop("l", inner))
	}
	return inner
}

// nestTuple wraps item in depth one-slot tuples.
func nestTuple(depth int, item *RunType) *RunType {
	for range depth {
		item = &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: item}}}
	}
	return item
}

func nativeArgument(value *RunType) *RunType {
	return &RunType{Kind: KindParameter, Child: value}
}

func noneDead() map[string]bool { return nil }

// TestNonDataPositions pins one row per position, each one level below the root and nested one object deeper.
func TestNonDataPositions(t *testing.T) {
	buffer := func() *RunType {
		return &RunType{Kind: KindClass, SubKind: SubKindNonSerializable, TypeName: "SharedArrayBuffer"}
	}
	private := VisibilityPrivate
	cases := []struct {
		name string
		root *RunType
		want []string
	}{
		{"property", object(prop("a", &RunType{Kind: KindNumber}), prop("b", buffer())), []string{"b"}},
		{"optional property", object(&RunType{Kind: KindPropertySignature, Name: "b", Optional: true, Child: &RunType{Kind: KindFunction}}), []string{"b"}},
		{"class property", &RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "rx", Child: &RunType{Kind: KindRegexp}}}}, []string{"rx"}},
		{"index value", object(&RunType{Kind: KindIndexSignature, Index: &RunType{Kind: KindString}, Child: &RunType{Kind: KindPromise}}), []string{"[key]"}},
		{"union arm", &RunType{Kind: KindUnion, Children: []*RunType{{Kind: KindString}, {Kind: KindSymbol}}}, []string{" | arm 2"}},
		{"array item", object(prop("b", &RunType{Kind: KindArray, Child: buffer()})), []string{"b[]"}},
		{"tuple slot", &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: &RunType{Kind: KindNumber}}, {Kind: KindTupleMember, Optional: true, Child: buffer()}}}, []string{"[1]"}},
		{"Set item", &RunType{Kind: KindClass, SubKind: SubKindSet, Arguments: []*RunType{nativeArgument(&RunType{Kind: KindFunction})}}, []string{"<item>"}},
		{"Map key and value", &RunType{Kind: KindClass, SubKind: SubKindMap, Arguments: []*RunType{nativeArgument(&RunType{Kind: KindSymbol}), nativeArgument(buffer())}}, []string{"<key>", "<value>"}},
		{"symbol key", object(prop("\xFE@tag", &RunType{Kind: KindString})), []string{"[tag]"}},
		{"nested", object(prop("a", object(prop("b", &RunType{Kind: KindUnion, Children: []*RunType{{Kind: KindNumber}, {Kind: KindArray, Child: buffer()}}})))), []string{"a.b | arm 2[]"}},
		{"intersection part", &RunType{Kind: KindIntersection, Children: []*RunType{object(prop("f", &RunType{Kind: KindFunction}))}}, []string{"f"}},
		{"root is not a position", buffer(), nil},
		// Each row below mirrors a line of packages/run-types/test/types/dataonly.compile.test.ts.
		{"never items kept as never", object(prop("x", &RunType{Kind: KindArray, Child: &RunType{Kind: KindNever}}),
			prop("y", &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: &RunType{Kind: KindNever}}}})), nil},
		{"__proto__ key", object(prop("__proto__", &RunType{Kind: KindString})), []string{"__proto__"}},
		{"symbol index key", object(&RunType{Kind: KindIndexSignature, Index: &RunType{Kind: KindSymbol}, Child: &RunType{Kind: KindString}}), []string{"[key: symbol]"}},
		{"object-type method", object(&RunType{Kind: KindMethodSignature, Name: "onSave"}), []string{"onSave"}},
		{"class methods, function fields and function getters; statics, private members and data getters are not", &RunType{Kind: KindClass, Children: []*RunType{
			{Kind: KindProperty, Name: "a", Child: &RunType{Kind: KindNumber}},
			{Kind: KindMethod, Name: "fn", Flags: []string{FlagField}},
			{Kind: KindMethod, Name: "m"},
			{Kind: KindProperty, Name: "g", Flags: []string{FlagAccessor}, Child: &RunType{Kind: KindNumber}},
			{Kind: KindProperty, Name: "h", Flags: []string{FlagAccessor}, Child: &RunType{Kind: KindFunction}},
			{Kind: KindProperty, Name: "p", Visibility: &private, Child: &RunType{Kind: KindNumber}},
			{Kind: KindProperty, Name: "s", IsStatic: true, Child: &RunType{Kind: KindFunction}},
		}}, []string{"fn", "m", "h"}},
		{"11 levels down is checked", nest(10, object(prop("f", &RunType{Kind: KindFunction}))), []string{"l.l.l.l.l.l.l.l.l.l.f"}},
		{"symbol-keyed method of an 11-level object is dropped", nest(11, object(&RunType{Kind: KindMethod, Name: "\xFE@tag"})), []string{"l.l.l.l.l.l.l.l.l.l.l[tag]"}},
		{"tuple 11 levels down is checked", object(prop("a", nestTuple(10, &RunType{Kind: KindSymbol}))), []string{"a[0][0][0][0][0][0][0][0][0][0]"}},
		{"Date is a leaf", object(prop("d", &RunType{Kind: KindClass, SubKind: SubKindDate})), nil},
	}
	for _, testCase := range cases {
		positions, pastDepth, _ := NonDataPositions(testCase.root, nil, 0, noneDead)
		if got := paths(positions); !slices.Equal(got, testCase.want) {
			t.Errorf("%s: paths = %q, want %q", testCase.name, got, testCase.want)
		}
		if len(pastDepth) != 0 {
			t.Errorf("%s: past the depth = %+v, want none", testCase.name, pastDepth)
		}
	}
}

// TestNonDataPositions_PastDepth pins the line between the two lists at 11/12/13 levels, default and set.
func TestNonDataPositions_PastDepth(t *testing.T) {
	fnAt := func(level int) *RunType { return nest(level-1, object(prop("f", &RunType{Kind: KindFunction}))) }
	cases := []struct {
		name       string
		root       *RunType
		depth      int
		want, past []string
	}{
		{"11 down, default", fnAt(11), 0, []string{"l.l.l.l.l.l.l.l.l.l.f"}, nil},
		{"12 down, default", fnAt(12), 0, nil, []string{"l.l.l.l.l.l.l.l.l.l.l.f"}},
		{"13 down, default", fnAt(13), 0, nil, []string{"l.l.l.l.l.l.l.l.l.l.l.l.f"}},
		{"12 down, depth 13", fnAt(12), 13, []string{"l.l.l.l.l.l.l.l.l.l.l.f"}, nil},
		{"13 down, depth 14", fnAt(13), 14, []string{"l.l.l.l.l.l.l.l.l.l.l.l.f"}, nil},
		{"13 down, depth 13", fnAt(13), 13, nil, []string{"l.l.l.l.l.l.l.l.l.l.l.l.f"}},
		{"2 down, depth 2", fnAt(2), 2, nil, []string{"l.f"}},
		{"tuple 11 down, default", object(prop("a", nestTuple(11, &RunType{Kind: KindSymbol}))), 0, nil, []string{"a[0][0][0][0][0][0][0][0][0][0][0]"}},
	}
	for _, testCase := range cases {
		positions, pastDepth, _ := NonDataPositions(testCase.root, nil, testCase.depth, noneDead)
		if got := paths(positions); !slices.Equal(got, testCase.want) {
			t.Errorf("%s: in budget = %q, want %q", testCase.name, got, testCase.want)
		}
		if got := paths(pastDepth); !slices.Equal(got, testCase.past) {
			t.Errorf("%s: past the depth = %q, want %q", testCase.name, got, testCase.past)
		}
	}
}

// A recursive class holding a method: the method is found at the class's first level and its repeats never count.
func TestNonDataPositions_RecursiveClassNotPastDepth(t *testing.T) {
	node := &RunType{ID: "node", Kind: KindClass, Children: []*RunType{
		{Kind: KindProperty, Name: "children", Child: &RunType{Kind: KindArray, Child: NewRef("node")}},
		{Kind: KindProperty, Name: "next", Child: NewRef("node")},
		{Kind: KindMethod, Name: "walk"},
	}}
	refTable := map[string]*RunType{"node": node}
	for _, depth := range []int{2, 12} {
		positions, pastDepth, _ := NonDataPositions(node, refTable, depth, noneDead)
		if got := paths(positions); !slices.Equal(got, []string{"walk"}) || len(pastDepth) != 0 {
			t.Errorf("depth %d: in budget %q, past %+v; want walk, none past", depth, got, pastDepth)
		}
	}
	// The same class first met 12 levels down has its method past the default depth.
	positions, pastDepth, _ := NonDataPositions(nest(11, object(prop("n", NewRef("node")))), refTable, 0, noneDead)
	if len(positions) != 0 || !slices.Equal(paths(pastDepth), []string{"l.l.l.l.l.l.l.l.l.l.l.n.walk"}) {
		t.Errorf("in budget %q, past %q; want none, the method once", paths(positions), paths(pastDepth))
	}
}

// A type shared by two branches is checked on each: near its function is in budget, 13 levels down it is past.
func TestNonDataPositions_SharedTypeCheckedOnEveryPath(t *testing.T) {
	refTable := map[string]*RunType{"cb": {ID: "cb", Kind: KindObjectLiteral, Children: []*RunType{prop("f", &RunType{Kind: KindFunction})}}}
	root := object(prop("deep", nest(12, NewRef("cb"))), prop("near", NewRef("cb")))
	positions, pastDepth, _ := NonDataPositions(root, refTable, 0, noneDead)
	if !slices.Equal(paths(positions), []string{"near.f"}) || !slices.Equal(paths(pastDepth), []string{"deep.l.l.l.l.l.l.l.l.l.l.l.l.f"}) {
		t.Errorf("in budget %q, past %q; want near.f, the deep path past", paths(positions), paths(pastDepth))
	}
}

// A platform class is non-data in budget, but never past the depth: DataOnly keeps it at every level.
func TestNonDataPositions_PlatformClassNeverPastDepth(t *testing.T) {
	platform := func() *RunType {
		return &RunType{Kind: KindClass, SubKind: SubKindNonSerializable, ClassRef: &ClassRef{Builtin: "Error"}}
	}
	binary := &RunType{Kind: KindClass, SubKind: SubKindNonSerializable, ClassRef: &ClassRef{Builtin: "Uint8Array", Binary: true}}
	root := object(prop("near", platform()), prop("deep", nest(12, object(prop("e", platform()), prop("b", binary)))))
	positions, pastDepth, _ := NonDataPositions(root, nil, 0, noneDead)
	if !slices.Equal(paths(positions), []string{"near"}) || !slices.Equal(paths(pastDepth), []string{"deep.l.l.l.l.l.l.l.l.l.l.l.l.b"}) {
		t.Errorf("in budget %q, past %q; want near, only the binary view past", paths(positions), paths(pastDepth))
	}
}

// A type reached twice is named once, at the first shallowest path, counting the other.
func TestNonDataPositions_SharedTypeNamedOnce(t *testing.T) {
	refTable := map[string]*RunType{"cb": {ID: "cb", Kind: KindObjectLiteral, Children: []*RunType{prop("f", &RunType{Kind: KindFunction})}}}
	positions := inBudget(object(prop("a", NewRef("cb")), prop("b", NewRef("cb"))), refTable)
	if len(positions) != 1 || positions[0].Path != "a.f" || positions[0].MorePaths != 1 {
		t.Fatalf("positions = %+v, want one function at a.f with 1 more path", positions)
	}
}

// A cycle ends at the repeated id; a ref resolves through the table.
func TestNonDataPositions_CycleAndRef(t *testing.T) {
	node := &RunType{ID: "node", Kind: KindObjectLiteral}
	node.Children = []*RunType{prop("next", NewRef("node")), prop("cb", NewRef("fn"))}
	refTable := map[string]*RunType{"node": node, "fn": {ID: "fn", Kind: KindFunction}}
	positions := inBudget(node, refTable)
	if len(positions) != 1 || positions[0].Path != "cb" || positions[0].Class != NonDataFunction {
		t.Fatalf("positions = %+v, want one function at cb", positions)
	}
}

// A required `never` member is found at any depth, except in an arm of a union that has another one.
func TestNonDataPositions_Impossible(t *testing.T) {
	never, text := &RunType{Kind: KindNever}, &RunType{Kind: KindString}
	private := VisibilityPrivate
	dead := func(id string) *RunType {
		return &RunType{ID: id, Kind: KindObjectLiteral, Children: []*RunType{prop("a", never)}}
	}
	union := func(id string, arms ...*RunType) *RunType { return &RunType{ID: id, Kind: KindUnion, Children: arms} }
	noValue := func() map[string]bool { return map[string]bool{"dead": true, "dead2": true, "allDead": true} }
	cases := []struct {
		name string
		root *RunType
		want []string
	}{
		{"member", object(prop("s", text), prop("n", never)), []string{"n"}},
		{"optional member", object(&RunType{Kind: KindPropertySignature, Name: "n", Optional: true, Child: never}), nil},
		{"index value", object(&RunType{Kind: KindIndexSignature, Index: text, Child: never}), nil},
		{"item and slot", object(prop("x", &RunType{Kind: KindArray, Child: never}), prop("y", &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: never}}})), nil},
		{"private and static", &RunType{Kind: KindClass, Children: []*RunType{
			{Kind: KindProperty, Name: "p", Visibility: &private, Child: never},
			{Kind: KindProperty, Name: "s", IsStatic: true, Child: never},
			{Kind: KindProperty, Name: "\xFE@tag", Visibility: &private, Child: never},
		}}, []string{"p"}},
		{"optional parent", object(&RunType{Kind: KindPropertySignature, Name: "p", Optional: true, Child: dead("dead")}), []string{"p.a"}},
		{"past the DataOnly depth", nest(14, object(prop("n", never))), []string{strings.Repeat("l.", 14) + "n"}},
		{"arm beside a live one", union("live", dead("dead"), text), nil},
		{"arm beside a live one, then the same type alone", object(prop("u", union("live", dead("dead"), text)), prop("v", dead("dead"))), []string{"v.a"}},
		{"pattern and contains rules", object(
			prop("x", &RunType{ID: "list", Kind: KindArray, Child: text, SchemaChecks: SchemaChecks{Contains: []*ContainsCheck{{Child: dead("dead")}}}}),
			prop("y", &RunType{ID: "rules", Kind: KindObjectLiteral, SchemaChecks: SchemaChecks{PatternProps: []*PatternPropCheck{{Source: "^k", Value: object(prop("a", never), prop("f", &RunType{Kind: KindFunction}))}}}}),
		), []string{"x[contains].a", "y[/^k/].a"}},
		{"every arm", union("allDead", dead("dead"), dead("dead2")), []string{" | arm 1.a", " | arm 2.a"}},
	}
	for _, testCase := range cases {
		positions, pastDepth, impossible := NonDataPositions(testCase.root, nil, 0, noValue)
		if got := paths(impossible); !slices.Equal(got, testCase.want) || len(positions)+len(pastDepth) != 0 {
			t.Errorf("%s: want %v, got %v (and %v, %v)", testCase.name, testCase.want, got, positions, pastDepth)
		}
	}
}
