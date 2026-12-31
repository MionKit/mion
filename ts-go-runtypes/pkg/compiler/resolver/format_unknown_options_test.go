package resolver_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

var refusedUnknown = []limitCase{
	{"TF.String<{maxLenght: 5}>", "TF.string({maxLenght: 5})", "`TF.String`: unknown option `maxLenght`, did you mean `maxLength`?"},
	{"TF.String<{maxLenght: 5; minLength: 1}>", "TF.string({maxLenght: 5, minLength: 1})", "`maxLenght`, did you mean `maxLength`?"},
	{"TF.Number<{max: 5; mni: 1}>", "TF.number({max: 5, mni: 1})", "`TF.Number`: unknown option `mni`, did you mean `min`?"},
	{"TF.Number<{max: 5; color: 1}>", "TF.number({max: 5, color: 1})", "unknown option `color`, write one of `exclusiveMaximum`, `exclusiveMinimum`, `float`"},
	{"TF.BigInt<{max: 5n; mni: 1n}>", "TF.bigInt({max: 5n, mni: 1n})", "`TF.BigInt`: unknown option `mni`"},
	{"TF.FormattedArray<string[], {maxItems: 5; minItem: 2}>", "RT.array(TF.string(), {maxItems: 5, minItem: 2})", "`TF.FormattedArray`: unknown option `minItem`, did you mean `minItems`?"},
	{"TF.FormattedArray<string[], {contains: string; minContain: 2}>", "RT.array(TF.string(), {contains: TF.string(), minContain: 2})", "`minContain`, did you mean `minContains`?"},
	{"TF.FormattedSet<Set<string>, {maxItems: 5; minItem: 2}>", "RT.set(TF.string(), {maxItems: 5, minItem: 2})", "`TF.FormattedSet`: unknown option `minItem`"},
	{"TF.FormattedMap<Map<string, string>, {maxItems: 5; minItem: 2}>", "RT.map(TF.string(), TF.string(), {maxItems: 5, minItem: 2})", "`TF.FormattedMap`: unknown option `minItem`"},
	{"TF.FormattedObject<{a: string}, {maxProperties: 5; minPropertis: 2}>", "RT.object({a: TF.string()}, {maxProperties: 5, minPropertis: 2})", "`TF.FormattedObject`: unknown option `minPropertis`, did you mean `minProperties`?"},
	{"TF.FormattedObject<Record<string, string>, {maxProperties: 5; minPropertis: 2}>", "RT.record(TF.string(), {maxProperties: 5, minPropertis: 2})", "`TF.FormattedObject`: unknown option `minPropertis`"},
	{"TF.Email<{maxLength: 50; minLenght: 5}>", "TF.email({maxLength: 50, minLenght: 5})", "`TF.Email`: unknown option `minLenght`"},
	{"TF.Date<{max: 'now'; mn: 'now-P1D'}>", "TF.date({max: 'now', mn: 'now-P1D'})", "`TF.Date`: unknown option `mn`, did you mean `min`?"},
	{"TFT.PlainDate<{max: 'now'; mn: 'now-P1D'}>", "TFT.plainDate({max: 'now', mn: 'now-P1D'})", "`TFT.PlainDate`: unknown option `mn`"},
	{"TF.String<{transform: {stripSeparators: true}}>", "TF.string({transform: {stripSeparators: true}})", "`TF.String`: unknown option `transform.stripSeparators`"},
	{"TF.CreditCard<{transform: {stripSeparator: true}}>", "TF.creditCard({transform: {stripSeparator: true}})", "`TF.CreditCard`: unknown option `transform.stripSeparator`, did you mean `stripSeparators`?"},
	{"TF.CreditCard<{separators: ''; network: ['visa']}>", "TF.creditCard({separators: '', network: ['visa']})", "`TF.CreditCard`: unknown option `network`, did you mean `networks`?"},
	{"TF.Url<{maxLength: 50; minLenght: 5}>", "TF.url({maxLength: 50, minLenght: 5})", "`TF.Url`: unknown option `minLenght`"},
	{"TF.IP<{version: 4; allowPorts: true}>", "TF.ip({version: 4, allowPorts: true})", "`TF.IP`: unknown option `allowPorts`"},

	{"TF.String<{allowedValues: {val: ['a']; vals: ['b']}}>", "TF.string({allowedValues: {val: ['a'], vals: ['b']}})", "unknown option `allowedValues.vals`, did you mean `val`?"},
	{"TF.String<{pattern: {source: '^a$'; flag: 'i'; mockSamples: ['a']}}>", "TF.string({pattern: {source: '^a$', flag: 'i', mockSamples: ['a']}})", "unknown option `pattern.flag`, did you mean `flags`?"},
	{"TF.String<{transform: {trimm: true}}>", "TF.string({transform: {trimm: true}})", "unknown option `transform.trimm`, did you mean `trim`?"},
	{"TF.String<{transform: {replace: {searchValue: 'a'; replaceValue: 'b'; all: true}}}>", "TF.string({transform: {replace: {searchValue: 'a', replaceValue: 'b', all: true}}})", "unknown option `transform.replace.all`"},
	{"TF.StringDateTime<{date: {format: 'ISO'; mn: '2020-01-01'}; time: {format: 'ISO'}}>", "TF.stringDateTime({date: {format: 'ISO', mn: '2020-01-01'}, time: {format: 'ISO'}})", "`TF.StringDateTime`: unknown option `date.mn`"},
	{"TypeFormat<string, 'email', {localPart: {pattern: {source: '^a$'; flag: 'i'; mockSamples: ['a']}}}>", "", "unknown option `localPart.pattern.flag`"},

	{"TF.String<{maxLenght: 5; minLenght: 1}>", "TF.string({maxLenght: 5, minLenght: 1})", "unknown option `maxLenght`, did you mean `maxLength`? Also: unknown option `minLenght`, did you mean `minLength`?"},
	{"TF.String<{maxLenght: 5; color: 1; minLength: number}>", "", "`transform`. Also: unknown option `maxLenght`, did you mean `maxLength`? Also: `minLength` is `number`" + oneExact},
	{"TF.String<{maxLenght: 1; allowedValues: {val: ['a']}} & {allowedValues: {val: ['b']}}>", "", "did you mean `maxLength`? Also: two values for `allowedValues`. Write it once"},
	{"TF.Number<{mni: 1; max: number}>", "", "did you mean `min`? Also: `max` is `number`" + oneExact},
	{"TF.Number<{mni: 1; max: 5}> & TF.Number<{max: 3}>", "", "unknown option `mni`"},
	{"{a?: TF.Number<{max: 5; mni: 1}>}", "RT.object({a: RT.optional(TF.number({max: 5, mni: 1}))})", "unknown option `mni`"},
	{"TF.String<{maxLenght: 5}>[]", "RT.array(TF.string({maxLenght: 5}))", "unknown option `maxLenght`"},
	{"TF.String<{maxLenght: 5}> | number", "RT.union([TF.string({maxLenght: 5}), TF.number()])", "unknown option `maxLenght`"},
	{"TF.Number<{min: 0; bogus: 1}, 'Age'>", "TF.number({min: 0, bogus: 1}, TF.brand('Age'))", "unknown option `bogus`"},
	{"TF.String<{maxLenght: 5}, 'Name'>", "TF.string({maxLenght: 5}, TF.brand('Name'))", "unknown option `maxLenght`"},
}

var acceptedUnknown = []limitCase{
	{"FormatBrand<'own', {custom: 1; maxLenght: 5; pattern: {flag: 'i'}}> & string", "", ""},
	{"TypeFormat<string, 'own', {custom: 1; transform: {trimm: true}}>", "", ""},
	{"TF.String<{maxLenght: undefined}>", "", ""},
	{"TF.String<{maxLenght?: undefined; maxLength: 5}>", "", ""},
}

const optionsHeader = `import {createJsonEncoderFn, createValidateFn, getRunTypeId, registerFormatPattern, type FormatBrand} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
`

// optionMessages are the messages of one file, each with its line in body.
func optionMessages(t *testing.T, op, body string) []string {
	t.Helper()
	session := setupInline(t, map[string]string{"a.ts": optionsHeader + body})
	response := session.Dispatch(protocol.Request{Op: op, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	var messages []string
	for _, diag := range response.Diagnostics {
		messages = append(messages, fmt.Sprintf("%d %s %s", diag.Site.StartLine-strings.Count(optionsHeader, "\n"), diag.Code, strings.Join(diag.Args, " ")))
	}
	return messages
}

func requireOptionMessages(t *testing.T, body string, want ...string) {
	t.Helper()
	for _, op := range []string{protocol.OpScanFiles, protocol.OpDump} {
		messages := optionMessages(t, op, body)
		if len(messages) != len(want) {
			t.Errorf("%s: want %d messages, got %q", op, len(want), messages)
			continue
		}
		for i, prefix := range want {
			if !strings.HasPrefix(messages[i], prefix) {
				t.Errorf("%s: want a message starting with %q, got %q", op, prefix, messages[i])
			}
		}
	}
}

const (
	unknownLength = "1 format-invalid-params `TF.String`: unknown option `maxLenght`"
	wrongLimits   = "1 format-invalid-params NumberFormat: no value fits both `min: 9` and `max: 1`"
)

func TestUnknownOption_GetRunTypeId(t *testing.T) {
	requireOptionMessages(t, "getRunTypeId<TF.String<{maxLenght: 5}>>();", unknownLength)
}

func TestUnknownOption_GetRunTypeId_Reflect(t *testing.T) {
	requireOptionMessages(t, "declare const value: TF.String<{maxLenght: 5}>; getRunTypeId(value);", unknownLength)
}

func TestWrongOption_GetRunTypeId(t *testing.T) {
	requireOptionMessages(t, "getRunTypeId<TF.Number<{min: 9; max: 1}>>();", wrongLimits)
}

func TestWrongOption_GetRunTypeId_Reflect(t *testing.T) {
	requireOptionMessages(t, "declare const value: TF.Number<{min: 9; max: 1}>; getRunTypeId(value);", wrongLimits)
}

func TestFormatOptions_EveryFactoryReportsOnce(t *testing.T) {
	for _, factory := range []string{"createValidateFn", "createJsonEncoderFn", "createMockDataFn"} {
		for argument, want := range map[string]string{
			"<TF.String<{maxLenght: 5}>>()":                                      unknownLength,
			"(TF.string({maxLenght: 5}))":                                        unknownLength,
			"<TF.Number<{min: 9; max: 1}>>()":                                    wrongLimits,
			"(TF.number({min: 9, max: 1}))":                                      wrongLimits,
			"<TF.String<{pattern: {source: '('; mockSamples: ['a']}}>>()":        "1 format-invalid-params pattern /(/ does not compile",
			"<TF.String<{pattern: {source: '^(a+)+$'; mockSamples: ['a']}}>>()":  "1 format-pattern-unsafe",
			"<TF.String<{pattern: {source: string; mockSamples: ['a']}}>>()":     "1 format-pattern-unreadable",
			"<TF.String<{generator: string}>>()":                                 "1 format-generator-invalid",
			"<{a: TF.String<{maxLenght: 5}>; b: TF.String<{maxLenght: 5}>[]}>()": "1 format-invalid-params `a`: `TF.String`: unknown option",
		} {
			t.Run(factory+argument, func(t *testing.T) {
				requireOptionMessages(t, "export const _ = "+factory+argument+";", want)
			})
		}
	}
}

// Every call names the mistake of its own type.
func TestWrongOption_EachCallReportsIt(t *testing.T) {
	requireOptionMessages(t, "type Wrong = TF.Number<{min: 9; max: 1}>;\ngetRunTypeId<Wrong>();\nexport const _ = createJsonEncoderFn<{a: Wrong}>();",
		"2 format-invalid-params NumberFormat", "3 format-invalid-params NumberFormat")
}

func TestWrongOption_EachCallReportsIt_Reflect(t *testing.T) {
	requireOptionMessages(t, "type Wrong = TF.Number<{min: 9; max: 1}>; declare const value: Wrong;\ngetRunTypeId(value);\nexport const _ = createJsonEncoderFn<{a: Wrong}>();",
		"2 format-invalid-params NumberFormat", "3 format-invalid-params NumberFormat")
}

// The message is part of the id.
func TestFormatOptions_MessageKeepsItsOrder(t *testing.T) {
	want := "1 format-invalid-params `TF.Number`: unknown option `mni`, did you mean `min`? Also: `max` is `number`, `min` is `number`"
	requireOptionMessages(t, "getRunTypeId<TF.Number<{mni: 1; min: number; max: number}>>();", want)
	requireOptionMessages(t, "getRunTypeId<TF.Number<{max: number; min: number; mni: 1}>>();", want)
}

func TestFormatOptions_AllMistakesInOneMessage(t *testing.T) {
	requireOptionMessages(t, "getRunTypeId<TF.Number<{mni: 1; max: 8; maximum: 5}>>();",
		"1 format-invalid-params `TF.Number`: unknown option `mni`, did you mean `min`? Also: two values for `max`. Write it once")
}

const optionsNotTaken = " does not take these options, so none of them counts. Fix the error TypeScript reports on this call"

func TestLostOptions_InABuilder(t *testing.T) {
	for call, want := range map[string]string{
		"TF.domain({maxLength: 100, maxParts: 2})":              "`TF.domain`" + optionsNotTaken,
		"TF.email({maxLength: 100, localPart: {maxLength: 8}})": "`TF.email`" + optionsNotTaken,
		"TF.string({maxLength: 'x'})":                           "`TF.string`" + optionsNotTaken,
		"TF.string({maxLength: 'x', maxLenght: 5})":             "`TF.String`: unknown option `maxLenght`, did you mean `maxLength`?",
		"TF.string({pattern: /^a$/})":                           "`TF.string`" + optionsNotTaken,
		"RT.array(TF.string(), {maxItems: 'x'})":                "`RT.array`" + optionsNotTaken,
		"RT.map(TF.string(), TF.string(), {maxItems: 'x'})":     "`RT.map`" + optionsNotTaken,
		"RT.object({a: TF.string()}, {maxProperties: 'x'})":     "`RT.object`" + optionsNotTaken,
		"TF.uuidv7({version: '7'})":                             "`TF.uuidv7` takes no options here, so none of them counts. Remove them",
		"TF.int8({min: 1})":                                     "`TF.int8` takes no options here, so none of them counts. Remove them",
		"RT.boolean({maxLength: 5})":                            "`RT.boolean` takes no options here, so none of them counts. Remove them",
	} {
		t.Run(call, func(t *testing.T) {
			requireOptionMessages(t, call+";", "1 format-invalid-params "+want)
			requireOptionMessages(t, "export const _ = createValidateFn("+call+");", "1 format-invalid-params "+want)
		})
	}
}

func TestLostOptions_EveryBuilderTakesItsOwnArguments(t *testing.T) {
	textBuilders := "string alpha alphaNumeric numeric lowercase uppercase capitalize base16 base32 base64 jsonContent jsonContentBase64 jsonPointer relativeJsonPointer regexString " +
		"stringDuration stringUrl stringUrlFile stringUrlHttp url urlFile urlHttp uri uriReference uriTemplate iri iriReference hostname idnHostname " +
		"domain domainParts domainPunycode domainUnicode email emailAddress emailParts emailPunycode idnEmail"
	options := map[string][]string{
		"TF.": strings.Fields("uuid uuidv4 uuidv7 integer float positive negative positiveInt negativeInt int8 int16 int32 uint8 uint16 uint32 " +
			"bigPositive bigNegative bigPositiveInt bigNegativeInt bigInt64 bigUInt64"),
		"RT.": strings.Fields("any unknown never voidType boolean symbol regexp"),
	}
	var calls []string
	for prefix, names := range options {
		for _, name := range names {
			calls = append(calls, prefix+name+"()", prefix+name+"(undefined)")
		}
	}
	for names, arguments := range map[string][]string{
		textBuilders: {"{maxLength: 50}", "{maxLength: 50, minLength: undefined}"},
		"ip ipv4 ipv6 ipWithPort ipv4WithPort ipv6WithPort": {"{allowLocalHost: true}", "{allowLocalHost: undefined}"},
		"number currency": {"{min: 1}", "{min: 1, max: undefined}"},
		"bigInt":          {"{min: 1n}", "{min: 1n, max: undefined}"},
		"date":            {"{min: 'now'}", "{min: 'now', max: undefined}"},
		"creditCard":      {"{networks: ['visa']}", "{separators: ' -', networks: undefined}"},
		"stringDate":      {"{format: 'YYYY-MM-DD'}", "{format: 'YYYY-MM-DD', min: undefined}"},
		"stringTime":      {"{format: 'HH:mm'}", "{format: 'HH:mm', min: undefined}"},
	} {
		for _, name := range strings.Fields(names) {
			calls = append(calls, "TF."+name+"()", "TF."+name+"(undefined)")
			for _, argument := range arguments {
				calls = append(calls, "TF."+name+"("+argument+")")
			}
		}
	}
	for _, name := range strings.Fields("instant zonedDateTime plainDate plainTime plainDateTime plainYearMonth") {
		calls = append(calls, "TFT."+name+"()", "TFT."+name+"({max: 'now', min: undefined})")
	}
	calls = append(calls, "TF.stringDateTime()", "TF.string({maxLength: 5}, TF.brand('Name'))", "TF.number({min: 1}, TF.brand('Age'))",
		"TF.string({pattern: {source: '^a$', flags: 'i', mockSamples: ['a']}})", "TF.string({pattern: slug})", "TFT.duration()", "TFT.plainMonthDay()")
	const text = "TF.string()"
	for _, arguments := range []string{"", ", {minItems: 1}", ", {minItems: 1, maxItems: undefined}", ", {contains: %s, minContains: 2}"} {
		one, pair := strings.Replace(arguments, "%s", text, 1), strings.Replace(arguments, "%s", "RT.tuple({required: ["+text+", "+text+"]})", 1)
		calls = append(calls, "RT.array("+text+one+")", "RT.set("+text+one+")", "RT.map("+text+", "+text+pair+")")
	}
	for _, arguments := range []string{"", ", {minProperties: 1}", ", {minProperties: 1, maxProperties: undefined}"} {
		calls = append(calls, "RT.object({a: "+text+"}"+arguments+")", "RT.record("+text+arguments+")", "RT.record(TF.alpha(), "+text+arguments+")")
	}
	calls = append(calls, "RT.literal('a')", "RT.tuple(["+text+"])", "RT.tuple([RT.slot('a', "+text+")])", "RT.union(["+text+", TF.number()])",
		"RT.intersection(RT.object({a: "+text+"}), RT.object({b: "+text+"}))", "RT.promise("+text+")", "RT.partial(RT.object({a: "+text+"}))",
		"RT.pick(RT.object({a: "+text+"}), ['a'])", "RT.exclude(RT.union(["+text+", TF.number()]), TF.number())", "RT.func(["+text+"], "+text+")",
		"RT.object({a: RT.propMod({optional: true}, "+text+"), b: RT.optional("+text+")})", "RT.enumType({A: 'a'} as const)",
		"RT.object({a: "+text+"}, {closed: ['a'], patternProperties: {'^b': "+text+"}, propertyNames: TF.alpha()})")
	header := "import * as TFT from '@mionjs/run-types/formats/temporal';\nconst slug = registerFormatPattern({source: '^a$', mockSamples: ['a']});\n"
	for _, body := range []string{strings.Join(calls, ";\n") + ";", "export const _ = [\n" + strings.Join(calls, ",\n") + "];"} {
		for _, message := range optionMessages(t, protocol.OpScanFiles, header+body) {
			if strings.Contains(message, "options") || strings.Contains(message, "format-invalid-params") {
				t.Error(message)
			}
		}
	}
}

// A builder's id is passed on by a wrapper, or by the build in a file it already transformed.
func TestLostOptions_AnIDIsNotOptions(t *testing.T) {
	for _, body := range []string{
		"export const own = (id: InjectRunTypeId<TF.String>) => TF.string(id);",
		"export const own = (id?: InjectRunTypeId<TF.String>) => TF.string(id);",
		"export const own = (id?: InjectRunTypeId<TF.String>) => TF.string(id!);",
		"export const own = (id: InjectRunTypeId<TF.Int8>) => TF.int8(id);",
		"export const own = (id: InjectRunTypeId<string[]>) => RT.array(TF.string(), id);",
		"declare const entry: readonly [0, 'a']; export const own = [TF.string(entry as never), TF.int8(entry as never), RT.array(TF.string(entry as never), entry as never)];",
	} {
		t.Run(body, func(t *testing.T) {
			requireOptionMessages(t, "import type {InjectRunTypeId} from '@mionjs/run-types'; "+body)
		})
	}
}

func TestUnknownOption_InABuilder(t *testing.T) {
	for name, body := range map[string]string{
		"variable":  "const text = TF.string({maxLenght: 5}); export const _ = createValidateFn(text);",
		"nested":    "const user = RT.object({name: TF.string({maxLenght: 5})}); export const _ = createValidateFn(user);",
		"exported":  "export const text = TF.string({maxLenght: 5});",
		"unused":    "TF.string({maxLenght: 5});",
		"branded":   "TF.string({maxLenght: 5, minLength: 1}, TF.brand('Name'));",
		"wide":      "declare const limit: number; TF.string({maxLenght: limit});",
		"options":   "const options = {maxLenght: 5} as const; TF.string(options);",
		"spread":    "const base = {minLength: 1} as const; TF.string({...base, maxLenght: 5});",
		"from base": "const base = {maxLenght: 5} as const; TF.string({...base, minLength: 1});",
	} {
		t.Run(name, func(t *testing.T) { requireOptionMessages(t, body, unknownLength) })
	}
}

func TestUnknownOption_InTransform(t *testing.T) {
	for _, call := range []string{"TF.transform(TF.string(), {trimm: true})", "TF.transform(TF.string(), {trimm: true, lowercase: true})", "TF.transform(TF.email(), {trimm: true})"} {
		for _, body := range []string{call + ";", "export const _ = createValidateFn(" + call + ");"} {
			requireOptionMessages(t, body, "1 format-invalid-params `TF.transform`: unknown option `trimm`, did you mean `trim`?")
		}
	}
	requireOptionMessages(t, "export const _ = createValidateFn(TF.transform(TF.string(), {stripSeparators: true}));", "1 format-invalid-params `TF.transform`: unknown option `stripSeparators`")
	requireOptionMessages(t, "export const _ = [TF.transform(TF.string(), {trim: true}), TF.transform(TF.creditCard({separators: ' -'}), {stripSeparators: true})];")
}

func TestUnknownOption_InsideAnUnusedBuilder(t *testing.T) {
	requireOptionMessages(t, "TF.string({transform: {trimm: true}});", "1 format-invalid-params `TF.String`: unknown option `transform.trimm`")
}

// The literal rule keeps its one message when every option is known.
func TestKnownOptions_LiteralRuleMessageIsTheOnlyOne(t *testing.T) {
	requireOptionMessages(t, "declare const options: {maxLength: 5}; export const _ = createValidateFn(TF.string(options));", "1 marker-comptime-arg-not-literal")
}

func TestUnknownOption_InRegisterFormatPattern(t *testing.T) {
	want := "1 format-invalid-params `registerFormatPattern`: unknown option `flag`, did you mean `flags`?"
	requireOptionMessages(t, "export const slug = registerFormatPattern({source: '^a$', flag: 'i', mockSamples: ['a']});", want)
	requireOptionMessages(t, "const slug = registerFormatPattern({source: '^a$', flag: 'i', mockSamples: ['a']});\nexport const _ = createValidateFn<TF.String<{pattern: typeof slug}>>();", want)
	requireOptionMessages(t, "export const slug = registerFormatPattern({source: '^a$', flags: 'i', mockSamples: ['a'], message: 'm', unsafePattern: false});")
	requireOptionMessages(t, "function own() {\n  const registerFormatPattern = (options: {flag: string}) => options; registerFormatPattern({flag: 'i'});\n}")
}

// The memory of checked formats must not outlive an edit, in either direction.
func TestFormatOptions_FollowAnEdit(t *testing.T) {
	good := "export const _ = createJsonEncoderFn<TF.Number<{min: 1; max: 9}>>();"
	for _, wrong := range []string{
		"export const _ = createJsonEncoderFn<TF.Number<{min: 9; max: 1}>>();",
		"export const _ = createJsonEncoderFn<TF.Number<{mni: 1; max: 9}>>();",
		"export const _ = createJsonEncoderFn(TF.number({mni: 1, max: 9}));",
		"export const _ = createJsonEncoderFn<TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: ['b']}}>>();",
	} {
		session := setupInline(t, map[string]string{"a.ts": optionsHeader + good})
		for step, source := range []string{good, wrong, good, wrong} {
			if set := session.Dispatch(protocol.Request{Op: protocol.OpSetSources, Sources: withRealMarker(t, map[string]string{"a.ts": optionsHeader + source})}); set.Error != "" {
				t.Fatal(set.Error)
			}
			response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
			if want := step % 2; len(response.Diagnostics) != want {
				t.Errorf("%s: step %d: want %d messages, got %v", wrong, step, want, response.Diagnostics)
			}
		}
	}
}

type countingEngine struct {
	jsengine.Engine
	tested int
}

func (engine *countingEngine) TestPattern(source, flags string, samples []string) (jsengine.TestResult, error) {
	engine.tested++
	return engine.Engine.TestPattern(source, flags, samples)
}

// A shared type is checked once, not once per call: per call, a large project takes several times longer.
func TestFormatOptions_CheckASharedTypeOnce(t *testing.T) {
	tested := func(files int) int {
		engine := &countingEngine{Engine: jsengine.NewSidecar("")}
		sources := map[string]string{"shared.ts": "import type * as TF from '@mionjs/run-types/formats';\nexport type Code = {code: TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: ['a']}}>};"}
		var names []string
		for index := range files {
			name := fmt.Sprintf("call%d.ts", index)
			names = append(names, name)
			sources[name] = optionsHeader + "import type {Code} from './shared';\nexport const _ = createJsonEncoderFn<Code>();"
		}
		session := setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
			programOpts.SingleThreaded = true
			resolverOpts.SingleThreaded = true
			resolverOpts.JSEngine = engine
		})
		for _, name := range names {
			if response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{name}, IncludeEntryModules: true}); response.Error != "" || len(response.Diagnostics) > 0 {
				t.Fatal(response.Error, response.Diagnostics)
			}
		}
		return engine.tested
	}
	if one, many := tested(1), tested(6); one == 0 || many != one {
		t.Errorf("want the same number of pattern checks, got %d for one call and %d for six", one, many)
	}
}

func TestFormatOptions_AFileNotAskedForKeepsItsSamples(t *testing.T) {
	session := setupInline(t, map[string]string{
		"a.ts": optionsHeader + "export const _ = createJsonEncoderFn<string>();",
		"b.ts": optionsHeader + "export const _ = createJsonEncoderFn<TF.String<{pattern: {source: '^[a-c]{3}$'; flags: ''}}>>();",
	})
	for _, name := range []string{"a.ts", "b.ts"} {
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{name}, IncludeEntryModules: true})
		if response.Error != "" || len(response.Diagnostics) > 0 {
			t.Errorf("%s: %s %v", name, response.Error, response.Diagnostics)
		}
	}
}
