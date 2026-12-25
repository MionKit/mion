package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The TS casts on every target: a member read (`v.cc[i0]`) does not narrow the `string | null` arm.
// validationErrors checks a union through the validator, so only a plain format array shows its own format read.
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
		}{{"val", ValidateEmitter{}, cards}, {"verr", ValidationErrorsEmitter{}, shorts}} {
			walker := newTypedWireTestWalker(tc.root, tc.tag, tc.emitter, refs)
			walker.Profile = typedProfile(scriptc)
			code := compileText(walker).all()
			ts, js := code.ts, code.js
			if !strings.Contains(ts, " as string)") {
				t.Errorf("%s scriptc=%v: the TS reads the format value without `as string`:\n%s", tc.tag, scriptc, ts)
			}
			if !strings.Contains(js, ".length") || strings.Contains(js, " as string") {
				t.Errorf("%s scriptc=%v: the JS lost its length check or kept the cast:\n%s", tc.tag, scriptc, js)
			}
		}
	}
}

// emailFormatCode compiles an email format on both lanes; the tree check parses each factory.
func emailFormatCode(params map[string]any) (validate, errors string) {
	email := formattedString("email", "email", params)
	compile := func(name string, emitter Emitter) string {
		return compileText(NewWalker(email, name, emitter)).all().js
	}
	return compile("val_email", ValidateEmitter{}), compile("verr_email", ValidationErrorsEmitter{})
}

func TestEmailFormat_DomainPartWithNoCheckAddsNoCheck(t *testing.T) {
	wantValidate, wantErrors := emailFormatCode(map[string]any{"localPart": map[string]any{}})
	for name, domain := range map[string]map[string]any{
		"empty":          {},
		"transform":      {"transform": map[string]any{"lowercase": true}},
		"allowed values": {"allowedValues": map[string]any{"val": []any{}}},
	} {
		t.Run(name, func(t *testing.T) {
			validate, errors := emailFormatCode(map[string]any{"domain": domain})
			if validate != wantValidate {
				t.Errorf("validate must check only the @:\n%s\nwant:\n%s", validate, wantValidate)
			}
			if errors != wantErrors {
				t.Errorf("errors must check only the @:\n%s\nwant:\n%s", errors, wantErrors)
			}
		})
	}
}

func TestEmailFormat_PartTransformIsTypedAndStillChecksTheOriginal(t *testing.T) {
	params := map[string]any{"domain": map[string]any{"transform": map[string]any{"lowercase": true}}}
	email := formattedString("email", "email", params)
	if js := compileText(NewWalker(email, "fmt_email", FormatTransformEmitter{})).all().js; !strings.Contains(js, "= function(e){") ||
		!strings.Contains(js, "return localPart + '@' + domain.toLowerCase()}") {
		t.Errorf("the domain part must be lowercased:\n%s", js)
	}
	types := map[string]*reflection.RunType{"email": email}
	if ts := compileText(newTypedWireTestWalker(email, "fmt", FormatTransformEmitter{}, types)).all().ts; !strings.Contains(ts, "= function(e: string){") {
		t.Errorf("typed output must type the split's parameter:\n%s", ts)
	}
	if validate, _ := emailFormatCode(params); strings.Contains(validate, "toLowerCase") {
		t.Errorf("validate reads the original:\n%s", validate)
	}
}
