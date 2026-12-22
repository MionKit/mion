package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func tupleModelOf(restIndex int, count int) (wireTupleModel, []*reflection.RunType) {
	model := wireTupleModel{RestIndex: restIndex}
	members := make([]*reflection.RunType, count)
	for position := range count {
		member := &reflection.RunType{Kind: reflection.KindTupleMember, Position: &position}
		if position == restIndex {
			member.Flags = []string{"rest"}
		}
		members[position] = member
		model.Slots = append(model.Slots, wireTupleSlot{Member: member})
	}
	return model, members
}

// TestTupleModel_MiddleRestReadsTheTailFromTheEnd models `[boolean, ...string[], Date, number]`.
func TestTupleModel_MiddleRestReadsTheTailFromTheEnd(t *testing.T) {
	v := codenode.Argument("v")
	model, members := tupleModelOf(1, 4)
	cases := []struct{ got, want string }{
		{model.Index(members[0], v).Src(), "0"},
		{model.Index(members[1], v).Src(), "1"},
		{model.Read(members[1], v).Text(), "v[1]"},
		{model.Read(members[2], v).Text(), "v[(v.length - 2)]"},
		{model.Index(members[2], v).Src(), "(v.length - 2)"},
		{model.Index(members[3], v).Src(), "(v.length - 1)"},
		{model.RestEnd(v).Src(), "v.length - 2"},
		{model.RestSlice(codenode.Argument("v"), members[1]).Src(), "v.slice(1, -2)"},
		{model.LengthFails(v).Src(), "v.length < 3"},
	}
	for index, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf("case %d: got %q, want %q", index, testCase.got, testCase.want)
		}
	}
}

// TestTupleModel_TrailingRestKeepsDeclaredPositions: a last rest or no rest keeps every index and bound.
func TestTupleModel_TrailingRestKeepsDeclaredPositions(t *testing.T) {
	v := codenode.Argument("v")
	trailing, trailingMembers := tupleModelOf(1, 2)
	plain, plainMembers := tupleModelOf(-1, 2)
	cases := []struct{ got, want string }{
		{trailing.Index(trailingMembers[0], v).Src(), "0"},
		{trailing.RestEnd(v).Src(), "v.length"},
		{trailing.RestSlice(codenode.Argument("v"), trailingMembers[1]).Src(), "v.slice(1)"},
		{trailing.LengthFails(v).Src(), ""},
		{plain.Index(plainMembers[1], v).Src(), "1"},
		{plain.LengthFails(v).Src(), "v.length > 2"},
		{plain.FixedLengthFails(v).Src(), "v.length !== 2"},
		{trailing.FixedLengthFails(v).Src(), "v.length !== 2 || !Array.isArray(v[1])"},
	}
	for index, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf("case %d: got %q, want %q", index, testCase.got, testCase.want)
		}
	}
}
