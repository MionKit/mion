package resolver_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// patchWarnings returns the `builtin: members` of each warning, for calls that read the types given.
func patchWarnings(t *testing.T, patch string, extra map[string]string, calls string) []string {
	t.Helper()
	sources := map[string]string{"entry.ts": "import {createValidateFn, getRunTypeId} from '@mionjs/run-types';\n" + patch + "\n" + calls}
	for name, text := range extra {
		sources[name] = text
	}
	response := setupInline(t, sources).Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	return patchesIn(response.Diagnostics)
}

func patchesIn(list []diagnostics.Diagnostic) []string {
	var found []string
	for _, diagnostic := range list {
		if diagnostic.Code == diagnostics.CodePatchedMemberDropped {
			found = append(found, diagnostic.Args[1]+": "+diagnostic.Args[0])
		}
	}
	return found
}

func TestPatchedBuiltin_Warns(t *testing.T) {
	for _, row := range []struct {
		patch, typeText string
		want            []string
	}{
		{"interface Date {label: string}", "Date", []string{"Date: `label`"}},
		{"interface Date {label?: string; size: number}", "{at: Date}", []string{"Date: `label`, `size`"}},
		{"interface Date {label: string}", "Readonly<Date>", []string{"Date: `label`"}},
		{"interface Extra {label: string} interface Date extends Extra {}", "Date", []string{"Date: `label`"}},
		{"interface Date {label: string}", "{a: Date; b: Date[]}", []string{"Date: `label`"}},
		{"interface URL {label: string}", "URL", []string{"URL: `label`"}},
		{"interface Map<K, V> {label: string}", "Map<string, number>", []string{"Map: `label`"}},
		{"interface ReadonlyMap<K, V> {label: string}", "ReadonlyMap<string, number>", []string{"ReadonlyMap: `label`"}},
		{"interface Set<T> {label: string}", "Set<string>", []string{"Set: `label`"}},
		{"interface Array<T> {label: string}", "string[]", []string{"Array: `label`"}},
		{"interface Array<T> {label: string}", "[string]", []string{"Array: `label`"}},
		{"interface ReadonlyArray<T> {label: string}", "readonly string[]", []string{"ReadonlyArray: `label`"}},
		// The test project declares Temporal itself, so there it is no patch.
		{"namespace Temporal {interface PlainDate {label: string}}", "Temporal.PlainDate", nil},
		{"interface Date {label: string} interface URL {label: string}", "{a: Date; b: URL}", []string{"Date: `label`", "URL: `label`"}},
		// What loses nothing.
		{"interface Date {go(): void; stop?: () => void}", "Date", nil},
		{"interface Date {readonly __brand: 'x'; unit?: 'kg'}", "Date", nil},
		{"interface Date {getTime(): number}", "Date", nil},
		{"interface Date {label: string}", "{a: string}", nil},
		{"interface Date {label: string}", "{a: string; save(at: Date): void}", nil},
		{"interface Map<K, V> {label: string}", "ReadonlyMap<string, number>", nil},
		{"interface Error {label: string}", "{a: string; b?: Error}", nil},
		{"interface Object {label: string} interface String {label: string}", "{a: string}", nil},
	} {
		patch := "declare global { " + row.patch + " }"
		for shape, call := range map[string]string{
			"static": "export const check = createValidateFn<" + row.typeText + ">();",
			"value":  "declare const value: " + row.typeText + "; export const check = createValidateFn(value);",
		} {
			if found := patchWarnings(t, patch, nil, call); !slices.Equal(found, row.want) {
				t.Errorf("%s, %s, %s: want %q, got %q", row.patch, row.typeText, shape, row.want, found)
			}
		}
	}
}

func TestPatchedBuiltin_OnePerCallThatReads(t *testing.T) {
	const patch = "declare global { interface Date {label: string} }"
	if found := patchWarnings(t, patch, nil, "createValidateFn<Date>();\ncreateValidateFn<{at: Date}>();\ncreateValidateFn<string>();"); len(found) != 2 {
		t.Errorf("want one warning per call that reads the date, got %q", found)
	}
	if found := patchWarnings(t, patch, nil, "getRunTypeId<Date>();"); len(found) != 0 {
		t.Errorf("a type id drops nothing, got %q", found)
	}
}

func TestPatchedBuiltin_WhereThePatchIs(t *testing.T) {
	const patch = "interface Date {label: string}\n"
	if found := patchWarnings(t, "", map[string]string{"globals.d.ts": patch}, "createValidateFn<Date>();"); len(found) != 1 {
		t.Errorf("an own .d.ts file: want one warning, got %q", found)
	}
}

// Only a tsconfig program knows which files are a package's.
func TestPatchedBuiltin_LibTemporalAndAPackagePatch(t *testing.T) {
	cwd := tspath.NormalizePath(t.TempDir())
	overlay := map[string]string{}
	for name, text := range map[string]string{
		"tsconfig.json": `{"compilerOptions": {"module": "ESNext", "moduleResolution": "bundler", "target": "ESNext", "lib": ["ESNext"], "strict": true, "noEmit": true, "types": []}, "include": ["entry.ts"]}`,
		"entry.ts": "import {createValidateFn} from '@mionjs/run-types';\nimport {patched} from 'patcher';\nexport {patched};\n" +
			"declare global { namespace Temporal {interface PlainDate {label: string}} }\n" +
			"createValidateFn<{at: Date; day: Temporal.PlainDate}>();\n",
		"node_modules/patcher/package.json": `{"name": "patcher", "version": "1.0.0", "types": "index.d.ts"}`,
		"node_modules/patcher/index.d.ts":   "export declare const patched: true;\ndeclare global { interface Date {label: string} }\n",
	} {
		overlay[tspath.ResolvePath(cwd, name)] = text
	}
	for name, text := range realMarkerOverlay(t) {
		overlay[tspath.ResolvePath(cwd, name)] = text
	}
	prog, err := program.New(program.Options{Cwd: cwd, TsconfigPath: "tsconfig.json", SingleThreaded: true, Overlay: overlay})
	if err != nil {
		t.Fatal(err)
	}
	session, err := resolver.New(prog, resolver.Options{Cwd: cwd, SingleThreaded: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
	if found := patchesIn(response.Diagnostics); !slices.Equal(found, []string{"Temporal.PlainDate: `label`"}) {
		t.Errorf("want only the project's own patch, got %q (%s)", found, response.Error)
	}
}

func TestPatchedBuiltin_HasTheCodeOfThePlainOne(t *testing.T) {
	for _, name := range []string{"Date", "URL", "Error"} {
		for shape, call := range map[string]string{
			"static": "export const toJson = createJsonEncoderFn<{at: " + name + "; id: string}>();",
			"value":  "declare const value: {at: " + name + "; id: string}; export const toJson = createJsonEncoderFn(value);",
		} {
			modules := func(patch string) map[string]string {
				source := "import {createJsonEncoderFn} from '@mionjs/run-types';\n" + call + "\n" + patch
				return scanFilesWithTarget(t, map[string]string{"entry.ts": source}, constants.TargetJS).EntryModules
			}
			plain := modules("")
			for _, member := range []string{"label: string", "label?: string", "go(): void"} {
				if patched := modules("declare global { interface " + name + " {" + member + "} }"); !maps.Equal(patched, plain) {
					t.Errorf("%s, %s: `%s` changes the generated code", name, shape, member)
				}
			}
		}
	}
}
