package convert_test

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
)

// declIDs resolves every recognized declaration of main.ts and returns
// name → structural id. The name key is the TYPE name when present, else the
// const name — stable across forms because conversion preserves both.
func declIDs(t testing.TB, source string) map[string]string {
	return declIDsIn(t, map[string]string{"main.ts": source})
}

// declIDsIn is declIDs over a full sources map (extra files carry ambients
// like the Temporal fixture); ids are read from main.ts.
func declIDsIn(t testing.TB, sources map[string]string) map[string]string {
	t.Helper()
	prog, session, cwd := setupConvert(t, sources)
	defer session.Close()
	absPath := tspath.ResolvePath(cwd, "main.ts")
	ids, idsErr := convert.DeclarationIDs(prog, session.Checker(), session.Cache(), session.MarkerOptions(), absPath)
	if idsErr != nil {
		t.Fatalf("DeclarationIDs: %v", idsErr)
	}
	return ids
}

func declGraphsIn(t testing.TB, sources map[string]string) map[string]string {
	t.Helper()
	prog, session, cwd := setupConvert(t, sources)
	defer session.Close()
	absPath := tspath.ResolvePath(cwd, "main.ts")
	graphs, graphsErr := convert.DeclarationGraphs(prog, session.Checker(), session.Cache(), session.MarkerOptions(), absPath)
	if graphsErr != nil {
		t.Fatalf("DeclarationGraphs: %v", graphsErr)
	}
	return graphs
}

// convertAndCheckIDs converts source to target and asserts every declaration
// resolves to the SAME structural id (C2) AND the same canonical reflection
// graph (C6 — information the id ignores must survive too) afterwards.
func convertAndCheckIDs(t *testing.T, source string, target convert.Target) string {
	t.Helper()
	return convertAndCheckIDsIn(t, map[string]string{"main.ts": source}, target)
}

// convertAndCheckIDsIn is the same oracle over a full sources map: main.ts is
// the converted file, everything else rides along unchanged (ambients).
func convertAndCheckIDsIn(t *testing.T, sources map[string]string, target convert.Target) string {
	t.Helper()
	output, diags := convertOneIn(t, sources, convert.Options{Target: target})
	expectNoDiags(t, diags)
	withOutput := map[string]string{}
	for rel, content := range sources {
		withOutput[rel] = content
	}
	withOutput["main.ts"] = output
	before := declIDsIn(t, sources)
	after := declIDsIn(t, withOutput)
	for name, beforeID := range before {
		afterID, ok := after[name]
		if !ok {
			t.Errorf("declaration %q disappeared after --to %s:\n%s", name, target, output)
			continue
		}
		if afterID != beforeID {
			t.Errorf("declaration %q changed id after --to %s: %s → %s\n%s", name, target, beforeID, afterID, output)
		}
	}
	if len(after) != len(before) {
		t.Errorf("declaration count changed after --to %s: %d → %d\n%s", target, len(before), len(after), output)
	}
	if !t.Failed() {
		beforeGraphs := declGraphsIn(t, sources)
		afterGraphs := declGraphsIn(t, withOutput)
		for name, beforeGraph := range beforeGraphs {
			afterGraph, ok := afterGraphs[name]
			if !ok {
				continue
			}
			if afterGraph != beforeGraph {
				t.Errorf("declaration %q lost reflection information after --to %s:\n--- before ---\n%s\n--- after ---\n%s\n--- output ---\n%s",
					name, target, beforeGraph, afterGraph, output)
			}
		}
	}
	return output
}

const atomTypeSource = "export type UserId = string;\n" +
	"type Count = number;\n" +
	"export type Flag = boolean;\n" +
	"type Name = 'ana';\n" +
	"type Answer = 42;\n" +
	"type Yes = true;\n" +
	"type Nope = null;\n" +
	"type Missing = undefined;\n" +
	"type Anything = unknown;\n" +
	"type Nothing = never;\n" +
	"type Big = bigint;\n" +
	"type BigLit = 123n;\n" +
	"type Sym = symbol;\n" +
	"type Loose = any;\n"

func TestChain_TypeToBuildersToType(t *testing.T) {
	// The full user-facing chain: type → builders → type, id-exact at every leg
	// (the fuzz lane widens this over the generated space).
	builderForm := convertAndCheckIDs(t, atomTypeSource, convert.TargetBuilders)
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"type BigLit = 123n;", "type Answer = 42;", "type Missing = undefined;", "export type UserId = string;"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("chain output missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_StructuralParamsAtTheirDefault(t *testing.T) {
	// `minItems: 0` / `minProperties: 0` say exactly what OMITTING the keyword
	// says, so the params must survive the round trip verbatim rather than
	// being read as absent.
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type ZeroMin = TF.FormattedArray<string[], {minItems: 0}>;\n" +
		"export type ZeroProps = TF.FormattedObject<Record<string, string>, {minProperties: 0}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"{minItems: 0}", "{minProperties: 0}"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_BoundedSetAndMap(t *testing.T) {
	// A Map and a Set both ride the formattedMap / formattedSet brands on the
	// whole COLLECTION bag: `TF.FormattedSet<Set<string>, {maxItems: 3;
	// uniqueItems: true}>` spells as `RT.set(TF.string(), {maxItems: 3,
	// uniqueItems: true})` on the builders road and comes back on the type road,
	// id-exact at every leg like FormattedArray. `contains` rides its child slot
	// both ways, and on a Map that child is the TUPLE its entry is.
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Tags = TF.FormattedSet<Set<string>, {maxItems: 3; uniqueItems: true}>;\n" +
		"export type Mixed = TF.FormattedSet<Set<unknown>, {contains: number; minContains: 2}>;\n" +
		"export type Lookup = TF.FormattedMap<Map<string, number>, {minItems: 1; maxItems: 2}>;\n" +
		"export type Pairs = TF.FormattedMap<Map<{id: number}, string>, {uniqueItems: true}>;\n" +
		"export type Roles = TF.FormattedMap<Map<string, number>, {contains: [unknown, 100]; maxContains: 1}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{
		"RT.set(TF.string(), {maxItems: 3, uniqueItems: true})",
		"RT.set(RT.unknown(), {contains: TF.number(), minContains: 2})",
		"RT.map(TF.string(), TF.number(), {maxItems: 2, minItems: 1})",
		"RT.map(RT.object({id: TF.number()}), TF.string(), {uniqueItems: true})",
		"RT.map(TF.string(), TF.number(), {contains: RT.tuple({required: [RT.unknown(), RT.literal(100)]}), maxContains: 1})",
	} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{
		"TF.FormattedSet<Set<string>, {maxItems: 3, uniqueItems: true}>",
		"TF.FormattedSet<Set<unknown>, {contains: number, minContains: 2}>",
		"TF.FormattedMap<Map<string, number>, {maxItems: 2, minItems: 1}>",
		"TF.FormattedMap<Map<{id: number}, string>, {uniqueItems: true}>",
		"TF.FormattedMap<Map<string, number>, {contains: [unknown, 100], maxContains: 1}>",
	} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_UniqueItemsFalseEscapesGenericSpelling(t *testing.T) {
	// `uniqueItems: false` is outside the public params bag (`uniqueItems?: true`), so `RT.array(…)` resolved another id.
	// The brand keeps the raw StructuralBrand spelling, like the `isRegex` escape (TestChain_RegexPresetEscapesGenericSpelling).
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type LooseTags = string[] & TF.StructuralBrand<'formattedArray', {uniqueItems: false}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<string[] & TF.StructuralBrand<'formattedArray', {uniqueItems: false}>>()") {
		t.Errorf("out-of-surface structural params should escape through the raw brand spelling:\n%s", builderForm)
	}
	if strings.Contains(builderForm, "RT.array") {
		t.Errorf("the generic bag must never carry a non-public param value:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "string[] & TF.StructuralBrand<'formattedArray', {uniqueItems: false}>") {
		t.Errorf("the type form must keep the raw brand spelling:\n%s", typeForm)
	}
}

func TestChain_RawStructuralBrandKeepsItsBrackets(t *testing.T) {
	source := "import type * as TF from '@mionjs/run-types/formats';\n" +
		"export type OnAFunction = (() => string) & TF.StructuralBrand<'formattedArray', {maxItems: 1}>;\n" +
		"export type OnAnItem = ([number, number] & TF.StructuralBrand<'formattedArray', {uniqueItems: false}>)[];\n" +
		// A brand another wrapper owns, or an empty one, has no public wrapper on that node.
		"export type OnAMap = Map<string, number> & TF.StructuralBrand<'formattedArray', {maxItems: 1}>;\n" +
		"export type OnASet = Set<string> & TF.StructuralBrand<'formattedMap', {maxItems: 1}>;\n" +
		"export type OnAnArray = string[] & TF.StructuralBrand<'formattedMap', {maxItems: 1}>;\n" +
		"export type OnAnObject = {a: string} & TF.StructuralBrand<'formattedArray', {maxItems: 1}>;\n" +
		"export type Empty = string[] & TF.StructuralBrand<'formattedArray', {}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{
		"(() => string) & TF.StructuralBrand<'formattedArray', {maxItems: 1}>",
		"([number, number] & TF.StructuralBrand<'formattedArray', {uniqueItems: false}>)[]",
		"Map<string, number> & TF.StructuralBrand<'formattedArray', {maxItems: 1}>",
		"Set<string> & TF.StructuralBrand<'formattedMap', {maxItems: 1}>",
		"string[] & TF.StructuralBrand<'formattedMap', {maxItems: 1}>",
		"{a: string} & TF.StructuralBrand<'formattedArray', {maxItems: 1}>",
		// No rule in it, so it is the plain list.
		"export type Empty = string[];",
	} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_BigintFormatParams(t *testing.T) {
	// The bigint family's bounds ARE bigints. Negative bounds included: the
	// sign is part of the digits.
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Small = TF.BigInt<{min: 0n, max: 255n}>;\n" +
		"export type Signed = TF.BigInt<{min: -9223372036854775808n, max: 9223372036854775807n}>;\n" +
		"export type Stepped = TF.BigInt<{multipleOf: 5n}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{
		"export type Small = TF.BigInt<{max: 255n, min: 0n}>;",
		"export type Signed = TF.BigInt<{max: 9223372036854775807n, min: -9223372036854775808n}>;",
		"export type Stepped = TF.BigInt<{multipleOf: 5n}>;",
	} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_GenericFormatFamilies(t *testing.T) {
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Short = TF.String<{minLength: 2; maxLength: 5}>;\n" +
		"type Port = TF.Number<{min: 1; max: 65535}>;\n" +
		"type Whole = TF.Number<{integer: true}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "TF.string({maxLength: 5, minLength: 2})") {
		t.Errorf("string format should print the value-first family builder:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Short = TF.String<{maxLength: 5, minLength: 2}>;") {
		t.Errorf("type target should print the brand alias:\n%s", typeForm)
	}
}

func TestChain_NamedFormatPresets(t *testing.T) {
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Contact = TF.Email;\n" +
		"type Uid = TF.UUIDv4;\n" +
		"type AnyUid = TF.UUID;\n" +
		"type Site = TF.StringUrl;\n" +
		"type Host = TF.Hostname;\n" +
		"type Day = TF.StringDate;\n" +
		"type When = TF.Date<{min: 'now'}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{"TF.uuidv4()", "TF.uuid()", "TF.date({min: 'now'})", "getRunType<TypeFormat<string, 'domain', {"} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	convertAndCheckIDs(t, builderForm, convert.TargetType)
}

func TestChain_UrlObject(t *testing.T) {
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Link = URL;\n" +
		"type Short = TF.Url<{maxLength: 200}>;\n" +
		"type Web = TF.UrlHttp;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{"TF.url()", "TF.url({maxLength: 200})"} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"export type Link = URL;", "TF.Url<{maxLength: 200}>"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_RegexPresetEscapesGenericSpelling(t *testing.T) {
	// The regex family's params carry the preset-internal `isRegex` engine
	// flag, which the PUBLIC string builder/alias reject (ExactParams) — the
	// generic `TF.string({isRegex: …})` spelling resolved a DIFFERENT brand
	// and moved the id (found by the FE roundtrip fuzz lane). Any generic
	// family carrying a key outside its public surface must ride the exact
	// TypeFormat constructor instead.
	source := "import * as TF from '@mionjs/run-types/formats';\n" +
		"export type Pattern = TF.RegexString;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<TypeFormat<string, 'stringFormat', {isRegex: true") {
		t.Errorf("preset-internal params should escape through the exact constructor:\n%s", builderForm)
	}
	if strings.Contains(builderForm, "TF.string({isRegex") {
		t.Errorf("the generic spelling must never carry a non-public param key:\n%s", builderForm)
	}
	convertAndCheckIDs(t, builderForm, convert.TargetType)
}

func TestChain_ArraysAndTuples(t *testing.T) {
	source := "export type Tags = string[];\n" +
		"type Grid = number[][];\n" +
		"type Pair = [string, number];\n" +
		"type WithOpt = [string, number?];\n" +
		"type WithRest = [boolean, ...string[]];\n" +
		"type Lits = ['a', 2, true][];\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{
		"RT.array(TF.string())",
		"RT.array(RT.array(TF.number()))",
		"RT.tuple({required: [TF.string(), TF.number()]})",
		"RT.tuple({required: [TF.string()], optional: [TF.number()]})",
		"RT.tuple({required: [RT.boolean()], rest: TF.string()})",
	} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"type Grid = number[][];", "type WithOpt = [string, number?];", "type WithRest = [boolean, ...string[]];"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

// A `never` rest is uninhabited, so it contributes no elements and TypeScript
// folds `[T, ...never[]]` into a shape that rebuilding the group spelling
// (`RT.tuple({required: […], rest: RT.never()})`) does not resolve back to — the
// id changed on the builders leg. Found by the convert fuzz soak (seed
// 32080010770, iteration 131, oracle C2). The type-argument escape is id-exact,
// same remedy as TestChain_UniqueItemsFalseEscapesGenericSpelling. Every OTHER
// rest element still prints the group form (TestChain_ArraysAndTuples pins
// `[boolean, ...string[]]`), so the escape is scoped to the never rest alone.
func TestChain_NeverRestTupleEscapesGroupSpelling(t *testing.T) {
	source := "export type NeverRest = [any, ...never[]];\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<[any, ...never[]]>()") {
		t.Errorf("a never-rest tuple must take the type-argument escape:\n%s", builderForm)
	}
	if strings.Contains(builderForm, "rest: RT.never()") {
		t.Errorf("the group spelling is not id-exact for a never rest:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "[any, ...never[]]") {
		t.Errorf("the type form must keep the written tuple:\n%s", typeForm)
	}
}

func TestChain_StructuralParams(t *testing.T) {
	source := "import * as RT from '@mionjs/run-types/builders';\n" +
		"import * as TF from '@mionjs/run-types/formats';\n" +
		"import {type InferType} from '@mionjs/run-types';\n" +
		"export const uniqRT = RT.array(TF.string(), {uniqueItems: true, maxItems: 4});\n" +
		"export type Uniq = InferType<typeof uniqRT>;\n" +
		"const cntRT = RT.array(TF.number(), {contains: TF.number({min: 5}), minContains: 2});\n" +
		"type Cnt = InferType<typeof cntRT>;\n" +
		"const keysRT = RT.record(TF.string(), {minProperties: 1, propertyNames: TF.string({maxLength: 3})});\n" +
		"type Keys = InferType<typeof keysRT>;\n" +
		"const patRT = RT.record(RT.unknown(), {patternProperties: {'^a': TF.number()}});\n" +
		"type Pat = InferType<typeof patRT>;\n"
	typeForm := convertAndCheckIDs(t, source, convert.TargetType)
	if !strings.Contains(typeForm, "TF.FormattedArray<TF.String<{}>[], {maxItems: 4, uniqueItems: true}>") &&
		!strings.Contains(typeForm, "TF.FormattedArray<string[], {maxItems: 4, uniqueItems: true}>") {
		t.Errorf("type form missing the FormattedArray spelling:\n%s", typeForm)
	}
}

func TestChain_Objects(t *testing.T) {
	// The conversion layer's own motivating example.
	source := "export type MyType = {\n" +
		"  id: number;\n" +
		"  name: string;\n" +
		"  tags: string[];\n" +
		"  active?: boolean;\n" +
		"};\n" +
		"type Nested = {meta: {'a b': string; flags: boolean[]}};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{
		"RT.object({id: TF.number(), name: TF.string(), tags: RT.array(TF.string()), active: RT.optional(RT.boolean())})",
		"RT.object({meta: RT.object({'a b': TF.string(), flags: RT.array(RT.boolean())})})",
	} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type MyType = {id: number; name: string; tags: string[]; active?: boolean};") {
		t.Errorf("type form missing the object shape:\n%s", typeForm)
	}
}

func TestChain_IndexShapesPrintRecord(t *testing.T) {
	// `record(key, value)` takes ANY key type, and several index signatures
	// sharing one value type ARE `Record<K1 | K2, V>` — so these print the
	// real builder rather than an escape.
	for _, testCase := range []struct{ source, builder string }{
		{"export type Numeric = {[key: number]: string};\n", "RT.record(TF.number(), TF.string())"},
		{"export type Both = {[k: string]: number; [n: number]: number};\n", "RT.record(RT.union([TF.number(), TF.string()]), TF.number())"},
		{"import type * as TF from '@mionjs/run-types/formats';\n" +
			"export type Short = Record<TF.String<{maxLength: 6}>, number>;\n", "RT.record(TF.string({maxLength: 6}), TF.number())"},
		{"import type * as TF from '@mionjs/run-types/formats';\n" +
			"export type ShortBeside = {id: number; [k: TF.String<{maxLength: 6}>]: number};\n", "RT.record(TF.string({maxLength: 6}), TF.number())"},
	} {
		builderForm := convertAndCheckIDs(t, testCase.source, convert.TargetBuilders)
		if !strings.Contains(builderForm, testCase.builder) {
			t.Errorf("expected %q for %q:\n%s", testCase.builder, testCase.source, builderForm)
		}
		convertAndCheckIDs(t, builderForm, convert.TargetType)
	}

	// Named members BESIDE an index print the INTERSECTION: `object(...)`
	// cannot carry an index and `record(...)` cannot carry named members, but
	// `Record<K, V> & {…}` is exactly what TypeScript resolves the mixed
	// literal to, so the id is identical. Optional, readonly and narrower
	// members all ride it, on every target.
	for _, testCase := range []struct{ source, wants string }{
		{source: "export type Mixed = {name: string; [key: string]: unknown};\n", wants: "RT.intersection(RT.record(RT.unknown()), RT.object({name: TF.string()}))"},
		{source: "export type Loose = {name?: string; [key: string]: unknown};\n", wants: "RT.optional(TF.string())"},
		{source: "export type Frozen = {readonly name: string; [key: string]: unknown};\n", wants: "RT.propMod({readonly: true}, TF.string())"},
		{source: "export type Typed = {id: 'a' | 'b'; [key: string]: string};\n", wants: "RT.intersection(RT.record(TF.string()), RT.object({id:"},
	} {
		builderForm := convertAndCheckIDs(t, testCase.source, convert.TargetBuilders)
		if !strings.Contains(builderForm, testCase.wants) {
			t.Errorf("expected %q for %q:\n%s", testCase.wants, testCase.source, builderForm)
		}
		convertAndCheckIDs(t, builderForm, convert.TargetType)
	}
}

// A brand on a record key is part of the id, so the builder form names the key. convertAndCheckIDs compares the ids.
func TestChain_KeepsTheBrandOfARecordKey(t *testing.T) {
	const code = "string & {readonly __brand: 'Code'}"
	for _, source := range []string{
		"Record<" + code + ", number>",
		"{[key: " + code + "]: number}",
		"{readonly [key: " + code + "]: number}",
		"{id: number; [key: " + code + "]: number}",
		"Record<Uppercase<string> & {readonly __brand: 'Code'}, number>",
		"Record<number & {readonly __brand: 'Age'}, number>",
		"Record<`id-${string}` & {readonly __brand: 'Order'}, number>",
	} {
		builderForm := convertAndCheckIDs(t, "export type Keyed = "+source+";\n", convert.TargetBuilders)
		if !strings.Contains(builderForm, "__brand") {
			t.Errorf("%s: the brand is gone:\n%s", source, builderForm)
		}
		if typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType); !strings.Contains(typeForm, "__brand") {
			t.Errorf("%s: the brand is gone:\n%s", source, typeForm)
		}
	}
}

func TestChain_UnknownAbsorbedUnion(t *testing.T) {
	// `string | unknown` IS `unknown` to the checker — the union collapses
	// BEFORE reflection, so there is only one type and one id. The generated
	// functions are unknown's, and the converter prints the collapsed spelling
	// from the first leg on; the discarded members can never resurface, and no
	// id can move because no second type ever existed.
	source := "export type Loose = string | unknown;\n" +
		"type Both = {a: number} | unknown;\n" +
		"type Gone = string | never;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "RT.unknown()") || strings.Contains(builderForm, "RT.union(") {
		t.Errorf("an unknown-absorbed union should print the collapsed spelling, not a union:\n%s", builderForm)
	}
	if !strings.Contains(builderForm, "TF.string()") {
		t.Errorf("never should vanish, leaving the plain member:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Loose = unknown;") {
		t.Errorf("the type target restores the collapsed union as plain unknown:\n%s", typeForm)
	}
}

func TestChain_Unions(t *testing.T) {
	source := "export type Status = 'draft' | 'live';\n" +
		"type MaybeName = string | null;\n" +
		"type Mixed = number | boolean[] | {kind: 'a'; size: number};\n" +
		"type OptionalIsh = string | undefined;\n" +
		"type Items = ('a' | 'b')[];\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{
		"RT.union([RT.literal('draft'), RT.literal('live')])",
		"RT.union([RT.literal(null), TF.string()])",
	} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"type Items = ('a' | 'b')[];", "export type Status = 'draft' | 'live';"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_Natives(t *testing.T) {
	source := "export type Stamp = Date;\n" +
		"type Lookup = Map<string, number[]>;\n" +
		"type Bag = Set<'a' | 'b'>;\n" +
		"type Later = Promise<{ok: boolean}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, expected := range []string{
		"TF.date()",
		"RT.map(TF.string(), RT.array(TF.number()))",
		"RT.set(RT.union([RT.literal('a'), RT.literal('b')]))",
		"RT.promise(RT.object({ok: RT.boolean()}))",
	} {
		if !strings.Contains(builderForm, expected) {
			t.Errorf("builder form missing %q:\n%s", expected, builderForm)
		}
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"export type Stamp = Date;", "type Lookup = Map<string, number[]>;", "type Bag = Set<'a' | 'b'>;", "type Later = Promise<{ok: boolean}>;"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestChain_Records(t *testing.T) {
	source := "export type Env = Record<string, string>;\n" +
		"type Counts = {[key: string]: number};\n" +
		"type Deep = Record<string, {ok: boolean} | null>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "RT.record(TF.string())") || !strings.Contains(builderForm, "RT.record(TF.number())") {
		t.Errorf("records should print RT.record:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	for _, expected := range []string{"export type Env = Record<string, string>;", "type Counts = Record<string, number>;"} {
		if !strings.Contains(typeForm, expected) {
			t.Errorf("type form missing %q:\n%s", expected, typeForm)
		}
	}
}

func TestReadonlyMember_FullChain(t *testing.T) {
	source := "type WithRO = {readonly id: string; count: number};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "RT.object({id: RT.propMod({readonly: true}, TF.string()), count: TF.number()})") {
		t.Errorf("readonly member should ride propMod:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "type WithRO = {readonly id: string; count: number};") {
		t.Errorf("readonly modifier must survive the full chain:\n%s", typeForm)
	}
}

// Readonly is in the id, so convertAndCheckIDs fails on any spelling that drops it.
func TestChain_ReadonlyCollections(t *testing.T) {
	for _, testCase := range []struct {
		source  string
		builder string
		typed   string
	}{
		{
			"export type Pair = readonly [number, Pair?];\n",
			"export type Pair = readonly [number, Pair?];\nexport const pairRT = getRunType<Pair>();",
			"export type Pair = readonly [number, Pair?];",
		},
		{
			"export type K4 = {a?: K4} | readonly [K4];\n",
			"export type K4 = readonly [K4] | {a?: K4};",
			"export type K4 = readonly [K4] | {a?: K4};",
		},
		{
			"export type Box = {readonly items: readonly [Box?]; name: string};\n",
			"RT.propMod({readonly: true}, RT.readonly(RT.tuple({optional: [RT.self()]})))",
			"readonly items: readonly [Box?]",
		},
		{
			"export type Tree = {kids: readonly Tree[]};\n",
			"RT.readonly(RT.array(RT.self()))",
			"kids: readonly Tree[]",
		},
		{
			"export type Labeled = readonly [x: number, y: string];\n",
			"getRunType<readonly [x: number, y: string]>()",
			"export type Labeled = readonly [x: number, y: string];",
		},
		{
			"export type Tagged = {tag: readonly [x: number, y?: Tagged]};\n",
			"export type Tagged = {tag: readonly [x: number, y?: Tagged]};\nexport const taggedRT = getRunType<Tagged>();",
			"tag: readonly [x: number, y?: Tagged]",
		},
		{
			"import * as TF from '@mionjs/run-types/formats';\nexport type RoFmt = TF.FormattedArray<readonly string[], {minItems: 1}>;\n",
			"getRunType<",
			"TF.FormattedArray<readonly string[], {minItems: 1}>",
		},
		{
			"import * as TF from '@mionjs/run-types/formats';\nexport type RoBag = TF.FormattedObject<{readonly [k: string]: number}, {minProperties: 1}>;\n",
			"getRunType<",
			"readonly [key: string]: number",
		},
		{
			"export type MixedIdx = {readonly [k: string]: number; [k: number]: number};\n",
			"getRunType<",
			"readonly [key: string]: number",
		},
		{
			"export type RoTup = readonly [string, number];\n",
			"RT.readonly(RT.tuple({required: [TF.string(), TF.number()]}))",
			"export type RoTup = readonly [string, number];",
		},
		{
			"export type RoArr = readonly string[];\n",
			"RT.readonly(RT.array(TF.string()))",
			"export type RoArr = readonly string[];",
		},
		{
			"export type RoArr2 = ReadonlyArray<number>;\n",
			"RT.readonly(RT.array(TF.number()))",
			"export type RoArr2 = readonly number[];",
		},
		{
			"export type Nested = (readonly string[])[];\n",
			"RT.array(RT.readonly(RT.array(TF.string())))",
			"export type Nested = (readonly string[])[];",
		},
		{
			"export type RoIdx = {readonly [k: string]: number};\n",
			"RT.readonly(RT.record(TF.number()))",
			"export type RoIdx = {readonly [key: string]: number};",
		},
		{
			"export type Mixed = {readonly [k: string]: number | string; a: string};\n",
			"RT.intersection(RT.readonly(RT.record(RT.union([TF.number(), TF.string()]))), RT.object({a: TF.string()}))",
			"readonly [key: string]: number | string",
		},
		{
			"export type RoMap = ReadonlyMap<string, readonly number[]>;\n",
			"getRunType<ReadonlyMap<string, readonly number[]>>()",
			"export type RoMap = ReadonlyMap<string, readonly number[]>;",
		},
		{
			"export type RoSets = {s: ReadonlySet<Date>; l: ReadonlySet<string>[]};\n",
			"getRunType<ReadonlySet<Date>>()",
			"s: ReadonlySet<Date>",
		},
		{
			"import * as TF from '@mionjs/run-types/formats';\nexport type RoFmtMap = TF.FormattedMap<ReadonlyMap<string, number>, {minItems: 1}>;\n",
			"getRunType<",
			"TF.FormattedMap<ReadonlyMap<string, number>, {minItems: 1}>",
		},
		{
			"export type RoTree = {kids: ReadonlyMap<string, RoTree>};\n",
			"getRunType<",
			"kids: ReadonlyMap<string, RoTree>",
		},
	} {
		builderForm := convertAndCheckIDs(t, testCase.source, convert.TargetBuilders)
		if !strings.Contains(builderForm, testCase.builder) {
			t.Errorf("builder form should contain %q:\n%s", testCase.builder, builderForm)
		}
		typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
		if !strings.Contains(typeForm, testCase.typed) {
			t.Errorf("type form should contain %q:\n%s", testCase.typed, typeForm)
		}
	}
}

func TestBuilders_ReadonlyMapEscapeAddsNoBuilderImports(t *testing.T) {
	builderForm := convertAndCheckIDs(t, "export type RoMap = ReadonlyMap<string, readonly number[]>;\n", convert.TargetBuilders)
	if strings.Contains(builderForm, "import * as") {
		t.Errorf("a read-only Map is written as a type, so no builder import is used:\n%s", builderForm)
	}
}

func TestChain_ReadonlyNotAliasedToMutableTwin(t *testing.T) {
	source := "export type K4 = {a?: K4} | readonly [K4];\nexport type K6 = {a?: K6} | [K6];\n" +
		"export type RoList = readonly string[];\nexport type List = string[];\n" +
		"export type RoMap = {readonly [k: string]: number};\nexport type Map2 = {[k: string]: number};\n" +
		"export type RoSet = ReadonlySet<string>;\nexport type Set2 = Set<string>;\n"
	ids := declIDs(t, source)
	for _, pair := range [][2]string{{"K4", "K6"}, {"RoList", "List"}, {"RoMap", "Map2"}, {"RoSet", "Set2"}} {
		if ids[pair[0]] == ids[pair[1]] {
			t.Errorf("%s and %s differ only in readonly but share id %s", pair[0], pair[1], ids[pair[0]])
		}
	}
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, alias := range []string{"k6RT = getRunType<K4>()", "listRT = getRunType<RoList>()", "map2RT = getRunType<RoMap>()", "set2RT = getRunType<RoSet>()"} {
		if strings.Contains(builderForm, alias) {
			t.Errorf("a mutable declaration was aliased to its readonly twin (%s):\n%s", alias, builderForm)
		}
	}
}

func TestChain_LabeledTuple(t *testing.T) {
	source := "type Point = [x: number, y: number];\n" +
		"export type Span = [start: number, len?: number, ...rest: string[]];\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "RT.tuple({required: [RT.slot('x', TF.number()), RT.slot('y', TF.number())]})") {
		t.Errorf("labeled tuples should print the slot form:\n%s", builderForm)
	}
	if !strings.Contains(builderForm, "RT.tuple({required: [RT.slot('start', TF.number())], optional: [RT.slot('len', TF.number())], rest: RT.slot('rest', TF.string())})") {
		t.Errorf("optional and rest slots should carry their labels:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "type Point = [x: number, y: number];") ||
		!strings.Contains(typeForm, "export type Span = [start: number, len?: number, ...rest: string[]];") {
		t.Errorf("type target should restore the labeled spellings:\n%s", typeForm)
	}
}

func TestChain_NamedFunctionParams(t *testing.T) {
	// All-required named params ride the slot form; optional/rest params keep
	// the getRunType escape (their value-first spellings have no id-exact
	// twin) — TestChain_Functions pins that side.
	source := "export type Send = (event: string, retries: number) => boolean;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "RT.func({params: [RT.slot('event', TF.string()), RT.slot('retries', TF.number())], ret: RT.boolean()})") {
		t.Errorf("named function params should print the slot form:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Send = (event: string, retries: number) => boolean;") {
		t.Errorf("type target should restore the named signature:\n%s", typeForm)
	}
}

func TestChain_ImportLayoutPathIndependent(t *testing.T) {
	// The FE roundtrip fuzz lane's find (seed 0x5150): a kept user binding on
	// a managed module rides its own statement once the builders form renders
	// namespace + named as two statements — the NEXT leg's scan must fold that
	// extra statement back into the canonical block, or its position depends
	// on which legs the file has been through.
	source := "import type * as TF from '@mionjs/run-types/formats';\n" +
		"import type {AnyOf as TFAnyOf} from '@mionjs/run-types/builders';\n" +
		"export type Boxed = TF.FormattedObject<Record<string, string>, {minProperties: 2}>;\n"
	buildersForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	passA := convertAndCheckIDs(t, buildersForm, convert.TargetType)
	wantBlock := "import {type AnyOf as TFAnyOf} from '@mionjs/run-types/builders';\n" +
		"import * as TF from '@mionjs/run-types/formats';\n"
	if !strings.Contains(passA, wantBlock) {
		t.Errorf("managed imports must land as one canonical block (kept user binding folded):\n%s", passA)
	}
}

func TestAnonymousCycle_Refused(t *testing.T) {
	// A cycle that never passes through a NAMED declaration root has no
	// spelling (`self()` / `$ref: '#'` bind the root only): the indexed
	// access below makes the INNER object cycle on itself while only the
	// outer object is named. The declaration errors and stays untouched.
	source := "type Outer = {inner: {back?: Outer['inner']}};\ntype Plain = string;\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	foundCycleDiag := false
	for _, diagnostic := range diags {
		if diagnostic.Code == convert.CodeUnsupportedKind && strings.Contains(diagnostic.Message, "cycle") {
			foundCycleDiag = true
		}
	}
	if !foundCycleDiag {
		t.Fatalf("expected a convert-unsupported-kind unnamed-cycle diagnostic, got %+v", diags)
	}
	if !strings.Contains(output, "const plainRT = TF.string();") {
		t.Errorf("the rest of the file still converts:\n%s", output)
	}
}

func TestAnonymousCycle_RescuedByNamingIt(t *testing.T) {
	// Naming the cycling inner type turns the unnamed cycle into an ordinary
	// declaration reference, so the same shape converts.
	source := "type Outer = {inner: {back?: Outer['inner']}};\ntype Cut = Outer['inner'];\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	expectNoDiags(t, diags)
	if !strings.Contains(output, "getRunType<Cut>()") || !strings.Contains(output, "RT.circular(") {
		t.Errorf("naming the inner cycle should convert via a reference + its own circular:\n%s", output)
	}
}

func TestGenericDecl_Refused(t *testing.T) {
	source := "type Box<T> = T;\ntype Plain = string;\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	if len(diags) != 1 || diags[0].Code != convert.CodeGenericDecl {
		t.Fatalf("expected one convert-generic-declaration, got %+v", diags)
	}
	if !strings.Contains(output, "type Box<T> = T;") || !strings.Contains(output, "const plainRT = TF.string();") {
		t.Errorf("generic declarations stay untouched while the rest converts:\n%s", output)
	}
}

func TestChain_SymbolIndexKeysEscape(t *testing.T) {
	// `record` keys are string | number, so a symbol key has no builder; the graph check catches a dropped one.
	for _, body := range []string{
		"{[k: symbol]: Date}",
		"{a: string; [k: symbol]: Date}",
		"{readonly [k: symbol]: Date; a: string}",
		"{[k: symbol]: string; [k: string]: string}",
		"{a: string; [k: symbol]: string; [k: number]: string}",
		"{[k: `a-${string}`]: string; [k: symbol]: string}",
	} {
		builderForm := convertAndCheckIDs(t, "export type Keyed = "+body+";\n", convert.TargetBuilders)
		if !strings.Contains(builderForm, "getRunType<") || strings.Contains(builderForm, "RT.record(") {
			t.Errorf("%s should print the type-argument escape:\n%s", body, builderForm)
		}
		typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
		if !strings.Contains(typeForm, "[key: symbol]") {
			t.Errorf("%s lost its symbol key:\n%s", body, typeForm)
		}
	}
}

func TestChain_StructuralParamsWithoutABuilderEscape(t *testing.T) {
	head := "import type * as TF from '@mionjs/run-types/formats';\n" +
		"export class Box { width: number = 1; }\nexport class Crate<T> { load!: T; }\n"
	for _, body := range []string{
		"TF.FormattedObject<object, {propertyNames: TF.String<{maxLength: 1}>}>",
		"TF.FormattedObject<object, {patternProperties: {'^a': number}}>",
		"TF.FormattedArray<[number, number], {uniqueItems: true}>",
		"TF.FormattedArray<[number, string], {contains: string}>",
		"TF.FormattedArray<readonly [number, number], {uniqueItems: true}>",
		"TF.FormattedArray<[number, ...number[]], {maxItems: 3}>",
		"TF.FormattedObject<Box, {minProperties: 1}>",
		"TF.FormattedObject<Crate<string>, {minProperties: 1}>",
		"TF.FormattedObject<{[k: symbol]: Date, a: string}, {minProperties: 1}>",
		"TF.FormattedObject<() => string, {minProperties: 1}>",
		"TF.FormattedObject<Promise<string>, {minProperties: 1}>",
		"TF.FormattedObject<RegExp, {minProperties: 1}>",
		"TF.FormattedObject<Date, {minProperties: 1}>",
		"TF.FormattedObject<URL, {minProperties: 1}>",
		// The wrapper follows the params, not the kind they sit on.
		"TF.FormattedObject<[number, string], {minProperties: 1}>",
		"TF.FormattedObject<string[], {maxProperties: 3}>",
		"TF.FormattedObject<Map<string, number>, {propertyNames: TF.String<{maxLength: 1}>}>",
		"TF.FormattedArray<TF.FormattedObject<string[], {propertyNames: TF.String<{maxLength: 1}>}>, {maxItems: 3}>",
		"TF.FormattedArray<{a: string}, {contains: string}>",
	} {
		t.Run(body, func(t *testing.T) {
			builderForm := convertAndCheckIDs(t, head+"export type Bagged = "+body+";\n", convert.TargetBuilders)
			if !strings.Contains(builderForm, "getRunType<") {
				t.Errorf("should print the type-argument escape:\n%s", builderForm)
			}
			typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
			if !strings.Contains(typeForm, "TF.Formatted") {
				t.Errorf("the type form lost its params:\n%s", typeForm)
			}
		})
	}
	// Params one level down, inside a builder that has a bag.
	nested := convertAndCheckIDs(t, head+"export type Nested = TF.FormattedArray<unknown[], {contains: TF.FormattedObject<object, {minProperties: 2}>}>;\n", convert.TargetBuilders)
	if !strings.Contains(nested, "contains: getRunType<TF.FormattedObject<object, {minProperties: 2}>>()") {
		t.Errorf("a nested `object` lost its params:\n%s", nested)
	}
	convertAndCheckIDs(t, nested, convert.TargetType)
}

// An interface that extends a built-in converts as what it is read as.
func TestChain_ExtendedBuiltin(t *testing.T) {
	builders := convertAndCheckIDs(t, `import type * as TF from '@mionjs/run-types/formats';
export interface List extends Array<number> {}
export interface Day extends Date {readonly __brand: 'Day'}
export type Held = {list: TF.FormattedArray<List, {maxItems: 3}>; day: Day};
`, convert.TargetBuilders)
	for _, want := range []string{"RT.array(TF.number(), {maxItems: 3})", "getRunType<Date & {readonly __brand: 'Day'}>()"} {
		if !strings.Contains(builders, want) {
			t.Errorf("want %s in:\n%s", want, builders)
		}
	}
	convertAndCheckIDs(t, builders, convert.TargetType)
}

func TestChain_RulesOfAMappedOrEmptyObject(t *testing.T) {
	for body, want := range map[string]string{
		"TF.FormattedObject<{}, {minProperties: 1}>":                                             "RT.object({}, {minProperties: 1})",
		"TF.FormattedObject<{}, {minProperties: 1; propertyNames: TF.String<{maxLength: 3}>}>":   "RT.object({}, {minProperties: 1, propertyNames: TF.string({maxLength: 3})})",
		"TF.FormattedObject<{}, {patternProperties: {'^a': number}}>":                            "RT.object({}, {patternProperties: {'^a': TF.number()}})",
		"TF.FormattedObject<new () => string, {minProperties: 1}>":                               "RT.object({}, {minProperties: 1})",
		"Partial<TF.FormattedObject<{a: string}, {minProperties: 1}>>":                           "RT.object({a: RT.optional(TF.string())}, {minProperties: 1})",
		"Partial<TF.FormattedObject<{a: string; next?: Ruled}, {minProperties: 1}>>":             "RT.object({a: RT.optional(TF.string()), next: RT.optional(RT.self())}, {minProperties: 1})",
		"TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': Ruled}}>":           "RT.object({}, {minProperties: 1, patternProperties: {'^a': RT.self()}})",
		"{deep: TF.FormattedObject<{}, {maxProperties: 2; patternProperties: {'^a': number}}>}":  "{deep: RT.object({}, {maxProperties: 2, patternProperties: {'^a': TF.number()}})}",
		"Readonly<TF.FormattedObject<Record<string, number>, {minProperties: 1}>> & {a: number}": "{minProperties: 1}",
	} {
		t.Run(body, func(t *testing.T) {
			builderForm := convertAndCheckIDs(t, "import type * as TF from '@mionjs/run-types/formats';\nexport type Ruled = "+body+";\n", convert.TargetBuilders)
			if !strings.Contains(builderForm, want) {
				t.Errorf("want %s in:\n%s", want, builderForm)
			}
			typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
			if !strings.Contains(typeForm, "TF.FormattedObject<") {
				t.Errorf("the type form lost its rules:\n%s", typeForm)
			}
		})
	}
}

func TestChain_RecursionThroughATupleWithARest(t *testing.T) {
	for _, slots := range []string{
		"k1?: N0, ...k2: string[]",
		"N0?, ...string[]",
		"a: string, ...b: N0[]",
		"string, ...(N0 | null)[]",
		"a: N0, b?: N0 | null",
	} {
		t.Run(slots, func(t *testing.T) {
			for _, readonly := range []string{"", "readonly "} {
				source := "export interface N0 {p: " + readonly + "[" + slots + "]}\n"
				convertAndCheckIDs(t, convertAndCheckIDs(t, source, convert.TargetBuilders), convert.TargetType)
			}
		})
	}
}
