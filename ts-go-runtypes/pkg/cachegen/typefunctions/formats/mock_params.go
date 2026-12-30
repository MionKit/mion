package formats

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// MockReads is false for a value of the wrong type, such as `{minLength: '2'}`.
// owner is the format's name, or the key the params stand under. Samples typed `string[]` hold no text: they count as none.
func MockReads(owner string, params map[string]any) bool {
	for key, value := range params {
		object, isObject := value.(map[string]any)
		if key == "mockSamples" && isObject {
			continue
		}
		if !mockParamFits(owner, key, value) || !MockReads(key, object) {
			return false
		}
	}
	return true
}

func mockParamFits(owner, key string, value any) bool {
	text, isText := value.(string)
	list, isList := value.([]any)
	for _, item := range list {
		if _, isText := item.(string); !isText {
			return false
		}
	}
	switch key {
	case "mockSamples":
		return wantedSamples(owner, value) == ""
	case "val":
		switch owner {
		case "allowedChars", "disallowedChars":
			return isText
		case "disallowedValues":
			return isText || isList
		case "allowedValues":
			return isList
		}
	case "generator", "contentMediaType", "contentEncoding", "source", "flags":
		return isText
	case "networks", "closed", "closedPatterns":
		return isList
	case "allowedValues", "disallowedValues", "allowedChars", "disallowedChars", "names", "tld", "localPart", "domain", "pattern":
		_, isObject := value.(map[string]any)
		return isObject
	case "length", "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
		_, isNumber := value.(float64)
		return isNumber
	case "min", "max", "gt", "lt", "multipleOf", "multipleOfTolerance":
		// A bigint's are texts.
		if isDateOwner(owner) {
			return isText
		}
		_, isNumber := ParamVal(value).(float64)
		return isNumber || owner != "numberFormat"
	case "format", "splitChar":
		return isText || !isDateOwner(owner)
	case "date", "time":
		_, isObject := value.(map[string]any)
		return isObject || !isDateOwner(owner)
	case "integer", "float", "allowLocalHost", "allowPort", "isRegex", "ignoreCase", "uniqueItems":
		_, isBool := value.(bool)
		return isBool
	case "version":
		return owner != "ip" || !isText || text == "any"
	}
	return true
}

// wantedSamples is what `mockSamples` must be under owner, "" when it is.
func wantedSamples(owner string, value any) string {
	list, isList := value.([]any)
	for _, item := range list {
		if _, isText := item.(string); !isText {
			isList = false
		}
	}
	_, isText := value.(string)
	wanted, fits := "", true
	switch owner {
	case "disallowedChars":
		wanted, fits = "a text", isText
	case "stringFormat", "localPart", "domain", "email", "url", "nativeUrl":
		wanted, fits = "a list of texts", isList
	case "pattern", "names", "tld", "allowedChars", "allowedValues", "disallowedValues":
		wanted, fits = "a text or a list of texts", isText || isList
	}
	if fits {
		return ""
	}
	return wanted
}

// SampleProblems reports each `mockSamples` of the wrong type, the ones of nested parts too.
func SampleProblems(owner string, params map[string]any) []string {
	var problems []string
	for _, key := range slices.Sorted(maps.Keys(params)) {
		value := params[key]
		if object, isObject := value.(map[string]any); isObject {
			problems = append(problems, SampleProblems(key, object)...)
		} else if wanted := wantedSamples(owner, value); key == "mockSamples" && value != nil && wanted != "" {
			problems = append(problems, "`mockSamples` of `"+owner+"` must be "+wanted)
		}
	}
	return problems
}

func isDateOwner(owner string) bool {
	switch owner {
	case "date", "time", "dateTime", "nativeDate":
		return true
	}
	_, isTemporal := reflection.TemporalInfoByFormatName(owner)
	return isTemporal
}
