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
		// One message per wrong union value.
		{"('a' | 'abc') & TF.String<{maxLength: 2}>", []string{tooLong}},
		{"('abc' | 'abcd') & TF.String<{maxLength: 2}>", []string{tooLong, brokenRule("'abcd'", "TF.String", "maxLength: 2")}},
		// Names the wrong part: `label`.
		{"'ada@x.com' & TF.EmailParts", []string{brokenRule("'ada@x.com'", "TF.Email", "label minLength: 2")}},
		// A `now` limit skips only itself; `now` elsewhere is no limit.
		{"'banana' & TF.StringDate<{format: 'ISO'; min: 'now'}>", []string{brokenRule("'banana'", "TF.StringDate", "format")}},
		{"'xyz' & TF.String<{allowedChars: {val: 'now'}}>", []string{brokenRule("'xyz'", "TF.String", "allowedChars")}},
		{short + "[]", []string{tooLong}},
		{short + " | number", []string{tooLong}},
		{"Map<string, " + short + ">", []string{inMember("value", tooLong)}},
		{"{id: " + short + "}", []string{inMember("id", tooLong)}},
		{"{id?: " + short + "}", []string{inMember("id", tooLong)}},
		{"(-2 | -1 | 0 | 1 | 2 | 3 | 4) & TF.Number<{min: 5}>", []string{
			brokenRule("-1", "TF.Number", "min: 5"), brokenRule("-2", "TF.Number", "min: 5"), brokenRule("0", "TF.Number", "min: 5"), brokenRule("1", "TF.Number", "min: 5"), brokenRule("2", "TF.Number", "min: 5"),
			invalidParams + "fixed values that do not fit the format they are joined with, and are not listed: 2"}},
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
		"Record<'abc' & TF.String<{maxLength: 2}>, number>",
	} {
		requireJoinMessages(t, typeText)
	}
}

func TestRewriteBesideAPlainMember(t *testing.T) {
	lowered := unreached("the `transform.lowercase` of `TF.String`", "string", "text")
	for _, row := range []struct {
		typeText string
		want     []string
	}{
		{"TF.Lowercase | string", []string{lowered}},
		{"string | TF.Lowercase", []string{lowered}},
		{"TF.Lowercase | string | number", []string{lowered}},
		{"TF.Lowercase | TF.Uppercase | string", []string{lowered, unreached("the `transform.uppercase` of `TF.String`", "string", "text")}},
		{"TF.Lowercase | (string & FormatBrand<'mine', {}>)", []string{unreached("the `transform.lowercase` of `TF.String`", "mine", "text")}},
		{"TF.String<{transform: {trim: true; lowercase: true; capitalize: false}}> | string", []string{unreached("the `transform.lowercase, trim` of `TF.String`", "string", "text")}},
		{"TypeFormat<string, 'email', {localPart: {transform: {lowercase: true}}}> | string", []string{unreached("the `transform` of `TF.Email`", "string", "text")}},
		{"{old: Record<TF.Lowercase | string, number>}", nil},
		{"TF.Lowercase | TF.String<{mockSamples: ['a']}>", []string{unreached("the `transform.lowercase` of `TF.String`", "TF.String", "text")}},
		{"TF.Lowercase | (string & {readonly __brand: 'Name'})", []string{unreached("the `transform.lowercase` of `TF.String`", "string", "text")}},
		{"(`id-${string}` & TF.String<{transform: {trim: true}}>) | string", []string{unreached("the `transform.trim` of `TF.String`", "string", "text")}},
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

// Each format: a value it takes, then one it refuses.
func TestFixedValue_EachFormat(t *testing.T) {
	for format, values := range map[string][2]string{
		"TF.UUIDv4":         {"9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d", "9b1deb4d"},
		"TF.UUIDv7":         {"01890a5d-ac96-774b-bcce-b302099a8057", "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d"},
		"TF.Email":          {"ada@example.com", "ada"},
		"TF.EmailParts":     {"ada@example.com", "ada"},
		"TF.Domain":         {"example.com", "example"},
		"TF.Hostname":       {"example.com", "-a"},
		"TF.IPv4":           {"127.0.0.1", "127.0.0"},
		"TF.IPv6":           {"::1", "1"},
		"TF.IPWithPort":     {"127.0.0.1:80", "a"},
		"TF.StringUrl":      {"https://example.com", "example"},
		"TF.CreditCard":     {"4111111111111111", "4111111111111112"},
		"TF.StringDate":     {"2020-02-29", "2021-02-29"},
		"TF.StringTime":     {"10:20:30Z", "25:00"},
		"TF.StringDateTime": {"2020-02-29T10:20:30Z", "2020-02-29"},
		"TF.StringDuration": {"P1D", "1D"},
		"TF.Alpha":          {"abc", "a1"},
		"TF.AlphaNumeric":   {"a1", "a-"},
		"TF.Numeric":        {"12", "a"},
	} {
		t.Run(format, func(t *testing.T) {
			requireOptionMessages(t, "createValidateFn<'"+values[0]+"' & "+format+">();")
			messages := optionMessages(t, protocol.OpScanFiles, "createValidateFn<'"+values[1]+"' & "+format+">();")
			if len(messages) != 1 || !strings.HasPrefix(messages[0], invalidParams+"`'"+values[1]+"'` is joined with `TF.") {
				t.Errorf("got %q", messages)
			}
		})
	}
}

type countedEngine struct {
	stagedEngine
	checks int
}

func (engine *countedEngine) CheckRewrites(source string, samples []string) (jsengine.RewriteResult, error) {
	engine.checks++
	return engine.stagedEngine.CheckRewrites(source, samples)
}

// A value the engine gave up on is not tried again at each scan.
func TestFixedValue_TimedOutOnce(t *testing.T) {
	engine := &countedEngine{stagedEngine: stagedEngine{loaded: true, verdict: stagedTimeoutVerdict}}
	session := setupInlineWith(t, map[string]string{"a.ts": optionsHeader + "createValidateFn<'abc' & TF.String<{maxLength: 2}>>();"}, func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.JSEngine = engine
	})
	for range 3 {
		session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	}
	if engine.checks != 1 {
		t.Errorf("want one check, got %d", engine.checks)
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
	// A wrong pattern has the error it has without a fixed value, and the engine still judges the next value.
	for pattern, want := range map[string]string{
		"{source: '('; mockSamples: ['a']}":       invalidParams + "pattern /(/ does not compile",
		"{source: '^(a+)+$'; mockSamples: ['a']}": "1 format-pattern-unsafe",
		"{source: string; mockSamples: ['a']}":    "1 format-pattern-unreadable",
	} {
		requireOptionMessages(t, "createValidateFn<'abc' & TF.String<{pattern: "+pattern+"}>>(); "+call, want, brokenRule("'abc'", "TF.String", "maxLength: 2"))
	}
	// Nothing uses the samples of a fixed value.
	requireOptionMessages(t, "createValidateFn<'abc' & TF.String<{pattern: {source: '^abc$'; mockSamples: ['x']}}>>();")
}
