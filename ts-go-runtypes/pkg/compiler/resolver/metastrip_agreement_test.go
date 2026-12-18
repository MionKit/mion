package resolver_test

import (
	"strings"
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

// flattenedBrandRows: a mapped type flattens a branded object into one object of data + sentinels. It resolves like
// its twin written apart: data kept, no sentinel member, the brand lifted.
var flattenedBrandRows = []struct{ typeText, twin, value string }{
	{"Readonly<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Readonly<{id: string}> & TF.StructuralBrand<'row', {}>", "{id: 'a'}"},
	{"Partial<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Partial<{id: string}> & TF.StructuralBrand<'row', {}>", "{id: 'a'}"},
	// On a primitive base the flattened object is user metadata, its brand lifted.
	{"string & Readonly<{id: string} & TF.StructuralBrand<'row', {}>>", "string & Readonly<{id: string}> & TF.StructuralBrand<'row', {}>", "'a'"},
}

// standaloneFlattenedRows keep their data and show no sentinel member; whether they keep the format is not pinned.
var standaloneFlattenedRows = []string{
	"Readonly<{id: string} & TF.StructuralBrand<'row', {}>>",
	"Partial<{id: string} & TF.StructuralBrand<'row', {}>>",
}

func assertKeepsOnlyID(t *testing.T, typeText, code string) {
	t.Helper()
	session, node := resolveInline(t, agreementHeader+code)
	if members := strings.Join(memberNames(t, node.ID, dump(session)), ","); node.Kind != reflection.KindObjectLiteral || members != "id" {
		t.Errorf("%s: kind %d members %s, want an object literal with id only", typeText, node.Kind, members)
	}
}

func TestStandaloneFlattenedBrandedObjectKeepsItsData_Static(t *testing.T) {
	for _, typeText := range standaloneFlattenedRows {
		assertKeepsOnlyID(t, typeText, "getRunTypeId<"+typeText+">();\n")
	}
}

func TestStandaloneFlattenedBrandedObjectKeepsItsData_Reflect(t *testing.T) {
	for _, typeText := range standaloneFlattenedRows {
		assertKeepsOnlyID(t, typeText, "const value: "+typeText+" = {id: 'a'};\ngetRunTypeId(value);\n")
	}
}

// assertResolvesLikeItsTwin compares kind, id, format, type metadata and member names: the id alone skips sentinel
// names and is computed apart from the projected node.
func assertResolvesLikeItsTwin(t *testing.T, typeText, code, twinCode string) {
	t.Helper()
	session, node := resolveInline(t, code)
	twinSession, twin := resolveInline(t, twinCode)
	if node.Kind != twin.Kind || node.ID != twin.ID || (node.FormatAnnotation == nil) != (twin.FormatAnnotation == nil) {
		t.Errorf("%s: kind %d id %s, want its twin's kind %d id %s", typeText, node.Kind, node.ID, twin.Kind, twin.ID)
	}
	if got, want := refIDs(node.TypeMeta), refIDs(twin.TypeMeta); got != want {
		t.Errorf("%s: type metadata %s, want its twin's %s", typeText, got, want)
	}
	got, want := strings.Join(memberNames(t, node.ID, dump(session)), ","), strings.Join(memberNames(t, twin.ID, dump(twinSession)), ",")
	if got != want {
		t.Errorf("%s: members %s, want its twin's %s", typeText, got, want)
	}
}

func refIDs(refs []*reflection.RunType) string {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ID)
	}
	return strings.Join(ids, ",")
}

func TestFlattenedBrandedObjectKeepsItsData_Static(t *testing.T) {
	for _, row := range flattenedBrandRows {
		assertResolvesLikeItsTwin(t, row.typeText,
			agreementHeader+"getRunTypeId<"+row.typeText+">();\n", agreementHeader+"getRunTypeId<"+row.twin+">();\n")
	}
}

func TestFlattenedBrandedObjectKeepsItsData_Reflect(t *testing.T) {
	for _, row := range flattenedBrandRows {
		assertResolvesLikeItsTwin(t, row.typeText,
			agreementHeader+"const value: "+row.typeText+" = "+row.value+";\ngetRunTypeId(value);\n",
			agreementHeader+"const value: "+row.twin+" = "+row.value+";\ngetRunTypeId(value);\n")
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
