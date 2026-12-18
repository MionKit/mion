package resolver_test

import (
	"slices"
	"sort"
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

// mixedArms is metadata on its string arm and a property on its object arm; the cache must split it per arm the way
// TypeScript does, never one metadata node over the union. The strip refuses this type for scriptc.
const mixedArms = "(string | {a: number}) & {x?: number}"

var mixedArmIDs = []string{"string & {x?: number}", "{a: number; x?: number}"}

func childIDs(node *reflection.RunType) []string {
	ids := make([]string, 0, len(node.Children))
	for _, child := range node.Children {
		ids = append(ids, child.ID)
	}
	sort.Strings(ids)
	return ids
}

func assertMixedArms(t *testing.T, node *reflection.RunType, arm func(typeText string) string) {
	t.Helper()
	want := []string{arm(mixedArmIDs[0]), arm(mixedArmIDs[1])}
	sort.Strings(want)
	if node.Kind != reflection.KindUnion || !slices.Equal(childIDs(node), want) {
		t.Errorf("%s resolves to kind %d with arms %v, want a union of %v", mixedArms, node.Kind, childIDs(node), want)
	}
}

func TestMixedArmsSplitPerArm_Static(t *testing.T) {
	_, node := resolveInline(t, agreementHeader+"getRunTypeId<"+mixedArms+">();\n")
	assertMixedArms(t, node, func(typeText string) string {
		_, arm := resolveInline(t, agreementHeader+"getRunTypeId<"+typeText+">();\n")
		return arm.ID
	})
}

// A parameter keeps its declared union; a const would narrow to the arm its initializer picks.
func TestMixedArmsSplitPerArm_Reflect(t *testing.T) {
	reflect := func(typeText string) *reflection.RunType {
		_, node := resolveInline(t, agreementHeader+"export function idOf(value: "+typeText+") {\n  return getRunTypeId(value);\n}\n")
		return node
	}
	assertMixedArms(t, reflect(mixedArms), func(typeText string) string { return reflect(typeText).ID })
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
