package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const agreementHeader = "import {getRunTypeId} from '@mionjs/run-types';\nimport * as TF from '@mionjs/run-types/formats';\n"

// userMetadataOnObjectBases is where the strip and the collapse differ by design: the collapse merges user metadata
// on a class or array base into an object literal, the strip writes the base (scriptc cannot build the intersection).
var userMetadataOnObjectBases = [][2]string{{"Date & {unit?: ['kg']}", "new Date()"}, {"string[] & {x?: 1}", "['a']"}}

func staticKind(t *testing.T, typeText string) reflection.ReflectionKind {
	t.Helper()
	_, node := resolveInline(t, agreementHeader+"getRunTypeId<"+typeText+">();\n")
	return node.Kind
}

func reflectKind(t *testing.T, typeText, value string) reflection.ReflectionKind {
	t.Helper()
	_, node := resolveInline(t, agreementHeader+"const value: "+typeText+" = "+value+";\ngetRunTypeId(value);\n")
	return node.Kind
}

func TestStripAgreesWithTheCollapse_Static(t *testing.T) {
	for _, row := range testfixtures.MetadataStripRows {
		if got, want := staticKind(t, row.Type), staticKind(t, row.Stripped); got != want {
			t.Errorf("%s resolves to kind %d, its stripped %s to %d", row.Type, got, row.Stripped, want)
		}
	}
	for _, row := range userMetadataOnObjectBases {
		if got := staticKind(t, row[0]); got != reflection.KindObjectLiteral {
			t.Errorf("%s resolves to kind %d, want the object literal merge", row[0], got)
		}
	}
}

func TestStripAgreesWithTheCollapse_Reflect(t *testing.T) {
	for _, row := range testfixtures.MetadataStripRows {
		if got, want := reflectKind(t, row.Type, row.Value), reflectKind(t, row.Stripped, row.Value); got != want {
			t.Errorf("%s resolves to kind %d, its stripped %s to %d", row.Type, got, row.Stripped, want)
		}
	}
	for _, row := range userMetadataOnObjectBases {
		if got := reflectKind(t, row[0], row[1]); got != reflection.KindObjectLiteral {
			t.Errorf("%s resolves to kind %d, want the object literal merge", row[0], got)
		}
	}
}

// flattenedBrandRows: a mapped type over a branded object keeps its data and shows no sentinel, so it shares the
// unbranded twin's id.
var flattenedBrandRows = [][2]string{
	{"Readonly<{id: string} & TF.StructuralBrand<'row', {}>>", "Readonly<{id: string}>"},
	{"Partial<{id: string} & TF.StructuralBrand<'row', {}>>", "Partial<{id: string}>"},
}

func TestFlattenedBrandedObjectKeepsItsData_Static(t *testing.T) {
	for _, row := range flattenedBrandRows {
		_, node := resolveInline(t, agreementHeader+"getRunTypeId<"+row[0]+">();\n")
		_, twin := resolveInline(t, agreementHeader+"getRunTypeId<"+row[1]+">();\n")
		if node.Kind != reflection.KindObjectLiteral || node.ID != twin.ID {
			t.Errorf("%s: kind %d id %s, want the object literal of %s (id %s)", row[0], node.Kind, node.ID, row[1], twin.ID)
		}
	}
}

func TestFlattenedBrandedObjectKeepsItsData_Reflect(t *testing.T) {
	for _, row := range flattenedBrandRows {
		_, node := resolveInline(t, agreementHeader+"const value: "+row[0]+" = {id: 'a'};\ngetRunTypeId(value);\n")
		_, twin := resolveInline(t, agreementHeader+"const value: "+row[1]+" = {id: 'a'};\ngetRunTypeId(value);\n")
		if node.Kind != reflection.KindObjectLiteral || node.ID != twin.ID {
			t.Errorf("%s: kind %d id %s, want the object literal of %s (id %s)", row[0], node.Kind, node.ID, row[1], twin.ID)
		}
	}
}

// typeMetaRows: the cache keeps type metadata only on a primitive or literal base; an object, class or array base
// merges the object into an object literal with none.
var typeMetaRows = []struct {
	typeText, value string
	hasMeta         bool
}{
	{"string & {x?: number}", "'s'", true},
	{"'a' & {x?: number}", "'a'", true},
	{"number & {unit?: ['kg']}", "1", true},
	{"{a: number} & {x?: number}", "{a: 1}", false},
	{"{a: number} & {b: string}", "{a: 1, b: ''}", false},
	{"Date & {x?: number}", "new Date()", false},
	{"string[] & {x?: number}", "['a']", false},
}

func TestTypeMetaOnlyOnPrimitiveBases_Static(t *testing.T) {
	for _, row := range typeMetaRows {
		_, node := resolveInline(t, agreementHeader+"getRunTypeId<"+row.typeText+">();\n")
		if got := len(node.TypeMeta) > 0; got != row.hasMeta {
			t.Errorf("%s: type metadata %v, want %v", row.typeText, got, row.hasMeta)
		}
	}
}

func TestTypeMetaOnlyOnPrimitiveBases_Reflect(t *testing.T) {
	for _, row := range typeMetaRows {
		_, node := resolveInline(t, agreementHeader+"const value: "+row.typeText+" = "+row.value+";\ngetRunTypeId(value);\n")
		if got := len(node.TypeMeta) > 0; got != row.hasMeta {
			t.Errorf("%s: type metadata %v, want %v", row.typeText, got, row.hasMeta)
		}
	}
}
