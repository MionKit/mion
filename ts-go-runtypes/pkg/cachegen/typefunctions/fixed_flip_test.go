package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Marking a registry entry fixed turns its workaround off: the emitted code takes the typed or plain-JS path again.
func TestProfile_FixedWorkaroundLeavesTheEmit(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	tpl := &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral}
	nonData := &reflection.RunType{ID: "nd", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindPropertySignature, Name: "f", IsSafeName: true, Child: makeRef("fn")},
	}}
	mixed := &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")},
	}}
	templated := &reflection.RunType{ID: "tk", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("tpl"), Child: makeRef("num")},
	}}
	pos0, pos1 := 0, 1
	optTuple := &reflection.RunType{ID: "ot", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("num")},
	}}
	refs := map[string]*reflection.RunType{"str": str, "num": num, "fn": fn, "tpl": tpl, "nd": nonData, "mix": mixed, "tk": templated, "ot": optTuple}
	for _, tc := range []struct {
		id         string
		rt         *reflection.RunType
		tag        string
		emitter    Emitter
		typedInput bool
		// workaround is text only the workaround emits.
		workaround func(ts, js string) bool
	}{
		{"optional-rest-tuple-value", optTuple, "rjs", RestoreFromJsonCloneEmitter{}, true, func(ts, _ string) bool { return strings.Contains(ts, ": any") }},
		{"data-only-values", nonData, "ruk", RemoveUnknownKeysEmitter{}, false, func(_, js string) bool { return !strings.Contains(js, "f:v.f") }},
		{"mixed-index-signature-write", mixed, "pjs", PrepareForJsonCloneEmitter{}, false, func(ts, _ string) bool { return !strings.Contains(ts, "const _r: ") }},
		{"template-keyed-record", templated, "pjs", PrepareForJsonCloneEmitter{}, false, func(ts, _ string) bool { return !strings.Contains(ts, "const _r: ") }},
	} {
		for _, fixed := range []bool{false, true} {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			walker.FixedTuples = true
			if !tc.typedInput {
				walker.VariantOptions = nil
			}
			walker.Profile = scriptcProfile()
			if fixed {
				walker.Profile = walker.Profile.WithFixed(tc.id)
			}
			code, _, _ := walker.Compile()
			code = walker.ContextLines() + code
			if got := tc.workaround(TsText(code), JsText(code)); got == fixed {
				t.Errorf("%s fixed=%v: workaround emitted = %v:\n%s", tc.id, fixed, got, TsText(code))
			}
		}
	}
}
