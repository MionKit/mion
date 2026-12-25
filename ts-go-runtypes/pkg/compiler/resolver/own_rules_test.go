package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A mapped type, an interface or a `{}` base leaves the rules inside one object: node and id must match the type written by hand.

const ownRulesDecls = ruleDecls + `
interface Extended extends TF.FormattedObject<{a: number}, {minProperties: 1}> { b: number }
interface LinkedExtended extends TF.FormattedObject<{a: number}, {minProperties: 1}> { next?: LinkedExtended }
type LinkedWritten = TF.FormattedObject<{a: number; next?: LinkedWritten}, {minProperties: 1}>;
type LinkedPartial = Partial<TF.FormattedObject<{a: number; next?: LinkedPartial}, {minProperties: 1}>>;
type LinkedPartialWritten = TF.FormattedObject<{a?: number; next?: LinkedPartialWritten}, {minProperties: 1}>;
type LinkedPlain = {a: number; next?: LinkedPlain};
type EmptyLoop = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': EmptyLoopMapped}}>;
type EmptyLoopMapped = Readonly<TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': EmptyLoop}}>>;
type EmptyLoopWritten = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': EmptyLoopWritten}}>;
interface Set extends TF.FormattedObject<{a: string}, {minProperties: 1}> {}
type EveryRule = {minProperties: 1; patternProperties: {'^a': number}; propertyNames: TF.String<{maxLength: 3}>};
`

// ownRulesRows: plain is the same type without the rules, which must keep an id of its own.
var ownRulesRows = []struct{ typeText, written, plain string }{
	{"Readonly<TF.FormattedObject<{a: number}, {minProperties: 1}>>", "TF.FormattedObject<{readonly a: number}, {minProperties: 1}>", "{readonly a: number}"},
	{"Partial<TF.FormattedObject<{a: number}, {minProperties: 1}>>", "TF.FormattedObject<{a?: number}, {minProperties: 1}>", "{a?: number}"},
	{"Partial<TF.FormattedObject<{a: number}, EveryRule>>", "TF.FormattedObject<{a?: number}, EveryRule>", "{a?: number}"},
	{"Partial<TF.FormattedObject<{a: number}, {patternProperties: {'^a': number}}>>", "TF.FormattedObject<{a?: number}, {patternProperties: {'^a': number}}>", "{a?: number}"},
	{"Partial<TF.FormattedObject<{a: number}, {propertyNames: TF.String<{maxLength: 3}>}>>", "TF.FormattedObject<{a?: number}, {propertyNames: TF.String<{maxLength: 3}>}>", "{a?: number}"},
	{"Omit<TF.FormattedObject<{a: number; b: number}, {minProperties: 1}>, 'b'>", "TF.FormattedObject<{a: number}, {minProperties: 1}>", "{a: number}"},
	{"Readonly<TF.FormattedObject<Record<string, number>, {minProperties: 1}>>", "TF.FormattedObject<{readonly [key: string]: number}, {minProperties: 1}>", "{readonly [key: string]: number}"},
	{"Readonly<TF.FormattedObject<Record<string, number>, {minProperties: 1}>> & {a: number}", "TF.FormattedObject<{readonly [key: string]: number; a: number}, {minProperties: 1}>", "{readonly [key: string]: number; a: number}"},
	{"TF.FormattedObject<Partial<TF.FormattedObject<{a: number}, {minProperties: 1}>>, {maxProperties: 3}>", "TF.FormattedObject<{a?: number}, {minProperties: 1; maxProperties: 3}>", "{a?: number}"},
	{"Readonly<TF.FormattedObject<RuleBox, {minProperties: 1}>>", "TF.FormattedObject<{readonly a: number; readonly b: number}, {minProperties: 1}>", "{readonly a: number; readonly b: number}"},
	{"Extended", "TF.FormattedObject<{a: number; b: number}, {minProperties: 1}>", "{a: number; b: number}"},
	{"LinkedExtended", "LinkedWritten", "LinkedPlain"},
	{"LinkedPartial", "LinkedPartialWritten", "LinkedPlain"},
	{"EmptyLoop", "EmptyLoopWritten", "{}"},
	{"Set & {b: string}", "TF.FormattedObject<{a: string; b: string}, {minProperties: 1}>", "{a: string; b: string}"},
	{"TF.FormattedObject<{}, {minProperties: 1}>", "Readonly<TF.FormattedObject<{}, {minProperties: 1}>>", "{}"},
	{"TF.FormattedObject<{}, {patternProperties: {'^a': number}}>", "Readonly<TF.FormattedObject<{}, {patternProperties: {'^a': number}}>>", "{}"},
	{"TF.FormattedObject<{}, EveryRule>", "Readonly<TF.FormattedObject<{}, EveryRule>>", "{}"},
}

func rulesOf(node *reflection.RunType) string {
	rules := []string{}
	if node.FormatAnnotation != nil {
		rules = append(rules, fmt.Sprintf("%s%v", node.FormatAnnotation.Name, node.FormatAnnotation.Params))
	}
	for _, pattern := range node.PatternProps {
		rules = append(rules, pattern.Source+":"+pattern.Value.ID)
	}
	for _, names := range node.PropNames {
		rules = append(rules, "names:"+names.ID)
	}
	return strings.Join(rules, " ")
}

func checkOwnRules(t *testing.T, wrap, call string) {
	t.Helper()
	files := map[string]string{}
	for index, row := range ownRulesRows {
		for name, typeText := range map[string]string{"type": row.typeText, "written": row.written, "plain": row.plain} {
			wrapped := strings.ReplaceAll(wrap, "X", typeText)
			files[fmt.Sprintf("%s%d.ts", name, index)] = ownRulesDecls + strings.ReplaceAll(call, "X", wrapped)
		}
	}
	session := setupInline(t, files)
	for index, row := range ownRulesRows {
		node := resolveFile(t, session, fmt.Sprintf("type%d.ts", index))
		written := resolveFile(t, session, fmt.Sprintf("written%d.ts", index))
		plain := resolveFile(t, session, fmt.Sprintf("plain%d.ts", index))
		if node.ID != written.ID {
			t.Errorf("%s: id %s, written by hand %s", row.typeText, node.ID, written.ID)
		}
		if node.ID == plain.ID {
			t.Errorf("%s: shares id %s with the type without its rules", row.typeText, node.ID)
		}
		if wrap != "X" {
			continue
		}
		if node.Kind != reflection.KindObjectLiteral || rulesOf(node) == "" {
			t.Errorf("%s: kind %d rules %q, want an object literal with its rules", row.typeText, node.Kind, rulesOf(node))
		}
		if slices.ContainsFunc(memberNames(t, node.ID, dump(session)), func(name string) bool { return strings.Contains(name, "__rt") }) {
			t.Errorf("%s: a rule key shows up as a member", row.typeText)
		}
	}
}

func TestOwnRules_KeptOnOneObject_Static(t *testing.T) {
	checkOwnRules(t, "X", "getRunTypeId<X>();\n")
}

func TestOwnRules_KeptOnOneObject_Value(t *testing.T) {
	checkOwnRules(t, "X", "declare const value: X;\ngetRunTypeId(value);\n")
}

func TestOwnRules_KeptOneLevelDeeper_Static(t *testing.T) {
	checkOwnRules(t, "{deep: X}", "getRunTypeId<X>();\n")
}

func TestOwnRules_KeptOneLevelDeeper_Value(t *testing.T) {
	checkOwnRules(t, "{deep: X}", "declare const value: X;\ngetRunTypeId(value);\n")
}

var ownRulesCalls = map[string]string{"static": "getRunTypeId<X>();\n", "value": "declare const value: X;\ngetRunTypeId(value);\n"}

// The node is projected once per id, so a session must see each spelling first, in both call shapes.
func TestOwnRules_SameNodeWhicheverSpellingComesFirst(t *testing.T) {
	for _, row := range ownRulesRows {
		seen := map[string]string{}
		for _, typeText := range []string{row.typeText, row.written} {
			for shape, call := range ownRulesCalls {
				_, node := resolveInline(t, ownRulesDecls+strings.ReplaceAll(call, "X", typeText))
				seen[node.ID+" "+rulesOf(node)] = shape + " " + typeText
			}
		}
		if len(seen) != 1 {
			t.Errorf("%s: want one id and one set of rules, got %v", row.typeText, seen)
		}
	}
}

// Rows whose keys hold no rule: node and id are the plain type's, whichever comes first.
func TestOwnRules_NothingToLift(t *testing.T) {
	for typeText, plain := range map[string]string{
		"TF.FormattedObject<Map<string, number>, {patternProperties: {}}>":                                    "Map<string, number>",
		"{[K in keyof TF.FormattedObject<{a: string}, {propertyNames: TF.String<{maxLength: 3}>}>]: boolean}": "{a: boolean}",
	} {
		_, want := resolveInline(t, ownRulesDecls+"getRunTypeId<"+plain+">();\n")
		for shape, call := range ownRulesCalls {
			_, node := resolveInline(t, ownRulesDecls+strings.ReplaceAll(call, "X", typeText))
			if node.ID != want.ID || node.Kind != want.Kind || node.SubKind != want.SubKind || rulesOf(node) != "" {
				t.Errorf("%s (%s): id %s kind %d/%d rules %q, want %s's id %s kind %d/%d", typeText, shape,
					node.ID, node.Kind, node.SubKind, rulesOf(node), plain, want.ID, want.Kind, want.SubKind)
			}
		}
	}
}

// A string or date format describes the leaf the mapped type replaced with an object of its methods.
func TestOwnRules_LeafFormatStaysOffAMappedLeaf(t *testing.T) {
	for _, typeText := range []string{"Partial<TF.Email>", "Partial<TF.Date<{min: '2020-01-01'}>>"} {
		_, static := resolveInline(t, ownRulesDecls+"getRunTypeId<"+typeText+">();\n")
		_, value := resolveInline(t, ownRulesDecls+"declare const value: "+typeText+";\ngetRunTypeId(value);\n")
		if static.ID != value.ID || static.FormatAnnotation != nil {
			t.Errorf("%s: ids %s and %s, format %+v; want one id and no format", typeText, static.ID, value.ID, static.FormatAnnotation)
		}
	}
}
