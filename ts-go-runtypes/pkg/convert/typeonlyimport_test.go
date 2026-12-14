package convert_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
)

func TestTypeOnlyNamespaceImport_BecomesValueImport(t *testing.T) {
	// A side-effect import of the same module comes first, so the type-only namespace is not the module's first statement.
	source := "import '@mionjs/run-types/formats';\n" +
		"import type * as TF from '@mionjs/run-types/formats';\n" +
		"export type Nums = TF.FormattedArray<number[], {minItems: 1}>;\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	expectNoDiags(t, diags)
	if !strings.HasPrefix(output, "import '@mionjs/run-types/formats';\n") || !strings.Contains(output, "import * as TF from '@mionjs/run-types/formats';\n") {
		t.Errorf("TF is read as a value, so its import must lose `type` and the side-effect import stays:\n%s", output)
	}
	if strings.Contains(output, "import type * as TF") {
		t.Errorf("type-only TF import survived:\n%s", output)
	}
}

func TestTypeOnlyNamedImport_BecomesValueSpecifier(t *testing.T) {
	source := "import {type getRunType} from '@mionjs/run-types';\n" +
		"export enum Color {Red = 'red', Blue = 'blue'}\n" +
		"export type Paint = Color;\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	expectNoDiags(t, diags)
	if !strings.Contains(output, "getRunType<Color>()") {
		t.Fatalf("expected the enum to convert through getRunType:\n%s", output)
	}
	if !strings.Contains(output, "import {type InferType, getRunType} from '@mionjs/run-types';") {
		t.Errorf("getRunType is read as a value, so its specifier must lose `type`:\n%s", output)
	}
}

func TestTypeOnlyNamedImport_UnusedFoldedBindingIsDropped(t *testing.T) {
	// Behind a side-effect import, a folded managed binding the output no longer uses is dropped like any other.
	source := "import '@mionjs/run-types';\n" +
		"import {type InferType} from '@mionjs/run-types';\n" +
		"import * as TF from '@mionjs/run-types/formats';\n" +
		"export const nameRT = TF.string();\n" +
		"export type Name = InferType<typeof nameRT>;\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetType})
	expectNoDiags(t, diags)
	if strings.Contains(output, "InferType") {
		t.Errorf("InferType is no longer used, so its import must go:\n%s", output)
	}
}

const drizzleTypeOnlySource = "export type UsersTable = PG.PgTable<'users', {\n" +
	"  id: PG.Integer<{primaryKey: true}>;\n" +
	"  name: PG.Varchar<{length: 100; notNull: true}>;\n" +
	"}>;\n"

func TestTypeOnlyDrizzleNamespaceImport_BecomesValueImport(t *testing.T) {
	source := "import type * as PG from '@mionjs/drizzle-orm-pg-core';\n" + drizzleTypeOnlySource
	output, diags := convertDrizzleOne(t, source, convert.Options{Target: convert.TargetBuilders})
	expectNoDiags(t, diags)
	if !strings.Contains(output, "PG.pgTable(") {
		t.Fatalf("expected the table to convert through the PG namespace:\n%s", output)
	}
	if !strings.HasPrefix(output, "import * as PG from '@mionjs/drizzle-orm-pg-core';\n") {
		t.Errorf("PG is read as a value, so its import must lose `type`:\n%s", output)
	}
}

func TestTypeOnlyDrizzleNamedImport_BecomesValueSpecifiers(t *testing.T) {
	source := "import type {Integer, PgTable, Varchar, integer, pgTable, varchar} from '@mionjs/drizzle-orm-pg-core';\n" +
		strings.ReplaceAll(drizzleTypeOnlySource, "PG.", "")
	output, diags := convertDrizzleOne(t, source, convert.Options{Target: convert.TargetBuilders})
	expectNoDiags(t, diags)
	if !strings.Contains(output, "pgTable(") {
		t.Fatalf("expected the table to convert through the named builders:\n%s", output)
	}
	for _, called := range []string{"integer", "pgTable", "varchar"} {
		if strings.Contains(output, "type "+called) {
			t.Errorf("%s is called, so its specifier must lose `type`:\n%s", called, output)
		}
	}
}
