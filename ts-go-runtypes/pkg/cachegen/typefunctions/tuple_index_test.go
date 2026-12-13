package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func tupleMember(position int, flags ...string) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindTupleMember, Position: &position, Flags: flags}
}

// TestTupleIndex_MiddleRestReadsTheTailFromTheEnd: `[boolean, ...string[], Date, number]` keeps its last two items at
// the end of the value, so they are read back from its length and the rest stops before them.
func TestTupleIndex_MiddleRestReadsTheTailFromTheEnd(t *testing.T) {
	members := []*reflection.RunType{tupleMember(0), tupleMember(1, "rest"), tupleMember(2), tupleMember(3)}
	cases := []struct{ got, want string }{
		{tupleIndex(members, members[0], "v"), "0"},
		{tupleIndex(members, members[1], "v"), "1"},
		{tupleIndex(members, members[2], "v"), "(v.length - 2)"},
		{tupleIndex(members, members[3], "v"), "(v.length - 1)"},
		{tupleRestEnd(members, "v"), "v.length - 2"},
		{restSlice("v", members[1], tupleTail(members)), "v.slice(1, -2)"},
		{tupleLengthFails(members, "v"), "v.length < 3"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
}

// TestTupleIndex_TrailingRestKeepsDeclaredPositions: a last rest or no rest keeps every index and bound as before.
func TestTupleIndex_TrailingRestKeepsDeclaredPositions(t *testing.T) {
	trailing := []*reflection.RunType{tupleMember(0), tupleMember(1, "rest")}
	plain := []*reflection.RunType{tupleMember(0), tupleMember(1)}
	cases := []struct{ got, want string }{
		{tupleIndex(trailing, trailing[0], "v"), "0"},
		{tupleRestEnd(trailing, "v"), "v.length"},
		{restSlice("v", trailing[1], tupleTail(trailing)), "v.slice(1)"},
		{tupleLengthFails(trailing, "v"), ""},
		{tupleIndex(plain, plain[1], "v"), "1"},
		{tupleLengthFails(plain, "v"), "v.length > 2"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
}
