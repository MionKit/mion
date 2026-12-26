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
	{"never member", "{a: number; n: never}", "`n` (`never`)"},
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

// A branded template literal is a plain string; an array, a tuple or an unchecked text rule with extra keys is not data.
var brandedBaseRows = []struct {
	typeText string
	isData   bool
}{
	{"`id-${string}` & {readonly __brand: 'Id'}", true},
	{"{id: `id-${string}` & {readonly __brand: 'Id'}}", true},
	{"Uppercase<string> & {readonly __brand: 'Id'}", false},
	{"Lowercase<string> & {readonly __brand: 'Id'}", false},
	{"string[] & {x: 1}", false},
	{"[string] & {x: 1}", false},
	{"Date & {x: 1}", false},
	{"Map<string, number> & {x: 1}", false},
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
