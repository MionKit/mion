package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A typed format read is `(v as string)` in TS on every target: a member read (`v.cc[i0]`) does not narrow
// the `string | null` arm, so the format check would not type-check without it. The JS has no cast.
// validationErrors checks a union through the validator, so it reads the format itself on a plain format array.
func TestFormatValExpr_TypedReadCastsOnEveryTarget(t *testing.T) {
	short := &reflection.RunType{ID: "short", Kind: reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5.0}}}
	null := &reflection.RunType{ID: "null", Kind: reflection.KindNull}
	item := &reflection.RunType{ID: "item", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("short"), makeRef("null")}}
	list := &reflection.RunType{ID: "list", Kind: reflection.KindArray, Child: makeRef("item")}
	cards := &reflection.RunType{ID: "cards", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "cc", IsSafeName: true, Child: makeRef("list")},
	}}
	shorts := &reflection.RunType{ID: "shorts", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "cc", IsSafeName: true, Child: makeRef("plain")},
	}}
	plain := &reflection.RunType{ID: "plain", Kind: reflection.KindArray, Child: makeRef("short")}
	refs := map[string]*reflection.RunType{"short": short, "null": null, "item": item, "list": list, "cards": cards,
		"plain": plain, "shorts": shorts}
	for _, scriptc := range []bool{true, false} {
		for _, tc := range []struct {
			tag     string
			emitter Emitter
			root    *reflection.RunType
		}{{"vλl", ValidateEmitter{}, cards}, {"verr", ValidationErrorsEmitter{}, shorts}} {
			walker := newTypedWireTestWalker(tc.root, tc.tag, tc.emitter, refs)
			walker.Profile = typedProfile(scriptc)
			code, _, _ := walker.Compile()
			code = walker.ContextLines() + code
			ts, js := TsText(code), JsText(code)
			if !strings.Contains(ts, " as string)") {
				t.Errorf("%s scriptc=%v: the TS reads the format value without `as string`:\n%s", tc.tag, scriptc, ts)
			}
			if !strings.Contains(js, ".length") || strings.Contains(js, " as string") {
				t.Errorf("%s scriptc=%v: the JS lost its length check or kept the cast:\n%s", tc.tag, scriptc, js)
			}
		}
	}
}
