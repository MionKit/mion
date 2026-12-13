package reflection

import (
	"slices"
	"testing"
)

// Every kind has an arm: one that reads the value, or Data for a kind only reached through its owner.
func TestValueNonData_EveryKindHasARow(t *testing.T) {
	for kind := KindNever; kind < 256; kind++ {
		known := FamilyOf(kind) != FamilyUnknown || kind == KindTypeParameter || kind == KindInfer
		if _, ok := valueNonDataArm(kind); known && !ok {
			t.Errorf("kind %d has no arm in valueNonDataArm: say how a value of it is read", kind)
		}
	}
}

func TestValueNonData(t *testing.T) {
	str := func() *RunType { return &RunType{Kind: KindString} }
	sym := func() *RunType { return &RunType{Kind: KindSymbol} }
	fn := func() *RunType { return &RunType{Kind: KindFunction} }
	never := func() *RunType { return &RunType{Kind: KindNever} }
	prop := func(name string, child *RunType) *RunType {
		return &RunType{Kind: KindPropertySignature, Name: name, Child: child}
	}
	object := func(members ...*RunType) *RunType { return &RunType{Kind: KindObjectLiteral, Children: members} }
	array := func(item *RunType) *RunType { return &RunType{Kind: KindArray, Child: item} }
	union := func(arms ...*RunType) *RunType { return &RunType{Kind: KindUnion, Children: arms} }
	mapOf := func(key, value *RunType) *RunType {
		return &RunType{Kind: KindClass, SubKind: SubKindMap, Arguments: []*RunType{{Child: key}, {Child: value}}}
	}
	cases := []struct {
		name string
		node *RunType
		want NonData
	}{
		{"leaf symbol", sym(), NonDataSymbol},
		{"leaf function", fn(), NonDataFunction},
		{"string", str(), Data},
		{"symbol[]", array(sym()), NonDataSymbol},
		{"never[] is an empty array", array(never()), Data},
		{"tuple with a symbol slot", &RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: str()}, {Kind: KindTupleMember, Child: sym()}}}, NonDataSymbol},
		{"Map<string, symbol>", mapOf(str(), sym()), NonDataSymbol},
		{"Map<string, string>", mapOf(str(), str()), Data},
		{"Set<() => void>", &RunType{Kind: KindClass, SubKind: SubKindSet, Arguments: []*RunType{{Child: fn()}}}, NonDataFunction},
		{"written {}", object(), Data},
		{"{s: symbol}", object(prop("s", sym())), NonDataAllSkipped},
		{"{s: symbol; n: string}", object(prop("s", sym()), prop("n", str())), Data},
		{"{s: symbol[]}", object(prop("s", array(sym()))), NonDataAllSkipped},
		{"{b: {s: symbol}}", object(prop("b", object(prop("s", sym())))), NonDataAllSkipped},
		{"{n: never} keeps the object", object(prop("n", never())), Data},
		{"methods only", object(&RunType{Kind: KindMethodSignature, Name: "run"}), NonDataAllSkipped},
		{"methods plus a data member", object(&RunType{Kind: KindMethodSignature, Name: "run"}, prop("n", str())), Data},
		{"symbol-keyed member is not a value drop", object(prop("@@iterator", sym())), Data},
		{"Record<string, symbol>", object(&RunType{Kind: KindIndexSignature, Index: str(), Child: sym()}), NonDataAllSkipped},
		{"[key: symbol] signature is a key drop", object(&RunType{Kind: KindIndexSignature, Index: sym(), Child: sym()}), Data},
		{"pattern key keeps the object", &RunType{Kind: KindObjectLiteral, SchemaChecks: SchemaChecks{PatternProps: []*PatternPropCheck{{Source: "^x", Key: str(), Value: str()}}}, Children: []*RunType{prop("s", sym())}}, Data},
		{"user class with a symbol field", &RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "s", Child: sym()}}}, NonDataAllSkipped},
		{"static member is not data", &RunType{Kind: KindClass, Children: []*RunType{{Kind: KindProperty, Name: "s", IsStatic: true, Child: str()}, {Kind: KindProperty, Name: "t", Child: sym()}}}, NonDataAllSkipped},
		{"union of non-data arms", union(fn(), &RunType{Kind: KindRegexp}), NonDataAllSkipped},
		{"union with a data arm", union(array(sym()), str()), Data},
		{"union symbol[] | {s: symbol}", union(array(sym()), object(prop("s", sym()))), NonDataAllSkipped},
		{"intersection reaches emitters merged", &RunType{Kind: KindIntersection, Children: []*RunType{sym()}}, Data},
	}
	for _, testCase := range cases {
		if got := ValueNonData(testCase.node, nil); got != testCase.want {
			t.Errorf("%s: ValueNonData = %d, want %d", testCase.name, got, testCase.want)
		}
	}
}

// A cycle counts as data: `interface Node {next: Node}` is written as `{next: {...}}`, never dropped.
func TestValueNonData_CycleIsData(t *testing.T) {
	node := &RunType{ID: "node", Kind: KindObjectLiteral}
	node.Children = []*RunType{{Kind: KindPropertySignature, Name: "next", Child: NewRef("node")}}
	resolve := func(ref *RunType) *RunType {
		if ref.Kind == KindRef && ref.ID == "node" {
			return node
		}
		return ref
	}
	if got := ValueNonData(node, resolve); got != Data {
		t.Errorf("ValueNonData(cycle) = %d, want Data", got)
	}
}

func TestAllSkippedParts(t *testing.T) {
	sym := &RunType{Kind: KindSymbol}
	fn := &RunType{Kind: KindFunction}
	symbolProp := &RunType{Kind: KindPropertySignature, Name: "a", Child: sym}
	never := &RunType{Kind: KindPropertySignature, Name: "n", Child: &RunType{Kind: KindNever}}
	method := &RunType{Kind: KindMethodSignature, Name: "run"}
	object := &RunType{Kind: KindObjectLiteral, Children: []*RunType{symbolProp, never, method}}
	if got := AllSkippedParts(object, nil); !slices.Equal(got, []*RunType{symbolProp, method}) {
		t.Errorf("object parts = %v, want `a` and the method (a never member is not a value drop)", got)
	}
	union := &RunType{Kind: KindUnion, Children: []*RunType{sym, fn}}
	if got := AllSkippedParts(union, nil); !slices.Equal(got, []*RunType{sym, fn}) {
		t.Errorf("union parts = %v, want both arms", got)
	}
	if got := AllSkippedParts(&RunType{Kind: KindObjectLiteral, Children: []*RunType{symbolProp, {Kind: KindPropertySignature, Name: "b", Child: &RunType{Kind: KindString}}}}, nil); got != nil {
		t.Errorf("object with data parts = %v, want nil", got)
	}
}
