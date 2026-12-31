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

// generatorShapes: one pure function per built-in generator, so a program holds only the word lists it uses.
var generatorShapes = map[string]string{
	"city": purefnids.CityShapes, "companyName": purefnids.CompanyNameShapes, "country": purefnids.CountryShapes,
	"email": purefnids.EmailShapes, "firstName": purefnids.FirstNameShapes, "fullName": purefnids.FullNameShapes,
	"jobTitle": purefnids.JobTitleShapes, "lastName": purefnids.LastNameShapes, "loremIpsum": purefnids.LoremIpsumShapes,
	"phoneCountryCode": purefnids.PhoneCountryCodeShapes, "phoneNumber": purefnids.PhoneNumberShapes,
	"phoneNumberLocal": purefnids.PhoneNumberLocalShapes, "postcode": purefnids.PostcodeShapes,
	"state": purefnids.StateShapes, "streetAddress": purefnids.StreetAddressShapes,
}

// generated takes part as plain does.
func (mocker textMocker) generated(params map[string]any, part string) mockText {
	name, isText := params["generator"].(string)
	pattern, hasPattern := params["pattern"].(map[string]any)
	// A name or pattern the build could not read has its own error.
	if !isText || hasPattern && pattern["source"] == nil {
		return mockText{}
	}
	rules := generatorRules(params)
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
	// Registered at run time, so asked for by name, with the node's id to find its params.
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

// ruleKeys are the params a generated value is tested against (StringRules).
var ruleKeys = []struct {
	name   string
	fields []string
}{
	{"length", nil}, {"minLength", nil}, {"maxLength", nil}, {"pattern", []string{"source", "flags"}},
	{"allowedChars", []string{"val", "ignoreCase"}}, {"disallowedChars", []string{"val", "ignoreCase"}},
	{"disallowedValues", []string{"val", "ignoreCase"}},
	{"isRegex", nil}, {"contentMediaType", nil}, {"contentEncoding", nil},
}

func generatorRules(params map[string]any) string {
	var rules []string
	for _, key := range ruleKeys {
		value, present := params[key.name]
		if !present {
			continue
		}
		if key.fields == nil {
			rules = append(rules, key.name+":"+ruleLiteral(value))
			continue
		}
		object, _ := value.(map[string]any)
		// Without its first field the rule says nothing.
		if _, present := object[key.fields[0]]; !present {
			continue
		}
		var fields []string
		for _, field := range key.fields {
			if value, present := object[field]; present {
				fields = append(fields, field+":"+ruleLiteral(value))
			}
		}
		rules = append(rules, key.name+":{"+strings.Join(fields, ",")+"}")
	}
	return "{" + strings.Join(rules, ",") + "}"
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
