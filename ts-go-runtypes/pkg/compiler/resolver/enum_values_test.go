package resolver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const enumImport = "import {getRunTypeId} from '@mionjs/run-types';\n"

// resolveEnumShapes checks that both call shapes give enum E the same id and values.
func resolveEnumShapes(t *testing.T, decls string) *reflection.RunType {
	t.Helper()
	// Declared, not assigned: an assigned member would narrow `v` to it.
	_, static := resolveInline(t, enumImport+decls+"\ngetRunTypeId<E>();\n")
	_, value := resolveInline(t, enumImport+decls+"\ndeclare const v: E;\ngetRunTypeId(v);\n")
	if static.Kind != reflection.KindEnum || value.Kind != reflection.KindEnum {
		t.Fatalf("expected an enum from both call shapes, got %d and %d", static.Kind, value.Kind)
	}
	if static.ID != value.ID || !reflect.DeepEqual(static.Values, value.Values) {
		t.Errorf("the call shapes differ: %s %v and %s %v", static.ID, static.Values, value.ID, value.Values)
	}
	return static
}

func TestEnumValues_MatchTypeScript(t *testing.T) {
	cases := map[string]struct {
		decls string
		want  []any
	}{
		"plain numbers":                     {"enum E {A, B = 5, C}", []any{int64(0), int64(5), int64(6)}},
		"plain texts and numbers":           {"enum E {A, B = 'b', C = 2}", []any{int64(0), "b", int64(2)}},
		"number spellings":                  {"enum E {A = 0x10, B = 1_000, C = 1e3, D = 1e21, F = 1.50}", []any{int64(16), int64(1000), int64(1000), 1e21, 1.5}},
		"joined flags":                      {"enum E {Read = 1, Write = 2, Exec = 4, All = Read | Write | Exec}", []any{int64(1), int64(2), int64(4), int64(7)}},
		"shifts":                            {"enum E {A = 1 << 0, B = 1 << 1, C = 1 << 2, D = 1 << 3}", []any{int64(1), int64(2), int64(4), int64(8)}},
		"negative":                          {"enum E {Low = -1, Zero, Up}", []any{int64(-1), int64(0), int64(1)}},
		"after a sum":                       {"enum E {A = 5 + 5, B}", []any{int64(10), int64(11)}},
		"after a fraction":                  {"enum E {A = 0.5, B}", []any{0.5, 1.5}},
		"joined texts":                      {"enum E {A = 'a', B = `${A}b`, C = 'x' + 'y'}", []any{"a", "ab", "xy"}},
		"const enum":                        {"const enum E {A = -5, B, C = ~1, D = 2 ** 3}", []any{int64(-5), int64(-4), int64(-2), int64(8)}},
		"another enum's member":             {"enum Base {X = 1 << 4}\nenum E {A = Base.X, B, C = B}", []any{int64(16), int64(17), int64(17)}},
		"a const":                           {"const base = 40;\nenum E {A = base + 2, B}", []any{int64(42), int64(43)}},
		"declared in two pieces":            {"enum E {A = 3}\nenum E {B = 1 << 5}", []any{int64(3), int64(32)}},
		"merged with a namespace":           {"enum E {A = 9, B = 20}\nnamespace E {export const c = 1; export function d(): number {return 1;}}", []any{int64(9), int64(20)}},
		"known at run time only":            {"enum E {A = 'abc'.length, B = 1}", []any{int64(1)}},
		"typed const":                       {"const typed: number = 7;\nenum E {A = typed, B = 1}", []any{int64(1)}},
		"declared with no values":           {"declare enum E {A, B, C = 7, D}", []any{int64(0), int64(1), int64(7), int64(8)}},
		"declared after a sum":              {"declare enum E {A = 5 + 5, B}", []any{int64(10), int64(11)}},
		"declared after a half":             {"declare enum E {A = 0.5, B}", []any{0.5, 1.5}},
		"declared after a text":             {"declare enum E {A = 'a', B, C = 3}", []any{"a", int64(3)}},
		"declared in two pieces, no values": {"declare enum E {A, B}\ndeclare enum E {C}", []any{int64(0), int64(1), int64(0)}},
		"NaN is no accepted value":          {"enum E {A = 0 / 0, B = 1}", []any{int64(1)}},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := resolveEnumShapes(t, testCase.decls).Values; !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("values %#v, want %#v", got, testCase.want)
			}
		})
	}
}

const importedEnums = "export enum Perm {Read = 1, Exec = 4, All = Read | Exec}\nexport const enum Neg {Low = -1, Zero}\n"

func resolveImportedEnum(t *testing.T, name, call string) *reflection.RunType {
	t.Helper()
	session := setupInline(t, map[string]string{"other.ts": importedEnums, "test.ts": enumImport + "import {" + name + "} from './other';\n" + call + "\n"})
	return resolveFile(t, session, "test.ts")
}

func TestEnumValues_Imported_Static(t *testing.T) {
	if got := resolveImportedEnum(t, "Perm", "getRunTypeId<Perm>();").Values; !reflect.DeepEqual(got, []any{int64(1), int64(4), int64(5)}) {
		t.Errorf("Perm values %#v", got)
	}
	if got := resolveImportedEnum(t, "Neg", "getRunTypeId<Neg>();").Values; !reflect.DeepEqual(got, []any{int64(-1), int64(0)}) {
		t.Errorf("Neg values %#v", got)
	}
}

func TestEnumValues_Imported_Reflect(t *testing.T) {
	if got := resolveImportedEnum(t, "Perm", "declare const v: Perm;\ngetRunTypeId(v);").Values; !reflect.DeepEqual(got, []any{int64(1), int64(4), int64(5)}) {
		t.Errorf("Perm values %#v", got)
	}
	if got := resolveImportedEnum(t, "Neg", "declare const v: Neg;\ngetRunTypeId(v);").Values; !reflect.DeepEqual(got, []any{int64(-1), int64(0)}) {
		t.Errorf("Neg values %#v", got)
	}
}

// An enum member as a limit is the plain number: same id, so same functions.
func TestEnumMember_FormatLimitIsItsValue(t *testing.T) {
	const decls = enumImport + `import type * as TF from '@mionjs/run-types/formats';
enum Limits {Two = 2, Max = 3, Four = 1 << 2, Low = -1, Half = 0.5, Name = 'a' + 'b'}
`
	cases := map[string][2]string{
		"text length":        {"TF.String<{maxLength: Limits.Max}>", "TF.String<{maxLength: 3}>"},
		"number":             {"TF.Number<{min: Limits.Low; max: Limits.Four}>", "TF.Number<{min: -1; max: 4}>"},
		"fraction":           {"TF.Number<{gt: Limits.Half}>", "TF.Number<{gt: 0.5}>"},
		"multiple":           {"TF.Number<{multipleOf: Limits.Four}>", "TF.Number<{multipleOf: 4}>"},
		"items":              {"TF.FormattedArray<number[], {maxItems: Limits.Max}>", "TF.FormattedArray<number[], {maxItems: 3}>"},
		"contains":           {"TF.FormattedArray<unknown[], {contains: number; minContains: Limits.Two}>", "TF.FormattedArray<unknown[], {contains: number; minContains: 2}>"},
		"properties":         {"TF.FormattedObject<Record<string, number>, {maxProperties: Limits.Two}>", "TF.FormattedObject<Record<string, number>, {maxProperties: 2}>"},
		"text inside a list": {"TF.String<{allowedValues: {val: [Limits.Name, 'z']}}>", "TF.String<{allowedValues: {val: ['ab', 'z']}}>"},
		"nested format":      {"{list: TF.String<{maxLength: Limits.Max}>[]}", "{list: TF.String<{maxLength: 3}>[]}"},
	}
	for name, pair := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, plain := resolveInline(t, decls+"getRunTypeId<"+pair[1]+">();\n")
			_, static := resolveInline(t, decls+"getRunTypeId<"+pair[0]+">();\n")
			_, value := resolveInline(t, decls+"declare const v: "+pair[0]+";\ngetRunTypeId(v);\n")
			if static.ID != plain.ID || value.ID != plain.ID {
				t.Errorf("ids %s (static) and %s (value), want the plain value's %s", static.ID, value.ID, plain.ID)
			}
			if plain.FormatAnnotation != nil && !reflect.DeepEqual(static.FormatAnnotation, plain.FormatAnnotation) {
				t.Errorf("params %v, want %v", static.FormatAnnotation, plain.FormatAnnotation)
			}
		})
	}
}

// The enum's id already held the right values, so only the version keeps an older entry out.
func assertOldEnumEntryIsNotUsed(t *testing.T, call string) {
	t.Helper()
	src := "import {createValidateFn} from '@mionjs/run-types';\nenum Perm {Read = 1, Write = 2, Exec = 4, All = Read | Write | Exec}\n" + call
	const oldBody = "'an old body'"
	cacheDir := t.TempDir()
	driftScan(t, src, cacheDir, constants.EmitCode, 0)
	aged := 0
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		if filepath.Base(path) != "val.json" {
			return
		}
		aged++
		entry.Format = diskcache.FormatVersion - 1
		entry.Args[len(entry.Args)-1] = oldBody
		text, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, text, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if aged != 1 {
		t.Fatalf("aged %d entries, want 1", aged)
	}
	modules, _ := driftScan(t, src, cacheDir, constants.EmitCode, 0)
	var all strings.Builder
	for _, module := range modules {
		all.WriteString(module)
	}
	if !strings.Contains(all.String(), "v===7") || strings.Contains(all.String(), oldBody) {
		t.Errorf("the old entry was used:\n%s", all.String())
	}
}

func TestEnumValues_OlderCacheEntryIsNotUsed_Static(t *testing.T) {
	assertOldEnumEntryIsNotUsed(t, "export const isPerm = createValidateFn<Perm>();\n")
}

func TestEnumValues_OlderCacheEntryIsNotUsed_Reflect(t *testing.T) {
	assertOldEnumEntryIsNotUsed(t, "declare const perm: Perm;\nexport const isPerm = createValidateFn(perm);\n")
}

// Without its NaN member the enum prints as a type and its functions build.
func assertNaNEnumBuildsInTypeScriptOutput(t *testing.T, calls string) {
	t.Helper()
	src := "import {createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';\nenum Bad {A = 0 / 0, B = 1}\n" + calls
	session := setupInlineWith(t, map[string]string{"a.ts": src}, func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.EmitMode = constants.EmitTS
	})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatalf("scan: %s", response.Error)
	}
	for _, code := range []string{diagnostics.CodeWireTypeUnprintable, diagnostics.CodeValueTypeUnprintable} {
		if found := diagsWithCode(response.Diagnostics, code); len(found) != 0 {
			t.Errorf("every type should print: %+v", found)
		}
	}
	for name, module := range response.EntryModules {
		if strings.Contains(module, "===NaN") {
			t.Errorf("module %q compares with NaN:\n%s", name, module)
		}
	}
}

func TestEnumValues_NaNMemberBuildsInTypeScriptOutput_Static(t *testing.T) {
	assertNaNEnumBuildsInTypeScriptOutput(t, "export const isBad = createValidateFn<Bad>();\nexport const enc = createJsonEncoderFn<Bad>();\n")
}

func TestEnumValues_NaNMemberBuildsInTypeScriptOutput_Reflect(t *testing.T) {
	assertNaNEnumBuildsInTypeScriptOutput(t, "declare const bad: Bad;\nexport const isBad = createValidateFn(bad);\nexport const enc = createJsonEncoderFn(bad);\n")
}
