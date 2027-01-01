package resolver_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const keyRulesHeader = `declare const tag: unique symbol;
type Code = string & {readonly __brand: 'Code'};
type Zip = string & {readonly __brand: 'Zip'};
type Age = number & {readonly __brand: 'Age'};
type Order = ` + "`id-${string}`" + ` & {readonly __brand: 'Order'};
type Dict<Key extends PropertyKey, Value> = Record<Key, Value>;
type Two<KeyA extends PropertyKey, A, KeyB extends PropertyKey, B> = Dict<KeyA, A> & Dict<KeyB, B>;
interface Prices {[key: Uppercase<string>]: number; [key: string]: number | string}
interface Base {[key: Uppercase<string>]: number}
interface Extended extends Base {[key: string]: number | string}
interface Tagged<Of> {name: string}
declare class Drawer<Of> {name: string}
declare class Shelf {[key: Uppercase<string>]: number; [key: string]: number | string}
type Same = {[key: Uppercase<string>]: number; [key: string]: number};
`

// conflictMessage writes the message from its args, which is all optionMessages gives.
func conflictMessage(member, first, second, readAs, firstValue, secondValue string) string {
	return strings.Join([]string{member, first, second, "are both read as", readAs, firstValue, secondValue}, " ")
}

var prices = conflictMessage("", "Uppercase<string>", "string", "any text", "number", "string | number")

// sharedMessage is conflictMessage for two keys that mion checks in different ways.
func sharedMessage(first, second, firstValue, secondValue string) string {
	return strings.Join([]string{first, second, "can both fit one key", firstValue, secondValue}, " ")
}

// keyRulesRefused has the args of the one message of each type.
var keyRulesRefused = map[string]string{
	"{[key: Uppercase<string>]: number; [key: string]: number | string}": prices,
	"{[key: string]: number | string; [key: Uppercase<string>]: number}": prices,
	"Prices":   prices,
	"Extended": prices,
	"Shelf":    prices,
	"{readonly [key: string]: number | string; [key: Uppercase<string>]: number}":                       prices,
	"{[key: Lowercase<string>]: number; [key: string]: number | string}":                                conflictMessage("", "Lowercase<string>", "string", "any text", "number", "string | number"),
	"{[key: Code]: number; [key: string]: number | string}":                                             conflictMessage("", "Code", "string", "any text", "number", "string | number"),
	"{[key: Code]: number; [key: Zip]: string}":                                                         conflictMessage("", "Code", "Zip", "any text", "number", "string"),
	"{[key: Zip]: string; [key: Code]: number}":                                                         conflictMessage("", "Code", "Zip", "any text", "number", "string"),
	"{[key: number]: string; [key: Age]: 'a'}":                                                          conflictMessage("", "Age", "number", "any number", "\"a\"", "string"),
	"{[key: `id-${string}`]: string; [key: Order]: 'a'}":                                                conflictMessage("", "Order", "`id-${string}`", "the same template", "\"a\"", "string"),
	"{[key: TF.Email]: string; [key: TF.Email & {readonly __brand: 'Work'}]: 'a'}":                      "the same format",
	"Two<TF.String<{maxLength: 5}>, string, TF.String<{maxLength: 5; generator: 'firstName'}>, number>": "the same format",
	// Two joined templates are read as text.
	"Two<`a${string}` & `${string}b`, number, string, Date>": "string are both read as any text",
	// Generics and aliases: the message has the written types, in one order.
	"Two<Uppercase<string>, number, string, Date>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"Two<string, Date, Uppercase<string>, number>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"Two<Code, Date, Zip, number>":                 conflictMessage("", `string & { readonly __brand: "Code"; }`, `string & { readonly __brand: "Zip"; }`, "any text", "Date", "number"),
	// A member with no value to read takes no part, the other two do.
	"Two<Uppercase<string>, number, string, Date> & Record<Code, () => void>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"{[key: Uppercase<string>]: never; [key: string]: number}":                conflictMessage("", "Uppercase<string>", "string", "any text", "never", "number"),
	// Two checks one key may pass, and no value is the narrower one.
	"{[key: `a${string}`]: number; [key: `${string}b`]: string}":                         sharedMessage("`${string}b`", "`a${string}`", "string", "number"),
	"{[key: `${string}b`]: string; [key: `a${string}`]: number}":                         sharedMessage("`${string}b`", "`a${string}`", "string", "number"),
	"Two<`a${string}`, Date, string, string>":                                            sharedMessage("`a${string}`", "string", "Date", "string"),
	"Two<`a${string}`, Date | string, `${string}b`, Date | number>":                      sharedMessage("`${string}b`", "`a${string}`", "number | Date", "string | Date"),
	"Two<`a${string}`, {a: number}, `${string}b`, {b: number}>":                          sharedMessage("`${string}b`", "`a${string}`", "{ b: number; }", "{ a: number; }"),
	"Two<number, {a: number}[], string, {b: number}[]>":                                  sharedMessage("number", "string", "{ a: number; }[]", "{ b: number; }[]"),
	"{[key: TF.String<{maxLength: 2}>]: Date; [key: TF.String<{maxLength: 9}>]: bigint}": "can both fit one key Date bigint",
	"{[key: TF.UUIDv4]: Date; [key: `a${string}`]: bigint}":                              sharedMessage("UUIDv4", "`a${string}`", "Date", "bigint"),
	// Where it sits.
	"{prices: Prices}":                     "`prices`: " + prices,
	"{prices?: Prices}":                    "`prices`: " + prices,
	"{deep: {list: Prices[]}}":             "`list`: " + prices,
	"[string, Prices]":                     prices,
	"Map<string, Prices>":                  prices,
	"Record<string, Prices>":               prices,
	"Prices | string":                      prices,
	"Prices | {kind: 'a'; list: string[]}": prices,
	"{a: Prices; save: () => Extended}":    "`a`: " + prices,
	"(input: Prices) => string":            "`input`: " + prices,
	"(input: string) => Promise<Prices>":   prices,
	"{name: 1; [key: Uppercase<string>]: number; [key: string]: number | string}": prices,
}

func TestKeyRules_ConflictIsRefused(t *testing.T) {
	eachTypeCall(t, keyRulesHeader, diagnostics.CodeKeyRulesConflict, slices.Sorted(maps.Keys(keyRulesRefused)), func(t *testing.T, typeText string, messages []string) {
		if want := strings.TrimSpace(keyRulesRefused[typeText]); len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
		}
	})
}

func TestKeyRules_TheseBuild(t *testing.T) {
	typeTexts := []string{
		// One value for both keys.
		"Same", "{[key: Code]: Date; [key: Zip]: Date; [key: string]: Date}", "{[key: number]: string; [key: Age]: string}",
		"{[key: Uppercase<string>]: number | 1; [key: string]: number}",
		// mion tells these keys apart.
		"{[key: string]: number | string; [key: number]: number}", "{[key: `id-${string}`]: number; [key: string]: number | string}",
		"{[key: TF.Email]: number; [key: string]: number | string}", "{[key: TF.Email]: number; [key: TF.UUIDv4]: string}",
		"{[key: TF.Int8]: 'a'; [key: number]: string}", "{[key: `a-${string}`]: number; [key: `b-${string}`]: string}",
		"{[key: `id-${string}`]: string; [key: `id-${string}` & TF.String<{maxLength: 6}>]: 'a'}",
		"{[key: TF.Email]: Date; [key: TF.UUIDv4]: string; [key: number]: bigint}", "{[key: `${number}x${number}`]: Date; [key: number]: string}", "{[key: `id-${string}`]: Date; [key: number]: string}",
		// One value is the narrower one, whichever key has it.
		"Two<string, number, number, number | string>", "Two<`a${string}`, number | string, `${string}b`, number>",
		"{[key: number]: {a: number}[]; [key: string]: {a: number; b?: string}[]}", "Two<string, any, number, Date>", "Two<`a${string}`, never, string, Date>",
		"Two<number, {a: number}, string, Record<string, number>>",
		// A member with no value to read takes no part.
		"Two<`a${string}`, () => void, `${string}b`, Date>",
		// TypeScript reads one rule.
		"Record<string, number> & Record<string, 1>",
		// Each arm of a union has one rule.
		"{[key: Uppercase<string>]: number} | {[key: string]: string}",
		"{a: {[key: Uppercase<string>]: number}; b: {[key: string]: string}}",
		// No function reads these.
		"{x: string; save(input: Prices): Prices}", "{x: string; [tag]: Prices}", "{x: string; later: Promise<Prices>}",
		"string & {readonly __brand: Prices}", "{x: string} | (() => Prices)",
		"Tagged<Prices>", "Drawer<Prices>",
		"{[key: symbol]: number; [key: string]: string}", "{[key: Uppercase<string>]: () => void; [key: string]: (() => void) | number}",
		// A property has its own type.
		"Record<'A' | 'B', number> & Record<string, number | string>",
	}
	eachTypeCall(t, keyRulesHeader, diagnostics.CodeKeyRulesConflict, typeTexts, requireNoJoin)
}

func TestKeyRules_Builder(t *testing.T) {
	for _, build := range []string{
		"RT.intersection(RT.record(getRunType<Uppercase<string>>(), TF.number()), RT.record(TF.string(), TF.date()))",
		"RT.intersection(RT.record(TF.string(), TF.date()), RT.record(getRunType<Uppercase<string>>(), TF.number()))",
	} {
		messages := optionMessages(t, protocol.OpScanFiles, "import {getRunType} from '@mionjs/run-types';export const _ = createValidateFn(RT.object({n: "+build+"}));")
		want := "1 " + diagnostics.CodeKeyRulesConflict + " `n`:  Uppercase<string> string are both read as any text number Date"
		if len(messages) != 1 || messages[0] != want {
			t.Errorf("want %q, got %q", want, messages)
		}
	}
}

// Types that only differ in their written keys each name their own, whichever file mion reads first.
func TestKeyRules_MessageNamesItsOwnKeys(t *testing.T) {
	upper := "getRunTypeId<{[key: Uppercase<string>]: number; [key: string]: Date}>();"
	lower := "getRunTypeId<{[key: string]: Date; [key: Lowercase<string>]: number}>();"
	for _, body := range []string{upper + "\n" + lower, lower + "\n" + upper} {
		var named []string
		for _, message := range optionMessages(t, protocol.OpScanFiles, body) {
			line := strings.Split(body, "\n")[int(message[0]-'1')]
			key := "Uppercase<string>"
			if line == lower {
				key = "Lowercase<string>"
			}
			if strings.Contains(message, key) {
				named = append(named, message)
			}
		}
		if len(named) != 2 {
			t.Errorf("want each call to name its own key, got %q", named)
		}
	}
}

// `Uppercase<string>` has the id of `string` and fits other values, so the object ids must differ.
func TestKeyRules_FitIsInTheID(t *testing.T) {
	refused := "{[key: `a${string}`]: {x: Uppercase<string>}; [key: `${string}b`]: {x: string; y: number}}"
	builds := "{[key: `a${string}`]: {x: string}; [key: `${string}b`]: {x: string; y: number}}"
	for _, types := range [][]string{{refused, builds}, {builds, refused}} {
		sites, _ := scanJoin(t, "getRunTypeId<"+types[0]+">();\ngetRunTypeId<"+types[1]+">();\ndeclare const value: "+types[1]+";\ngetRunTypeId(value);\n")
		if sites[0].ID == sites[1].ID || sites[1].ID != sites[2].ID {
			t.Errorf("%v: want an id for each type, got %v", types, sites)
		}
		eachTypeCall(t, keyRulesHeader, diagnostics.CodeKeyRulesConflict, types, func(t *testing.T, typeText string, messages []string) {
			if (len(messages) == 1) != (typeText == refused) {
				t.Errorf("%s: got %q", typeText, messages)
			}
		})
	}
}

// Only a refused type's id holds the written keys.
func TestKeyRules_OneValueKeepsTheID(t *testing.T) {
	sites, _ := scanJoin(t, `interface Up {[key: Uppercase<string>]: {next: Up}; [key: string]: {next: Up}}
interface Low {[key: Lowercase<string>]: {next: Low}; [key: string]: {next: Low}}
declare const up: Up;
getRunTypeId<{[key: Uppercase<string>]: number; [key: string]: number}>();
getRunTypeId<{[key: string]: number; [key: Lowercase<string>]: number}>();
getRunTypeId<Up>();
getRunTypeId(up);
getRunTypeId<Low>();
getRunTypeId<{[key: Uppercase<string>]: number; [key: string]: number | string}>();
getRunTypeId<{[key: Lowercase<string>]: number; [key: string]: number | string}>();
`)
	if sites[0].ID != sites[1].ID || sites[2].ID != sites[3].ID || sites[2].ID != sites[4].ID || sites[5].ID == sites[6].ID {
		t.Errorf("want one id for the first two, one for the next three and two for the others, got %v", sites)
	}
}

// Both written orders of two rules give one id and one text of each function.
func TestKeyRules_OneFunctionForBothOrders(t *testing.T) {
	rules := [][]string{
		{"Record<`id-${string}`, number | string>", "Record<`${string}-1`, number>"},
		{"Record<`a-${string}`, number | string>", "Record<`b-${string}`, number>"},
		{"Record<`a${string}`, Date | number>", "Record<`a${string}` & TF.String<{maxLength: 6}>, Date>"},
		{"Record<string, number>", "Record<number, number | string>"},
		// Each value fits the other, so the key ids decide.
		{"Record<`id-${string}`, {a: number; b?: string | Date}>", "Record<`${string}-1`, {a: number; c?: string | Date}>"},
		{"Record<`a${string}`, {a: Date}>", "Record<`${string}b`, {a: Date; b: bigint}>", "Record<string, {a: Date; b: bigint; c: 1}>"},
	}
	functions := []string{"createValidateFn", "createGetValidationErrorsFn", "createParseFn", "createJsonParseFn", "createJsonEncoderFn", "createJsonDecoderFn", "createRemoveUnknownKeysFn", "createFormatTransformFn", "createJsonSchemaFn", "createMockDataFn"}
	build := func(rules []string) map[string]string {
		source := "import {createMockDataFn} from '@mionjs/run-types/mocking';\nimport {" + strings.Join(functions[:len(functions)-1], ", ") + "} from '@mionjs/run-types';\nimport type * as TF from '@mionjs/run-types/formats';\n" +
			"type Rules = " + strings.Join(rules, " & ") + ";\ndeclare const rules: Rules;\n"
		for _, function := range functions {
			source += function + "<Rules>();\n"
		}
		source += "createValidateFn(rules);\n"
		response := setupInline(t, map[string]string{"a.ts": source}).Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
		if response.Error != "" || slices.ContainsFunc(response.Diagnostics, func(diag diagnostics.Diagnostic) bool { return diag.Code == diagnostics.CodeKeyRulesConflict }) {
			t.Fatal(response.Error, response.Diagnostics)
		}
		return response.EntryModules
	}
	for _, written := range rules {
		first := build(written)
		slices.Reverse(written)
		second := build(written)
		if len(first) < len(functions) || len(first) != len(second) {
			t.Errorf("%v: %d and %d modules", written, len(first), len(second))
		}
		for name, text := range first {
			// The type table keeps the written order, as it does for properties.
			if second[name] != text && !strings.HasPrefix(name, "rt/") {
				t.Errorf("%v: %s differs:\n%s\n%s", written, name, text, second[name])
			}
		}
	}
}

func TestKeyRules_MessageText(t *testing.T) {
	message := diagnostics.Format(diagnostics.New(diagnostics.CodeKeyRulesConflict, diagnostics.Site{}, "`shop`: ", "Uppercase<string>", "string", "are both read as any text", "number", "string | number"), false)
	want := "`shop`: Keys `Uppercase<string>` and `string` are both read as any text, but their values differ: `number` and `string | number`."
	if !strings.Contains(message, want) {
		t.Errorf("want %q, got %q", want, message)
	}
}
