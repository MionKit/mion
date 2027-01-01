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
	return strings.Join([]string{member, first, second, readAs, firstValue, secondValue}, " ")
}

var prices = conflictMessage("", "Uppercase<string>", "string", "any text", "number", "string | number")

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
	"Two<`a${string}` & `${string}b`, number, string, Date>": "string any text",
	// Generics and aliases: the message has the written types, in one order.
	"Two<Uppercase<string>, number, string, Date>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"Two<string, Date, Uppercase<string>, number>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"Two<Code, Date, Zip, number>":                 conflictMessage("", `string & { readonly __brand: "Code"; }`, `string & { readonly __brand: "Zip"; }`, "any text", "Date", "number"),
	// A member with no value to read takes no part, the other two do.
	"Two<Uppercase<string>, number, string, Date> & Record<Code, () => void>": conflictMessage("", "Uppercase<string>", "string", "any text", "number", "Date"),
	"{[key: Uppercase<string>]: never; [key: string]: number}":                conflictMessage("", "Uppercase<string>", "string", "any text", "never", "number"),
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
		want := "1 " + diagnostics.CodeKeyRulesConflict + " `n`:  Uppercase<string> string any text number Date"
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

func TestKeyRules_MessageText(t *testing.T) {
	message := diagnostics.Format(diagnostics.New(diagnostics.CodeKeyRulesConflict, diagnostics.Site{}, "`shop`: ", "Uppercase<string>", "string", "any text", "number", "string | number"), false)
	want := "`shop`: Keys `Uppercase<string>` and `string` are both read as any text, but their values differ: `number` and `string | number`."
	if !strings.Contains(message, want) {
		t.Errorf("want %q, got %q", want, message)
	}
}
