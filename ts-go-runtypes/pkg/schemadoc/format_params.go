package schemadoc

import (
	"maps"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/closest"
)

// ParamType is what an option holds.
type ParamType int

const (
	// OptionsParam holds the options in FormatParam.Params.
	OptionsParam ParamType = iota
	TextParam
	NumberParam
	BigintParam
	BoolParam
	TextsParam
	TextOrTextsParam
	NumberOrTextParam
	// AnyParam holds a type, or a value the format reads itself.
	AnyParam
)

// FormatParam is one option of a format.
type FormatParam struct {
	Type   ParamType
	Params FormatParams
	// Values are the only texts a TextParam takes, nil for any, and the texts a NumberOrTextParam takes.
	Values []string
	// Internal options are set by a preset or refused with their own message, so no hint offers them.
	Internal bool
}

// FormatParams lists the options an object takes, by name.
type FormatParams map[string]FormatParam

func params(paramType ParamType, names ...string) FormatParams {
	out := FormatParams{}
	for _, name := range names {
		out[name] = FormatParam{Type: paramType}
	}
	return out
}

func options(known ...FormatParams) FormatParam {
	return FormatParam{Params: FormatParams{}.with(known...)}
}

func (base FormatParams) with(more ...FormatParams) FormatParams {
	out := maps.Clone(base)
	for _, extra := range more {
		maps.Copy(out, extra)
	}
	return out
}

// PatternParams are the options of a pattern, and of `registerFormatPattern`.
var PatternParams = params(TextParam, "source", "flags", "message").with(params(TextsParam, "mockSamples"), params(BoolParam, "unsafePattern"),
	FormatParams{"regexp": {Type: AnyParam, Internal: true}})

func boundParams(paramType ParamType) FormatParams {
	return params(paramType, "min", "max", "gt", "lt", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum")
}

func valueRule(val, samples ParamType) FormatParam {
	return options(params(val, "val"), params(BoolParam, "ignoreCase"), params(TextParam, "errorMessage", "desc"), params(samples, "mockSamples"))
}

var (
	lengthParams      = params(NumberParam, "maxLength", "minLength")
	sampleParams      = params(TextsParam, "mockSamples")
	replaceRule       = options(params(TextParam, "searchValue", "replaceValue"))
	transformParams   = params(BoolParam, "trim", "lowercase", "uppercase", "capitalize").with(FormatParams{"replace": replaceRule, "replaceAll": replaceRule})
	transformParam    = FormatParams{"transform": options(transformParams)}
	stringPattern     = FormatParams{"pattern": options(PatternParams)}
	textPattern       = FormatParams{"pattern": options(PatternParams, params(AnyParam, "val"))}
	textParams        = lengthParams.with(sampleParams, textPattern, transformParam)
	valuesRule        = valueRule(TextsParam, TextOrTextsParam)
	allowedListParams = FormatParams{"allowedValues": valuesRule, "disallowedValues": valuesRule}
	stringParams      = lengthParams.with(sampleParams, stringPattern, transformParam, allowedListParams, params(NumberParam, "length"), params(TextParam, "generator"),
		FormatParams{
			"allowedChars": valueRule(TextParam, TextOrTextsParam), "disallowedChars": valueRule(TextParam, TextParam),
			"contentEncoding": {Type: TextParam, Values: []string{"base16", "base32", "base64"}}, "contentMediaType": {Type: TextParam, Values: []string{"application/json"}},
			"isRegex": {Type: BoolParam, Internal: true}})
	domainPart   = options(lengthParams, params(TextOrTextsParam, "mockSamples"), stringPattern, allowedListParams)
	domainParams = textParams.with(params(NumberParam, "maxParts", "minParts"),
		FormatParams{"allowedValues": valuesRule, "names": domainPart, "tld": domainPart, "idna": {Type: TextParam, Internal: true}})
	dateBounds       = boundParams(TextParam)
	dateOrTimeParams = dateBounds.with(params(TextParam, "format"))
	collectionParams = params(NumberParam, "minItems", "maxItems", "minContains", "maxContains").with(params(BoolParam, "uniqueItems"), params(AnyParam, "contains"))
)

// FormatParamsByName is the one list of the options mion knows, for each format it ships.
var FormatParamsByName = map[string]FormatParams{
	"stringFormat": stringParams,
	"numberFormat": boundParams(NumberParam).with(params(NumberParam, "multipleOf", "multipleOfTolerance"), params(BoolParam, "integer", "float", "isCurrency")),
	"bigintFormat": boundParams(BigintParam).with(params(BigintParam, "multipleOf")),
	"email": textParams.with(FormatParams{
		"localPart": options(stringParams), "domain": options(domainParams), "emailRfc": {Type: TextParam, Internal: true}}),
	"domain":    domainParams,
	"url":       textParams,
	"nativeUrl": textParams.with(FormatParams{"transform": {Type: AnyParam, Internal: true}}),
	"uuid":      params(TextParam, "version"),
	"ip":        params(BoolParam, "allowLocalHost", "allowPort").with(transformParam, FormatParams{"version": {Type: NumberOrTextParam, Values: []string{"any"}}}),
	"creditCard": params(TextsParam, "networks").with(params(TextParam, "separators"),
		FormatParams{"transform": options(transformParams, params(BoolParam, "stripSeparators"))}),
	"date":                   dateOrTimeParams,
	"time":                   dateOrTimeParams,
	"dateTime":               dateBounds.with(params(TextParam, "splitChar"), FormatParams{"date": options(dateOrTimeParams), "time": options(dateOrTimeParams)}),
	"nativeDate":             dateBounds,
	"temporalInstant":        dateBounds,
	"temporalZonedDateTime":  dateBounds,
	"temporalPlainDate":      dateBounds,
	"temporalPlainTime":      dateBounds,
	"temporalPlainDateTime":  dateBounds,
	"temporalPlainYearMonth": dateBounds,
	"formattedArray":         collectionParams,
	"formattedSet":           collectionParams,
	"formattedMap":           collectionParams,
	"formattedObject": params(NumberParam, "minProperties", "maxProperties").with(
		params(TextsParam, "closed", "closedPatterns", "additionalOwn"), params(AnyParam, "patternProperties", "propertyNames")),
}

// PublicNames are the options a developer can write, sorted.
func (known FormatParams) PublicNames() []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(known)) {
		if !known[name].Internal {
			names = append(names, name)
		}
	}
	return names
}

// UnknownReason says that the option parent+name is not one of known, with the closest one or all of them.
func (known FormatParams) UnknownReason(parent, name string) string {
	names := known.PublicNames()
	reason := "unknown option `" + parent + name + "`, "
	if hint := closest.Name(name, names); hint != "" {
		return reason + "did you mean `" + hint + "`?"
	}
	return reason + "write one of `" + strings.Join(names, "`, `") + "`"
}

// Wants says in words what the option takes.
func (param FormatParam) Wants() string {
	values := "`" + strings.Join(param.Values, "`, `") + "`"
	switch param.Type {
	case OptionsParam:
		return "an object of options"
	case TextParam:
		if param.Values != nil {
			return "one of " + values
		}
		return "a text"
	case NumberParam:
		return "a number"
	case BigintParam:
		return "a bigint, such as `5n`"
	case BoolParam:
		return "`true` or `false`"
	case TextsParam:
		return "a list of texts"
	case TextOrTextsParam:
		return "a text or a list of texts"
	case NumberOrTextParam:
		return "a number or " + values
	case AnyParam:
		return "anything"
	}
	panic("unreachable")
}
