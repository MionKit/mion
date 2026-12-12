package reflection

import (
	"slices"
	"testing"
)

func TestNonDataPositions_EveryKindHasARow(t *testing.T) {
	for kind := KindNever; kind < NumKinds; kind++ {
		if _, ok := nonDataPositionArm(kind); !ok {
			t.Errorf("kind %d has no arm in nonDataPositionArm: say which of its slots hold data", kind)
		}
	}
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
		{"never member dropped", object(prop("a", &RunType{Kind: KindString}), prop("n", &RunType{Kind: KindNever})), []string{"n"}},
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
		{"7 levels down is checked", nest(6, object(prop("f", &RunType{Kind: KindFunction}))), []string{"l.l.l.l.l.l.f"}},
		{"8 levels down is kept", nest(7, object(prop("f", &RunType{Kind: KindFunction}))), nil},
		{"tuple 7 levels down is checked", object(prop("a", nestTuple(6, &RunType{Kind: KindSymbol}))), []string{"a[0][0][0][0][0][0]"}},
		{"tuple 8 levels down is kept", object(prop("a", nestTuple(7, &RunType{Kind: KindSymbol}))), nil},
		{"Date is a leaf", object(prop("d", &RunType{Kind: KindClass, SubKind: SubKindDate})), nil},
	}
	for _, testCase := range cases {
		var got []string
		for _, position := range NonDataPositions(testCase.root, nil) {
			got = append(got, position.Path)
		}
		if !slices.Equal(got, testCase.want) {
			t.Errorf("%s: paths = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// A cycle ends at the repeated id; a ref resolves through the table.
func TestNonDataPositions_CycleAndRef(t *testing.T) {
	node := &RunType{ID: "node", Kind: KindObjectLiteral}
	node.Children = []*RunType{prop("next", NewRef("node")), prop("cb", NewRef("fn"))}
	refTable := map[string]*RunType{"node": node, "fn": {ID: "fn", Kind: KindFunction}}
	positions := NonDataPositions(node, refTable)
	if len(positions) != 1 || positions[0].Path != "cb" || positions[0].Class != NonDataFunction {
		t.Fatalf("positions = %+v, want one function at cb", positions)
	}
}
