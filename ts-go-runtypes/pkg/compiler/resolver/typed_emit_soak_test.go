package resolver_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// soakFactories are the factories whose typed bodies the typed-emit soak found failing tsc strictest, over a type T.
const soakFactories = `import {createJsonEncoderFn, createJsonDecoderFn, createParseFn, createJsonParseFn} from '@mionjs/run-types';
export const encode = createJsonEncoderFn<T>();
export const decode = createJsonDecoderFn<T>();
export const parse = createParseFn<T>();
export const parseStrict = createParseFn<T>(undefined, {checkUnknowns: true});
export const parseUnionKeys = createParseFn<T>(undefined, {checkUnionUnknowns: true});
export const parseCompact = createParseFn<T>(undefined, {strategy: 'compact'});
export const jsonParse = createJsonParseFn<T>();
`

// removeUnknownKeysFactory is the copy whose Map body reads its entries loose.
const removeUnknownKeysFactory = `import {createRemoveUnknownKeysFn} from '@mionjs/run-types';
export const strip = createRemoveUnknownKeysFn<T>();
`

func typedSoakModules(t *testing.T, types string) string {
	t.Helper()
	return typedModulesOf(t, soakFactories+types)
}

func typedModulesOf(t *testing.T, source string) string {
	t.Helper()
	return typedModulesWith(t, source, false)
}

func typedModulesWith(t *testing.T, source string, fixedTuples bool) string {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
		resolverOpts.FixedTuples = fixedTuples
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	return strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
}

var typedLiteral = regexp.MustCompile(`const r\d+:T_\w+=\{[^}]*\}`)

// TestTypedEmitSoak_BrandedMemberCastInTypedLiteral: a parsed `number & {brand}` member lands in a typed literal as its T_<id>.
func TestTypedEmitSoak_BrandedMemberCastInTypedLiteral(t *testing.T) {
	rendered := typedSoakModules(t, `export type Branded = number & {brand: string};
export type T = Map<string, {m: Branded; s: Set<void>}>;
`)
	literals := typedLiteral.FindAllString(rendered, -1)
	if len(literals) == 0 {
		t.Fatalf("no typed object literal rendered:\n%s", rendered)
	}
	for _, literal := range literals {
		if !regexp.MustCompile(`\{m:[\w$.\[\]]+ as T_\w+,`).MatchString(literal) {
			t.Errorf("branded member is not cast to its T_<id>: %s", literal)
		}
	}
}

// TestTypedEmitSoak_BrandedOptionalMemberCast: an optional branded member is written into the typed result as its T_<id>.
func TestTypedEmitSoak_BrandedOptionalMemberCast(t *testing.T) {
	rendered := typedSoakModules(t, `export type Branded = number & {brand: string};
export type T = Map<string, {m?: Branded; s: Set<void>}>;
`)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/entry.ts", Path: tspath.Path("/entry.ts")}, rendered, core.ScriptKindTS)
	casts := 0
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		// `_r` is an encoder's wire result, whose member is no T_<id>.
		if ast.IsAssignmentExpression(node, true) && ast.IsPropertyAccessExpression(node.AsBinaryExpression().Left) {
			target, value := node.AsBinaryExpression().Left, node.AsBinaryExpression().Right
			if target.Name().Text() == "m" && scanner.GetTextOfNode(target.Expression()) != "_r" {
				if ast.IsAsExpression(value) && strings.HasPrefix(scanner.GetTextOfNode(value.Type()), "T_") {
					casts++
				} else {
					t.Errorf("optional branded member written without its cast: %s", scanner.GetTextOfNode(node))
				}
			}
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	if casts == 0 {
		t.Fatalf("no optional branded member write rendered:\n%s", rendered)
	}
}

// TestTypedEmitSoak_NonDataMemberCtxFnParamsTyped: a ctx fn over a wire holding a non-data member reads keys, so its
// parameter is never typed `unknown`.
func TestTypedEmitSoak_NonDataMemberCtxFnParamsTyped(t *testing.T) {
	for name, types := range map[string]string{
		"object":     "export type T = {p1: bigint; p2: Set<SharedArrayBuffer>};\n",
		"set member": "export type T = Set<{m0: 'la' | 'lb'; m1?: Set<ArrayBuffer>}>;\n",
	} {
		t.Run(name, func(t *testing.T) {
			rendered := typedSoakModules(t, types)
			if !strings.Contains(rendered, "const ctxFn0=function(") {
				t.Fatalf("no ctx fn rendered:\n%s", rendered)
			}
			if params := regexp.MustCompile(`function\([^)]*:unknown[^)]*\)`).FindString(rendered); params != "" {
				t.Errorf("ctx fn param typed unknown, its body reads keys: %s", params)
			}
		})
	}
}

// TestTypedEmitSoak_OptionalMemberCtxFnStaysTyped: the caller's narrowing misses a hoisted ctx fn, so it reads with `!`.
func TestTypedEmitSoak_OptionalMemberCtxFnStaysTyped(t *testing.T) {
	for name, tc := range map[string]struct {
		types, read string
		fixedTuples bool
	}{
		"property":           {types: "export type T = {a: boolean; m?: {x: string; d: Date; o?: null}};\n", read: "{x:v.m!.x,d:v.m!.d.toISOString()}"},
		"tuple member":       {types: "export type T = [k0?: {p0?: Set<undefined>[]}];\n", read: "if(v[0]!.p0!==undefined)"},
		"fixed tuple member": {types: "export type T = [k0?: {p0?: Set<undefined>[]}];\n", read: "if(v[0]!.p0!==undefined)", fixedTuples: true},
	} {
		t.Run(name, func(t *testing.T) {
			rendered := typedModulesWith(t, soakFactories+tc.types, tc.fixedTuples)
			ctxFn := regexp.MustCompile(`const ctxFn\d+=function\(v:[^{]+\)\{[^\n]*`).FindString(rendered)
			if ctxFn == "" {
				t.Fatalf("no typed ctx fn rendered:\n%s", rendered)
			}
			if !strings.Contains(ctxFn, tc.read) {
				t.Errorf("ctx fn must read the optional member with `!` (%s):\n%s", tc.read, ctxFn)
			}
		})
	}
}

// TestTypedEmitSoak_NeverTupleMemberCopyIsCast: a loose `any` cannot fill a `never` member, so the copy is cast.
func TestTypedEmitSoak_NeverTupleMemberCopyIsCast(t *testing.T) {
	rendered := typedModulesOf(t, removeUnknownKeysFactory+"export type T = Map<number, [k0: never, k1: string[]]>;\n")
	if !regexp.MustCompile(`\.set\(e0\[0\],\[e0\[1\]\[0\],e0\[1\]\[1\]\.slice\(\)\] as T_\w+\)`).MatchString(rendered) {
		t.Errorf("the copied tuple must be cast to its T_<id>:\n%s", rendered)
	}
}

// TestTypedEmitSoak_RestTupleCopyIsCast: TS reads a rest tuple copy in an object literal as an array, so it is cast.
func TestTypedEmitSoak_RestTupleCopyIsCast(t *testing.T) {
	rendered := typedModulesOf(t, removeUnknownKeysFactory+"export type T = {a: string; p: [k0: Date, ...k1: URL[]]};\n")
	if !regexp.MustCompile(`p:\[[^\n]*\.map\(function\(e\d+:T_\w+\):T_\w+\{return new URL\(e\d+\.href\)\}\)\] as T_\w+`).MatchString(rendered) {
		t.Errorf("the copied rest tuple must be cast to its T_<id>:\n%s", rendered)
	}
}

// TestTypedEmitSoak_RootRestTupleCopyIsNotCast: the root returns `any`, and scriptc refuses a cast to a rest tuple.
func TestTypedEmitSoak_RootRestTupleCopyIsNotCast(t *testing.T) {
	rendered := typedModulesOf(t, removeUnknownKeysFactory+"export type T = [k0: string, ...k1: Date[]];\n")
	if !regexp.MustCompile(`return \[v\[0\],[^\n]*\.map\(function\(e\d+:T_\w+\):T_\w+\{return new Date\(e\d+\.getTime\(\)\)\}\)\]\}`).MatchString(rendered) {
		t.Errorf("the root rest tuple copy must not be cast:\n%s", rendered)
	}
}

// TestTypedEmitSoak_DecodePathsPastInPlaceUnwraps: each throw keeps its wire path though unwraps reuse the same locals.
func TestTypedEmitSoak_DecodePathsPastInPlaceUnwraps(t *testing.T) {
	rendered := typedModulesOf(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
export const decode = createJsonDecoderFn<T>();
export type T = {f: Date | string} | {f: bigint} | Date | string;
`)
	// Date and string collide, so every member is paired, the merged object under `-1`: its paths gain `[1]`. The
	// prop `f` holds that paired union (an array) or a bigint (a string), each read by its JSON kind.
	for _, want := range []string{
		`'number','$[0]',utl.kindOf(dec1))`,
		`utl.invalid('union','$',utl.kindOf(u0))`,
		`utl.invalid('union','$[1].f',utl.kindOf(p0))`,
		`'number','$[1].f[0]',utl.kindOf(dec0))`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

// TestTypedEmitSoak_NullableWireReadIsCast: under scriptc, a record value or a merged-view prop whose wire may be `null` is read with a
// cast, never a `!` scriptc throws on once the value is `null`.
func TestTypedEmitSoak_NullableWireReadIsCast(t *testing.T) {
	resp := scanFilesWithTarget(t, map[string]string{"entry.ts": `import {createRestoreFromJsonFn} from '@mionjs/run-types';
export type MaybeRecord = Record<string, string | undefined>;
export interface MaybeNode {n: number; next: MaybeNode | undefined}
export const record = createRestoreFromJsonFn<MaybeRecord>();
export const node = createRestoreFromJsonFn<MaybeNode>();
`}, constants.TargetScriptc)
	rendered := strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`const el\d+=v\[k\d+\] as W_\w+;`),
		regexp.MustCompile(`const el\d+=obj\d+\.next as W_\w+;`),
	} {
		if !want.MatchString(rendered) {
			t.Errorf("no %s in:\n%s", want, rendered)
		}
	}
	for _, banned := range []string{"v[k0]!", ".next!"} {
		if strings.Contains(rendered, banned) {
			t.Errorf("a nullable wire is read with a non-null assertion (%s):\n%s", banned, rendered)
		}
	}
}
