package string

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// An errors check with no length bound must not ship a codePointLength lookup nothing reads.
func TestStringErrors_NoLengthBoundReachesNoCodePointLength(t *testing.T) {
	annotation := func(params map[string]any) *reflection.FormatAnnotation {
		return &reflection.FormatAnnotation{Name: "stringFormat", Params: params}
	}
	ctx := formatstest.NewContext()
	stringFormatEmitter{}.EmitValidationErrorsCheck(annotation(map[string]any{"isRegex": true}), checkedValue, errorPath, formatstest.ErrorsList, ctx)
	if slices.Contains(ctx.PureFns, purefnids.CodePointLength) {
		t.Errorf("no length bound, yet the check reached for codePointLength: %v", ctx.PureFns)
	}
	bounded := formatstest.NewContext()
	stringFormatEmitter{}.EmitValidationErrorsCheck(annotation(map[string]any{"maxLength": float64(3)}), checkedValue, errorPath, formatstest.ErrorsList, bounded)
	if !slices.Contains(bounded.PureFns, purefnids.CodePointLength) {
		t.Errorf("a length bound must reach for codePointLength: %v", bounded.PureFns)
	}
}
