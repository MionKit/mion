package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const invalidParams = "1 format-invalid-params "

func brokenRule(literal, format, rule string) string {
	return invalidParams + "`" + literal + "` is joined with `" + format + "` and breaks its `" + rule + "`, so no value passes both"
}

func changedValue(literal, format, becomes string) string {
	return invalidParams + "the `transform` of `" + format + "` changes the fixed value `" + literal + "` into `'" + becomes + "'`, so it never runs: remove the rewrite or change the value"
}

func unreached(rewrite, plain, values string) string {
	return invalidParams + rewrite + " never runs: its union also has `" + plain + "`, which takes every " + values + " as written. Remove one of the two"
}

// inMember is a message that names the member holding the wrong type.
func inMember(name, message string) string {
	return strings.Replace(message, "params ", "params `"+name+"`: ", 1)
}

func TestFixedValue_BreaksItsFormat(t *testing.T) {
	short := "('abc' & TF.String<{maxLength: 2}>)"
	tooLong := brokenRule("'abc'", "TF.String", "maxLength: 2")
	for _, row := range []struct {
		typeText string
		want     []string
	}{
		{short, []string{tooLong}},
		{"5 & TF.Number<{max: 3}>", []string{brokenRule("5", "TF.Number", "max: 3")}},
		{"5.5 & TF.Number<{integer: true}>", []string{brokenRule("5.5", "TF.Number", "integer")}},
		{"5n & TF.BigInt<{max: 3n}>", []string{brokenRule("5n", "TF.BigInt", "max")}},
		{"'abc' & TF.UUID", []string{brokenRule("'abc'", "TF.UUID", "version")}},
		{"'ABC' & TF.Lowercase", []string{changedValue("'ABC'", "TF.String", "abc")}},
		{"' a' & TF.String<{transform: {trim: true}}>", []string{changedValue("' a'", "TF.String", "a")}},
		// One message for a value, the change first.
		{"'ABC' & TF.String<{maxLength: 2; transform: {lowercase: true}}>", []string{changedValue("'ABC'", "TF.String", "abc")}},
		{"'abc' & TF.String<{maxLength: 2; transform: {lowercase: true}}>", []string{tooLong}},
		// Each value of a union is its own.
		{"('a' | 'abc') & TF.String<{maxLength: 2}>", []string{tooLong}},
		{"('abc' | 'abcd') & TF.String<{maxLength: 2}>", []string{tooLong, brokenRule("'abcd'", "TF.String", "maxLength: 2")}},
		{short + "[]", []string{tooLong}},
		{short + " | number", []string{tooLong}},
		{"Map<string, " + short + ">", []string{inMember("value", tooLong)}},
		{"{id: " + short + "}", []string{inMember("id", tooLong)}},
		{"{id?: " + short + "}", []string{inMember("id", tooLong)}},
		{"(-2 | -1 | 0 | 1 | 2 | 3 | 4) & TF.Number<{min: 5}>", []string{
			brokenRule("-1", "TF.Number", "min: 5"), brokenRule("-2", "TF.Number", "min: 5"), brokenRule("0", "TF.Number", "min: 5"), brokenRule("1", "TF.Number", "min: 5"), brokenRule("2", "TF.Number", "min: 5"),
			invalidParams + "2 more fixed values of this type do not fit the format they are joined with"}},
	} {
		requireJoinMessages(t, row.typeText, row.want...)
	}
	const enum = "enum Level {Low = 1, High = 5}; "
	requireOptionMessages(t, enum+"createValidateFn<Level & TF.Number<{max: 3}>>();", brokenRule("5", "TF.Number", "max: 3"))
	requireOptionMessages(t, enum+"createValidateFn(null as unknown as Level & TF.Number<{max: 3}>);", brokenRule("5", "TF.Number", "max: 3"))
}

func TestFixedValue_FitsItsFormat(t *testing.T) {
	for _, typeText := range []string{
		"'abc' & TF.String<{maxLength: 3}>",
		"'abc' & TF.Lowercase",
		"'abc' & TF.String<{maxLength: 3; transform: {trim: true; lowercase: true}}>",
		"3 & TF.Number<{max: 3}>",
		"3n & TF.BigInt<{max: 3n}>",
		"'ada@example.com' & TF.Email",
		"('a' | 'ab') & TF.String<{maxLength: 2}>",
		"'abc' & {readonly __brand: 'Name'}",
		// A limit of today gives another answer tomorrow.
		"'2020-01-01' & TF.StringDate<{format: 'ISO'; min: 'now'}>",
		// An empty record is valid.
		"Record<string & TF.String<{maxLength: 2}>, number>",
	} {
		requireJoinMessages(t, typeText)
	}
}

func TestRewriteBesideAPlainMember(t *testing.T) {
	lowered := unreached("the `transform` of `TF.String`", "string", "text")
	for _, row := range []struct {
		typeText string
		want     []string
	}{
		{"TF.Lowercase | string", []string{lowered}},
		{"string | TF.Lowercase", []string{lowered}},
		{"TF.Lowercase | string | number", []string{lowered}},
		// The same message twice is said once.
		{"TF.Lowercase | TF.Uppercase | string", []string{lowered}},
		{"TF.Lowercase | TF.String<{mockSamples: ['a']}>", []string{unreached("the `transform` of `TF.String`", "TF.String", "text")}},
		{"TF.Lowercase | (string & {readonly __brand: 'Name'})", []string{unreached("the `transform` of `TF.String`", "string", "text")}},
		{"(`id-${string}` & TF.String<{transform: {trim: true}}>) | string", []string{unreached("the `transform` of `TF.String`", "string", "text")}},
		{"(TF.Lowercase | string)[]", []string{lowered}},
		{"{id: TF.Lowercase | string}", []string{inMember("id", lowered)}},
		{"TF.Lowercase | TF.Uppercase", nil},
		{"TF.Lowercase | TF.Email", nil},
		{"TF.Lowercase | TF.String<{maxLength: 5}>", nil},
		{"TF.Lowercase | 'ABC'", nil},
		{"TF.Lowercase | `ID-${string}`", nil},
		{"TF.Lowercase | number | boolean | null | undefined", nil},
		{"TF.Email | string", nil},
		{"{id: TF.Uppercase; [key: string]: TF.Lowercase | TF.Uppercase}", nil},
	} {
		requireJoinMessages(t, row.typeText, row.want...)
	}
}

// The build cannot know what a user's own function does, only that it never runs.
func TestUnreachedRules_OverriddenFunctions(t *testing.T) {
	const imports = "import {overrideValidate, overrideFormatTransform} from '@mionjs/run-types'; type Id = string & {readonly __brand: 'Id'}; "
	const ownCheck = "1 override-validate-affects-json"
	for _, row := range []struct {
		body, typeText string
		want           []string
	}{
		{"type Short = 'abc' & TF.String<{maxLength: 2}>; overrideValidate<Short>((value): value is Short => true); ", "Short", []string{ownCheck}},
		{"type Low = 'ABC' & TF.Lowercase; overrideFormatTransform<Low>((value) => value); ", "Low", nil},
		{"overrideValidate<Id>((value): value is Id => value === 'a'); ", "TF.Lowercase | Id", []string{ownCheck}},
		{"overrideFormatTransform<Id>((value) => value); ", "TF.Lowercase | Id", nil},
		{"overrideFormatTransform<Id>((value) => value); ", "string | Id", []string{unreached("the `overrideFormatTransform` function of `Id`", "string", "text")}},
		{"type Age = TF.Number<{min: 0}, 'Age'>; overrideFormatTransform<Age>((value) => value); ", "number | Age", []string{unreached("the `overrideFormatTransform` function of `TF.Number`", "number", "number")}},
		{"type Big = TF.BigInt<{min: 0n}, 'Big'>; overrideFormatTransform<Big>((value) => value); ", "bigint | Big", []string{unreached("the `overrideFormatTransform` function of `TF.BigInt`", "bigint", "bigint")}},
	} {
		for _, call := range []string{"createValidateFn<" + row.typeText + ">();", "const value = null as unknown as " + row.typeText + "; createValidateFn(value);"} {
			t.Run(row.body+call, func(t *testing.T) { requireOptionMessages(t, imports+row.body+call, row.want...) })
		}
	}
}

func TestFixedValue_Undecided(t *testing.T) {
	const call = "createValidateFn<'abc' & TF.String<{maxLength: 2}>>();"
	for name, engine := range map[string]jsengine.Engine{"none": nil, "broken": brokenEngine{}, "timeout": &stagedEngine{loaded: true, verdict: stagedTimeoutVerdict}} {
		session := setupInlineWith(t, map[string]string{"a.ts": optionsHeader + call}, func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.JSEngine = engine
		})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
		if response.Error != "" || len(response.Diagnostics) != 0 {
			t.Errorf("%s: want no message, got %s %v", name, response.Error, response.Diagnostics)
		}
	}
	// A pattern that does not compile ends nothing: the engine still judges the next value.
	requireOptionMessages(t, "createValidateFn<'abc' & TF.String<{pattern: {source: '('; flags: ''; mockSamples: ['a']}}>>(); "+call, brokenRule("'abc'", "TF.String", "maxLength: 2"))
}
