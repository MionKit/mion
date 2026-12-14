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
