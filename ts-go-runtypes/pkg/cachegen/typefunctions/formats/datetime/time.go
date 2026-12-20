package datetime

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strconv"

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
	return validateMinMax(annotation.Params, timeKind, format)
}

func (timeEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) string {
	if annotation == nil {
		return ""
	}
	format, ok := readFormat(annotation.Params)
	if !ok {
		return ""
	}
	fnID, ok := timeFormatPureFn(format)
	if !ok {
		return ""
	}
	alias := pureFnAlias(ctx, fnID)
	check := alias + "(" + vλl + ")"
	if bounds := boundValidateChecks(ctx, annotation.Params, vλl, timeKind, format); bounds != "" {
		check = check + " && " + bounds
	}
	return check
}

func (timeEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) string {
	if annotation == nil {
		return ""
	}
	format, ok := readFormat(annotation.Params)
	if !ok {
		return ""
	}
	fnID, ok := timeFormatPureFn(format)
	if !ok {
		return ""
	}
	alias := pureFnAlias(ctx, fnID)
	call := alias + "(" + vλl + ")"
	stmt := "if (!(" + call + ")) " +
		formats.FormatErrCall(pathExpr, errorsArr, "string", "time", "format", strconv.Quote(format))
	if bounds := boundTypeErrorChecks(ctx, annotation.Params, vλl, pathExpr, errorsArr, "time", timeKind, format); bounds != "" {
		stmt = stmt + ";" + bounds
	}
	return stmt
}
