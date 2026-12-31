package convert_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
)

func TestWideParam_Refused(t *testing.T) {
	const typesHeader = "import type * as TF from '@mionjs/run-types/formats';\n"
	for _, row := range []struct {
		header, declaration, message string
		target                       convert.Target
	}{
		{typesHeader, "export type Wide = TF.Number<{min: number; max: 3}>;", "`min` is `number`", convert.TargetBuilders},
		{typesHeader, "export type Wide = TF.Number<{max?: 5}>;", "`max` is `5 | undefined`", convert.TargetBuilders},
		{typesHeader, "export type Wide = {a: TF.String<{allowedValues: {val: string[]}}>};", "`allowedValues.val` is `string[]`", convert.TargetBuilders},
		{typesHeader, "export type Wide = TF.FormattedArray<string[], {contains: string; maxContains: number}>;", "`maxContains` is `number`", convert.TargetBuilders},
		{typesHeader, "export type Wide = TF.FormattedSet<Set<string>, {contains: string; maxContains: number}>;", "`maxContains` is `number`", convert.TargetBuilders},
		{typesHeader, "export type Wide = TF.FormattedObject<{a: string}, {patternProperties: Record<string, number>}>;", "a key of `patternProperties` is `string`", convert.TargetBuilders},
		{buildersHeader, "const limit: number = 3;\nexport const wideRT = TF.number({max: limit});\nexport type Wide = InferType<typeof wideRT>;", "`max` is `number`", convert.TargetType},
	} {
		output, diags := convertOne(t, row.header+row.declaration+"\n", convert.Options{Target: row.target})
		if len(diags) != 1 || diags[0].Code != convert.CodeUnsupportedKind || !strings.Contains(diags[0].Message, row.message) {
			t.Errorf("%s: want the refusal, got %+v", row.declaration, diags)
		}
		if !strings.Contains(output, row.declaration) {
			t.Errorf("the refused declaration must stay as written:\n%s", output)
		}
	}
}

func TestUndefinedParam_LeftOut(t *testing.T) {
	source := "import type * as TF from '@mionjs/run-types/formats';\nexport type Low = TF.Number<{min: 1; max: undefined}>;\n"
	if output := convertAndCheckIDs(t, source, convert.TargetBuilders); !strings.Contains(output, "TF.number({min: 1})") {
		t.Errorf("want only the written limit:\n%s", output)
	}
}
