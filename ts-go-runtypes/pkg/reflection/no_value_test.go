package reflection

import (
	"testing"
)

type noValueRow struct {
	node *RunType
	want bool
}

// noValueRows is one node per kind, built over a `never` child, with the answer the walk gives it.
func noValueRows() map[ReflectionKind]noValueRow {
	never := &RunType{Kind: KindNever}
	prop := &RunType{Kind: KindPropertySignature, Name: "a", Child: never}
	rows := map[ReflectionKind]noValueRow{
		KindNever:         {never, true},
		KindUnion:         {&RunType{Kind: KindUnion, Children: []*RunType{never, {Kind: KindObjectLiteral, Children: []*RunType{prop}}}}, true},
		KindTuple:         {&RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: never}}}, true},
		KindObjectLiteral: {&RunType{Kind: KindObjectLiteral, Children: []*RunType{prop}}, true},
		KindClass:         {&RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "a", Child: never}}}, true},
	}
	for _, kind := range []ReflectionKind{KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean,
		KindSymbol, KindBigInt, KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindProperty,
		KindMethod, KindFunction, KindParameter, KindPromise, KindTypeParameter, KindEnum, KindIntersection, KindArray,
		KindTupleMember, KindEnumMember, KindRest, KindIndexSignature, KindPropertySignature, KindMethodSignature,
		KindInfer, KindCallSignature} {
		rows[kind] = noValueRow{&RunType{Kind: kind, Child: never}, false}
	}
	return rows
}

func TestNoValue_EveryKindHasARow(t *testing.T) {
	rows := noValueRows()
	for kind := KindNever; kind < NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row in noValueRows", kind)
			continue
		}
		var got bool
		if panicked(func() { got = NoValueIDs(map[string]*RunType{"root": row.node})["root"] }) {
			t.Errorf("kind %d has no case in noValueVisitor: say if a value of it can exist", kind)
			continue
		}
		if got != row.want {
			t.Errorf("kind %d: no value = %v, want %v", kind, got, row.want)
		}
	}
}

func TestNoValueIDs(t *testing.T) {
	str := &RunType{Kind: KindString}
	never := &RunType{Kind: KindNever}
	prop := func(name string, child *RunType) *RunType {
		return &RunType{Kind: KindPropertySignature, Name: name, Child: child}
	}
	object := func(members ...*RunType) *RunType { return &RunType{Kind: KindObjectLiteral, Children: members} }
	tuple := func(slots ...*RunType) *RunType { return &RunType{Kind: KindTuple, Children: slots} }
	slot := func(child *RunType) *RunType { return &RunType{Kind: KindTupleMember, Child: child} }
	cases := []struct {
		name string
		node *RunType
		want bool
	}{
		{"{a: never}", object(prop("a", never)), true},
		{"{b: string; a: {x: never}}", object(prop("b", str), prop("a", object(prop("x", never)))), true},
		{"{a?: never}", object(&RunType{Kind: KindPropertySignature, Name: "a", Optional: true, Child: never}), false},
		{"static a: never", &RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "a", IsStatic: true, Child: never}}}, false},
		{"{[Symbol.iterator]: never}", object(prop("@@iterator", never)), false},
		{"{__proto__: never}", object(prop("__proto__", never)), false},
		{"{a: never[]}", object(prop("a", &RunType{Kind: KindArray, Child: never})), false},
		{"Record<string, never>", object(&RunType{Kind: KindIndexSignature, Index: str, Child: never}), false},
		{"Set<never>", &RunType{Kind: KindClass, SubKind: SubKindSet, Arguments: []*RunType{{Child: never}}}, false},
		{"{a: never} | string", &RunType{Kind: KindUnion, Children: []*RunType{object(prop("a", never)), str}}, false},
		{"union with no arms", &RunType{Kind: KindUnion}, false},
		{"[string, never]", tuple(slot(str), slot(never)), true},
		{"[string, never?]", tuple(slot(str), &RunType{Kind: KindTupleMember, Optional: true, Child: never}), false},
		{"{b: string; a: [symbol, never]}", object(prop("b", str), prop("a", tuple(slot(&RunType{Kind: KindSymbol}), slot(never)))), false},
		{"{a: never} | symbol", &RunType{Kind: KindUnion, Children: []*RunType{object(prop("a", never)), {Kind: KindSymbol}}}, true},
		{"symbol | (() => void)", &RunType{Kind: KindUnion, Children: []*RunType{{Kind: KindSymbol}, {Kind: KindFunction}}}, false},
		{"[string, ...never[]]", tuple(slot(str), &RunType{Kind: KindTupleMember, Flags: []string{"rest"}, Child: never}), false},
	}
	for _, testCase := range cases {
		if got := NoValueIDs(map[string]*RunType{"root": testCase.node})["root"]; got != testCase.want {
			t.Errorf("%s: no value = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// Nodes hold each other by id. `interface A {a: A}` alone counts as a type with values; next to a `never` it has none.
func TestNoValueIDs_RefsAndLoops(t *testing.T) {
	member := func(id, name, child string) *RunType {
		return &RunType{ID: id, Kind: KindPropertySignature, Name: name, Child: NewRef(child)}
	}
	nodes := map[string]*RunType{
		"never": {ID: "never", Kind: KindNever},
		"loop":  {ID: "loop", Kind: KindObjectLiteral, Children: []*RunType{NewRef("loop.a")}}, "loop.a": member("loop.a", "a", "loop"),
		"dead":   {ID: "dead", Kind: KindObjectLiteral, Children: []*RunType{NewRef("dead.a"), NewRef("dead.b")}},
		"dead.a": member("dead.a", "a", "dead"), "dead.b": member("dead.b", "b", "never"),
		"outer": {ID: "outer", Kind: KindObjectLiteral, Children: []*RunType{NewRef("outer.a")}}, "outer.a": member("outer.a", "a", "dead"),
		"list": {ID: "list", Kind: KindArray, Child: NewRef("dead")},
	}
	got := NoValueIDs(nodes)
	for id, want := range map[string]bool{"never": true, "loop": false, "dead": true, "outer": true, "list": false, "loop.a": false, "dead.b": false} {
		if got[id] != want {
			t.Errorf("%s: no value = %v, want %v", id, got[id], want)
		}
	}
}
