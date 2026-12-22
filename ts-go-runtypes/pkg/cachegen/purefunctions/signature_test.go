package purefunctions

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

const registrars = "import {registerPureFn, registerPureFnFactory} from '@mionjs/run-types/runtime';\n"

// signatureEntry extracts the one registration bound to f in a.ts, which must raise no diagnostic.
func signatureEntry(t *testing.T, files map[string]string) Entry {
	t.Helper()
	files["a.ts"] = registrars + files["a.ts"]
	return typedEntry(t, files, "f")
}

func TestSignatureOf_WritesTheRegisteredFnsType(t *testing.T) {
	for _, tc := range []struct{ name, source, sig string }{
		{"direct", `export const f = registerPureFn((a: string, b?: number): boolean => !!a);`, "(a: string, b?: number) => boolean"},
		{"factory expression body", `export const f = registerPureFnFactory(() => (obj: object): number => 1);`, "(obj: object) => number"},
		{"fn literal", `export const f = registerPureFnFactory(function () { return function _f(a: string): boolean { return !!a; }; });`, "(a: string) => boolean"},
		{"alike returns", `export const f = registerPureFnFactory(() => { if (Math.random()) return (o: object): number => 1; return (o: object): number => 2; });`, "(o: object) => number"},
		{"named declaration", `export const f = registerPureFnFactory(() => { function g<T>(...xs: T[]): T | undefined { return xs[0]; } return g; });`, "<T>(...xs: T[]) => T | undefined"},
		{"predicate", `export const f = registerPureFn((v: unknown): v is string => typeof v === 'string');`, "(v: unknown) => v is string"},
		{"literal kept as written", `export const f = registerPureFn((v: string, pad: '  '): string => v + pad);`, "(v: string, pad: '  ') => string"},
		{"default value is optional", `export const f = registerPureFn((v: string, sep: string = ','): string => v + sep);`, "(v: string, sep?: string) => string"},
		{"default before a required", `export const f = registerPureFn((sep: string = ',', v: string): string => v + sep);`, "(sep: string | undefined, v: string) => string"},
		{"const returned", `export const f = registerPureFnFactory(() => { const g = (a: string): boolean => !!a; return g; });`, "(a: string) => boolean"},
		{"global computed key", `export const f = registerPureFn((o: {[Symbol.iterator](): void}): number => 1);`, "(o: {[Symbol.iterator](): void}) => number"},
		{"globals kept", `export const f = registerPureFn((d: Date, m: Map<string, RegExp>): Array<number> => [d.getTime(), m.size]);`, "(d: Date, m: Map<string, RegExp>) => Array<number>"},
		{"run-types names kept", "import type {PureFnId} from '@mionjs/run-types/runtime';\nexport const f = registerPureFn((id: PureFnId): string => id);", "(id: PureFnId) => string"},
		{"run-types names by real name", "import type {PureFnId as Id} from '@mionjs/run-types/runtime';\nexport const f = registerPureFn((id: Id): string => id);", "(id: PureFnId) => string"},
	} {
		entry := signatureEntry(t, map[string]string{"a.ts": tc.source})
		if entry.Signature == nil || entry.Signature.Sig != tc.sig || len(entry.Signature.Imports) != 0 {
			t.Errorf("%s: %+v", tc.name, entry.Signature)
			continue
		}
		var want []codenode.TypeName
		if strings.HasPrefix(tc.name, "run-types names") {
			want = []codenode.TypeName{codenode.PureFnId}
		}
		if !slices.Equal(entry.Signature.TypeNames, want) {
			t.Errorf("%s: the signature names %v, want %v", tc.name, entry.Signature.TypeNames, want)
		}
	}
}

// Every type a project module exports is read through one alias per module, imported by the file's path.
func TestSignatureOf_ImportsExportedTypes(t *testing.T) {
	entry := signatureEntry(t, map[string]string{
		"a.ts": `import type {Q as Renamed} from './types.ts';
import * as ns from './types.ts';
export interface Params { v: Renamed }
interface Local { a: number }
export {Local as Shared};
export const limits = {max: 3};
export const f = registerPureFn((p: Params, q: ns.Q, l: Local, n: typeof limits): Renamed => p.v + q + l.a + n.max);`,
		"types.ts": `export type Q = string;`,
	})
	signature := entry.Signature
	if signature == nil || len(signature.Imports) != 2 {
		t.Fatalf("signature %+v", signature)
	}
	aliasOf := map[string]string{}
	for _, typeImport := range signature.Imports {
		// The alias key is the virtual spelling, so the alias is the same wherever the module is written.
		if typeImport.Target.Root != importpath.Source || typeImport.Alias != TypeAlias(constants.TypeSourcePrefix+typeImport.Target.Path+"#"+typeImport.Public) {
			t.Errorf("import %+v", typeImport)
		}
		aliasOf[tspath.GetBaseFileName(typeImport.Target.Path)] = typeImport.Alias
	}
	a, types := aliasOf["a.ts"], aliasOf["types.ts"]
	want := "(p: " + a + ".Params, q: " + types + ".Q, l: " + a + ".Shared, n: typeof " + a + ".limits) => " + types + ".Q"
	if signature.Sig != want {
		t.Errorf("sig\n got %s\nwant %s", signature.Sig, want)
	}
	if signature.PublicSig != want {
		t.Errorf("a type with no public entry keeps its alias in the public sig: got %s", signature.PublicSig)
	}
}

// PublicSig reads each type through its public entry's alias; literal text spelling an alias stays as written.
func TestSignatureOf_WritesThePublicSignature(t *testing.T) {
	entry := signatureEntry(t, map[string]string{
		"package.json": `{"name": "@acme/x", "exports": {".": "./types.ts"}}`,
		"types.ts":     "export interface Opts { a: number }\nexport type A = 1;\nexport type B = 2;\nexport type Key = string;\nexport namespace Ns { export type Deep = 1 }\nexport const value = 1;",
		"a.ts": "import type {Opts, A, B, Key, Ns} from './types.ts';\nimport {value} from './types.ts';\n" +
			"export const f = registerPureFn((a: Opts, b: 'T$a.x', c: typeof value, d: Opts[], e: A | B, m: Map<Key, `T$a.${Key}`>, q: {'T$a.Opts': Opts}): Ns.Deep => 1);",
	})
	signature := entry.Signature
	if signature == nil || len(signature.Imports) != 1 || signature.Imports[0].Public != "@acme/x" {
		t.Fatalf("signature %+v", signature)
	}
	written := func(alias string) string {
		return "(a: " + alias + ".Opts, b: 'T$a.x', c: typeof " + alias + ".value, d: " + alias + ".Opts[], e: " + alias + ".A | " + alias + ".B, m: Map<" +
			alias + ".Key, `T$a.${" + alias + ".Key}`>, q: {'T$a.Opts': " + alias + ".Opts}) => " + alias + ".Ns.Deep"
	}
	if want := written(signature.Imports[0].Alias); signature.Sig != want {
		t.Errorf("sig\n got %s\nwant %s", signature.Sig, want)
	}
	if want := written(TypeAlias("@acme/x")); signature.PublicSig != want {
		t.Errorf("public sig\n got %s\nwant %s", signature.PublicSig, want)
	}
}

// What the rule refuses, on registerPureFn and registerPureFnFactory alike.
func TestSignatureOf_RefusesWhatItCannotType(t *testing.T) {
	for _, tc := range []struct{ name, source, code, fragment string }{
		{"no return type", `export const f = registerPureFn((a: string) => a);`, diagnostics.CodePureFnUntypedSignature, "no written return type"},
		{"untyped param", `export const f = registerPureFn(function (a): string { return a; });`, diagnostics.CodePureFnUntypedSignature, "parameter `a`"},
		{"factory untyped", `export const f = registerPureFnFactory(() => (a: string) => a);`, diagnostics.CodePureFnUntypedSignature, "no written return type"},
		{"returns differ", `export const f = registerPureFnFactory(() => { if (Math.random()) return (a: string): string => a; return (a: number): number => a; });`, diagnostics.CodePureFnUntypedSignature, "different signatures"},
		{"bare return", `export const f = registerPureFnFactory(() => { if (Math.random()) return; return (a: string): string => a; });`, diagnostics.CodePureFnUntypedSignature, "returns no function"},
		{"not a fn", `export const f = registerPureFnFactory(() => { const g = (a: string): string => a; return [g][0]; });`, diagnostics.CodePureFnUntypedSignature, "other than a function"},
		{"factory type", `export const f = registerPureFnFactory(() => { interface P { a: number } return (p: P): number => p.a; });`, diagnostics.CodePureFnSignatureTypeNotExported, "inside the pure function"},
		{"unexported", `interface P { a: number } export const f = registerPureFn((p: P): number => p.a);`, diagnostics.CodePureFnSignatureTypeNotExported, "does not export it"},
		{"namespace member", `export namespace N { export interface P { a: number } } export const f = registerPureFn((p: N.P): number => p.a);`, "", ""},
		{"import type", `export const f = registerPureFn((p: import('./types.ts').Q): string => p);`, diagnostics.CodePureFnSignatureTypeNotExported, "`import()` type"},
		{"module computed key", `export const k = 'a'; export const f = registerPureFn((o: {[k]: number}): number => 1);`, diagnostics.CodePureFnSignatureTypeNotExported, "computed key"},
		{"let returned", `export const f = registerPureFnFactory(() => { let g = (a: string): string => a; return g; });`, diagnostics.CodePureFnUntypedSignature, "other than a function"},
	} {
		entries, diags := extractFromOverlay(t, map[string]string{"a.ts": registrars + tc.source, "types.ts": `export type Q = string;`})
		if tc.code == "" {
			if len(diags) != 0 || len(entries) != 1 || entries[0].Signature == nil {
				t.Errorf("%s: %+v %+v", tc.name, diags, entries)
			}
			continue
		}
		if len(diags) != 1 || diags[0].Code != tc.code || !strings.Contains(strings.Join(diags[0].Args, " "), tc.fragment) {
			t.Errorf("%s: %+v", tc.name, diags)
		}
		if len(entries) == 1 && entries[0].Signature != nil {
			t.Errorf("%s: kept a signature", tc.name)
		}
	}
}

// A wrapper's pure fn takes its type from the wrapper's own parameter: no written types needed, none reported.
func TestSignatureOf_WrapperIsExempt(t *testing.T) {
	entries, diags := extractFromOverlay(t, map[string]string{"a.ts": `
import type {InjectPureFnId, PureFunction} from '@mionjs/run-types';
import {registerPureFn} from '@mionjs/run-types/runtime';
export function mapWith<F extends (v: number) => number>(fn: PureFunction<F>, id?: InjectPureFnId<F>): string {
  return registerPureFn(fn, id);
}
export const f = mapWith((v) => v + 1);`})
	if len(diags) != 0 || len(entries) != 1 || entries[0].Signature != nil {
		t.Errorf("entries %+v diags %+v", entries, diags)
	}
}

// A JS file has no type syntax, so its pure fn registers untyped with no diagnostic.
func TestSignatureOf_JSFileIsExempt(t *testing.T) {
	entries, diags := extractFromOverlay(t, map[string]string{"a.js": `
import {registerPureFn} from '@mionjs/run-types/runtime';
export const f = registerPureFn((v) => v + 1);`})
	if len(diags) != 0 || len(entries) != 1 || entries[0].Signature != nil {
		t.Errorf("entries %+v diags %+v", entries, diags)
	}
}

// The signature is typed-only text: the key and the JS code slot stay as without it.
func TestCollectEntries_TypedSignatureKeepsIdAndCode(t *testing.T) {
	entry := signatureEntry(t, map[string]string{"a.ts": `export interface Params { version: string }
export const f = registerPureFnFactory(function () {
  return function _isV(value: string, params: Params): boolean { return value === params.version; };
});`})
	typed := CollectEntries([]Entry{entry}, constants.EmitTS)[entry.Key()]
	both := CollectEntries([]Entry{entry}, constants.EmitBoth)[entry.Key()]
	if typed.TypedPureFn != entry.Signature || both.TypedPureFn != nil {
		t.Fatalf("typed pure fn %+v / %+v", typed.TypedPureFn, both.TypedPureFn)
	}
	if typed.Key != both.Key || typed.Args[2] != jsquote.Single(entry.Code) || both.Args[2] != typed.Args[2] {
		t.Errorf("key or code slot moved: %q / %q", typed.Args[2], both.Args[2])
	}
	modules, err := entrymodules.RenderGrouped(entrymodules.Graph{typed.Key: typed}, nil, true, importpath.VirtualModules)
	if err != nil {
		t.Fatal(err)
	}
	module := modules[entrymodules.ModuleName(typed.Key, entrymodules.KindPureFn)]
	typeImport := entry.Signature.Imports[0]
	binding := entrymodules.PureFnBinding(entry.ID)
	if !strings.Contains(module, "import type * as "+typeImport.Alias+" from '"+constants.TypeSourcePrefix+typeImport.Target.Path+"';\n") ||
		!strings.Contains(module, "export type "+binding+" = (value: string, params: "+typeImport.Alias+".Params) => boolean;\nexport const "+binding+": PureFnEntry={") {
		t.Errorf("module:\n%s", module)
	}
	// On disk the same alias imports the source relative to the module's own directory.
	rootDir := filepath.Join(filepath.Dir(typeImport.Target.Path), ".mion", "types")
	onDisk, err := entrymodules.RenderGrouped(entrymodules.Graph{typed.Key: typed}, nil, true, importpath.OnDisk(rootDir, ".ts"))
	if err != nil {
		t.Fatal(err)
	}
	moduleName := entrymodules.ModuleName(typed.Key, entrymodules.KindPureFn)
	rel, _ := filepath.Rel(filepath.Dir(filepath.Join(rootDir, moduleName)), typeImport.Target.Path)
	onDiskLine := "import type * as " + typeImport.Alias + " from '" + importpath.EnsureDotPrefix(filepath.ToSlash(rel)) + "';\n"
	if !strings.Contains(onDisk[moduleName], onDiskLine) || strings.Contains(onDisk[moduleName], constants.TypeSourcePrefix) {
		t.Errorf("on disk:\n%s\nvirtual:\n%s", onDisk[moduleName], module)
	}
}

// A package's type is imported by the public entry that re-exports it; a served package's files never by path.
func TestPublicSpecifier_FollowsReexports(t *testing.T) {
	prog, _, _ := overlayProgram(t, map[string]string{
		"node_modules/@acme/types/package.json": `{"name": "@acme/types", "exports": {".": {"source": "./src/index.ts", "default": "./dist/index.js"},
  "./extra": {"types": {"scriptc": "./src/extra.ts", "default": "./dist/extra.d.ts"}}, "./*": "./src/*.ts"}}`,
		"node_modules/@acme/types/src/index.ts":  "export * from './p.ts';\nexport {Inner as Outer} from './inner.js';",
		"node_modules/@acme/types/src/p.ts":      "export interface P { a: number }",
		"node_modules/@acme/types/src/inner.ts":  "export interface Inner { a: number }",
		"node_modules/@acme/types/src/extra.ts":  "export interface E { a: number }",
		"node_modules/@acme/types/src/hidden.ts": "export interface H { a: number }",
		"node_modules/@acme/dts/package.json":    `{"name": "@acme/dts", "exports": {"types": "./dist/index.d.ts", "default": "./dist/index.js"}}`,
		"node_modules/@acme/dts/dist/index.d.ts": "import type {L as Local} from './l.js';\nexport type {Local as L};\nexport * from './m.js';",
		"node_modules/@acme/dts/dist/l.d.ts":     "export interface L { a: number }",
		"node_modules/@acme/dts/dist/m.d.ts":     "export interface M { a: number }",
		"main.ts":                                "export {};",
	})
	ctx := newResolveCtx(nil, marker.Options{FS: prog.FS, Cwd: prog.Cwd}, false)
	pkg := tspath.CombinePaths(prog.Cwd, "node_modules/@acme/types/src")
	for _, tc := range []struct{ file, name, want string }{
		{"p.ts", "P", "@acme/types"},
		{"inner.ts", "Inner", ""},
		{"inner.ts", "Other", ""},
		{"extra.ts", "E", "@acme/types/extra"},
		{"extra.ts", "", "@acme/types/extra"},
		{"hidden.ts", "H", ""},
		{"../../dts/dist/l.d.ts", "L", "@acme/dts"},
		{"../../dts/dist/m.d.ts", "M", "@acme/dts"},
	} {
		if got := ctx.publicSpecifier(tspath.ResolvePath(pkg, tc.file), tc.name); got != tc.want {
			t.Errorf("%s#%s: got %q, want %q", tc.file, tc.name, got, tc.want)
		}
	}
	if ctx.isProjectFile(tspath.CombinePaths(pkg, "p.ts")) || !ctx.isProjectFile(tspath.CombinePaths(prog.Cwd, "main.ts")) {
		t.Error("project files")
	}
	ctx.served = true
	if ctx.isProjectFile(tspath.CombinePaths(prog.Cwd, "main.ts")) {
		t.Error("a served package's file is a project file")
	}
}

// A file outside the project with no public entry (a monorepo's shared file) is imported by path; a package's never.
func TestSignatureAlias_SharedSourceByPath(t *testing.T) {
	prog, _, _ := overlayProgram(t, map[string]string{
		"app/package.json":                  `{"name": "app"}`,
		"app/main.ts":                       "export {};",
		"shared/t.ts":                       "export interface T { a: number }",
		"node_modules/@acme/x/package.json": `{"name": "@acme/x", "exports": {".": "./index.ts"}}`,
		"node_modules/@acme/x/hidden.ts":    "export interface H { a: number }",
	})
	reader := &signatureReader{ctx: newResolveCtx(nil, marker.Options{FS: prog.FS, Cwd: tspath.CombinePaths(prog.Cwd, "app")}, false), aliases: map[string]bool{}}
	shared := tspath.CombinePaths(prog.Cwd, "shared/t.ts")
	if alias, failure := reader.alias(nil, "T", shared, "T"); failure != nil || len(reader.imports) != 1 ||
		reader.imports[0].Target != importpath.SourceFile(shared) || reader.imports[0].Alias != alias {
		t.Errorf("shared file: %q %+v %+v", alias, failure, reader.imports)
	}
	if _, failure := reader.alias(nil, "H", tspath.CombinePaths(prog.Cwd, "node_modules/@acme/x/hidden.ts"), "H"); failure == nil {
		t.Error("a package file with no public entry got an alias")
	}
}

// signatureTypeKinds: every type node kind plus a type literal's computed key; readTypeName answers the `arm:` rows.
var signatureTypeKinds = map[ast.Kind]string{
	ast.KindTypeReference:           "arm: a named type",
	ast.KindTypeQuery:               "arm: a value's type",
	ast.KindImportType:              "arm: refused, its specifier is relative to the source",
	ast.KindComputedPropertyName:    "arm: refused when its key comes from a module",
	ast.KindTypePredicate:           "walk",
	ast.KindFunctionType:            "walk",
	ast.KindConstructorType:         "walk",
	ast.KindTypeLiteral:             "walk",
	ast.KindArrayType:               "walk",
	ast.KindTupleType:               "walk",
	ast.KindOptionalType:            "walk",
	ast.KindRestType:                "walk",
	ast.KindUnionType:               "walk",
	ast.KindIntersectionType:        "walk",
	ast.KindConditionalType:         "walk",
	ast.KindInferType:               "walk",
	ast.KindParenthesizedType:       "walk",
	ast.KindThisType:                "walk",
	ast.KindTypeOperator:            "walk",
	ast.KindIndexedAccessType:       "walk",
	ast.KindMappedType:              "walk",
	ast.KindLiteralType:             "walk",
	ast.KindNamedTupleMember:        "walk",
	ast.KindTemplateLiteralType:     "walk",
	ast.KindTemplateLiteralTypeSpan: "walk",
}

const signatureTypeKindsSample = `export interface P { a: number }
export const v = 1;
export const f = registerPureFn(<T extends string>(
  a: P, b: typeof v, c: import('./types.ts').Q, d: string[], e: [x: number, y?: string, ...z: boolean[]], g: T | null,
  h: T & {}, i: (k: number) => void, j: new () => object, l: {m(): this; readonly [k: string]: unknown}, n: P['a'],
  o: keyof P, p: T extends (infer U)[] ? U : 2, q: {[K in keyof P]-?: P[K]}, r: ` + "`a${string}`" + `, s: (number),
  t: [number?, ...string[]], u: {[v]: number}, y: abstract new () => object, aa: 'lit', cc: P | undefined
): v is T => true);
`

func TestSignatureOf_EveryTypeNameKindHasARow(t *testing.T) {
	for kind := ast.KindFirstTypeNode; kind <= ast.KindLastTypeNode; kind++ {
		if _, ok := signatureTypeKinds[kind]; !ok {
			t.Errorf("type node kind %v has no row in signatureTypeKinds", kind)
		}
	}
	prog, typeChecker, _ := overlayProgram(t, map[string]string{"a.ts": registrars + signatureTypeKindsSample, "types.ts": "export type Q = string;"})
	reader := &signatureReader{ctx: newResolveCtx(typeChecker, marker.WithDefaults(marker.Options{FS: prog.FS}), false), aliases: map[string]bool{}}
	var fn *ast.Node
	seen := map[ast.Kind]bool{}
	var walk ast.Visitor
	walk = func(node *ast.Node) bool {
		if node.Kind == ast.KindArrowFunction && fn == nil {
			fn, reader.factory = node, node
		}
		if row, ok := signatureTypeKinds[node.Kind]; ok && fn != nil {
			seen[node.Kind] = true
			var ranges []textRange
			failure := reader.readTypeName(fn, node, &ranges)
			arm := strings.HasPrefix(row, "arm:")
			if answered := failure != nil || len(ranges) > 0; answered != arm && !(arm && node.Kind == ast.KindTypeReference && isTypeParamRef(node)) {
				t.Errorf("kind %v: readTypeName answered %v, its row says arm %v", node.Kind, answered, arm)
			}
		}
		node.ForEachChild(walk)
		return false
	}
	prog.SourceFile(tspath.CombinePaths(prog.Cwd, "a.ts")).AsNode().ForEachChild(walk)
	for kind := range signatureTypeKinds {
		if !seen[kind] {
			t.Errorf("kind %v has a row but the sample never writes one", kind)
		}
	}
}

// isTypeParamRef: a reference to the sample's own T or K, which the arm keeps as written.
func isTypeParamRef(node *ast.Node) bool {
	name := node.AsTypeReferenceNode().TypeName
	return name.Kind == ast.KindIdentifier && (name.Text() == "T" || name.Text() == "K" || name.Text() == "U")
}

var returnKinds = map[ast.Kind]int{
	ast.KindReturnStatement:     armReturn,
	ast.KindFunctionDeclaration: armNested,
	ast.KindFunctionExpression:  armNested,
	ast.KindArrowFunction:       armNested,
	ast.KindMethodDeclaration:   armNested,
	ast.KindGetAccessor:         armNested,
	ast.KindSetAccessor:         armNested,
	ast.KindConstructor:         armNested,
	ast.KindClassDeclaration:    armNested,
	ast.KindClassExpression:     armNested,
}

const returnKindsSample = `function sample() {
  function inner() { return 1; }
  const expr = function () { return 2; }; const arrow = () => 3;
  class C { constructor() {} method() { return 4; } get a() { return 5; } set a(v: number) {} }
  const K = class {};
  if (expr) { return arrow; }
  return [inner, C, K];
}`

// TestSignatureOf_EveryReturnKindHasARow: returnArm stops at every fn or class, whose returns are its own.
func TestSignatureOf_EveryReturnKindHasARow(t *testing.T) {
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/sample.ts", Path: tspath.Path("/sample.ts")}, returnKindsSample, core.ScriptKindTS)
	seen := map[ast.Kind]bool{}
	var walk ast.Visitor
	walk = func(node *ast.Node) bool {
		want, ok := returnKinds[node.Kind]
		if !ok && (ast.IsFunctionLike(node) || ast.IsClassLike(node)) {
			t.Errorf("kind %v holds returns of its own and has no row in returnKinds", node.Kind)
		}
		if !ok {
			want = armWalk
		}
		seen[node.Kind] = ok
		if got := returnArm(node); got != want {
			t.Errorf("kind %v: returnArm %d, want %d", node.Kind, got, want)
		}
		node.ForEachChild(walk)
		return false
	}
	sourceFile.AsNode().ForEachChild(walk)
	for kind := range returnKinds {
		if !seen[kind] {
			t.Errorf("kind %v has a row but returnKindsSample never writes one", kind)
		}
	}
	if got := len(returnedFns(sourceFile.Statements.Nodes[0].Body())); got != 2 {
		t.Errorf("returnedFns found %d returns, want the sample's own 2", got)
	}
}
