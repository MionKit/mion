package typeid_test

import (
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const runtypesDTS = `declare module '@mionjs/run-types' {
  export type InjectRunTypeId<T> = string & {readonly __rtInjectRunTypeIdBrand?: T};
  export function getRunTypeId<T>(value?: T, id?: InjectRunTypeId<T>): InjectRunTypeId<T>;
}
`

// inlineResolver builds an in-memory program around the supplied snippet
// and returns a resolver ready for OpScanFiles / OpDump.
func inlineResolver(t *testing.T, code string) *resolver.Session {
	t.Helper()
	cwd := tspath.NormalizePath(t.TempDir())
	dtsPath := tspath.ResolvePath(cwd, "runtypes.d.ts")
	testPath := tspath.ResolvePath(cwd, "test.ts")
	overlay := map[string]string{
		dtsPath:  runtypesDTS,
		testPath: code,
	}
	prog, err := program.NewInferred(program.Options{
		Cwd:            cwd,
		SingleThreaded: true,
		Overlay:        overlay,
	}, []string{dtsPath, testPath})
	if err != nil {
		t.Fatalf("program.NewInferred: %v", err)
	}
	res, err := resolver.New(prog, resolver.Options{Cwd: cwd, SingleThreaded: true})
	if err != nil {
		t.Fatalf("resolver.New: %v", err)
	}
	t.Cleanup(res.Close)
	return res
}

// rootFor scans test.ts and returns the RunType node for the first
// (and only) call site.
func rootFor(t *testing.T, code string) (*resolver.Session, *reflection.RunType) {
	t.Helper()
	res := inlineResolver(t, code)
	scanResp := res.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"test.ts"}})
	if scanResp.Error != "" {
		t.Fatalf("scanFiles: %s", scanResp.Error)
	}
	if len(scanResp.Sites) == 0 {
		t.Fatalf("scanFiles returned no sites")
	}
	dump := res.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes
	for _, node := range dump {
		if node.ID == scanResp.Sites[0].ID {
			return res, node
		}
	}
	t.Fatalf("root id %q not in dump", scanResp.Sites[0].ID)
	return nil, nil
}

// TestStructural_DateAndMapShareNothing — Date and Map<string, number>
// must produce different cache entries (different SubKind, different
// structural id, different hash).
func TestStructural_DateAndMapShareNothing(t *testing.T) {
	_, dateNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Date>();
`)
	_, mapNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Map<string, number>>();
`)
	if dateNode.ID == mapNode.ID {
		t.Fatalf("expected Date and Map to have distinct ids, both got %q", dateNode.ID)
	}
	if dateNode.SubKind != reflection.SubKindDate {
		t.Fatalf("Date: expected SubKindDate, got %d", dateNode.SubKind)
	}
	if mapNode.SubKind != reflection.SubKindMap {
		t.Fatalf("Map: expected SubKindMap, got %d", mapNode.SubKind)
	}
}

// TestStructural_NonSerializableNotDeduplicatedWithObjectLiteral —
// `Error` (now a non-serialisable class) and a hand-rolled `{message:
// string; name: string}` object literal carry different shapes and
// MUST NOT collapse to the same cache id. Regression test for the
// `subKind || kind` prefix rule.
func TestStructural_NonSerializableNotDeduplicatedWithObjectLiteral(t *testing.T) {
	_, errorNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Error>();
`)
	_, plainNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
type ErrorShape = {message: string; name: string};
getRunTypeId<ErrorShape>();
`)
	if errorNode.ID == plainNode.ID {
		t.Fatalf("non-serializable Error must not share id with a plain object literal of same shape")
	}
	if errorNode.SubKind != reflection.SubKindNonSerializable {
		t.Fatalf("Error: expected SubKindNonSerializable, got %d", errorNode.SubKind)
	}
}

// TestStructural_MapDistinctElementTypes — two Map instantiations with
// different value types must NOT collapse, because the SubKindMapValue
// child's structural id differs.
func TestStructural_MapDistinctElementTypes(t *testing.T) {
	_, mapStringNumber := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Map<string, number>>();
`)
	_, mapStringString := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Map<string, string>>();
`)
	if mapStringNumber.ID == mapStringString.ID {
		t.Fatalf("Map<string,number> must not share id with Map<string,string>")
	}
}

// TestStructural_TupleRestNotDeduplicatedWithFixed — a rest tuple
// `[number, ...string[]]` and a fixed tuple `[number, string]` reduce to the
// same element TYPE list, but the rest flag makes them different shapes (the
// tail absorbs zero-or-more trailing strings, so `[3]` is valid for the rest
// tuple but not the fixed one). The reference RT-compiles per call so the two never
// share a runtime Type; our AOT cache is project-global, so without folding
// the element flags into the id they collapse to one entry and the
// nondeterministically-chosen winner gives one of them the wrong validator.
func TestStructural_TupleRestNotDeduplicatedWithFixed(t *testing.T) {
	_, restNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<[number, ...string[]]>();
`)
	_, fixedNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<[number, string]>();
`)
	if restNode.ID == fixedNode.ID {
		t.Fatalf("rest tuple [number, ...string[]] must not share id with fixed [number, string], both got %q", restNode.ID)
	}
}

var sameTextLiterals = []struct{ str, other string }{
	{`'0'`, `0`},
	{`'1.5'`, `1.5`},
	{`'true'`, `true`},
	{`'1n'`, `1n`},
}

// TestStructural_StringLiteralNotDeduplicatedWithSameText — a shared id gave both the validator compiled first.
func TestStructural_StringLiteralNotDeduplicatedWithSameText(t *testing.T) {
	for _, pair := range sameTextLiterals {
		_, strNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<`+pair.str+`>();
`)
		_, otherNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<`+pair.other+`>();
`)
		if strNode.ID == otherNode.ID {
			t.Errorf("%s and %s must not share an id, both got %q", pair.str, pair.other, strNode.ID)
		}
	}
}

// TestStructural_StringLiteralNotDeduplicatedWithSameText_ValueFirst — same pairs, T inferred from a const.
func TestStructural_StringLiteralNotDeduplicatedWithSameText_ValueFirst(t *testing.T) {
	for _, pair := range sameTextLiterals {
		_, strNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
const value = `+pair.str+` as const;
getRunTypeId(value);
`)
		_, otherNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
const value = `+pair.other+` as const;
getRunTypeId(value);
`)
		if strNode.ID == otherNode.ID {
			t.Errorf("%s and %s must not share an id, both got %q", pair.str, pair.other, strNode.ID)
		}
		_, staticNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<`+pair.str+`>();
`)
		if strNode.ID != staticNode.ID {
			t.Errorf("%s: value-first id %q must equal static id %q", pair.str, strNode.ID, staticNode.ID)
		}
	}
}

// delimiterTextPairs: each pair's user text once spelled the other's id delimiters, so both built one id.
var delimiterTextPairs = []struct{ name, decls, first, second string }{
	{"union member text", ``, `'a,13:b' | 'c'`, `'a' | 'b' | 'c'`},
	{"unique symbol name", `declare const K: unique symbol;`, `typeof K`, `'sym:K'`},
	{"template piece", ``, "`a${number}b|`", "`a|b${number}`"},
	{"property name", ``, `{a: string; b: string}`, `{'a:5,32:b': string}`},
	{"enum member name", `enum E {a = 1, b = 2, c = 3}
namespace N { export enum E {'a=1,b' = 2, c = 3} }`, `E`, `N.E`},
}

// TestStructural_DelimiterTextNotDeduplicated — static shape: each pair keeps two ids.
func TestStructural_DelimiterTextNotDeduplicated(t *testing.T) {
	for _, pair := range delimiterTextPairs {
		_, firstNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
`+pair.decls+`
getRunTypeId<`+pair.first+`>();
`)
		_, secondNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
`+pair.decls+`
getRunTypeId<`+pair.second+`>();
`)
		if firstNode.ID == secondNode.ID {
			t.Errorf("%s: %s and %s must not share an id, both got %q", pair.name, pair.first, pair.second, firstNode.ID)
		}
	}
}

// TestStructural_DelimiterTextNotDeduplicated_ValueFirst — T inferred from a declared value of each type.
func TestStructural_DelimiterTextNotDeduplicated_ValueFirst(t *testing.T) {
	for _, pair := range delimiterTextPairs {
		_, firstNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
`+pair.decls+`
declare const value: `+pair.first+`;
getRunTypeId(value);
`)
		_, secondNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
`+pair.decls+`
declare const value: `+pair.second+`;
getRunTypeId(value);
`)
		if firstNode.ID == secondNode.ID {
			t.Errorf("%s: %s and %s must not share an id, both got %q", pair.name, pair.first, pair.second, firstNode.ID)
		}
		_, staticNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
`+pair.decls+`
getRunTypeId<`+pair.first+`>();
`)
		if firstNode.ID != staticNode.ID {
			t.Errorf("%s: value-first id %q must equal static id %q", pair.name, firstNode.ID, staticNode.ID)
		}
	}
}

// TestStructural_ObjectPropertyOrderIndependent — two object types with the SAME
// properties declared in a DIFFERENT order must produce the SAME structural id.
// Object members are sorted by name before hashing (memberIDs → sort.Strings in
// typeid.go), so declaration order is irrelevant: `{a; b; c}` ≡ `{c; a; b}`, at
// the top level and at every nesting level. The negative control confirms the
// equality is not vacuous — a different property SET must still produce a
// different id.
func TestStructural_ObjectPropertyOrderIndependent(t *testing.T) {
	_, ordered := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
type T = {alpha: string; beta: number; nested: {x: string; y: number}};
getRunTypeId<T>();
`)
	_, reordered := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
type T = {nested: {y: number; x: string}; beta: number; alpha: string};
getRunTypeId<T>();
`)
	if ordered.ID != reordered.ID {
		t.Fatalf("object property order must not affect the structural id: {alpha,beta,nested}=%q vs reordered=%q", ordered.ID, reordered.ID)
	}

	// Negative control: a genuinely different property set (nested `z` instead of
	// `y`) must NOT share the id — proves the equality above isn't vacuous.
	_, different := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
type T = {alpha: string; beta: number; nested: {x: string; z: number}};
getRunTypeId<T>();
`)
	if ordered.ID == different.ID {
		t.Fatalf("object id must depend on the property SET — nested {x,y} vs {x,z} should differ, both got %q", ordered.ID)
	}
}

// TestStructural_HashIdLooksLikeIdentifier sanity-checks that the
// subKind-tagged nodes still get short, identifier-safe hash ids the
// emitter can use verbatim as JS const names.
func TestStructural_HashIdLooksLikeIdentifier(t *testing.T) {
	_, mapNode := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Map<string, number>>();
`)
	if mapNode.ID == "" || strings.ContainsAny(mapNode.ID, "{}[]:") {
		t.Fatalf("hash id %q is not identifier-safe", mapNode.ID)
	}
}

// TestStructural_NonSerializableStableAcrossSpellings — a non-serialisable
// global's id is its CONSTRUCTOR, so every spelling of the same type shares
// one cache entry. The id used to be built from the lib member surface
// instead, and a typed array's `subarray()` returns its own type: whether the
// checker handed the walk the SAME type pointer (a cycle token) or a fresh
// instantiation (one more unrolled level) depended on how the type was
// reached, so these four spellings produced two different ids.
func TestStructural_NonSerializableStableAcrossSpellings(t *testing.T) {
	_, bare := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Uint8Array>();
`)
	_, viaTypeof := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
declare const bytes: Uint8Array;
getRunTypeId<typeof bytes>();
`)
	_, explicitArgs := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Uint8Array<ArrayBuffer | SharedArrayBuffer>>();
`)
	_, inAnAlias := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
type Bytes = Uint8Array;
getRunTypeId<Bytes>();
`)
	for _, spelled := range []struct {
		label string
		node  *reflection.RunType
	}{{"typeof a variable", viaTypeof}, {"explicit default arguments", explicitArgs}, {"through an alias", inAnAlias}} {
		if spelled.node.ID != bare.ID {
			t.Errorf("Uint8Array spelled %s must share the bare id: %q vs %q", spelled.label, spelled.node.ID, bare.ID)
		}
	}
	if bare.SubKind != reflection.SubKindNonSerializable {
		t.Fatalf("Uint8Array: expected SubKindNonSerializable, got %d", bare.SubKind)
	}
}

// TestStructural_NonSerializableFormEquivalence — the reflection call shape
// reaches the type through the VALUE, the one spelling most likely to hand
// the walk a differently-interned checker type. It must land on the same
// entry as the static form (marker coverage rule: paired call shapes, and
// this is the suite's hash-equivalence pin for the non-serialisable set).
func TestStructural_NonSerializableFormEquivalence(t *testing.T) {
	_, static := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<Uint8Array>();
`)
	_, reflected := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
const bytes: Uint8Array = new Uint8Array(4);
getRunTypeId(bytes);
`)
	if static.ID != reflected.ID {
		t.Fatalf("getRunTypeId<Uint8Array>() and getRunTypeId(value) must share an id: %q vs %q", static.ID, reflected.ID)
	}
}

// TestStructural_NonSerializableDistinctByName — dropping the member walk
// must not blur the set together. `Error` and `EvalError` are structurally
// identical interfaces, so the member walk actually gave them ONE shared id;
// keying on the constructor name is what tells them apart.
func TestStructural_NonSerializableDistinctByName(t *testing.T) {
	ids := map[string]string{}
	for _, typeName := range []string{"Error", "EvalError", "TypeError", "Uint8Array", "Int8Array", "DataView", "ArrayBuffer"} {
		_, node := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<`+typeName+`>();
`)
		for otherName, otherID := range ids {
			if otherID == node.ID {
				t.Errorf("%s and %s must not share a cache entry, both got %q", typeName, otherName, node.ID)
			}
		}
		ids[typeName] = node.ID
	}
}

// TestStructural_NonSerializableDistinctByArguments — type arguments stay in
// the id, in lockstep with projectClass (which keeps them in Arguments). The
// converter reads those arguments back out of the cached node to print the
// escape, so two instantiations sharing an entry would print one's arguments
// for the other. Joined POSITIONALLY, not sorted, so swapping two arguments
// changes the id.
func TestStructural_NonSerializableDistinctByArguments(t *testing.T) {
	idFor := func(typeText string) string {
		_, node := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<`+typeText+`>();
`)
		return node.ID
	}
	if idFor("Uint8Array<ArrayBuffer>") == idFor("Uint8Array<SharedArrayBuffer>") {
		t.Errorf("a typed array's buffer argument must reach the id")
	}
	if idFor("Generator<string, number>") == idFor("Generator<number, string>") {
		t.Errorf("type arguments are positional — swapping them must change the id")
	}
}

// A shared id would hand the mutable twin the readonly node and its flag.
func TestStructural_ReadonlySplitsFromMutableTwin(t *testing.T) {
	for _, testCase := range []struct{ readonlyType, mutableType string }{
		{"readonly [number, string]", "[number, string]"},
		{"readonly string[]", "string[]"},
		{"ReadonlyArray<string>", "string[]"},
		{"{readonly [k: string]: number}", "{[k: string]: number}"},
		{"ReadonlyMap<string, number>", "Map<string, number>"},
		{"ReadonlySet<string>", "Set<string>"},
		{"readonly [x: number, y?: string]", "[x: number, y?: string]"},
	} {
		_, readonlyNode := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<"+testCase.readonlyType+">();\n")
		_, mutableNode := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<"+testCase.mutableType+">();\n")
		if readonlyNode.ID == mutableNode.ID || mutableNode.Readonly {
			t.Errorf("%s must not share an id or a readonly flag with %s: %q vs %q", testCase.readonlyType, testCase.mutableType, readonlyNode.ID, mutableNode.ID)
		}
	}
}

func TestStructural_ReadonlySplitsFromMutableTwinReflect(t *testing.T) {
	for _, testCase := range []struct{ readonlyType, mutableType string }{
		{"readonly [number, string]", "[number, string]"},
		{"readonly string[]", "string[]"},
		{"{readonly [k: string]: number}", "{[k: string]: number}"},
		{"ReadonlyMap<string, number>", "Map<string, number>"},
		{"ReadonlySet<string>", "Set<string>"},
		{"readonly [x: number, y?: string]", "[x: number, y?: string]"},
	} {
		_, readonlyNode := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ndeclare const value: "+testCase.readonlyType+";\ngetRunTypeId(value);\n")
		_, mutableNode := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ndeclare const value: "+testCase.mutableType+";\ngetRunTypeId(value);\n")
		if readonlyNode.ID == mutableNode.ID || mutableNode.Readonly {
			t.Errorf("%s must not share an id or a readonly flag with %s: %q vs %q", testCase.readonlyType, testCase.mutableType, readonlyNode.ID, mutableNode.ID)
		}
	}
}

func TestStructural_ReadonlyFormEquivalence(t *testing.T) {
	for _, typeText := range []string{"readonly [number, string]", "readonly string[]", "ReadonlyArray<string>", "ReadonlyMap<string, Date>", "ReadonlySet<Date>"} {
		_, static := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<"+typeText+">();\n")
		_, reflected := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ndeclare const value: "+typeText+";\ngetRunTypeId(value);\n")
		if static.ID != reflected.ID || !static.Readonly || !reflected.Readonly {
			t.Errorf("%s: getRunTypeId<T>() and getRunTypeId(value) must share one readonly entry: %q vs %q", typeText, static.ID, reflected.ID)
		}
	}
}

// IsArrayType holds only for the global Array / ReadonlyArray, so a local interface named ReadonlyArray is mutable.
func TestStructural_LocalReadonlyArrayIsNotReadonly(t *testing.T) {
	_, local := rootFor(t, `import {getRunTypeId} from '@mionjs/run-types';
interface ReadonlyArray<T> extends Array<T> {}
getRunTypeId<ReadonlyArray<string>>();
`)
	_, global := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<readonly string[]>();\n")
	if local.Readonly || local.ID == global.ID {
		t.Errorf("a local ReadonlyArray interface must not read as the global readonly array: %q vs %q", local.ID, global.ID)
	}
}

var readonlyCollectionKinds = []struct {
	readonlyType, class string
	subKind             reflection.ReflectionSubKind
	arguments           int
}{
	{"ReadonlyMap<string, Date>", "Map", reflection.SubKindMap, 2},
	{"ReadonlySet<Date>", "Set", reflection.SubKindSet, 1},
}

func TestStructural_ReadonlyMapAndSetAreTheMapAndSetKinds(t *testing.T) {
	for _, testCase := range readonlyCollectionKinds {
		_, node := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<"+testCase.readonlyType+">();\n")
		assertReadonlyCollection(t, testCase.readonlyType, node, testCase.class, testCase.subKind, testCase.arguments)
	}
}

func TestStructural_ReadonlyMapAndSetAreTheMapAndSetKindsReflect(t *testing.T) {
	for _, testCase := range readonlyCollectionKinds {
		_, node := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ndeclare const value: "+testCase.readonlyType+";\ngetRunTypeId(value);\n")
		assertReadonlyCollection(t, testCase.readonlyType, node, testCase.class, testCase.subKind, testCase.arguments)
	}
}

func assertReadonlyCollection(t *testing.T, label string, node *reflection.RunType, class string, subKind reflection.ReflectionSubKind, arguments int) {
	t.Helper()
	if node.Kind != reflection.KindClass || node.SubKind != subKind || !node.Readonly || node.TypeName != class ||
		node.ClassRef == nil || node.ClassRef.Builtin != class || len(node.Arguments) != arguments {
		t.Errorf("%s must be a readonly %s node, got %+v", label, class, node)
	}
}

func TestStructural_NativeClassesCountOnlyAsTheGlobalOnes(t *testing.T) {
	assertWhoseNativeClass(t, func(typeText string) string { return "getRunTypeId<" + typeText + ">();\n" })
}

func TestStructural_NativeClassesCountOnlyAsTheGlobalOnesReflect(t *testing.T) {
	assertWhoseNativeClass(t, func(typeText string) string {
		return "declare const value: " + typeText + ";\ngetRunTypeId(value);\n"
	})
}

// A merge into the global one keeps the built-in, wherever it is written; a declaration of a module is the author's.
func assertWhoseNativeClass(t *testing.T, ask func(typeText string) string) {
	t.Helper()
	const imports = "import {getRunTypeId} from '@mionjs/run-types';\n"
	for name, generics := range map[string]struct{ parameters, arguments string }{
		"Map":         {"<K, V>", "<string, number>"},
		"ReadonlyMap": {"<K, V>", "<string, number>"},
		"Set":         {"<T>", "<string>"},
		"ReadonlySet": {"<T>", "<string>"},
		"Date":        {},
		"RegExp":      {},
	} {
		parameters := generics.parameters
		call := ask(name + generics.arguments)
		_, lib := rootFor(t, imports+call)
		merge := "declare global { interface " + name + parameters + " {label: string} }\n"
		if _, merged := rootFor(t, imports+merge+call); merged.ID != lib.ID || merged.Readonly != lib.Readonly {
			t.Errorf("%s: a global merge must keep the built-in: %q vs %q", name, merged.ID, lib.ID)
		}
		for label, declared := range map[string]string{
			"`.d.ts` script merge": "interface " + name + parameters + " {label: string}\n",
			"`.d.ts` module merge": "export {};\ndeclare global { interface " + name + parameters + " {label: string} }\n",
		} {
			res, response := scanUnderLibWith(t, "esnext", imports+call, map[string]string{"more.d.ts": declared})
			if merged := rootOf(t, res, response); merged.ID != lib.ID {
				t.Errorf("%s (%s): must keep the built-in: %q vs %q", name, label, merged.ID, lib.ID)
			}
		}
		for label, own := range map[string]struct {
			declaration string
			file        map[string]string
			kind        reflection.ReflectionKind
		}{
			"own interface": {"interface " + name + parameters + " {label: string}\n", nil, reflection.KindObjectLiteral},
			"own class":     {"class " + name + parameters + " {label = ''}\n", nil, reflection.KindClass},
			"own `.d.ts` class": {
				"import type {" + name + "} from './own';\n",
				map[string]string{"own.d.ts": "export declare class " + name + parameters + " {label: string}\n"}, reflection.KindClass,
			},
			"own `.d.ts` interface": {
				"import type {" + name + "} from './own';\n",
				map[string]string{"own.d.ts": "export interface " + name + parameters + " {label: string}\n"}, reflection.KindObjectLiteral,
			},
		} {
			res, response := scanUnderLibWith(t, "esnext", imports+own.declaration+call, own.file)
			node := rootOf(t, res, response)
			if node.ID == lib.ID || node.Kind != own.kind || node.SubKind != reflection.SubKindNone || node.Readonly {
				t.Errorf("%s (%s): must stay the author's, got kind %d id %q", name, label, node.Kind, node.ID)
			}
		}
		// Without type arguments too, and under a global namespace (`google.maps.Map`).
		_, plain := rootFor(t, imports+"class "+name+" {label = ''}\n"+ask(name))
		res, response := scanUnderLibWith(t, "esnext", imports+ask("maps."+name), map[string]string{
			"maps.d.ts": "declare namespace maps { class " + name + " {label: string} }\n",
		})
		for label, node := range map[string]*reflection.RunType{"plain class": plain, "namespace class": rootOf(t, res, response)} {
			if node.Kind != reflection.KindClass || node.SubKind != reflection.SubKindNone || node.TypeName != name {
				t.Errorf("%s (%s): must stay the author's, got kind %d name %q", name, label, node.Kind, node.TypeName)
			}
		}
	}
}

// A polyfill's global `.d.ts` on a `lib` without the type still declares the built-in.
func TestStructural_APolyfilledMapIsTheBuiltIn(t *testing.T) {
	polyfill := map[string]string{"polyfill.d.ts": "interface Map<K, V> {get(key: K): V | undefined}\ninterface Set<T> {has(value: T): boolean}\n"}
	for typeText, subKind := range map[string]reflection.ReflectionSubKind{
		"Map<string, number>": reflection.SubKindMap, "Set<string>": reflection.SubKindSet,
	} {
		for shape, call := range map[string]string{
			"static": "getRunTypeId<" + typeText + ">();\n",
			"value":  "declare const value: " + typeText + ";\ngetRunTypeId(value);\n",
		} {
			res, response := scanUnderLibWith(t, "es5", "import {getRunTypeId} from '@mionjs/run-types';\n"+call, polyfill)
			if node := rootOf(t, res, response); node.Kind != reflection.KindClass || node.SubKind != subKind {
				t.Errorf("%s (%s): want the built-in, got kind %d subKind %d", typeText, shape, node.Kind, node.SubKind)
			}
		}
	}
}

// Ids of two authors' `Map` classes and the real one never meet.
func TestStructural_TwoOwnMapsBesideTheRealOne(t *testing.T) {
	files := map[string]string{
		"one.ts": "export class Map {one = 1}\n",
		"two.ts": "export class Map {two = 2}\n",
	}
	const head = "import {getRunTypeId} from '@mionjs/run-types';\nimport type {Map as One} from './one';\nimport type {Map as Two} from './two';\n"
	for shape, call := range map[string]string{
		"static": "getRunTypeId<One | Two | Map<string, number>>();\n",
		"value":  "declare const value: One | Two | Map<string, number>;\ngetRunTypeId(value);\n",
	} {
		res, response := scanUnderLibWith(t, "esnext", head+call, files)
		root := rootOf(t, res, response)
		ids := map[string]bool{}
		for _, child := range root.Children {
			ids[child.ID] = true
		}
		if root.Kind != reflection.KindUnion || len(ids) != 3 {
			t.Errorf("%s: want a union of three types, got kind %d with %d", shape, root.Kind, len(ids))
		}
	}
}

// Cached files are found by id: with its old id, a holder would read the file written when that Map was not data.
func TestStructural_HoldersOfAReadonlyMapGetANewID(t *testing.T) {
	texts := idTexts(t, `export type Leaf = ReadonlyMap<string, number>;
export type Holder = {m: ReadonlyMap<string, number>};
export type TwoAbove = {list: {holder: Holder}[]};
`)
	if notData := strconv.Itoa(int(reflection.SubKindNonSerializable)); strings.HasPrefix(texts["Leaf"], notData) {
		t.Fatalf("a read-only Map must not carry the not-data id %s: %q", notData, texts["Leaf"])
	}
	for _, name := range []string{"Holder", "TwoAbove"} {
		if !strings.Contains(texts[name], texts["Leaf"]) {
			t.Errorf("%s must embed the read-only Map's id %q, got %q", name, texts["Leaf"], texts[name])
		}
	}
}

// A cached file is found by its id, so these texts only change with the cache version.
func TestStructural_IDsOfTheBuiltInClasses(t *testing.T) {
	texts := idTexts(t, `export type A = Map<string, number>;
export type B = ReadonlyMap<string, number>;
export type C = Set<string>;
export type D = ReadonlySet<string>;
export type E = Date;
export type F = RegExp;
`)
	want := map[string]string{
		"A": "2002{1801:5,1802:6}", "B": "2002{1801:5,1802:6}#ro", "C": "2003{1803:5}", "D": "2003{1803:5}#ro", "E": "2001", "F": "12",
	}
	if !maps.Equal(texts, want) {
		t.Errorf("want %v, got %v", want, texts)
	}
}
