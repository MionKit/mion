package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Only a cjr walker rooted at a member reaches these exits (cjr compiles its child);
// the leak hook refuses an unprinted node.
func TestCompactFromJson_MemberRootsReachRestoreExitsPrinted(t *testing.T) {
	position0, position1 := 0, 1
	refTable := buildRefTable([]*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "pOpt", Kind: reflection.KindPropertySignature, Name: "at", IsSafeName: true, Optional: true, Child: makeRef("dat")},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("dat")},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		{ID: "tmOpt", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("dat")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt")}},
	})
	cases := []struct {
		rootID string
		want   string
	}{
		{"pOpt", "if (v.at !== undefined) {"},
		{"idx", "for (const "},
		{"tmOpt", " else if (v[1] !== undefined) {"},
	}
	for _, c := range cases {
		walker := NewWalker(refTable[c.rootID], "cjr_"+c.rootID, CompactFromJsonEmitter{})
		walker.InnerPrefix = "cjr_"
		walker.RefTable = refTable
		walker.FixedTuples = true
		compiled := compileText(walker)
		if compiled.unsupported {
			t.Fatalf("%s: unsupported", c.rootID)
		}
		if !strings.Contains(compiled.inner.js, c.want) {
			t.Errorf("%s: want %q in\n%s", c.rootID, c.want, compiled.inner)
		}
	}
}
