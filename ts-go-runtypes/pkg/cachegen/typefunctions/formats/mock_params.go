package formats

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// MockReads tells whether Go reads the params as the walker does. No for a value of the wrong type (`mockSamples: 'a'` where
// a list belongs) and for a text with half of a surrogate pair, which the reflected params lose.
// owner is the format's name, or the key the params stand under.
func MockReads(owner string, params map[string]any) bool {
	for key, value := range params {
		object, _ := value.(map[string]any)
		if !mockParamFits(owner, key, value) || !isWholeText(value) || !MockReads(key, object) {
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

const (
	sampleText   = "a text"
	sampleList   = "a list of texts"
	sampleEither = "a text or a list of texts"
)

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
		wanted, fits = sampleText, isText
	case "stringFormat", "localPart", "domain", "email", "url", "nativeUrl":
		wanted, fits = sampleList, isList
	case "pattern", "names", "tld", "allowedChars", "allowedValues", "disallowedValues":
		wanted, fits = sampleEither, isText || isList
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

func isWholeText(value any) bool {
	if text, isText := value.(string); isText {
		at, _ := jsquote.HalfCharacter(text)
		return at < 0
	}
	list, _ := value.([]any)
	for _, item := range list {
		if !isWholeText(item) {
			return false
		}
	}
	return true
}
