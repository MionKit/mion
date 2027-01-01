package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// dateText is what dateFromText prints for the value at path.
func dateText(path string) string {
	return "new Date(" + path + ".endsWith('Z')||!reNoOffset.test(" + path + ")?" + path + ":" + path + "+'Z')"
}

func TestDateFromText_EveryRoadReadsAMissingOffsetAsUTC(t *testing.T) {
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	dates := objectOf("o1", prop("", "a", false, date), prop("", "b", true, date))
	parse, restore := []string{"parseClone", "parseMutate", "parseCompact"}, []string{"restoreFromJsonClone", "restoreFromJsonMutate", "compactFromJson"}
	typedParse := []string{"parseClone", "parseCompact"}
	const open, hoisted = "new Date(", "reNoOffset=/"
	runAskFirstRows(t, []askFirstRow{
		{name: "parse", rt: date, families: parse, want: []string{dateText("v"), hoisted}},
		{name: "parse, typed input", rt: date, typedInput: true, families: typedParse, want: []string{dateText("v"), hoisted}},
		{name: "restore", rt: date, families: restore, want: []string{"typeof v==='string'", dateText("v"), hoisted}},
		{name: "no date", rt: objectOf("o2", prop("", "a", false, str)), families: append(parse, restore...), wantNo: []string{"reNoOffset", "endsWith"}},
	})
	for _, family := range append(parse, restore...) {
		walker := NewWalker(dates, family, FamilyByKey(family).Emitter)
		walker.FamilyTag, walker.InnerPrefix = FamilyByKey(family).Settings.Tag, "own_"
		js := compileText(walker).all().js
		if strings.Count(js, open) != 2 || strings.Count(js, hoisted) != 1 || strings.Count(js, ".endsWith('Z')||!reNoOffset.test(") != 2 {
			t.Errorf("%s: want two dates and one regex in:\n%s", family, js)
		}
	}
}
