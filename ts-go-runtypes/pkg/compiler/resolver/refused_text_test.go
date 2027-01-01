package resolver_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

const refusedTextHeader = `interface Brand {readonly __brand: 'B'}
type Code = TF.String<{maxLength: 6}, 'Code'>;
type Inner = ` + "`y-${TF.Email}`" + `;
`

// refusedTexts is a text holding a format, and the start of its message.
var refusedTexts = map[string]string{
	"`x-${TF.Email}`":             "`TF.Email` is inside `x-${string}`, ",
	"`x-${Code}`":                 "`TF.String` is inside `x-${string}`, ",
	"`x-${TF.Int8}`":              "`TF.Number` is inside `x-${number}`, ",
	"`x-${TF.BigInt<{min: 1n}>}`": "`TF.BigInt` is inside `x-${bigint}`, ",
	"`x-${TF.UUIDv4}`":            "`TF.UUIDv4` is inside `x-${string}`, ",
	"`${TF.Email}`":               "`TF.Email` is inside `${string}`, ",
	"`x-${TF.Email & Brand}`":     "`TF.Email` is inside `x-${string}`, ",
	"`x-${Inner}`":                "`TF.Email` is inside `x-y-${string}`, ",
	"`x-${`y-${string}` & TF.String<{maxLength: 6}>}`": "`TF.String` is inside `x-${string}`, ",
	"`x-${'red' & TF.String<{maxLength: 6}>}`":         "`TF.String` is inside `\"x-red\"`, ",
	"`x-${TF.Email}-${TF.Int8}`":                       "`TF.Email` is inside `x-${string}-${number}`, ",
	"`x-${TF.Email}` & Brand":                          "`TF.Email` is inside `x-${string}`, ",
	"`x-${TF.Email}` & TF.String<{maxLength: 9}>":      "`TF.Email` is inside `x-${string}`, ",
	"Uppercase<TF.Email>":                              "`TF.Email` is inside `Uppercase<string>`, ",
	"Capitalize<`x-${TF.Email}`>":                      "`TF.Email` is inside `X-${string}`, ",
	"`x-${Uppercase<TF.Email>}`":                       "`TF.Email` is inside `x-${Uppercase<string>}`, ",
	"Partial<`x-${TF.Email}`>":                         "`TF.Email` is inside `x-${string}`, ",
	// A brand on the text, and formats with no limit but samples or a transform.
	"`x-${`y-${TF.UUIDv4}` & Brand}`":             "`TF.UUIDv4` is inside `x-${string}`, ",
	"`x-${TF.Email}\\``":                          "`TF.Email` is inside `x-${string}\\``, ",
	"`x-${TF.String<{mockSamples: ['a']}>}`":      "`TF.String` is inside `x-${string}`, ",
	"`x-${TF.String<{transform: {trim: true}}>}`": "`TF.String` is inside `x-${string}`, ",
	// Where it sits.
	"{id: `x-${TF.Email}`}":                    "`id`: `TF.Email` is inside ",
	"{id?: `x-${TF.Email}`}":                   "`id`: `TF.Email` is inside ",
	"{deep: {list: `x-${TF.Email}`[]}}":        "`list`: `TF.Email` is inside ",
	"[string, `x-${TF.Email}`]":                "`TF.Email` is inside ",
	"Date | `x-${TF.Email}`":                   "`TF.Email` is inside ",
	"Record<`x-${TF.Email}`, number>":          "`TF.Email` is inside ",
	"Map<`x-${TF.Email}`, number>":             "`TF.Email` is inside ",
	"(id: `x-${TF.Email}`) => string":          "`id`: `TF.Email` is inside ",
	"(id: string) => Promise<`x-${TF.Email}`>": "`TF.Email` is inside ",
}

func TestRefusedText_FormatIsRefused(t *testing.T) {
	typeTexts := slices.Sorted(maps.Keys(refusedTexts))
	eachTypeCall(t, refusedTextHeader, diagnostics.CodeFMTInvalidParams, typeTexts, func(t *testing.T, typeText string, messages []string) {
		if want := refusedTexts[typeText]; len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
		}
	})
}

func TestRefusedText_ObjectIsRefused(t *testing.T) {
	refused := map[string]string{
		"`x-${string & {a: string}}`":            "`{ a: string; }` is joined with `string`",
		"`x-${number & {a: string}}`":            "`{ a: string; }` is joined with `number`",
		"`x-${string & Date}`":                   "`Date` is joined with `string`",
		"Uppercase<string & {a: string}>":        "`{ a: string; }` is joined with `string`",
		"`x-${`y-${string & {a: string}}`}`":     "`{ a: string; }` is joined with `string`",
		"{id: `x-${string & {a: string}}`}":      "`id`: `{ a: string; }` is joined with `string`",
		"Record<`x-${string & {a: string}}`, 1>": "`{ a: string; }` is joined with `string`",
	}
	eachJoin(t, slices.Sorted(maps.Keys(refused)), func(t *testing.T, typeText string, messages []string) {
		if want := refused[typeText]; len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
		}
	})
}

// Every text, number or bigint format mion ships has a rule to lose, bar the three bare ones.
func TestRefusedText_EveryShippedFormat(t *testing.T) {
	typeTexts := []string{}
	for _, family := range append(slices.Collect(maps.Values(schemadoc.FormatFamilies)), slices.Collect(maps.Values(schemadoc.UUIDSpellings))...) {
		if !family.Temporal && family.Base != "Date" && family.Base != "URL" {
			typeTexts = append(typeTexts, "`x-${TF."+family.TypeAlias+"}`")
		}
	}
	slices.Sort(typeTexts)
	eachTypeCall(t, "", diagnostics.CodeFMTInvalidParams, typeTexts, func(t *testing.T, typeText string, messages []string) {
		hasRule := !slices.Contains([]string{"`x-${TF.String}`", "`x-${TF.Number}`", "`x-${TF.BigInt}`"}, typeText)
		if hasRule != (len(messages) == 1) {
			t.Errorf("%s: refused = %v, got %q", typeText, hasRule, messages)
		}
	})
}

// A format beside the template covers the whole text.
func TestRefusedText_WholeTextBuilds(t *testing.T) {
	typeTexts := []string{
		"`id-${string}` & TF.String<{maxLength: 6}>", "Uppercase<string> & TF.String<{maxLength: 6}>", "`x-${string & Brand}` & TF.Email",
		"{id: `id-${number}` & TF.String<{maxLength: 6}>}",
	}
	eachTypeCall(t, refusedTextHeader, diagnostics.CodeFMTInvalidParams, typeTexts, requireNoJoin)
	eachTypeCall(t, refusedTextHeader, diagnostics.CodeObjectJoinedWithPrimitive, typeTexts, requireNoJoin)
}

func TestRefusedText_Builder(t *testing.T) {
	for _, call := range []string{
		"export const _ = createValidateFn(RT.object({id: RT.templateLiteral(['x-', TF.email()])}));",
		"export const _ = getRunTypeId(RT.object({id: RT.templateLiteral(['x-', TF.email()])}));",
	} {
		messages := optionMessages(t, protocol.OpScanFiles, call)
		if len(messages) != 1 || !strings.Contains(messages[0], diagnostics.CodeFMTInvalidParams+" `id`: `TF.Email` is inside `x-${string}`") {
			t.Errorf("%s: want one message, got %q", call, messages)
		}
	}
}

// A refused text shares no id with the type it is checked as. Its id is the same in both call shapes and from a builder.
func TestRefusedText_HasItsOwnID(t *testing.T) {
	session := setupInline(t, map[string]string{"a.ts": optionsHeader + "declare const mail: `x-${TF.Email}`;\ndeclare const text: `x-${string}`;\n" +
		"getRunTypeId<`x-${TF.Email}`>();\ngetRunTypeId(mail);\ngetRunTypeId(RT.templateLiteral(['x-', TF.email()]));\n" +
		"getRunTypeId<`x-${string}`>();\ngetRunTypeId(text);\ngetRunTypeId<`x-${TF.Int8}`>();\n"})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
	if response.Error != "" || len(response.Sites) != 6 {
		t.Fatalf("want 6 sites, got %d, %q", len(response.Sites), response.Error)
	}
	ids := response.Sites
	if ids[0].ID != ids[1].ID || ids[0].ID != ids[2].ID || ids[3].ID != ids[4].ID || ids[0].ID == ids[3].ID || ids[0].ID == ids[5].ID {
		t.Errorf("ids: %v", ids)
	}
	for _, node := range response.RunTypes {
		if node.ID == ids[0].ID && (node.Kind != reflection.KindTemplateLiteral || node.FormatAnnotation == nil) {
			t.Errorf("want a template with a refused format, got %+v", node)
		}
	}
}

// Both walks must read the base alike: the brand beside the format is a number in the node too.
func TestRefusedText_KeepsTheOtherParts(t *testing.T) {
	_, node := resolveInline(t, optionsHeader+refusedTextHeader+"getRunTypeId<`x-${TF.Email}-${number & Brand}`>();\n")
	placeholders := node.Literal.(map[string]any)["templateLiteral"]
	if printed := fmt.Sprintf("%+v", placeholders); !strings.Contains(printed, "map[kind:5] map[kind:6]") {
		t.Errorf("got %s", printed)
	}
}

func TestTemplate_BuilderSharesTheIDOfItsType(t *testing.T) {
	pairs := []struct{ typeText, builder string }{
		{"`x-${bigint}`", "RT.templateLiteral(['x-', TF.bigInt()])"},
		{"`x-${string & Brand}`", "RT.templateLiteral(['x-', RT.intersection(TF.string(), RT.object({__brand: RT.literal('B')}))])"},
		{"`x-${FormatBrand<'own', {limit: 5}> & string}`", "RT.templateLiteral(['x-', own])"},
		{"`x-${TF.Int8}`", "RT.templateLiteral(['x-', TF.int8()])"},
	}
	source := refusedTextHeader + "declare const own: import('@mionjs/run-types').RunType<FormatBrand<'own', {limit: 5}> & string>;\n"
	for _, pair := range pairs {
		source += "getRunTypeId<" + pair.typeText + ">();\ngetRunTypeId(" + pair.builder + ");\n"
	}
	sites, _ := scanJoin(t, source)
	for index, pair := range pairs {
		if sites[2*index].ID != sites[2*index+1].ID {
			t.Errorf("%s: id %s, its builder %s", pair.typeText, sites[2*index].ID, sites[2*index+1].ID)
		}
	}
}
