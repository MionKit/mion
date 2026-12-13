package typefunctions

import (
	"testing"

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

// TestTupleModel_MiddleRestReadsTheTailFromTheEnd: `[boolean, ...string[], Date, number]` keeps its last two items at
// the end of the value, so they are read back from its length and the rest stops before them.
func TestTupleModel_MiddleRestReadsTheTailFromTheEnd(t *testing.T) {
	model, members := tupleModelOf(1, 4)
	cases := []struct{ got, want string }{
		{model.Index(members[0], "v"), "0"},
		{model.Index(members[1], "v"), "1"},
		{model.Index(members[2], "v"), "(v.length - 2)"},
		{model.Index(members[3], "v"), "(v.length - 1)"},
		{model.RestEnd("v"), "v.length - 2"},
		{model.RestSlice("v", members[1]), "v.slice(1, -2)"},
		{model.LengthFails("v"), "v.length < 3"},
	}
	for index, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf("case %d: got %q, want %q", index, testCase.got, testCase.want)
		}
	}
}

// TestTupleModel_TrailingRestKeepsDeclaredPositions: a last rest or no rest keeps every index and bound as before.
func TestTupleModel_TrailingRestKeepsDeclaredPositions(t *testing.T) {
	trailing, trailingMembers := tupleModelOf(1, 2)
	plain, plainMembers := tupleModelOf(-1, 2)
	cases := []struct{ got, want string }{
		{trailing.Index(trailingMembers[0], "v"), "0"},
		{trailing.RestEnd("v"), "v.length"},
		{trailing.RestSlice("v", trailingMembers[1]), "v.slice(1)"},
		{trailing.LengthFails("v"), ""},
		{plain.Index(plainMembers[1], "v"), "1"},
		{plain.LengthFails("v"), "v.length > 2"},
	}
	for index, testCase := range cases {
		if testCase.got != testCase.want {
			t.Errorf("case %d: got %q, want %q", index, testCase.got, testCase.want)
		}
	}
}
