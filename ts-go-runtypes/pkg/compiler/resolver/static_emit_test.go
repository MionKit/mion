package resolver_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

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
	files := map[string]string{}
	err := filepath.WalkDir(genDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(genDir, path)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return gen.Diagnostics, files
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

// TestStaticEmit_NoRegistry: no static module reads the registry, exports a tuple, catches, or writes an untyped
// word.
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
		{"params slot", "[Pet, string]", diagnostics.CodeDataStaticClassInstance + " [0]"},
		{"member", "{pet: Pet}", diagnostics.CodeDataStaticClassInstance + " .pet"},
		{"array item", "Pet[]", diagnostics.CodeDataStaticClassInstance + " []"},
		{"union arm", "Pet | string", diagnostics.CodeDataStaticClassInstance + " (root)"},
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
	"  export class FatalError<ErrType extends string, ErrData = any> extends RpcError<ErrType, ErrData> {readonly isFatal?: true}\n" +
	"  export class HeadersSubset<Required extends string, Optional extends string = never> {\n" +
	"    readonly headers: {[K in Required]: string} & {[K in Optional]?: string};\n" +
	"    constructor(headers: {[K in Required]: string} & {[K in Optional]?: string});\n  }\n}\n"

// TestStaticRefusals_OverrideOneCode: an override in a static build reports override-static-unsupported once and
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
			if len(codes) != 1 || codes[0] != diagnostics.CodeOverrideStaticUnsupported+" " {
				t.Fatalf("want one %s, got %v", diagnostics.CodeOverrideStaticUnsupported, codes)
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
			want := []string{diagnostics.CodeDataStaticNoWire + " ", diagnostics.CodeDataStaticNoWire + " "}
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
			overlap := diagnostics.CodeDataStaticUnionOverlap + " <root>"
			if strings.Join(codes, "|") != overlap+"|"+overlap {
				t.Fatalf("want the encoder and the decoder refused with %s, got %v", overlap, codes)
			}
		})
	}
}
