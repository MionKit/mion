package resolver_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

func turns(sample, becomes, rule string) string {
	return "`transform` turns \"" + sample + "\" into \"" + becomes + "\", which breaks `" + rule + "`"
}

var refusedRewrites = []limitCase{
	{"TF.String<{minLength: 3; transform: {trim: true}; mockSamples: ['  x  ', 'abcd']}>", "TF.string({minLength: 3, transform: {trim: true}, mockSamples: ['  x  ', 'abcd']})", turns("  x  ", "x", "minLength: 3")},
	{"TF.String<{length: 3; transform: {trim: true}; mockSamples: [' x ']}>", "TF.string({length: 3, transform: {trim: true}, mockSamples: [' x ']})", turns(" x ", "x", "length: 3")},
	{"TF.String<{maxLength: 3; transform: {replace: {searchValue: 'a'; replaceValue: 'long'}}; mockSamples: ['ab']}>", "TF.string({maxLength: 3, transform: {replace: {searchValue: 'a', replaceValue: 'long'}}, mockSamples: ['ab']})", turns("ab", "longb", "maxLength: 3")},
	{"TF.String<{pattern: {source: '^[A-Z]+$'; mockSamples: ['AB']}; transform: {lowercase: true}}>", "TF.string({pattern: {source: '^[A-Z]+$', mockSamples: ['AB']}, transform: {lowercase: true}})", turns("AB", "ab", "pattern")},
	{"TF.String<{pattern: {source: '^[A-Z]+$'}; mockSamples: ['AB']; transform: {lowercase: true}}>", "TF.string({pattern: {source: '^[A-Z]+$'}, mockSamples: ['AB'], transform: {lowercase: true}})", turns("AB", "ab", "pattern")},
	{"TF.String<{allowedValues: {val: ['A', 'b']}; transform: {lowercase: true}}>", "TF.string({allowedValues: {val: ['A', 'b']}, transform: {lowercase: true}})", turns("A", "a", "allowedValues")},
	{"TF.String<{disallowedValues: {val: ['ab']; mockSamples: ['AB']}; transform: {lowercase: true}}>", "TF.string({disallowedValues: {val: ['ab'], mockSamples: ['AB']}, transform: {lowercase: true}})", turns("AB", "ab", "disallowedValues")},
	{"TF.String<{contentMediaType: 'application/json'; mockSamples: ['true']; transform: {uppercase: true}}>", "TF.string({contentMediaType: 'application/json', mockSamples: ['true'], transform: {uppercase: true}})", turns("true", "TRUE", "contentMediaType")},
	{"TF.StringUrl<{mockSamples: ['http://a.io']; transform: {replace: {searchValue: 'http'; replaceValue: 'x'}}}>", "TF.stringUrl({mockSamples: ['http://a.io'], transform: {replace: {searchValue: 'http', replaceValue: 'x'}}})", turns("http://a.io", "x://a.io", "pattern")},
	{"TF.Email<{mockSamples: ['ana@site.io']; transform: {replace: {searchValue: '@'; replaceValue: ''}}}>", "TF.email({mockSamples: ['ana@site.io'], transform: {replace: {searchValue: '@', replaceValue: ''}}})", turns("ana@site.io", "anasite.io", "pattern")},
	{"TypeFormat<string, 'email', {localPart: {allowedChars: {val: 'AB'}; mockSamples: ['AB']}; transform: {lowercase: true}}>", "", turns("AB@example.com", "ab@example.com", "allowedChars")},
	{"TypeFormat<string, 'email', {localPart: {allowedChars: {val: 'AB'}; mockSamples: ['AB']; transform: {lowercase: true}}}>", "", turns("AB@example.com", "ab@example.com", "allowedChars")},
	{"TypeFormat<string, 'email', {localPart: {pattern: {source: '^[a-z]+$'}}; domain: {pattern: {source: '^[a-z.]+$'; mockSamples: ['a.io', 'b.io']}; transform: {uppercase: true}}}>", "", turns("user@a.io", "user@A.IO", "pattern") + "; " + turns("user@b.io", "user@B.IO", "pattern")},
	{"TypeFormat<string, 'email', {domain: {names: {mockSamples: ['Ab']; pattern: {source: '^[A-Z]b$'}}; tld: {maxLength: 5}; transform: {lowercase: true}}}>", "", turns("user@Ab.com", "user@ab.com", "pattern")},
	{"{deep: {a?: " + badRewrite + "[]}}", "", turns("  x  ", "x", "minLength: 3")},
	// A mock draws allowedValues before any part.
	{"TypeFormat<string, 'domain', {allowedValues: {val: ['A.io']}; names: {maxLength: 5}; tld: {maxLength: 5}; transform: {lowercase: true}}>", "", turns("A.io", "a.io", "allowedValues")},
	// Both parts have one pattern, and the build makes the samples of the first only.
	{"TypeFormat<string, 'domain', {names: {pattern: {source: '^[A-Z]+$'}}; tld: {pattern: {source: '^[A-Z]+$'; mockSamples: ['AB']}}; transform: {lowercase: true}}>", "", turns("example.AB", "example.ab", "pattern")},
	{"TypeFormat<string, 'domain', {names: {mockSamples: ['ab', 'AB']; pattern: {source: '^(ab|AB)$'}}; tld: {pattern: {source: '^(IO|io)$'; mockSamples: ['IO']}}; transform: {capitalize: true}}>", "", turns("ab.IO", "Ab.IO", "pattern")},
}

var acceptedRewrites = []limitCase{
	{"TF.String<{minLength: 3; transform: {trim: true}; mockSamples: [' abc ', 'abcd']}>", "TF.string({minLength: 3, transform: {trim: true}, mockSamples: [' abc ', 'abcd']})", ""},
	// Dropped by its length as written, so no mock draws it.
	{"TF.String<{minLength: 3; transform: {trim: true}; mockSamples: ['x ', 'abcd']}>", "TF.string({minLength: 3, transform: {trim: true}, mockSamples: ['x ', 'abcd']})", ""},
	{"TF.String<{allowedValues: {val: ['A', 'b']; ignoreCase: true}; transform: {lowercase: true}}>", "TF.string({allowedValues: {val: ['A', 'b'], ignoreCase: true}, transform: {lowercase: true}})", ""},
	{"TF.String<{allowedValues: {val: ['A', 'a']}; transform: {lowercase: true}}>", "TF.string({allowedValues: {val: ['A', 'a']}, transform: {lowercase: true}})", ""},
	{"TF.String<{mockSamples: ['  x  ']; transform: {trim: true}}>", "TF.string({mockSamples: ['  x  '], transform: {trim: true}})", ""},
	{"TF.String<{pattern: {source: '^[a-z]+$'; mockSamples: ['ab']}; transform: {lowercase: true}}>", "TF.string({pattern: {source: '^[a-z]+$', mockSamples: ['ab']}, transform: {lowercase: true}})", ""},
	// The mock has no `example.com`, so the length of the whole is unknown.
	{"TypeFormat<string, 'email', {maxLength: 14; localPart: {mockSamples: ['ab']; transform: {replace: {searchValue: 'b'; replaceValue: 'bbb'}}}; domain: {pattern: {source: '^a[.]io$'}}}>", "", ""},
	{"TF.EmailParts<{transform: {lowercase: true}}>", "TF.emailParts({transform: {lowercase: true}})", ""},
	{"TF.DomainParts<{transform: {lowercase: true}}>", "TF.domainParts({transform: {lowercase: true}})", ""},
	{"TF.Domain<{transform: {lowercase: true}}>", "TF.domain({transform: {lowercase: true}})", ""},
	{"TF.Hostname<{transform: {lowercase: true}; mockSamples: ['A.io']}>", "TF.hostname({transform: {lowercase: true}, mockSamples: ['A.io']})", ""},
}

func TestOwnSamples_BesideAPattern(t *testing.T) {
	const reason = "1 format-sample-mismatch zzz ^a+$"
	requireOptionMessages(t, "createValidateFn<TF.String<{pattern: {source: '^a+$'; mockSamples: ['aaa']}; mockSamples: ['aa', 'zzz']}>>();", reason)
	requireOptionMessages(t, "createValidateFn(TF.string({pattern: {source: '^a+$', mockSamples: ['aaa']}, mockSamples: ['aa', 'zzz']}));", reason)
	requireOptionMessages(t, "createValidateFn<TF.String<{pattern: {source: '^a+$'; mockSamples: ['aaa']}; mockSamples: ['aa']}>>();")
}

const badRewrite = "TF.String<{minLength: 3; transform: {trim: true}; mockSamples: ['  x  ']}>"

func TestRewrittenSample_Refused(t *testing.T) {
	for _, row := range refusedRewrites {
		eachSpelling(row, func(argument string) {
			t.Run(argument, func(t *testing.T) {
				requireOptionMessages(t, "import type {TypeFormat} from '@mionjs/run-types'; createValidateFn"+argument+";", "1 format-sample-out-of-bounds "+row.message)
			})
		})
	}
}

func TestRewrittenSample_Accepted(t *testing.T) {
	for _, row := range acceptedRewrites {
		eachSpelling(row, func(argument string) {
			t.Run(argument, func(t *testing.T) {
				requireOptionMessages(t, "import type {TypeFormat} from '@mionjs/run-types'; createValidateFn"+argument+";")
			})
		})
	}
}

func TestRewrittenSample_GetRunTypeId(t *testing.T) {
	requireOptionMessages(t, "getRunTypeId<"+badRewrite+">();", "1 format-sample-out-of-bounds "+turns("  x  ", "x", "minLength: 3"))
}

func TestRewrittenSample_GetRunTypeId_Reflect(t *testing.T) {
	requireOptionMessages(t, "declare const value: "+badRewrite+"; getRunTypeId(value);", "1 format-sample-out-of-bounds "+turns("  x  ", "x", "minLength: 3"))
}

// The build cannot know what a user's own function does.
func TestRewrittenSample_OfAnOverriddenRewrite(t *testing.T) {
	for _, override := range []string{"import {overrideFormatTransform} from '@mionjs/run-types'; overrideFormatTransform<Name>(value => value);", "import {overrideValidate} from '@mionjs/run-types'; overrideValidate<Name>((value): value is Name => true);"} {
		for _, message := range optionMessages(t, protocol.OpScanFiles, "type Name = "+badRewrite+"; "+override+" createValidateFn<Name>();") {
			if strings.Contains(message, "turns") {
				t.Error(message)
			}
		}
	}
}

type brokenEngine struct{ jsengine.Engine }

func (brokenEngine) CheckRewrites(string, []string) (jsengine.RewriteResult, error) {
	return jsengine.RewriteResult{}, errors.New("no JS runtime found")
}

func TestRewrittenSample_WithoutAnAnswer(t *testing.T) {
	for want, engine := range map[string]jsengine.Engine{
		diagnostics.CodeFMTMissingJsRuntime + " samples \"  x  \" no JS runtime found":     brokenEngine{},
		diagnostics.CodeFMTPatternTimeout + " samples \"  x  \" " + stagedTimeout:          &stagedEngine{loaded: true, verdict: stagedTimeoutVerdict},
		diagnostics.CodeFMTMissingJsRuntime + " samples \"  x  \" no JS engine configured": nil,
	} {
		session := setupInlineWith(t, map[string]string{"a.ts": optionsHeader + "createValidateFn<" + badRewrite + ">();"}, func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.JSEngine = engine
		})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
		if response.Error != "" || len(response.Diagnostics) != 1 {
			t.Errorf("%s: want one message, got %s %v", want, response.Error, response.Diagnostics)
			continue
		}
		if got := response.Diagnostics[0].Code + " " + strings.Join(response.Diagnostics[0].Args, " "); got != want {
			t.Errorf("want %q, got %q", want, got)
		}
	}
}

func separatorCases(separators ...string) (rows []limitCase) {
	for _, separator := range separators {
		quoted := strings.ReplaceAll(separator, "'", "\\'")
		rows = append(rows, limitCase{"TF.StringDateTime<{date: {format: 'YYYY-MM-DD'}; time: {format: 'HH:mm'}; splitChar: '" + quoted + "'}>",
			"TF.stringDateTime({date: {format: 'YYYY-MM-DD'}, time: {format: 'HH:mm'}, splitChar: '" + quoted + "'})", "`splitChar` must be one character other than `-`"})
	}
	return rows
}

var (
	refusedSeparators  = separatorCases("", "-", " at ", "TT", "--", "\U0001F550")
	acceptedSeparators = separatorCases("T", "t", " ", "_", "/", ":", ".", ",", "|", "+", "@", "~", "'", "[", "5", "\t", "é", "·")
)
