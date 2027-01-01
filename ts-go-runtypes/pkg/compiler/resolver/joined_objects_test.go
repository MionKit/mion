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
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const joinsHeader = `declare const tag: unique symbol;
declare class Box {private secret: string; open(): void}
enum Num {A, B}
enum Text {A = 'a', B = 'b'}
interface SubDate extends Date {name: string}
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
	"factory value": func(index int, typeText string) string {
		return fmt.Sprintf("declare const value%d: %s; export const check%d = createValidateFn(value%d);", index, typeText, index, index)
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
	"{a: string} & (string | Date)":              "`{ a: string; }` is joined with `string`",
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
		"{a: string} & {b: number}", "TF.FormattedObject<{a: string}, {minProperties: 1}>",
		"TF.String<{maxLength: 5}, 'Id'>", "FormatBrand<'own', {limit: number}> & string")
	eachJoin(t, typeTexts, requireNoJoin)
}

var refusedBuiltins = map[string]string{
	"Date & {name: string}":                            "`{ name: string; }` is joined with `Date`",
	"{name: string} & Date":                            "`{ name: string; }` is joined with `Date`",
	"URL & {name: string}":                             "`{ name: string; }` is joined with `URL`",
	"Map<string, number> & {go(): void}":               "`{ go(): void; }` is joined with `Map<string, number>`",
	"Set<string> & {name: string}":                     "`{ name: string; }` is joined with `Set<string>`",
	"ReadonlySet<string> & {name: string}":             "`{ name: string; }` is joined with `ReadonlySet<string>`",
	"string[] & {total: number}":                       "`{ total: number; }` is joined with `string[]`",
	"[string] & {total: number}":                       "`{ total: number; }` is joined with `[string]`",
	"[string] & [unknown] & {total: number}":           "`{ total: number; }` is joined with `[string]`",
	"TF.Date<{min: 'now'}> & {name: string}":           "`{ name: string; }` is joined with `Date`",
	"TF.FormattedArray<string[], {minItems: 1}> & Box": "`Box` is joined with `string[]`",
	"Date & {[key: string]: unknown}":                  "is joined with `Date`",
	"Date & {readonly __brand: 'x'} & {name: string}":  "`{ name: string; }` is joined with `Date`",
	"Date & {name: string} & {size: number}":           "`{ name: string; }` and `{ size: number; }` are joined with `Date`",
	// Two built-ins.
	"Date & Map<string, number>":                        "`Map<string, number>` is joined with `Date`",
	"Map<string, number> & Date":                        "`Map<string, number>` is joined with `Date`",
	"Date & SubDate":                                    "`SubDate` is joined with `Date`",
	"Date & RegExp":                                     "`RegExp` is joined with `Date`",
	"string[] & readonly number[]":                      "`string[]` is joined with `readonly number[]`",
	"string[] & number[]":                               "`string[]` is joined with `number[]`",
	"Map<string, number> & Map<string, string>":         "`Map<string, string>` is joined with `Map<string, number>`",
	"Map<string, number> & ReadonlyMap<string, string>": "`ReadonlyMap<string, string>` is joined with `Map<string, number>`",
	// Where it sits.
	"{d: Date & {name: string}}":                    "`d`: `{ name: string; }` is joined with `Date`",
	"(Date & {name: string})[]":                     "`{ name: string; }` is joined with `Date`",
	"Map<string, Date & {name: string}> & {__b: 1}": "`{ name: string; }` is joined with `Date`",
	"(Date & {name: string})[] & {__b: 1}":          "`{ name: string; }` is joined with `Date`",
	"string | (Date & {name: string})":              "`{ name: string; }` is joined with `Date`",
	"{a: string} & (string | Date)":                 "`{ a: string; }` is joined with `Date`",
	"({a: string} | {b: string}) & Date":            "`{ a: string; }` and `{ b: string; }` are joined with `Date`",
}

func TestJoinedBuiltin_IsRefused(t *testing.T) {
	typeTexts := slices.Sorted(maps.Keys(refusedBuiltins))
	eachTypeCall(t, joinsHeader, diagnostics.CodeObjectJoinedWithBuiltin, typeTexts, func(t *testing.T, typeText string, messages []string) {
		if want := refusedBuiltins[typeText]; len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
		}
	})
}

// Brands of a built-in, and what is no data or an own type whatever it is joined with.
func TestJoinedBuiltin_BuildsWithoutAMessage(t *testing.T) {
	var typeTexts []string
	for _, brand := range []string{
		"{readonly __brand: 'Id'}", "{__b?: 1}", "{readonly [tag]: 'Id'}", "{__brand: 'x'; __more: 1}", "{unit?: ['kg', 1]}", "{kind: 'a'}",
		"{}", "object", "Record<string, never>", "{length: 3}", "{0: 'a'}", "{size: 1}", "{__a: 1} & {__c: 2}",
	} {
		for _, base := range []string{"Date", "URL", "Map<string, number>", "ReadonlyMap<string, number>", "Set<string>", "string[]", "readonly string[]",
			"[string, number?]", "TF.Date<{min: 'now'}>", "TF.FormattedArray<string[], {minItems: 1}>", "RegExp", "Promise<string>", "Uint8Array"} {
			typeTexts = append(typeTexts, base+" & "+brand)
		}
	}
	typeTexts = append(typeTexts, "Promise<string> & {cancel(): void}", "RegExp & {name: string}", "Uint8Array & {name: string}",
		"Error & {code: string}", "Error & {code: 'ENOENT'}", "Blob & {__b: 1}", "Box & {name: string}",
		"Map<string, number> & ReadonlyMap<string, number>", "[string] & [unknown]",
		"ReadonlyMap<string, number> & ReadonlyMap<string, number | string> & Map<string, number>",
		"string[] & readonly string[]", "readonly unknown[] & string[]", "{x: string; [tag]: Date & {name: string}}",
		"{x: string; save(at: Date & {name: string}): void}")
	eachTypeCall(t, joinsHeader, diagnostics.CodeObjectJoinedWithBuiltin, typeTexts, requireNoJoin)
}

// Types of one number have one id.
var joinedIDs = []struct {
	group    int
	typeText string
}{
	{0, "Date"}, {0, "Date & {}"}, {0, "Date & object"}, {1, "Date & {__b: 1}"}, {2, "Date & {__b: 2}"},
	{3, "Date & {__b: 1} & {__c: 2}"}, {3, "{__c: 2} & {__b: 1} & Date"}, {4, "Date & {name: string}"}, {4, "{name: string} & Date"},
	{5, "Date & Map<string, number>"}, {5, "Map<string, number> & Date"}, {6, "[string] & [unknown] & {__b: 1}"}, {6, "{__b: 1} & [string]"},
	{7, "[string]"}, {8, "string[]"}, {8, "readonly string[] & string[]"}, {9, "string[] & {__b: 1}"},
	{10, "[string] & [unknown] & {n: number}"}, {10, "[unknown] & [string] & {n: number}"},
}

func joinedSiteIDs(t *testing.T, call func(index int, typeText string) string) []string {
	t.Helper()
	source := joinsHeader
	for index, row := range joinedIDs {
		source += call(index, row.typeText) + "\n"
	}
	sites, _ := scanJoin(t, source)
	if len(sites) != len(joinedIDs) {
		t.Fatalf("want %d sites, got %d", len(joinedIDs), len(sites))
	}
	ids := make([]string, len(sites))
	for index, site := range sites {
		ids[index] = site.ID
		for other := range index {
			if same := ids[index] == ids[other]; same != (joinedIDs[index].group == joinedIDs[other].group) {
				t.Errorf("%s and %s: one id = %v, want %v", joinedIDs[other].typeText, joinedIDs[index].typeText, same, !same)
			}
		}
	}
	return ids
}

func TestJoinedBuiltin_IdsStatic(t *testing.T) {
	joinedSiteIDs(t, joinCalls["static"])
}

func TestJoinedBuiltin_IdsReflect(t *testing.T) {
	if got, want := joinedSiteIDs(t, joinCalls["reflect"]), joinedSiteIDs(t, joinCalls["static"]); !slices.Equal(got, want) {
		t.Errorf("the two call shapes differ: %q and %q", got, want)
	}
}

// A conflict of two tuples is the one never node, which must not keep a brand.
func TestJoinedBuiltin_NeverHoldsNoBrand(t *testing.T) {
	session := setupInline(t, map[string]string{
		"a.ts": optionsHeader + "getRunTypeId<[string] & [number] & {__b: 1}>();\ngetRunTypeId<never>();\n"})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
	if len(response.Sites) != 2 || response.Sites[0].ID != response.Sites[1].ID {
		t.Fatalf("want two sites of one id, got %+v", response.Sites)
	}
	for _, runType := range response.RunTypes {
		if runType.Kind == reflection.KindNever && len(runType.TypeMeta) > 0 {
			t.Errorf("never holds a brand: %+v", runType.TypeMeta)
		}
	}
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
	sites, _ := scanJoin(t, `getRunTypeId<TF.FormattedSet<Set<string>, {}> & {__note: 1}>();
getRunTypeId<Set<string> & {__note: 1}>();
getRunTypeId<TF.FormattedObject<{id: string}, {}> & {note: string}>();
getRunTypeId<{id: string} & {note: string}>();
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
