package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The registry branch glues the structural clone as a listed child; a text-mode walker gets the same text as Code.
func TestWrapSafeWithClassSerializer_NodeAndTextWalkers(t *testing.T) {
	class := &reflection.RunType{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc"}
	lookup := "if (cs_acc_ep !== utl.csEpoch()) { cs_acc = utl.getClassSerializer('acc', 'Acc'); cs_acc_ep = utl.csEpoch(); };" +
		"if (cs_acc && cs_acc.serialize) return cs_acc.serialize(v); "
	block := "const _r={a:v.a};if (v.b !== undefined) _r.b=v.b;return _r;"
	cases := []struct {
		name          string
		scriptc       bool
		registration  *ClassRegistration
		structural    RTCode
		want          string
		gluesChild    bool
		passesThrough bool
	}{
		{name: "registry block", structural: blockCode(block), want: lookup + block, gluesChild: true},
		{name: "registry expression", structural: childCode("{a:v.a}"), want: lookup + "return {a:v.a}", gluesChild: true},
		{name: "registry empty", structural: RTCode{Type: CodeS}, want: lookup + "return v"},
		{name: "scriptc serialize", scriptc: true, registration: &ClassRegistration{HasSerialize: true}, structural: childCode("{a:v.a}"),
			want: "return " + ClassHandlerRef("acc") + ".ser(v)"},
		{name: "scriptc no serialize", scriptc: true, registration: &ClassRegistration{}, structural: childCode("{a:v.a}"),
			want: "{a:v.a}", passesThrough: true},
		{name: "not supported", structural: RTCode{Type: CodeNS}, passesThrough: true},
	}
	walkerModes := map[string]Emitter{"node": FamilyByKey("removeUnknownKeys").Emitter, "text": CompactForJsonEmitter{}}
	for _, tc := range cases {
		for mode, emitter := range walkerModes {
			walker := NewWalker(class, "fn_acc", emitter)
			if tc.scriptc {
				walker.Profile = scriptcProfile()
			}
			if tc.registration != nil {
				walker.ClassRegistrations = map[string]ClassRegistration{"acc": *tc.registration}
			}
			got := wrapSafeWithClassSerializer(class, walker.getEmitContext("v"), "v", tc.structural)
			if got.Src() != tc.want || (tc.passesThrough && got.Type != tc.structural.Type) {
				t.Fatalf("%s (%s walker): %s %q, want %q", tc.name, mode, got.Type, got.Src(), tc.want)
			}
			if got.IsEmpty() {
				continue
			}
			if mode == "text" {
				if got.Node != nil || got.Code != tc.want {
					t.Fatalf("%s (text walker): node %v, code %q", tc.name, got.Node, got.Code)
				}
				continue
			}
			if got.Node == nil {
				t.Fatalf("%s (node walker): no node", tc.name)
			}
			if tc.gluesChild {
				expectListsEvery(t, got.Node, tc.structural)
			}
		}
	}
}

func blockCode(block string) RTCode {
	code := childCode(block)
	code.Type = CodeRB
	return code
}
