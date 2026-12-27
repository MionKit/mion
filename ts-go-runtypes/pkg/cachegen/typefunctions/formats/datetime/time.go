package datetime

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// timeEmitter implements the format named "time", FormatStringTime<P>: the `format` param selects one of eight
// time-parsing pure fns, and min/max bounds compare ms-of-day.
type timeEmitter struct{}

func init() {
	formats.Register(timeEmitter{})
}

func (timeEmitter) Name() string                    { return "time" }
func (timeEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (timeEmitter) ErrorKeys() []string { return boundErrorKeys(boundOps, "format") }

// timeFormatPureFn maps a `format` param value to the id of the pure fn that validates it.
func timeFormatPureFn(format string) (string, bool) {
	switch format {
	case "ISO", "HH:mm:ss[.mmm]TZ":
		return purefnids.IsTimeStringISOTZ, true
	case "HH:mm:ss[.mmm]":
		return purefnids.IsTimeStringISO, true
	case "HH:mm:ss":
		return purefnids.IsTimeStringHHmmss, true
	case "HH:mm":
		return purefnids.IsTimeStringHHmm, true
	case "mm:ss":
		return purefnids.IsTimeStringMmss, true
	case "HH":
		return purefnids.IsHours, true
	case "mm":
		return purefnids.IsMinutes, true
	case "ss":
		return purefnids.IsSeconds, true
	}
	return "", false
}

// ValidateParams checks the `format` layout is supported and validates the min/max bounds, a relative one using
// only time components.
func (timeEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	format, ok := readFormat(annotation.Params)
	if !ok {
		return []string{"FormatStringTime: `format` must be a string"}
	}
	if _, known := timeFormatPureFn(format); !known {
		return []string{"FormatStringTime: unknown `format` " + strconv.Quote(format)}
	}
	return validateMinMax(annotation.Params, "FormatStringTime", timeKind, boundLayout{time: format}, textValues(timeKind, boundLayout{time: format}))
}

func (timeEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	format, ok := readFormat(annotation.Params)
	if !ok {
		return nil
	}
	fnID, ok := timeFormatPureFn(format)
	if !ok {
		return nil
	}
	return layoutValidate(ctx, annotation.Params, fnID, v, timeKind, boundLayout{time: format})
}

func (timeEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	format, ok := readFormat(annotation.Params)
	if !ok {
		return nil
	}
	fnID, ok := timeFormatPureFn(format)
	if !ok {
		return nil
	}
	return layoutErrors(ctx, annotation.Params, fnID, v, path, errorsArr, "time", timeKind, boundLayout{time: format})
}
