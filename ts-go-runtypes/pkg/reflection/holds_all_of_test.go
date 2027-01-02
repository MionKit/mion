package reflection

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func holdsNode(id string, kind ReflectionKind) *RunType { return &RunType{ID: id, Kind: kind} }

func holdsObject(id string, members ...*RunType) *RunType {
	return &RunType{ID: id, Kind: KindObjectLiteral, Children: members}
}

func holdsProp(name string, value *RunType) *RunType {
	return &RunType{Kind: KindPropertySignature, Name: name, Child: value}
}

func holdsIndex(value *RunType) *RunType {
	return &RunType{Kind: KindIndexSignature, Index: holdsNode("string", KindString), Child: value}
}

func holdsOf(one, other *RunType) bool {
	return HoldsAllOf(one, other, func(node *RunType) *RunType { return node }, &HoldsMemo{})
}

// Every kind has an arm, and each row asks one type against a wider one and back.
func TestHoldsAllOf_EveryKindHasARow(t *testing.T) {
	str, unknown, date := holdsNode("string", KindString), holdsNode("unknown", KindUnknown), &RunType{ID: "date", Kind: KindClass, SubKind: SubKindDate}
	idKey, emailKey := holdsProp("id", str), holdsProp("email", str)
	small, big := holdsObject("small", idKey), holdsObject("big", idKey, emailKey)
	list := func(id string, item *RunType) *RunType { return &RunType{ID: id, Kind: KindArray, Child: item} }
	tuple := func(id string, slot *RunType) *RunType {
		return &RunType{ID: id, Kind: KindTuple, Children: []*RunType{{Kind: KindTupleMember, Child: slot}}}
	}
	union := func(id string, arms ...*RunType) *RunType { return &RunType{ID: id, Kind: KindUnion, Children: arms} }
	type row struct {
		one, other *RunType
		// holds is one against other, back the other way round.
		holds, back bool
	}
	rows := map[ReflectionKind]row{
		KindAny:           {holdsNode("any", KindAny), date, false, true},
		KindUnknown:       {unknown, date, false, true},
		KindObject:        {holdsNode("object", KindObject), small, false, true},
		KindArray:         {list("bigs", big), list("smalls", small), true, false},
		KindTuple:         {tuple("bigSlot", big), tuple("smallSlot", small), true, false},
		KindObjectLiteral: {big, small, true, false},
		KindClass:         {&RunType{ID: "bigClass", Kind: KindClass, Children: big.Children}, &RunType{ID: "smallClass", Kind: KindClass, Children: small.Children}, true, false},
		KindUnion:         {union("bigOrDate", big, date), union("smallOrDate", small, date), true, false},
	}
	for _, kind := range []ReflectionKind{KindString, KindNumber, KindBoolean, KindBigInt, KindNull, KindUndefined, KindVoid,
		KindLiteral, KindTemplateLiteral, KindEnum} {
		rows[kind] = row{holdsNode("scalar", kind), holdsNode("other", KindBigInt), true, true}
	}
	for _, kind := range []ReflectionKind{KindRef, KindNever, KindSymbol, KindRegexp, KindFunction, KindPromise, KindMethod,
		KindMethodSignature, KindCallSignature, KindProperty, KindPropertySignature, KindIndexSignature, KindTupleMember,
		KindParameter, KindRest, KindEnumMember, KindIntersection, KindTypeParameter, KindInfer} {
		rows[kind] = row{holdsNode("none", kind), unknown, false, false}
	}
	for kind := KindRef; kind < NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		if row.one.Kind != kind {
			t.Errorf("the row of kind %d asks about kind %d", kind, row.one.Kind)
		}
		var holds, back bool
		if panicked(func() { holds, back = holdsOf(row.one, row.other), holdsOf(row.other, row.one) }) {
			t.Errorf("kind %d has no case in holdsVisitor: say what writing a value as it keeps", kind)
			continue
		}
		if holds != row.holds || back != row.back {
			t.Errorf("kind %d: holds %v and back %v, want %v and %v", kind, holds, back, row.holds, row.back)
		}
	}
}

func TestHoldsAllOf(t *testing.T) {
	str, num := holdsNode("string", KindString), holdsNode("number", KindNumber)
	unknown, date := holdsNode("unknown", KindUnknown), &RunType{ID: "date", Kind: KindClass, SubKind: SubKindDate}
	kindA, kindB := &RunType{ID: "'a'", Kind: KindLiteral, Literal: "a"}, &RunType{ID: "'b'", Kind: KindLiteral, Literal: "b"}
	eitherKind := &RunType{ID: "either", Kind: KindUnion, Children: []*RunType{kindA, kindB}}
	dateOrString := &RunType{ID: "dateOrString", Kind: KindUnion, Children: []*RunType{str, date}}
	tuple := func(id string, slots ...*RunType) *RunType {
		node := &RunType{ID: id, Kind: KindTuple}
		for _, slot := range slots {
			node.Children = append(node.Children, &RunType{Kind: KindTupleMember, Child: slot})
		}
		return node
	}
	mapOf := func(id string, value *RunType) *RunType {
		return &RunType{ID: id, Kind: KindClass, SubKind: SubKindMap, Arguments: []*RunType{{Kind: KindParameter, Child: str}, {Kind: KindParameter, Child: value}}}
	}
	record := holdsObject("record", holdsIndex(unknown))
	dated := holdsObject("dated", holdsProp("at", date))
	aDate := holdsObject("aDate", holdsProp("a", date))
	for _, tc := range []struct {
		name        string
		one, other  *RunType
		holds, back bool
	}{
		{"a Date before unknown", dated, holdsObject("loose", holdsProp("at", unknown)), true, false},
		{"a missing key", dated, holdsObject("other", holdsProp("b", date)), false, false},
		{"each keeps a Date of its own", holdsObject("x", holdsProp("a", unknown), holdsProp("b", date)), holdsObject("y", holdsProp("a", date), holdsProp("b", unknown)), false, false},
		{"a method, a static or a function is no data", holdsObject("runs", holdsProp("a", unknown), holdsProp("run", holdsNode("function", KindFunction)),
			&RunType{Kind: KindPropertySignature, Name: "made", Child: str, IsStatic: true}), aDate, false, true},
		{"a pattern's keys", &RunType{ID: "pattern", Kind: KindObjectLiteral, SchemaChecks: SchemaChecks{PatternProps: []*PatternPropCheck{{Source: "^x", Value: date}}}}, aDate, true, true},
		{"scalars alike", holdsObject("s", holdsProp("a", str)), holdsObject("n", holdsProp("a", num)), true, true},
		{"named keys before an index signature", dated, record, true, false},
		{"an index signature holds a named key of its type", record, holdsObject("open", holdsProp("a", unknown)), true, true},
		{"told apart by a literal", holdsObject("ka", holdsProp("kind", kindA)), holdsObject("kb", holdsProp("kind", kindB), holdsProp("b", str)), false, false},
		{"a literal beside a wider union", holdsObject("ka2", holdsProp("kind", kindA), holdsProp("at", unknown)), holdsObject("ke", holdsProp("kind", eitherKind), holdsProp("at", date)), false, true},
		{"one arm of a union", date, dateOrString, true, true},
		{"tuples of other lengths", tuple("one", date), tuple("two", date, date), false, false},
		{"a tuple beside a list", tuple("dates", date), &RunType{ID: "unknowns", Kind: KindArray, Child: unknown}, true, false},
		{"a Map's values", mapOf("dates by name", date), mapOf("any by name", unknown), true, false},
		{"an object beside a class", holdsObject("keysOfTick", holdsProp("n", str), holdsProp("m", str)), &RunType{ID: "tick", Kind: KindClass, Children: []*RunType{holdsProp("n", str)}}, false, false},
		{"a Map beside an object", mapOf("dates by name", date), dated, false, false},
	} {
		if holds, back := holdsOf(tc.one, tc.other), holdsOf(tc.other, tc.one); holds != tc.holds || back != tc.back {
			t.Errorf("%s: holds %v and back %v, want %v and %v", tc.name, holds, back, tc.holds, tc.back)
		}
	}
}

// A yes that rests on a pair still open must not outlive a no for that pair, whichever question comes first.
func TestHoldsAllOf_RecursiveAnswersInEitherOrder(t *testing.T) {
	str := holdsNode("string", KindString)
	// outer and inner of one family reach each other; only the left family's outer lacks a key the right one's has.
	family := func(name string, outerKeys ...*RunType) (outer, inner *RunType) {
		outer, inner = holdsObject(name+"Outer"), holdsObject(name+"Inner")
		inner.Children = []*RunType{holdsProp("outer", outer)}
		outer.Children = append([]*RunType{holdsProp("inner", inner)}, outerKeys...)
		return outer, inner
	}
	leftOuter, leftInner := family("left")
	rightOuter, rightInner := family("right", holdsProp("extra", str))
	twinOuter, twinInner := family("twin")
	type question struct {
		one, other *RunType
		want       bool
	}
	questions := []question{
		{leftOuter, rightOuter, false}, {leftInner, rightInner, false}, {rightOuter, leftOuter, true}, {rightInner, leftInner, true},
		{leftOuter, twinOuter, true}, {leftInner, twinInner, true}, {twinInner, rightInner, false},
	}
	random := rand.New(rand.NewSource(1))
	for range 50 {
		random.Shuffle(len(questions), func(i, j int) { questions[i], questions[j] = questions[j], questions[i] })
		memo := &HoldsMemo{}
		for _, ask := range questions {
			if got := HoldsAllOf(ask.one, ask.other, func(node *RunType) *RunType { return node }, memo); got != ask.want {
				t.Fatalf("%s against %s is %v, want %v", ask.one.ID, ask.other.ID, got, ask.want)
			}
		}
	}
}

func TestNarrowFirst_OneOrderForAnyInput(t *testing.T) {
	narrower := map[string]string{"d": "a", "c": "b", "b": "a"}
	for name, tc := range map[string]struct {
		items string
		holds func(one, other string) bool
		want  string
	}{
		"no one is narrower": {"abcd", func(one, other string) bool { return one == other }, "abcd"},
		"a tie":              {"abcd", func(string, string) bool { return true }, "abcd"},
		"a chain":            {"abcd", func(one, other string) bool { return one == other || narrower[one] == other }, "cbda"},
		"a ring":             {"abc", func(one, other string) bool { return one+other == "ab" || one+other == "bc" || one+other == "ca" }, "abc"},
	} {
		items := strings.Split(tc.items, "")
		random := rand.New(rand.NewSource(1))
		for range 50 {
			random.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
			if got := strings.Join(NarrowFirst(slices.Clone(items), strings.Compare, tc.holds), ""); got != tc.want {
				t.Fatalf("%s: %v sorts as %s, want %s", name, items, got, tc.want)
			}
		}
	}
}
