package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// metadataRows pair a type the metadata strip reduces with what it writes instead. Both collapse passes must reduce
// it to a node of that base's kind too, or scriptc would type a value the validator reads as another shape.
var metadataRows = [][2]string{
	{"number & {unit?: ['kg']}", "number"},
	{"{unit?: ['kg']} & number", "number"},
	{"'a' & {x?: 1}", "'a'"},
	{"bigint & {x?: 1}", "bigint"},
	{"TF.Email", "string"},
	{"TF.String<{maxLength: 9}, 'UserId'>", "string"},
	{"TF.Date<{min: '2020-01-01'}>", "Date"},
	{"TF.Url", "URL"},
	{"TF.FormattedArray<string[], {minItems: 1}>", "string[]"},
	{"TF.FormattedSet<Set<string>, {maxItems: 3}>", "Set<string>"},
	{"TF.FormattedMap<Map<string, number>, {minItems: 1}>", "Map<string, number>"},
}

// userMetadataOnObjectBases is where the strip and the collapse differ by design: the collapse merges user metadata
// on a class or array base into an object literal, the strip writes the base (scriptc cannot build the intersection).
var userMetadataOnObjectBases = []string{"Date & {unit?: ['kg']}", "string[] & {x?: 1}"}

func stripAgreementKind(t *testing.T, typeText string, static bool) reflection.ReflectionKind {
	t.Helper()
	code := "import {getRunTypeId} from '@mionjs/run-types';\nimport * as TF from '@mionjs/run-types/formats';\n"
	if static {
		code += "getRunTypeId<" + typeText + ">();\n"
	} else {
		code += "const value = null as unknown as " + typeText + ";\ngetRunTypeId(value);\n"
	}
	_, node := resolveInline(t, code)
	return node.Kind
}

func assertStripAgreement(t *testing.T, static bool) {
	for _, row := range metadataRows {
		if got, want := stripAgreementKind(t, row[0], static), stripAgreementKind(t, row[1], static); got != want {
			t.Errorf("%s resolves to kind %d, its stripped %s to %d", row[0], got, row[1], want)
		}
	}
	for _, typeText := range userMetadataOnObjectBases {
		if got := stripAgreementKind(t, typeText, static); got != reflection.KindObjectLiteral {
			t.Errorf("%s resolves to kind %d, want the object literal merge", typeText, got)
		}
	}
}

func TestStripAgreesWithTheCollapse_Static(t *testing.T)  { assertStripAgreement(t, true) }
func TestStripAgreesWithTheCollapse_Reflect(t *testing.T) { assertStripAgreement(t, false) }
