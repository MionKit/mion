package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const agreementHeader = "import {getRunTypeId} from '@mionjs/run-types';\nimport * as TF from '@mionjs/run-types/formats';\n"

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
}

func TestStripAgreesWithTheCollapse_Reflect(t *testing.T) {
	for _, row := range testfixtures.MetadataStripRows {
		if got, want := reflectKind(t, row.Type, row.Value), reflectKind(t, row.Stripped, row.Value); got != want {
			t.Errorf("%s resolves to kind %d, its stripped %s to %d", row.Type, got, row.Stripped, want)
		}
	}
}

// flattenedBrandRows: a mapped type mixes data and sentinels in one object; it must resolve like its twin written apart.
var flattenedBrandRows = []struct{ typeText, twin, value string }{
	{"Readonly<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Readonly<{id: string}> & TF.StructuralBrand<'row', {}>", "{id: 'a'}"},
	{"Partial<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Partial<{id: string}> & TF.StructuralBrand<'row', {}>", "{id: 'a'}"},
	// On a primitive base the flattened object is user metadata, its brand lifted.
	{"string & Readonly<{id: 'row'} & TF.StructuralBrand<'row', {}>>", "string & Readonly<{id: 'row'}> & TF.StructuralBrand<'row', {}>", "'a'"},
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

// assertResolvesLikeItsTwin checks past the id: the id skips sentinel names and is computed apart from the node.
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

// typeMetaRows: the cache keeps a brand on a primitive, a literal or a built-in; an own object merges with what it joins.
var typeMetaRows = []struct {
	typeText, value string
	hasMeta         bool
}{
	{"string & {x?: 1}", "'s'", true},
	{"'a' & {x?: 1}", "'a'", true},
	{"number & {unit?: ['kg']}", "1", true},
	{"{a: number} & {x?: number}", "{a: 1}", false},
	{"{a: number} & {b: string}", "{a: 1, b: ''}", false},
	{"Date & {x?: 1}", "new Date()", true},
	{"string[] & {x?: 1}", "['a']", true},
	{"[string] & {x?: 1}", "['a']", true},
	{"Map<string, number> & {x?: 1}", "new Map()", true},
	{"URL & {x?: 1}", "new URL('https://a.co')", true},
	// A refused join is no brand.
	{"Date & {x?: number}", "new Date()", false},
	{"string[] & {x?: number}", "['a']", false},
}

func TestTypeMetaIsTheBrand_Static(t *testing.T) {
	for _, row := range typeMetaRows {
		_, node := resolveInline(t, agreementHeader+"getRunTypeId<"+row.typeText+">();\n")
		if got := len(node.TypeMeta) > 0; got != row.hasMeta {
			t.Errorf("%s: type metadata %v, want %v", row.typeText, got, row.hasMeta)
		}
	}
}

func TestTypeMetaIsTheBrand_Reflect(t *testing.T) {
	for _, row := range typeMetaRows {
		_, node := resolveInline(t, agreementHeader+"const value: "+row.typeText+" = "+row.value+";\ngetRunTypeId(value);\n")
		if got := len(node.TypeMeta) > 0; got != row.hasMeta {
			t.Errorf("%s: type metadata %v, want %v", row.typeText, got, row.hasMeta)
		}
	}
}
