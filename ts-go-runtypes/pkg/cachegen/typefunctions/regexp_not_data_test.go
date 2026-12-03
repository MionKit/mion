package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A RegExp is not data: a pattern is code the receiver would run. Every family, validate included, treats it like a
// function: dropped at a property with the `-non-data-property-dropped` Info, an alwaysThrow factory at a root.

func mkRegexp() *reflection.RunType {
	return &reflection.RunType{ID: "re", Kind: reflection.KindRegexp}
}

var serdeFamilies = []string{"prepareForJsonMutate", "prepareForJsonClone", "restoreFromJsonMutate"}

var regexpRootCodes = map[string]string{
	"prepareForJsonMutate":  diagnostics.CodePJNonSerializableRoot,
	"prepareForJsonClone":   diagnostics.CodePJSNonSerializableRoot,
	"restoreFromJsonMutate": diagnostics.CodeRJNonSerializableRoot,
}

func TestRegexp_PropertyDropsLikeAFunction(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		dump := objWithProp(mkRegexp(), false)
		out, sink := renderWithDiag(t, dump, fam, "obj")
		if objFactoryIsAlwaysThrow(out) {
			t.Errorf("[%s] a RegExp-valued property must drop (object serializes), not alwaysThrow; got:\n%s", fam, out)
		}
		if strings.Contains(out, "RegExp(") || strings.Contains(out, ".source") || strings.Contains(out, ".toString()") {
			t.Errorf("[%s] no RegExp wire code may remain in the factory; got:\n%s", fam, out)
		}
		got, ok := findCode(sink, nonSerPropDropCodes[fam])
		if !ok {
			t.Errorf("[%s] expected drop warning %s; sink=%+v", fam, nonSerPropDropCodes[fam], sink)
			continue
		}
		if got.Severity != diagnostics.SeverityInfo {
			t.Errorf("[%s] %s severity = %v, want Info", fam, nonSerPropDropCodes[fam], got.Severity)
		}
	}
}

// TestRegexp_MutateDeletesProperty: JSON.stringify writes a RegExp or a Promise as `{}`, so the mutate encoder deletes
// the stripped key; a function it drops itself and a string is data, so neither is deleted.
func TestRegexp_MutateDeletesProperty(t *testing.T) {
	values := map[*reflection.RunType]bool{mkRegexp(): true, mkPromise(): true, {ID: "fun", Kind: reflection.KindFunction}: false, {ID: "str", Kind: reflection.KindString}: false}
	for value, deletes := range values {
		out, _ := renderWithDiag(t, objWithProp(value, false), "prepareForJsonMutate", "obj")
		if strings.Contains(out, "delete v['a']") != deletes {
			t.Errorf("%s: delete v['a'] = %v, want %v; got:\n%s", value.ID, !deletes, deletes, out)
		}
	}
}

func TestRegexp_RootFailsEverySerializationFamily(t *testing.T) {
	for _, fam := range serdeFamilies {
		dump := protocol.Dump{RunTypes: []*reflection.RunType{mkRegexp()}}
		out, sink := renderWithDiag(t, dump, fam, "re")
		if !strings.Contains(out, "_re','regexp',,,,,,'") {
			t.Errorf("[%s] a root RegExp must render an alwaysThrow factory; got:\n%s", fam, out)
		}
		got, ok := findCode(sink, regexpRootCodes[fam])
		if !ok {
			t.Errorf("[%s] expected root error %s; sink=%+v", fam, regexpRootCodes[fam], sink)
			continue
		}
		if got.Severity != diagnostics.SeverityError {
			t.Errorf("[%s] %s severity = %v, want Error", fam, regexpRootCodes[fam], got.Severity)
		}
		if len(got.Args) == 0 || got.Args[0] != "RegExp" {
			t.Errorf("[%s] the diagnostic must name the kind `RegExp`; args=%v", fam, got.Args)
		}
	}
}

// `Date | RegExp` serializes as `Date`: the RegExp member is dropped from the
// union with the `-union-member-dropped` Warning, like `Date | symbol`.
func TestRegexp_UnionMemberDrops(t *testing.T) {
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("re")}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{date, mkRegexp(), union}}
	for fam, code := range map[string]string{
		"prepareForJsonMutate": diagnostics.CodePJUnionMemberDropped,
	} {
		out, sink := renderWithDiag(t, dump, fam, "uni")
		if strings.Contains(out, "_uni','union',,,,,,'") {
			t.Errorf("[%s] `Date | RegExp` must serialize as Date, not alwaysThrow; got:\n%s", fam, out)
		}
		if _, ok := findCode(sink, code); !ok {
			t.Errorf("[%s] expected union-member drop warning %s; sink=%+v", fam, code, sink)
		}
	}
}
