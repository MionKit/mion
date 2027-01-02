package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// limitCase is one type in both spellings: no builder when only the type is tested, no message when it is accepted.
type limitCase struct{ typed, builder, message string }

var refusedLimits = []limitCase{
	{"TF.Number<{min: 5; max: 0}>", "TF.number({min: 5, max: 0})", "NumberFormat: no value fits both `min: 5` and `max: 0`"},
	{"TF.Number<{min: 0; max: -5}>", "TF.number({min: 0, max: -5})", "`min: 0` and `max: -5`"},
	{"TF.Number<{gt: 5; lt: 0}>", "TF.number({gt: 5, lt: 0})", "`gt: 5` and `lt: 0`"},
	{"TF.Number<{gt: 0; lt: 0}>", "TF.number({gt: 0, lt: 0})", "`gt: 0` and `lt: 0`"},
	{"TF.Number<{min: 5; lt: 3}>", "TF.number({min: 5, lt: 3})", "`min: 5` and `lt: 3`"},
	{"TF.Number<{min: 5; lt: 5}>", "TF.number({min: 5, lt: 5})", "`min: 5` and `lt: 5`"},
	{"TF.Number<{gt: 5; max: 5}>", "TF.number({gt: 5, max: 5})", "`gt: 5` and `max: 5`"},
	{"TF.Number<{min: 0; gt: 5; max: 3}>", "TF.number({min: 0, gt: 5, max: 3})", "`gt: 5` and `max: 3`"},
	{"TF.Number<{minimum: 5; maximum: 0}>", "TF.number({minimum: 5, maximum: 0})", "`min: 5` and `max: 0`"},
	{"TF.Number<{gt: 5; lt: 6; integer: true}>", "TF.number({gt: 5, lt: 6, integer: true})", "no whole number fits both `gt: 5` and `lt: 6`"},
	{"TF.Number<{min: -5.8; max: -5.2; integer: true}>", "TF.number({min: -5.8, max: -5.2, integer: true})", "no whole number"},
	{"TF.Number<{min: 11; max: 19; multipleOf: 10}>", "TF.number({min: 11, max: 19, multipleOf: 10})", "no multiple of 10 fits both `min: 11` and `max: 19`"},
	{"TF.Number<{gt: 0; lt: 10; multipleOf: 10}>", "TF.number({gt: 0, lt: 10, multipleOf: 10})", "no multiple of 10"},
	{"TF.Number<{min: 5}> & TF.Number<{max: 0}>", "", "`min: 5` and `max: 0`"},
	{"TF.Positive & TF.Number<{lt: 0}>", "", "`min: 0` and `lt: 0`"},
	{"(TF.Positive | TF.Negative) & TF.Number<{gt: 5}>", "", "`gt: 5` and `max: 0`"},
	{"TF.Number<{min: 5; max: 0}> | string", "RT.union([TF.number({min: 5, max: 0}), TF.string()])", "no value fits"},
	{"{a?: TF.Number<{min: 5; max: 0}>}", "RT.object({a: RT.optional(TF.number({min: 5, max: 0}))})", "no value fits"},
	{"TF.Number<{min: 5; max: 0}>[]", "RT.array(TF.number({min: 5, max: 0}))", "no value fits"},

	{"TF.BigInt<{min: 5n; max: 0n}>", "TF.bigInt({min: 5n, max: 0n})", "BigIntFormat: no value fits both `min: 5n` and `max: 0n`"},
	{"TF.BigInt<{min: 5n; lt: 3n}>", "TF.bigInt({min: 5n, lt: 3n})", "`min: 5n` and `lt: 3n`"},
	{"TF.BigInt<{gt: 5n; lt: 6n}>", "TF.bigInt({gt: 5n, lt: 6n})", "no whole number fits both `gt: 5n` and `lt: 6n`"},
	{"TF.BigInt<{gt: 9007199254740993n; max: 9007199254740993n}>", "TF.bigInt({gt: 9007199254740993n, max: 9007199254740993n})", "no value fits"},
	{"TF.BigInt<{min: 11n; max: 19n; multipleOf: 10n}>", "TF.bigInt({min: 11n, max: 19n, multipleOf: 10n})", "no multiple of 10n"},

	{"TF.String<{maxLength: -1}>", "TF.string({maxLength: -1})", "StringFormat: `maxLength` must be a whole number, 0 or more"},
	{"TF.String<{minLength: -1}>", "TF.string({minLength: -1})", "`minLength` must be"},
	{"TF.String<{maxLength: 2.5}>", "TF.string({maxLength: 2.5})", "`maxLength` must be"},
	{"TF.String<{length: 1.5}>", "TF.string({length: 1.5})", "`length` must be"},
	{"TF.String<{minLength: 5; maxLength: 0}>", "TF.string({minLength: 5, maxLength: 0})", "`maxLength: 0` cannot be less than `minLength: 5`"},
	{"TF.String<{allowedValues: {val: []}}>", "TF.string({allowedValues: {val: []}})", "`allowedValues` is empty"},
	{"TF.String<{allowedChars: {val: ''}}>", "TF.string({allowedChars: {val: ''}})", "`allowedChars` is empty"},
	{"TF.String<{disallowedValues: {val: []; mockSamples: ['a']}}>", "TF.string({disallowedValues: {val: [], mockSamples: ['a']}})", "`disallowedValues` is empty"},
	{"TF.String<{disallowedValues: {val: []}}>", "", "`disallowedValues` is empty"},
	{"TF.String<{disallowedChars: {val: ''; mockSamples: 'a'}}>", "TF.string({disallowedChars: {val: '', mockSamples: 'a'}})", "`disallowedChars` is empty"},
	{"TF.EmailAddress<{minLength: 50; maxLength: 10}>", "TF.emailAddress({minLength: 50, maxLength: 10})", "FormatEmail: `maxLength: 10` cannot be less"},
	{"TF.EmailParts<{maxLength: 9.5}>", "TF.emailParts({maxLength: 9.5})", "FormatEmail: `maxLength` must be"},
	{"TF.Hostname<{minLength: 50; maxLength: 10}>", "TF.hostname({minLength: 50, maxLength: 10})", "FormatDomain: `maxLength: 10` cannot be less"},
	{"TF.DomainParts<{minParts: 5; maxParts: 3}>", "TF.domainParts({minParts: 5, maxParts: 3})", "`maxParts: 3` cannot be less than `minParts: 5`"},
	{"TF.DomainParts<{maxParts: 2.5}>", "TF.domainParts({maxParts: 2.5})", "`maxParts` must be"},
	{"TF.DomainParts<{maxParts: -1}>", "TF.domainParts({maxParts: -1})", "`maxParts` must be"},
	{"TF.DomainParts<{maxParts: 1}>", "TF.domainParts({maxParts: 1})", "`maxParts: 1` cannot be less than `minParts: 2`"},
	{"TF.DomainParts<{maxLength: 253.5}>", "TF.domainParts({maxLength: 253.5})", "`maxLength` must be"},
	{"TF.Email<{maxLength: 6}>", "TF.email({maxLength: 6})", "`maxLength: 6` cannot be less than `minLength: 7`"},
	{"TF.Email<{maxLength: 254.5}>", "TF.email({maxLength: 254.5})", "`maxLength` must be"},
	{"TypeFormat<string, 'email', {localPart: {minLength: 5; maxLength: 3}}>", "", "FormatEmail localPart: `maxLength: 3`"},
	{"TypeFormat<string, 'email', {domain: {maxLength: -1}}>", "", "FormatEmail domain: `maxLength` must be"},
	{"TypeFormat<string, 'domain', {names: {maxLength: -1}; tld: {minLength: 2}}>", "", "FormatDomain names: `maxLength` must be"},
	{"TypeFormat<string, 'domain', {names: {minLength: 1}; tld: {allowedValues: {val: []}}}>", "", "FormatDomain tld: `allowedValues` is empty"},
	{"TF.StringUrl<{maxLength: -1}>", "TF.stringUrl({maxLength: -1})", "FormatUrl: `maxLength` must be"},
	{"TF.Url<{maxLength: -1}>", "TF.url({maxLength: -1})", "Url: `maxLength` must be"},

	{"TF.FormattedArray<string[], {maxItems: -1}>", "RT.array(TF.string(), {maxItems: -1})", "FormattedArray: `maxItems` must be"},
	{"TF.FormattedArray<string[], {minItems: 1.5}>", "RT.array(TF.string(), {minItems: 1.5})", "`minItems` must be"},
	{"TF.FormattedArray<string[], {contains: string; minContains: -1}>", "RT.array(TF.string(), {contains: TF.string(), minContains: -1})", "`minContains` must be"},
	{"TF.FormattedArray<string[], {contains: string; maxContains: -1}>", "RT.array(TF.string(), {contains: TF.string(), maxContains: -1})", "`maxContains` must be"},
	{"TF.FormattedArray<string[], {contains: string; maxContains: 1.5}>", "RT.array(TF.string(), {contains: TF.string(), maxContains: 1.5})", "`maxContains` must be"},
	{"TF.FormattedArray<string[], {contains: string; minContains: 1.5; maxContains: 1}>", "RT.array(TF.string(), {contains: TF.string(), minContains: 1.5, maxContains: 1})", "`minContains` must be"},
	{"TF.FormattedArray<string[], {contains: string; maxItems: -1}>", "RT.array(TF.string(), {contains: TF.string(), maxItems: -1})", "`maxItems` must be"},
	{"TF.FormattedArray<string[], {contains: string; maxContains: 0}>", "RT.array(TF.string(), {contains: TF.string(), maxContains: 0})", "`maxContains: 0` is less than `minContains`, which is 1 when not written. Write `minContains: 0` for none"},
	{"TF.FormattedArray<string[], {contains: string; minContains: 3; maxContains: 2}>", "RT.array(TF.string(), {contains: TF.string(), minContains: 3, maxContains: 2})", "`minContains` cannot be greater than `maxContains`"},
	{"TF.FormattedSet<Set<string>, {maxItems: -1}>", "RT.set(TF.string(), {maxItems: -1})", "FormattedSet: `maxItems` must be"},
	{"TF.FormattedMap<Map<string, string>, {maxItems: -1}>", "RT.map(TF.string(), TF.string(), {maxItems: -1})", "FormattedMap: `maxItems` must be"},
	{"TF.FormattedObject<{a?: string}, {maxProperties: -1}>", "RT.object({a: RT.optional(TF.string())}, {maxProperties: -1})", "FormattedObject: `maxProperties` must be"},
}

// The builders' own types refuse most of these, so only a format written by hand gets this far.
var refusedSamples = []limitCase{
	{"TypeFormat<string, 'email', {mockSamples: 'a@b.io'}>", "", "`TF.Email`: `mockSamples` must be a list of texts"},
	{"TypeFormat<string, 'domain', {mockSamples: 'a.io'}>", "", "`TF.Domain`: `mockSamples` must be a list of texts"},
	{"TypeFormat<string, 'url', {mockSamples: 'http://a.io'}>", "", "`TF.StringUrl`: `mockSamples` must be a list of texts"},
	{"TypeFormat<string, 'stringFormat', {mockSamples: 'abc'}>", "", "`TF.String`: `mockSamples` must be a list of texts"},
	{"TypeFormat<string, 'stringFormat', {mockSamples: ['a', 5]}>", "", "`TF.String`: `mockSamples` must be a list of texts"},
	{"TypeFormat<string, 'stringFormat', {disallowedChars: {val: '@'; mockSamples: ['x']}}>", "", "`disallowedChars.mockSamples` must be a text"},
	{"TypeFormat<string, 'stringFormat', {disallowedValues: {val: ['a']; mockSamples: [5]}}>", "", "`disallowedValues.mockSamples` must be a text or a list of texts"},
	{"TypeFormat<string, 'email', {localPart: {mockSamples: 'abc'}}>", "", "`localPart.mockSamples` must be a list of texts"},
	{"TF.String<{pattern: {source: '^a$'; mockSamples: 'a'}}>", "", "`pattern.mockSamples` must be a list of texts"},
	{"{deep: {email?: TypeFormat<string, 'email', {mockSamples: 'a@b.io'}>}}", "", "`TF.Email`: `mockSamples` must be a list of texts"},
}

var acceptedSamples = []limitCase{
	{"TF.String<{allowedChars: {val: 'ab'; mockSamples: ['a', 'b']}}>", "TF.string({allowedChars: {val: 'ab', mockSamples: ['a', 'b']}})", ""},
	{"TF.String<{allowedChars: {val: 'ab'; mockSamples: 'a'}}>", "TF.string({allowedChars: {val: 'ab', mockSamples: 'a'}})", ""},
	{"TF.String<{allowedValues: {val: ['ab']; mockSamples: 'ab'}}>", "TF.string({allowedValues: {val: ['ab'], mockSamples: 'ab'}})", ""},
	{"TF.String<{disallowedValues: {val: ['a']; mockSamples: 'b'}}>", "TF.string({disallowedValues: {val: ['a'], mockSamples: 'b'}})", ""},
	{"TF.String<{mockSamples: ['\\uD800']}>", "", ""},
	{"FormatBrand<'own', {mockSamples: 5; pattern: {mockSamples: 5}}> & string", "", ""},
}

var acceptedLimits = []limitCase{
	{"TF.Number<{min: 0}>", "TF.number({min: 0})", ""},
	{"TF.Number<{max: 0}>", "TF.number({max: 0})", ""},
	{"TF.Number<{min: 0; max: 0}>", "TF.number({min: 0, max: 0})", ""},
	{"TF.Number<{min: -5; max: 0}>", "TF.number({min: -5, max: 0})", ""},
	{"TF.Number<{min: 5; max: 5; integer: true}>", "TF.number({min: 5, max: 5, integer: true})", ""},
	{"TF.Number<{gt: 5; lt: 5.5}>", "TF.number({gt: 5, lt: 5.5})", ""},
	{"TF.Number<{gt: 5; max: 6; integer: true}>", "TF.number({gt: 5, max: 6, integer: true})", ""},
	{"TF.Number<{gt: -5; lt: 5; multipleOf: 10}>", "TF.number({gt: -5, lt: 5, multipleOf: 10})", ""},
	{"TF.Number<{gt: 0; max: 0.3; multipleOf: 0.1}>", "TF.number({gt: 0, max: 0.3, multipleOf: 0.1})", ""},
	{"TF.Number<{min: 0.11; max: 0.19; multipleOf: 0.1}>", "TF.number({min: 0.11, max: 0.19, multipleOf: 0.1})", ""},
	{"TF.Number<{min: 5; gt: 0}>", "TF.number({min: 5, gt: 0})", ""},
	{"TF.Positive & TF.Number<{gt: 5}>", "", ""},
	{"TF.PositiveInt & TF.Number<{gt: 5; lt: 9}>", "", ""},
	{"TF.Negative & TF.Number<{lt: -5}>", "", ""},
	{"TF.BigInt<{min: 5n; gt: 0n}>", "TF.bigInt({min: 5n, gt: 0n})", ""},
	{"TF.BigInt<{gt: 5n; lt: 7n}>", "TF.bigInt({gt: 5n, lt: 7n})", ""},
	{"TF.String<{length: 0}>", "TF.string({length: 0})", ""},
	{"TF.String<{maxLength: 2.0}>", "TF.string({maxLength: 2.0})", ""},
	{"TF.EmailParts<{maxLength: 20}>", "TF.emailParts({maxLength: 20})", ""},
	{"TF.DomainParts<{minParts: 3; maxParts: 3}>", "TF.domainParts({minParts: 3, maxParts: 3})", ""},
	{"TF.FormattedArray<string[], {maxItems: 0}>", "RT.array(TF.string(), {maxItems: 0})", ""},
	{"TF.FormattedArray<string[], {contains: string; minContains: 0; maxContains: 0}>", "RT.array(TF.string(), {contains: TF.string(), minContains: 0, maxContains: 0})", ""},
}

func limitMessagesOf(t *testing.T, argument string) []string {
	t.Helper()
	var messages []string
	for _, diag := range scanForFormatParamDiagnostics(t, `import {createValidateFn, registerFormatPattern, type FormatBrand, type TypeFormat} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import * as TFT from '@mionjs/run-types/formats/temporal';
export enum Level { Low = 1, High = 3 }
type AtMost<Max extends number | undefined> = TF.Number<{max: Max}>;
const slug = registerFormatPattern({source: "^[a-z]+$", flags: "", mockSamples: ["abc"], message: "a slug"});
const unlabelled = registerFormatPattern({source: "^[a-z]+$"});
const unsafeOne = registerFormatPattern({source: "^[a-z]+$", flags: "i", mockSamples: ["Abc"], unsafePattern: true});
const text = TF.string({maxLength: 3});
export const _ = createValidateFn`+argument+`;
`) {
		if diag.Severity != diagnostics.SeverityError {
			t.Errorf("%s: %v is not an error", argument, diag.Args)
		}
		messages = append(messages, strings.Join(diag.Args, " "))
	}
	return messages
}

func eachSpelling(row limitCase, run func(argument string)) {
	run("<" + row.typed + ">()")
	if row.builder != "" {
		run("(" + row.builder + ")")
	}
}

func TestFormatLimits_Refused(t *testing.T) {
	for _, row := range slices.Concat(refusedLimits, refusedSamples, refusedDateLimits, refusedJoins, refusedWide, refusedUnknown, refusedTypes, refusedSeparators, refusedContains) {
		eachSpelling(row, func(argument string) {
			t.Run(argument, func(t *testing.T) {
				if messages := limitMessagesOf(t, argument); len(messages) != 1 || !strings.Contains(messages[0], row.message) {
					t.Errorf("want one message with %q, got %q", row.message, messages)
				}
			})
		})
	}
}

func TestFormatLimits_Accepted(t *testing.T) {
	for _, row := range slices.Concat(acceptedLimits, acceptedSamples, acceptedDateLimits, acceptedJoins, acceptedWide, acceptedUnknown, acceptedTypes, acceptedSeparators, acceptedContains) {
		eachSpelling(row, func(argument string) {
			t.Run(argument, func(t *testing.T) {
				if messages := limitMessagesOf(t, argument); len(messages) != 0 {
					t.Errorf("want no message, got %q", messages)
				}
			})
		})
	}
}
