package datetime

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// dateTimeEmitter implements the format named "dateTime", FormatStringDateTime<P>: it composes the date + time
// validators around `splitChar` (default 'T') and adds top-level bounds, which may use both component groups.
type dateTimeEmitter struct{}

func init() {
	formats.Register(dateTimeEmitter{})
}

func (dateTimeEmitter) Name() string                    { return "dateTime" }
func (dateTimeEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (dateTimeEmitter) ErrorKeys() []string {
	return boundErrorKeys(boundOps, "date", "splitChar", "time")
}

// foldedSeparator folds the two spellings of a letter separator: RFC 3339 allows `1963-06-19t08:30:06z` too.
func foldedSeparator(splitChar string) (upper, lower string, folded bool) {
	upper = strings.ToUpper(splitChar)
	lower = strings.ToLower(splitChar)
	return upper, lower, upper != lower
}

// splitSearch emits the separator search every lane must use, or a lowercase separator passes one lane and fails another.
func splitSearch(vλl, splitChar string) string {
	upper, lower, folded := foldedSeparator(splitChar)
	if !folded {
		return vλl + ".indexOf(" + strconv.Quote(splitChar) + ")"
	}
	return vλl + ".search(/[" + upper + lower + "]/)"
}

// splitIndex is splitSearch's build-time twin, so a static bound literal splits where the emitted code does.
func splitIndex(value, splitChar string) (index, width int) {
	upper, lower, folded := foldedSeparator(splitChar)
	if !folded {
		at := strings.Index(value, splitChar)
		if at < 0 {
			return -1, 0
		}
		return at, len(splitChar)
	}
	upperAt := strings.Index(value, upper)
	lowerAt := strings.Index(value, lower)
	switch {
	case upperAt < 0 && lowerAt < 0:
		return -1, 0
	case lowerAt < 0 || (upperAt >= 0 && upperAt < lowerAt):
		return upperAt, len(upper)
	default:
		return lowerAt, len(lower)
	}
}

// dateTimeParts resolves the date pure-fn, time pure-fn, and split char.
func dateTimeParts(params map[string]any) (dateFn, timeFn, splitChar string, ok bool) {
	splitChar = "T"
	if raw, present := params["splitChar"]; present {
		if value, isString := raw.(string); isString && value != "" {
			splitChar = value
		}
	}
	dateFormat := nestedFormat(params, "date", "ISO")
	timeFormat := nestedFormat(params, "time", "ISO")
	dateFn, dok := dateFormatPureFn(dateFormat)
	timeFn, tok := timeFormatPureFn(timeFormat)
	if !dok || !tok {
		return "", "", "", false
	}
	return dateFn, timeFn, splitChar, true
}

// nestedFormat reads params[key].format, defaulting to `fallback`.
func nestedFormat(params map[string]any, key, fallback string) string {
	raw, ok := params[key]
	if !ok {
		return fallback
	}
	nested, ok := raw.(map[string]any)
	if !ok {
		return fallback
	}
	value, ok := nested["format"]
	if !ok {
		return fallback
	}
	if str, isString := value.(string); isString {
		return str
	}
	return fallback
}

// ValidateParams checks the nested date/time layouts resolve and validates the top-level bounds.
// The splitChar is the layout key for the best-effort static bound parse.
func (dateTimeEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	_, _, splitChar, ok := dateTimeParts(annotation.Params)
	if !ok {
		return []string{"FormatStringDateTime: unknown date or time `format`"}
	}
	return validateMinMax(annotation.Params, dateTimeKind, splitChar)
}

func (dateTimeEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	dateFn, timeFn, splitChar, ok := dateTimeParts(annotation.Params)
	if !ok {
		return nil
	}
	// IIFE so the split position is computed once for both substring validators.
	var structural codenode.Builder
	structural.Text("((dtp) => dtp !== -1 && ")
	structural.Node(pureFnAlias(ctx, dateFn))
	structural.Text("(", vλl, ".substring(0,dtp)) && ")
	structural.Node(pureFnAlias(ctx, timeFn))
	structural.Text("(", vλl, ".substring(dtp+1)))(", splitSearch(vλl, splitChar), ")")
	bounds := codenode.List{Separator: " && "}
	boundValidateChecks(&bounds, ctx, annotation.Params, vλl, dateTimeKind, splitChar)
	boundChecks := bounds.Done()
	if boundChecks == nil {
		return structural.Done()
	}
	var check codenode.Builder
	check.Text("(")
	check.Node(structural.Done())
	check.Text(" && ")
	check.Node(boundChecks)
	check.Text(")")
	return check.Done()
}

func (dateTimeEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	dateFn, timeFn, splitChar, ok := dateTimeParts(annotation.Params)
	if !ok {
		return nil
	}
	split := strconv.Quote(splitChar)
	errFor := func(paramName string) string {
		return formats.FormatErrCall(pathExpr, errorsArr, "string", "dateTime", paramName, split)
	}
	var structural codenode.Builder
	structural.Text("const dtSplit=", splitSearch(vλl, splitChar), ";if (dtSplit===-1) ", errFor("splitChar"), ";else {if (!(")
	structural.Node(pureFnAlias(ctx, dateFn))
	structural.Text("(", vλl, ".substring(0,dtSplit)))) ", errFor("date"), ";if (!(")
	structural.Node(pureFnAlias(ctx, timeFn))
	structural.Text("(", vλl, ".substring(dtSplit+1)))) ", errFor("time"), ";}")
	statements := codenode.List{Separator: ";"}
	statements.Item("", structural.Done(), "")
	boundTypeErrorChecks(&statements, ctx, annotation.Params, vλl, pathExpr, errorsArr, "dateTime", dateTimeKind, splitChar)
	return statements.Done()
}
