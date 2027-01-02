package resolver_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

const noEntry = ": no entry can match `contains`, so no value passes. Write a type an entry can have, or `minContains: 0`"

var refusedContains = []limitCase{
	{"TF.FormattedArray<string[], {contains: number}>", "RT.array(TF.string(), {contains: TF.number()})", "FormattedArray" + noEntry},
	{"TF.FormattedSet<Set<string>, {contains: number}>", "RT.set(TF.string(), {contains: TF.number()})", "FormattedSet" + noEntry},
	{"TF.FormattedMap<Map<string, number>, {contains: [string, string]}>", "RT.map(TF.string(), TF.number(), {contains: RT.tuple({required: [TF.string(), TF.string()]})})", "FormattedMap" + noEntry},
	{"TF.FormattedMap<Map<string, number>, {contains: [number, number]}>", "", noEntry},
	{"TF.FormattedMap<ReadonlyMap<string, number>, {contains: [unknown, string]}>", "", noEntry},
	{"TF.FormattedSet<ReadonlySet<string>, {contains: number}>", "", noEntry},
	{"TF.FormattedArray<readonly string[], {contains: number}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: number; minContains: 2}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: number | boolean}>", "", noEntry},
	{"TF.FormattedArray<(string | number)[], {contains: boolean}>", "", noEntry},
	{"TF.FormattedArray<number[], {contains: bigint}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: null}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: undefined}>", "", noEntry},
	{"TF.FormattedArray<void[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<'a'[], {contains: 1}>", "", noEntry},
	{"TF.FormattedArray<Level[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<`a${number}`[], {contains: number}>", "", noEntry},
	{"TF.FormattedArray<TF.Email[], {contains: number}>", "", noEntry},
	{"TF.FormattedArray<{a?: string}[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<string[][], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<Date[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: Date}>", "", noEntry},
	{"TF.FormattedArray<Map<string, string>[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<TFT.PlainDate[], {contains: string}>", "", noEntry},
	{"TF.FormattedArray<[string, number], {contains: boolean}>", "", noEntry},
	{"TF.FormattedArray<[string?], {contains: number}>", "", noEntry},
	{"TF.FormattedArray<string[], {contains: string}> & TF.FormattedArray<string[], {contains: number}>", "", noEntry},
	{"{a?: TF.FormattedArray<string[], {contains: number}>}", "", noEntry},
	{"TF.FormattedArray<string[], {contains: number}> | string", "", noEntry},
	// One mistake, one message.
	{"TF.FormattedArray<string[], {contains: number; maxContains: 0}>", "", "`maxContains: 0` is less than `minContains`"},
	{"TF.FormattedArray<string[], {contains: {(): void; a: 1}}>", "", "`contains` names a type that is not data"},
}

var acceptedContains = []limitCase{
	{"TF.FormattedArray<string[], {contains: number; minContains: 0}>", "RT.array(TF.string(), {contains: TF.number(), minContains: 0})", ""},
	{"TF.FormattedArray<string[], {contains: number; minContains: 0; maxContains: 0}>", "", ""},
	{"TF.FormattedArray<unknown[], {contains: number}>", "", ""},
	{"TF.FormattedArray<any[], {contains: number}>", "", ""},
	{"TF.FormattedArray<string[], {contains: unknown}>", "", ""},
	{"TF.FormattedArray<string[], {contains: {}}>", "", ""},
	{"TF.FormattedArray<{}[], {contains: string}>", "", ""},
	{"TF.FormattedArray<object[], {contains: string}>", "", ""},
	{"TF.FormattedArray<(string | number)[], {contains: number}>", "RT.array(RT.union([TF.string(), TF.number()]), {contains: TF.number()})", ""},
	{"TF.FormattedArray<string[], {contains: number | string}>", "", ""},
	{"TF.FormattedArray<(string | undefined)[], {contains: undefined}>", "", ""},
	{"TF.FormattedArray<[string?], {contains: undefined}>", "", ""},
	{"TF.FormattedArray<[string, number?], {contains: number}>", "", ""},
	{"TF.FormattedArray<[string, ...boolean[]], {contains: number}>", "", ""},
	{"TF.FormattedArray<[string, number], {contains: number; minContains: 2}>", "", ""},
	{"TF.FormattedArray<'a'[], {contains: 'b'}>", "", ""},
	{"TF.FormattedArray<true[], {contains: false}>", "", ""},
	{"TF.FormattedArray<Level[], {contains: Level.High}>", "", ""},
	{"TF.FormattedArray<`a${number}`[], {contains: `b${number}`}>", "", ""},
	{"TF.FormattedArray<TF.Email[], {contains: TF.UUID}>", "RT.array(TF.email(), {contains: TF.uuid()})", ""},
	{"TF.FormattedArray<{a: string}[], {contains: {a: number}}>", "", ""},
	{"TF.FormattedArray<Date[], {contains: {a: string}}>", "", ""},
	{"TF.FormattedSet<Set<1 | 2>, {contains: 1; minContains: 2}>", "", ""},
	{"TF.FormattedMap<Map<string, number>, {contains: [string, unknown]}>", "", ""},
	{"TF.FormattedMap<Map<string, number>, {contains: ['x', number]; minContains: 2}>", "", ""},
	{"TF.FormattedMap<Map<string, number>, {contains: [string, number] | [string, string]}>", "", ""},
}

const ownContainsTypes = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, createParseFn, getRunTypeId, getRunType, createStandardSchema, createJsonSchemaFn, overrideValidate} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as TF from '@mionjs/run-types/formats';
type Own = {own: string};
overrideValidate<Own>((value): value is Own => typeof value === 'number');
type OwnText = TF.String<{maxLength: 77}>;
overrideValidate<OwnText>((value): value is OwnText => true);
type OwnPair = [string, string, 'own'?];
overrideValidate<OwnPair>((value): value is OwnPair => true);
type OwnList = TF.FormattedArray<string[], {contains: number; maxItems: 33}>;
overrideValidate<OwnList>((value): value is OwnList => true);
type OwnSet = TF.FormattedSet<Set<string>, {contains: number; maxItems: 33}>;
overrideValidate<OwnSet>((value): value is OwnSet => true);
type OwnMap = TF.FormattedMap<Map<string, number>, {contains: [string, string]; maxItems: 33}>;
overrideValidate<OwnMap>((value): value is OwnMap => true);
`

// A validator of the user's own may take any value, so the rule cannot be judged.
var overriddenContains = []string{
	"OwnList", "OwnSet", "OwnMap",
	"TF.FormattedArray<OwnText[], {contains: number}>",
	"TF.FormattedArray<Own[], {contains: string}>",
	"TF.FormattedSet<Set<OwnText>, {contains: number}>",
	"TF.FormattedMap<Map<OwnText, number>, {contains: [number, number]}>",
	"TF.FormattedMap<Map<string, OwnText>, {contains: [string, number]}>",
	"TF.FormattedArray<string[], {contains: Own}>",
	"TF.FormattedArray<number[], {contains: OwnText}>",
	"TF.FormattedMap<Map<string, number>, {contains: [OwnText, number]}>",
	"TF.FormattedMap<Map<string, number>, {contains: [string, OwnText]}>",
	"TF.FormattedArray<(string | Own)[], {contains: number}>",
	"TF.FormattedArray<string[], {contains: number | Own}>",
	"TF.FormattedArray<[string, OwnText], {contains: number}>",
}

func requireOverriddenBuilds(t *testing.T, call func(typeText string) string) {
	t.Helper()
	for _, typeText := range overriddenContains {
		if diags := scanForFormatParamDiagnostics(t, ownContainsTypes+call(typeText)); len(diags) != 0 {
			t.Errorf("%s must build: %v", typeText, diags[0].Args)
		}
	}
}

func TestContainsEntries_OverrideBuilds_Static(t *testing.T) {
	requireOverriddenBuilds(t, func(typeText string) string {
		return fmt.Sprintf("createValidateFn<%s>();\ngetRunTypeId<%s>();\n", typeText, typeText)
	})
}

func TestContainsEntries_OverrideBuilds_Reflect(t *testing.T) {
	requireOverriddenBuilds(t, func(typeText string) string {
		return fmt.Sprintf("declare const value: %s;\ncreateValidateFn(value);\ngetRunTypeId(value);\n", typeText)
	})
}

func requireEveryCallReportsIt(t *testing.T, call func(factory, clash string) string) {
	t.Helper()
	for _, factory := range []string{"createValidateFn", "createGetValidationErrorsFn", "createMockDataFn", "createJsonEncoderFn", "createJsonDecoderFn", "createParseFn", "getRunTypeId", "getRunType", "createStandardSchema", "createJsonSchemaFn"} {
		diags := scanForFormatParamDiagnostics(t, ownContainsTypes+call(factory, "TF.FormattedArray<string[], {contains: number}>"))
		if len(diags) != 1 || diags[0].Code != diagnostics.CodeFMTInvalidParams || !strings.Contains(diags[0].Args[0], noEntry) {
			t.Errorf("%s: want one message, got %+v", factory, diags)
		}
	}
}

func TestContainsEntries_EveryCallReportsIt_Static(t *testing.T) {
	requireEveryCallReportsIt(t, func(factory, clash string) string { return factory + "<" + clash + ">();\n" })
}

func TestContainsEntries_EveryCallReportsIt_Reflect(t *testing.T) {
	requireEveryCallReportsIt(t, func(factory, clash string) string {
		return "declare const value: " + clash + ";\n" + factory + "(value);\n"
	})
}
