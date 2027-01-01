package reflection

import (
	"slices"
	"strconv"
	"testing"
)

// valueRows is one value per kind with the verdict ValueNonData gives it; a nil row is a kind no value has.
func valueRows() map[ReflectionKind]struct {
	node *RunType
	want NonData
} {
	type row = struct {
		node *RunType
		want NonData
	}
	str := &RunType{Kind: KindString}
	sym := &RunType{Kind: KindSymbol}
	rows := map[ReflectionKind]row{
		KindUnion:           {&RunType{Kind: KindUnion, Children: []*RunType{sym, {Kind: KindFunction}}}, NonDataAllSkipped},
		KindArray:           {&RunType{Kind: KindArray, Child: sym}, NonDataSymbol},
		KindTuple:           {&RunType{Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: sym}}}, NonDataSymbol},
		KindClass:           {&RunType{Kind: KindClass, Children: []*RunType{{Kind: KindMethod, Name: "run"}}}, NonDataAllSkipped},
		KindObjectLiteral:   {&RunType{Kind: KindObjectLiteral, Children: []*RunType{{Kind: KindPropertySignature, Name: "a", Child: str}}}, Data},
		KindMethod:          {&RunType{Kind: KindMethod, Name: "run"}, NonDataFunction},
		KindMethodSignature: {&RunType{Kind: KindMethodSignature, Name: "run"}, NonDataFunction},
		KindCallSignature:   {&RunType{Kind: KindCallSignature}, NonDataFunction},
		KindNever:           {&RunType{Kind: KindNever}, NonDataNever},
		KindSymbol:          {sym, NonDataSymbol},
		KindRegexp:          {&RunType{Kind: KindRegexp}, NonDataOpaque},
		KindLiteral:         {&RunType{Kind: KindLiteral, Literal: "a"}, Data},
		KindFunction:        {&RunType{Kind: KindFunction}, NonDataFunction},
		KindPromise:         {&RunType{Kind: KindPromise, Child: str}, NonDataOpaque},
		KindParameter:       {&RunType{Kind: KindParameter, Child: sym}, Data},
	}
	for _, kind := range []ReflectionKind{KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean,
		KindBigInt, KindNull, KindUndefined, KindTemplateLiteral, KindEnum, KindEnumMember, KindTypeParameter, KindInfer,
		KindIntersection, KindTupleMember, KindRest, KindProperty, KindPropertySignature, KindIndexSignature} {
		rows[kind] = row{&RunType{Kind: kind, Child: sym}, Data}
	}
	return rows
}

// Every kind has an arm and a row, and each row gets its verdict from the real walk. A member node is Data: shortcuts
// ask about it directly, and its owner's arm reads its value.
func TestValueNonData_EveryKindHasARow(t *testing.T) {
	rows := valueRows()
	for kind := KindNever; kind < NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row in valueRows", kind)
			continue
		}
		var got NonData
		if panicked(func() { got = ValueNonData(row.node, nil) }) {
			t.Errorf("kind %d has no case in valueNonDataVisitor: say how a value of it is read", kind)
			continue
		}
		if got != row.want {
			t.Errorf("kind %d: ValueNonData = %v, want %v", kind, got, row.want)
		}
	}
}

// panicked catches the panic a visitor raises on a kind it has no case for.
func panicked(run func()) (did bool) {
	defer func() { did = recover() != nil }()
	run()
	return false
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
		{"{n: never} beside a method is refused, not skipped", object(prop("n", never()), &RunType{Kind: KindMethodSignature, Name: "run"}), Data},
		{"{n?: never} beside a method", object(&RunType{Kind: KindPropertySignature, Name: "n", Optional: true, Child: never()}, &RunType{Kind: KindMethodSignature, Name: "run"}), NonDataAllSkipped},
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
	never := &RunType{Kind: KindPropertySignature, Name: "n", Optional: true, Child: &RunType{Kind: KindNever}}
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

// A type shared many times deep is read once: `S_k = {a: S_k-1; b: S_k-1}` over 40 levels ends at once.
func TestValueNonData_SharedTypeReadOnce(t *testing.T) {
	node := &RunType{Kind: KindObjectLiteral, Children: []*RunType{{Kind: KindPropertySignature, Name: "s", Child: &RunType{Kind: KindSymbol}}}}
	for range 40 {
		node = &RunType{Kind: KindObjectLiteral, Children: []*RunType{
			{Kind: KindPropertySignature, Name: "a", Child: node},
			{Kind: KindPropertySignature, Name: "b", Child: node},
		}}
	}
	if got := ValueNonData(node, nil); got != NonDataAllSkipped {
		t.Errorf("ValueNonData = %v, want NonDataAllSkipped", got)
	}
}

// linkedTuples(3): `type T0 = [string, T1 | null, T2 | null]`, and so on.
func linkedTuples(count int) map[string]*RunType {
	nodes := map[string]*RunType{"str": {ID: "str", Kind: KindString}, "null": {ID: "null", Kind: KindNull}}
	for i := range count {
		tuple := &RunType{ID: "T" + strconv.Itoa(i), Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: NewRef("str")}}}
		for j := range count {
			if j != i {
				tuple.Children = append(tuple.Children, &RunType{Kind: KindTupleMember, Child: NewRef("U" + strconv.Itoa(j))})
			}
		}
		union := &RunType{ID: "U" + strconv.Itoa(i), Kind: KindUnion, Children: []*RunType{NewRef(tuple.ID), NewRef("null")}}
		nodes[tuple.ID], nodes[union.ID] = tuple, union
	}
	return nodes
}

// Linked tuples are each read once, not once per path through the group.
func TestValueNonData_LinkedTuplesSteps(t *testing.T) {
	const count = 20
	nodes, steps := linkedTuples(count), 0
	resolve := func(ref *RunType) *RunType {
		if ref.Kind != KindRef {
			return ref
		}
		steps++
		return nodes[ref.ID]
	}
	if got := ValueNonData(nodes["T0"], resolve); got != Data {
		t.Errorf("ValueNonData = %v, want Data", got)
	}
	if maxSteps := 3 * count * count; steps > maxSteps {
		t.Errorf("%d steps, want at most %d", steps, maxSteps)
	}
}

// A wrong guess is walked again: in `type A = [B, symbol]; type B = [A]`, B is first read while A is still a guess.
func TestValueNonData_WrongGuessWalksAgain(t *testing.T) {
	symbol := &RunType{Kind: KindSymbol}
	slot := func(child *RunType) *RunType { return &RunType{Kind: KindTupleMember, Child: child} }
	nodes := map[string]*RunType{
		"A": {ID: "A", Kind: KindTuple, Children: []*RunType{slot(NewRef("B")), slot(symbol)}},
		"B": {ID: "B", Kind: KindTuple, Children: []*RunType{slot(NewRef("A"))}},
		"U": {ID: "U", Kind: KindUnion, Children: []*RunType{NewRef("A"), NewRef("B")}},
	}
	resolve := func(ref *RunType) *RunType {
		if ref.Kind == KindRef {
			return nodes[ref.ID]
		}
		return ref
	}
	if got := ValueNonData(nodes["U"], resolve); got != NonDataAllSkipped {
		t.Errorf("ValueNonData = %v, want NonDataAllSkipped: both arms hold a symbol slot", got)
	}
}
