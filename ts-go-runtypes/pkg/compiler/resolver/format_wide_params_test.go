package resolver_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

const oneExact = ". Write one exact value or leave it out"

var refusedWide = []limitCase{
	{"TF.Number<{min: number; max: 3}>", "TF.number({min: 0 as number, max: 3})", "`TF.Number`: `min` is `number`" + oneExact},
	{"TF.Number<{max: 1 | 2}>", "TF.number({max: 1 as 1 | 2})", "`TF.Number`: `max` is `1 | 2`" + oneExact},
	{"TF.Number<{min: number; max: 1 | 2}>", "", "`TF.Number`: `min` is `number`, `max` is `1 | 2`" + oneExact},
	{"TF.Number<{integer: boolean}>", "TF.number({integer: true as boolean})", "`integer` is `boolean`"},
	{"TF.Number<{multipleOf: number}>", "", "`multipleOf` is `number`"},
	{"TF.Number<{max?: 5}>", "", "`max` is `5 | undefined`"},
	{"TF.Number<{max: null}>", "", "`max` is `null`"},
	{"TF.Number<any>", "", "`TF.Number`: the params object is `any`"},
	{"TF.Number<{min: 1} | {max: 3}>", "", "the params object is `{ min: 1; } | { max: 3; }`"},
	{"TF.Number<TF.NumberParams>", "", "`min` is `number | undefined`"},
	{"AtMost<number>", "", "`TF.Number`: `max` is `number`"},
	{"AtMost<Level>", "", "`max` is `Level`"},
	{"TF.BigInt<{min: bigint}>", "TF.bigInt({min: 1n as bigint})", "`TF.BigInt`: `min` is `bigint`"},
	{"TF.String<{maxLength: number}>", "TF.string({maxLength: 5 as number})", "`TF.String`: `maxLength` is `number`"},
	{"TF.String<{length: number}>", "", "`length` is `number`"},
	{"TF.String<{allowedValues: {val: string[]}}>", "", "`allowedValues.val` is `string[]`"},
	{"TF.String<{allowedValues: {val: readonly string[]}}>", "", "`allowedValues.val` is `readonly string[]`"},
	{"TF.String<{allowedValues: {val: ['a', string]}}>", "", "`allowedValues.val[1]` is `string`"},
	{"TF.String<{allowedValues: {val: ['a', ...'b'[]]}}>", "", "`allowedValues.val` is `[\"a\", ...\"b\"[]]`"},
	{"TF.String<{allowedValues: {val: ['a', 'b'?]}}>", "", "`allowedValues.val` is `[\"a\", (\"b\" | undefined)?]`"},
	{"TF.String<{allowedChars: {val: string}}>", "", "`allowedChars.val` is `string`"},
	{"TF.String<{allowedChars: {val: 'ab'; ignoreCase: boolean}}>", "", "`allowedChars.ignoreCase` is `boolean`"},
	{"TF.String<{mockSamples: string[]}>", "", "`mockSamples` is `string[]`"},
	{"TF.String<{pattern: {source: '^a$'; flags: string; mockSamples: ['a']}}>", "TF.string({pattern: {source: '^a$', flags: '' as string, mockSamples: ['a']}})", "`TF.String`: `pattern.flags` is `string`" + oneExact},
	{"TF.String<{pattern: {source: '^a$'; flags?: 'i'; mockSamples: ['a']}}>", "", "`pattern.flags` is `\"i\" | undefined`"},
	{"TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: string[]}}>", "", "`pattern.mockSamples` is `string[]`"},
	{"TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: ['a', string]}}>", "", "`pattern.mockSamples[1]` is `string`"},
	{"TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: ['a']; message: string}}>", "", "`pattern.message` is `string`"},
	{"TF.String<{pattern: {source: '^a$'; flags: ''; mockSamples: ['a']; unsafePattern: boolean}}>", "", "`pattern.unsafePattern` is `boolean`"},
	{"TypeFormat<string, 'email', {localPart: {pattern: {source: '^a$'; flags: string; mockSamples: ['a']}}}>", "", "`localPart.pattern.flags` is `string`"},
	{"TypeFormat<string, 'stringFormat', {pattern?: {source: '^a$'; flags: ''; mockSamples: ['a']}}>", "", "`pattern` is `"},
	{"TF.Email<{maxLength: number}>", "TF.email({maxLength: 20 as number})", "`TF.Email`: `maxLength` is `number`"},
	{"TF.StringDate<{format: 'ISO'; min: string}>", "", "`TF.StringDate`: `min` is `string`"},
	{"TF.Date<{min: string}>", "TF.date({min: 'now' as string})", "`TF.Date`: `min` is `string`"},
	{"TFT.PlainDate<{min: string}>", "", "`TFT.PlainDate`: `min` is `string`"},
	{"TFT.PlainDate<{min: string; max: '2020-01-01'}>", "", "`min` is `string`"},
	{"TFT.PlainDate<{min: '2020-01-01' | '2021-01-01'}>", "", "`min` is `\"2020-01-01\" | \"2021-01-01\"`"},
	{"TFT.PlainDate<{min: any}>", "", "`min` is `any`"},
	{"TFT.PlainDate<{min: `2020-01-0${number}`; lt: `2020-01-0${number}`}>", "", "`min` is ``2020-01-0${number}``"},
	{"TF.FormattedArray<string[], {minItems: number}>", "RT.array(TF.string(), {minItems: 1 as number})", "`TF.FormattedArray`: `minItems` is `number`"},
	{"TF.FormattedSet<Set<string>, {maxItems: number}>", "RT.set(TF.string(), {maxItems: 1 as number})", "`TF.FormattedSet`: `maxItems` is `number`"},
	{"TF.FormattedMap<Map<string, string>, {maxItems: number}>", "", "`TF.FormattedMap`: `maxItems` is `number`"},
	{"TF.FormattedObject<{a: string}, {minProperties: number}>", "RT.object({a: TF.string()}, {minProperties: 1 as number})", "`TF.FormattedObject`: `minProperties` is `number`"},
	{"TF.FormattedArray<string[], {contains: string; maxContains: number}>", "RT.array(TF.string(), {contains: TF.string(), maxContains: 3 as number})", "`maxContains` is `number`" + oneExact},
	{"TF.FormattedArray<string[], {contains: string; minContains: 1 | 2; maxContains: number}>", "", "`minContains` is `1 | 2`, `maxContains` is `number`"},
	{"TF.FormattedArray<string[], {contains: string; maxContains?: 3}>", "", "`maxContains` is `3 | undefined`"},
	{"TF.FormattedArray<string[], {contains: string; minContains?: 3}>", "", "`minContains` is `3 | undefined`"},
	{"TF.FormattedSet<Set<string>, {contains: string; maxContains: number}>", "", "`maxContains` is `number`"},
	{"TF.FormattedSet<Set<string>, {minItems: 1; contains: string; maxContains: number}>", "RT.set(TF.string(), {minItems: 1, contains: TF.string(), maxContains: 3 as number})", "`maxContains` is `number`"},
	{"TF.FormattedMap<Map<string, string>, {minItems: number; contains: [string, string]; maxContains: number}>", "", "`minItems` is `number`"},
	{"TF.FormattedObject<{a: string}, {patternProperties: Record<string, number>}>", "", "a key of `patternProperties` is `string`" + oneExact},
	{"TF.FormattedObject<{a: string}, {patternProperties: Record<`^${string}`, number>}>", "", "a key of `patternProperties` is ``^${string}``"},
	{"{a?: TF.Number<{max: number}>}", "RT.object({a: RT.optional(TF.number({max: 3 as number}))})", "`a`: `TF.Number`: `max` is `number`"},
	{"TF.Number<{max: number}>[]", "RT.array(TF.number({max: 3 as number}))", "`max` is `number`"},
	{"TF.Number<{max: number}> | string", "", "`max` is `number`"},
	{"TF.Number<{min: 1}> & TF.Number<{max: number}>", "", "`max` is `number`"},
	{"{a: TF.Number<{max: number}>} & {b: string}", "", "`max` is `number`"},
	{"Partial<TF.FormattedObject<{a: string}, {minProperties: number}>>", "", "`minProperties` is `number`"},
}

var acceptedWide = []limitCase{
	{"TF.Number<{max: Level.High}>", "", ""},
	{"AtMost<3>", "", ""},
	{"AtMost<Level.High>", "", ""},
	{"AtMost<undefined>", "", ""},
	{"TF.Number<{min: undefined}>", "TF.number({min: undefined})", ""},
	{"TF.BigInt<{min: undefined}>", "", ""},
	{"TF.String<{maxLength: undefined; generator: undefined; pattern: undefined}>", "", ""},
	{"TFT.PlainDate<{min: undefined}>", "", ""},
	{"TF.StringDate<{format: 'ISO'; min: undefined}>", "", ""},
	{"TF.FormattedArray<string[], {contains: string; minContains: undefined; maxContains: undefined}>", "", ""},
	{"TF.FormattedObject<{a: string}, {patternProperties: {'^b': number}}>", "", ""},
	{"FormatBrand<'own', {limit: number; list: string[]; either: 1 | 2}> & string", "", ""},
	{"TF.String<{allowedValues: {val: readonly ['a', 'b']}}>", "TF.string({allowedValues: {val: ['a', 'b']}})", ""},
	{"[TF.UUID, TF.UUIDv7, TF.IP, TF.Domain, TF.Hostname, TF.CreditCard, TF.StringUrl, TF.Url, TF.Int8, TF.Positive, TF.DateFuture, TF.EmailStrict]", "", ""},
	{"TF.String<{pattern: typeof slug}>", "TF.string({pattern: slug})", ""},
	{"TF.String<{pattern: typeof unlabelled}>", "TF.string({pattern: unlabelled})", ""},
	{"TF.String<{pattern: typeof unsafeOne}>", "TF.string({pattern: unsafeOne})", ""},
	{"TF.String<{pattern: {source: '^a$'}}>", "TF.string({pattern: {source: '^a$'}})", ""},
	{"TF.String<{pattern: {source: '^a$'; flags: undefined; mockSamples: undefined; message: undefined}}>", "", ""},
	{"[TF.Alpha, TF.AlphaNumeric, TF.Numeric, TF.Lowercase, TF.EmailParts, TF.DomainParts]", "TF.string({pattern: /^[ab]+$/i})", ""},
}

func TestWideParam_GetRunTypeIdReportsIt(t *testing.T) {
	requireOneMessage(t, "getRunTypeId<{a: TF.Number<{max: number}>}>();\n", "`a`: `TF.Number`: `max` is `number`")
}

func TestWideParam_GetRunTypeIdReportsIt_Reflect(t *testing.T) {
	requireOneMessage(t, "declare const value: {a: TF.Number<{max: number}>};\ngetRunTypeId(value);\n", "`a`: `TF.Number`: `max` is `number`")
}

func TestWideParam_EveryFactoryReportsIt(t *testing.T) {
	for _, factory := range []string{"createValidateFn", "createJsonEncoderFn", "createMockDataFn"} {
		for _, argument := range []string{"<TF.Number<{max: number}>>()", "(TF.number({max: wide}))", "(TF.number({...loose, min: 1}))"} {
			t.Run(factory+argument, func(t *testing.T) {
				requireOneMessage(t, "const wide: number = 3;\nconst loose = {max: 3};\nexport const _ = "+factory+argument+";\n", "`TF.Number`: `max` is `number`")
			})
		}
	}
}

func codesUnder(t *testing.T, op, body string) []string {
	t.Helper()
	session := setupInline(t, map[string]string{"a.ts": `import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
declare const opts: {max: number};
const narrowed = {max: 3} as {max: number};
declare const loose: number;
declare const strategy: {strategy: 'clone'};
` + body})
	response := session.Dispatch(protocol.Request{Op: op, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	return codesOf(response)
}

// The literal rule already names the mistake, so the format adds no second message.
func TestWideParam_LiteralRuleMessageIsTheOnlyOne(t *testing.T) {
	for _, op := range []string{protocol.OpScanFiles, protocol.OpDump} {
		for body, want := range map[string]string{
			"createValidateFn(TF.number(opts));":                                                                     diagnostics.CodeCompTimeArgsNonLiteral,
			"const model = TF.number(opts);\ncreateValidateFn(model);":                                               diagnostics.CodeCompTimeArgsNonLiteral,
			"createValidateFn(RT.object({a: TF.number({max: loose})}));":                                             diagnostics.CodeCompTimeArgsNonLiteral,
			"const model = TF.number(opts);\nconst user = RT.object({a: model});\ncreateValidateFn(user);":           diagnostics.CodeCompTimeArgsNonLiteral,
			"createValidateFn(RT.array(TF.string(), {minItems: loose, contains: TF.string(), maxContains: loose}));": diagnostics.CodeCompTimeArgsNonLiteral,
			"createValidateFn(TF.number(narrowed));":                                                                 diagnostics.CodeCompTimeArgsWidenedConst,
		} {
			t.Run(op+body, func(t *testing.T) {
				if codes := codesUnder(t, op, body); !slices.Equal(codes, []string{want}) {
					t.Errorf("want only %s, got %v", want, codes)
				}
			})
		}
	}
}

// One explained mistake must not hide another one with the same text.
func TestWideParam_BesideALiteralMistakeStillReported(t *testing.T) {
	want := []string{diagnostics.CodeCompTimeArgsNonLiteral, diagnostics.CodeFMTInvalidParams}
	for _, body := range []string{
		"createValidateFn(TF.number(opts));\ncreateValidateFn<TF.String<{maxLength: number}>>();",
		"createValidateFn(TF.number(opts));\ncreateValidateFn<TF.Number<{max: number}>>();",
		"const model = TF.number(opts);\ncreateValidateFn(model);\ndeclare const other: TF.Number<{max: number}>;\ncreateValidateFn(other);",
		"createJsonEncoderFn<TF.Number<{max: number}>>(undefined, strategy);",
	} {
		if codes := codesUnder(t, protocol.OpScanFiles, body); !slices.Equal(codes, want) {
			t.Errorf("%s: want %v, got %v", body, want, codes)
		}
	}
}

// A generic function type keeps its site, so its param is read with no value yet.
func TestWideParam_GenericIsCheckedWhereItsValueIsKnown(t *testing.T) {
	for _, param := range []string{"P", "P | undefined"} {
		body := "createValidateFn<{run: <P extends number>(x: TF.Number<{max: " + param + "}>) => void}>();"
		if codes := codesUnder(t, protocol.OpScanFiles, body); slices.Contains(codes, diagnostics.CodeFMTInvalidParams) {
			t.Errorf("%s: %v", param, codes)
		}
	}
}

func TestWideParam_MemberOfATypeParameterIsReported(t *testing.T) {
	codes := codesUnder(t, protocol.OpScanFiles, "export function f<O extends {max: number}>() { return createValidateFn<TF.Number<{max: O['max']}>>(); }")
	if !slices.Contains(codes, diagnostics.CodeFMTInvalidParams) {
		t.Errorf("got %v", codes)
	}
}

// The id must be the one of the format without the param, so a helper type has a way to say "no limit".
func TestUndefinedParam_IsLeftOut(t *testing.T) {
	sites, _ := scanJoin(t, `getRunTypeId<TF.Number<{min: 1; max: undefined}>>();
getRunTypeId<TF.Number<{min: 1}>>();
getRunTypeId<TF.FormattedArray<string[], {contains: string; minContains: undefined; maxContains: undefined}>>();
getRunTypeId<TF.FormattedArray<string[], {contains: string}>>();
`)
	if sites[0].ID != sites[1].ID || sites[2].ID != sites[3].ID {
		t.Errorf("ids differ: %v", sites)
	}
}

func TestUndefinedParam_IsLeftOut_Reflect(t *testing.T) {
	sites, _ := scanJoin(t, `declare const open: TF.Number<{min: 1; max: undefined}>;
declare const plain: TF.Number<{min: 1}>;
getRunTypeId(open);
getRunTypeId(plain);
`)
	if sites[0].ID != sites[1].ID {
		t.Errorf("ids differ: %v", sites)
	}
}

func TestWideParam_GenerateReportsItOnce(t *testing.T) {
	for body, want := range map[string]string{
		"createValidateFn<TF.Number<{max: number}>>();":                                                diagnostics.CodeFMTInvalidParams,
		"declare const opts: {max: number};\nconst model = TF.number(opts);\ncreateValidateFn(model);": diagnostics.CodeCompTimeArgsNonLiteral,
	} {
		genDir := t.TempDir()
		session := setupInlineWith(t, map[string]string{"a.ts": "import {createValidateFn} from '@mionjs/run-types';\nimport * as TF from '@mionjs/run-types/formats';\n" + body},
			func(_ *program.Options, resolverOpts *resolver.Options) { resolverOpts.GenDir = genDir })
		response := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
		if response.Error != "" {
			t.Fatal(response.Error)
		}
		if codes := codesOf(response); !slices.Equal(codes, []string{want}) {
			t.Errorf("%s: want only %s, got %v", body, want, codes)
		}
	}
}

func TestPatternFields_AreReadWhole(t *testing.T) {
	session := setupInline(t, map[string]string{"a.ts": `import {createValidateFn, registerFormatPattern} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
const slug = registerFormatPattern({source: '^[a-z]+$', flags: 'i', mockSamples: ['abc'], message: 'a slug', unsafePattern: true});
createValidateFn<TF.String<{pattern: typeof slug}>>();
`})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
	want := map[string]any{"source": "^[a-z]+$", "flags": "i", "mockSamples": []any{"abc"}, "message": "a slug", "unsafePattern": true}
	for _, node := range response.RunTypes {
		if node.FormatAnnotation != nil {
			if !reflect.DeepEqual(node.FormatAnnotation.Params["pattern"], want) {
				t.Errorf("got %v", node.FormatAnnotation.Params)
			}
			return
		}
	}
	t.Fatal("no format found")
}

func TestShipsFormat_KnowsEveryRegisteredFormat(t *testing.T) {
	for _, emitter := range formats.Registered() {
		if !schemadoc.ShipsFormat(&reflection.FormatAnnotation{Name: emitter.Name()}) {
			t.Errorf("%s is ours", emitter.Name())
		}
	}
	if schemadoc.ShipsFormat(&reflection.FormatAnnotation{Name: "mine"}) {
		t.Error("a user's format is not ours")
	}
}

func TestPatternSamples_AListAsConstIsUsed(t *testing.T) {
	for _, call := range []string{
		"createValidateFn<TF.String<{pattern: typeof letters}>>()",
		"createValidateFn(TF.string({pattern: letters}))",
		"createValidateFn(TF.string({pattern: {source: '^[ab]+$', flags: '', mockSamples: SAMPLES}}))",
		"createValidateFn(TF.string({maxLength: 5, mockSamples: SAMPLES}))",
	} {
		session := setupInline(t, map[string]string{"a.ts": `import {createValidateFn, registerFormatPattern} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
const SAMPLES = ['a', 'b'] as const;
export const letters = registerFormatPattern({source: '^[ab]+$', mockSamples: SAMPLES});
` + call})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true, IncludeRtDiagnostics: true})
		if len(response.Diagnostics) != 0 {
			t.Errorf("%s: %+v", call, response.Diagnostics)
		}
		found := false
		for _, node := range response.RunTypes {
			if node.FormatAnnotation != nil {
				samples := node.FormatAnnotation.Params["mockSamples"]
				if pattern, ok := node.FormatAnnotation.Params["pattern"].(map[string]any); ok {
					samples = pattern["mockSamples"]
				}
				found = reflect.DeepEqual(samples, []any{"a", "b"})
			}
		}
		if !found {
			t.Errorf("%s: the samples are not used", call)
		}
	}
}
