package typeid_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// An own type under the name of a Promise, Temporal, URL or buffer global is read by its members.

const runTypesImport = "import {getRunTypeId} from '@mionjs/run-types';\n"

func staticCall(typeText string) string { return "getRunTypeId<" + typeText + ">();\n" }

func valueCall(typeText string) string {
	return "declare const value: " + typeText + ";\ngetRunTypeId(value);\n"
}

type ownBuiltIn struct {
	label, imports, typeText string
	files                    map[string]string
	kind                     reflection.ReflectionKind
	id                       string
}

func ownBuiltIns() []ownBuiltIn {
	const object, class = reflection.KindObjectLiteral, reflection.KindClass
	rows := []ownBuiltIn{
		{"a buffer's subclass", "class ArrayBuffer {k = ''}\nclass Chunk extends ArrayBuffer {j = ''}\n", "Chunk", nil, class, `20{15:"j":5,15:"k":5}#Chunk`},
		{"a buffer's sub-interface", "interface SharedArrayBuffer {k: string}\ninterface Chunk extends SharedArrayBuffer {j: string}\n", "Chunk", nil, object, `30{32:"j":5,32:"k":5}`},
		{"a namespace interface", "namespace Temporal {export interface PlainDate {k: string}}\n", "Temporal.PlainDate", nil, object, `30{32:"k":5}`},
		{"a namespace class", "namespace Temporal {export class PlainDate {k = ''}}\n", "Temporal.PlainDate", nil, class, `20{15:"k":5}#PlainDate`},
		{"a namespace of another file", "import {Temporal} from './own';\n", "Temporal.Instant", map[string]string{"own.ts": "export namespace Temporal {export class Instant {k = ''}}\n"}, class, `20{15:"k":5}#Instant`},
		{"a nested namespace", "namespace app {export namespace Temporal {export class PlainDate {k = ''}}}\n", "app.Temporal.PlainDate", nil, class, `20{15:"k":5}#PlainDate`},
		{"a file named as a lib", "import type {Note} from './lib.notes';\n", "Note", map[string]string{"lib.notes.d.ts": "export interface Note {k: string; text?: string}\n"}, object, `30{32:"k":5,32:"text"?:5}`},
	}
	for name, parameters := range map[string]string{"Promise": "<T>", "PromiseLike": "<T>", "Promise ": "", "PromiseLike ": "", "URL": ""} {
		name = strings.TrimSpace(name)
		typeText := name
		if parameters != "" {
			typeText += "<string>"
		}
		imported := "import type {" + name + "} from './own';\n"
		classID := `20{15:"k":5}#` + name
		rows = append(rows,
			ownBuiltIn{"interface", "interface " + name + parameters + " {k: string}\n", typeText, nil, object, `30{32:"k":5}`},
			ownBuiltIn{"class", "class " + name + parameters + " {k = ''}\n", typeText, nil, class, classID},
			ownBuiltIn{"a package's interface", imported, typeText, map[string]string{"own.d.ts": "export interface " + name + parameters + " {k: string}\n"}, object, `30{32:"k":5}`},
			ownBuiltIn{"a package's class", imported, typeText, map[string]string{"own.d.ts": "export declare class " + name + parameters + " {k: string}\n"}, class, classID})
	}
	return rows
}

func assertOwnBuiltIns(t *testing.T, call func(string) string) {
	t.Helper()
	for _, row := range ownBuiltIns() {
		res, response := scanUnderLibWith(t, "esnext,dom", runTypesImport+row.imports+call(row.typeText), row.files)
		node := rootOf(t, res, response)
		if id := res.Cache().StructuralForHash(node.ID); node.Kind != row.kind || node.SubKind != reflection.SubKindNone || id != row.id {
			t.Errorf("%s (%s): want kind %d id %s, got kind %d subKind %d id %s", row.typeText, row.label, row.kind, row.id, node.Kind, node.SubKind, id)
		}
	}
}

func TestGlobalBuiltIn_OwnTypesAreReadByTheirMembers(t *testing.T) { assertOwnBuiltIns(t, staticCall) }

func TestGlobalBuiltIn_OwnTypesAreReadByTheirMembersReflect(t *testing.T) {
	assertOwnBuiltIns(t, valueCall)
}

// A merge into the global namespace or interface keeps the built-in.
func TestGlobalBuiltIn_AMergeKeepsTheBuiltIn(t *testing.T) {
	for typeText, merge := range map[string]string{
		"Promise<string>":     "interface Promise<T> {k: string}",
		"PromiseLike<string>": "interface PromiseLike<T> {k: string}",
		"Temporal.PlainDate":  "namespace Temporal {interface PlainDate {k: string}}",
	} {
		for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
			lib := structuralUnderLib(t, "esnext", runTypesImport+call(typeText))
			if merged := structuralUnderLib(t, "esnext", runTypesImport+"declare global {"+merge+"}\n"+call(typeText)); merged != lib {
				t.Errorf("%s (%s): a global merge must keep the built-in: %s vs %s", typeText, shape, merged, lib)
			}
		}
	}
}

// Ids of the real ones: a cached file is found by its id, so these texts only change with the cache version.
func TestGlobalBuiltIn_IDsOfTheRealOnes(t *testing.T) {
	want := map[string]string{
		"Promise<string>": "19:0:5", "PromiseLike<string>": "19:0:5", "URL": "2005",
		"ArrayBuffer": "2004#ArrayBuffer", "SharedArrayBuffer": "2004#SharedArrayBuffer", "Chunk": "2004#Chunk",
		"Fault":                     `20{15:"cause"?:2#ne,15:"k":5,15:"message":5,15:"name":5,15:"stack"?:5#ne}#Fault`,
		"Temporal.Instant":          "2101",
		"Temporal.ZonedDateTime":    "2102",
		"Temporal.PlainDate":        "2103",
		"Temporal.PlainTime":        "2104",
		"Temporal.PlainDateTime":    "2105",
		"Temporal.PlainYearMonth":   "2106",
		"Temporal.PlainMonthDay":    "2107",
		"Temporal.Duration":         "2108",
		"Temporal.PlainDate | null": "23{10,2103}",
	}
	const classes = "class Chunk extends ArrayBuffer {k = ''}\nclass Fault extends Error {k = ''}\n"
	for typeText, id := range want {
		for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
			if got := structuralUnderLib(t, "esnext,dom", runTypesImport+classes+call(typeText)); got != id {
				t.Errorf("%s (%s): want id %s, got %s", typeText, shape, id, got)
			}
		}
	}
}

var temporalNames = []string{"Instant", "ZonedDateTime", "PlainDate", "PlainTime", "PlainDateTime", "PlainYearMonth", "PlainMonthDay", "Duration"}

// temporalModule is a package exporting its own Temporal namespace; tagOf gives the tag text of each type.
func temporalModule(declared string, tagOf func(name string) string) map[string]string {
	body := "export namespace Temporal {\n"
	for _, name := range temporalNames {
		tag := ""
		if text := tagOf(name); text != "" {
			tag = " readonly [Symbol.toStringTag]: '" + text + "';"
		}
		body += "  export " + declared + " " + name + " {k: string;" + tag + "}\n"
	}
	return map[string]string{"polyfill.d.ts": body + "}\n"}
}

// The standard tag makes an imported type the built-in, in every place a type can stand.
func TestGlobalBuiltIn_ImportedTemporalPolyfill(t *testing.T) {
	const brands = `declare const __rtFormatName: unique symbol;
declare const __rtFormatParams: unique symbol;
type Limited<N extends string> = {readonly [__rtFormatName]?: N; readonly [__rtFormatParams]?: {min: 'now'}};
`
	for _, declared := range []string{"class", "interface"} {
		polyfill := temporalModule(declared, func(name string) string { return "Temporal." + name })
		var spelled []string
		for _, name := range temporalNames {
			spelled = append(spelled, "Temporal."+name, "Temporal."+name+" | string", "{at?: Temporal."+name+"}", "Temporal."+name+" & Limited<'temporal"+name+"'>")
		}
		for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
			for _, typeText := range spelled {
				real := structuralUnderLib(t, "esnext", runTypesImport+brands+call(typeText))
				// On an older lib too, where nothing global declares Temporal.
				for _, lib := range []string{"esnext", "es2022"} {
					res, response := scanUnderLibWith(t, lib, runTypesImport+"import type {Temporal} from './polyfill';\n"+brands+call(typeText), polyfill)
					if got := res.Cache().StructuralForHash(rootOf(t, res, response).ID); got != real {
						t.Errorf("%s (%s, %s, %s): want the built-in's id %s, got %s", typeText, declared, shape, lib, real, got)
					}
				}
			}
		}
	}
}

// Without the tag, or with the tag of another type, a package's Temporal is its own.
func TestGlobalBuiltIn_ImportedTemporalWithoutItsTag(t *testing.T) {
	for label, tagOf := range map[string]func(string) string{
		"no tag": func(string) string { return "" },
		"wrong type": func(name string) string {
			if name == "Instant" {
				return "Temporal.PlainDate"
			}
			return "Temporal.Instant"
		},
	} {
		for _, name := range temporalNames {
			for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
				res, response := scanUnderLibWith(t, "esnext", runTypesImport+"import type {Temporal} from './polyfill';\n"+call("Temporal."+name), temporalModule("class", tagOf))
				if node := rootOf(t, res, response); node.Kind != reflection.KindClass || node.SubKind != reflection.SubKindNone {
					t.Errorf("%s (%s, %s): must stay the package's, got kind %d subKind %d", name, label, shape, node.Kind, node.SubKind)
				}
			}
		}
	}
}

// A lib replaced by a package (`libReplacement`) is the lib, whatever its file is called.
func TestGlobalBuiltIn_AReplacedLibKeepsItsGuardedMembers(t *testing.T) {
	for _, fileName := range []string{"lib.dom.d.ts", "index.d.ts"} {
		cwd := tspath.NormalizePath(t.TempDir())
		packageDir := filepath.Join(cwd, "node_modules", "@typescript", "lib-dom")
		if err := os.MkdirAll(packageDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{
			"package.json": `{"name":"@typescript/lib-dom","version":"1.0.0","types":"` + fileName + `"}`,
			fileName:       "interface Widget {id: string; stack?: string}\n",
		} {
			if err := os.WriteFile(filepath.Join(packageDir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
			res, response := scanUnderLibIn(t, cwd, "esnext,dom", `"libReplacement":true`, runTypesImport+"interface Mine extends Widget {}\n"+call("Mine"), nil)
			if got := res.Cache().StructuralForHash(rootOf(t, res, response).ID); got != `30{32:"id":5,32:"stack"?:5#ne}` {
				t.Errorf("%s (%s): the lib's optional member must stay guarded, got %s", fileName, shape, got)
			}
		}
	}
}

// A `.ts` polyfill (vendored, or a workspace package read from source) has the same tag.
func TestGlobalBuiltIn_ATemporalPolyfillFromSource(t *testing.T) {
	files := map[string]string{"polyfill.ts": "export namespace Temporal {export class PlainDate {k = ''; readonly [Symbol.toStringTag] = 'Temporal.PlainDate' as const}}\n"}
	for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
		res, response := scanUnderLibWith(t, "es2022", runTypesImport+"import {Temporal} from './polyfill';\n"+call("Temporal.PlainDate"), files)
		if got := res.Cache().StructuralForHash(rootOf(t, res, response).ID); got != "2103" {
			t.Errorf("%s: the tag makes it the built-in, got %s", shape, got)
		}
	}
}

// Global, but only a `.ts` declares it: the author's own, as for `Map`.
func TestGlobalBuiltIn_AGlobalOfATsFileIsTheAuthors(t *testing.T) {
	for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
		source := runTypesImport + "declare global {namespace Temporal {interface PlainDate {k: string}}}\n" + call("Temporal.PlainDate")
		if got := structuralUnderLib(t, "es2022", source); got != `30{32:"k":5}` {
			t.Errorf("%s: want its members, got %s", shape, got)
		}
	}
}

// Without a lib a project's own global `Promise` may take no type argument.
func TestGlobalBuiltIn_AGlobalPromiseWithoutATypeArgument(t *testing.T) {
	files := map[string]string{"globals.d.ts": "interface Array<T> {length: number}\ninterface Boolean {}\ninterface Function {}\ninterface IArguments {}\ninterface Number {}\ninterface Object {}\ninterface RegExp {}\ninterface String {}\ninterface Promise {k: string}\n"}
	for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
		res, response := scanUnderLibIn(t, tspath.NormalizePath(t.TempDir()), "", `"noLib":true`, runTypesImport+call("Promise"), files)
		if got := res.Cache().StructuralForHash(rootOf(t, res, response).ID); got != `30{32:"k":5}` {
			t.Errorf("%s: want its members, got %s", shape, got)
		}
	}
}

// An own generic whose method returns a wider copy of itself never ends, under any name.
func TestGlobalBuiltIn_AnOwnPromiseThatWrapsItselfIsReported(t *testing.T) {
	for _, name := range []string{"Promise", "Later"} {
		for shape, call := range map[string]func(string) string{"static": staticCall, "value": valueCall} {
			_, response := scanUnderLibWith(t, "esnext", runTypesImport+"declare class "+name+"<T> {k: string; then<U>(next: (value: T) => U): "+name+"<U>}\n"+call(name+"<string>"), nil)
			reported := 0
			for _, diagnostic := range response.Diagnostics {
				if diagnostic.Code == diagnostics.CodeMarkerSelfInstantiatingGeneric {
					reported++
				}
			}
			if reported != 1 {
				t.Errorf("%s (%s): want 1 marker-self-instantiating-generic, got %+v", name, shape, response.Diagnostics)
			}
		}
	}
}
