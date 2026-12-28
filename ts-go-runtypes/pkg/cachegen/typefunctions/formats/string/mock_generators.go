package string

import (
	"math"
	"strconv"
	"strings"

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
	name, _ := params["generator"].(string)
	rules, known := generatorRules(params)
	if !known {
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

// ruleKeys is every param a generated value is tested against (StringRules); an object's own keys follow, the first one
// always there.
var ruleKeys = []struct {
	name   string
	fields []string
}{
	{"length", nil}, {"minLength", nil}, {"maxLength", nil}, {"pattern", []string{"source", "flags"}},
	{"allowedChars", []string{"val", "ignoreCase"}}, {"disallowedChars", []string{"val", "ignoreCase"}},
	{"disallowedValues", []string{"val", "ignoreCase"}},
	{"isRegex", nil}, {"contentMediaType", nil}, {"contentEncoding", nil},
}

// generatorRules prints the rules as an object. False for a param it does not know: only the walker has the run-time
// error for those. formats.MockReads has checked the types.
func generatorRules(params map[string]any) (string, bool) {
	var rules []string
	known := 0
	for _, unread := range []string{"mockSamples", "generator", "transform"} {
		if _, present := params[unread]; present {
			known++
		}
	}
	for _, key := range ruleKeys {
		value, present := params[key.name]
		if !present {
			continue
		}
		known++
		if key.fields == nil {
			rules = append(rules, key.name+":"+ruleLiteral(value))
			continue
		}
		object, _ := value.(map[string]any)
		first := object[key.fields[0]]
		if _, isText := first.(string); first == nil || isText == (key.name == "disallowedValues") {
			return "", false
		}
		var fields []string
		for _, field := range key.fields {
			if value, present := object[field]; present {
				fields = append(fields, field+":"+ruleLiteral(value))
			}
		}
		rules = append(rules, key.name+":{"+strings.Join(fields, ",")+"}")
	}
	return "{" + strings.Join(rules, ",") + "}", known == len(params)
}

func ruleLiteral(value any) string {
	switch value := value.(type) {
	case string:
		return jsquote.Double(value)
	case float64:
		return formats.FormatNumber(value)
	case bool:
		return strconv.FormatBool(value)
	case []any:
		items := make([]string, len(value))
		for i, item := range value {
			items[i] = ruleLiteral(item)
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	panic("unreachable")
}
