package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A required tuple member returns its child's code as is.
func TestFormatTransform_RequiredTupleMember(t *testing.T) {
	position0 := 0
	dump := protocol.Dump{RunTypes: []*reflection.RunType{
		{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"transform": map[string]any{"lowercase": true}}}},
		{ID: "tmReq", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("lower")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tmReq")}},
	}}
	got := joinEntries(t, FamilyByKey("formatTransform").Collect(dump, RenderOpts{EmitMode: constants.EmitBoth},
		[]ExtraRoot{{ID: "tup"}}))
	want := `init('mzca_tup','tuple','function mzca_tup(v){if(Array.isArray(v)){if(typeof v[0]===\'string\'){v[0]=v[0].toLowerCase()}}return v}return mzca_tup',,,,function g_mzca_tup(utl){function mzca_tup(v){if(Array.isArray(v)){if(typeof v[0]==='string'){v[0]=v[0].toLowerCase()}}return v}return mzca_tup});
`
	if got != want {
		t.Errorf("format transform output changed, got:\n%s", got)
	}
}
