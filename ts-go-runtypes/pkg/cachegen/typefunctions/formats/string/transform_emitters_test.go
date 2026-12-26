package string

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A named format rewrites nothing until its type declares `transform`.
func TestNamedFormats_TransformIsOptIn(t *testing.T) {
	emitters := map[string]formats.FormatTransformer{
		"email":        emailEmitter{},
		"domain":       domainEmitter{},
		"url":          urlEmitter{},
		"ip":           ipEmitter{},
		"stringFormat": stringFormatEmitter{},
	}
	for name, emitter := range emitters {
		t.Run(name, func(t *testing.T) {
			plain := &reflection.FormatAnnotation{Name: name, Params: map[string]any{"maxLength": float64(64)}}
			if got := emitter.EmitFormatTransform(plain, checkedValue, formatstest.NewContext()); got != nil {
				t.Errorf("%s with no transform block must be identity; got %q", name, got.Src())
			}
			flat := &reflection.FormatAnnotation{Name: name, Params: map[string]any{"lowercase": true}}
			if got := emitter.EmitFormatTransform(flat, checkedValue, formatstest.NewContext()); got != nil {
				t.Errorf("%s must ignore the old flat `lowercase` flag; got %q", name, got.Src())
			}
			lowered := &reflection.FormatAnnotation{Name: name, Params: map[string]any{
				"transform": map[string]any{"lowercase": true, "trim": true}}}
			if got := emitter.EmitFormatTransform(lowered, checkedValue, formatstest.NewContext()).Src(); got != "v.trim().toLowerCase()" {
				t.Errorf("%s opt-in = %q", name, got)
			}
			if got := emitter.EmitFormatTransform(nil, checkedValue, formatstest.NewContext()); got != nil {
				t.Errorf("%s nil annotation must be identity; got %q", name, got.Src())
			}
		})
	}
}

func TestEmail_PartTransformsRewriteTheirPart(t *testing.T) {
	lower, trim := map[string]any{"transform": map[string]any{"lowercase": true}}, map[string]any{"transform": map[string]any{"trim": true}}
	const split = "const toEmail0=function(e){const atPos=e.lastIndexOf('@');if(atPos===-1)return e;" +
		"const localPart=e.substring(0,atPos);const domain=e.substring(atPos+1);return "
	for _, tc := range []struct {
		name    string
		params  map[string]any
		call    string
		hoisted string
	}{
		{"domain only", map[string]any{"domain": lower}, "toEmail0(v)", split + "localPart+'@'+domain.toLowerCase()}"},
		{"local part only", map[string]any{"localPart": lower}, "toEmail0(v)", split + "localPart.toLowerCase()+'@'+domain}"},
		{"root first", map[string]any{"transform": trim["transform"], "localPart": trim, "domain": lower},
			"toEmail0(v.trim())", split + "localPart.trim()+'@'+domain.toLowerCase()}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			annotation := &reflection.FormatAnnotation{Name: "email", Params: tc.params}
			ctx := formatstest.NewContext()
			if got := (emailEmitter{}).EmitFormatTransform(annotation, checkedValue, ctx).Src(); got != tc.call || ctx.Prologue() != tc.hoisted {
				t.Errorf("got  %s with %s\nwant %s with %s", got, ctx.Prologue(), tc.call, tc.hoisted)
			}
		})
	}
	noPart := &reflection.FormatAnnotation{Name: "email", Params: map[string]any{"localPart": map[string]any{"maxLength": float64(8)}, "domain": map[string]any{}}}
	if got := (emailEmitter{}).EmitFormatTransform(noPart, checkedValue, formatstest.NewContext()); got != nil {
		t.Errorf("parts with no transform must be identity; got %q", got.Src())
	}
}

func TestEmail_ValidatesThePartTransforms(t *testing.T) {
	for _, part := range []string{"localPart", "domain"} {
		bad := &reflection.FormatAnnotation{Name: "email", Params: map[string]any{
			part: map[string]any{"transform": map[string]any{"lowercas": true}}}}
		messages := (emailEmitter{}).ValidateParams(bad)
		if len(messages) != 1 || !strings.Contains(messages[0], "FormatEmail "+part+": unknown `transform` key `lowercas`") {
			t.Errorf("%s: want one unknown-key message; got %v", part, messages)
		}
	}
}

// TestNamedFormats_ValidateTransformBlock — every string-family ValidateParams
// runs the shared shape check, so a typo inside `transform` is a format-invalid-params for
// each of them, not just for String.
func TestNamedFormats_ValidateTransformBlock(t *testing.T) {
	validators := map[string]formats.ParamValidator{
		"email":        emailEmitter{},
		"domain":       domainEmitter{},
		"url":          urlEmitter{},
		"ip":           ipEmitter{},
		"stringFormat": stringFormatEmitter{},
		"creditCard":   creditCardEmitter{},
	}
	for name, validator := range validators {
		t.Run(name, func(t *testing.T) {
			bad := &reflection.FormatAnnotation{Name: name, Params: map[string]any{
				"transform": map[string]any{"lowercas": true}}}
			messages := validator.ValidateParams(bad)
			if len(messages) != 1 || !strings.Contains(messages[0], "unknown `transform` key `lowercas`") {
				t.Errorf("%s: want one unknown-key message; got %v", name, messages)
			}
			good := &reflection.FormatAnnotation{Name: name, Params: map[string]any{
				"transform": map[string]any{"lowercase": true}}}
			if messages := validator.ValidateParams(good); len(messages) != 0 {
				t.Errorf("%s: a valid block must pass; got %v", name, messages)
			}
		})
	}
}

// TestIP_TransformNeverReachesPureFn — the `transform` block belongs to the
// formatTransform family; the validator's pure-fn params literal must not ship it.
func TestIP_TransformNeverReachesPureFn(t *testing.T) {
	literal := jsParamsLiteral(map[string]any{"version": "any", "transform": map[string]any{"lowercase": true}})
	if strings.Contains(literal, "transform") {
		t.Errorf("params literal must drop the transform block; got %s", literal)
	}
	if literal != `{"version":"any"}` {
		t.Errorf("params literal = %s", literal)
	}
}
