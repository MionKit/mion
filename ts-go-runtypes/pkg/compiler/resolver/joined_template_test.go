package resolver_test

import (
	"math/rand"
	"os"
	"strconv"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// requireJoinMessages checks both call shapes.
func requireJoinMessages(t *testing.T, typeText string, want ...string) {
	t.Helper()
	const imports = "import type {TypeFormat} from '@mionjs/run-types'; "
	for _, call := range []string{"createValidateFn<" + typeText + ">();", "const value = null as unknown as " + typeText + "; createValidateFn(value);"} {
		t.Run(call, func(t *testing.T) { requireOptionMessages(t, imports+call, want...) })
	}
}

const tooShortLimit = "1 format-invalid-params `maxLength: 2` is less than the 3 characters always in the template `id-${string}`, so no text passes both"

func rewriteMessage(rewrite, touched, template string) string {
	return "1 format-invalid-params `" + rewrite + "` can change " + touched + " in the template `" + template + "`, which then refuses the text: remove the rewrite or change the template"
}

const numberPart = "a `${number}` or `${bigint}`"

func TestJoinedTemplate_RefusedRewrites(t *testing.T) {
	for _, row := range []struct{ template, format, rewrite, touched string }{
		{"ID-${string}", "TF.Lowercase", "transform.lowercase", "`ID-`"},
		{"id-${string}", "TF.Uppercase", "transform.uppercase", "`id-`"},
		{"id-${string}", "TF.Capitalize", "transform.capitalize", "`id-`"},
		{"${string}x", "TF.Capitalize", "transform.capitalize", "`x`"},
		// The message names the change that breaks the text.
		{"id-${string}", "TF.String<{transform: {lowercase: true; capitalize: true}}>", "transform.capitalize", "`id-`"},
		{"id-${string}", "TF.String<{transform: {lowercase: true; uppercase: true}}>", "transform.uppercase", "`id-`"},
		{"ß-${string}", "TF.Uppercase", "transform.uppercase", "`ß-`"},
		{"v${number}", "TF.Uppercase", "transform.uppercase", "`v`"},
		{" ${string}", "TF.String<{transform: {trim: true}}>", "transform.trim", "` `"},
		{"id ${string}", "TF.String<{transform: {trim: true}}>", "transform.trim", "`id `"},
		{"${string} ${string}", "TF.String<{transform: {trim: true}}>", "transform.trim", "` `"},
		{"id-${string}", "TF.String<{transform: {replaceAll: {searchValue: '-'; replaceValue: '_'}}}>", "transform.replaceAll", "`id-`"},
		{"id-${string}", "TF.String<{transform: {replace: {searchValue: '-x'; replaceValue: ''}}}>", "transform.replace", "`id-`"},
		{"id-${string}", "TF.String<{transform: {replace: {searchValue: ''; replaceValue: 'x'}}}>", "transform.replace", "`id-`"},
		{"a${string}b", "TF.String<{transform: {replaceAll: {searchValue: 'ab'; replaceValue: ''}}}>", "transform.replaceAll", "`a`"},
		{"${string}${number}", "TF.String<{transform: {replaceAll: {searchValue: '.'; replaceValue: ','}}}>", "transform.replaceAll", numberPart},
		{"${string}-${string}", "TF.CreditCard<{transform: {stripSeparators: true}}>", "transform.stripSeparators", "`-`"},
		{"Ada@${string}", "TypeFormat<string, 'email', {localPart: {transform: {lowercase: true}}}>", "localPart.transform.lowercase", "`Ada@`"},
		{"${string}@Example.com", "TypeFormat<string, 'email', {domain: {transform: {lowercase: true}}}>", "domain.transform.lowercase", "`Example.com`"},
		{"ada@ ${string}", "TypeFormat<string, 'email', {domain: {transform: {trim: true}}}>", "domain.transform.trim", "` `"},
	} {
		requireJoinMessages(t, "`"+row.template+"` & "+row.format, rewriteMessage(row.rewrite, row.touched, row.template))
	}
	lowered := "(`ID-${string}` & TF.Lowercase)"
	message := rewriteMessage("transform.lowercase", "`ID-`", "ID-${string}")
	requireJoinMessages(t, "{id: "+lowered+"}", inMember("id", message))
	requireJoinMessages(t, "{list?: "+lowered+"[]}", inMember("list", message))
	requireJoinMessages(t, "Record<"+lowered+", "+lowered+">", message)
}

func TestJoinedTemplate_AcceptedRewrites(t *testing.T) {
	for _, typeText := range []string{
		"`id-${string}` & TF.String<{transform: {trim: true; lowercase: true}}>",
		"`ID-${string}` & TF.Uppercase",
		"`Id-${string}` & TF.Capitalize",
		"`Id-${string}` & TF.String<{transform: {lowercase: true; capitalize: true}}>",
		"`É-${string}` & TF.Uppercase",
		"`${string}@example.com` & TF.Email<{transform: {lowercase: true}}>",
		"`${string}@Example.com` & TypeFormat<string, 'email', {localPart: {transform: {lowercase: true}}}>",
		"`ada@${string}` & TypeFormat<string, 'email', {domain: {transform: {trim: true; lowercase: true}}}>",
		"`id-${string}` & TF.String<{transform: {replaceAll: {searchValue: ' '; replaceValue: '-'}}}>",
		"`4${string}` & TF.CreditCard<{transform: {stripSeparators: true}}>",
		"`v${number}` & TF.String<{transform: {replaceAll: {searchValue: '  '; replaceValue: ''}}}>",
		"`V${number}` & TF.String<{transform: {trim: true; uppercase: true}}>",
		"`${string}${string}` & TF.String<{transform: {replaceAll: {searchValue: ''; replaceValue: 'x'}; capitalize: true}}>",
		// A record key is never rewritten.
		"Record<`ID-${string}` & TF.Lowercase, number>",
	} {
		requireJoinMessages(t, typeText)
	}
}

// The build cannot know what a user's own function does.
func TestJoinedTemplate_OverriddenFunctions(t *testing.T) {
	const imports = "import {overrideValidate, overrideFormatTransform} from '@mionjs/run-types'; "
	requireOptionMessages(t, imports+"type Short = `id-${string}` & TF.String<{maxLength: 2}>; overrideValidate<Short>((value): value is Short => true); createValidateFn<Short>();", "1 override-validate-affects-json")
	requireOptionMessages(t, imports+"type Lowered = `ID-${string}` & TF.Lowercase; overrideFormatTransform<Lowered>((value) => value); createValidateFn<Lowered>();")
}

func TestJoinedTemplate_Contradictions(t *testing.T) {
	short := "(`id-${string}` & TF.String<{maxLength: 2}>)"
	for _, typeText := range []string{short, short + "[]", short + " | number", "Record<string, " + short + ">"} {
		requireJoinMessages(t, typeText, tooShortLimit)
	}
	requireJoinMessages(t, "{id?: "+short+"}", inMember("id", tooShortLimit))
	requireJoinMessages(t, "Map<"+short+", number>", inMember("key", tooShortLimit))
	for typeText, message := range map[string]string{
		"`a${number}b${bigint}` & TF.String<{length: 3}>":                                               "`length: 3` is less than the 4 characters always in the template `a${number}b${bigint}`",
		"`id-${string}` & TF.String<{allowedChars: {val: 'ID-'; ignoreCase: false}}>":                   "`allowedChars` leaves out `i`, a fixed character in the template `id-${string}`",
		"`id-${string}` & TF.String<{disallowedChars: {val: '-'; mockSamples: 'a'}}>":                   "`disallowedChars` has `-`, a fixed character in the template `id-${string}`",
		"`id-${string}` & TF.String<{disallowedChars: {val: 'I'; ignoreCase: true; mockSamples: 'a'}}>": "`disallowedChars` has `i`, a fixed character in the template `id-${string}`",
		"`id-${string}` & TF.String<{allowedValues: {val: ['a', 'b']}}>":                                "no entry of `allowedValues` fits in the template `id-${string}`",
	} {
		requireJoinMessages(t, typeText, "1 format-invalid-params "+message+", so no text passes both")
	}
	for _, typeText := range []string{
		"`id-${string}` & TF.String<{maxLength: 3}>",
		"`id-${string}` & TF.String<{allowedChars: {val: 'ID-'; ignoreCase: true}}>",
		"`id-${string}` & TF.String<{allowedValues: {val: ['a', 'id-b']}}>",
		"`id-${string}` & TF.UUID",
		// An empty record is valid.
		"Record<" + short + ", number>",
	} {
		requireJoinMessages(t, typeText)
	}
}

func templateNode(texts []string, spans []reflection.ReflectionKind, format string, params map[string]any) *reflection.RunType {
	payload := map[string]any{"texts": []any{}, "placeholders": []any{}}
	for _, text := range texts {
		payload["texts"] = append(payload["texts"].([]any), text)
	}
	for _, kind := range spans {
		payload["placeholders"] = append(payload["placeholders"].([]any), map[string]any{"kind": int(kind)})
	}
	return &reflection.RunType{ID: "t", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": payload},
		FormatAnnotation: &reflection.FormatAnnotation{Name: format, Params: params}}
}

func TestFuzz_JoinedTemplateRewrites(t *testing.T) {
	iterations := 200
	if raw := os.Getenv("MION_FUZZ_ITER"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("MION_FUZZ_ITER: %v", err)
		}
		iterations = parsed
	}
	seed, origin, err := testfixtures.FuzzSeed("joined-template")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(origin)
	engine := jsengine.NewSidecar("")
	random := rand.New(rand.NewSource(seed))
	pick := func(values ...string) string { return values[random.Intn(len(values))] }
	// What the scanner holds for half of a character.
	const halfCharacter = "\xed\xb0\xa8"
	fixed := func() string {
		text := ""
		for range random.Intn(3) {
			text += pick("a", "A", "-", " ", "1", "@", "ß", "é", "É", "ŉ", "ǅ", "Σ", "ς", "\u00a0", "\ufeff", "😀")
		}
		return text
	}
	refused, unconfirmed, accepted := 0, 0, 0
	for i := range iterations {
		first := fixed()
		// Rare: every search and case change beside one is refused.
		if i%10 == 0 {
			first += halfCharacter
		}
		texts, spans, regex := []string{first}, []reflection.ReflectionKind{}, ""
		for range 1 + random.Intn(2) {
			spans = append(spans, []reflection.ReflectionKind{reflection.KindString, reflection.KindString, reflection.KindNumber, reflection.KindBigInt}[random.Intn(4)])
			texts = append(texts, fixed())
		}
		for at, text := range texts {
			regex += text
			if at < len(spans) {
				regex += map[reflection.ReflectionKind]string{reflection.KindString: `[\s\S]*`, reflection.KindNumber: `-?(?:\d+\.?\d*|\.\d+)`, reflection.KindBigInt: `-?\d+`}[spans[at]]
			}
		}
		transform := func() map[string]any {
			steps := map[string]any{}
			for _, step := range []string{"trim", "lowercase", "uppercase", "capitalize"} {
				if random.Intn(3) == 0 {
					steps[step] = true
				}
			}
			for _, step := range []string{"replace", "replaceAll"} {
				if random.Intn(5) == 0 {
					steps[step] = map[string]any{"searchValue": fixed(), "replaceValue": pick("", "b", "-", " ", "$&$&", "$`", "$'")}
				}
			}
			return steps
		}
		format, params := "stringFormat", map[string]any{"transform": transform()}
		switch random.Intn(4) {
		case 0:
			format = "email"
			params = map[string]any{"localPart": map[string]any{"transform": transform()}, "domain": map[string]any{"transform": transform()}}
		case 1:
			format, params["separators"] = "creditCard", pick("-", " ", "- ")
			params["transform"].(map[string]any)["stripSeparators"] = true
		}
		node := templateNode(texts, spans, format, params)
		emitter, _ := formats.LookupForRunType(node)
		ctx := formats.NewCodeContext()
		rewrite := emitter.(formats.FormatTransformer).EmitFormatTransform(node.FormatAnnotation, codenode.Argument("v"), ctx)
		if rewrite == nil {
			continue
		}
		var samples []string
		for range 300 {
			text := texts[0]
			for at, kind := range spans {
				if kind == reflection.KindString {
					for range random.Intn(4) {
						text += pick("a", "A", "-", " ", "1", "@", "ß", "Σ", ".", "😀", "\n")
					}
				} else if kind == reflection.KindNumber {
					text += pick("0", "-1", "1.5", "-.5", "12.")
				} else {
					text += pick("0", "-1", "12")
				}
				text += texts[at+1]
			}
			samples = append(samples, text)
		}
		body := ctx.Prologue() + ";const re=new RegExp(" + jsquote.Double("^"+regex+"$") + ");return{rewrite:v=>" + rewrite.Src() +
			",errors:v=>re.test(v)?[]:[{format:{formatPath:['template']}}]}"
		verdict, err := engine.CheckRewrites(body, samples)
		if err != nil {
			t.Fatalf("seed %d, case %d: %v\n%s", seed, i, err, body)
		}
		if verdict.TimedOut != "" {
			t.Fatalf("seed %d, case %d: %s\n%s", seed, i, verdict.TimedOut, body)
		}
		problems := typefunctions.JoinedTemplateProblems(node)
		switch {
		case len(problems) == 0 && len(verdict.Broken) > 0:
			t.Errorf("seed %d, case %d: %q %v %s %v lets %q become %q", seed, i, texts, spans, format, params, verdict.Broken[0].Sample, verdict.Broken[0].Becomes)
		case len(problems) == 0:
			accepted++
		case len(verdict.Broken) == 0:
			unconfirmed++
			refused++
			if os.Getenv("MION_FUZZ_SEED") != "" {
				t.Logf("not confirmed: %q %v %s %v: %v", texts, spans, format, params, problems)
			}
		default:
			refused++
		}
	}
	if accepted == 0 || refused == unconfirmed {
		t.Errorf("the cases must have both answers: %d accepted, %d refused, %d of them not confirmed", accepted, refused, unconfirmed)
	}
	t.Logf("%d accepted, %d refused, %d of them not confirmed", accepted, refused, unconfirmed)
}
