package formats

import "github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"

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
	case "mockSamples", "val":
		switch owner {
		case "allowedChars", "disallowedChars":
			return isText
		case "pattern", "names", "tld", "disallowedValues":
			return isText || isList
		case "stringFormat", "localPart", "domain", "email", "url", "nativeUrl", "allowedValues":
			return isList
		}
	case "networks":
		return isList
	case "allowedValues", "disallowedValues", "allowedChars", "disallowedChars", "names", "tld", "localPart", "domain":
		_, isObject := value.(map[string]any)
		return isObject
	case "length", "minLength", "maxLength":
		_, isNumber := value.(float64)
		return isNumber
	case "min", "max", "gt", "lt", "multipleOf", "multipleOfTolerance":
		// A bigint's are texts.
		_, isNumber := ParamVal(value).(float64)
		return isNumber || owner != "numberFormat"
	case "integer", "float", "allowLocalHost", "allowPort":
		_, isBool := value.(bool)
		return isBool
	case "version":
		return owner != "ip" || !isText || text == "any"
	}
	return true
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
