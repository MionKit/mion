package purefunctions

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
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
	if want := []codenode.TypeName{codenode.RTValidationErrorPathSegment, codenode.RTValidationError}; !slices.Equal(entry.TypedCodeNames, want) {
		t.Errorf("the typed code names %v, want %v", entry.TypedCodeNames, want)
	}
}

// A pure fn records a run-types type where the author's type is that one, never where text spells its name.
func TestTypedCode_RecordsTheRunTypesTypesItNames(t *testing.T) {
	for name, tc := range map[string]struct{ source, want string }{
		"no parameter, no RTUtils": {"export const f = registerPureFnFactory(function () { return (a: string): boolean => !!a; });", ""},
		"the factory's utl":        {"export const f = registerPureFnFactory(function (utl: RTUtils) { return (a: string): boolean => !!a; });", "RTUtils"},
		"a fetched id": {"export const base = registerPureFn((a: string): boolean => !!a);\n" +
			"export const f = registerPureFnFactory(function (utl: RTUtils) { const fn = utl.getPureFn(base); return (a: string): boolean => fn(a); });", "PureFnId, RTUtils"},
		"a copied type's own names": {"interface Local { err: RTValidationError }\nexport const f = registerPureFn(function (a: string): boolean { const all: Local[] = []; return all.length > 0; });", "RTValidationError"},
		"the signature alone":       {"export const f = registerPureFn((a: RTValidationError): boolean => !!a);", "RTValidationError"},
		"an inline registration, whose id alone is written": {"interface Local { err: RTValidationError }\n" +
			"export const f = registerPureFnFactory(function (utl: RTUtils) { const fn = utl.getPureFn(registerPureFn((e: Local): boolean => !!e.err, '@acme/app:vDfBCxWSIi')); return (a: string): boolean => !!a && !!fn; });", "PureFnId, RTUtils"},
		"names as text":                   {"export const f = registerPureFn((RTUtils: {JsonSchemaDoc: 'FnTypeEntry'}): boolean => RTUtils.JsonSchemaDoc === 'FnTypeEntry');", ""},
		"a namespace's member":            {"namespace ns { export type RTUtils = string }\nexport const f = registerPureFn((a: ns.RTUtils): boolean => !!a);", ""},
		"the user's own type":             {"interface JsonSchemaDoc { a: 1 }\nexport const f = registerPureFn((a: JsonSchemaDoc): boolean => !!a);", ""},
		"a type that resolves to nothing": {"export const f = registerPureFn((a: JsonSchemaDoc): boolean => !!a);", ""},
		// The type check reports the import; the module keeps the name as written.
		"an import that resolves to nothing": {"import type {JsonSchemaDoc} from './gone.ts';\nexport const f = registerPureFn((a: JsonSchemaDoc): boolean => !!a);", ""},
	} {
		t.Run(name, func(t *testing.T) {
			entry := typedEntry(t, map[string]string{"a.ts": "import {registerPureFn, registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';\n" +
				"import type {RTValidationError} from '@mionjs/run-types';\n" + tc.source}, "f")
			var names []string
			for _, name := range CollectEntries([]Entry{entry}, constants.EmitTS)[entry.Key()].TypeNames {
				names = append(names, name.ID)
			}
			slices.Sort(names)
			if got := strings.Join(names, ", "); got != tc.want {
				t.Errorf("records %q, want %q:\n%s\n%+v", got, tc.want, entry.TypedCode, entry.Signature)
			}
		})
	}
}

// typeNodeKinds: the walk's answer per kind the node builder can write; a `depends` row's answer reads the node.
var typeNodeKinds = map[ast.Kind]string{
	ast.KindStringKeyword: "walks on", ast.KindNumberKeyword: "walks on", ast.KindBooleanKeyword: "walks on",
	ast.KindBigIntKeyword: "walks on", ast.KindSymbolKeyword: "walks on", ast.KindNullKeyword: "walks on",
	ast.KindUndefinedKeyword: "walks on", ast.KindUnknownKeyword: "walks on", ast.KindNeverKeyword: "walks on",
	ast.KindObjectKeyword: "walks on", ast.KindVoidKeyword: "walks on", ast.KindTrueKeyword: "walks on",
	ast.KindFalseKeyword: "walks on", ast.KindReadonlyKeyword: "walks on", ast.KindQuestionToken: "walks on",
	ast.KindStringLiteral: "walks on", ast.KindLiteralType: "walks on", ast.KindArrayType: "walks on",
	ast.KindTupleType: "walks on", ast.KindOptionalType: "walks on", ast.KindNamedTupleMember: "walks on",
	ast.KindUnionType: "walks on", ast.KindIntersectionType: "walks on",
	ast.KindIndexedAccessType: "walks on", ast.KindTypeLiteral: "walks on", ast.KindPropertySignature: "walks on",
	ast.KindMethodSignature: "walks on", ast.KindCallSignature: "walks on", ast.KindIndexSignature: "walks on",
	ast.KindFunctionType: "walks on", ast.KindParameter: "walks on", ast.KindTypeReference: "walks on",

	ast.KindIdentifier:            "depends: a name passes only when it spells a type keyword",
	ast.KindNumericLiteral:        "depends: passes unless its text holds a letter (an exponent)",
	ast.KindTypeOperator:          "depends: readonly passes, keyof and unique name something",
	ast.KindPrefixUnaryExpression: "depends: a minus passes",

	ast.KindAnyKeyword: "names something", ast.KindBigIntLiteral: "names something",
	ast.KindDotDotDotToken: "names something", ast.KindTypePredicate: "names something",
	ast.KindConstructorType: "names something", ast.KindTypeQuery: "names something",
	ast.KindRestType: "names something", ast.KindConditionalType: "names something",
	ast.KindInferType: "names something", ast.KindMappedType: "names something",
	ast.KindTemplateLiteralType:     "names something",
	ast.KindTemplateLiteralTypeSpan: "names something", ast.KindTemplateHead: "names something",
	ast.KindTemplateTail: "names something", ast.KindImportType: "names something",
	ast.KindTypeParameter: "names something", ast.KindConstructSignature: "names something",
	ast.KindGetAccessor: "names something", ast.KindSetAccessor: "names something",
	ast.KindComputedPropertyName: "names something", ast.KindAssertsKeyword: "names something",

	ast.KindIntrinsicKeyword:              "never built: only an `intrinsic` alias declaration writes it; names something",
	ast.KindNotEmittedTypeElement:         "never built: elision past the builder's 1,000,000-char cut; names something",
	ast.KindNoSubstitutionTemplateLiteral: "never built: a string literal type prints as a string literal; names something",
	ast.KindTemplateMiddle:                "never built here: the sample's template has one span; names something",
	ast.KindParenthesizedType:             "never built: the printer adds the parentheses itself; walks on",
	ast.KindQualifiedName:                 "never built: a dotted name comes as one identifier; walks on",
	ast.KindThisType:                      "never built: with no enclosing declaration `this` prints its type; names something",
}

// typeNodeKindsSample declares a value of every shape whose tree reaches each row above.
const typeNodeKindsSample = `
declare const unique: unique symbol;
declare class Box { size: number }
declare namespace Space { interface Inner { a: 1 } }
declare function generic<T extends string>(value: T): [keyof T, T['length'], T extends (infer U)[] ? U : never, {[K in T]: 1}, ` + "`a${T}b`" + `];
declare const values: {
  keywords: [string, number, boolean, bigint, symbol, null, undefined, unknown, never, object, void, any];
  literals: [true, false, 'str', 1, -1, 1e21, 10n, readonly [1?], [named: 1, ...rest: string[]], string[]];
  members: { readonly a?: 1; m(): void; (): void; new (): Box; [k: string]: unknown; get g(): number; set s(v: number); [unique]: 1 };
  types: [Box, typeof Box, new () => Box, (x: unknown) => x is string, (x: unknown) => asserts x, (1 | 2) & {}, ` + "`x${number}`" + `];
  imported: typeof import('./other.ts');
  generic: typeof generic;
  ns: Space.Inner;
  more: [{a: 1} & Box, (1 | 2)[], [1, ...string[]], { get g(): number; set g(v: string) }];
};
`

// TestTypedCode_EveryTypeNodeKindHasARow: the walk answers each kind as its row says; every kind has a row.
func TestTypedCode_EveryTypeNodeKindHasARow(t *testing.T) {
	required := []ast.Kind{
		ast.KindAnyKeyword, ast.KindBigIntKeyword, ast.KindBooleanKeyword, ast.KindIntrinsicKeyword, ast.KindNeverKeyword,
		ast.KindNumberKeyword, ast.KindObjectKeyword, ast.KindStringKeyword, ast.KindSymbolKeyword, ast.KindUndefinedKeyword,
		ast.KindUnknownKeyword, ast.KindVoidKeyword, ast.KindNullKeyword, ast.KindTrueKeyword, ast.KindFalseKeyword,
		ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral,
		ast.KindPrefixUnaryExpression, ast.KindPropertySignature, ast.KindMethodSignature, ast.KindCallSignature,
		ast.KindConstructSignature, ast.KindIndexSignature, ast.KindGetAccessor, ast.KindSetAccessor, ast.KindParameter,
		ast.KindTypeParameter, ast.KindIdentifier, ast.KindQualifiedName, ast.KindComputedPropertyName,
		ast.KindNotEmittedTypeElement,
	}
	for kind := ast.KindFirstTypeNode; kind <= ast.KindLastTypeNode; kind++ {
		required = append(required, kind)
	}
	for _, kind := range required {
		if _, ok := typeNodeKinds[kind]; !ok {
			t.Errorf("kind %v has no row in typeNodeKinds: say what the walk does with it", kind)
		}
	}
	prog, typeChecker, _ := overlayProgram(t, map[string]string{"sample.ts": typeNodeKindsSample + "export {};\n", "other.ts": "export const x = 1;\n"})
	sourceFile := prog.SourceFile(tspath.CombinePaths(prog.Cwd, "sample.ts"))
	seen := map[ast.Kind]bool{}
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		seen[node.Kind] = true
		row, ok := typeNodeKinds[node.Kind]
		switch {
		case !ok:
			t.Errorf("the node builder writes kind %v, which has no row in typeNodeKinds", node.Kind)
		case strings.HasPrefix(row, "depends"):
		case typeNodeNamesSomething(node) != strings.HasSuffix(row, "names something"):
			t.Errorf("kind %v: the walk says names something = %v, its row says %q", node.Kind, typeNodeNamesSomething(node), row)
		}
		node.ForEachChild(walk)
		return false
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
			typeNode := typeChecker.TypeToTypeNode(typeChecker.GetTypeAtLocation(declaration.Name()), nil, typeNodeFlags, nil)
			walk(typeNode)
		}
	}
	for kind, row := range typeNodeKinds {
		if !seen[kind] && !strings.HasPrefix(row, "never built") {
			t.Errorf("kind %v has a row but typeNodeKindsSample never reaches it", kind)
		}
	}
	// Never built rows are checked on a parsed node of their kind.
	neverBuilt := map[ast.Kind]*ast.Node{ast.KindNotEmittedTypeElement: ast.NewNodeFactory(ast.NodeFactoryHooks{}).NewNotEmittedTypeElement()}
	parsed := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/never.ts", Path: tspath.Path("/never.ts")},
		"type I = intrinsic;\ntype P = (string) | Space.Inner | this | `a${1}b${2}c` | `plain`;\n", core.ScriptKindTS)
	var collect ast.Visitor
	collect = func(node *ast.Node) bool {
		if _, ok := neverBuilt[node.Kind]; !ok {
			neverBuilt[node.Kind] = node
		}
		node.ForEachChild(collect)
		return false
	}
	parsed.AsNode().ForEachChild(collect)
	for kind, row := range typeNodeKinds {
		if !strings.HasPrefix(row, "never built") {
			continue
		}
		node, ok := neverBuilt[kind]
		switch {
		case !ok:
			t.Errorf("never built kind %v: the parsed snippet holds no node of it", kind)
		case typeNodeNamesSomething(node) != strings.HasSuffix(row, "names something"):
			t.Errorf("never built kind %v: the walk says names something = %v, its row says %q", kind, typeNodeNamesSomething(node), row)
		}
	}
}

func TestUnderPrinterCut(t *testing.T) {
	if !underPrinterCut(strings.Repeat("a", printerCut-1)) || underPrinterCut(strings.Repeat("a", printerCut)) {
		t.Fatal("a printed type at the printer's cut must answer `any`")
	}
}

// typeofRows: what `typeof` of a module value ships. Kept on purpose until a later decision lifts them: the `oddity:`
// rows, and any identifier property or parameter name counting as a name.
var typeofRows = []struct{ name, value, want string }{
	{"readonly tuple of strings", "['a', 'b'] as const", `(readonly ["a", "b"])`},
	{"empty readonly tuple", "[] as const", "(readonly [])"},
	{"nested readonly tuple", "[[1]] as const", "(readonly [readonly [1]])"},
	{"integer literal", "5", "(5)"},
	{"fraction literal", "0.5", "(0.5)"},
	{"negative literal", "-3", "(-3)"},
	{"oddity: exponent literal", "1e21", "any"},
	{"oddity: small exponent literal", "1e-7", "any"},
	{"oddity: bigint literal", "10n", "any"},
	{"identifier property", "{a: 1} as const", "any"},
	{"method", "{f(): number { return 1; }}", "any"},
	{"quoted property", "{'a-b': 1} as const", "({ readonly 'a-b': 1; })"},
	{"numeric property", "{1: 'x'} as const", `({ readonly 1: "x"; })`},
	{"optional quoted property", "{} as {readonly 'x y'?: 1}", "({ readonly 'x y'?: 1 | undefined; })"},
	{"oddity: keyword-named property", "{string: 1} as const", "({ readonly string: 1; })"},
	{"function type, no parameter", "(): void => {}", "(() => void)"},
	{"named parameter", "(x: number) => x", "any"},
	{"oddity: keyword-named parameter", "(string: number) => string", "((string: number) => number)"},
	{"index signature", "{} as {[k: string]: number}", "any"},
	{"named tuple member", "['a'] as [first: string]", "any"},
	{"rest element", "[1] as [number, ...string[]]", "any"},
	{"oddity: template literal type", "'ab' as `a${string}`", "any"},
	{"oddity: template literal type of a keyword", "'string1' as `string${number}`", "any"},
	{"enum member", "Color.Red", "any"},
	{"type alias", "'x' as unknown as Alias", "any"},
	{"global class", "new Date()", "any"},
	{"symbol", "Symbol() as symbol", "(symbol)"},
	{"unique symbol", "Symbol()", "any"},
	{"string", "'' as string", "(string)"},
	{"boolean", "true as boolean", "(boolean)"},
	{"bigint keyword", "0n as bigint", "(bigint)"},
	{"undefined", "undefined", "(undefined)"},
	{"null", "null as null", "(null)"},
	{"object keyword", "{} as object", "(object)"},
	{"empty type literal", "{} as {}", "({})"},
	{"unknown", "1 as unknown", "(unknown)"},
	{"any", "1 as any", "any"},
	{"quoted string literal", `"it's \"q\""`, `("it's \"q\"")`},
	{"union and intersection", "1 as 1 | 'a' | (string & {})", `("a" | 1 | (string & {}))`},
	{"array of keyword", "[] as string[]", "(string[])"},
	{"keyof", "'a' as unknown as keyof {a: 1}", `("a")`},
	{"string literal holding three dots", "'a...b' as const", `("a...b")`},
	{"property name with no ASCII letter", "{é: 1} as const", "any"},
}

// One row per answer the walk over the type's tree gives.
func TestTypedCode_TypeofOfAModuleValue(t *testing.T) {
	var values, params strings.Builder
	values.WriteString("export enum Color { Red }\nexport type Alias = {a: Date};\n")
	for i, row := range typeofRows {
		fmt.Fprintf(&values, "export const v%d = %s;\n", i, row.value)
		fmt.Fprintf(&params, "a%d: typeof v%d, ", i, i)
	}
	entry := typedEntry(t, map[string]string{
		"values.ts": values.String(),
		"a.ts": `
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
import {` + valueNames(len(typeofRows)) + `} from './values.ts';
export const rows = registerPureFnFactory(function () {
  return function _rows(` + params.String() + `): number {
    return 0;
  };
});`,
	}, "rows")
	for i, row := range typeofRows {
		if want := fmt.Sprintf("a%d: %s,", i, row.want); !strings.Contains(entry.TypedCode, want) {
			t.Errorf("%s: typed code lacks %q", row.name, want)
		}
	}
	if t.Failed() {
		t.Log(entry.TypedCode)
	}
}

func valueNames(count int) string {
	names := make([]string, count)
	for i := range names {
		names[i] = "v" + strconv.Itoa(i)
	}
	return strings.Join(names, ", ")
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
	module := createPureFnTS(entry.Code, entry.TypedCode, entry.ParamNames, new(codenode.NameList))
	if !strings.HasPrefix(module, "function(utl: RTUtils){") || !strings.Contains(module, "utl.getPureFn('"+entry.PureFnDependencies[0]+"' as PureFnId) as (value: string) => number") {
		t.Errorf("typed factory:\n%s", module)
	}
	entries, _ := extractFromOverlay(t, map[string]string{"a.ts": `
import {registerPureFnFactory, type RTUtils} from '@mionjs/run-types/runtime';
export const unused = registerPureFnFactory(function (utl: RTUtils) {
  return function _unused(value: string): string { return value; };
});`})
	if got := createPureFnTS(entries[0].Code, entries[0].TypedCode, entries[0].ParamNames, new(codenode.NameList)); !strings.HasPrefix(got, "function(_utl: RTUtils){") {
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

const collidingTypes = `
export interface Item {id: number}
import type {Date as Text} from './names.ts';
export interface Stamp {at: Date}
export interface Box<Item> {free: Item; thing: Thing}
export interface Loose<Item> {thing: Thing}
export interface Method {pick<Item>(thing: Thing): void}
export interface Twice<Item> {a: Thing}
export interface Twice<Item> {b: Thing}
type Thing = {item: Item}['item'];
export interface Chained<Date_1> {free: Date_1; at: Date; text: Text}
export type Inferred<T> = T extends (infer Item)[] ? {own: Item; thing: Thing} : 0;
export type MappedKey = {[Item in 'a']: {own: Item; thing: Thing}};
export type OfFn = <Item>(own: Item) => Thing;
export class Failure {type = 'x'}
export interface Refused<E extends Failure> {at: Date; kind: E['type']}
`

// A name one text keeps as written belongs to it, whichever copy is written first.
func TestTypedCode_CopiesNeverTakeANameAnotherCopyKeeps(t *testing.T) {
	for _, row := range []struct {
		name, params string
		want         []string
	}{
		{"a global, the copy first", "text: N.Date, stamp: T.Stamp", []string{"type Date_1 = string;", "interface Stamp {at: Date}", "(text: Date_1, stamp: Stamp)"}},
		{"a global, the copy last", "stamp: T.Stamp, text: N.Date", []string{"type Date_1 = string;", "interface Stamp {at: Date}", "(stamp: Stamp, text: Date_1)"}},
		{"a type parameter, the copy first", "one: T.Item, box: T.Box<string>", []string{"interface Item_1 {id: number}", "interface Box<Item> {free: Item; thing: Thing}", "type Thing = {item: Item_1}['item'];"}},
		{"a type parameter, the copy last", "box: T.Box<string>, one: T.Item", []string{"interface Item_1 {id: number}", "interface Box<Item> {free: Item; thing: Thing}", "type Thing = {item: Item_1}['item'];"}},
		{"an unread type parameter gives its name up", "one: T.Item, box: T.Loose<1>", []string{"interface Item {id: number}", "interface Loose<_Item> {thing: Thing}"}},
		{"a method's type parameter", "one: T.Item, box: T.Method", []string{"interface Item_1 {id: number}", "pick<Item>(thing: Thing)"}},
		{"an infer", "one: T.Item, box: T.Inferred<1>", []string{"interface Item_1 {id: number}", "type Inferred<T> = T extends (infer Item)[] ? {own: Item; thing: Thing} : 0;"}},
		{"a mapped key", "one: T.Item, box: T.MappedKey", []string{"interface Item_1 {id: number}", "type MappedKey = {[Item in 'a']: {own: Item; thing: Thing}};"}},
		{"a function type's type parameter", "one: T.Item, box: T.OfFn", []string{"interface Item_1 {id: number}", "type OfFn = <Item>(own: Item) => Thing;"}},
		{"a refused copy keeps no name, the copy first", "text: N.Date, all: T.Refused<T.Failure>", []string{"type Date = string;", "(text: Date, all: any)"}},
		{"a refused copy keeps no name, the copy last", "all: T.Refused<T.Failure>, text: N.Date", []string{"type Date = string;", "(all: any, text: Date)"}},
		{"merged interfaces", "one: T.Item, box: T.Twice<1>", []string{"interface Item_1 {id: number}", "interface Twice<Item> {a: Thing}", "interface Twice<Item> {b: Thing}"}},
		{"the new name is kept too", "text: N.Date, all: T.Chained<1>", []string{"type Date_2 = string;", "interface Chained<Date_1> {free: Date_1; at: Date; text: Date_2}"}},
		{"nothing collides", "one: T.Item, stamp: T.Stamp", []string{"interface Item {id: number}", "interface Stamp {at: Date}", "(one: Item, stamp: Stamp)"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			entry := typedEntry(t, map[string]string{"names.ts": "export type Date = string;\n", "types.ts": collidingTypes, "a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as N from './names.ts';
import type * as T from './types.ts';
export const check = registerPureFn((` + row.params + `): boolean => true);`}, "check")
			wantTyped(t, entry, row.want...)
		})
	}
}

// The base of an interface the function declares is a name it keeps.
func TestTypedCode_CopiesNeverTakeABaseOfALocalInterface(t *testing.T) {
	entry := typedEntry(t, map[string]string{"names.ts": "export type Error = number;\n", "a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type {Error as Code} from './names.ts';
export const check = registerPureFn((code: Code): boolean => {
  interface Local extends Error { z: 1 }
  return ({} as Local).message.length > code;
});`}, "check")
	wantTyped(t, entry, "type Error_1 = number;", "(code: Error_1)", "interface Local extends Error { z: 1 }")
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

const moduleKeyTypes = `
import type {RTValidationError} from '@mionjs/run-types';
export declare const brand: unique symbol;
export const KEY = 'a';
export enum Kind { A = 'a', B = 'b' }
export class Box { size = 1; }
export namespace Space { export interface Inner { a: number } }
export interface Plain { n: number }
export type UserId = string & {readonly [brand]: 'UserId'};
export interface ByConst { [KEY]: Plain }
export interface ByEnum { [Kind.A]: string }
export interface Accessors { [KEY](): void; get [Kind.B](): number }
export interface Child extends ByConst { b: Plain }
export interface GrandChild extends Child { c: number }
export interface OverClass extends Box { d: number }
export interface OverMember extends Space.Inner { d: number }
export interface TwoBases extends Plain, ByConst { d: number }
export interface Nested { deep: {x: {[KEY]: 1}}[] }
export interface Tree { [KEY]: string; kids: Tree[] }
export type NameOf<C> = C extends {[brand]: infer Name} ? Name : undefined;
export interface LoopA extends LoopB { a: number }
export interface LoopB extends LoopA { b: number }
export interface Iter { [Symbol.iterator](): Iterator<number>; ['a']: number }
export interface GlobalKey { [globalThis.Symbol.iterator]: number }
export interface List<T> { items: T[] }
export interface PlainTree extends List<PlainTree> { kids: PlainTree[] }
export interface OverPublic extends RTValidationError { d: number }
export interface Holder { id: UserId; plain: Plain }
`

// A key naming a module's value makes its declaration or literal `any`, as does a base that ships as `any`.
func TestTypedCode_ModuleKeys(t *testing.T) {
	for _, row := range []struct {
		written, want string
		copies        []string
	}{
		{"T.UserId", "any", nil},
		{"T.ByConst", "any", nil},
		{"T.ByEnum", "any", nil},
		{"T.Accessors", "any", nil},
		{"T.Child", "any", nil},
		{"T.GrandChild", "any", nil},
		{"T.OverClass", "any", nil},
		{"T.OverMember", "any", nil},
		{"T.TwoBases", "any", nil},
		{"T.Nested", "any", nil},
		{"T.Tree", "any", nil},
		{"T.NameOf<T.Plain>", "any", nil},
		{"{[T.brand]?: 1; z: number}", "any", nil},
		{"{o: {/* c */ [T.KEY]?: 1; z: T.Plain}[]}", "{o: any[]}", nil},
		{"{[T.Kind.A]?: 1}[]", "any[]", nil},
		// The type check reports the cycle; the copier only has to end.
		{"T.LoopA", "LoopA", []string{"interface LoopB extends LoopA { b: number }", "interface LoopA extends LoopB { a: number }"}},
		{"T.Iter", "Iter", []string{"interface Iter { [Symbol.iterator](): Iterator<number>; ['a']: number }"}},
		{"T.GlobalKey", "GlobalKey", []string{"interface GlobalKey { [globalThis.Symbol.iterator]: number }"}},
		{"T.PlainTree", "PlainTree", []string{"interface List<T> { items: T[] }", "interface PlainTree extends List<PlainTree> { kids: PlainTree[] }"}},
		{"T.OverPublic", "OverPublic", []string{"interface OverPublic extends RTValidationError { d: number }"}},
		{"T.Holder", "Holder", []string{"interface Plain { n: number }", "interface Holder { id: any; plain: Plain }"}},
		{"{[LOCAL]?: 1}", "{[LOCAL]?: 1}", nil},
		{"{[Symbol.iterator]?: 1; ['a']?: 1}", "{[Symbol.iterator]?: 1; ['a']?: 1}", nil},
	} {
		t.Run(row.written, func(t *testing.T) {
			source := func(written string) map[string]string {
				return map[string]string{"types.ts": moduleKeyTypes, "a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as T from './types.ts';
export const check = registerPureFn((value: unknown): boolean => {
  const LOCAL = 'q';
  const typed = value as ` + written + `;
  return typed !== undefined && LOCAL !== undefined;
});`}
			}
			entry := typedEntry(t, source(row.written), "check")
			wantTyped(t, entry, "const typed = value as "+row.want+";")
			// Prefix, not contains: an extra or misordered copy fails.
			if want := strings.Join(append(row.copies, "return (value"), "\n"); !strings.HasPrefix(entry.TypedCode, want) {
				t.Errorf("typed code does not start with %q:\n%s", want, entry.TypedCode)
			}
			if plain := typedEntry(t, source("string"), "check"); entry.ID != plain.ID || entry.Code != plain.Code {
				t.Errorf("the type moved the id or the code: %s / %s\n%s", entry.ID, plain.ID, entry.Code)
			}
			if !TypedStripsToCode(entry.Code, entry.TypedCode) {
				t.Errorf("typed code does not strip to its code:\n%s\n---\n%s", entry.TypedCode, entry.Code)
			}
		})
	}
}

// A type parameter the copy no longer reads, its reader now `any`, gets a `_` name nothing else uses.
func TestTypedCode_UnusedTypeParameters(t *testing.T) {
	entry := typedEntry(t, map[string]string{
		"types.ts": `
declare const brand: unique symbol;
export class Box<V> { value?: V; }
export interface Brand<Name> { [brand]: Name }
export type _Used = string;
export type OverClass<T> = Box<T>;
export type OverBrand<Base, Name extends string = 'x'> = Base & Brand<Name>;
export type Sibling<T, _T> = [_T, Box<T>];
export type NamesCopy<Used> = [_Used, Box<Used>];
export type Unread<Item> = string;
export interface Merged<T> { a: T }
export interface Merged<T> { b: Box<T> }
`,
		"a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as T from './types.ts';
export const check = registerPureFn((value: unknown): boolean => {
  const all = value as [T.OverClass<1>, T.OverBrand<string>, T.Sibling<1, 2>, T.NamesCopy<1>, T.Unread<1>, T.Merged<1>];
  return all.length > 0;
});`,
	}, "check")
	wantTyped(t, entry,
		"type OverClass<_T> = any;",
		"type OverBrand<Base, _Name extends string = 'x'> = Base & any;",
		"type Sibling<__T, _T> = [_T, any];",
		"type NamesCopy<__Used> = [_Used, any];",
		"type Unread<_Item> = string;",
		"interface Merged<T> { a: T }",
		"interface Merged<T> { b: any }",
	)
}

// typeNameKinds: what visitTypeNames does with each type syntax kind; `arm:` rows are answered by transformTypeName.
var typeNameKinds = map[ast.Kind]string{
	ast.KindTypeReference:               "arm: transformTypeReference",
	ast.KindExpressionWithTypeArguments: "arm: transformTypeReference, in a heritage clause",
	ast.KindImportType:                  "arm: transformImportType",
	ast.KindTypeQuery:                   "arm: transformTypeQuery",
	ast.KindParameter:                   "arm: transformParameter",
	ast.KindTypeParameter:               "arm: keepName",
	ast.KindIndexedAccessType:           "walked",
	ast.KindParenthesizedType:           "walked",
	ast.KindTypePredicate:               "walked",
	ast.KindFunctionType:                "walked",
	ast.KindConstructorType:             "walked",
	ast.KindTypeLiteral:                 "arm: transformTypeLiteral",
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
	return newTypeCopier(typeChecker, prog.FS, root, newCopyNotes()), sourceFile, root
}

// TestTypedCode_EveryTypeNameKindHasARow: transformTypeName answers exactly the `arm:` rows.
func TestTypedCode_EveryTypeNameKindHasARow(t *testing.T) {
	kinds := []ast.Kind{ast.KindExpressionWithTypeArguments, ast.KindParameter, ast.KindTypeParameter}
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
