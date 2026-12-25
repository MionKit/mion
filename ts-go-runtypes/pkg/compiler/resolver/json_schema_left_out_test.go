package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// A rule the JSON Schema document leaves out is a warning at both call shapes, on a cold and on a warm disk cache.
func TestDiag_JsonSchemaRuleLeftOut(t *testing.T) {
	const linked = "the type: which properties go together in each member of the union"
	cases := []struct {
		name, typeText string
		want           []string
	}{
		{"two linked properties", "{at: Date; by: string} | {at: string; on: number}", []string{linked}},
		{"one property differs", "{at: Date; by: string} | {at: string; by: string}", nil},
		{"one property differs and one is optional in every member", "{at: Date; by?: string} | {at: string; by?: string}", nil},
		{"no property is a pair", "{at: Date} | {on: number; by: string}", nil},
		{"a closed member", "TF.FormattedObject<{at: Date}, {closed: ['at']}> | {at: string}", []string{"the type: `closed` on a member of the union"}},
		{"an object rule on an array property", "{tags: TF.FormattedObject<string[], {minProperties: 1}>}", []string{"property `tags`: `minProperties` on an array"}},
		{"rules JSON Schema has", "{tags: TF.FormattedArray<string[], {minItems: 1}>; id: string & {__brand: 'id'}; run: () => void}", nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			src := fmt.Sprintf(`import {createJsonSchemaFn, getRunTypeId} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type Value = %s;
declare const value: Value;
export const staticSchema = createJsonSchemaFn<Value>();
export const valueSchema = createJsonSchemaFn(value);
export const ids = [getRunTypeId<Value>(), getRunTypeId(value)];
`, testCase.typeText)
			cacheDir := t.TempDir()
			for _, run := range []string{"cold", "warm"} {
				_, found := driftScan(t, src, cacheDir, constants.EmitCode, 0)
				byLine := map[int][]string{}
				for _, diagnostic := range found {
					if diagnostic.Code == diagnostics.CodeJsonSchemaRuleLeftOut {
						byLine[diagnostic.Site.StartLine] = append(byLine[diagnostic.Site.StartLine], strings.Join(diagnostic.Args, ": "))
					}
				}
				for _, line := range []int{5, 6} {
					if !slices.Equal(byLine[line], testCase.want) {
						t.Errorf("%s, line %d: got %q, want %q (all: %v)", run, line, byLine[line], testCase.want, found)
					}
				}
			}
		})
	}
}
