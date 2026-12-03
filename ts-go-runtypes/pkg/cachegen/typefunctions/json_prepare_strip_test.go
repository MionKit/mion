package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestPrepareForJsonModule_DeletesStrippedValuesStringifyWrites: the mutate encoder deletes a stripped key whose value
// `JSON.stringify` would still write (a RegExp or a Promise as `{}`), and leaves the ones it drops itself.
func TestPrepareForJsonModule_DeletesStrippedValuesStringifyWrites(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	re := &reflection.RunType{ID: "rex", Kind: reflection.KindRegexp}
	promise := &reflection.RunType{ID: "prm", Kind: reflection.KindPromise}
	fn := &reflection.RunType{ID: "fun", Kind: reflection.KindFunction}
	prop := func(id, name, child string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindProperty, Name: name, IsSafeName: true, Child: makeRef(child)}
	}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		makeRef("pa"), makeRef("pr"), makeRef("pp"), makeRef("pf"),
	}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{
		str, re, promise, fn, prop("pa", "a", "str"), prop("pr", "r", "rex"), prop("pp", "p", "prm"), prop("pf", "f", "fun"), obj,
	}}
	out := renderModule(t, dump, "prepareForJsonMutate")
	for _, want := range []string{"delete v.r", "delete v.p"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q; got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "delete v.f") || strings.Contains(out, "delete v.a") {
		t.Errorf("JSON.stringify drops a function itself and a string is data: no delete expected; got:\n%s", out)
	}
}
