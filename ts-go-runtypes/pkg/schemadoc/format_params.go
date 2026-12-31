package schemadoc

import (
	"maps"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/closest"
)

// FormatParam is one option of a format.
type FormatParam struct {
	// Params are the options inside this one, nil when it has none.
	Params FormatParams
	// Internal options are set by a preset or refused with their own message, so no hint offers them.
	Internal bool
}

// FormatParams lists the options an object takes, by name.
type FormatParams map[string]FormatParam

func params(names ...string) FormatParams {
	out := FormatParams{}
	for _, name := range names {
		out[name] = FormatParam{}
	}
	return out
}

func (base FormatParams) with(more ...FormatParams) FormatParams {
	out := maps.Clone(base)
	for _, extra := range more {
		maps.Copy(out, extra)
	}
	return out
}

// PatternParams are the options of a pattern, and of `registerFormatPattern`.
var PatternParams = params("source", "flags", "mockSamples", "message", "unsafePattern").with(FormatParams{"regexp": {Internal: true}})

var (
	boundParams       = params("min", "max", "gt", "lt", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum")
	valueRule         = FormatParam{Params: params("val", "ignoreCase", "errorMessage", "desc", "mockSamples")}
	replaceRule       = FormatParam{Params: params("searchValue", "replaceValue")}
	transformParams   = params("trim", "lowercase", "uppercase", "capitalize").with(FormatParams{"replace": replaceRule, "replaceAll": replaceRule})
	transformParam    = FormatParams{"transform": {Params: transformParams}}
	stringPattern     = FormatParams{"pattern": {Params: PatternParams}}
	textPattern       = FormatParams{"pattern": {Params: PatternParams.with(params("val"))}}
	textParams        = params("maxLength", "minLength", "mockSamples").with(textPattern, transformParam)
	allowedListParams = FormatParams{"allowedValues": valueRule, "disallowedValues": valueRule}
	stringParams      = params("maxLength", "minLength", "length", "mockSamples", "generator", "contentEncoding", "contentMediaType").with(
		stringPattern, transformParam, allowedListParams,
		FormatParams{"allowedChars": valueRule, "disallowedChars": valueRule, "isRegex": {Internal: true}})
	domainPart   = FormatParam{Params: params("maxLength", "minLength", "mockSamples").with(stringPattern, allowedListParams)}
	domainParams = textParams.with(params("maxParts", "minParts"),
		FormatParams{"allowedValues": valueRule, "names": domainPart, "tld": domainPart, "idna": {Internal: true}})
	dateOrTimeParams = boundParams.with(params("format"))
	collectionParams = params("minItems", "maxItems", "uniqueItems", "contains", "minContains", "maxContains")
)

// FormatParamsByName is the one list of the options mion knows, for each format it ships.
var FormatParamsByName = map[string]FormatParams{
	"stringFormat": stringParams,
	"numberFormat": boundParams.with(params("integer", "float", "multipleOf", "multipleOfTolerance", "isCurrency")),
	"bigintFormat": boundParams.with(params("multipleOf")),
	"email": textParams.with(FormatParams{
		"localPart": {Params: stringParams}, "domain": {Params: domainParams}, "emailRfc": {Internal: true}}),
	"domain":    domainParams,
	"url":       textParams,
	"nativeUrl": textParams.with(FormatParams{"transform": {Internal: true}}),
	"uuid":      params("version"),
	"ip":        params("version", "allowLocalHost", "allowPort").with(transformParam),
	"creditCard": params("networks", "separators").with(
		FormatParams{"transform": {Params: transformParams.with(params("stripSeparators"))}}),
	"date":                   dateOrTimeParams,
	"time":                   dateOrTimeParams,
	"dateTime":               boundParams.with(params("splitChar"), FormatParams{"date": {Params: dateOrTimeParams}, "time": {Params: dateOrTimeParams}}),
	"nativeDate":             boundParams,
	"temporalInstant":        boundParams,
	"temporalZonedDateTime":  boundParams,
	"temporalPlainDate":      boundParams,
	"temporalPlainTime":      boundParams,
	"temporalPlainDateTime":  boundParams,
	"temporalPlainYearMonth": boundParams,
	"formattedArray":         collectionParams,
	"formattedSet":           collectionParams,
	"formattedMap":           collectionParams,
	"formattedObject":        params("minProperties", "maxProperties", "patternProperties", "propertyNames", "closed", "closedPatterns", "additionalOwn"),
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

// PublicPaths are the public options and the ones inside them, as `pattern.flags`, sorted.
func (known FormatParams) PublicPaths() []string {
	var paths []string
	for _, name := range known.PublicNames() {
		paths = append(paths, name)
		for _, inner := range known[name].Params.PublicPaths() {
			paths = append(paths, name+"."+inner)
		}
	}
	return paths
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
