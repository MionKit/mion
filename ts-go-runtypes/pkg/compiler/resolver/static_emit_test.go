package resolver_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// staticCorpus is one source per data shape a static build types: objects, optional members, arrays, every union
// rule, records, Map / Set, bigint, Date, recursion, two types that use each other, tuples and literals.
var staticCorpus = map[string]string{
	"object":    "{name: string; age?: number; born: Date; big: bigint; tags: string[]; nested: {zip: number}}",
	"tagged":    "{kind: 'a'; n: number} | {kind: 'b'; d: Date}",
	"keyed":     "{a: string} | {b: number; when: Date}",
	"atoms":     "string | number | bigint | Date | null",
	"arrays":    "Date[] | number",
	"mapSet":    "Map<string, number> | Set<string>",
	"maybe":     "{v: string | undefined; w?: Date}",
	"record":    "Record<string, Date>",
	"tree":      "{value: string; children: T[]}",
	"mutual":    "{a: B} | null; interface B {t: T; n: number}",
	"tuple":     "[string, number, Date]",
	"literals":  "{mode: 'a' | 'b' | 3; flag: true | null; list: readonly ('x' | 'y')[]}",
	"bigintArm": "bigint | string",
}

// staticFactories are the factories every corpus source calls, in the static call shape.
const staticFactories = "createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, " +
	"createPrepareForJsonFn, createRestoreFromJsonFn, createRemoveUnknownKeysFn"

// staticBuild generates a static build of sources and returns its diagnostics and every generated module by path.
func staticBuild(t *testing.T, sources map[string]string) ([]diagnostics.Diagnostic, map[string]string) {
	t.Helper()
	genDir := t.TempDir()
	gen := setupStatic(t, sources, genDir).Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	return gen.Diagnostics, readGenFiles(t, genDir)
}

// staticCorpusSources writes one file per corpus row; each calls every factory on its type.
func staticCorpusSources() map[string]string {
	sources := map[string]string{}
	for name, typeText := range staticCorpus {
		calls := ""
		for _, factory := range strings.Split(staticFactories, ", ") {
			if factory == "createRemoveUnknownKeysFn" && strings.Contains(typeText, "} |") {
				// unknown-keys-object-union refuses an object union in every mode.
				continue
			}
			calls += "export const " + factory + "T = " + factory + "<T>();\n"
		}
		sources[name+".ts"] = "import {" + staticFactories + "} from '@mionjs/run-types';\nexport type T = " + typeText +
			";\n" + calls
	}
	return sources
}

func sortedPaths(files map[string]string) []string {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// staticEmitText builds the corpus and fails on any diagnostic: every corpus shape has a static form.
func staticEmitText(t *testing.T) map[string]string {
	t.Helper()
	diags, files := staticBuild(t, staticCorpusSources())
	for _, diag := range diags {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	if len(files) < len(staticCorpus) {
		t.Fatalf("want a module per corpus type at least, got %d", len(files))
	}
	return files
}

// TestStaticEmit_NoRegistry: no static module reads the registry, exports a tuple or writes an untyped word, and
// only a pure fn helper catches.
func TestStaticEmit_NoRegistry(t *testing.T) {
	banned := map[string]*regexp.Regexp{
		"registry helper": regexp.MustCompile(`\butl\b|\bgetRT\b|\bgetPureFn\b|\busePureFn\b`),
		"tuple export":    regexp.MustCompile(`export const \w+ = \[`),
		"try statement":   regexp.MustCompile(`\btry\s*\{`),
		"untyped word":    regexp.MustCompile(`\b(any|unknown)\b`),
	}
	files := staticEmitText(t)
	for _, path := range sortedPaths(files) {
		for what, pattern := range banned {
			// A pure fn helper may catch: scriptc compiles `try` natively (static-emit-scriptc.test.ts).
			if what == "try statement" && strings.HasPrefix(path, "pf/") {
				continue
			}
			if match := pattern.FindString(files[path]); match != "" {
				t.Errorf("%s holds a %s `%s`:\n%s", path, what, match, files[path])
			}
		}
	}
}

// staticAllowedAs are R11's casts: `as never`, `JSON.parse(s) as WP_<id>` and `as [..]`, a fixed length params arm.
var (
	staticAnyAs       = regexp.MustCompile(`\bas\s+(\S)`)
	staticAsNever     = regexp.MustCompile(`\bas never\b`)
	staticParseAs     = regexp.MustCompile(`JSON\.parse\(\w+\) as WP_\w+\b`)
	staticTupleArmAs  = regexp.MustCompile(`\bas \[`)
	staticBareParseAs = regexp.MustCompile(`\bas WP_`)
)

// TestStaticEmit_AsForms: the only casts in a static module are R11's three.
func TestStaticEmit_AsForms(t *testing.T) {
	files := staticEmitText(t)
	sawParse := false
	for _, path := range sortedPaths(files) {
		text := files[path]
		all := len(staticAnyAs.FindAllString(text, -1))
		parse := len(staticParseAs.FindAllString(text, -1))
		allowed := len(staticAsNever.FindAllString(text, -1)) + parse + len(staticTupleArmAs.FindAllString(text, -1))
		if all != allowed || parse != len(staticBareParseAs.FindAllString(text, -1)) {
			t.Errorf("%s holds a cast outside R11 (%d casts, %d allowed):\n%s", path, all, allowed, text)
		}
		sawParse = sawParse || parse > 0
	}
	if !sawParse {
		t.Errorf("the corpus decoders must parse with `JSON.parse(v) as WP_<id>`")
	}
}

// staticCodes builds sources and returns the codes it reports, each with its first argument.
func staticCodes(t *testing.T, sources map[string]string) []string {
	t.Helper()
	diags, _ := staticBuild(t, sources)
	codes := make([]string, 0, len(diags))
	for _, diag := range diags {
		arg := ""
		if len(diag.Args) > 0 {
			arg = diag.Args[0]
		}
		codes = append(codes, diag.Code+" "+arg)
	}
	sort.Strings(codes)
	return codes
}

// staticShapes are a validator call in the static shape and in the value shape.
var staticShapes = map[string]string{
	"static": "export const isT = createValidateFn<T>();\n",
	"value":  "declare const sample: T;\nexport const isT = createValidateFn(sample);\n",
}

// TestStaticRefusals_UserClass: a user class anywhere in data is refused; mion's classes and the built in ones
// with a wire form are not.
func TestStaticRefusals_UserClass(t *testing.T) {
	cases := []struct{ name, typeText, want string }{
		{"params slot", "[Pet, string]", diagnostics.CodeStaticDataClassInstance + " [0]"},
		{"member", "{pet: Pet}", diagnostics.CodeStaticDataClassInstance + " .pet"},
		{"array item", "Pet[]", diagnostics.CodeStaticDataClassInstance + " []"},
		{"union arm", "Pet | string", diagnostics.CodeStaticDataClassInstance + " (root)"},
		{"built ins", "{d: Date; m: Map<string, number>; s: Set<string>; u: URL}", ""},
		{"mion classes", "RpcError<'a'> | FatalError<'b'> | HeadersSubset<'x-id'>", ""},
	}
	for _, tc := range cases {
		for shape, call := range staticShapes {
			t.Run(tc.name+"/"+shape, func(t *testing.T) {
				source := "import {createValidateFn} from '@mionjs/run-types';\n" +
					"import type {RpcError, FatalError, HeadersSubset} from '@mionjs/core';\nclass Pet {name = '';}\n" +
					"export type T = " + tc.typeText + ";\n" + call
				codes := staticCodes(t, map[string]string{"core.d.ts": staticMionCoreDTS, "data.ts": source})
				var want []string
				if tc.want != "" {
					want = []string{tc.want}
				}
				if strings.Join(codes, "|") != strings.Join(want, "|") {
					t.Fatalf("want %v, got %v", want, codes)
				}
			})
		}
	}
}

// staticMionCoreDTS adds FatalError and HeadersSubset to staticCoreDTS.
var staticMionCoreDTS = strings.TrimSuffix(staticCoreDTS, "}\n") +
	"  export class FatalError<ErrType extends string, ErrData = undefined> extends RpcError<ErrType, ErrData> {readonly isFatal?: true}\n" +
	"  export class HeadersSubset<Required extends string, Optional extends string = never> {\n" +
	"    readonly headers: {[K in Required]: string} & {[K in Optional]?: string};\n" +
	"    constructor(headers: {[K in Required]: string} & {[K in Optional]?: string});\n  }\n}\n"

// TestStaticRefusals_OverrideOneCode: an override in a static build reports static-override-unsupported once and
// nothing else, beside a factory call in either shape.
func TestStaticRefusals_OverrideOneCode(t *testing.T) {
	for shape, call := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<T>();\n",
		"value":  "declare const sample: T;\nexport const enc = createJsonEncoderFn(sample);\n",
	} {
		t.Run(shape, func(t *testing.T) {
			source := "import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';\ntype T = {a: string};\n" +
				"overrideJsonEncoder<T>((v) => JSON.stringify(v));\n" + call
			codes := staticCodes(t, map[string]string{"override.ts": source})
			if len(codes) != 1 || codes[0] != diagnostics.CodeStaticOverrideUnsupported+" overrideJsonEncoder" {
				t.Fatalf("want one %s, got %v", diagnostics.CodeStaticOverrideUnsupported, codes)
			}
		})
	}
}

// TestStaticRefusals_NoWireModule: a type with no wire form stops a static build even when a directive silences the
// encoder's and decoder's own errors.
func TestStaticRefusals_NoWireModule(t *testing.T) {
	for shape, calls := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<T>();\n" +
			"// @mion-expect-error json-restore-symbol-root\nexport const dec = createJsonDecoderFn<T>();\n",
		"value": "declare const sample: T;\nexport const enc = createJsonEncoderFn(sample);\n" +
			"// @mion-expect-error json-restore-symbol-root\nexport const dec = createJsonDecoderFn(sample);\n",
	} {
		t.Run(shape, func(t *testing.T) {
			source := "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\ntype T = symbol;\n" +
				strings.Replace(calls, "export const enc", "// @mion-expect-error json-prepare-clone-symbol-root\nexport const enc", 1)
			codes := staticCodes(t, map[string]string{"nowire.ts": source})
			want := []string{diagnostics.CodeStaticDataNoWire + " ", diagnostics.CodeStaticDataNoWire + " "}
			if strings.Join(codes, "|") != strings.Join(want, "|") {
				t.Fatalf("want %v, got %v", want, codes)
			}
		})
	}
}

// TestStaticEmit_ErrorClassArm: a return union of mion's error classes beside a data object picks each arm with
// `instanceof`, imports the classes as values, names them in the type module and builds their wire from data members.
func TestStaticEmit_ErrorClassArm(t *testing.T) {
	for shape, calls := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<T>();\nexport const dec = createJsonDecoderFn<T>();\n",
		"value":  "declare const sample: T;\nexport const enc = createJsonEncoderFn(sample);\nexport const dec = createJsonDecoderFn(sample);\n",
	} {
		t.Run(shape, func(t *testing.T) {
			source := "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n" +
				"import type {RpcError, FatalError} from '@mionjs/core';\n" +
				"type T = {ok: Date} | RpcError<'bad', {at: number}> | FatalError<'down'>;\n" + calls
			diags, files := staticBuild(t, map[string]string{"core.d.ts": staticMionCoreDTS, "arm.ts": source})
			for _, diag := range diags {
				t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
			}
			var all, typeModules, wireModules string
			for _, path := range sortedPaths(files) {
				all += files[path]
				switch {
				case strings.Contains(path, "/t/"):
					typeModules += files[path]
				case strings.Contains(path, "/w/"):
					wireModules += files[path]
				}
			}
			for _, want := range []string{"instanceof RpcError", "instanceof FatalError", "new RpcError(", "new FatalError("} {
				if !strings.Contains(all, want) {
					t.Errorf("want `%s` in a function module:\n%s", want, all)
				}
			}
			valueImport := regexp.MustCompile(`import \{[^}]*\bRpcError\b[^}]*\} from '@mionjs/core'`)
			if !valueImport.MatchString(all) || !strings.Contains(typeModules, "RpcError<'bad'") ||
				!strings.Contains(typeModules, "FatalError<'down'>") {
				t.Errorf("want a value import of the classes and the classes named in the type modules:\n%s", all)
			}
			for _, member := range []string{"type: 'bad'", "publicMessage: string", "errorData?:", "type: 'down'"} {
				if !strings.Contains(wireModules, member) {
					t.Errorf("want `%s` in the wire modules:\n%s", member, wireModules)
				}
			}
			if strings.Contains(wireModules, "isFatal") {
				t.Errorf("a wire carries data members only:\n%s", wireModules)
			}
		})
	}
}

// TestStaticRefusals_ErrorClassBesideTwoObjects: an error class arm does not let two data objects with no tag or own
// key through.
func TestStaticRefusals_ErrorClassBesideTwoObjects(t *testing.T) {
	for shape, calls := range map[string]string{
		"static": "export const enc = createJsonEncoderFn<T>();\nexport const dec = createJsonDecoderFn<T>();\n",
		"value":  "declare const sample: T;\nexport const enc = createJsonEncoderFn(sample);\nexport const dec = createJsonDecoderFn(sample);\n",
	} {
		t.Run(shape, func(t *testing.T) {
			source := "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n" +
				"import type {RpcError} from '@mionjs/core';\ntype T = {a: string} | {a: Date} | RpcError<'bad'>;\n" + calls
			codes := staticCodes(t, map[string]string{"core.d.ts": staticMionCoreDTS, "arms.ts": source})
			overlap := diagnostics.CodeStaticDataUnionOverlap + " <root>"
			if strings.Join(codes, "|") != overlap+"|"+overlap {
				t.Fatalf("want the encoder and the decoder refused with %s, got %v", overlap, codes)
			}
		})
	}
}

// staticRuleCases pin one rule of the static emit each: the text each must hold and the text it must not.
var staticRuleCases = []struct {
	rule, typeText string
	want, ban      []string
}{
	// Found by the typed emit fuzz lane (SE3): each would fail the strictest type check.
	{"object arm beside array and class arms", "{kind: 'm0'; at: Date} | Date[] | URL | bigint",
		[]string{"(!Array.isArray(v) && !(v instanceof URL) && (v.kind === 'm0' && "}, nil},
	{"undefined array item", "void[]", []string{"p0.push(null)"}, []string{"p0.push(undefined)"}},
	{"unread input", "undefined", []string{"(_v: WP_"}, nil},
	{"undefined root", "void", []string{"): null{return null}", "JSON.stringify([__rt_A0Qb_"}, nil},
	{"undefined set item", "Set<void>", []string{"for (const _e0 of v) {p0.push(null)}"}, nil},
	{"R1 optional member", "{a?: Date}",
		[]string{"if (v.a !== undefined) w0.a = v.a.toISOString()", "if (v.a !== undefined) {r0.a = (typeof v.a === 'string' ? new Date(v.a) : v.a as never);}"},
		nil},
	{"R2 array element", "{list: Date[]}",
		[]string{"p0.push(v[i0]!.toISOString())", "a0.push((typeof v[i0]! === 'string' ? new Date(v[i0]!) : v[i0]! as never))"},
		nil},
	{"R3 union with a tag", "{kind: 'a'; n: number} | {kind: 'b'; d: Date}",
		[]string{"v.kind === 'a' && __rt_", "if (p0.kind === 'b') {const r1: T_"},
		[]string{" in v"}},
	{"R3 union without a tag", "{a: string} | {b: Date}",
		[]string{"'a' in v && __rt_", "if ('b' in p0) {const r1: T_"},
		nil},
	{"R4 typed results and R5 sub wrapped merged key", "{x: {s: Date; q?: number} | {t: bigint}}",
		[]string{"const w2: W_", "const r0: T_", "if (p0.q !== undefined) {r1.q = (typeof p0.q === 'number' ? p0.q : p0.q as never);}"},
		nil},
	{"R6 and R7 enveloped decode", "string | Map<string, number> | Set<number> | undefined",
		[]string{"if (v.i === '0') {const p0 = v.v; if ((p0 === undefined || p0 === null)) return undefined; return p0 as never}",
			"if (Array.isArray(p2)) return __rt_", "throw new Error(fuDecErr + JSON.stringify(v))"},
		nil},
	{"R8 union error text", "{x: {a: string} | {b: Date}}",
		[]string{"nRT(pth,er,'union',['x'])"},
		nil},
	{"R9 bigint without the number branch", "bigint",
		[]string{"(typeof v === 'string' ? (reBigWire.test(v) ? BigInt(v) : v as never) : v as never)"},
		[]string{"'number'"}},
	{"R12 a record lists its keys", "Record<string, Date>",
		[]string{"for (const k0 in v)"},
		[]string{"Object.keys"}},
	{"R12 declared keys are never listed", "{a: string; b: Date}",
		nil,
		[]string{"for (const", " in v)", "Object.keys"}},
	{"recursive type", "{v: string; kids: T[]}",
		[]string{"a0.push(__rt_Ky89_"},
		nil},
	{"two types that use each other", "{a: B} | null; interface B {t: T; n: number}",
		[]string{"const r0: T_"},
		nil},
}

// TestStaticEmit_Rules: each rule's text, in both call shapes, with no diagnostic.
func TestStaticEmit_Rules(t *testing.T) {
	for _, tc := range staticRuleCases {
		for shape, calls := range map[string]string{
			"static": "export const a = createValidateFn<T>();\nexport const b = createGetValidationErrorsFn<T>();\n" +
				"export const c = createJsonEncoderFn<T>();\nexport const d = createJsonDecoderFn<T>();\n",
			"value": "declare const sample: T;\nexport const a = createValidateFn(sample);\n" +
				"export const b = createGetValidationErrorsFn(sample);\nexport const c = createJsonEncoderFn(sample);\n" +
				"export const d = createJsonDecoderFn(sample);\n",
		} {
			t.Run(tc.rule+"/"+shape, func(t *testing.T) {
				source := "import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn} " +
					"from '@mionjs/run-types';\nexport type T = " + tc.typeText + ";\n" + calls
				diags, files := staticBuild(t, map[string]string{"rule.ts": source})
				for _, diag := range diags {
					t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
				}
				text := ""
				for _, path := range sortedPaths(files) {
					if !strings.Contains(path, "/t/") && !strings.Contains(path, "/w/") && !strings.Contains(path, "/pf/") {
						text += files[path] + "\n"
					}
				}
				for _, want := range tc.want {
					if !strings.Contains(text, want) {
						t.Errorf("want `%s` in:\n%s", want, text)
					}
				}
				for _, ban := range tc.ban {
					if strings.Contains(text, ban) {
						t.Errorf("`%s` must not appear in:\n%s", ban, text)
					}
				}
			})
		}
	}
}

// TestStaticEmit_ParamsObjectForm: route params are held as `TP_<id>` and travel as `W_<id>`, both an object keyed by
// position: an optional param is an optional key, the rest one array member. A bad rest item `j` reports index
// `fixed + j`, an absent optional reports nothing, no tuple is a parse target, and two object params never overlap.
func TestStaticEmit_ParamsObjectForm(t *testing.T) {
	source := "import {route} from '@mionjs/router';\n" +
		"export const opt = route((_ctx: unknown, a: string, b?: Date): number => a.length);\n" +
		"export const rest = route((_ctx: unknown, a: string, ...more: Date[]): number => a.length);\n" +
		"export const both = route((_ctx: unknown, a: string, b?: number, ...more: bigint[]): number => a.length);\n" +
		"export const plain = route((_ctx: unknown, a: string, b: number): number => a.length);\n" +
		"export const none = route((_ctx: unknown): number => 1);\n" +
		// two object shapes: each param is its own key, so they never share one merged parse payload
		"export const shapes = route((_ctx: unknown, a: {x: string}, ...bs: {y: Date}[]): number => bs.length);\n"
	routerDTS := strings.Replace(staticRouterDTS, "'validate', 'jsonDecoder'", "'validate', 'validationErrors', 'jsonDecoder', 'jsonEncoder'", 1)
	diags, files := staticBuild(t, map[string]string{"router.d.ts": routerDTS, "routes.ts": source})
	for _, diag := range diags {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	all := ""
	for _, path := range sortedPaths(files) {
		all += files[path] + "\n"
	}
	for _, want := range []string{
		// the type modules: the user's tuple, then the object form
		"= [a: string, b?: Date];", "= {'0': string; '1'?: Date};",
		"= [a: string, ...more: Date[]];", "= {'0': string; '1': Date[]};",
		"= [a: string, b?: number, ...more: bigint[]];", "= {'0': string; '1'?: number; '2': bigint[]};",
		"= [a: string, b: number];", "= {'0': string; '1': number};",
		"= {[key: string]: never};",
		// the wire modules
		" = {'0': string; '1'?: string};",
		// restore sets a present optional, then pushes each rest item into its array
		"if (v['1'] !== undefined) {t0['1'] = (typeof v['1'] === 'string' ? new Date(v['1']) : v['1'] as never);}",
		"const s0 = v['2']; if (Array.isArray(s0)) {for (let i0 = 0; i0 < s0.length; i0++) {t0['2'].push(",
		// prepare leaves an absent optional out
		"const o0 = v['1']; if (o0 !== undefined) {",
		// validate reads the rest array
		"if (!(typeof v === 'object' && v !== null && Array.isArray(v[2]))) return false;",
		// validationErrors: the rest item's path is its index in the call, an absent optional is skipped
		"nRT(pth,er,'date',[1 + i0])", "nRT(pth,er,'bigint',[2 + i0])",
		"if (v[1] !== undefined) {if (!(v[1] instanceof Date) || isNaN(v[1].getTime())) nRT(pth,er,'date',[1]);}",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("want `%s` in the static build:\n%s", want, all)
		}
	}
	paramsIDs := regexp.MustCompile(`export type TP_(\w+) =`).FindAllStringSubmatch(all, -1)
	if len(paramsIDs) != 6 {
		t.Fatalf("want the object form of the 6 params, got %d:\n%s", len(paramsIDs), all)
	}
	for _, id := range paramsIDs {
		if strings.Contains(all, "(v: T_"+id[1]+")") || strings.Contains(all, "): T_"+id[1]+"{") {
			t.Errorf("a function of params %s takes or returns the tuple T_%s:\n%s", id[1], id[1], all)
		}
		if !strings.Contains(all, "(v: string): TP_"+id[1]+"{") || !strings.Contains(all, "(v: TP_"+id[1]+"): string{") {
			t.Errorf("want the JSON decoder and encoder of params %s on TP_%s:\n%s", id[1], id[1], all)
		}
	}
	if tupleParse := regexp.MustCompile(`export type WP_\w+ = \[`); tupleParse.MatchString(all) {
		t.Errorf("no params parse target may be a tuple:\n%s", all)
	}
}

// TestStaticSites_EveryRowHasItsModules: each function a route row lists has its module, each type id its type
// module, and a route with no params and a void return is no exception. The ids match a `both` build of the source.
func TestStaticSites_EveryRowHasItsModules(t *testing.T) {
	source := "import {route} from '@mionjs/router';\nexport const ping = route((_ctx: unknown): void => undefined);\n" +
		"export const size = route((_ctx: unknown, id: string): number => id.length);\n"
	sources := map[string]string{"router.d.ts": staticRouterDTS, "routes.ts": source}
	genDir := t.TempDir()
	session := setupStatic(t, sources, genDir)
	if gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" || len(gen.Diagnostics) != 0 {
		t.Fatalf("generate: %s %+v", gen.Error, gen.Diagnostics)
	}
	raw, err := os.ReadFile(filepath.Join(genDir, "static-sites.json"))
	if err != nil {
		t.Fatalf("static-sites.json: %v", err)
	}
	var rows []struct {
		Slot, TypeId string
		Fns          map[string]string
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("static-sites.json: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("want a params and a return row per route, got %s", raw)
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(genDir, "types", rel))
		return err == nil
	}
	var typeIDs []string
	for _, row := range rows {
		typeIDs = append(typeIDs, row.TypeId)
		if !exists("t/" + row.TypeId + ".ts") {
			t.Errorf("%s type %s has no type module", row.Slot, row.TypeId)
		}
		for family, key := range row.Fns {
			if !exists(key + ".ts") {
				t.Errorf("%s %s lists %s, which has no module", row.Slot, family, key)
			}
		}
	}
	both := setupInlineWith(t, sources, func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.EmitMode = constants.EmitMode("both")
		resolverOpts.GenDir = t.TempDir()
	})
	if gen := both.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
		t.Fatalf("both generate: %s", gen.Error)
	}
	bothCode := staticTransform(t, both, "routes.ts")
	for index, typeID := range typeIDs {
		// a static build gives route params their own id (TestStaticEmit_ParamsTwin)
		if params := rows[index].Slot == "paramsFns"; strings.Contains(bothCode, typeID) == params {
			t.Errorf("%s type id %s: in the both build %v, want %v:\n%s", rows[index].Slot, typeID, !params, !params, bothCode)
		}
	}
}

// The pair behind TestStaticEmit_ParamsTwin: a route's params and a user's data tuple of the same labelled shape.
const paramsTwinSource = "import {route} from '@mionjs/router';\nimport {createValidateFn} from '@mionjs/run-types';\n" +
	"export const pair = route((_ctx: unknown, a: string, b: number): number => b);\n" +
	"export const isPair = createValidateFn<[a: string, b: number]>();\n"

// paramsTwinIDs are the route params id and the data tuple id a build's sites name.
func paramsTwinIDs(t *testing.T, session *resolver.Session) (params, data string) {
	t.Helper()
	dataAt := strings.Index(paramsTwinSource, "isPair")
	var paramsSlot string
	for _, site := range session.Sites() {
		switch {
		case site.Pos > dataAt:
			data = site.ID
		case len(site.FnIds) > 1:
			params = site.ID
		case site.FnId == "" && len(site.FnIds) == 0:
			paramsSlot = site.ID
		}
	}
	if params == "" || data == "" || paramsSlot != params {
		t.Fatalf("want a params site, its id slot under the same id and a data site, got params %q slot %q data %q",
			params, paramsSlot, data)
	}
	return params, data
}

// TestDefaultEmit_ParamsTwin: outside a static build, route params and a data tuple of the same shape share one id.
func TestDefaultEmit_ParamsTwin(t *testing.T) {
	session := setupInlineWith(t, map[string]string{"router.d.ts": staticRouterDTS, "routes.ts": paramsTwinSource},
		func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.EmitMode = constants.EmitMode("both")
			resolverOpts.GenDir = t.TempDir()
		})
	if gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	if params, data := paramsTwinIDs(t, session); params != data {
		t.Errorf("want one id for both, got params %s data %s", params, data)
	}
}

// TestStaticEmit_ParamsTwin: a static build gives route params their own id, so the data tuple keeps its tuple form.
func TestStaticEmit_ParamsTwin(t *testing.T) {
	genDir := t.TempDir()
	session := setupStatic(t, map[string]string{"router.d.ts": staticRouterDTS, "routes.ts": paramsTwinSource}, genDir)
	if gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" || len(gen.Diagnostics) != 0 {
		t.Fatalf("generate: %s %+v", gen.Error, gen.Diagnostics)
	}
	params, data := paramsTwinIDs(t, session)
	if params == data {
		t.Fatalf("want a params id of its own, both are %s", params)
	}
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(genDir, "types", rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return string(raw)
	}
	if text := read("t/" + data + ".ts"); !strings.Contains(text, "= [a: string, b: number];") || strings.Contains(text, "TP_") {
		t.Errorf("the data tuple keeps its tuple type:\n%s", text)
	}
	if text := read("t/" + params + ".ts"); !strings.Contains(text, "TP_"+params+" = {'0': string; '1': number};") {
		t.Errorf("the params take the object form:\n%s", text)
	}
}

// TestStaticSites_ModeSwitchPrunes: a `both` build after a static one into the same dir leaves no static module and
// no static-sites.json, and a static build after it leaves no `.js` module.
func TestStaticSites_ModeSwitchPrunes(t *testing.T) {
	sources := map[string]string{"router.d.ts": staticRouterDTS, "routes.ts": "import {route} from '@mionjs/router';\n" +
		"import {createValidateFn} from '@mionjs/run-types';\nexport const size = route((_ctx: unknown, id: string): number => id.length);\n" +
		"export const isDate = createValidateFn<Date>();\n"}
	genDir := t.TempDir()
	build := func(mode string) []string {
		session := setupInlineWith(t, sources, func(_ *program.Options, resolverOpts *resolver.Options) {
			resolverOpts.EmitMode = constants.EmitMode(mode)
			resolverOpts.GenDir = genDir
		})
		if gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
			t.Fatalf("%s generate: %s", mode, gen.Error)
		}
		var files []string
		_ = filepath.WalkDir(genDir, func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				rel, _ := filepath.Rel(genDir, path)
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		return files
	}
	hasFile := func(files []string, match func(string) bool) bool {
		for _, file := range files {
			if match(file) {
				return true
			}
		}
		return false
	}
	isModule := func(ext string) func(string) bool {
		return func(file string) bool { return strings.HasPrefix(file, "types/") && strings.HasSuffix(file, ext) }
	}
	isSites := func(file string) bool { return file == "static-sites.json" }
	if files := build("static"); !hasFile(files, isSites) || !hasFile(files, isModule(".ts")) {
		t.Fatalf("a static build writes .ts modules and static-sites.json: %v", files)
	}
	if files := build("both"); hasFile(files, isSites) || hasFile(files, isModule(".ts")) {
		t.Errorf("a both build after a static one leaves static files: %v", files)
	}
	if files := build("static"); hasFile(files, isModule(".js")) {
		t.Errorf("a static build after a both one leaves .js modules: %v", files)
	}
}

// TestStaticRefusals_UnknownOnlyInStatic: a written `unknown` member is data in `both` and `ts` mode and refused only
// in a static build, in both call shapes.
func TestStaticRefusals_UnknownOnlyInStatic(t *testing.T) {
	for shape, call := range staticShapes {
		source := "import {createValidateFn} from '@mionjs/run-types';\nexport type T = {a: unknown; b: string};\n" + call
		for _, mode := range []string{"both", "ts", "static"} {
			t.Run(shape+"/"+mode, func(t *testing.T) {
				gen := setupInlineWith(t, map[string]string{"loose.ts": source}, func(_ *program.Options, resolverOpts *resolver.Options) {
					resolverOpts.EmitMode = constants.EmitMode(mode)
					resolverOpts.GenDir = t.TempDir()
				}).Dispatch(protocol.Request{Op: protocol.OpGenerate})
				refused := false
				for _, diag := range gen.Diagnostics {
					refused = refused || diag.Code == diagnostics.CodeStaticDataUntyped
				}
				if refused != (mode == "static") {
					t.Fatalf("%s: refused = %v, diagnostics %+v", mode, refused, gen.Diagnostics)
				}
			})
		}
	}
}

// scriptc lays an object out in its type's key order, so static type and wire text keep declared order: a native
// encode then writes JSON keys in the order a Node run inserts them.
func TestStaticEmit_DeclaredKeyOrder(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"order.ts": "import {createJsonEncoderFn} from '@mionjs/run-types';\n" +
		"export interface T {zed: string; at: Date; mid: number}\nexport const encode = createJsonEncoderFn<T>();\n"})
	for _, dir := range []string{"types/t/", "types/w/"} {
		found := false
		for _, path := range sortedPaths(files) {
			if strings.HasPrefix(path, dir) && strings.Contains(files[path], "{zed: string; at: ") {
				found = strings.Contains(files[path], "; mid: number}")
			}
		}
		if !found {
			t.Errorf("no %s module keeps the declared key order zed, at, mid:\n%v", dir, files)
		}
	}
}

// A helper hoisted for a union member at the root value takes that member's type: the root's would hold members the
// helper's own object test does not rule out (found by the typed emit fuzz lane, SE3).
func TestStaticEmit_HelperTypedAsItsMember(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"member.ts": "import {createJsonEncoderFn} from '@mionjs/run-types';\n" +
		"export type T = {kind: 'm0'; at: Date} | URL | bigint;\nexport const encode = createJsonEncoderFn<T>();\n"})
	rootRE := regexp.MustCompile(`export function __rt_A0Qb_(\w+)\(v: T_(\w+)\)`)
	helperRE := regexp.MustCompile(`function ctxFn\d+\(v: (T_\w+)\)`)
	for _, path := range sortedPaths(files) {
		root := rootRE.FindStringSubmatch(files[path])
		if root == nil || !strings.Contains(files[path], "{i: '-1', v: ctxFn") {
			continue
		}
		helper := helperRE.FindStringSubmatch(files[path])
		if helper == nil || helper[1] == "T_"+root[2] {
			t.Fatalf("the member helper must take its member's type, not T_%s:\n%s", root[2], files[path])
		}
		return
	}
	t.Fatalf("no encoder with a member helper:\n%v", files)
}

// A helper whose body maps a list binds the callback's item itself: the item never becomes a helper parameter the
// caller has no binding for.
func TestStaticEmit_HelperKeepsCallbackItemLocal(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"nested.ts": "import {createRemoveUnknownKeysFn} from '@mionjs/run-types';\n" +
		"export interface T {id: number; inner: {x: string; list: {y: number}[]}}\n" +
		"export const ruk = createRemoveUnknownKeysFn<T>();\n"})
	helperRE := regexp.MustCompile(`function ctxFn\d+\(([^()]*)\)`)
	itemParamRE := regexp.MustCompile(`(^|, )e\d+: `)
	seen := false
	for _, path := range sortedPaths(files) {
		if !strings.Contains(path, "C85b_") {
			continue
		}
		for _, helper := range helperRE.FindAllStringSubmatch(files[path], -1) {
			seen = true
			if itemParamRE.MatchString(helper[1]) {
				t.Fatalf("a helper takes a callback item its caller never binds:\n%s", files[path])
			}
		}
	}
	if !seen {
		t.Fatalf("no remove-unknown-keys helper:\n%v", files)
	}
}

// A helper body writing `{p0: v.p0}` takes no `p0` parameter: an object key is not a read of the union payload local.
func TestStaticEmit_HelperObjectKeyIsNoParameter(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"keys.ts": "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"export interface T {m: {kind: 't0'; at: URL} | {kind: 't1'; s: string}; list?: {p0: number; p1?: URL}[]}\n" +
		"export const decode = createJsonDecoderFn<T>();\n"})
	for _, diag := range diags {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	helperRE := regexp.MustCompile(`function (ctxFn\d+)\(([^()]*)\)`)
	seen := false
	for _, path := range sortedPaths(files) {
		for _, helper := range helperRE.FindAllStringSubmatch(files[path], -1) {
			seen = true
			if regexp.MustCompile(`(^|, )p\d+: `).MatchString(helper[2]) {
				t.Fatalf("%s takes a parameter named after an object key:\n%s", helper[1], files[path])
			}
		}
	}
	if !seen {
		t.Fatalf("no decoder helper:\n%v", files)
	}
}

// An object with a string and a number index signature has a static JSON form: one sweep, a duplicate value type
// left out, never an internal error.
func TestStaticEmit_SplitIndexSignatures(t *testing.T) {
	for _, typeText := range []string{
		"Record<string | number, Date>",
		"{[k: string | number | symbol]: bigint}",
		"{[k: string]: string | number; [k: number]: number}",
	} {
		source := "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\nexport type T = " + typeText +
			";\nexport const encode = createJsonEncoderFn<T>();\nexport const decode = createJsonDecoderFn<T>();\n"
		diags, files := staticBuild(t, map[string]string{"split.ts": source})
		for _, diag := range diags {
			if diag.Code == diagnostics.CodeUnsupportedLeafNoCode || diagnostics.Definitions[diag.Code].Family == diagnostics.FamilyStatic {
				t.Errorf("%s: got %s %v", typeText, diag.Code, diag.Args)
			}
		}
		for _, path := range sortedPaths(files) {
			if strings.Count(files[path], "for (const k") > 1 {
				t.Errorf("%s: %s sweeps the keys twice:\n%s", typeText, path, files[path])
			}
		}
	}
}

// A static type module spells a format as its base type: scriptc reads a member typed `string & {brand}` only at
// runtime, and the brand's optional keys keep the two assignable both ways.
func TestStaticEmit_FormatPrintsItsBase(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"format.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"import type {RegexString, Email} from '@mionjs/run-types/formats';\n" +
		"export interface T {re: RegexString; mail: Email}\nexport const isT = createValidateFn<T>();\n"})
	for _, path := range sortedPaths(files) {
		if !strings.Contains(path, "/t/") {
			continue
		}
		if strings.Contains(files[path], "TypeFormat") || strings.Contains(files[path], "TF.") {
			t.Errorf("%s spells a format brand:\n%s", path, files[path])
		}
		if strings.Contains(files[path], "{re: string, mail: string}") || strings.Contains(files[path], "{re: string; mail: string}") {
			return
		}
	}
	t.Fatalf("no type module spells {re: string, mail: string}:\n%v", files)
}

// A bigint literal writes and reads its own text: `.toString()` and `BigInt()` type as a plain string and bigint, which
// the literal wire and type do not take.
func TestStaticEmit_BigIntLiteral(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"big.ts": "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"export type T = {n: 12n};\nexport const encode = createJsonEncoderFn<T>();\nexport const decode = createJsonDecoderFn<T>();\n"})
	var encoder, decoder bool
	for _, path := range sortedPaths(files) {
		text := files[path]
		if strings.Contains(text, ".toString()") || strings.Contains(text, "BigInt(") {
			t.Errorf("%s converts the literal through a plain bigint or string:\n%s", path, text)
		}
		encoder = encoder || strings.Contains(text, "{n: '12'}")
		decoder = decoder || strings.Contains(text, "=== '12' ? 12n : ")
	}
	if !encoder || !decoder {
		t.Fatalf("want the encoder to write '12' and the decoder to give 12n back:\n%v", files)
	}
}

// TestStaticEmit_ParseRefusalNamesItsPath: a decoder whose parse target has no typed form names where the rule fired.
func TestStaticEmit_ParseRefusalNamesItsPath(t *testing.T) {
	source := "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"declare const sample: [{a: string}, ...{b: string}[]];\n" +
		"export const dec = createJsonDecoderFn<[{a: string}, ...{b: string}[]]>();\nexport const decV = createJsonDecoderFn(sample);\n"
	diags, _ := staticBuild(t, map[string]string{"parse.ts": source})
	overlaps := 0
	for _, diag := range diags {
		if diag.Code == "static-data-union-overlap" && len(diag.Args) == 1 && strings.HasPrefix(diag.Args[0], "(root): WP_") {
			overlaps++
		}
	}
	if overlaps != 2 {
		t.Errorf("want static-data-union-overlap naming its path at both calls, got %+v", diags)
	}
}

// TestStaticEmit_BigIntLiteralUnion: bigint literal members test their own value, so `1n | 2n` is no overlap.
func TestStaticEmit_BigIntLiteralUnion(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"bigs.ts": "import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"export type T = (1n | 2n)[];\nexport const encode = createJsonEncoderFn<T>();\nexport const decode = createJsonDecoderFn<T>();\n"})
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %+v", diags)
	}
	found := false
	for _, path := range sortedPaths(files) {
		found = found || strings.Contains(files[path], "=== 2n")
	}
	if !found {
		t.Fatalf("want the member test to read 2n:\n%v", files)
	}
}

// TestStaticEmit_WireKeepsOnlyNamedForms: a wire module exports only the forms some function or wire type names.
func TestStaticEmit_WireKeepsOnlyNamedForms(t *testing.T) {
	_, files := staticBuild(t, map[string]string{"wire.ts": "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"export type T = {a: string; d: Date}[];\nexport const decode = createJsonDecoderFn<T>();\n"})
	exported := regexp.MustCompile(`export type (WP?_\w+) =`)
	all := strings.Join(slices.Collect(maps.Values(files)), "\n")
	parse := false
	for _, path := range sortedPaths(files) {
		for _, match := range exported.FindAllStringSubmatch(files[path], -1) {
			parse = parse || strings.HasPrefix(match[1], "WP_")
			if strings.Count(all, match[1]) < 2 {
				t.Errorf("%s exports %s, which nothing names:\n%s", path, match[1], files[path])
			}
		}
	}
	if !parse {
		t.Fatalf("want the decoder's WP_ kept:\n%v", files)
	}
}

// TestStaticEmit_UntaggedObjectArmsValidate: object arms with no literal tag validate. A key some arm leaves out
// narrows by `in`; an arm whose validator would not take the arms left is checked in place. A shared key that holds
// no literal is never a tag.
func TestStaticEmit_UntaggedObjectArmsValidate(t *testing.T) {
	for _, typeText := range []string{
		"type T = {a: boolean} | {a: number};",
		"interface A {a: boolean}\ninterface B {a: number}\ntype T = A | B;",
		"interface Small {x: string}\ninterface Large {x: string; y: number}\ntype T = Small | Large;",
		"interface Base {id: string}\ninterface Unrelated {value: number}\ntype T = Base | Unrelated;",
	} {
		diags, files := staticBuild(t, map[string]string{"untagged.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
			typeText + "\nexport const isT = createValidateFn<T>();\n"})
		if len(diags) != 0 {
			t.Errorf("%s: want no diagnostics, got %+v", typeText, diags)
		}
		for _, path := range sortedPaths(files) {
			if strings.Contains(files[path], "=== null") {
				t.Errorf("%s: %s tests a non-literal key as a null tag:\n%s", typeText, path, files[path])
			}
		}
	}
	_, files := staticBuild(t, map[string]string{"in.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"interface Small {x: string}\ninterface Large {x: string; y: number}\nexport const isT = createValidateFn<Small | Large>();\n"})
	found := false
	for _, path := range sortedPaths(files) {
		found = found || strings.Contains(files[path], "'y' in v && ")
	}
	if !found {
		t.Errorf("want the Large arm narrowed by 'y' in v:\n%v", files)
	}
	_, files = staticBuild(t, map[string]string{"place.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"interface A {a: boolean}\ninterface B {a: number}\nexport const isT = createValidateFn<A | B>();\n"})
	for _, path := range sortedPaths(files) {
		if regexp.MustCompile(`__rt_Eq2V_\w+\(v\)`).MatchString(files[path]) {
			t.Errorf("%s calls an arm's validator with the whole union:\n%s", path, files[path])
		}
	}
}

// TestStaticEmit_ArraysToldApartByItemsRefused: `string[] | number[]` arms share one outer test, and each arm's item
// check takes its own item type, not the union's: tsc rejects the call (TS2345), so a static build refuses it.
func TestStaticEmit_ArraysToldApartByItemsRefused(t *testing.T) {
	diags, _ := staticBuild(t, map[string]string{"arrays.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"export const isT = createValidateFn<string[] | number[]>();\n"})
	if len(diags) != 1 || diags[0].Code != "static-data-union-overlap" {
		t.Errorf("want static-data-union-overlap, got %+v", diags)
	}
}

// TestStaticEmit_OptionalObjectArmListsNoKeys: an all-optional object arm takes no key count, which reads undeclared keys.
func TestStaticEmit_OptionalObjectArmListsNoKeys(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"weak.ts": "import {createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';\n" +
		"export type T = Date | string | {a?: string; b?: string};\n" +
		"export const isT = createValidateFn<T>();\nexport const encode = createJsonEncoderFn<T>();\n"})
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %+v", diags)
	}
	for _, path := range sortedPaths(files) {
		if strings.Contains(files[path], "Object.keys(") {
			t.Errorf("%s lists the keys of a typed object:\n%s", path, files[path])
		}
	}
}

// TestStaticEmit_UnionKeyOneArmOwns: a merged key only one arm declares needs no shared test, even holding a union.
func TestStaticEmit_UnionKeyOneArmOwns(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"owned.ts": "import {createJsonDecoderFn} from '@mionjs/run-types';\n" +
		"export type T = {kind: 'a'; s?: {t: 'x'} | {t: 'y'; at: Date}} | {kind: 'b'; c: {n: number} | null};\n" +
		"export const decode = createJsonDecoderFn<T>();\n"})
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %+v", diags)
	}
	found := false
	for _, path := range sortedPaths(files) {
		found = found || strings.Contains(files[path], ".c !== undefined ? ")
	}
	if !found {
		t.Fatalf("want the union key read past an undefined test:\n%v", files)
	}
}

// TestStaticEmit_PatternIndexKeyPrintsString: a template literal index key prints as `string`, so the validator's
// `for (const k in v)` key reads the record; the pattern itself is still tested.
func TestStaticEmit_PatternIndexKeyPrintsString(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"pattern.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"export type T = {[key: `api/${string}`]: number};\nexport const isT = createValidateFn<T>();\n"})
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %+v", diags)
	}
	var typeText, validator string
	for _, path := range sortedPaths(files) {
		if strings.Contains(files[path], "[key: ") {
			typeText = files[path]
		}
		if strings.Contains(files[path], "for (const k0 in v)") {
			validator = files[path]
		}
	}
	if !strings.Contains(typeText, "[key: string]: number") {
		t.Errorf("want the key printed as string:\n%s", typeText)
	}
	if !strings.Contains(validator, ".test(k0)") {
		t.Errorf("want the key pattern still tested:\n%s", validator)
	}
}

// TestStaticEmit_SameTypePrimitiveArms: two pattern arms over one primitive need no narrowing; each checks in place.
func TestStaticEmit_SameTypePrimitiveArms(t *testing.T) {
	diags, files := staticBuild(t, map[string]string{"patterns.ts": "import {createValidateFn} from '@mionjs/run-types';\n" +
		"export const isT = createValidateFn<`${'a' | 'b'}-${number}`>();\n"})
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %+v", diags)
	}
	for _, path := range sortedPaths(files) {
		if regexp.MustCompile(`__rt_Eq2V_\w+\(v\)`).MatchString(files[path]) {
			t.Errorf("%s calls an arm's validator with the whole union:\n%s", path, files[path])
		}
	}
}
