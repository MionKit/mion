package datetime

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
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

// splitSearch is the one separator search every lane uses, or a lowercase separator passes one lane and fails another.
func splitSearch(ctx formats.EmitContext, v *codenode.Accessor, splitChar string) *codenode.Node {
	upper, lower, folded := foldedSeparator(splitChar)
	if !folded {
		return codenode.Atom(v, ".indexOf("+strconv.Quote(splitChar)+")")
	}
	return codenode.Atom(v, ".search(", formats.HoistRegex(ctx, "["+upper+lower+"]", ""), ")")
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

func dateTimeParts(params map[string]any) (dateFn, timeFn string, layout boundLayout, ok bool) {
	layout = boundLayout{date: nestedFormat(params, "date", "ISO"), time: nestedFormat(params, "time", "ISO"), split: "T"}
	if value, present := params["splitChar"].(string); present {
		layout.split = value
	}
	dateFn, dok := dateFormatPureFn(layout.date)
	timeFn, tok := timeFormatPureFn(layout.time)
	if !dok || !tok {
		return "", "", boundLayout{}, false
	}
	return dateFn, timeFn, layout, true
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

func (dateTimeEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	_, _, layout, ok := dateTimeParts(annotation.Params)
	if !ok {
		return []string{"FormatStringDateTime: unknown date or time `format`"}
	}
	const label = "FormatStringDateTime"
	messages := splitCharProblems(annotation.Params, label)
	messages = append(messages, nestedLimits(annotation.Params, label)...)
	messages = append(messages, yearWithoutPlace(annotation.Params, label, layout)...)
	if len(messages) > 0 {
		return messages
	}
	return validateMinMax(annotation.Params, label, dateTimeKind, layout, textValues(dateTimeKind, layout))
}

// splitCharProblems: the validator skips one character at the first match, and every date layout holds a `-`.
func splitCharProblems(params map[string]any, label string) []string {
	split, present := params["splitChar"].(string)
	if !present || split != "-" && len(utf16.Encode([]rune(split))) == 1 {
		return nil
	}
	return []string{label + ": `splitChar` must be one character other than `-`, such as `T` or a space, not " + jsquote.Double(split)}
}

func (dateTimeEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	dateFn, timeFn, layout, ok := dateTimeParts(annotation.Params)
	if !ok {
		return nil
	}
	// A function, so the split position is computed once for both substring validators.
	value := codenode.Argument("s")
	structural := formats.HoistCall(ctx, "okDateTime", strconv.Quote(layout.split)+dateFn+","+timeFn, formats.Param(ctx, value, "string"), v, func() *codenode.Node {
		return codenode.Code("const dtp=", splitSearch(ctx, value, layout.split), ";return dtp!==-1&&", pureFnAlias(ctx, dateFn), "(", value,
			".substring(0,dtp))&&", pureFnAlias(ctx, timeFn), "(", value, ".substring(dtp+1))")
	})
	bounds := codenode.List{Separator: "&&"}
	boundValidateChecks(&bounds, ctx, annotation.Params, v, dateTimeKind, layout)
	boundChecks := bounds.Done()
	if boundChecks == nil {
		return structural
	}
	return codenode.Group(structural, "&&", boundChecks)
}

func (dateTimeEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	dateFn, timeFn, layout, ok := dateTimeParts(annotation.Params)
	if !ok {
		return nil
	}
	split := strconv.Quote(layout.split)
	errFor := func(paramName string) *codenode.Node {
		return formats.FormatErrCall(ctx, path, errorsArr, "string", "dateTime", paramName, split)
	}
	statements := codenode.Statements{}
	statements.Add("const dtSplit=", splitSearch(ctx, v, layout.split), ";if(dtSplit===-1)", errFor("splitChar"),
		";else{if(", codenode.Not(codenode.Atom(pureFnAlias(ctx, dateFn), "(", v, ".substring(0,dtSplit))")), ")", errFor("date"),
		";if(", codenode.Not(codenode.Atom(pureFnAlias(ctx, timeFn), "(", v, ".substring(dtSplit+1))")), ")", errFor("time"), "}")
	boundTypeErrorChecks(&statements, ctx, annotation.Params, v, codenode.Text("dtSplit"), path, errorsArr, "dateTime", dateTimeKind, layout)
	return statements.Done()
}
