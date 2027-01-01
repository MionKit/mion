package resolver_test

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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
	return "1 format-invalid-params `transform." + rewrite + "` can change " + touched + " in the template `" + template + "`, which then refuses the text: remove the rewrite or change the template"
}

const numberPart = "a `${number}` or `${bigint}`"

func TestJoinedTemplate_RefusedRewrites(t *testing.T) {
	for _, row := range []struct{ template, format, rewrite, touched string }{
		{"ID-${string}", "TF.Lowercase", "lowercase", "`ID-`"},
		{"id-${string}", "TF.Uppercase", "uppercase", "`id-`"},
		{"id-${string}", "TF.Capitalize", "capitalize", "`id-`"},
		{"${string}x", "TF.Capitalize", "capitalize", "`x`"},
		{"ß-${string}", "TF.Uppercase", "uppercase", "`ß-`"},
		{"v${number}", "TF.Uppercase", "uppercase", "`v`"},
		{" ${string}", "TF.String<{transform: {trim: true}}>", "trim", "` `"},
		{"id ${string}", "TF.String<{transform: {trim: true}}>", "trim", "`id `"},
		{"${string} ${string}", "TF.String<{transform: {trim: true}}>", "trim", "` `"},
		{"id-${string}", "TF.String<{transform: {replaceAll: {searchValue: '-'; replaceValue: '_'}}}>", "replaceAll", "`id-`"},
		{"id-${string}", "TF.String<{transform: {replace: {searchValue: '-x'; replaceValue: ''}}}>", "replace", "`id-`"},
		{"id-${string}", "TF.String<{transform: {replace: {searchValue: ''; replaceValue: 'x'}}}>", "replace", "`id-`"},
		{"a${string}b", "TF.String<{transform: {replaceAll: {searchValue: 'ab'; replaceValue: ''}}}>", "replaceAll", "`a`"},
		{"${string}${number}", "TF.String<{transform: {replaceAll: {searchValue: '.'; replaceValue: ','}}}>", "replaceAll", numberPart},
		{"${string}-${string}", "TF.CreditCard<{transform: {stripSeparators: true}}>", "stripSeparators", "`-`"},
		{"Ada@${string}", "TypeFormat<string, 'email', {localPart: {transform: {lowercase: true}}}>", "lowercase", "`Ada@`"},
		{"${string}@Example.com", "TypeFormat<string, 'email', {domain: {transform: {lowercase: true}}}>", "lowercase", "`Example.com`"},
		{"ada@ ${string}", "TypeFormat<string, 'email', {domain: {transform: {trim: true}}}>", "trim", "` `"},
	} {
		requireJoinMessages(t, "`"+row.template+"` & "+row.format, rewriteMessage(row.rewrite, row.touched, row.template))
	}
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

func TestJoinedTemplate_Contradictions(t *testing.T) {
	short := "(`id-${string}` & TF.String<{maxLength: 2}>)"
	for _, typeText := range []string{short, short + "[]", "{id?: " + short + "}", short + " | number", "Map<" + short + ", number>", "Record<string, " + short + ">"} {
		requireJoinMessages(t, typeText, tooShortLimit)
	}
	for typeText, message := range map[string]string{
		"`a${number}b${bigint}` & TF.String<{length: 3}>":                             "`length: 3` is less than the 4 characters always in the template `a${number}b${bigint}`",
		"`id-${string}` & TF.String<{allowedChars: {val: 'ID-'; ignoreCase: false}}>": "`allowedChars` leaves out `i`, a fixed character in the template `id-${string}`",
		"`id-${string}` & TF.String<{disallowedChars: {val: '-'; mockSamples: 'a'}}>": "`disallowedChars` has `-`, a fixed character in the template `id-${string}`",
		"`id-${string}` & TF.String<{allowedValues: {val: ['a', 'b']}}>":              "no entry of `allowedValues` fits in the template `id-${string}`",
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

// TestFuzzJoinedTemplate_NoBreakingRewritePasses runs the real rewrite over many texts of random templates.
// Replay with MION_FUZZ_SEED, widen with MION_FUZZ_ITER.
func TestFuzzJoinedTemplate_NoBreakingRewritePasses(t *testing.T) {
	iterations, seed := 200, int64(1)
	if raw := os.Getenv("MION_FUZZ_ITER"); raw != "" {
		iterations, _ = strconv.Atoi(raw)
	}
	if raw := os.Getenv("MION_FUZZ_SEED"); raw != "" {
		seed, _ = strconv.ParseInt(raw, 10, 64)
	}
	engine := jsengine.NewSidecar("")
	random := rand.New(rand.NewSource(seed))
	pick := func(values ...string) string { return values[random.Intn(len(values))] }
	fixed := func() string {
		text := ""
		for range random.Intn(3) {
			text += pick("a", "A", "-", " ", "1", "@", "ß", "é", "É", "ŉ", "ǅ", "Σ", "ς", "\u00a0", "\ufeff", "😀")
		}
		return text
	}
	refused, unconfirmed, accepted := 0, 0, 0
	for i := range iterations {
		texts, spans, regex := []string{fixed()}, []reflection.ReflectionKind{}, ""
		for range 1 + random.Intn(2) {
			spans = append(spans, []reflection.ReflectionKind{reflection.KindString, reflection.KindString, reflection.KindNumber, reflection.KindBigInt}[random.Intn(4)])
			texts = append(texts, fixed())
		}
		for at, text := range texts {
			regex += escapeForRegex(text)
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
	if accepted == 0 || refused == 0 {
		t.Errorf("the cases must have both answers: %d accepted, %d refused", accepted, refused)
	}
	fmt.Printf("joined templates: %d accepted, %d refused, %d of them not confirmed\n", accepted, refused, unconfirmed)
}

func escapeForRegex(text string) string {
	return strings.NewReplacer("-", `\-`).Replace(text)
}
