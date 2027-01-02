package resolver_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// Each built-in, and what the message calls it when an interface and when a class extends it.
var extendable = []struct{ text, joined, class string }{
	{"Date", "Date", "Date"},
	{"URL", "URL", "URL"},
	{"Map<string, Date>", "Map<string, Date>", "Map"},
	{"Set<string>", "Set<string>", "Set"},
	{"Array<string>", "string[]", "Array"},
	{"ReadonlyMap<string, Date>", "ReadonlyMap<string, Date>", ""},
	{"ReadonlySet<string>", "ReadonlySet<string>", ""},
	{"ReadonlyArray<string>", "readonly string[]", ""},
	{"Pair", "Pair", ""},
	{"Temporal.PlainDate", "PlainDate", "Temporal.PlainDate"},
	{"RegExp", "", "RegExp"},
	{"Promise<string>", "", "Promise"},
}

const extendedHeader = "type Pair = [string, number];\ndeclare const tag: unique symbol;\n"

// extendedForm declares one type per built-in and form, named `<form><index>`.
func extendedDeclarations(form string) (header string) {
	header = extendedHeader
	for index, builtin := range extendable {
		header += fmt.Sprintf(form, index, builtin.text) + "\n"
	}
	return header
}

func TestExtendedBuiltin_InterfaceWithDataIsRefused(t *testing.T) {
	for _, form := range []string{
		"interface X%[1]d extends %[2]s {label: string}",
		"interface X%[1]d extends %[2]s {go(): void}",
		"interface X%[1]d extends %[2]s {label?: string; readonly __brand: 'x'}",
		"interface Base%[1]d extends %[2]s {label: string}; interface X%[1]d extends Base%[1]d {}",
		"interface Base%[1]d extends %[2]s {readonly __brand: 'x'}; interface X%[1]d extends Base%[1]d {label: string}",
	} {
		checkExtended(t, form, func(index int) string {
			if extendable[index].joined == "" {
				return ""
			}
			return "is joined with `" + extendable[index].joined + "`"
		})
	}
}

// A class loses its methods and `instanceof` when it is read back, so a brand or nothing of its own is refused too.
func TestExtendedBuiltin_ClassIsRefused(t *testing.T) {
	for _, form := range []string{
		"declare class X%[1]d extends %[2]s {label: string}",
		"declare class X%[1]d extends %[2]s {go(): void}",
		"declare class X%[1]d extends %[2]s {readonly __brand: 'x'}",
		"declare class X%[1]d extends %[2]s {}",
		"declare class Base%[1]d extends %[2]s {}; declare class X%[1]d extends Base%[1]d {}",
		"declare class X%[1]d<Item> extends %[2]s {item: Item}",
	} {
		checkExtended(t, form, func(index int) string {
			if extendable[index].class == "" {
				return "-"
			}
			return "class `X" + fmt.Sprint(index) + "` extends `" + extendable[index].class + "` and is not registered with both `serialize` and `deserialize`"
		})
	}
}

// checkExtended wants one message holding want(index) at the root and one level deeper, none for "", anything for "-".
func checkExtended(t *testing.T, form string, want func(index int) string) {
	t.Helper()
	var names []string
	for index := range extendable {
		name := fmt.Sprintf("X%d", index)
		if strings.Contains(form, "<Item>") {
			name += "<number>"
		}
		if want(index) != "-" {
			names = append(names, name, "{deep: "+name+"[]}")
		}
	}
	eachTypeCall(t, extendedDeclarations(form), diagnostics.CodeObjectJoinedWithBuiltin, names, func(t *testing.T, typeText string, messages []string) {
		var index int
		if _, err := fmt.Sscanf(typeText[strings.Index(typeText, "X"):], "X%d", &index); err != nil {
			t.Fatal(err)
		}
		if text := want(index); text == "" {
			requireNoJoin(t, form+" "+typeText, messages)
		} else if len(messages) != 1 || !strings.Contains(messages[0], text) {
			t.Errorf("%s as %s: want one message with %q, got %q", form, typeText, text, messages)
		}
	})
}

var acceptedExtends = map[string]string{
	"interface X%[1]d extends %[2]s {readonly __brand: 'x'}":                                                                "%s & {readonly __brand: 'x'}",
	"interface X%[1]d extends %[2]s {readonly [tag]: 'x'}":                                                                  "%s & {readonly [tag]: 'x'}",
	"interface X%[1]d extends %[2]s {unit?: 'kg'}":                                                                          "%s & {unit?: 'kg'}",
	"interface X%[1]d extends %[2]s {}":                                                                                     "%s",
	"interface Base%[1]d extends %[2]s {readonly __brand: 'x'}; interface X%[1]d extends Base%[1]d {}":                      "%s & {readonly __brand: 'x'}",
	"interface Base%[1]d extends %[2]s {readonly __a: 1}; interface X%[1]d extends Base%[1]d {readonly __b: 2}":             "%s & {readonly __a: 1} & {readonly __b: 2}",
	"interface Own%[1]d<Id extends string> extends %[2]s {readonly __brand: Id}; interface X%[1]d extends Own%[1]d<'x'> {}": "%s & {readonly __brand: 'x'}",
	"interface Self%[1]d {readonly __brand: 'x'}; interface X%[1]d extends %[2]s, Self%[1]d {}":                             "%s & {readonly __brand: 'x'}",
}

func TestExtendedBuiltin_BrandHasTheIDOfTheJoinStatic(t *testing.T) { checkExtendedIDs(t, "static") }
func TestExtendedBuiltin_BrandHasTheIDOfTheJoinValue(t *testing.T)  { checkExtendedIDs(t, "reflect") }

func checkExtendedIDs(t *testing.T, shape string) {
	t.Helper()
	for _, form := range slices.Sorted(maps.Keys(acceptedExtends)) {
		source, count := extendedDeclarations(form), 0
		for index, builtin := range extendable {
			joined := fmt.Sprintf(acceptedExtends[form], builtin.text)
			for _, pair := range [][2]string{{fmt.Sprintf("X%d", index), joined}, {fmt.Sprintf("{deep: X%d}", index), "{deep: " + joined + "}"}} {
				source += joinCalls[shape](count, pair[0]) + "\n" + joinCalls[shape](count+1, pair[1]) + "\n"
				count += 2
			}
		}
		sites, problems := scanJoin(t, source)
		if len(sites) != count || len(problems) > 0 {
			t.Fatalf("%s: want %d sites and no problem, got %d and %v", form, count, len(sites), problems)
		}
		for index := 0; index < count; index += 2 {
			if sites[index].ID != sites[index+1].ID {
				t.Errorf("%s, %s: another id than `%s`", form, extendable[index/4].text, acceptedExtends[form])
			}
		}
	}
}

// A list is a list only when TypeScript says so: a type argument of a class or interface is no item type.
func TestExtendedBuiltin_TypeArgumentIsNoItem(t *testing.T) {
	const declarations = `declare class L<K> extends Array<string> {key: K}
interface Page<Item> extends Array<Item> {next: string}
interface Rows<Item> extends Array<Item> {}
interface Tree extends Array<Tree> {readonly __brand: 'tree'}
interface Twin extends Array<Twin> {readonly __brand: 'tree'}
`
	for shape, call := range map[string]string{"static": "static", "value": "reflect"} {
		t.Run(shape, func(t *testing.T) {
			source := declarations
			for index, typeText := range []string{"number[]", "string[]", "L<number>", "Page<string>", "Rows<string>", "Tree", "Twin"} {
				source += joinCalls[call](index, typeText) + "\n"
			}
			sites, _ := scanJoin(t, source)
			if len(sites) != 7 {
				t.Fatalf("want 7 sites, got %d", len(sites))
			}
			// A list is an interface with a base type of its own in the lib, and no id may move for it.
			if sites[1].ID != "uZsGigj" {
				t.Errorf("the id of string[] changed: %s", sites[1].ID)
			}
			if sites[2].ID == sites[0].ID || sites[3].ID == sites[1].ID {
				t.Error("`L<number>` or `Page<string>` is read as a plain list")
			}
			if sites[4].ID != sites[1].ID || sites[5].ID != sites[6].ID {
				t.Error("two equal types have two ids")
			}
		})
	}
}

const registeredCallImports = classRegImports + "import {createValidateFn} from '@mionjs/run-types';\n"

// The base is registered nowhere: only the class a call names counts.
const registeredClass = "class Base extends Date {}\nexport class Meeting extends Base {label = 'hi'; cancel(): void {}}\n"

var registrations = map[string]bool{
	"registerClassSerializer(Meeting, {serialize: (meeting: Meeting): string => meeting.label, deserialize: (label: string) => new Meeting(label)});": true,
	"registerClassSerializer(Meeting, {serialize: (meeting: Meeting): string => meeting.label});":                                                     false,
	"registerClassSerializer(Meeting);": false,
	"registerClassSerializer(Meeting, {deserialize: (label: string) => new Meeting(label)});": false,
	"": false,
}

// An error fails with either setting of onlyDataTypes; a registered class builds with both.
func TestExtendedBuiltin_RegisteredClass(t *testing.T) {
	for registration, builds := range registrations {
		for name, sources := range map[string]map[string]string{
			"same file": {"entry.ts": registeredCallImports + registeredClass + registration},
			"another file": {
				"entry.ts":    registeredCallImports + "import {Meeting} from './meeting.js';\n",
				"meeting.ts":  registeredClass,
				"register.ts": classRegImports + "import {Meeting} from './meeting.js';\n" + registration,
			},
		} {
			sources["entry.ts"] += "\nexport const toJson = createJsonEncoderFn<Meeting>();\ndeclare const meeting: {at: Meeting};\nexport const isMeeting = createValidateFn(meeting);\n"
			for _, onlyData := range []bool{true, false} {
				response := scanFilesWith(t, sources, constants.TargetJS, func(opts *resolver.Options) { opts.OnlyDataTypes = onlyData })
				var found []string
				for _, diagnostic := range response.Diagnostics {
					if diagnostic.Level == diagnostics.LevelDevError || diagnostic.Level == diagnostics.LevelRuntimeError {
						found = append(found, diagnostic.Code)
					}
				}
				want := []string{diagnostics.CodeObjectJoinedWithBuiltin, diagnostics.CodeObjectJoinedWithBuiltin}
				if builds {
					want = nil
				}
				if !slices.Equal(found, want) {
					t.Errorf("%s, onlyDataTypes %v, %q: want %v, got %v", name, onlyData, registration, want, found)
				}
			}
		}
	}
}

// Another class of the same name, or without one, has no serializer of its own; one registration covers a generic class.
func TestExtendedBuiltin_RegistrationIsOfOneClass(t *testing.T) {
	const handler = ", {serialize: (): string => '', deserialize: (text: string): never => { throw 0; }});\n"
	for _, call := range []string{"export const a = createValidateFn<%s>();", "declare const value: %s;\nexport const a = createValidateFn(value);"} {
		for typeText, want := range map[string]string{
			"Meeting":        "class `Meeting` extends `Map`",
			"typeof unnamed": "an unnamed class extends `Map`",
			"Range<number>":  "",
		} {
			if typeText == "typeof unnamed" {
				typeText = "InstanceType<typeof unnamed>"
			}
			sources := map[string]string{
				"entry.ts": registeredCallImports + "import type {Range} from './range.js';\nexport class Meeting extends Map<string, Date> {}\nexport const unnamed = class extends Map<string, Date> {};\n" +
					fmt.Sprintf(call, typeText),
				"range.ts": classRegImports + "export class Range<Item> extends Map<string, Item> {}\nregisterClassSerializer(Range" + handler +
					"class Meeting extends Date {label = ''}\nregisterClassSerializer(Meeting" + handler +
					"const other = class extends Date {label = ''};\nregisterClassSerializer(other" + handler,
			}
			var messages []string
			for _, diagnostic := range scanFilesWithTarget(t, sources, constants.TargetJS).Diagnostics {
				if diagnostic.Code == diagnostics.CodeObjectJoinedWithBuiltin {
					messages = append(messages, diagnostic.Args[0])
				}
			}
			if want == "" && len(messages) > 0 || want != "" && (len(messages) != 1 || !strings.Contains(messages[0], want)) {
				t.Errorf("%s: want %q, got %q", typeText, want, messages)
			}
		}
	}
}

// What the built-in has can be restated, not narrowed; a base of any place counts.
func TestExtendedBuiltin_InheritedMembersAndBases(t *testing.T) {
	const declarations = `interface Narrow extends Array<string> {[index: number]: 'a' | 'b'}
interface Wider extends Array<{a: string}> {[index: number]: {a: string; b: Date}}
interface Same extends Array<string> {[index: number]: string}
interface Sized {readonly size: number}
interface First extends Map<string, Date>, Sized {}
interface Last extends Sized, Map<string, Date> {}
declare class Base {a: number}
declare class Merged extends Base {}
interface Merged extends Map<string, Date> {}
`
	refused := map[string]string{"Narrow": "joined with `string[]`", "Wider": "joined with", "Merged": "class `Merged` extends `Map`"}
	eachTypeCall(t, declarations, diagnostics.CodeObjectJoinedWithBuiltin, []string{"Narrow", "Wider", "Same", "First", "Last", "Merged"},
		func(t *testing.T, typeText string, messages []string) {
			if want := refused[typeText]; want == "" {
				requireNoJoin(t, typeText, messages)
			} else if len(messages) != 1 || !strings.Contains(messages[0], want) {
				t.Errorf("%s: want one message with %q, got %q", typeText, want, messages)
			}
		})
}

// An interface of the lib over a list is not data, as any platform type; one of the project over it is a join.
func TestExtendedBuiltin_LibInterfaceIsNotData(t *testing.T) {
	const declarations = "import {createValidateFn} from '@mionjs/run-types';\ninterface Own extends RegExpMatchArray {label: string}\n"
	for _, call := range []string{"export const a = createValidateFn<{id: string; m: %s}>();", "declare const value: {id: string; m: %s};\nexport const a = createValidateFn(value);"} {
		for _, onlyData := range []bool{true, false} {
			codesOf := func(typeText string) []string {
				sources := map[string]string{"entry.ts": declarations + fmt.Sprintf(call, typeText)}
				return codesIn(scanFilesWith(t, sources, constants.TargetJS, func(opts *resolver.Options) { opts.OnlyDataTypes = onlyData }).Diagnostics)
			}
			for _, typeText := range []string{"RegExpMatchArray", "TemplateStringsArray"} {
				if got, want := codesOf(typeText), codesOf("Promise<string>"); len(want) == 0 || !slices.Equal(got, want) {
					t.Errorf("%s, onlyDataTypes %v: want the codes of a Promise %v, got %v", typeText, onlyData, want, got)
				}
			}
			if got := codesOf("Own"); !contains(got, diagnostics.CodeObjectJoinedWithBuiltin) {
				t.Errorf("Own, onlyDataTypes %v: got %v", onlyData, got)
			}
		}
	}
}

// Lint asks for the messages only, so the registration sits in a file nothing scanned yet.
func TestExtendedBuiltin_LintSeesTheRegistrationOfAnotherFile(t *testing.T) {
	sources := map[string]string{
		"entry.ts":    classRegImports + "import {Meeting} from './meeting.js';\nexport const toJson = createJsonEncoderFn<Meeting>();\n",
		"meeting.ts":  registeredClass,
		"register.ts": "export {};\n",
	}
	session := setupInline(t, sources)
	hasError := func() bool {
		t.Helper()
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeRtDiagnostics: true})
		if response.Error != "" {
			t.Fatal(response.Error)
		}
		return contains(codesIn(response.Diagnostics), diagnostics.CodeObjectJoinedWithBuiltin)
	}
	edit := func(register string) {
		t.Helper()
		sources = maps.Clone(sources)
		maps.Copy(sources, realMarkerOverlay(t))
		sources["register.ts"] = register
		if response := session.Dispatch(protocol.Request{Op: protocol.OpSetSources, Sources: sources, KeepProject: true}); response.Error != "" {
			t.Fatal(response.Error)
		}
	}
	if !hasError() {
		t.Error("no error before the registration")
	}
	edit(classRegImports + "import {Meeting} from './meeting.js';\nregisterClassSerializer(Meeting, {serialize: (meeting: Meeting): string => meeting.label, deserialize: (label: string) => new Meeting(label)});\n")
	if hasError() {
		t.Error("an error after the registration was added")
	}
	edit("export {};\n")
	if !hasError() {
		t.Error("no error after the registration was removed")
	}
}

// Joined or extended by an interface, a class has lost its own serializer.
func TestExtendedBuiltin_RegisteredClassInsideAJoinIsRefused(t *testing.T) {
	source := classRegImports + registeredClass +
		"registerClassSerializer(Meeting, {serialize: (meeting: Meeting): string => meeting.label, deserialize: (label: string) => new Meeting(label)});\ninterface Party extends Meeting {}\n" +
		"export const a = createJsonEncoderFn<Party>();\nexport const b = createJsonEncoderFn<Meeting & {readonly __brand: 'x'}>();\n"
	response := scanFilesWithTarget(t, map[string]string{"entry.ts": source}, constants.TargetJS)
	count := 0
	for _, code := range codesIn(response.Diagnostics) {
		if code == diagnostics.CodeObjectJoinedWithBuiltin {
			count++
		}
	}
	if count != 2 {
		t.Errorf("want 2 errors, got %v", codesIn(response.Diagnostics))
	}
}

func TestExtendedBuiltin_ErrorAndBlobAreReadByTheirMembers(t *testing.T) {
	eachTypeCall(t, "interface Coded extends Error {code: string}\ndeclare class Failure extends Error {code: string}\ninterface Photo extends Blob {width: number}\n",
		diagnostics.CodeObjectJoinedWithBuiltin, []string{"Coded", "Failure", "Photo"}, requireNoJoin)
}
