package resolver_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// onlyDataFamilies is one factory call per run-types function family; %s is the type, %s the value argument.
var onlyDataFamilies = []struct{ name, call string }{
	{"validate", "createValidateFn<%s>(%s)"},
	{"validationErrors", "createGetValidationErrorsFn<%s>(%s)"},
	{"validateStrict", "createValidateFn<%s>(%s, {checkUnknowns: true})"},
	{"jsonEncoderClone", "createJsonEncoderFn<%s>(%s, {strategy: 'clone'})"},
	{"jsonEncoderMutate", "createJsonEncoderFn<%s>(%s, {strategy: 'mutate'})"},
	{"jsonEncoderCompact", "createJsonEncoderFn<%s>(%s, {strategy: 'compact'})"},
	{"jsonDecoderClone", "createJsonDecoderFn<%s>(%s, {strategy: 'clone'})"},
	{"jsonDecoderCompact", "createJsonDecoderFn<%s>(%s, {strategy: 'compact'})"},
	{"jsonParse", "createJsonParseFn<%s>(%s)"},
	{"parse", "createParseFn<%s>(%s)"},
	{"prepareForJson", "createPrepareForJsonFn<%s>(%s)"},
	{"restoreFromJson", "createRestoreFromJsonFn<%s>(%s)"},
	{"removeUnknownKeys", "createRemoveUnknownKeysFn<%s>(%s)"},
	{"formatTransform", "createFormatTransformFn<%s>(%s)"},
	{"jsonSchema", "createJsonSchemaFn<%s>(%s)"},
	{"standardSchema", "createStandardSchema<%s>(%s)"},
	{"mockData", "createMockDataFn<%s>(%s)"},
}

// onlyDataPositions puts a non-data value at each position below the root; want is the reported path.
var onlyDataPositions = []struct{ name, typ, want string }{
	{"property", "{a: number; b: () => void}", "`b` (a function)"},
	{"optional property", "{a: number; b?: RegExp}", "`b` (a `RegExp`)"},
	{"index value", "{[key: string]: number | Promise<number>}", "`[key] | arm"},
	{"union arm", "string | symbol", "`| arm"},
	{"array item", "{a: number; b: SharedArrayBuffer[]}", "`b[]` (`SharedArrayBuffer`, no JSON form)"},
	{"Set item", "{a: number; s: Set<() => void>}", "`s<item>` (a function)"},
	{"Map value", "{a: number; m: Map<string, Uint8Array>}", "`m<value>`"},
	{"tuple slot", "{t: [number, symbol]}", "`t[1]` (a symbol)"},
	{"optional tuple slot", "{t: [number, RegExp?]}", "`t[1]` (a `RegExp`)"},
	{"rest slot", "{t: [number, ...(() => void)[]]}", "`t[1]` (a function)"},
	{"nested", "{a: {b: {c: number; d: () => void}}}", "`a.b.d` (a function)"},
	{"symbol key", "{a: number; [tag]: string}", "`[tag]` (a symbol key)"},
	{"class field", "Holder", "`fn` (a function)"},
	{"class method", "{h: Holder}", "`h.method` (a function)"},
	{"__proto__ key", "{a: number; __proto__: string}", "`__proto__` (a `__proto__` key)"},
	{"symbol index", "{a: number; [k: symbol]: string}", "`[key: symbol]` (a symbol key)"},
	{"shared type", "{a: Handlers; b: Handlers; c: Handlers}", "`a.onSave` (a function, and 2 more paths)"},
}

const onlyDataPrelude = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn, createParseFn, createPrepareForJsonFn, createRestoreFromJsonFn, createRemoveUnknownKeysFn, createFormatTransformFn, createJsonSchemaFn, createStandardSchema} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
export const tag: unique symbol = Symbol('tag');
export interface Handlers { onSave: () => void }
export class Holder { a = 1; fn = () => 1; method(): number { return 1; } }
`

// onlyDataSource writes one call per position for a family, in the static `f<T>()` or value `f(v)` shape.
func onlyDataSource(call string, valueShape bool) string {
	var source strings.Builder
	source.WriteString(onlyDataPrelude)
	for i, position := range onlyDataPositions {
		typeArg, valueArg := position.typ, "undefined"
		if valueShape {
			fmt.Fprintf(&source, "declare const v%d: %s;\n", i, position.typ)
			typeArg, valueArg = "typeof v"+fmt.Sprint(i), "v"+fmt.Sprint(i)
		}
		fmt.Fprintf(&source, "export const f%d = "+call+";\n", i, typeArg, valueArg)
	}
	return source.String()
}

func scanOnlyData(t *testing.T, source string, onlyDataTypes bool) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"site.ts": source}, func(_ *program.Options, opts *resolver.Options) {
		opts.OnlyDataTypes = onlyDataTypes
	})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"site.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatalf("scanFiles: %s", response.Error)
	}
	return response
}

func onlyDataDiagsByLine(response protocol.Response) map[int][]diagnostics.Diagnostic {
	byLine := map[int][]diagnostics.Diagnostic{}
	for _, diagnostic := range response.Diagnostics {
		if diagnostic.Code == diagnostics.CodeOnlyDataTypesNonData {
			byLine[diagnostic.Site.StartLine] = append(byLine[diagnostic.Site.StartLine], diagnostic)
		}
	}
	return byLine
}

// Each position once per call, both shapes; off leaves generated modules and every other diagnostic unchanged.
func TestOnlyDataTypes_EveryFamilyEveryPosition(t *testing.T) {
	for _, family := range onlyDataFamilies {
		for _, valueShape := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/value=%v", family.name, valueShape), func(t *testing.T) {
				source := onlyDataSource(family.call, valueShape)
				on, off := scanOnlyData(t, source, true), scanOnlyData(t, source, false)
				byLine := onlyDataDiagsByLine(on)
				lines := strings.Split(source, "\n")
				for i, position := range onlyDataPositions {
					line := slices.IndexFunc(lines, func(text string) bool { return strings.HasPrefix(text, fmt.Sprintf("export const f%d ", i)) }) + 1
					found := byLine[line]
					if len(found) != 1 || !strings.Contains(argsText(found[0]), position.want) {
						t.Errorf("%s: want one %s naming %s on line %d, got %v", position.name, diagnostics.CodeOnlyDataTypesNonData, position.want, line, found)
					}
				}
				if len(onlyDataDiagsByLine(off)) != 0 {
					t.Errorf("flag off still reports %s", diagnostics.CodeOnlyDataTypesNonData)
				}
				if !maps.Equal(on.EntryModules, off.EntryModules) {
					t.Error("generated modules differ between onlyDataTypes on and off")
				}
				if otherCodes(on) != otherCodes(off) {
					t.Errorf("other diagnostics differ:\non:  %s\noff: %s", otherCodes(on), otherCodes(off))
				}
			})
		}
	}
}

func otherCodes(response protocol.Response) string {
	var codes []string
	for _, diagnostic := range response.Diagnostics {
		if diagnostic.Code != diagnostics.CodeOnlyDataTypesNonData {
			codes = append(codes, fmt.Sprintf("%s@%d:%s", diagnostic.Code, diagnostic.Site.StartLine, argsText(diagnostic)))
		}
	}
	slices.Sort(codes)
	return strings.Join(codes, "\n")
}

// One position, the static call shape.
func TestOnlyDataTypes_StaticShape(t *testing.T) {
	const source = `import {createValidateFn} from '@mionjs/run-types';
export const isUser = createValidateFn<{a: number; b: () => void}>();
`
	if found := onlyDataDiagsByLine(scanOnlyData(t, source, true))[2]; len(found) != 1 || !strings.Contains(argsText(found[0]), "`b` (a function)") {
		t.Errorf("want one report naming `b`, got %v", found)
	}
}

// The same position, the value call shape.
func TestOnlyDataTypes_ValueShape(t *testing.T) {
	const source = `import {createValidateFn} from '@mionjs/run-types';
declare const user: {a: number; b: () => void};
export const isUser = createValidateFn(user);
`
	if found := onlyDataDiagsByLine(scanOnlyData(t, source, true))[3]; len(found) != 1 || !strings.Contains(argsText(found[0]), "`b` (a function)") {
		t.Errorf("want one report naming `b`, got %v", found)
	}
}

// Data types, prototype methods, statics, private members, the root itself and a class-serializer registration are
// never reported, in either call shape.
func TestOnlyDataTypes_NotReported(t *testing.T) {
	const source = `import {createValidateFn} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
export class Pet { name = 'rex'; private secret = /x/; static make = () => new Pet(); get loud(): string { return this.name; } }
export const isPet = createValidateFn<Pet>();
declare const pet: Pet;
export const isPetV = createValidateFn(pet);
export const isPlain = createValidateFn<{a: string; b: Date[]; c: Map<string, Set<number>>; d?: never}>();
declare const plain: {a: string; b: Date[]; c: Map<string, Set<number>>; d?: never};
export const isPlainV = createValidateFn(plain);
export const isFn = createValidateFn<() => void>();
export const isBuffer = createValidateFn<SharedArrayBuffer>();
export class Money { cents = 0; constructor(cents = 0) { this.cents = cents; } add(other: Money): Money { return new Money(this.cents + other.cents); } }
registerClassSerializer<Money, {c: number}>(Money, {serialize: (money) => ({c: money.cents}), deserialize: (wire) => new Money(wire.c)});
`
	if found := onlyDataDiagsByLine(scanOnlyData(t, source, true)); len(found) != 0 {
		t.Errorf("want no %s, got %v", diagnostics.CodeOnlyDataTypesNonData, found)
	}
}

// A class-serializer registration is skipped, but a family call on the same class is reported.
func TestOnlyDataTypes_ClassSerializerSkippedFamilyReported(t *testing.T) {
	const source = `import {createJsonEncoderFn} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
export class Money { cents = 0; constructor(cents = 0) { this.cents = cents; } add(other: Money): Money { return new Money(this.cents + other.cents); } }
registerClassSerializer<Money, {c: number}>(Money, {serialize: (money) => ({c: money.cents}), deserialize: (wire) => new Money(wire.c)});
export const encode = createJsonEncoderFn<Money>();
`
	byLine := onlyDataDiagsByLine(scanOnlyData(t, source, true))
	if len(byLine) != 1 || len(byLine[5]) != 1 || !strings.Contains(argsText(byLine[5][0]), "`add` (a function)") {
		t.Errorf("want one report naming `add` on line 5 only, got %v", byLine)
	}
}

// The message names the user's type, or says the call's type for an unnamed one, and caps the listed paths; both
// call shapes.
func TestOnlyDataTypes_MessageNamesTypeAndCapsPaths(t *testing.T) {
	const source = `import {createValidateFn} from '@mionjs/run-types';
export interface Callbacks { a: () => void; b: () => void; c: () => void; d: () => void; e: () => void; f: () => void; g: () => void; h: () => void; i: () => void; j: () => void }
export const isCallbacks = createValidateFn<Callbacks>();
declare const callbacks: Callbacks;
export const isCallbacksV = createValidateFn(callbacks);
export const isInline = createValidateFn<{cb: () => void}>();
`
	byLine := onlyDataDiagsByLine(scanOnlyData(t, source, true))
	for _, line := range []int{3, 5} {
		if found := byLine[line]; len(found) != 1 || !strings.Contains(argsText(found[0]), "`Callbacks` ") || !strings.Contains(argsText(found[0]), "and 2 more") {
			t.Errorf("line %d: want one message naming `Callbacks` with 8 paths and 2 more, got %v", line, found)
		}
	}
	if found := byLine[6]; len(found) != 1 || !strings.HasPrefix(argsText(found[0]), "This call's type ") {
		t.Errorf("line 6: want the unnamed type as plain text, got %v", found)
	}
}

func argsText(diagnostic diagnostics.Diagnostic) string {
	return strings.Join(diagnostic.Args, " ")
}

// A brand leaves its base what it is, data or not.
var brandedBaseRows = []struct {
	typeText string
	isData   bool
}{
	{"`id-${string}` & {readonly __brand: 'Id'}", true},
	{"{id: `id-${string}` & {readonly __brand: 'Id'}}", true},
	{"Uppercase<string> & {readonly __brand: 'Id'}", true},
	{"Lowercase<string> & {readonly __brand: 'Id'}", true},
	{"string[] & {x: 1}", true},
	{"[string] & {x: 1}", true},
	{"Date & {x: 1}", true},
	{"URL & {x: 1}", true},
	{"Map<string, number> & {x: 1}", true},
	{"Set<string> & {x: 1}", true},
	{"{r: RegExp & {x: 1}}", false},
	{"{b: Uint8Array & {x: 1}}", false},
	{"{p: Promise<string> & {x: 1}}", false},
	{"Map<string, () => void> & {x: 1}", false},
}

func TestOnlyDataTypes_BrandedBases(t *testing.T) {
	for _, row := range brandedBaseRows {
		source := "import {createValidateFn} from '@mionjs/run-types';\ndeclare const value: " + row.typeText + ";\n" +
			"export const isStatic = createValidateFn<" + row.typeText + ">();\nexport const isValue = createValidateFn(value);\n"
		byLine := onlyDataDiagsByLine(scanOnlyData(t, source, true))
		for line, form := range map[int]string{3: "static", 4: "value"} {
			if reported := len(byLine[line]) > 0; reported == row.isData {
				t.Errorf("%s (%s): reported as non-data = %v, want %v", row.typeText, form, reported, !row.isData)
			}
		}
	}
}

// noValueCases: want is the args text, "" for no message.
var noValueCases = []struct{ name, typ, want string }{
	{"member", "{a: number; n: never}", "No value can have this call's type `n` is `never`"},
	{"two joined objects", "{id: string; n: string} & {id: number; n: string}", "No value can have this call's type `id` is `never`"},
	{"two joined literals", "{k: 'x'} & {k: 'y'}", "No value can have this call's type `k` is `never`"},
	{"named", "Clash", "No value can have type `Clash` `id` is `never`"},
	{"nested", "{p: {q: {a: never}}}", "No value can have this call's type `p.q.a` is `never`"},
	{"optional parent", "{p?: {a: never}}", "A part of this call's type can have no value `p.a` is `never`"},
	{"array item", "{a: never}[]", "A part of this call's type can have no value `[].a` is `never`"},
	{"tuple slot", "[string, {a: never}]", "No value can have this call's type `[1].a` is `never`"},
	{"Map value", "Map<string, {a: never}>", "A part of type `Map` can have no value `<value>.a` is `never`"},
	{"Map key", "Map<{a: never}, string>", "A part of type `Map` can have no value `<key>.a` is `never`"},
	{"Set item", "Set<{a: never}>", "A part of type `Set` can have no value `<item>.a` is `never`"},
	{"optional slot", "[string, {a: never}?]", "A part of this call's type can have no value `[1].a` is `never`"},
	{"rest slot", "[string, ...{a: never}[]]", "A part of this call's type can have no value `[1].a` is `never`"},
	{"index value", "Record<string, {a: never}>", "A part of type `Record` can have no value `[key].a` is `never`"},
	{"two places", "{p: Clash; q: Clash; r: {b: never}}", "No value can have this call's type `p.id` is `never`, and 1 more path, `r.b` is `never`"},
	{"every union arm", "{a: never} | {b: never}", "No value can have this call's type `| arm 1.a` is `never`, `| arm 2.b` is `never`"},
	{"one union arm", "{a: never} | {b: string}", ""},
	{"one union arm, dead deeper", "{p: {a: never}} | {b: string}", ""},
	{"one union arm, in a property", "{u: {k: 'x'} & {k: 'y'} | string}", ""},
	{"optional never", "{a?: never; b: string}", ""},
	{"never index value", "Record<string, never>", ""},
}

// One message per call and nothing else: an error with onlyDataTypes, a warning without.
func TestNoValue_EveryFamilyOneMessage(t *testing.T) {
	for _, family := range onlyDataFamilies {
		for _, valueShape := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/value=%v", family.name, valueShape), func(t *testing.T) {
				var source strings.Builder
				source.WriteString(onlyDataPrelude + "type Clash = {id: string} & {id: number};\n")
				firstLine := strings.Count(source.String(), "\n") + 1
				for i, testCase := range noValueCases {
					typeArg, valueArg := testCase.typ, "undefined"
					declared := ""
					if valueShape {
						declared = fmt.Sprintf("declare const v%d: %s; ", i, testCase.typ)
						typeArg, valueArg = "typeof v"+fmt.Sprint(i), "v"+fmt.Sprint(i)
					}
					fmt.Fprintf(&source, declared+"export const f%d = "+family.call+";\n", i, typeArg, valueArg)
				}
				for _, onlyDataTypes := range []bool{true, false} {
					code := diagnostics.CodeTypeHasNoValue
					if onlyDataTypes {
						code = diagnostics.CodeOnlyDataTypesNoValue
					}
					byLine := map[int][]string{}
					for _, diagnostic := range scanOnlyData(t, source.String(), onlyDataTypes).Diagnostics {
						// Not about `never`: the unknown-keys copy of a union of objects has its own note.
						if strings.HasPrefix(diagnostic.Code, "unknown-keys-object-union") {
							continue
						}
						byLine[diagnostic.Site.StartLine] = append(byLine[diagnostic.Site.StartLine], diagnostic.Code+" "+argsText(diagnostic))
					}
					for i, testCase := range noValueCases {
						var want []string
						if testCase.want != "" {
							want = []string{code + " " + testCase.want}
						}
						if got := byLine[firstLine+i]; !slices.Equal(got, want) {
							t.Errorf("onlyDataTypes=%v, %s: want %v, got %v", onlyDataTypes, testCase.name, want, got)
						}
					}
				}
			})
		}
	}
}

// A value typed `never` or as a clash, passed alone: TypeScript infers `unknown`, mion reads the declared type.
func TestNoValue_ValueAlone(t *testing.T) {
	for _, row := range []struct{ name, typ string }{
		{"literal clash", "{k: 0} & {k: 1}"},
		{"member clash", "{id: string; n: string} & {id: number; n: string}"},
		{"clash in a property", "{c: {k: 0} & {k: 1}}"},
		{"clash in a dropped union arm", "({k: 0} & {k: 1}) | string"},
		{"never", "never"},
	} {
		t.Run(row.name, func(t *testing.T) {
			response := scanOnlyData(t, "import {createValidateFn, getRunTypeId} from '@mionjs/run-types';\n"+
				"type T = "+row.typ+"; declare const v: T;\n"+
				"export const ids = [getRunTypeId<T>(), getRunTypeId(v)];\n"+
				"export const isStatic = createValidateFn<T>(undefined, {checkUnknowns: true});\n"+
				"export const isValue = createValidateFn(v, {checkUnknowns: true});\n", false)
			if len(response.Sites) != 4 {
				t.Fatalf("want 4 sites, got %d", len(response.Sites))
			}
			if static, value := response.Sites[0].ID, response.Sites[1].ID; static != value {
				t.Errorf("getRunTypeId: static %s, value %s", static, value)
			}
			if static, value := response.Sites[2].ID, response.Sites[3].ID; static != value {
				t.Errorf("createValidateFn: static %s, value %s", static, value)
			}
			messages := map[int][]string{}
			for _, diagnostic := range response.Diagnostics {
				messages[diagnostic.Site.StartLine] = append(messages[diagnostic.Site.StartLine], diagnostic.Code+" "+argsText(diagnostic))
			}
			if !slices.Equal(messages[4], messages[5]) {
				t.Errorf("static says %v, value says %v", messages[4], messages[5])
			}
		})
	}
}
