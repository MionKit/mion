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
