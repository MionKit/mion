package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestEncoderOnly: only a tagged union with a member a plain array could be gates a root, wherever it sits.
func TestEncoderOnly(t *testing.T) {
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
			if got := EncoderOnly(nodes["root"], nodes, false); got != tc.want {
				t.Fatalf("EncoderOnly = %v, want %v", got, tc.want)
			}
		})
	}
}
