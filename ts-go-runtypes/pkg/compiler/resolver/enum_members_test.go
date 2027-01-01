package resolver_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const memberEnums = `enum Size {Word = 'abc'.length, One = 1}
enum Bad {A = 0 / 0, B = 1}
enum Quoted {'a-b' = 'x'.length}
declare enum Level {Low, High}
declare enum Text {A = 'x', B}
declare enum Lost {A = 0 / 0, B}
declare enum Half {A = 0.5, B}
type Brand = {readonly __brand: 'x'};
type Alias<T> = {[K in 'a']: T};
type Key<T> = {a: string};
`

// scanFile returns the refused members of each call, by line, and the response.
func scanFile(t *testing.T, session *resolver.Session, file string) (map[int][]string, protocol.Response) {
	t.Helper()
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{file}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	byLine := map[int][]string{}
	for _, diag := range diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown) {
		byLine[diag.Site.StartLine] = append(byLine[diag.Site.StartLine], diag.Args[0])
	}
	return byLine, response
}

func TestEnumMembers_WithoutAValueAreRefused(t *testing.T) {
	word, notANumber := []string{"Size.Word"}, []string{"Bad.A"}
	cases := []struct {
		typeText string
		want     []string
	}{
		{"Size", word},
		{"Size.Word", word},
		{"Size | null", word},
		{"Size.Word & Brand", word},
		{"Size & Brand", word},
		{"{size: Size}", word},
		{"{size: Size; word: Size.Word}", word},
		{"Size[]", word},
		{"Map<Size, 1>", word},
		{"Alias<Size>", word},
		{"Bad", notANumber},
		{"Bad.A", notANumber},
		{"Bad.A & Brand", notANumber},
		{"Size | Bad", []string{"Bad.A", "Size.Word"}},
		{"Quoted", []string{`Quoted["a-b"]`}},
		{"Text", []string{"Text.B"}},
		{"Lost", []string{"Lost.A", "Lost.B"}},
		// The member is never read.
		{"Size.One", nil},
		{"Exclude<Size, Size.Word>", nil},
		{"Key<Size>", nil},
		{"Record<Size, string>", nil},
		{"{[K in Size]: string}", nil},
		{"`${Size}`", nil},
		{"{a: string; read(): Size}", nil},
		{"{a: string; [Symbol.iterator]: Size}", nil},
		{"string & {__size: Size}", nil},
		// Counted as TypeScript counts.
		{"Level", nil},
		{"Level.Low", nil},
		{"Level | null", nil},
		{"Level & Brand", nil},
		{"Half", nil},
		{"Half.B", nil},
	}
	for shape, call := range joinCalls {
		t.Run(shape, func(t *testing.T) {
			lines := make([]string, len(cases))
			for index, testCase := range cases {
				lines[index] = call(index, testCase.typeText)
			}
			header := optionsHeader + memberEnums
			byLine, _ := scanFile(t, setupInline(t, map[string]string{"a.ts": header + strings.Join(lines, "\n")}), "a.ts")
			for index, testCase := range cases {
				got := slices.Sorted(slices.Values(byLine[strings.Count(header, "\n")+1+index]))
				if !slices.Equal(got, testCase.want) {
					t.Errorf("%s: refused %q, want %q", testCase.typeText, got, testCase.want)
				}
			}
		})
	}
}

func TestEnumMembers_MessageNamesTheMemberAndItsPlace(t *testing.T) {
	_, response := scanFile(t, setupInline(t, map[string]string{
		"sizes.ts": "export enum Size {\n  One = 1,\n  Word = 'abc'.length,\n}\nexport enum Bad {A = 0 / 0}\n",
		"a.ts":     "import {createValidateFn} from '@mionjs/run-types';\nimport {Size, Bad} from './sizes';\nexport const check = createValidateFn<{size: Size; bad: Bad}>();\n",
	}), "a.ts")
	found := diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown)
	if len(found) != 2 {
		t.Fatalf("want 2 messages, got %+v", found)
	}
	slices.SortFunc(found, func(a, b diagnostics.Diagnostic) int { return strings.Compare(b.Args[0], a.Args[0]) })
	for index, want := range []struct {
		text string
		line int
	}{
		{"`Size.Word` has a value only the running program knows, so mion cannot check it. Give it a plain number or text. Not your enum? Leave the member out: `Exclude<Size, Size.Word>`.", 3},
		{"`Bad.A` is `NaN`, which equals nothing, so mion cannot check it. Give it a plain number or text. Not your enum? Leave the member out: `Exclude<Bad, Bad.A>`.", 5},
	} {
		if text := diagnostics.Format(found[index], false); !strings.Contains(text, want.text) {
			t.Errorf("message %s, want %s", text, want.text)
		}
		places := found[index].Related
		if len(places) != 1 || filepath.Base(places[0].FilePath) != "sizes.ts" || places[0].StartLine != want.line {
			t.Errorf("places %+v, want sizes.ts line %d", places, want.line)
		}
	}
}

// A counted or known member is the plain number: same id, so same functions.
func TestEnumMember_IsItsValue(t *testing.T) {
	cases := map[string]string{
		"Level.Low":                           "0",
		"Level.High":                          "1",
		"Half.B":                              "1.5",
		"Size.One":                            "1",
		"Level.Low & Brand":                   "0 & Brand",
		"Level | null":                        "0 | 1 | null",
		"{k: Level.Low} | {k: Level.High}":    "{k: 0} | {k: 1}",
		"[Level.Low, Level.High?]":            "[0, 1?]",
		"{a: Level.Low & Brand; b: Size.One}": "{a: 0 & Brand; b: 1}",
	}
	for member, plain := range cases {
		t.Run(member, func(t *testing.T) {
			t.Parallel()
			_, want := resolveInline(t, enumImport+memberEnums+"getRunTypeId<"+plain+">();\n")
			_, static := resolveInline(t, enumImport+memberEnums+"getRunTypeId<"+member+">();\n")
			_, value := resolveInline(t, enumImport+memberEnums+"declare const v: "+member+";\ngetRunTypeId(v);\n")
			if static.ID != want.ID || value.ID != want.ID {
				t.Errorf("ids %s (static) and %s (value), want %s", static.ID, value.ID, want.ID)
			}
			if !reflect.DeepEqual(static, want) {
				t.Errorf("node %+v, want %+v", static, want)
			}
		})
	}
}

// Each block counts from 0, whichever file the program reads first.
func TestEnumMembers_SameIdWhateverTheFileOrder(t *testing.T) {
	ids := map[string]bool{}
	for _, names := range [][2]string{{"a", "b"}, {"b", "a"}} {
		session := setupInline(t, map[string]string{
			names[0] + ".d.ts": "declare enum E {A, B = 5, C}\n",
			names[1] + ".d.ts": "declare enum E {D, F}\n",
			"test.ts":          enumImport + "getRunTypeId<E>();\ndeclare const v: E;\ngetRunTypeId(v);\n",
		})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"test.ts"}})
		for _, site := range response.Sites {
			ids[site.ID] = true
		}
		node := nodeByID(t, session, response.Sites[0].ID)
		want := map[string]any{"A": int64(0), "B": int64(5), "C": int64(6), "D": int64(0), "F": int64(1)}
		if node == nil || fmt.Sprint(node.EnumVal) != fmt.Sprint(want) {
			t.Errorf("node %+v, want the values %v", node, want)
		}
	}
	if len(ids) != 1 {
		t.Errorf("want one id, got %v", ids)
	}
}

// Every call answers for itself, whichever is read first and whatever the other one lowers.
func TestEnumMembers_EachCallReports(t *testing.T) {
	const imports = "import {createValidateFn} from '@mionjs/run-types';\nimport {Size} from './sizes';\n"
	shapes := map[string]func(typeText string) string{
		"static": func(typeText string) string { return "export const check = createValidateFn<" + typeText + ">();\n" },
		"reflect": func(typeText string) string {
			return "declare const v: " + typeText + "; export const check = createValidateFn(v);\n"
		},
	}
	for shape, call := range shapes {
		for _, lowered := range []string{"a.ts", "b.ts"} {
			for _, singleThreaded := range []bool{true, false} {
				t.Run(shape+" "+lowered+" lowered, one thread "+strconv.FormatBool(singleThreaded), func(t *testing.T) {
					t.Parallel()
					sources := map[string]string{"sizes.ts": "export enum Size {Word = 'abc'.length, One = 1}\n"}
					for file, typeText := range map[string]string{"a.ts": "{size: Size}", "b.ts": "Size[]"} {
						directive := "\n"
						if file == lowered {
							directive = "// @mion-downgrade-error data-enum-value-unknown\n"
						}
						sources[file] = imports + directive + call(typeText)
					}
					session := setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
						programOpts.SingleThreaded, resolverOpts.SingleThreaded = singleThreaded, singleThreaded
					})
					response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts", "b.ts"}, IncludeEntryModules: true})
					got := map[string]bool{}
					for _, diag := range diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown) {
						got[filepath.Base(diag.Site.FilePath)] = diag.Downgraded
					}
					if want := map[string]bool{"a.ts": lowered == "a.ts", "b.ts": lowered == "b.ts"}; !reflect.DeepEqual(got, want) {
						t.Errorf("lowered by file %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// Two enums of one shape share a node: the message points to both.
func TestEnumMembers_SameShapeInTwoFiles(t *testing.T) {
	const size = "export enum Size {Word = 'abc'.length, One = 1}\n"
	_, response := scanFile(t, setupInline(t, map[string]string{
		"one.ts": size, "two.ts": size,
		"a.ts": enumImport + "import * as one from './one';\nimport * as two from './two';\ngetRunTypeId<one.Size>();\ngetRunTypeId<two.Size[]>();\n",
	}), "a.ts")
	found := diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown)
	if len(found) != 2 || len(found[0].Related) != 2 || len(found[1].Related) != 2 {
		t.Errorf("want 2 messages with 2 places each, got %+v", found)
	}
}

const sizesFile = "import {length} from './length';\nexport enum Size {Word = length, One = 1}\n"

func valueFiles(length, call string) map[string]string {
	return map[string]string{
		"length.ts": "export const length" + length + ";\n",
		"sizes.ts":  sizesFile,
		"a.ts":      "import {createValidateFn} from '@mionjs/run-types';\nimport type {Size} from './sizes';\n" + call,
	}
}

// The const sits in another file than the enum: no cache may keep the old answer.
func TestEnumMembers_ValueKnownLater(t *testing.T) {
	const unknown, known = ": number = 7", " = 7"
	calls := map[string]string{
		"static":  "export const check = createValidateFn<{size: Size}>();\n",
		"reflect": "declare const v: {size: Size};\nexport const check = createValidateFn(v);\n",
	}
	expect := func(t *testing.T, length string, refused int, modules map[string]string) {
		t.Helper()
		text := ""
		for _, module := range modules {
			text += module
		}
		wantRefused := 0
		if length == unknown {
			wantRefused = 1
		}
		if refused != wantRefused {
			t.Errorf("with `length%s`: %d errors, want %d", length, refused, wantRefused)
		}
		if strings.Contains(text, "===7") != (length == known) {
			t.Errorf("with `length%s` the function is:\n%s", length, text)
		}
	}
	for shape, call := range calls {
		for _, order := range [][]string{{unknown, known, unknown}, {known, unknown, known}} {
			t.Run(shape+" first"+order[0]+" disk cache", func(t *testing.T) {
				t.Parallel()
				cacheDir := t.TempDir()
				for _, length := range order {
					session := setupInlineWith(t, valueFiles(length, call), func(programOpts *program.Options, resolverOpts *resolver.Options) {
						programOpts.SingleThreaded, resolverOpts.SingleThreaded = true, true
						resolverOpts.EmitMode, resolverOpts.CacheDir = constants.EmitCode, cacheDir
					})
					_, response := scanFile(t, session, "a.ts")
					expect(t, length, len(diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown)), response.EntryModules)
				}
			})
			t.Run(shape+" first"+order[0]+" one session", func(t *testing.T) {
				t.Parallel()
				session := setupInline(t, valueFiles(order[0], call))
				for _, length := range order {
					if set := session.Dispatch(protocol.Request{Op: protocol.OpSetSources, Sources: withRealMarker(t, valueFiles(length, call))}); set.Error != "" {
						t.Fatal(set.Error)
					}
					_, response := scanFile(t, session, "a.ts")
					expect(t, length, len(diagsWithCode(response.Diagnostics, diagnostics.CodeEnumValueUnknown)), response.EntryModules)
				}
			})
		}
	}
}

// An edit to a file an enum value is read from must run the call's file again.
func TestTypeDeps_FilesAnEnumValueIsReadFrom(t *testing.T) {
	sources := map[string]string{
		"base.ts":   "export const base = 3;\nexport enum Other {X = 1}\n",
		"length.ts": "import {base} from './base';\nexport const length = base + 1;\n",
		"sizes.ts":  sizesFile,
		"unused.ts": "export const unused = 1;\n",
	}
	for shape, call := range map[string]string{
		"static": "getRunTypeId<Size>();\n", "value": "declare const v: Size;\ngetRunTypeId(v);\n",
		"static member": "getRunTypeId<Size.Word>();\n", "value member": "declare const v: Size.Word;\ngetRunTypeId(v);\n",
	} {
		sources["uses.ts"] = enumImport + "import type {Size} from './sizes';\n" + call
		deps := transformDeps(t, setupInline(t, sources), "uses.ts")
		if !hasDep(deps, "sizes.ts") || !hasDep(deps, "length.ts") || !hasDep(deps, "base.ts") || hasDep(deps, "unused.ts") {
			t.Errorf("%s: want sizes.ts, length.ts and base.ts only, got %v", shape, deps)
		}
	}
}

// An enum the user cannot edit: what the message proposes builds.
func TestEnumMembers_OfAPackage(t *testing.T) {
	const header = "import {createValidateFn} from '@mionjs/run-types';\nimport type {Kind} from 'kinds';\n"
	byLine, _ := scanFile(t, setupInline(t, map[string]string{
		"node_modules/kinds/package.json": `{"name": "kinds", "version": "1.0.0", "types": "index.d.ts"}`,
		"node_modules/kinds/index.d.ts":   "export declare enum Kind {Text = 'text', Late}\n",
		"a.ts": header + "export const all = createValidateFn<Kind>();\nexport const some = createValidateFn<Exclude<Kind, Kind.Late>>();\n" +
			"declare const v: Kind;\nexport const value = createValidateFn(v);\n" +
			"declare const s: Exclude<Kind, Kind.Late>;\nexport const someValue = createValidateFn(s);\n",
	}), "a.ts")
	if want := map[int][]string{3: {"Kind.Late"}, 6: {"Kind.Late"}}; !reflect.DeepEqual(byLine, want) {
		t.Errorf("refused %v, want %v", byLine, want)
	}
}
