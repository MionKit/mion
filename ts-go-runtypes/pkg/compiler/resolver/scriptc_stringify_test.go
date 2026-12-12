package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// Only encoders of a type an optional function member flowed into take the slower `unknown` cast (SC3001).
// Each case was checked against scriptc itself.

const stringifyCastImports = `import {createJsonEncoderFn} from '@mionjs/run-types';
interface Data {id: string; note?: string}
`

const stringifyCast = "(JSON.stringify as (x: unknown) => string)("

func scriptcEncoderModule(t *testing.T, program string) string {
	t.Helper()
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": stringifyCastImports + program}, constants.TargetScriptc)
	return familyModule(t, resp, "jeCL")
}

func TestScriptcStringifyCast(t *testing.T) {
	cases := []struct {
		name    string
		program string
		cast    bool
	}{
		{"plain data", ``, false},
		{"subtype with an optional function field", `interface WithFn extends Data {make?: () => unknown}
export const list: Data[] = [{id: 'x', make: () => 1} as WithFn];
`, true},
		{"structural upcast through an inline annotation", `const w: {id: string; make?: () => unknown} = {id: 'x'};
export const list: Data[] = [w];
`, true},
		{"optional method", `interface W {id: string; make?(): unknown}
const w: W = {id: 'x'};
export const list: Data[] = [w];
`, true},
		{"optional function field from Partial", `type W = Partial<{make: () => unknown}> & {id: string};
const w: W = {id: 'x'};
export const list: Data[] = [w];
`, true},
		{"argument upcast", `interface W {id: string; make?: () => unknown}
const take = (d: Data): string => d.id;
const w: W = {id: 'x'};
export const taken = take(w);
`, true},
		{"double cast through unknown", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
export const d = w as unknown as Data;
`, true},
		{"push into a data list", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
export const list: Data[] = [];
list.push(w);
`, true},
		{"assignment to a declared variable", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
let d: Data;
d = w;
export const got = d;
`, true},
		{"object holding the value", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
const o = {d: w};
export const h: {d: Data} = o;
`, true},
		{"generic function", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
function up<T extends Data>(x: T): Data { return x; }
export const got = up(w);
`, true},
		{"two steps through another data type", `interface W {id: string; make?: () => unknown}
const w: W = {id: 'x'};
const items: {id: string; note?: string}[] = [w];
const take = (d: Data): string => d.id;
export const taken = take(items[0]!);
`, true},
		{"subtype that never flows into the data type", `interface WithFn extends Data {make?: () => unknown}
export const w: WithFn = {id: 'x'};
`, false},
		{"required function field", `interface W {id: string; make: () => unknown}
const w: W = {id: 'x', make: () => 1};
export const list: Data[] = [w];
`, false},
	}
	forms := []struct {
		name string
		call string
	}{
		{"static", "export const enc = createJsonEncoderFn<Data>();\n"},
		{"value", "const sample: Data = {id: 'y'};\nexport const enc = createJsonEncoderFn(sample);\n"},
	}
	for _, testCase := range cases {
		for _, form := range forms {
			t.Run(testCase.name+"/"+form.name, func(t *testing.T) {
				module := scriptcEncoderModule(t, testCase.program+form.call)
				if got := strings.Contains(module, stringifyCast); got != testCase.cast {
					t.Errorf("cast = %v, want %v:\n%s", got, testCase.cast, module)
				}
			})
		}
	}
}

// A type inside the encoded one counts too: scriptc refuses the whole stringify.
func TestScriptcStringifyCast_NestedType(t *testing.T) {
	program := `interface WithFn extends Data {make?: () => unknown}
export const list: Data[] = [{id: 'x', make: () => 1} as WithFn];
`
	for name, call := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<{items: Data[]}>();\n",
		"value":  "const root: {items: Data[]} = {items: []};\nexport const enc = createJsonEncoderFn(root);\n",
	} {
		t.Run(name, func(t *testing.T) {
			if module := scriptcEncoderModule(t, program+call); !strings.Contains(module, stringifyCast) {
				t.Errorf("nested upcast target must cast:\n%s", module)
			}
		})
	}
}

// The native suites build typed output compiled without the scriptc target too, so the check runs there as well.
func TestScriptcStringifyCast_TypedJSTarget(t *testing.T) {
	program := `interface WithFn extends Data {make?: () => unknown}
export const list: Data[] = [{id: 'x', make: () => 1} as WithFn];
`
	for name, call := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<Data>();\n",
		"value":  "const sample: Data = {id: 'y'};\nexport const enc = createJsonEncoderFn(sample);\n",
	} {
		t.Run(name, func(t *testing.T) {
			resp := scanFilesWith(t, map[string]string{"entry.ts": stringifyCastImports + program + call}, constants.TargetJS, func(opts *resolver.Options) {
				opts.EmitMode = constants.EmitTS
			})
			if module := familyModule(t, resp, "jeCL"); !strings.Contains(module, stringifyCast) {
				t.Errorf("typed output must cast:\n%s", module)
			}
		})
	}
}
