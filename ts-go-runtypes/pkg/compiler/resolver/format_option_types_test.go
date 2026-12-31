package resolver_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

var optionValues = map[schemadoc.ParamType]struct{ right, wrong []string }{
	schemadoc.OptionsParam:      {[]string{"{}"}, []string{"5", "'x'", "['x']", "null"}},
	schemadoc.TextParam:         {[]string{"'x'"}, []string{"5", "true", "['x']", "null"}},
	schemadoc.NumberParam:       {[]string{"5"}, []string{"'5'", "5n", "true", "{a: 1}", "null"}},
	schemadoc.BigintParam:       {[]string{"5n"}, []string{"5", "'5'", "null"}},
	schemadoc.BoolParam:         {[]string{"true", "false"}, []string{"'yes'", "1", "null"}},
	schemadoc.TextsParam:        {[]string{"['x', 'y']", "[]"}, []string{"'x'", "['x', 5]", "{a: 1}", "null"}},
	schemadoc.TextOrTextsParam:  {[]string{"'x'", "['x']"}, []string{"5", "[5]", "null"}},
	schemadoc.NumberOrTextParam: {[]string{"4"}, []string{"true", "['any']", "null"}},
	schemadoc.AnyParam:          {[]string{"5", "'x'", "{a: 1}"}, nil},
}

// eachOption calls visit for each option of a format, with its path and the code around its value.
func eachOption(known schemadoc.FormatParams, path, open, end string, visit func(path string, param schemadoc.FormatParam, params func(value string) string)) {
	for _, name := range slices.Sorted(maps.Keys(known)) {
		param := known[name]
		visit(path+name, param, func(value string) string { return open + "{" + name + ": " + value + "}" + end })
		eachOption(param.Params, path+name+".", open+"{"+name+": ", "}"+end, visit)
	}
}

// Every option of every format, so a new one is covered by its line in the list.
func TestOptionTypes_EveryOptionOfEveryFormat(t *testing.T) {
	for shape, call := range map[string]string{"getRunTypeId": "getRunTypeId<%s>();", "getRunTypeId_Reflect": "getRunTypeId(null as unknown as %s);"} {
		t.Run(shape, func(t *testing.T) {
			var lines []string
			wants := map[int]string{}
			for _, format := range slices.Sorted(maps.Keys(schemadoc.FormatParamsByName)) {
				eachOption(schemadoc.FormatParamsByName[format], "", "", "", func(path string, param schemadoc.FormatParam, params func(value string) string) {
					add := func(value, want string) {
						lines = append(lines, fmt.Sprintf(call, "TypeFormat<string, '"+format+"', "+params(value)+">"))
						wants[len(lines)] = want
					}
					values := optionValues[param.Type]
					right, wrong := values.right, values.wrong
					if param.Values != nil {
						wrong = append([]string{"'nope'"}, wrong...)
						if param.Type == schemadoc.TextParam {
							right = nil
						}
						for _, value := range param.Values {
							right = append(right, "'"+value+"'")
						}
					}
					for _, value := range append(right, "undefined") {
						add(value, "")
					}
					for _, value := range wrong {
						add(value, "`"+path+"` must be "+param.Wants()+", not `")
					}
				})
			}
			found := map[int]string{}
			for _, message := range optionMessages(t, protocol.OpScanFiles, "import type {TypeFormat} from '@mionjs/run-types';\n"+strings.Join(lines, "\n")) {
				var line int
				_, _ = fmt.Sscanf(message, "%d ", &line)
				found[line-1] += message
			}
			for index, line := range lines {
				got, want := found[index+1], wants[index+1]
				if want == "" && strings.Contains(got, " must be ") && strings.Contains(got, ", not `") || !strings.Contains(got, want) {
					t.Errorf("%s: want %q, got %q", line, want, got)
				}
			}
			if len(lines) < 1000 {
				t.Errorf("only %d rows", len(lines))
			}
		})
	}
}

var refusedTypes = []limitCase{
	{"TF.String<{maxLength: string}>", "", "`TF.String`: `maxLength` must be a number, not `string`"},
	{"TF.String<{maxLength: 'x'; minLength: 'y'}>", "TF.string({maxLength: 'x', minLength: 'y'})", "`TF.String`: `maxLength` must be a number, not "},
	{"TF.String<{maxLength: 'x'; minLenght: 5}>", "TF.string({maxLength: 'x', minLenght: 5})", ". Also: unknown option `minLenght`, did you mean `minLength`?"},
	{"TF.String<{maxLength: 'x'; minLength: number}>", "", ". Also: `minLength` is `number`" + oneExact},
	{"TF.String<{contentEncoding: 'base65'}>", "", "`contentEncoding` must be one of `base16`, `base32`, `base64`, not "},
	{"TF.String<{contentMediaType: 'text/xml'}>", "", "`contentMediaType` must be one of `application/json`, not "},
	{"TF.Number<{integer: 'yes'}>", "TF.number({integer: 'yes'})", "`TF.Number`: `integer` must be `true` or `false`, not "},
	{"TF.BigInt<{min: 5}>", "TF.bigInt({min: 5})", "`TF.BigInt`: `min` must be a bigint, such as `5n`, not "},
	{"TF.FormattedArray<string[], {minItems: '2'}>", "RT.array(TF.string(), {minItems: '2'})", "`TF.FormattedArray`: `minItems` must be a number, not "},
	{"TF.FormattedMap<Map<string, string>, {minItems: '2'}>", "RT.map(TF.string(), TF.string(), {minItems: '2'})", "`TF.FormattedMap`: `minItems` must be a number, not "},
	{"TF.FormattedObject<{a: string}, {maxProperties: '2'}>", "RT.object({a: TF.string()}, {maxProperties: '2'})", "`TF.FormattedObject`: `maxProperties` must be a number, not "},
	{"TF.Date<{min: 5}>", "TF.date({min: 5})", "`TF.Date`: `min` must be a text, not "},
	{"TFT.PlainDate<{min: 5}>", "TFT.plainDate({min: 5})", "`TFT.PlainDate`: `min` must be a text, not "},
	{"{a?: TF.String<{maxLength: 'x'}>[]}", "RT.object({a: RT.optional(RT.array(TF.string({maxLength: 'x'})))})", "`maxLength` must be a number, not "},
}

// A type that is not one exact value has its own message, and a user's own format takes any option.
var acceptedTypes = []limitCase{
	{"FormatBrand<'own', {maxLength: 'x'; mockSamples: 5; transform: true}> & string", "", ""},
	{"TypeFormat<string, 'own', {contentEncoding: 'base65'}>", "", ""},
	{"TF.String<{maxLength: undefined}>", "TF.string({maxLength: undefined})", ""},
	{"TF.String<{mockSamples: []}>", "TF.string({mockSamples: []})", ""},
	{"TF.String<{pattern: {source: '^[a-c]+$'; mockSamples: []}}>", "TF.string({pattern: {source: '^[a-c]+$', mockSamples: []}})", ""},
	{"TF.String<{pattern: {source: '^[a-c]+$'}; mockSamples: []}>", "TF.string({pattern: {source: '^[a-c]+$'}, mockSamples: []})", ""},
}

func TestOptionTypes_InRegisterFormatPattern(t *testing.T) {
	requireOptionMessages(t, "export const slug = registerFormatPattern({source: '^a$', flags: 5, mockSamples: ['a']});",
		"1 format-invalid-params `registerFormatPattern`: `flags` must be a text, not `")
}

// An empty list is the same as none, down to the id.
func TestEmptySamples_KeepTheID(t *testing.T) {
	for _, calls := range [][2]string{
		{"getRunTypeId<TF.String<{maxLength: 5; mockSamples: []}>>();", "getRunTypeId<TF.String<{maxLength: 5}>>();"},
		{"getRunTypeId(TF.string({maxLength: 5, mockSamples: []}));", "getRunTypeId(TF.string({maxLength: 5}));"},
		{"getRunTypeId<TF.DomainParts<{names: {maxLength: 5; mockSamples: []}; tld: {maxLength: 5}}>>();", "getRunTypeId<TF.DomainParts<{names: {maxLength: 5}; tld: {maxLength: 5}}>>();"},
	} {
		session := setupInline(t, map[string]string{"a.ts": optionsHeader + calls[0] + "\n" + calls[1]})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
		ids := map[string]bool{}
		for _, site := range response.Sites {
			if strings.HasPrefix(site.ID, "") && site.Pos > 0 {
				ids[site.ID] = true
			}
		}
		if response.Error != "" || len(ids) != 1 {
			t.Errorf("%s: want one id, got %v %s", calls[0], ids, response.Error)
		}
	}
}
