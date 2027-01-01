package resolver_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// overrideDTS declares the markers + a single overrideX twin (overrideValidate)
// plus getRunTypeId, enough to exercise the type-id fold end to end.
const overrideDTS = `declare module '@mionjs/run-types' {
  export type InjectRunTypeId<T> = string & {readonly __rtInjectRunTypeIdBrand?: T};
  export type InjectTypeFnArgs<T, Fn extends string> = string & {readonly __rtInjectTypeFnArgsBrand?: T; readonly __rtInjectTypeFnArgsFn?: Fn};
  export type PureFunction<F> = F & {readonly __rtPureFunctionBrand?: never};
  export function getRunTypeId<T>(value?: T, id?: InjectRunTypeId<T>): InjectRunTypeId<T>;
  export function createValidateFn<T>(val?: T, id?: InjectTypeFnArgs<T, 'validate'>): (v: unknown) => boolean;
  export function createJsonEncoderFn<T>(val?: T, id?: InjectTypeFnArgs<T, 'jsonEncoder'>): (v: unknown) => string | undefined;
  export function overrideValidate<T>(fn: PureFunction<(v: unknown) => boolean>, id?: InjectTypeFnArgs<T, 'validate'>): void;
  export function overrideJsonEncoder<T>(fn: PureFunction<(v: unknown) => string>, id?: InjectTypeFnArgs<T, 'jsonEncoder'>): void;
}
`

// idByKind scans call.ts, dumps, and returns the wire id of the first node with
// the given kind (and that node, for further assertions).
func idByKind(t *testing.T, files map[string]string, kind reflection.ReflectionKind) (string, *reflection.RunType) {
	t.Helper()
	r := setupInline(t, files)
	if resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}}); resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	for _, node := range r.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
		if node.Kind == kind {
			return node.ID, node
		}
	}
	t.Fatalf("no node of kind %d in dump", kind)
	return "", nil
}

// TestOverride_FoldsTypeIDAndPropagates is the core idempotency guarantee: an
// overrideRedirectRE matches an override redirect body: `utl.usePureFn('<id>')`,
// with the quotes escaped when the body rides the entry as a code STRING. The id
// is a location, so the `#` separator is what identifies it.
var overrideRedirectRE = regexp.MustCompile(`usePureFn\(\\?'[^']*:[^']+\\?'\)`)

// overrideValidate<string> shifts string's structural id (folds the cfn body
// hash) AND every containing type's id (propagation), so no cache key is ever
// reused with a different body across the override / no-override builds.
func TestOverride_FoldsTypeIDAndPropagates(t *testing.T) {
	without := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<string>();
getRunTypeId<{a: number; b: string}>();
`,
	}
	with := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {getRunTypeId, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
getRunTypeId<string>();
getRunTypeId<{a: number; b: string}>();
`,
	}

	plainString, _ := idByKind(t, without, reflection.KindString)
	overriddenString, stringNode := idByKind(t, with, reflection.KindString)
	if plainString == overriddenString {
		t.Fatalf("override did not shift string's id: both %q", overriddenString)
	}
	// Keyed by the operation NAME, never the marker token, so the public vocabulary
	// can move without shifting an overridden type's id.
	if stringNode.Overrides["validate"] == "" {
		t.Fatalf("overridden string node missing Overrides[validate]: %+v", stringNode.Overrides)
	}

	plainStruct, _ := idByKind(t, without, reflection.KindObjectLiteral)
	overriddenStruct, _ := idByKind(t, with, reflection.KindObjectLiteral)
	if plainStruct == overriddenStruct {
		t.Fatalf("override did not propagate to the containing struct: both %q", overriddenStruct)
	}
}

// An override is filed and looked up by the type mion reads the written one as.
func TestOverride_ReachesATypeReadAsAnother(t *testing.T) {
	header := "import {getRunTypeId, overrideValidate} from '@mionjs/run-types';\ntype Id = `id-${string}` & {readonly __brand: 'Id'};\n"
	for typeText, twin := range map[string]string{"Partial<Id>": "Id", "`x-${Id}`": "`x-id-${string}`"} {
		for shape, call := range map[string]string{
			"static": "getRunTypeId<" + twin + ">();\n",
			"value":  "declare const value: " + twin + ";\ngetRunTypeId(value);\n",
		} {
			override := "overrideValidate<" + typeText + ">((v) => typeof v === 'string');\n"
			_, node := idByKind(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": header + override + call}, reflection.KindTemplateLiteral)
			if node.Overrides["validate"] == "" {
				t.Errorf("%s (%s): the override on %s is lost", twin, shape, typeText)
			}
		}
	}
}

// TestOverride_EmitsRedirectAndCfnModule proves the override is functional: a
// createValidateFn over a struct whose `string` field is overridden emits a
// validate redirect that calls the override body (utl.usePureFn('<id>')) for that field,
// and the cfn module carries the user's body — propagation through the emitter.
func TestOverride_EmitsRedirectAndCfnModule(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
export const isObj = createValidateFn<{a: number; b: string}>();
`,
	}
	r := setupInline(t, files)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	validateSources := familyEntrySources(resp, "validate")
	if !overrideRedirectRE.MatchString(validateSources) {
		t.Fatalf("validate family missing cfn redirect:\n%s", validateSources)
	}
	all := allEntrySources(resp)
	// The override body rides the cfn pure-fn module. In the default (code) emit
	// mode it ships as the pure-fn `code` STRING, whose single quotes are escaped
	// (`\'string\'`); match on the escaping-neutral prefix so this holds in every
	// emit mode (the same prefix appears in the functions-mode live literal too).
	if !strings.Contains(all, "return (v) => typeof v === ") {
		t.Fatalf("cfn module missing the override body:\n%s", all)
	}
}

// TestOverride_JsonEncoderComposite proves the headline use case: a hand-tuned
// JSON encoder replaces the composite entry with a cfn redirect.
func TestOverride_JsonEncoderComposite(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
overrideJsonEncoder<{id: number}>((v) => '{"id":' + (v as {id: number}).id + '}');
export const enc = createJsonEncoderFn<{id: number}>();
`,
	}
	r := setupInline(t, files)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	all := allEntrySources(resp)
	if !overrideRedirectRE.MatchString(all) {
		t.Fatalf("json encoder composite missing cfn redirect:\n%s", all)
	}
	// Override body rides the cfn pure-fn module as the `code` string (default
	// emit mode); its surrounding single quotes are escaped in the code slot, so
	// match the JSON prefix itself — present in every emit mode.
	if !strings.Contains(all, `{"id":`) {
		t.Fatalf("cfn module missing the override body:\n%s", all)
	}
	// The composite redirect references no primitives, so the structural
	// prepareForJsonClone (clone's primitive) is pruned for the overridden type.
	if hasFamilyEntry(resp, "prepareForJsonClone") {
		t.Fatalf("overridden json encoder must prune its primitives, but pjs entries were emitted:\n%s", familyEntrySources(resp, "prepareForJsonClone"))
	}
}

// TestOverride_DuplicateConflictEmitsOverrideDuplicate — there can be only one override per
// (type, function): a second one is a hard error, REGARDLESS of body (different
// OR identical). A single override does not trip it.
func TestOverride_DuplicateConflictEmitsOverrideDuplicate(t *testing.T) {
	hasOverrideDuplicate := func(src string) bool {
		r := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": src})
		resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
		if resp.Error != "" {
			t.Fatalf("scanFiles: %s", resp.Error)
		}
		for _, d := range resp.Diagnostics {
			if d.Code == diagnostics.CodeDuplicateOverride {
				return true
			}
		}
		return false
	}

	// Different bodies → error.
	if !hasOverrideDuplicate(`import {overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
overrideValidate<string>((v) => v !== null);
`) {
		t.Fatalf("expected override-duplicate for two different-body overrides")
	}
	// Identical bodies → STILL an error (strict: one override per type+function).
	if !hasOverrideDuplicate(`import {overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
overrideValidate<string>((v) => typeof v === 'string');
`) {
		t.Fatalf("expected override-duplicate for two same-body overrides (strict one-per-type rule)")
	}
	// A single override → no error.
	if hasOverrideDuplicate(`import {overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
`) {
		t.Fatalf("a single override must not emit override-duplicate")
	}
}

// TestOverride_NestedFixpoint — an override on a type that structurally CONTAINS
// another overridden type must still apply. `{x: string}` is validate-overridden
// while `string` is independently jsonEncoder-overridden; the struct's id folds
// string's override (global fold), so its validate-override base key only matches
// the main-pass folded key after the fixpoint. Single-pass base keys would miss it.
func TestOverride_NestedFixpoint(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createValidateFn, overrideValidate, overrideJsonEncoder} from '@mionjs/run-types';
overrideJsonEncoder<string>((v) => '"x"');
overrideValidate<{x: string}>((v) => true);
export const isObj = createValidateFn<{x: string}>();
`,
	}
	r := setupInline(t, files)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	// The struct's validate entry must be a cfn redirect (the override resolved
	// despite `string` being independently overridden inside it).
	if !strings.Contains(familyEntrySources(resp, "validate"), "usePureFn(") {
		t.Fatalf("nested override did not apply: struct validate is not a redirect:\n%s", familyEntrySources(resp, "validate"))
	}
}

// TestOverride_NullsArgOnTransform — OpTransform nulls the override's inline
// pure-fn arg (its body lives only in the cfn module) and injects the redirect
// tuple at the id slot. A `null` arg is then a quiet no-op on re-scan.
func TestOverride_NullsArgOnTransform(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
export const isString = createValidateFn<string>();
`,
	}
	r := setupInline(t, files)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("transform: %s", resp.Error)
	}
	out := resp.Transformed["call.ts"].Code
	if strings.Contains(out, "typeof v === 'string'") {
		t.Fatalf("override arg not nulled, body still inline in rewritten source:\n%s", out)
	}
	if !strings.Contains(out, "overrideValidate") || !strings.Contains(out, "(null,") {
		t.Fatalf("expected overrideValidate(null, <tuple>):\n%s", out)
	}

	// A pre-nulled call (simulating a re-scan of rewritten source) registers no
	// override — CheckLiteralFunction returns Ok=false on a null arg.
	r2 := setupInline(t, map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {overrideValidate} from '@mionjs/run-types';
overrideValidate<string>(null);
`,
	})
	resp2 := r2.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	for _, d := range resp2.Diagnostics {
		if d.Code == diagnostics.CodeOverrideValidateCrossFamily {
			t.Fatalf("a null override arg must register no override (got override-validate-affects-json)")
		}
	}
}

// TestOverride_ValidateEmitsOverrideValidateAffectsJson — overriding validate warns about its
// cross-family reach (decoders); overriding a non-shared family does not, and
// the happy path never trips the override-function-not-built missing-cfn assert.
func TestOverride_ValidateEmitsOverrideValidateAffectsJson(t *testing.T) {
	codes := func(files map[string]string) map[string]int {
		r := setupInline(t, files)
		resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
		if resp.Error != "" {
			t.Fatalf("scanFiles: %s", resp.Error)
		}
		out := map[string]int{}
		for _, d := range resp.Diagnostics {
			out[d.Code]++
		}
		return out
	}

	valCodes := codes(map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
export const isString = createValidateFn<string>();
`,
	})
	if valCodes[diagnostics.CodeOverrideValidateCrossFamily] == 0 {
		t.Fatalf("expected override-validate-affects-json for a validate override, got %+v", valCodes)
	}
	if valCodes[diagnostics.CodeOverrideMissingCfn] != 0 {
		t.Fatalf("happy path tripped override-function-not-built: %+v", valCodes)
	}

	jsonCodes := codes(map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
overrideJsonEncoder<{id: number}>((v) => '{"id":' + (v as {id: number}).id + '}');
export const enc = createJsonEncoderFn<{id: number}>();
`,
	})
	if jsonCodes[diagnostics.CodeOverrideValidateCrossFamily] != 0 {
		t.Fatalf("override-validate-affects-json should fire only for validate overrides, got %+v", jsonCodes)
	}
	if jsonCodes[diagnostics.CodeOverrideMissingCfn] != 0 {
		t.Fatalf("json happy path tripped override-function-not-built: %+v", jsonCodes)
	}
}

// TestOverride_RecursiveFieldOverride — overriding a type used INSIDE a recursive
// type propagates through the cycle: `Node`'s id folds the `string` override (so
// it differs from the un-overridden Node and is stable across scans), the walk
// terminates, and the recursive validator references the `string` cfn redirect at
// the `tag` field while keeping normal cycle handling on `next: Node`.
func TestOverride_RecursiveFieldOverride(t *testing.T) {
	const recursiveSrc = `type Node = {tag: string; next: Node | null};
`
	without := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": recursiveSrc + `import {createValidateFn} from '@mionjs/run-types';
export const isNode = createValidateFn<Node>();
`,
	}
	with := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": recursiveSrc + `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
export const isNode = createValidateFn<Node>();
`,
	}

	plainNode, _ := idByKind(t, without, reflection.KindObjectLiteral)
	overriddenNode, _ := idByKind(t, with, reflection.KindObjectLiteral)
	if plainNode == overriddenNode {
		t.Fatalf("override did not propagate through the recursive Node: both ids %q", overriddenNode)
	}

	// Idempotency: a second scan of the same source yields the same Node id.
	again, _ := idByKind(t, with, reflection.KindObjectLiteral)
	if again != overriddenNode {
		t.Fatalf("recursive override id not stable across scans: %q vs %q", overriddenNode, again)
	}

	// The recursive validator references the string cfn redirect at `tag`.
	r := setupInline(t, with)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if !strings.Contains(familyEntrySources(resp, "validate"), "usePureFn(") {
		t.Fatalf("recursive Node validator missing the string cfn redirect:\n%s", familyEntrySources(resp, "validate"))
	}
}

// TestOverride_RecursiveTypeItselfOverride — overriding the recursive type itself
// makes its whole entry a cfn redirect; BaseStructuralKey must resolve through the
// cycle without looping and fold a deterministic id, with no spurious override-function-not-built.
func TestOverride_RecursiveTypeItselfOverride(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `type Node = {tag: string; next: Node | null};
import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<Node>((v) => typeof v === 'object' && v !== null);
export const isNode = createValidateFn<Node>();
`,
	}
	r := setupInline(t, files)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	validateSources := familyEntrySources(resp, "validate")
	if !overrideRedirectRE.MatchString(validateSources) {
		t.Fatalf("recursive-type override is not a redirect:\n%s", validateSources)
	}
	for _, d := range resp.Diagnostics {
		if d.Code == diagnostics.CodeOverrideMissingCfn {
			t.Fatalf("recursive override tripped override-function-not-built (missing cfn): %+v", resp.Diagnostics)
		}
	}
}

// TestOverride_BothTypesOfACycle: each of two types that refer to each other keeps its override, in either order.
func TestOverride_BothTypesOfACycle(t *testing.T) {
	overrideA := "overrideValidate<A>((v) => 'isA' in (v as object));\n"
	overrideB := "overrideValidate<B>((v) => 'isB' in (v as object));\n"
	var ids [][]string
	for _, order := range []string{overrideA + overrideB, overrideB + overrideA} {
		r := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
interface A {tag: string; self?: A; b: B}
interface B {n: number; a: A}
` + order + `export const isA = createValidateFn<A>();
export const isB = createValidateFn<B>();
`})
		resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
		if resp.Error != "" {
			t.Fatalf("scanFiles: %s", resp.Error)
		}
		sources := familyEntrySources(resp, "validate")
		if redirects := len(overrideRedirectRE.FindAllString(sources, -1)); redirects != 2 {
			t.Errorf("want a redirect for A and for B, got %d:\n%s", redirects, sources)
		}
		ids = append(ids, []string{resp.Sites[len(resp.Sites)-2].ID, resp.Sites[len(resp.Sites)-1].ID})
	}
	if !slices.Equal(ids[0], ids[1]) {
		t.Errorf("the order of the overrides changed the ids: %v", ids)
	}
}

const leastNumber = "type Least = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: 3}};\n" +
	"type Most = number & {__rtFormatName?: 'number'; __rtFormatParams?: {max: 5}};\n" +
	"type Between = number & {__rtFormatName?: 'number'; __rtFormatParams?: {min: 3; max: 5}};\n"

// overridePositions hold the overridden type behind a `?`, in a merged tuple or as a copy of it.
var overridePositions = []struct {
	name, source, overridden, typeName string
	kind                               reflection.ReflectionKind // of the node that holds the overridden type
}{
	{"property", "", "string | null", "{x?: string | null}", reflection.KindPropertySignature},
	{"whole boolean", "", "boolean | null", "{x?: boolean | null}", reflection.KindPropertySignature},
	{"union holding void", "", "string | void", "{x?: string | void}", reflection.KindPropertySignature},
	{"parameter", "", "string | null", "(a?: string | null) => void", reflection.KindParameter},
	{"tuple slot", "", "string | null", "[(string | null)?]", reflection.KindTupleMember},
	{"merged slot", "", "string | null", "[unknown?] & (string | null)[]", reflection.KindTupleMember},
	{"folded slot", leastNumber, "Between", "[Least] & [Most]", reflection.KindTupleMember},
	{"folded union slot", leastNumber, "Between | string", "[Least | string] & [(Most | string)?]", reflection.KindTupleMember},
	{"property of a cycle", "interface A {next?: A | null}\n", "A | null", "A", reflection.KindPropertySignature},
	{"parameter of a cycle", "interface A {run: (a?: A | null) => void}\n", "A | null", "A", reflection.KindParameter},
	{"tuple slot of a cycle", "interface A {next: [(A | null)?]}\n", "A | null", "A", reflection.KindTupleMember},
	{"copy that refers to the original", "interface A {n: A; m: A}\ninterface B {n: B; m: A}\n", "A", "B[]", reflection.KindArray},
	{"folded slot of a cycle", leastNumber + "interface A {t: [A | Least] & [A | Most]}\n", "A | Between", "A", reflection.KindTupleMember},
}

func requireOverrideAt(t *testing.T, call func(typeName string) string) {
	for _, position := range overridePositions {
		t.Run(position.name, func(t *testing.T) {
			session := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": position.source +
				"import {getRunTypeId, overrideValidate} from '@mionjs/run-types';\n" +
				"overrideValidate<" + position.overridden + ">((v) => v !== 'no');\n" + call(position.typeName)})
			if resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}}); resp.Error != "" {
				t.Fatalf("scanFiles: %s", resp.Error)
			}
			nodes := map[string]*reflection.RunType{}
			for _, node := range session.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
				nodes[node.ID] = node
			}
			holders := 0
			for _, node := range nodes {
				if node.Kind != position.kind {
					continue
				}
				holders++
				if nodes[node.Child.ID].Overrides["validate"] == "" {
					t.Errorf("%s holds a type without the override: %+v", node.Name, nodes[node.Child.ID])
				}
			}
			if holders != 1 {
				t.Errorf("want one node holding %s, got %d", position.overridden, holders)
			}
		})
	}
}

func TestOverride_AppliesToEveryPosition(t *testing.T) {
	requireOverrideAt(t, func(typeName string) string { return "getRunTypeId<" + typeName + ">();\n" })
}

func TestOverride_AppliesToEveryPosition_Reflection(t *testing.T) {
	requireOverrideAt(t, func(typeName string) string { return "getRunTypeId(null as unknown as " + typeName + ");\n" })
}

// requireBooleanOverride overrides `boolean` and wants it on `alone` only.
func requireBooleanOverride(t *testing.T, call string) {
	t.Helper()
	session := setupInline(t, map[string]string{"runtypes.d.ts": overrideDTS, "call.ts": "import {getRunTypeId, overrideValidate} from '@mionjs/run-types';\n" +
		"type Flags = {alone?: boolean; optional?: boolean | null; written: boolean | null};\n" +
		"overrideValidate<boolean>((v) => v !== 'no');\n" + call})
	if resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}}); resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	children := map[string]string{}
	overridden := map[string]bool{}
	for _, node := range session.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
		if node.Kind == reflection.KindPropertySignature {
			children[node.Name] = node.Child.ID
		}
		if node.Overrides["validate"] != "" {
			overridden[node.ID] = true
		}
	}
	if children["optional"] == "" || children["optional"] != children["written"] {
		t.Errorf("`boolean | null` is one type behind a `?` and without: %v", children)
	}
	if len(overridden) != 1 || !overridden[children["alone"]] {
		t.Errorf("only `alone` is a boolean: %v overridden, children %v", overridden, children)
	}
}

// `boolean | null` holds `true` and `false`, not `boolean`, so an override of `boolean` never meets it.
func TestOverride_OfBooleanSkipsBooleanOrNull(t *testing.T) {
	requireBooleanOverride(t, "getRunTypeId<Flags>();\n")
}

func TestOverride_OfBooleanSkipsBooleanOrNull_Reflection(t *testing.T) {
	requireBooleanOverride(t, "getRunTypeId(null as unknown as Flags);\n")
}

// TestOverride_AbsentLeavesIDsUnchanged guards the no-override path: a file with
// no overrideX call produces exactly the same ids it did before the feature
// (the fold is inert when the override map is empty).
func TestOverride_AbsentLeavesIDsUnchanged(t *testing.T) {
	files := map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {getRunTypeId} from '@mionjs/run-types';
getRunTypeId<string>();
`,
	}
	id, node := idByKind(t, files, reflection.KindString)
	if id == "" {
		t.Fatalf("string id empty")
	}
	if len(node.Overrides) != 0 {
		t.Fatalf("un-overridden string carries Overrides: %+v", node.Overrides)
	}
}

// overrideJsonValueDTS adds the value-level prepare factory and the encoder strategy option to overrideDTS.
const overrideJsonValueDTS = `declare module '@mionjs/run-types' {
  export type InjectRunTypeId<T> = string & {readonly __rtInjectRunTypeIdBrand?: T};
  export type InjectTypeFnArgs<T, Fn extends string> = string & {readonly __rtInjectTypeFnArgsBrand?: T; readonly __rtInjectTypeFnArgsFn?: Fn};
  export type PureFunction<F> = F & {readonly __rtPureFunctionBrand?: never};
  export type CompTimeFnArgs<T> = T & {readonly __rtCompTimeFnArgsBrand?: never};
  export type JsonEncoderOptions = {strategy?: 'clone' | 'mutate' | 'compact'};
  export function createJsonEncoderFn<T>(val?: T, options?: CompTimeFnArgs<JsonEncoderOptions>, id?: InjectTypeFnArgs<T, 'jsonEncoder'>): (v: unknown) => string | undefined;
  export function createPrepareForJsonFn<T>(val?: T, options?: CompTimeFnArgs<{strategy?: 'clone' | 'mutate' | 'compact'}>, id?: InjectTypeFnArgs<T, 'prepareForJsonClone'>): (v: unknown) => unknown;
  export function overrideJsonEncoder<T>(fn: PureFunction<(v: unknown) => string>, id?: InjectTypeFnArgs<T, 'jsonEncoder'>): void;
}
`

func scanOverrideJsonValue(t *testing.T, code string) protocol.Response {
	t.Helper()
	r := setupInline(t, map[string]string{"runtypes.d.ts": overrideJsonValueDTS, "call.ts": code})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	return resp
}

// An encoder override must not prune a JSON primitive a caller asks for by name, in either call shape.
func TestOverride_JsonEncoderKeepsDirectlyDemandedPrimitive(t *testing.T) {
	for name, call := range map[string]string{
		"static":      "createPrepareForJsonFn<Target>()",
		"value-first": "createPrepareForJsonFn(target)",
	} {
		t.Run(name, func(t *testing.T) {
			resp := scanOverrideJsonValue(t, `import {createJsonEncoderFn, createPrepareForJsonFn, overrideJsonEncoder} from '@mionjs/run-types';
type Target = {id: bigint};
const target: Target = {id: 1n};
overrideJsonEncoder<Target>((v) => 'OVR');
export const enc = createJsonEncoderFn<Target>();
export const prepare = `+call+`;
`)
			if !overrideRedirectRE.MatchString(allEntrySources(resp)) {
				t.Fatalf("json encoder composite missing cfn redirect:\n%s", allEntrySources(resp))
			}
			if pjs := familyEntrySources(resp, "prepareForJsonClone"); !strings.Contains(pjs, "toString") {
				t.Fatalf("a directly demanded pjs entry lost its body to the encoder override:\n%s", pjs)
			}
		})
	}
}

// A nested overridden type still needs its structural primitive: the parent's body calls it.
func TestOverride_JsonEncoderKeepsNestedPrimitive(t *testing.T) {
	resp := scanOverrideJsonValue(t, `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
type Target = {id: bigint};
overrideJsonEncoder<Target>((v) => 'OVR');
export const enc = createJsonEncoderFn<Target>();
export const parent = createJsonEncoderFn<{inner: Target}>();
`)
	if pjs := familyEntrySources(resp, "prepareForJsonClone"); !strings.Contains(pjs, "toString") {
		t.Fatalf("the nested overridden type lost its pjs body:\n%s", pjs)
	}
}

func TestOverride_JsonEncoderCompactPrunesPrimitive(t *testing.T) {
	resp := scanOverrideJsonValue(t, `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
type Target = {id: bigint};
overrideJsonEncoder<Target>((v) => 'OVR');
export const enc = createJsonEncoderFn<Target>(undefined, {strategy: 'compact'});
`)
	if cj := familyEntrySources(resp, "compactForJson"); strings.Contains(cj, "toString") {
		t.Fatalf("overridden compact encoder must prune cj, got:\n%s", cj)
	}
}

func TestOverride_TypedEmitHollowsToEmptyArrow(t *testing.T) {
	runner := setupInlineWith(t, map[string]string{
		"runtypes.d.ts": overrideDTS,
		"call.ts": `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v) => typeof v === 'string');
export const isString = createValidateFn<string>();
`,
	}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = "ts"
	})
	resp := runner.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("transform: %s", resp.Error)
	}
	out := resp.Transformed["call.ts"].Code
	if !strings.Contains(out, "(() => {}) as any") {
		t.Fatalf("expected typed emit override hollow to be (() => {}) as any:\n%s", out)
	}
}

// An override answers for its type whatever numberMode the call asks for, at the root and inside another type.
func TestOverride_HoldsUnderNumberMode(t *testing.T) {
	const source = "import {createGetValidationErrorsFn, createParseFn, createValidateFn, overrideValidate} from '@mionjs/run-types';\n" +
		"type Own = {n: number} | {s: string};\n" +
		"interface Holder {own: Own}\n" +
		"declare const own: Own;\ndeclare const nested: {holder: Holder};\n" +
		"overrideValidate<Own>((v): v is Own => v === 'mine');\n"
	for _, tc := range []struct{ name, static, value string }{
		{"root", "createValidateFn<Own>(undefined, {numberMode: 'typeof'});", "createValidateFn(own, {numberMode: 'typeof'});"},
		{"nested", "createValidateFn<{holder: Holder}>(undefined, {numberMode: 'typeof'});", "createValidateFn(nested, {numberMode: 'typeof'});"},
		{"errors of a union ask the validator", "createGetValidationErrorsFn<{holder: Holder}>(undefined, {numberMode: 'typeof'});", "createGetValidationErrorsFn(nested, {numberMode: 'typeof'});"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := scanFilesWith(t, map[string]string{"entry.ts": source + tc.static + "\n" + tc.value + "\n"}, constants.TargetJS, nil)
			var calls []protocol.Site
			for _, site := range resp.Sites {
				if site.FnId != wantValFnId(t) {
					calls = append(calls, site)
				}
			}
			if len(calls) != 2 || calls[0].ID != calls[1].ID || calls[0].FnId != calls[1].FnId {
				t.Fatalf("the static and value-first forms must share one function, got %v", calls)
			}
			redirect := ""
			for name, module := range resp.EntryModules {
				if strings.HasPrefix(name, wantValFnId(t, "numberTypeof")+"_") && overrideRedirectRE.MatchString(module) {
					redirect = name
				}
			}
			if redirect == "" {
				t.Errorf("no validate function with the option runs the override:\n%s", allEntrySources(resp))
			}
		})
	}
}
