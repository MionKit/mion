package resolver_test

import (
	"regexp"
	"strings"
	"testing"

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

// typedSoakModules renders the emitMode ts modules of soakFactories over the type declarations in types.
func typedSoakModules(t *testing.T, types string) string {
	t.Helper()
	return typedModulesOf(t, soakFactories+types)
}

func typedModulesOf(t *testing.T, source string) string {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": source}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	return strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
}

var typedLiteral = regexp.MustCompile(`const r\d+: T_\w+ = \{[^}]*\}`)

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

// TestTypedEmitSoak_UnprintableWireCtxFnParamsAny: a ctx fn over a wire type that cannot print takes `any`, like its root.
func TestTypedEmitSoak_UnprintableWireCtxFnParamsAny(t *testing.T) {
	for name, types := range map[string]string{
		"object":     "export type T = {p1: bigint; p2: Set<SharedArrayBuffer>};\n",
		"set member": "export type T = Set<{m0: 'la' | 'lb'; m1?: Set<ArrayBuffer>}>;\n",
	} {
		t.Run(name, func(t *testing.T) {
			rendered := typedSoakModules(t, types)
			if !strings.Contains(rendered, "const ctxFn0 = function(") {
				t.Fatalf("no ctx fn rendered:\n%s", rendered)
			}
			if params := regexp.MustCompile(`function\([^)]*: unknown[^)]*\)`).FindString(rendered); params != "" {
				t.Errorf("ctx fn param typed unknown, its body reads keys: %s", params)
			}
		})
	}
}

// TestTypedEmitSoak_OptionalMemberCtxFnStaysTyped: a ctx fn hoisted under an optional member's guard keeps its typed
// param and reads the member with `!`, since the caller's narrowing does not reach it.
func TestTypedEmitSoak_OptionalMemberCtxFnStaysTyped(t *testing.T) {
	for name, tc := range map[string]struct{ types, read string }{
		"property":     {"export type T = {a: boolean; m?: {x: string; d: Date; o?: null}};\n", "{x:v.m!.x,d:v.m!.d.toISOString()}"},
		"tuple member": {"export type T = [k0?: {p0?: Set<undefined>[]}];\n", "if (v[0]!.p0 !== undefined)"},
	} {
		t.Run(name, func(t *testing.T) {
			rendered := typedSoakModules(t, tc.types)
			ctxFn := regexp.MustCompile(`const ctxFn\d+ = function\(v: T_\w+\)\{[^\n]*`).FindString(rendered)
			if ctxFn == "" {
				t.Fatalf("no typed ctx fn rendered:\n%s", rendered)
			}
			if !strings.Contains(ctxFn, tc.read) {
				t.Errorf("ctx fn must read the optional member with `!` (%s):\n%s", tc.read, ctxFn)
			}
		})
	}
}

// TestTypedEmitSoak_NeverTupleMemberCopyIsCast: a loose body's `any` slot cannot fill a `never` member, so the copied
// tuple literal is cast to its T_<id>.
func TestTypedEmitSoak_NeverTupleMemberCopyIsCast(t *testing.T) {
	rendered := typedModulesOf(t, removeUnknownKeysFactory+"export type T = Map<number, [k0: never, k1: string[]]>;\n")
	if !regexp.MustCompile(`\.set\(e0\[0\],\[e0\[1\]\[0\],e0\[1\]\[1\]\.slice\(\)\] as T_\w+\)`).MatchString(rendered) {
		t.Errorf("the copied tuple must be cast to its T_<id>:\n%s", rendered)
	}
}

// TestTypedEmitSoak_RestTupleCopyIsCast: a copied tuple with a rest spread has no contextual type inside an object
// literal, where TS reads it as an array, so it is cast to its T_<id>.
func TestTypedEmitSoak_RestTupleCopyIsCast(t *testing.T) {
	rendered := typedModulesOf(t, removeUnknownKeysFactory+"export type T = {a: string; p: [k0: Date, ...k1: URL[]]};\n")
	if !regexp.MustCompile(`p:\[[^\n]*\.map\(function\(e\d+: T_\w+\)\{return new URL\(e\d+\.href\)\}\)\] as T_\w+`).MatchString(rendered) {
		t.Errorf("the copied rest tuple must be cast to its T_<id>:\n%s", rendered)
	}
}
