package purefunctions

import (
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// typedEntry skips the signature rule's codes, tested in signature_test.go: the copier's tests type only the body.
func typedEntry(t *testing.T, files map[string]string, name string) Entry {
	t.Helper()
	entries, diags := extractFromOverlay(t, files)
	for _, diag := range diags {
		if diag.Code != diagnostics.CodePureFnUntypedSignature && diag.Code != diagnostics.CodePureFnSignatureTypeNotExported {
			t.Fatalf("unexpected diagnostics: %+v", diags)
		}
	}
	return entryNamed(t, entries, name)
}

func wantTyped(t *testing.T, entry Entry, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(entry.TypedCode, fragment) {
			t.Errorf("typed code lacks %q:\n%s", fragment, entry.TypedCode)
		}
	}
}

func TestTypedCode_KeepsTheAuthorsParameterAndReturnTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const isDate = registerPureFnFactory(function () {
  // a comment the typed text drops too
  return function _isDate(year: string | undefined, month: string, day?: string): boolean {
    return year !== undefined && month.length + (day ?? '').length > 0;
  };
});`}, "isDate")
	wantTyped(t, entry, "_isDate(year: string | undefined, month: string, day?: string): boolean")
	if strings.Contains(entry.TypedCode, "comment") || strings.Contains(entry.Code, ": string") {
		t.Errorf("typed code keeps a comment or Code kept a type:\n%s\n%s", entry.TypedCode, entry.Code)
	}
}

// The id hashes the JS body: a change to a type alone moves no id.
func TestTypedCode_TypesDoNotReachTheID(t *testing.T) {
	source := func(paramType string) map[string]string {
		return map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const len = registerPureFnFactory(function () {
  return function _len(value: ` + paramType + `): number { return value.length; };
});`}
	}
	first, second := typedEntry(t, source("string"), "len"), typedEntry(t, source("readonly number[]"), "len")
	if first.ID != second.ID || first.TypedCode == second.TypedCode {
		t.Errorf("ids %s / %s, typed code:\n%s\n%s", first.ID, second.ID, first.TypedCode, second.TypedCode)
	}
}

// A module type is copied in, non-exported and nested ones included; a name the body declares is never shadowed.
func TestTypedCode_CopiesModuleTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"params.ts": "export type Key = string | number;\nexport interface Limits {\n  max: number;\n  keys: Key[];\n}\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Limits} from './params.ts';
interface UUIDParams {
  version: string;
}
export const check = registerPureFnFactory(function () {
  type Key = boolean;
  return function _check(value: string, params: UUIDParams, limits: Limits, flag: Key): boolean {
    return flag && value.length <= limits.max && params.version !== '' && limits.keys.length > 0;
  };
});`,
	}, "check")
	wantTyped(t, entry,
		"interface UUIDParams {\n  version: string;\n}",
		"interface Limits {\n  max: number;\n  keys: Key_1[];\n}",
		"type Key_1 = string | number;",
		"type Key = boolean;",
		"params: UUIDParams, limits: Limits, flag: Key)",
	)
	if strings.Contains(entry.TypedCode, "export") {
		t.Errorf("a copy keeps its export modifier:\n%s", entry.TypedCode)
	}
}

// A run-types type keeps its public name, which the typed module imports; a type that cannot be copied is `any`.
func TestTypedCode_PublicNamesAndUncopyableTypes(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"shapes.ts": "export class Box { size = 1; }\nexport const SIZES = ['s', 'm'] as const;\nexport const config = {big: new Box()};\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {RTValidationError, RTValidationErrorPathSegment as Segment} from '@mionjs/run-types';
import {type Box, SIZES, config} from './shapes.ts';
export const push = registerPureFnFactory(function () {
  return function _push(path: Segment[], errs: RTValidationError[], box: Box, size: (typeof SIZES)[number], cfg: typeof config): void {
    errs.push({expected: String(box) + size + String(cfg), path});
  };
});`,
	}, "push")
	wantTyped(t, entry,
		"path: RTValidationErrorPathSegment[], errs: RTValidationError[], box: any",
		`size: (readonly ["s", "m"])[number], cfg: any`,
	)
}

// An untyped parameter is `any` unless its context types it, as the author's checker sees it; a required one stays required.
func TestTypedCode_UntypedParameters(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const loose = registerPureFnFactory(function () {
  // @ts-ignore: an implicit any on purpose
  return function _loose(value, list: string[]) {
    return list.map((item) => item + value).some(item => item.length > 0);
  };
});`}, "loose")
	wantTyped(t, entry, "_loose(value: any, list: string[])", "map((item) => item + value)", "some(item => item.length")
}

// A bare arrow parameter is parenthesised before its `any`; a `(` in a comment before `async` once hid it.
func TestTypedCode_BareArrowParameters(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const arrows = registerPureFnFactory(function () {
  // @ts-ignore: implicit anys on purpose
  const all = [x => x, async x => x, (x) => x, async (x) => x, ( /*c*/ x /*)*/ ) => x, /*c*/ x => x, async/*c*/x=>x, /*(*/ async x => x];
  return function _arrows(i: number) {
    return all[i];
  };
});`}, "arrows")
	wantTyped(t, entry, "const all = [(x: any) => x, async (x: any) => x, (x: any) => x, async (x: any) => x, (  x: any  ) => x,  (x: any) => x, async (x: any)=>x,  async (x: any) => x];")
}

// The factory's first parameter is RTUtils by contract; lowered dep ids are branded for getPureFn.
func TestCreatePureFnTS_TypedFactory(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
export const base = registerPureFnFactory(function () {
  return function _base(value: string): number { return value.length; };
});
export const twice = registerPureFnFactory(function (utl: RTUtils) {
  const baseFn = utl.getPureFn(base) as (value: string) => number;
  return function _twice(value: string): number { return 2 * baseFn(value); };
});`}, "twice")
	module := createPureFnTS(entry.Code, entry.TypedCode, entry.ParamNames)
	if !strings.HasPrefix(module, "function(utl: RTUtils){") || !strings.Contains(module, "utl.getPureFn('"+entry.PureFnDependencies[0]+"' as PureFnId) as (value: string) => number") {
		t.Errorf("typed factory:\n%s", module)
	}
	entries, _ := extractFromOverlay(t, map[string]string{"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
export const unused = registerPureFnFactory(function (utl: RTUtils) {
  return function _unused(value: string): string { return value; };
});`})
	if got := createPureFnTS(entries[0].Code, entries[0].TypedCode, entries[0].ParamNames); !strings.HasPrefix(got, "function(_utl: RTUtils){") {
		t.Errorf("an unused utl keeps no `_` prefix:\n%s", got)
	}
}

// Untyped rest and destructured parameters are implicit any too; one with an initializer keeps its inferred type.
func TestTypedCode_UntypedRestAndDestructuredParameters(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const spread = registerPureFnFactory(function () {
  // @ts-ignore: implicit anys on purpose
  return function _spread({a, b}, count = 1, ...more) {
    return [a, b, count, more.length].map((value) => value);
  };
});`}, "spread")
	wantTyped(t, entry, "_spread({a, b}: any, count = 1, ...more: any)", "map((value) => value)")
}

// A reference typed `any` whole keeps no range from its type arguments, and copies none of them.
func TestTypedCode_ReplacedReferenceDropsItsArguments(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"shapes.ts": "export class Box<V> { value?: V; }\nexport interface Other {\n  id: number;\n}\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Box, Other} from './shapes.ts';
export const unbox = registerPureFnFactory(function () {
  return function _unbox(box: Box<Other>, fn: Box<(a: Other) => void>): boolean { return box !== undefined && fn !== undefined; };
});`,
	}, "unbox")
	wantTyped(t, entry, "_unbox(box: any, fn: any): boolean")
	if strings.Contains(entry.TypedCode, "Other") {
		t.Errorf("a replaced reference still copies its arguments:\n%s", entry.TypedCode)
	}
}

// A renamed copy reads its own new name, also inside its own body.
func TestTypedCode_RenamedRecursiveCopy(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"tree.ts": "export interface Tree {\n  children: Tree[];\n}\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Tree as Node} from './tree.ts';
export const size = registerPureFnFactory(function () {
  type Tree = boolean;
  return function _size(node: Node, deep: Tree): number { return deep ? node.children.length : 0; };
});`,
	}, "size")
	wantTyped(t, entry, "interface Tree_1 {\n  children: Tree_1[];\n}", "_size(node: Tree_1, deep: Tree)")
}

// A copy never shadows a type parameter or a global the span keeps.
func TestTypedCode_CopiesNeverShadowKeptNames(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"names.ts": "export type Key = string;\nexport type Map = {size: number};\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {Key as K2, Map as AppMap} from './names.ts';
export const pick = registerPureFnFactory(function () {
  return function _pick<Key>(key: Key, other: K2, app: AppMap, real: Map<string, number>): number { return real.size + app.size + String(key).length + other.length; };
});`,
	}, "pick")
	wantTyped(t, entry, "type Key_1 = string;", "type Map_1 = {size: number};", "key: Key, other: Key_1, app: Map_1, real: Map<string, number>")
}

// A generic factory's type parameter is gone from the emitted factory, so a use of it is `any`.
func TestTypedCode_OuterTypeParameterIsAny(t *testing.T) {
	entry := typedEntry(t, map[string]string{"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const same = registerPureFnFactory(function <T>() {
  return function _same<U>(a: T, b: U): boolean { return (a as unknown) === b; };
});`}, "same")
	wantTyped(t, entry, "_same<U>(a: any, b: U)")
}

// A type from `declare module "x"` in a script file needs an import, so it cannot be kept as written.
func TestTypedCode_AmbientModuleTypeIsNotGlobal(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"url.d.ts": "declare module 'legacy-url' {\n  interface UrlObject {\n    href: string;\n  }\n}\n",
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {UrlObject} from 'legacy-url';
export const href = registerPureFnFactory(function () {
  return function _href(url: UrlObject): string { return url.href; };
});`,
	}, "href")
	wantTyped(t, entry, "_href(url: any): string")
}

// The typed text runs the same body the id hashes: strip its types and it is Code.
func TestTypedCode_StripsToCode(t *testing.T) {
	entries, _ := extractFromOverlay(t, map[string]string{
		"shapes.ts": "export class Box<V> { value?: V; }\nexport type Key = string | number;\nexport interface Limits {\n  keys: Key[];\n}\n",
		"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
import type {Box, Limits} from './shapes.ts';
export const base = registerPureFnFactory(function () {
  // @ts-ignore: implicit anys on purpose
  return function _base({a}, box: Box<Limits>, limits: Limits, ...rest): number { return a + limits.keys.length + rest.length + (box ? 1 : 0); };
});
export const twice = registerPureFnFactory(function (utl: RTUtils) {
  const baseFn = utl.getPureFn(base) as (v: number) => number;
  return (value: number): number => 2 * baseFn(value as number)!;
});`,
	})
	for _, entry := range entries {
		if entry.TypedCode == "" || !TypedStripsToCode(entry.Code, entry.TypedCode) {
			t.Errorf("%s: typed code does not strip to its code:\n%s\n---\n%s", entry.BindingName, entry.TypedCode, entry.Code)
		}
	}
}

// typeNameKinds: what visitTypeNames does with each type syntax kind; `arm:` rows are answered by transformTypeName.
var typeNameKinds = map[ast.Kind]string{
	ast.KindTypeReference:               "arm: transformTypeReference",
	ast.KindExpressionWithTypeArguments: "arm: transformTypeReference, in a heritage clause",
	ast.KindImportType:                  "arm: transformImportType",
	ast.KindTypeQuery:                   "arm: transformTypeQuery",
	ast.KindParameter:                   "arm: transformParameter",
	ast.KindIndexedAccessType:           "walked",
	ast.KindParenthesizedType:           "walked",
	ast.KindTypePredicate:               "walked",
	ast.KindFunctionType:                "walked",
	ast.KindConstructorType:             "walked",
	ast.KindTypeLiteral:                 "walked",
	ast.KindArrayType:                   "walked",
	ast.KindTupleType:                   "walked",
	ast.KindOptionalType:                "walked",
	ast.KindRestType:                    "walked",
	ast.KindUnionType:                   "walked",
	ast.KindIntersectionType:            "walked",
	ast.KindConditionalType:             "walked",
	ast.KindInferType:                   "walked",
	ast.KindThisType:                    "walked: valid as written",
	ast.KindTypeOperator:                "walked",
	ast.KindMappedType:                  "walked",
	ast.KindLiteralType:                 "walked",
	ast.KindNamedTupleMember:            "walked",
	ast.KindTemplateLiteralType:         "walked",
	ast.KindTemplateLiteralTypeSpan:     "walked",
}

const typeNameKindsSample = `export class Base { a = ''; }
const value = {a: ''};
export function sample(p: string) {
  class Derived extends Base {}
  type Sample = {
    ref: Base; query: typeof value; imported: import('./sample.ts').Base;
    fn: (x: string) => void; ctor: new () => Base; literal: { a: string }; array: string[];
    tuple: [string, number?, ...boolean[]]; named: [first: string];
    union: string | number; both: { a: string } & { b: string };
    conditional: Base extends Array<infer U> ? U : never; paren: (string); op: keyof Base;
    indexed: Base['a']; mapped: { [K in 'a']: K }; lit: 'x'; tpl: ` + "`a${string}`" + `;
  };
  function guard(x: unknown): x is Base { return x instanceof Base; }
  interface Self { me(): this }
  return [Derived, guard, p] as unknown as Sample | Self;
}
`

// sampleCopier parses source as sample.ts and returns a copier rooted at its one exported function.
func sampleCopier(t *testing.T, source string) (*typeCopier, *ast.SourceFile, *ast.Node) {
	t.Helper()
	prog, typeChecker, _ := overlayProgram(t, map[string]string{"sample.ts": source})
	sourceFile := prog.SourceFile(tspath.CombinePaths(prog.Cwd, "sample.ts"))
	var root *ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindFunctionDeclaration {
			root = statement
		}
	}
	return newTypeCopier(typeChecker, prog.FS, root), sourceFile, root
}

// TestTypedCode_EveryTypeNameKindHasARow: transformTypeName answers exactly the `arm:` rows.
func TestTypedCode_EveryTypeNameKindHasARow(t *testing.T) {
	kinds := []ast.Kind{ast.KindExpressionWithTypeArguments, ast.KindParameter}
	for kind := ast.KindFirstTypeNode; kind <= ast.KindLastTypeNode; kind++ {
		kinds = append(kinds, kind)
	}
	for _, kind := range kinds {
		if _, ok := typeNameKinds[kind]; !ok {
			t.Errorf("syntax kind %v has no row in typeNameKinds: say which arm answers it, or that it is walked", kind)
		}
	}
	copier, sourceFile, root := sampleCopier(t, typeNameKindsSample)
	seen := map[ast.Kind]bool{}
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		if row, ok := typeNameKinds[node.Kind]; ok {
			seen[node.Kind] = true
			var ranges []textRange
			if visited, _ := copier.transformTypeName(sourceFile, root, node, &ranges); visited != strings.HasPrefix(row, "arm:") {
				t.Errorf("syntax kind %v: transformTypeName says %v, its row says %q", node.Kind, visited, row)
			}
		}
		node.ForEachChild(walk)
		return false
	}
	walk(root)
	for kind := range typeNameKinds {
		if !seen[kind] {
			t.Errorf("syntax kind %v has a row but typeNameKindsSample never writes one", kind)
		}
	}
}

// reservedKinds: what newTypeCopier's collect walk does with each named declaration and a type reference.
var reservedKinds = map[ast.Kind]string{
	ast.KindTypeAliasDeclaration: "arm: a type name",
	ast.KindInterfaceDeclaration: "arm: a type name",
	ast.KindClassDeclaration:     "arm: a type name",
	ast.KindEnumDeclaration:      "arm: a type name",
	ast.KindTypeParameter:        "arm: a type name",
	ast.KindTypeReference:        "arm: a kept name, global or local",
	ast.KindFunctionDeclaration:  "not a type name",
	ast.KindVariableDeclaration:  "not a type name",
	ast.KindParameter:            "not a type name",
	ast.KindPropertyDeclaration:  "not a type name",
	ast.KindPropertySignature:    "not a type name",
	ast.KindMethodDeclaration:    "not a type name",
	ast.KindGetAccessor:          "not a type name",
	ast.KindSetAccessor:          "not a type name",
	ast.KindEnumMember:           "not a type name",
	ast.KindBindingElement:       "not a type name",
	ast.KindPropertyAssignment:   "not a type name",
	ast.KindFunctionExpression:   "not a type name",
	ast.KindClassExpression:      "not a type name: a class expression's name is local to it",
}

const reservedKindsSample = `export function sample<TParam>() {
  type TAlias = string; interface TIface { a: TAlias } class TClass { prop = 1; method() {} get acc() { return 1; } set acc(v: number) {} }
  enum TEnum { Member }
  const {bound} = {bound: 1}; const named = function fnExpr(arg: Map<string, TParam>) { return arg; };
  const klass = class TExpr {};
  function inner(): TIface { return {a: ''}; }
  return [TClass, TEnum, bound, named, klass, inner] as unknown as TIface;
}
`

// TestTypedCode_EveryReservedKindHasARow: collect reserves exactly the `arm:` rows, and an arm row's name is taken.
func TestTypedCode_EveryReservedKindHasARow(t *testing.T) {
	copier, _, root := sampleCopier(t, reservedKindsSample)
	seen := map[ast.Kind]bool{}
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		name := node.Name()
		named := ast.IsDeclarationNode(node) && name != nil && name.Kind == ast.KindIdentifier
		row, ok := reservedKinds[node.Kind]
		switch {
		case !ok && named:
			t.Errorf("declaration kind %v has no row in reservedKinds: say whether it names a type", node.Kind)
		case ok:
			seen[node.Kind] = true
			if arm := copier.reserveTypeName(root, node); arm != strings.HasPrefix(row, "arm:") {
				t.Errorf("kind %v: reserveTypeName says %v, its row says %q", node.Kind, arm, row)
			}
		}
		node.ForEachChild(walk)
		return false
	}
	walk(root)
	for kind := range reservedKinds {
		if !seen[kind] {
			t.Errorf("kind %v has a row but reservedKindsSample never writes one", kind)
		}
	}
	for _, name := range []string{"TParam", "TAlias", "TIface", "TClass", "TEnum", "Map"} {
		if !copier.taken[name] {
			t.Errorf("%s is not reserved", name)
		}
	}
	for _, name := range []string{"bound", "named", "inner", "TExpr", "fnExpr"} {
		if copier.taken[name] {
			t.Errorf("%s is reserved, but it names no type", name)
		}
	}
}

// copiedTypesFixture's pure fn copies n types, T1 through Tn.
func copiedTypesFixture(n int) map[string]string {
	var types strings.Builder
	for i := 1; i <= n; i++ {
		next := "string"
		if i < n {
			next = "T" + strconv.Itoa(i+1)
		}
		types.WriteString("export interface T" + strconv.Itoa(i) + " { next: " + next + "; }\n")
	}
	return map[string]string{
		"types.ts": types.String(),
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import type {T1} from './types.ts';
export const walk = registerPureFnFactory(function () {
  type Local = {a: string};
  return function _walk(value: T1): boolean {
    const local: Local = {a: ''};
    return value !== undefined && local.a !== '';
  };
});`,
	}
}

// A chain of copies counts every link.
func TestTypedCode_TooManyCopiedTypesReports(t *testing.T) {
	_, diags := extractFromOverlay(t, copiedTypesFixture(diagnostics.MaxCopiedTypes+1))
	if len(diags) != 1 || diags[0].Code != diagnostics.CodePureFnTooManyCopiedTypes {
		t.Fatalf("want one %s, got %+v", diagnostics.CodePureFnTooManyCopiedTypes, diags)
	}
	want := []string{"walk", "21", "20", "T1, T2, T3, T4, T5 and 16 more"}
	if strings.Join(diags[0].Args, "|") != strings.Join(want, "|") {
		t.Errorf("args = %q, want %q", diags[0].Args, want)
	}
}

// Exactly the limit, plus a type the body declares itself, does not report.
func TestTypedCode_CopiedTypesAtTheLimitDoNotReport(t *testing.T) {
	entry := typedEntry(t, copiedTypesFixture(diagnostics.MaxCopiedTypes), "walk")
	wantTyped(t, entry, "interface T20 { next: string; }", "type Local = {a: string};")
}

// An untyped cache (emit mode other than ts) copies nothing, so nothing reports.
func TestTypedCode_UntypedCacheSkipsTypes(t *testing.T) {
	prog, typeChecker, abs := overlayProgram(t, copiedTypesFixture(diagnostics.MaxCopiedTypes+1))
	entries, diags := ExtractFromProgramCached(typeChecker, marker.WithDefaults(marker.Options{FS: prog.FS}), prog, abs, NewFileCache(false))
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	if entry := entryNamed(t, entries, "walk"); entry.TypedCode != "" {
		t.Errorf("untyped cache built typed code:\n%s", entry.TypedCode)
	}
}
