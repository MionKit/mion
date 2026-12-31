package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const writeOnce = " are joined on one value. Write one format with all its params, for example `TF.Email<{maxLength: 20}>`"

var refusedJoins = []limitCase{
	{"TF.Email & TF.String<{maxLength: 20}>", "RT.intersection(TF.email(), TF.string({maxLength: 20}))", "`TF.Email` and `TF.String`" + writeOnce},
	{"TF.UUIDv4 & TF.UUIDv7", "RT.intersection(TF.uuidv4(), TF.uuidv7())", "`TF.UUIDv4` and `TF.UUIDv7`" + writeOnce},
	{"TF.CreditCard & TF.Domain", "", "`TF.CreditCard` and `TF.Domain`" + writeOnce},
	{"'abc' & TF.Email & TF.UUIDv4", "", "`TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"TF.String<{pattern: {source: '^a'; flags: ''; mockSamples: ['a']}}> & TF.String<{pattern: {source: '^b'; flags: ''; mockSamples: ['b']}}>", "", "`TF.String` has two values for `pattern`"},
	{"TF.DateFuture & TF.Date<{min: 'now+P1D'}>", "", "`TF.Date` has two values for `min`"},
	{"TF.StringDate<{format: 'ISO'}> & TF.StringTime<{format: 'ISO'}>", "", "`TF.StringDate` and `TF.StringTime`" + writeOnce},
	{"TFT.PlainDate<{min: '2020-01-01'}> & TFT.PlainDate<{min: '2021-01-01'}>", "", "`TFT.PlainDate` has two values for `min`"},
	{"TF.BigInt<{min: 1n}> & TF.BigInt<{min: 5n}>", "RT.intersection(TF.bigInt({min: 1n}), TF.bigInt({min: 5n}))", "`TF.BigInt` has two values for `min`: 1n and 5n. Write it once"},
	{"TF.Number<{multipleOf: 0.5}> & TF.Number<{multipleOf: 0.3}>", "RT.intersection(TF.number({multipleOf: 0.5}), TF.number({multipleOf: 0.3}))", "`TF.Number` has two values for `multipleOf`"},
	{"TF.Number<{min: 5}> & TF.Number<{min: 8}>", "RT.intersection(TF.number({min: 5}), TF.number({min: 8}))", "`TF.Number` has two values for `min`: 5 and 8. Write it once"},
	{"TF.Number<{max: 5}> & TF.Number<{maximum: 8}>", "", "two values for `max`: 5 and 8"},
	{"{a: TF.Number<{min: 5}>} & {a: TF.Number<{min: 8}>}", "RT.intersection(RT.object({a: TF.number({min: 5})}), RT.object({a: TF.number({min: 8})}))", "`a`: `TF.Number` has two values for `min`: 5 and 8"},
	{"[TF.Number<{min: 5}>] & [TF.Number<{min: 8}>]", "", "two values for `min`: 5 and 8"},
	{"TF.String<{maxLength: 5}> & TF.String<{maxLength: 8}>", "RT.intersection(TF.string({maxLength: 5}), TF.string({maxLength: 8}))", "`TF.String` has two values for `maxLength`: 5 and 8"},
	{"TF.Int8 & TF.Number<{min: 5}>", "RT.intersection(TF.int8(), TF.number({min: 5}))", "`TF.Number` has two values for `min`: -128 and 5"},
	{"TF.Email & TF.Email<{maxLength: 20}>", "", "`TF.Email` has two values for `maxLength`: 254 and 20"},
	{"TF.FormattedArray<string[], {maxItems: 2}> & TF.FormattedArray<string[], {maxItems: 4}>", "", "`TF.FormattedArray` has two values for `maxItems`: 2 and 4"},
	{"TF.Number<{max: 8; maximum: 5}>", "TF.number({max: 8, maximum: 5})", "`TF.Number` has two values for `max`. Write it once"},
	{"TF.Number<{min: 1; minimum: 2; max: 8; maximum: 5}>", "TF.number({min: 1, minimum: 2, max: 8, maximum: 5})", "`TF.Number` has two values for `min`. Write it once"},
	{"{a: (TF.Email & TF.UUIDv4)[]}", "RT.object({a: RT.array(RT.intersection(TF.email(), TF.uuidv4()))})", "`a`: `TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"{a: (TF.Email & TF.UUIDv4) | null}", "", "`a`: `TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"TF.Int8 & TF.Number<{gt: 5}>", "", "cannot specify more than one of `min` or `gt`"},
	{"TF.FormattedObject<{a: string}, {closed: ['a']}> & TF.FormattedObject<{b: string}, {closed: ['b']}>", "", "`TF.FormattedObject` has two values for `closed`"},
	{"(TF.Email | TF.UUIDv4) & TF.Email", "", "`TF.UUIDv4` and `TF.Email`" + writeOnce},
	{"{a: TF.Email} & {a: TF.UUIDv4}", "RT.intersection(RT.object({a: TF.email()}), RT.object({a: TF.uuidv4()}))", "`a`: `TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"{a?: TF.Email} & {a?: TF.UUIDv4}", "", "`a`: `TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"(TF.Email & TF.UUIDv4)[]", "RT.array(RT.intersection(TF.email(), TF.uuidv4()))", "`TF.Email` and `TF.UUIDv4`" + writeOnce},
	{"Record<string, TF.Email> & Record<string, TF.UUIDv4>", "", "`TF.Email` and `TF.UUIDv4`" + writeOnce},

	{"TF.Number<{min: 5} & {min: 6}>", "", "`TF.Number` has two values for one param. Write it once"},
	{"TF.Number<never>", "", "`TF.Number` has two values for one param"},
	{"{a?: TF.Number<{min: 5} & {min: 6}>}", "", "`a`: `TF.Number` has two values for one param"},
	{"TF.Number<{min: 5} & {min: 6}>[]", "", "`TF.Number` has two values for one param"},
	{"TF.BigInt<{min: 1n} & {min: 5n}>", "", "`TF.BigInt` has two values for one param"},
	{"TF.String<{maxLength: 3} & {maxLength: 5}>", "", "`TF.String` has two values for one param"},
	{"TF.String<{pattern: {source: '^a'; flags: ''; mockSamples: ['a']}} & {pattern: {source: '^b'; flags: ''; mockSamples: ['b']}}>", "", "`TF.String` has two values for `pattern`"},
	{"TF.String<{allowedValues: {val: ['a']}} & {allowedValues: {val: ['b']}}>", "", "`TF.String` has two values for `allowedValues`"},
	{"TF.Email<{maxLength: 20} & {maxLength: 30}>", "", "`TF.Email` has two values for one param"},
	{"TF.Url<{maxLength: 5} & {maxLength: 6}>", "", "`TF.Url` has two values for one param"},
	{"TF.Date<{min: 'now'} & {min: 'now+P1D'}>", "", "`TF.Date` has two values for one param"},
	{"TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ISO'}} & {date: {format: 'MM-DD'}}>", "", "`TF.StringDateTime` has two values for `date`"},
	{"TFT.PlainDate<{min: '2020-01-01'} & {min: '2021-01-01'}>", "", "`TFT.PlainDate` has two values for one param"},
	{"TF.FormattedObject<{a: string}, {minProperties: 1} & {minProperties: 2}>", "", "`TF.FormattedObject` has two values for one param"},
}

// Limits that are no numbers are TypeScript errors, they must not crash the build.
func TestFormatLimits_ObjectAsBothSpellingsDoesNotPanic(t *testing.T) {
	scanJoin(t, "export const _ = createValidateFn<TF.Number<{min: {a: 1}; minimum: {a: 1}}>>();\n")
}

var acceptedJoins = []limitCase{
	{"TF.Number<{max: 5; maximum: 5}>", "TF.number({max: 5, maximum: 5})", ""},
	{"([TF.UUIDv4] | [TF.UUIDv7]) & [TF.UUIDv4]", "", ""},
	{"TF.UUIDv4 & TF.UUIDv4", "RT.intersection(TF.uuidv4(), TF.uuidv4())", ""},
	{"{a: TF.UUIDv4} & {a: TF.UUIDv4}", "RT.intersection(RT.object({a: TF.uuidv4()}), RT.object({a: TF.uuidv4()}))", ""},
	{"{a: TF.Email} & {a: string}", "RT.intersection(RT.object({a: TF.email()}), RT.object({a: TF.string()}))", ""},
	{"TF.String<{maxLength: 5}> & {__brand: 'x'}", "", ""},
	{"(TF.Email | number) & TF.Email", "", ""},
	{"TF.Number<{min: 5}> & TF.Number<{min: 5}>", "RT.intersection(TF.number({min: 5}), TF.number({min: 5}))", ""},
	{"TF.Number<{min: 1}> & TF.Number<{max: 5}>", "RT.intersection(TF.number({min: 1}), TF.number({max: 5}))", ""},
	{"[TF.Number<{min: 1}>] & [TF.Number<{max: 5}>]", "", ""},
	{"{a: TF.Number<{min: 1}>} & {a: TF.Number<{max: 5}>}", "RT.intersection(RT.object({a: TF.number({min: 1})}), RT.object({a: TF.number({max: 5})}))", ""},
	{"TF.Number<{min: 5} & {max: 6}>", "", ""},
	{"TF.BigInt<{min: 1n}> & TF.BigInt<{max: 5n}>", "", ""},
	{"TF.Date<{min: '2020-01-01T00:00:00'}> & TF.Date<{max: '2021-01-01T00:00:00'}>", "", ""},
	{"TF.StringDate<{format: 'ISO'; min: '2020-01-01'}> & TF.StringDate<{format: 'ISO'; max: '2021-01-01'}>", "", ""},
	{"TFT.PlainDate<{min: '2020-01-01'}> & TFT.PlainDate<{max: '2021-01-01'}>", "", ""},
	{"TF.Url & TF.Url<{maxLength: 20}>", "", ""},
	{"TF.FormattedArray<string[], {contains: string; maxItems: 2}>", "RT.array(TF.string(), {contains: TF.string(), maxItems: 2})", ""},
	{"TF.FormattedArray<string[], {contains: 'a'}> & TF.FormattedArray<string[], {contains: 'b'}>", "", ""},
	{"TF.FormattedArray<string[], {minItems: 1}> & TF.FormattedArray<string[], {maxItems: 4}>", "", ""},
	{"TF.FormattedSet<Set<string>, {minItems: 1}> & TF.FormattedSet<Set<string>, {maxItems: 4}>", "", ""},
	{"TF.FormattedMap<Map<string, string>, {minItems: 1}> & TF.FormattedMap<Map<string, string>, {maxItems: 4}>", "", ""},
	{"TF.FormattedObject<{a: string}, {minProperties: 1}> & TF.FormattedObject<{b: string}, {maxProperties: 4}>", "", ""},
}

func scanJoin(t *testing.T, source string) (sites []protocol.Site, messages []string) {
	t.Helper()
	session := setupInline(t, map[string]string{"a.ts": `import {createValidateFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
` + source})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true, IncludeRunTypes: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	for _, diag := range response.Diagnostics {
		if diag.Code == diagnostics.CodeFMTInvalidParams {
			messages = append(messages, strings.Join(diag.Args, " "))
		}
	}
	return response.Sites, messages
}

func requireOneMessage(t *testing.T, source, prefix string) {
	t.Helper()
	if _, messages := scanJoin(t, source); len(messages) != 1 || !strings.HasPrefix(messages[0], prefix) {
		t.Errorf("want one message starting with %q, got %q", prefix, messages)
	}
}

func TestRefusedFormat_GetRunTypeIdReportsIt(t *testing.T) {
	requireOneMessage(t, "getRunTypeId<{a: TF.Number<{min: 5} & {min: 6}>}>();\n", "`a`: `TF.Number` has two values")
}

func TestRefusedFormat_GetRunTypeIdReportsIt_Reflect(t *testing.T) {
	requireOneMessage(t, "declare const value: {a: TF.Number<{min: 5} & {min: 6}>};\ngetRunTypeId(value);\n", "`a`: `TF.Number` has two values")
}

func TestRefusedFormat_EveryFactoryReportsIt(t *testing.T) {
	for _, factory := range []string{"createValidateFn", "createJsonEncoderFn", "createMockDataFn"} {
		for _, argument := range []string{"<TF.Email & TF.String<{maxLength: 20}>>()", "(RT.intersection(TF.email(), TF.string({maxLength: 20})))"} {
			t.Run(factory+argument, func(t *testing.T) {
				requireOneMessage(t, "export const _ = "+factory+argument+";\n", "`TF.Email` and `TF.String`")
			})
		}
	}
}

// A refused format in one call hides no wrong limit in another.
const refusedBesideLimits = `type Limits = {n: TF.Number<{min: 5; max: 0}>};
export const refused = createValidateFn<TF.Email & TF.UUIDv4>();
`

func requireBothMistakes(t *testing.T, call string) {
	t.Helper()
	_, messages := scanJoin(t, refusedBesideLimits+call)
	if len(messages) != 2 || !strings.HasPrefix(messages[0], "`TF.Email` and `TF.UUIDv4`") || !strings.HasPrefix(messages[1], "NumberFormat: no value fits") {
		t.Errorf("want the refused format, then the wrong limit, got %q", messages)
	}
}

func TestRefusedFormat_GetRunTypeIdReportsTheWrongLimitToo(t *testing.T) {
	requireBothMistakes(t, "getRunTypeId<Limits>();\n")
}

func TestRefusedFormat_GetRunTypeIdReportsTheWrongLimitToo_Reflect(t *testing.T) {
	requireBothMistakes(t, "declare const value: Limits;\ngetRunTypeId(value);\n")
}

func TestRefusedFormat_JsonEncoderReportsTheWrongLimitToo(t *testing.T) {
	requireBothMistakes(t, "createJsonEncoderFn<Limits>();\n")
}

// A refused type keeps one id per message, away from every type that builds.
func TestRefusedFormat_HasItsOwnID(t *testing.T) {
	sites, _ := scanJoin(t, `export const all = [
	getRunTypeId<TF.Email & TF.UUIDv4>(),
	getRunTypeId(RT.intersection(TF.email(), TF.uuidv4())),
	getRunTypeId<TF.Email>(),
	getRunTypeId<TF.Number<{min: 5} & {min: 6}>>(),
	getRunTypeId<TF.Number>(),
];
`)
	if len(sites) != 5 {
		t.Fatalf("want 5 sites, got %d", len(sites))
	}
	if sites[0].ID != sites[1].ID {
		t.Errorf("the type and the builder must share an id, got %s and %s", sites[0].ID, sites[1].ID)
	}
	if sites[0].ID == sites[2].ID || sites[3].ID == sites[4].ID {
		t.Errorf("a refused type must not share the id of one that builds: %+v", sites)
	}
}
