package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	_ "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/all"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// Every rule on every type that can carry it is checked or refused, whichever function the site asks for.
// The values refused on a class, array or tuple: packages/run-types/test/features/objectRuleValues.test.ts.

const ruleDecls = `import {createValidateFn, createGetValidationErrorsFn, createParseFn, createJsonParseFn, createJsonEncoderFn, createJsonDecoderFn, createJsonSchemaFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as TF from '@mionjs/run-types/formats';
class RuleBox { a = 1; b = 2 }
interface RuleShape { a: number; b: number }
interface RuleList extends Array<number> {}
class RuleListClass extends Array<number> {}
class RuleMap extends Map<string, number> {}
class RuleSet extends Set<string> {}
`

var ruleFactories = []string{"createValidateFn", "createGetValidationErrorsFn", "createParseFn", "createMockDataFn", "createJsonSchemaFn"}

var objectRules = []string{
	`{minProperties: 1}`,
	`{maxProperties: 5}`,
	`{closed: ['a', 'b']}`,
	`{patternProperties: {'^a': number}}`,
	`{propertyNames: TF.String<{maxLength: 3}>}`,
}

var collectionRules = []string{`{minItems: 1}`, `{maxItems: 5}`, `{uniqueItems: true}`, `{contains: 5}`}

var mapRules = []string{`{minItems: 1}`, `{maxItems: 5}`, `{uniqueItems: true}`, `{contains: [string, 5]}`}

type ruleRow struct {
	wrapper string
	base    string
	rules   []string
	refused bool
}

var ruleRows = []ruleRow{
	{"FormattedObject", "RuleShape", objectRules, false},
	{"FormattedObject", "{a: number; b: number}", objectRules, false},
	{"FormattedObject", "Record<string, number>", objectRules, false},
	{"FormattedObject", "object", objectRules, false},
	{"FormattedObject", "RuleBox", objectRules, false},
	{"FormattedObject", "number[]", objectRules, false},
	{"FormattedObject", "[number, number]", objectRules, false},
	{"FormattedObject", "Map<string, number>", objectRules, true},
	{"FormattedObject", "Set<string>", objectRules, true},
	{"FormattedObject", "Date", objectRules, true},
	{"FormattedObject", "URL", objectRules, true},
	{"FormattedObject", "Temporal.Instant", objectRules, true},
	{"FormattedObject", "Temporal.PlainDate", objectRules, true},
	{"FormattedArray", "number[]", collectionRules, false},
	{"FormattedArray", "[number, number]", collectionRules, false},
	{"FormattedArray", "RuleList", collectionRules, false},
	{"FormattedArray", "RuleListClass", collectionRules, true},
	{"FormattedSet", "Set<number>", collectionRules, false},
	{"FormattedSet", "RuleSet", collectionRules, true},
	{"FormattedMap", "Map<string, number>", mapRules, false},
	{"FormattedMap", "RuleMap", mapRules, true},
	// A key rule beside a collection rule of the same Map or Set.
	{"FormattedObject", "TF.FormattedMap<Map<string, number>, {minItems: 1}>", objectRules[3:], true},
	{"FormattedObject", "TF.FormattedSet<Set<string>, {minItems: 1}>", objectRules[3:], true},
}

// refusedRuleLines keys each message by its call's index.
func refusedRuleLines(t *testing.T, calls []string) map[int]string {
	t.Helper()
	session := setupInline(t, map[string]string{"a.ts": ruleDecls + strings.Join(calls, "\n") + "\n"})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	firstCall := strings.Count(ruleDecls, "\n") + 1
	byLine := map[int]string{}
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Code == diagnostics.CodeFMTInvalidParams || diagnostic.Code == diagnostics.CodeObjectJoinedWithBuiltin {
			byLine[diagnostic.Site.StartLine-firstCall] = diagnostic.Args[0]
		}
	}
	return byLine
}

func checkRuleRows(t *testing.T, rows []ruleRow, wrap string, call func(factory, typeText string, index int) string) {
	t.Helper()
	var calls, names []string
	var refused []string
	for _, row := range rows {
		want := ""
		if row.refused {
			want = "collection rules ("
			if row.wrapper == "FormattedObject" {
				want = "object rules ("
			} else if strings.HasPrefix(row.base, "Rule") {
				want = "`" + row.base + "` is joined with "
			}
		}
		for _, rule := range row.rules {
			for _, factory := range ruleFactories {
				typeText := strings.Replace(wrap, "X", fmt.Sprintf("TF.%s<%s, %s>", row.wrapper, row.base, rule), 1)
				calls = append(calls, call(factory, typeText, len(calls)))
				names = append(names, factory+" of "+typeText)
				refused = append(refused, want)
			}
		}
	}
	reported := refusedRuleLines(t, calls)
	for index, name := range names {
		message, found := reported[index]
		switch {
		case refused[index] == "" && found:
			t.Errorf("%s: checked, so it must build; got %q", name, message)
		case refused[index] != "" && !strings.Contains(message, refused[index]):
			t.Errorf("%s: want a message with %q, got %q", name, refused[index], message)
		}
	}
}

func staticRuleCall(factory, typeText string, index int) string {
	return fmt.Sprintf("export const f%d = %s<%s>();", index, factory, typeText)
}

func valueRuleCall(factory, typeText string, index int) string {
	return fmt.Sprintf("declare const v%d: %s; export const f%d = %s(v%d);", index, typeText, index, factory, index)
}

func TestRules_CheckedOrRefusedOnEveryBase_Static(t *testing.T) {
	checkRuleRows(t, ruleRows, "X", staticRuleCall)
}

func TestRules_CheckedOrRefusedOnEveryBase_Value(t *testing.T) {
	checkRuleRows(t, ruleRows, "X", valueRuleCall)
}

// One rule is enough where only the wrap changes.
func oneRulePerRow(allRows []ruleRow) []ruleRow {
	rows := slices.Clone(allRows)
	for index := range rows {
		rows[index].rules = rows[index].rules[:1]
	}
	return rows
}

var ruleNestings = []string{"{deep: X}", "(X)[]", "X | string", "Map<string, X>"}

func TestRules_CheckedOrRefusedOneLevelDeeper_Static(t *testing.T) {
	for _, wrap := range ruleNestings {
		checkRuleRows(t, oneRulePerRow(ruleRows), wrap, staticRuleCall)
	}
}

func TestRules_CheckedOrRefusedOneLevelDeeper_Value(t *testing.T) {
	for _, wrap := range ruleNestings {
		checkRuleRows(t, oneRulePerRow(ruleRows), wrap, valueRuleCall)
	}
}

// `Readonly` keeps the rules of what it copies; TestPartialBuiltin_IsRefused has `Partial` of a collection.
var mappedRuleRows = []ruleRow{
	{"FormattedObject", "RuleShape", objectRules, false},
	{"FormattedObject", "{}", objectRules[1:], false}, // minProperties: TestRules_MinimumOverTheDeclaredKeys
	{"FormattedObject", "Record<string, number>", objectRules, false},
	{"FormattedObject", "RuleBox", objectRules, false},
	{"FormattedArray", "number[]", collectionRules, false},
	{"FormattedArray", "[number, number]", collectionRules, false},
	{"FormattedSet", "Set<number>", collectionRules, false},
	{"FormattedMap", "Map<string, number>", mapRules, false},
}

func checkMappedRuleRows(t *testing.T, call func(factory, typeText string, index int) string) {
	t.Helper()
	checkRuleRows(t, mappedRuleRows, "Readonly<X>", call)
	for _, wrap := range []string{"{deep: Readonly<X>}", "Readonly<X>[]"} {
		checkRuleRows(t, oneRulePerRow(mappedRuleRows), wrap, call)
	}
	checkRuleRows(t, slices.DeleteFunc(oneRulePerRow(mappedRuleRows), func(row ruleRow) bool { return row.wrapper != "FormattedObject" }), "Partial<X>", call)
	// An interface that adds nothing keeps the rules of what it extends.
	checkRuleRows(t, oneRulePerRow(mappedRuleRows), "X", func(factory, typeText string, index int) string {
		name := fmt.Sprintf("Extending%d", index)
		return fmt.Sprintf("interface %s extends %s {} ", name, typeText) + call(factory, name, index)
	})
}

func TestRules_CheckedOrRefusedOnAMappedBase_Static(t *testing.T) {
	checkMappedRuleRows(t, staticRuleCall)
}

func TestRules_CheckedOrRefusedOnAMappedBase_Value(t *testing.T) {
	checkMappedRuleRows(t, valueRuleCall)
}

// The functions that drop undeclared keys can never return enough of them; the others see the whole value.
func checkMinimumOverTheDeclaredKeys(t *testing.T, call func(factory, typeText string, index int) string) {
	t.Helper()
	dropping := []string{"createParseFn", "createJsonParseFn", "createJsonEncoderFn", "createJsonDecoderFn"}
	keeping := []string{"createValidateFn", "createGetValidationErrorsFn", "createMockDataFn", "createJsonSchemaFn"}
	var calls []string
	var refused []bool
	add := func(factories []string, wrap, rules string, want bool) {
		for _, factory := range factories {
			calls = append(calls, call(factory, strings.ReplaceAll(wrap, "X", "TF.FormattedObject<"+rules+">"), len(calls)))
			refused = append(refused, want)
		}
	}
	for _, wrap := range []string{"X", "Readonly<X>", "{deep: X}", "{deep?: X}", "(X)[]", "[X]", "X | string", "X | {id: string}", "X | [number]", "Map<string, X>", "Record<string, X>"} {
		add(dropping, wrap, "{}, {minProperties: 1}", true)
		add(keeping, wrap, "{}, {minProperties: 1}", false)
	}
	add(dropping, "X", "{a: number; b?: number}, {minProperties: 3}", true)
	for _, enoughKeys := range []string{
		"{a: number; b?: number}, {minProperties: 2}",
		"object, {minProperties: 1}",
		"Record<string, number>, {minProperties: 1}",
		"{}, {minProperties: 1; patternProperties: {'^a': number}}",
		"{}, {maxProperties: 1}",
		"RuleBox, {minProperties: 3}", // a class serializer may add keys on restore
	} {
		add(dropping, "X", enoughKeys, false)
	}
	reported := refusedRuleLines(t, calls)
	for index, line := range calls {
		if found := strings.HasPrefix(reported[index], "`minProperties` asks for more keys"); found != refused[index] {
			t.Errorf("%s: refused %v, want %v (%q)", line, found, refused[index], reported[index])
		}
	}
}

func TestRules_MinimumOverTheDeclaredKeys_Static(t *testing.T) {
	checkMinimumOverTheDeclaredKeys(t, staticRuleCall)
}

func TestRules_MinimumOverTheDeclaredKeys_Value(t *testing.T) {
	checkMinimumOverTheDeclaredKeys(t, valueRuleCall)
}

func TestRules_MinimumOverTheDeclaredKeys_MutateKeepsThem(t *testing.T) {
	var calls []string
	for _, factory := range []string{"createParseFn", "createJsonParseFn", "createJsonEncoderFn", "createJsonDecoderFn"} {
		calls = append(calls,
			fmt.Sprintf("%s<TF.FormattedObject<{}, {minProperties: 1}>>(undefined, {strategy: 'mutate'});", factory),
			fmt.Sprintf("%s({a: 1} as TF.FormattedObject<{}, {minProperties: 1}>, {strategy: 'mutate'});", factory))
	}
	if reported := refusedRuleLines(t, calls); len(reported) > 0 {
		t.Errorf("mutate keeps every key, got %v", reported)
	}
}

func checkContradictions(t *testing.T, call func(factory, typeText string, index int) string) {
	t.Helper()
	var calls []string
	for _, factory := range ruleFactories {
		for _, typeText := range []string{
			"TF.FormattedArray<string[], {minItems: 3; maxItems: 1}>",
			"TF.FormattedArray<unknown[], {contains: number; minContains: 3; maxContains: 1}>",
		} {
			calls = append(calls, call(factory, typeText, len(calls)))
		}
	}
	reported := refusedRuleLines(t, calls)
	for index, line := range calls {
		if reported[index] == "" {
			t.Errorf("no %s for %s", diagnostics.CodeFMTInvalidParams, line)
		}
	}
}

// A site may ask for no validator, so each function reports it.
func TestRules_ContradictionReportedByEveryFunction_Static(t *testing.T) {
	checkContradictions(t, staticRuleCall)
}

func TestRules_ContradictionReportedByEveryFunction_Value(t *testing.T) {
	checkContradictions(t, valueRuleCall)
}

// The builtin-class collapse would drop the key rule from node and id.
func TestRules_KeyRuleBesideCollectionRuleKeepsItsOwnId(t *testing.T) {
	const bounded = `TF.FormattedMap<Map<string, number>, {minItems: 1}>`
	const keyed = `TF.FormattedObject<` + bounded + `, {propertyNames: TF.String<{maxLength: 3}>}>`
	session := setupInline(t, map[string]string{
		"bounded.ts": ruleDecls + "getRunTypeId<" + bounded + ">();",
		"static.ts":  ruleDecls + "getRunTypeId<" + keyed + ">();",
		"value.ts":   ruleDecls + "declare const v: " + keyed + "; getRunTypeId(v);",
	})
	boundedNode, staticNode, valueNode := resolveFile(t, session, "bounded.ts"), resolveFile(t, session, "static.ts"), resolveFile(t, session, "value.ts")
	if staticNode.ID != valueNode.ID {
		t.Errorf("static id %q, value id %q: want one id", staticNode.ID, valueNode.ID)
	}
	if staticNode.ID == boundedNode.ID {
		t.Errorf("both types share id %q, but only one has a key rule", staticNode.ID)
	}
	if len(staticNode.PropNames) != 1 || staticNode.FormatAnnotation == nil || staticNode.SubKind != boundedNode.SubKind {
		t.Errorf("want the Map with its format and the key rule, got %+v", staticNode)
	}
}
