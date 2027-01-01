package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestEncoderOnlyCheck: only a tagged union with a member a plain array could be gates a root, wherever it sits.
func TestEncoderOnlyCheck(t *testing.T) {
	item := func(pos int, id string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Position: &pos, Optional: optional, Child: makeRef(id)}
	}
	rest := func(pos int, id string) *reflection.RunType {
		member := item(pos, id, false)
		member.Flags = []string{"rest"}
		return member
	}
	tuple := func(id string, items ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindTuple, Children: items}
	}
	union := func(id string, members ...string) *reflection.RunType {
		refs := make([]*reflection.RunType, len(members))
		for i, member := range members {
			refs[i] = makeRef(member)
		}
		return &reflection.RunType{ID: id, Kind: reflection.KindUnion, Children: refs}
	}
	object := func(id, prop, child string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: prop, IsSafeName: true, Child: makeRef(child)},
		}}
	}
	base := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		union("sn", "str", "num"),
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("sn")},
		tuple("pair", item(0, "num", false), item(1, "str", false)),
		tuple("one", item(0, "num", false)),
		tuple("three", item(0, "num", false), item(1, "str", false), item(2, "num", false)),
		tuple("optPair", item(0, "num", false), item(1, "str", true)),
		tuple("restPair", item(0, "num", false), rest(1, "str")),
		object("oDate", "k", "dat"),
		object("oStr", "k", "str"),
		object("oPair", "k", "pair"),
		{ID: "obj", Kind: reflection.KindObject},
		{ID: "unk", Kind: reflection.KindUnknown},
		{ID: "strArr", Kind: reflection.KindArray, Child: makeRef("str")},
		tuple("strPair", item(0, "str", false), item(1, "str", false)),
		tuple("restNum", rest(0, "num")),
		tuple("optRest", item(0, "num", true), rest(1, "str")),
		tuple("midRest", item(0, "num", false), rest(1, "str"), item(2, "str", false)),
		tuple("leadRest", rest(0, "str"), item(1, "num", false), item(2, "str", false)),
		tuple("leadRestNum", rest(0, "num"), item(1, "str", false)),
		tuple("leadRestStr", rest(0, "str"), item(1, "str", false)),
		tuple("leadRestThree", rest(0, "num"), item(1, "str", false), item(2, "str", false), item(3, "str", false)),
	}
	cases := []struct {
		name  string
		nodes []*reflection.RunType
		want  bool
	}{
		{"Date | string | [number, string]", []*reflection.RunType{union("root", "dat", "str", "pair")}, true},
		{"[number, string] | string", []*reflection.RunType{union("root", "pair", "str")}, false},
		{"Date | string", []*reflection.RunType{union("root", "dat", "str")}, false},
		{"(string | number)[] | Date | string", []*reflection.RunType{union("root", "arr", "dat", "str")}, true},
		{"[number] | Date | string", []*reflection.RunType{union("root", "one", "dat", "str")}, false},
		{"[number, string, number] | Date | string", []*reflection.RunType{union("root", "three", "dat", "str")}, false},
		{"[number, string?] | Date | string", []*reflection.RunType{union("root", "optPair", "dat", "str")}, true},
		{"[number, ...string[]] | Date | string", []*reflection.RunType{union("root", "restPair", "dat", "str")}, true},
		{"{k: Date} | {k: string} | {k: [number, string]}", []*reflection.RunType{union("root", "oDate", "oStr", "oPair")}, true},
		{"[d: Date, u: {u: Date | string | [number, string]}]", []*reflection.RunType{
			union("u", "dat", "str", "pair"), object("ou", "u", "u"), tuple("root", item(0, "dat", false), item(1, "ou", false)),
		}, true},
		{"[d: Date, u: Date | string]", []*reflection.RunType{
			union("u", "dat", "str"), tuple("root", item(0, "dat", false), item(1, "u", false)),
		}, false},
		{"string[] & {__b: Date | string | [number, string]}", []*reflection.RunType{
			union("u", "dat", "str", "pair"), object("brand", "__b", "u"),
			{ID: "root", Kind: reflection.KindArray, Child: makeRef("str"), TypeMeta: []*reflection.RunType{makeRef("brand")}},
		}, false},
		{"object | Date | string", []*reflection.RunType{union("root", "obj", "dat", "str")}, true},
		{"unknown[] beside Date | string", []*reflection.RunType{
			{ID: "unkArr", Kind: reflection.KindArray, Child: makeRef("unk")}, union("root", "unkArr", "dat", "str"),
		}, true},
		{"[...number[]] | Date | string", []*reflection.RunType{union("root", "restNum", "dat", "str")}, true},
		{"[number?, ...string[]] | Date | string", []*reflection.RunType{union("root", "optRest", "dat", "str")}, true},
		{"[number, ...string[], string] | Date | string", []*reflection.RunType{union("root", "midRest", "dat", "str")}, true},
		{"[...string[], number, string] | Date | string", []*reflection.RunType{union("root", "leadRest", "dat", "str")}, true},
		{"[...number[], string] | Date | string", []*reflection.RunType{union("root", "leadRestNum", "dat", "str")}, true},
		{"[...string[], string] | Date | string", []*reflection.RunType{union("root", "leadRestStr", "dat", "str")}, false},
		{"[...number[], string, string, string] | Date | string", []*reflection.RunType{union("root", "leadRestThree", "dat", "str")}, false},
		{"string[] | Date | string", []*reflection.RunType{union("root", "strArr", "dat", "str")}, false},
		{"[string, string] | Date | string", []*reflection.RunType{union("root", "strPair", "dat", "str")}, false},
		{"{m: () => [number, string] | Date | string}", []*reflection.RunType{
			union("u", "dat", "str", "pair"), {ID: "fn", Kind: reflection.KindFunction, Return: makeRef("u")}, object("root", "m", "fn"),
		}, false},
		{"type L = {next?: L; v: Date | string}", []*reflection.RunType{
			union("u", "dat", "str"), {ID: "root", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{
				{Kind: reflection.KindPropertySignature, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("root")},
				{Kind: reflection.KindPropertySignature, Name: "v", IsSafeName: true, Child: makeRef("u")},
			}},
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nodes := map[string]*reflection.RunType{}
			for _, node := range append(append([]*reflection.RunType{}, base...), tc.nodes...) {
				nodes[node.ID] = node
			}
			if got := NewEncoderOnlyCheck(nodes, false)(nodes["root"]); got != tc.want {
				t.Fatalf("NewEncoderOnlyCheck = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestEncoderOnlyCheck_SharedByRoots: a shared check answers as one per root would, and lays each union out once.
func TestEncoderOnlyCheck_SharedByRoots(t *testing.T) {
	nodes, unions := linkedModels(4)
	for _, node := range []*reflection.RunType{
		{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{
			{Kind: reflection.KindTupleMember, Child: makeRef("num")}, {Kind: reflection.KindTupleMember, Child: makeRef("str")},
		}},
		{ID: "tagged", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("pair"), makeRef("date"), makeRef("str")}},
		{ID: "left", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{lifetimeProperty("", "v", "tagged", false), lifetimeProperty("", "m", "U0", false)}},
		{ID: "right", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{lifetimeProperty("", "v", "tagged", true)}},
	} {
		nodes[node.ID] = node
	}
	want := map[string]bool{"left": true, "right": true, "tagged": true, unions[0]: false}
	for _, order := range orders([]string{"left", "right", "tagged", unions[0]}) {
		check := NewEncoderOnlyCheck(nodes, false)
		for _, root := range order {
			if got := check(nodes[root]); got != want[root] {
				t.Errorf("asked in order %v: %s = %v, want %v", order, root, got, want[root])
			}
		}
	}
	check := NewEncoderOnlyCheck(nodes, false)
	check(nodes["left"])
	// The kept answer must not see this change.
	nodes["tagged"].Children = []*reflection.RunType{makeRef("str")}
	if !check(nodes["right"]) {
		t.Error("the shared union was laid out again for the second root")
	}
}

// everyKindRows runs check on one node per kind and fails a kind with no row.
func everyKindRows(t *testing.T, what string, rows map[reflection.ReflectionKind]bool, check func(*reflection.RunType, *EmitContext) bool) {
	t.Helper()
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row: say whether %s", kind, what)
			continue
		}
		node := &reflection.RunType{ID: "n", Kind: kind, Child: makeRef("num")}
		ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"num": num, "n": node}}}
		if got := check(node, ctx); got != want {
			t.Errorf("kind %d: %s is %v, want %v", kind, what, got, want)
		}
	}
}

// TestCanReadAsPair_EveryKindHasARow: only an array, a tuple or a union of them, or a value of any JSON can be `[number, x]`.
func TestCanReadAsPair_EveryKindHasARow(t *testing.T) {
	rows := map[reflection.ReflectionKind]bool{
		reflection.KindNever: false, reflection.KindAny: true, reflection.KindUnknown: true,
		reflection.KindVoid: false, reflection.KindObject: true, reflection.KindString: false,
		reflection.KindNumber: false, reflection.KindBoolean: false, reflection.KindSymbol: false,
		reflection.KindBigInt: false, reflection.KindNull: false, reflection.KindUndefined: false,
		reflection.KindRegexp: false, reflection.KindLiteral: false, reflection.KindTemplateLiteral: false,
		reflection.KindProperty: false, reflection.KindMethod: false, reflection.KindFunction: false,
		reflection.KindParameter: false, reflection.KindPromise: false, reflection.KindClass: false,
		reflection.KindEnum: false, reflection.KindEnumMember: false,
		reflection.KindUnion:        false, // no members
		reflection.KindIntersection: false, reflection.KindArray: true,
		reflection.KindTuple:       false, // no items
		reflection.KindTupleMember: false, reflection.KindRest: false, reflection.KindObjectLiteral: false,
		reflection.KindIndexSignature: false, reflection.KindPropertySignature: false,
		reflection.KindMethodSignature: false, reflection.KindCallSignature: false,
		reflection.KindTypeParameter: false, reflection.KindInfer: false,
	}
	everyKindRows(t, "it can read as a pair", rows, canReadAsPair)
}

// TestMayBeNumber_EveryKindHasARow: only a number, a numeric literal or enum, a union holding one, or any JSON.
func TestMayBeNumber_EveryKindHasARow(t *testing.T) {
	rows := map[reflection.ReflectionKind]bool{
		reflection.KindNever: false, reflection.KindAny: true, reflection.KindUnknown: true,
		reflection.KindVoid: false, reflection.KindObject: false, reflection.KindString: false,
		reflection.KindNumber: true, reflection.KindBoolean: false, reflection.KindSymbol: false,
		reflection.KindBigInt: false, reflection.KindNull: false, reflection.KindUndefined: false,
		reflection.KindRegexp:          false,
		reflection.KindLiteral:         false, // a null literal
		reflection.KindTemplateLiteral: false,
		reflection.KindProperty:        false, reflection.KindMethod: false, reflection.KindFunction: false,
		reflection.KindParameter: false, reflection.KindPromise: false, reflection.KindClass: false,
		reflection.KindEnum:         true, // no values: string or number
		reflection.KindEnumMember:   false,
		reflection.KindUnion:        false, // no members
		reflection.KindIntersection: false, reflection.KindArray: false, reflection.KindTuple: false,
		reflection.KindTupleMember: false, reflection.KindRest: false, reflection.KindObjectLiteral: false,
		reflection.KindIndexSignature: false, reflection.KindPropertySignature: false,
		reflection.KindMethodSignature: false, reflection.KindCallSignature: false,
		reflection.KindTypeParameter: false, reflection.KindInfer: false,
	}
	everyKindRows(t, "it may be a number", rows, mayBeNumber)
}

// A brand is no value: only what the list holds is reached.
func TestHasReachableNode_SkipsABrand(t *testing.T) {
	list := &reflection.RunType{ID: "list", Kind: reflection.KindArray, Child: makeRef("str"), TypeMeta: []*reflection.RunType{makeRef("brand")}}
	walker := &Walker{RootType: list, RefTable: map[string]*reflection.RunType{
		"list": list, "str": {ID: "str", Kind: reflection.KindString}, "brand": {ID: "brand", Kind: reflection.KindObjectLiteral},
	}}
	for kind, want := range map[reflection.ReflectionKind]bool{reflection.KindString: true, reflection.KindObjectLiteral: false} {
		if got := walker.hasReachableNode(func(node *reflection.RunType) bool { return node.Kind == kind }); got != want {
			t.Errorf("kind %d: reached = %v, want %v", kind, got, want)
		}
	}
}
