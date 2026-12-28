package string

import (
	"math"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// generatorShapes is each built-in generator's pure function, so a program holds the word lists of the names it uses only.
var generatorShapes = map[string]string{
	"city": purefnids.CityShapes, "companyName": purefnids.CompanyNameShapes, "country": purefnids.CountryShapes,
	"email": purefnids.EmailShapes, "firstName": purefnids.FirstNameShapes, "fullName": purefnids.FullNameShapes,
	"jobTitle": purefnids.JobTitleShapes, "lastName": purefnids.LastNameShapes, "loremIpsum": purefnids.LoremIpsumShapes,
	"phoneCountryCode": purefnids.PhoneCountryCodeShapes, "phoneNumber": purefnids.PhoneNumberShapes,
	"phoneNumberLocal": purefnids.PhoneNumberLocalShapes, "postcode": purefnids.PostcodeShapes,
	"state": purefnids.StateShapes, "streetAddress": purefnids.StreetAddressShapes,
}

// generated is a named generator's value. part is the email param that holds it, empty for the format's own.
func (mocker textMocker) generated(params map[string]any, part string) mockText {
	name, isName := params["generator"].(string)
	rules, known := generatorRules(params)
	if !isName || !known {
		return mockText{}
	}
	text := mockText{least: 0, most: math.Inf(1)}
	if length, ok := formats.ReadNumberParam(params, "length"); ok {
		text.least, text.most = length, length
	} else {
		if minLength, ok := formats.ReadNumberParam(params, "minLength"); ok {
			text.least = minLength
		}
		if maxLength, ok := formats.ReadNumberParam(params, "maxLength"); ok {
			text.most = maxLength
		}
	}
	quoted, random := jsquote.Double(name), mocker.call.Member("r", true)
	if shapes, builtin := generatorShapes[name]; builtin {
		text.node = codenode.Atom(formats.PureFnAlias(mocker.ctx, purefnids.MockGenerated), "("+quoted+",",
			formats.PureFnAlias(mocker.ctx, shapes), "(),"+rules+",", random, ")")
		return text
	}
	// Registered at run time, so it is asked for by name; the node's id leads it to its params.
	owner, ok := mocker.ctx.(formats.FormatOwner)
	if !ok {
		return mockText{}
	}
	if part != "" {
		part = "," + jsquote.Double(part)
	}
	text.node = codenode.Atom(mocker.call.Member("f", true).Member("generator", true), "("+quoted+","+jsquote.Double(owner.FormatOwnerID())+",", random, part+")")
	return text
}

// generatorRules prints the params a generated value is tested against (StringRules). False for a param or a value it
// does not know: only the walker has the run-time error for those.
func generatorRules(params map[string]any) (string, bool) {
	known, text := 0, ""
	add := func(key string, print func(value any) (string, bool)) bool {
		value, present := params[key]
		if !present {
			return true
		}
		known++
		printed, ok := print(value)
		if ok && printed != "" {
			text += "," + key + ":" + printed
		}
		return ok
	}
	ok := add("length", ruleNumber) && add("minLength", ruleNumber) && add("maxLength", ruleNumber) && add("pattern", rulePattern) &&
		add("allowedChars", ruleChars) && add("disallowedChars", ruleChars) && add("disallowedValues", ruleValues) &&
		add("isRegex", ruleFlag) && add("contentMediaType", ruleText) && add("contentEncoding", ruleText) &&
		add("mockSamples", ruleNothing) && add("generator", ruleNothing) && add("transform", ruleNothing)
	if !ok || known != len(params) {
		return "", false
	}
	if text != "" {
		text = text[1:]
	}
	return "{" + text + "}", true
}

func ruleNumber(value any) (string, bool) {
	number, ok := value.(float64)
	return formats.FormatNumber(number), ok
}

func ruleText(value any) (string, bool) {
	text, ok := value.(string)
	return jsquote.Double(text), ok
}

func ruleFlag(value any) (string, bool) {
	on, ok := value.(bool)
	return strconv.FormatBool(on), ok
}

func ruleNothing(any) (string, bool) { return "", true }

func rulePattern(value any) (string, bool) {
	pattern, _ := value.(map[string]any)
	source, ok := pattern["source"].(string)
	if !ok {
		return "", false
	}
	text := "{source:" + jsquote.Double(source)
	if flags, present := pattern["flags"]; present {
		quoted, isText := ruleText(flags)
		if !isText {
			return "", false
		}
		text += ",flags:" + quoted
	}
	return text + "}", true
}

func ruleChars(value any) (string, bool) { return ruleOfSet(value, ruleText) }

func ruleValues(value any) (string, bool) {
	return ruleOfSet(value, func(list any) (string, bool) {
		values, ok := list.([]any)
		text := ""
		for i, item := range values {
			quoted, isText := ruleText(item)
			if !isText {
				return "", false
			}
			if i > 0 {
				text += ","
			}
			text += quoted
		}
		return "[" + text + "]", ok
	})
}

func ruleOfSet(value any, print func(value any) (string, bool)) (string, bool) {
	rule, _ := value.(map[string]any)
	set, ok := print(rule["val"])
	if !ok {
		return "", false
	}
	text := "{val:" + set
	if ignoreCase, present := rule["ignoreCase"]; present {
		flag, isFlag := ruleFlag(ignoreCase)
		if !isFlag {
			return "", false
		}
		text += ",ignoreCase:" + flag
	}
	return text + "}", true
}
