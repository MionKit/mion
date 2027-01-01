package resolver_test

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const joinsHeader = `declare const tag: unique symbol;
declare class Box {private secret: string; open(): void}
enum Num {A, B}
enum Text {A = 'a', B = 'b'}
interface Page<Item> {items: Item[]; next: Item & number}
type ArkBrand<Base, Id> = {readonly ' brand': [Base, Id]};
type Plain = {a: string} & number;
`

// joinCalls stay on one line each: eachTypeCall finds the type of a message by its line.
var joinCalls = map[string]func(index int, typeText string) string{
	"static": func(_ int, typeText string) string { return "getRunTypeId<" + typeText + ">();" },
	"reflect": func(index int, typeText string) string {
		return fmt.Sprintf("declare const value%d: %s; getRunTypeId(value%d);", index, typeText, index)
	},
	"factory": func(index int, typeText string) string {
		return fmt.Sprintf("export const check%d = createValidateFn<%s>();", index, typeText)
	},
}

func eachJoin(t *testing.T, typeTexts []string, check func(t *testing.T, typeText string, messages []string)) {
	eachTypeCall(t, joinsHeader, diagnostics.CodeObjectJoinedWithPrimitive, typeTexts, check)
}

// eachTypeCall checks the messages of one code for every type, in every call shape.
func eachTypeCall(t *testing.T, header, code string, typeTexts []string, check func(t *testing.T, typeText string, messages []string)) {
	for shape, call := range joinCalls {
		t.Run(shape, func(t *testing.T) {
			lines := make([]string, len(typeTexts))
			for index, typeText := range typeTexts {
				lines[index] = call(index, typeText)
			}
			byLine := map[int][]string{}
			for _, message := range optionMessages(t, protocol.OpScanFiles, header+strings.Join(lines, "\n")) {
				place, join, found := strings.Cut(message, " "+code+" ")
				line, err := strconv.Atoi(place)
				if found && err == nil {
					index := line - strings.Count(header, "\n") - 1
					byLine[index] = append(byLine[index], join)
				}
			}
			for index, typeText := range typeTexts {
				check(t, typeText, byLine[index])
			}
		})
	}
}

func requireNoJoin(t *testing.T, typeText string, messages []string) {
	if len(messages) > 0 {
		t.Errorf("%s: want no message, got %q", typeText, messages)
	}
}

var refusedObjects = map[string]string{
	// Every primitive, its literals, enums, templates and formats.
	"string & {a: string}":                           "`{ a: string; }` is joined with `string`",
	"{a: string} & number":                           "`{ a: string; }` is joined with `number`",
	"bigint & {a: string}":                           "`{ a: string; }` is joined with `bigint`",
	"boolean & {a: string}":                          "`{ a: string; }` is joined with `boolean`",
	"symbol & {a: string}":                           "`{ a: string; }` is joined with `symbol`",
	"void & {a: string}":                             "`{ a: string; }` is joined with `void`",
	"typeof tag & {a: string}":                       "`{ a: string; }` is joined with `unique symbol`",
	"'x' & {a: string}":                              "`{ a: string; }` is joined with `\"x\"`",
	"5 & {a: string}":                                "`{ a: string; }` is joined with `5`",
	"5n & {a: string}":                               "`{ a: string; }` is joined with `5n`",
	"true & {a: string}":                             "`{ a: string; }` is joined with `boolean`",
	"Num & {a: string}":                              "`{ a: string; }` is joined with `Num`",
	"Text.A & {a: string}":                           "`{ a: string; }` is joined with `Text`",
	"`id-${string}` & {a: string}":                   "`{ a: string; }` is joined with ``id-${string}``",
	"Uppercase<string> & {a: string}":                "`{ a: string; }` is joined with `Uppercase<string>`",
	"TF.Email & {a: string}":                         "`{ a: string; }` is joined with `string`",
	"{a: TF.Number<{min: 5}>} & TF.Number<{min: 8}>": "`{ a: Number<{ min: 5; }, never>; }` is joined with `number`",
	"TF.BigInt<{min: 1n}> & {a: string}":             "`{ a: string; }` is joined with `bigint`",
	"Readonly<{id: string} & TF.StructuralBrand<'row', {}>> & string": "` is joined with `string`",
	// What is no brand.
	"string & Date":                         "`Date` is joined with `string`",
	"string & string[]":                     "`string[]` is joined with `string`",
	"number & Map<string, string>":          "`Map<string, string>` is joined with `number`",
	"number & (() => void)":                 "`() => void` is joined with `number`",
	"number & Box":                          "`Box` is joined with `number`",
	"string & Object":                       "`Object` is joined with `string`",
	"string & Record<string, unknown>":      "`Record<string, unknown>` is joined with `string`",
	"string & {length: number}":             "`{ length: number; }` is joined with `string`",
	"string & {brand: string}":              "`{ brand: string; }` is joined with `string`",
	"string & {isId: boolean}":              "`{ isId: boolean; }` is joined with `string`",
	"string & {isId?: boolean}":             "is joined with `string`",
	"string & {isId: boolean | 'x'}":        "is joined with `string`",
	"string & {a: never}":                   "`{ a: never; }` is joined with `string`",
	"string & {kg: [string]}":               "`{ kg: [string]; }` is joined with `string`",
	"string & {kg: {a: 'x'; b: number}}":    "` is joined with `string`",
	"string & {kg: 'a'[]}":                  "` is joined with `string`",
	"string & {__brand: 'x'; a: string}":    "`{ __brand: \"x\"; a: string; }` is joined with `string`",
	"string & {__brand: 'x'} & {a: string}": "`{ a: string; }` is joined with `string`",
	"string & {a: string} & Date":           "`Date` and `{ a: string; }` are joined with `string`",
	"string & ArkBrand<string, 'Id'>":       "`ArkBrand<string, \"Id\">` is joined with `string`",
	// Where it sits.
	"{n: Plain}":                        "`n`: `{ a: string; }` is joined with `number`",
	"{n?: Plain}":                       "`n`: `{ a: string; }` is joined with `number`",
	"Plain | string":                    "`{ a: string; }` is joined with `number`",
	"{deep: {list: Plain[]}}":           "`list`: `{ a: string; }` is joined with `number`",
	"[string, Plain]":                   "`{ a: string; }` is joined with `number`",
	"Map<string, Plain>":                "`{ a: string; }` is joined with `number`",
	"Page<{a: string}>":                 "`next`: `{ a: string; }` is joined with `number`",
	"(input: Plain) => string":          "`input`: `{ a: string; }` is joined with `number`",
	"(input: string) => Promise<Plain>": "`{ a: string; }` is joined with `number`",
	"{x: Plain; y: Plain | string}":     "`x`: `{ a: string; }` is joined with `number`",
	"{x: Plain | string; y: Plain}":     "`x`: `{ a: string; }` is joined with `number`",
	"{a: Plain; onSave: () => Plain}":   "`a`: `{ a: string; }` is joined with `number`",
	// TypeScript spreads a join over the arms of a union: still one join.
	"({a: string} | {b: string}) & string":       "`{ a: string; }` and `{ b: string; }` are joined with `string`",
	"{a: string} & (string | number)":            "`{ a: string; }` is joined with `number` and `string`",
	"{q?: ({a: string} | {b: string}) & string}": "`q`: `{ a: string; }` and `{ b: string; }` are joined with `string`",
}

func TestJoinedObject_IsRefused(t *testing.T) {
	eachJoin(t, slices.Sorted(maps.Keys(refusedObjects)), func(t *testing.T, typeText string, messages []string) {
		if want := refusedObjects[typeText]; len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
		}
	})
}

func TestJoinedObject_BrandsBuild(t *testing.T) {
	var typeTexts []string
	for _, brand := range []string{
		"{readonly __brand: 'Id'}", "{readonly __opaque__: string}", "{}", "Record<never, never>", "Record<string, never>",
		"{readonly [tag]: 'Id'}", "{readonly [tag]: {readonly Id: true}}", "{readonly [tag]: string}",
		"{kind: 'a' | 'b'}", "{tag?: 'x'}", "{isId: true}", "{level: 3}", "{size: 5n}", "{of: Num.A}", "{none: null}", "{length: 3}",
		"{unit?: ['kg']}", "{readonly '~effect/Brand': {readonly Id: 'Id'}}", "{unit: readonly ['kg', {deep: 1}]}",
	} {
		for _, primitive := range []string{"string", "number", "bigint", "boolean", "symbol", "'x'", "5", "5n", "true", "Num", "Text.A",
			"`id-${string}`", "Uppercase<string>", "TF.Email", "TF.Number<{min: 5}>", "TF.BigInt<{min: 1n}>"} {
			typeTexts = append(typeTexts, primitive+" & "+brand)
		}
	}
	typeTexts = append(typeTexts, "(string & {}) | 'a'", "`id-${string}` & string", "`id-${string}` & 'id-1'", "(() => void) & {__b: 1}",
		"{a: string} & {b: number}", "Date & {note: string}", "string[] & {note: string}", "TF.FormattedObject<{a: string}, {minProperties: 1}>",
		"TF.String<{maxLength: 5}, 'Id'>", "FormatBrand<'own', {limit: number}> & string")
	eachJoin(t, typeTexts, requireNoJoin)
}

// mion drops these members, so nothing reads the join.
func TestJoinedObject_DroppedPlacesSayNothing(t *testing.T) {
	eachJoin(t, []string{
		"{x: string; save(input: Plain): Plain}", "{x: string; save: (input: Plain) => Plain}", "{x: string; [tag]: Plain}",
		"{x: string; later: Promise<Plain>}", "string & {readonly __brand: Plain}", "{x: string} | (() => Plain)",
	}, requireNoJoin)
}

func TestJoinedObject_Builder(t *testing.T) {
	const call = "export const _ = createValidateFn(RT.object({n: RT.intersection(RT.object({a: TF.string()}), TF.number())}));"
	messages := optionMessages(t, protocol.OpScanFiles, call)
	if len(messages) != 1 || !strings.Contains(messages[0], diagnostics.CodeObjectJoinedWithPrimitive+" `n`: ") {
		t.Errorf("want one message, got %q", messages)
	}
}

func TestJoinedObject_TwoJoinsInAUnionStayApart(t *testing.T) {
	eachJoin(t, []string{"({a: string} & number) | ({b: string} & bigint)"}, func(t *testing.T, _ string, messages []string) {
		want := []string{"`{ a: string; }` is joined with `number`", "`{ b: string; }` is joined with `bigint`"}
		slices.Sort(messages)
		if !slices.EqualFunc(messages, want, strings.HasPrefix) {
			t.Errorf("want one message per join, got %q", messages)
		}
	})
}

// An empty bag asks for nothing, so the object beside it stays.
func TestEmptyBag_KeepsTheObjectBesideIt(t *testing.T) {
	sites, _ := scanJoin(t, `getRunTypeId<TF.FormattedSet<Set<string>, {}> & {note: string}>();
getRunTypeId<Set<string> & {note: string}>();
getRunTypeId<TF.FormattedMap<Map<string, string>, {}> & {note: string}>();
getRunTypeId<Map<string, string> & {note: string}>();
`)
	if sites[0].ID != sites[1].ID || sites[2].ID != sites[3].ID {
		t.Errorf("the object got lost: %v", sites)
	}
}

// A refused join shares no id with the primitive or with a brand.
func TestJoinedObject_HasItsOwnID(t *testing.T) {
	sites, _ := scanJoin(t, joinsHeader+`export const all = [
	getRunTypeId<{a: string} & number>(), getRunTypeId<number & {a: string}>(), getRunTypeId<{b: string} & number>(),
	getRunTypeId<number>(), getRunTypeId<number & {readonly __brand: 'a'}>(),
];
`)
	var ids []string
	for _, site := range sites {
		ids = append(ids, site.ID)
	}
	if len(ids) != 5 || ids[0] != ids[1] {
		t.Fatalf("the order of a join must not change its id, got %v", ids)
	}
	if distinct := slices.Compact(slices.Sorted(slices.Values(ids))); len(distinct) != 4 {
		t.Errorf("want 4 ids, got %v", ids)
	}
}
