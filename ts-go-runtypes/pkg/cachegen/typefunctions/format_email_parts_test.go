package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emailFormatCode compiles an email format on both lanes; the tree check parses each factory.
func emailFormatCode(params map[string]any) (validate, errors string) {
	email := &reflection.RunType{ID: "email", Kind: reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "email", Params: params}}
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
