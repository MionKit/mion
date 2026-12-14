package resolver_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

func scanWithTarget(t *testing.T, source string, target constants.Target) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"entry.ts": source}, func(_ *program.Options, opts *resolver.Options) {
		opts.Target = target
		if target.IsScriptc() {
			opts.EmitMode = constants.EmitTS
			opts.FixedTuples = true
		}
	})
	resp := session.Dispatch(protocol.Request{
		Op:                  protocol.OpScanFiles,
		Files:               []string{"entry.ts"},
		IncludeEntryModules: true,
	})
	if resp.Error != "" {
		t.Fatalf("scanFiles error: %s", resp.Error)
	}
	return resp
}

func diagsWithCode(diags []diagnostics.Diagnostic, code string) []diagnostics.Diagnostic {
	var out []diagnostics.Diagnostic
	for _, diag := range diags {
		if diag.Code == code {
			out = append(out, diag)
		}
	}
	return out
}

func TestScriptcMode_RejectsMutateStrategy_StaticForm(t *testing.T) {
	factories := []struct {
		name string
		call string
	}{
		{"createParseFn", `export const fn = createParseFn<User>(undefined, {strategy: 'mutate'});`},
		{"createJsonParseFn", `export const fn = createJsonParseFn<User>(undefined, {strategy: 'mutate'});`},
		{"createJsonEncoderFn", `export const fn = createJsonEncoderFn<User>(undefined, {strategy: 'mutate'});`},
		{"createJsonDecoderFn", `export const fn = createJsonDecoderFn<User>(undefined, {strategy: 'mutate'});`},
		{"createPrepareForJsonFn", `export const fn = createPrepareForJsonFn<User>(undefined, {strategy: 'mutate'});`},
		{"createRestoreFromJsonFn", `export const fn = createRestoreFromJsonFn<User>(undefined, {strategy: 'mutate'});`},
	}
	header := `import {createParseFn, createJsonParseFn, createJsonEncoderFn, createJsonDecoderFn, createPrepareForJsonFn, createRestoreFromJsonFn} from '@mionjs/run-types';
interface User { id: number; createdAt: Date }
`
	for _, factory := range factories {
		t.Run(factory.name, func(t *testing.T) {
			source := header + factory.call
			resp := scanWithTarget(t, source, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcMutateStrategy)
			if len(found) != 1 {
				t.Fatalf("expected 1 %s diag, got %+v", diagnostics.CodeMarkerScriptcMutateStrategy, resp.Diagnostics)
			}
			if found[0].Level != diagnostics.LevelError {
				t.Errorf("want LevelError, got %v", found[0].Level)
			}
			if len(resp.Sites) != 0 {
				t.Errorf("refused site must emit no injection, got %d site(s)", len(resp.Sites))
			}

			jsResp := scanWithTarget(t, source, constants.TargetJS)
			if got := diagsWithCode(jsResp.Diagnostics, diagnostics.CodeMarkerScriptcMutateStrategy); len(got) != 0 || len(jsResp.Sites) != 1 {
				t.Fatalf("target=js must allow mutate: diags=%+v sites=%d", got, len(jsResp.Sites))
			}
		})
	}
}

func TestScriptcMode_RejectsMutateStrategy_ReflectForm(t *testing.T) {
	factories := []struct {
		name string
		call string
	}{
		{"createParseFn", `export const fn = createParseFn(sample, {strategy: 'mutate'});`},
		{"createJsonParseFn", `export const fn = createJsonParseFn(sample, {strategy: 'mutate'});`},
		{"createJsonEncoderFn", `export const fn = createJsonEncoderFn(sample, {strategy: 'mutate'});`},
		{"createJsonDecoderFn", `export const fn = createJsonDecoderFn(sample, {strategy: 'mutate'});`},
		{"createPrepareForJsonFn", `export const fn = createPrepareForJsonFn(sample, {strategy: 'mutate'});`},
		{"createRestoreFromJsonFn", `export const fn = createRestoreFromJsonFn(sample, {strategy: 'mutate'});`},
	}
	header := `import {createParseFn, createJsonParseFn, createJsonEncoderFn, createJsonDecoderFn, createPrepareForJsonFn, createRestoreFromJsonFn} from '@mionjs/run-types';
interface User { id: number; createdAt: Date }
const sample: User = {id: 1, createdAt: new Date()};
`
	for _, factory := range factories {
		t.Run(factory.name, func(t *testing.T) {
			source := header + factory.call
			resp := scanWithTarget(t, source, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcMutateStrategy)
			if len(found) != 1 || len(resp.Sites) != 0 {
				t.Fatalf("expected 1 %s diag and 0 sites, got diags=%+v sites=%d",
					diagnostics.CodeMarkerScriptcMutateStrategy, resp.Diagnostics, len(resp.Sites))
			}
		})
	}
}

func TestScriptcMode_AllowsCloneAndCompactStrategies(t *testing.T) {
	source := `import {createParseFn, createJsonParseFn, createJsonEncoderFn, createJsonDecoderFn, createPrepareForJsonFn, createRestoreFromJsonFn, createValidateFn} from '@mionjs/run-types';
interface User { id: number; name: string; createdAt: Date; tags: string[]; meta: Map<string, number>; seen: Set<string>; pair: [string, number] }
interface Builtins { id: string; pattern: RegExp; bytes: Uint8Array }
export const p1 = createParseFn<User>();
export const p2 = createJsonParseFn<User>(undefined, {strategy: 'compact'});
export const e1 = createJsonEncoderFn<User>();
export const d1 = createJsonDecoderFn<User>(undefined, {strategy: 'clone'});
export const pj = createPrepareForJsonFn<User>();
export const rj = createRestoreFromJsonFn<User>();
export const v1 = createValidateFn<Builtins>();
`
	resp := scanWithTarget(t, source, constants.TargetScriptc)
	for _, diag := range resp.Diagnostics {
		if diag.Level != diagnostics.LevelInfo && diag.Level != diagnostics.LevelWarning {
			t.Fatalf("unexpected error diagnostic for clone/compact concrete types: %+v", diag)
		}
	}
	if len(resp.Sites) != 7 {
		t.Fatalf("expected 7 sites, got %d", len(resp.Sites))
	}
}

func TestScriptcMode_RejectsAnyAndUnknown_StaticForm(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{"root-any", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<any>();`},
		{"root-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<unknown>();`},
		{"nested-prop-any", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<{id: number; extra: any}>();`},
		{"nested-prop-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<{id: number; extra: unknown}>();`},
		{"record-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<{meta: Record<string, unknown>}>();`},
		{"array-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<unknown[]>();`},
		{"tuple-any", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<[string, any]>();`},
		{"union-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<{v: string | unknown}>();`},
		{"intersection-map-unknown", `import {createValidateFn} from '@mionjs/run-types'; export const fn = createValidateFn<Map<string, unknown> & {tag: string}>();`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := scanWithTarget(t, tc.source, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcAnyOrUnknown)
			if len(found) != 1 || found[0].Level != diagnostics.LevelError || len(resp.Sites) != 0 {
				t.Fatalf("expected 1 LevelError %s and 0 sites, got diags=%+v sites=%d",
					diagnostics.CodeMarkerScriptcAnyOrUnknown, resp.Diagnostics, len(resp.Sites))
			}

			jsResp := scanWithTarget(t, tc.source, constants.TargetJS)
			if got := diagsWithCode(jsResp.Diagnostics, diagnostics.CodeMarkerScriptcAnyOrUnknown); len(got) != 0 || len(jsResp.Sites) != 1 {
				t.Fatalf("target=js must allow any/unknown: diags=%+v sites=%d", got, len(jsResp.Sites))
			}
		})
	}
}

func TestScriptcMode_RejectsAnyAndUnknown_ReflectForm(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{"root-any", `import {createValidateFn} from '@mionjs/run-types'; const v: any = 1; export const fn = createValidateFn(v);`},
		{"root-unknown", `import {createValidateFn} from '@mionjs/run-types'; const v: unknown = 1; export const fn = createValidateFn(v);`},
		{"nested-record-unknown", `import {createValidateFn} from '@mionjs/run-types'; const v: {meta: Record<string, unknown>} = {meta: {}}; export const fn = createValidateFn(v);`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := scanWithTarget(t, tc.source, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcAnyOrUnknown)
			if len(found) != 1 || len(resp.Sites) != 0 {
				t.Fatalf("expected 1 %s diag and 0 sites, got diags=%+v sites=%d",
					diagnostics.CodeMarkerScriptcAnyOrUnknown, resp.Diagnostics, len(resp.Sites))
			}
		})
	}
}

func TestScriptcMode_DegradedAnyDoesNotDoubleReport(t *testing.T) {
	source := `import {createValidateFn} from '@mionjs/run-types';
export const fn = createValidateFn<{value: MissingType}>();`
	resp := scanWithTarget(t, source, constants.TargetScriptc)
	if got := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerUnresolvedTypeName); len(got) == 0 {
		t.Fatalf("expected %s for unresolved type name, got %+v", diagnostics.CodeMarkerUnresolvedTypeName, resp.Diagnostics)
	}
	if got := diagsWithCode(resp.Diagnostics, diagnostics.CodeMarkerScriptcAnyOrUnknown); len(got) != 0 {
		t.Fatalf("degraded any must not also fire %s, got %+v", diagnostics.CodeMarkerScriptcAnyOrUnknown, got)
	}
}

// Pins the Marker test coverage rule.
func TestScriptcMode_FormEquivalence(t *testing.T) {
	staticResp := scanWithTarget(t, `import {getRunTypeId} from '@mionjs/run-types';
interface User { id: number; name: string }
export const id = getRunTypeId<User>();`, constants.TargetScriptc)
	reflectResp := scanWithTarget(t, `import {getRunTypeId} from '@mionjs/run-types';
interface User { id: number; name: string }
const user: User = {id: 1, name: 'a'};
export const id = getRunTypeId(user);`, constants.TargetScriptc)
	if len(staticResp.Sites) != 1 || len(reflectResp.Sites) != 1 {
		t.Fatalf("expected 1 site each, got static=%d reflect=%d", len(staticResp.Sites), len(reflectResp.Sites))
	}
	if staticResp.Sites[0].ID != reflectResp.Sites[0].ID {
		t.Errorf("static id %q != reflect id %q under target=scriptc", staticResp.Sites[0].ID, reflectResp.Sites[0].ID)
	}
}

const scriptcWireHeader = `import {createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn} from '@mionjs/run-types';
export class Plain { a = 1; b = 'x'; }
`

// TestScriptcWire_StaticForm: under scriptc every JSON function has a wire type or a `never` signature.
func TestScriptcWire_StaticForm(t *testing.T) {
	assertScriptcWire(t, scanWithTarget(t, scriptcWireStatic, constants.TargetScriptc))
}

const scriptcWireStatic = scriptcWireHeader + `export const encPlain = createJsonEncoderFn<Plain>();
export const decPlain = createJsonDecoderFn<Plain>();
export const parsePlain = createJsonParseFn<Plain>();
export const encUnion = createJsonEncoderFn<Plain | {z: number}>();
export const encVoid = createJsonEncoderFn<void>();
export const decUndefined = createJsonDecoderFn<undefined>();
export const encBytes = () => createJsonEncoderFn<Int8Array[]>();
export const encRe = () => createJsonEncoderFn<RegExp>();
export const decRe = () => createJsonDecoderFn<RegExp>();
export const parseRe = () => createJsonParseFn<RegExp>();
`

// TestScriptcWire_ValueForm: the value forms reach the same entries as TestScriptcWire_StaticForm.
func TestScriptcWire_ValueForm(t *testing.T) {
	resp := scanWithTarget(t, scriptcWireHeader+`const plain = new Plain();
const either = {z: 1} as Plain | {z: number};
const nothing: void = undefined;
const none: undefined = undefined;
const bytes: Int8Array[] = [];
const re = /x/;
export const encPlain = createJsonEncoderFn(plain);
export const decPlain = createJsonDecoderFn(plain);
export const parsePlain = createJsonParseFn(plain);
export const encUnion = createJsonEncoderFn(either);
export const encVoid = createJsonEncoderFn(nothing);
export const decUndefined = createJsonDecoderFn(none);
export const encBytes = () => createJsonEncoderFn(bytes);
export const encRe = () => createJsonEncoderFn(re);
export const decRe = () => createJsonDecoderFn(re);
export const parseRe = () => createJsonParseFn(re);
`, constants.TargetScriptc)
	assertScriptcWire(t, resp)
	static := scanWithTarget(t, scriptcWireStatic, constants.TargetScriptc)
	if got, want := sortedEntryNames(resp.EntryModules), sortedEntryNames(static.EntryModules); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("value forms should reach the static forms' entries:\nvalue:  %v\nstatic: %v", got, want)
	}
}

func assertScriptcWire(t *testing.T, resp protocol.Response) {
	t.Helper()
	modules := resp.EntryModules
	wireRef := regexp.MustCompile(`\bW_([A-Za-z0-9_-]+)\b`)
	for name, module := range modules {
		for _, match := range wireRef.FindAllStringSubmatch(module, -1) {
			if _, ok := modules[constants.WireTypeModuleDir+"/"+match[1]]; !ok {
				t.Errorf("module %q names %s, which has no wire type module", name, match[0])
			}
		}
		if strings.Contains(module, "getClassSerializer") {
			t.Errorf("module %q reads the class serializer registry under scriptc:\n%s", name, module)
		}
		if strings.Contains(module, "function "+name+"(v: any)") && strings.Contains(module, "familyTag:'jeCL'") {
			t.Errorf("encoder %q should take its value type, not any:\n%s", name, module)
		}
		if strings.Contains(module, "(v: W_") && strings.Contains(module, "scriptc-allow") {
			t.Errorf("typed wire function %q should need no scriptc-allow:\n%s", name, module)
		}
	}
	all := strings.Join(sortedModuleBodies(modules), "\n")
	for _, want := range []string{
		"= null;",                 // Int8Array: no encoder writes it
		"= null[];",               // Int8Array[]
		") => never>(",            // a RegExp root's lookup
		"(s: string): never{",     // a RegExp root's decoder and parse
		"w = JSON.parse(s) as W_", // the class decoder parses into its wire type
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no module contains %q", want)
		}
	}
	if strings.Contains(all, "getRT<(v: any, ...rest: any[]) => any>") {
		t.Errorf("a void or non-data root should not look its primitive up as any:\n%s", all)
	}
	if found := diagsWithCode(resp.Diagnostics, diagnostics.CodeWireTypeUnprintable); len(found) != 0 {
		t.Errorf("every wire type should print under scriptc: %+v", found)
	}
}

// TestScriptcWire_NoDataUnionProperty_StaticForm: a no-data union property drops as in DataOnly<T>, no `never` field.
func TestScriptcWire_NoDataUnionProperty_StaticForm(t *testing.T) {
	assertNoDataUnionPropertyDropped(t, scanWithTarget(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
export const decBuffers = createJsonDecoderFn<{x: ArrayBufferLike; y: number}>();
`, constants.TargetScriptc))
}

// TestScriptcWire_NoDataUnionProperty_ValueForm: the value form drops the property the same way.
func TestScriptcWire_NoDataUnionProperty_ValueForm(t *testing.T) {
	assertNoDataUnionPropertyDropped(t, scanWithTarget(t, `import {createJsonDecoderFn} from '@mionjs/run-types';
const holder: {x: ArrayBufferLike; y: number} = {x: new ArrayBuffer(1), y: 1};
export const decBuffers = createJsonDecoderFn(holder);
`, constants.TargetScriptc))
}

func assertNoDataUnionPropertyDropped(t *testing.T, resp protocol.Response) {
	t.Helper()
	all := strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
	if !strings.Contains(all, "= {y: number};") {
		t.Errorf("the value type should drop x:\n%s", all)
	}
	if strings.Contains(all, "v.x") || strings.Contains(all, "= never;") {
		t.Errorf("no function should read x or type a value never:\n%s", all)
	}
}

// TestScriptcWire_HeldNonDataProperty_StaticForm: a property holding non-data deeper inside drops from the typed wire.
func TestScriptcWire_HeldNonDataProperty_StaticForm(t *testing.T) {
	assertHeldNonDataPropertyDropped(t, scanWithTarget(t, `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
export const enc = createJsonEncoderFn<{a: string; b: symbol[]; c: Map<string, () => void>}>();
export const dec = createJsonDecoderFn<{a: string; b: symbol[]; c: Map<string, () => void>}>();
`, constants.TargetScriptc))
}

// TestScriptcWire_HeldNonDataProperty_ValueForm: the value form types the wire the same way.
func TestScriptcWire_HeldNonDataProperty_ValueForm(t *testing.T) {
	assertHeldNonDataPropertyDropped(t, scanWithTarget(t, `import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
const holder: {a: string; b: symbol[]; c: Map<string, () => void>} = {a: 'x', b: [], c: new Map()};
export const enc = createJsonEncoderFn(holder);
export const dec = createJsonDecoderFn(holder);
`, constants.TargetScriptc))
}

func assertHeldNonDataPropertyDropped(t *testing.T, resp protocol.Response) {
	t.Helper()
	all := strings.Join(sortedModuleBodies(resp.EntryModules), "\n")
	if !strings.Contains(all, "= {a: string};") {
		t.Errorf("the wire type should keep only a:\n%s", all)
	}
	for _, unwanted := range []string{"v.b", "v.c", "unknown", "(v: any)", "-root]"} {
		if strings.Contains(all, unwanted) {
			t.Errorf("no module should contain %q:\n%s", unwanted, all)
		}
	}
}

// A union of objects with no discriminant warns under scriptc only, in both call shapes; a discriminant silences it.
func TestScriptcMode_UndiscriminatedUnionWarns(t *testing.T) {
	const decl = `import {createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';
type Plain = {r: number; at: Date} | {side: number; at: Date};
type Tagged = {kind: 'c'; r: number; at: Date} | {kind: 's'; side: number; at: Date};
`
	cases := []struct {
		name, call string
		warns      bool
	}{
		{"static", `export const fn = createJsonEncoderFn<Plain>();`, true},
		{"value", `declare const v: Plain; export const fn = createJsonParseFn(v);`, true},
		{"static-nested", `export const fn = createJsonParseFn<{shape: Plain}>();`, true},
		{"static-discriminated", `export const fn = createJsonEncoderFn<Tagged>();`, false},
		{"value-discriminated", `declare const v: Tagged; export const fn = createJsonEncoderFn(v);`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := scanWithTarget(t, decl+tc.call, constants.TargetScriptc)
			found := diagsWithCode(resp.Diagnostics, diagnostics.CodeScriptcUnionNotDiscriminated)
			if tc.warns && (len(found) != 1 || found[0].Level != diagnostics.LevelWarning || len(resp.Sites) != 1) {
				t.Fatalf("expected 1 LevelWarning %s and 1 site, got diags=%+v sites=%d", diagnostics.CodeScriptcUnionNotDiscriminated, resp.Diagnostics, len(resp.Sites))
			}
			if !tc.warns && len(found) != 0 {
				t.Fatalf("a discriminated union warned: %+v", found)
			}
			jsResp := scanWithTarget(t, decl+tc.call, constants.TargetJS)
			if got := diagsWithCode(jsResp.Diagnostics, diagnostics.CodeScriptcUnionNotDiscriminated); len(got) != 0 {
				t.Fatalf("target=js warned: %+v", got)
			}
		})
	}
}

const scriptcCompactHeader = `import {createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn} from '@mionjs/run-types';
interface Item {id: number; tags: string[]; at: Date}
interface Cart {owner: {name: string}; items: Item[]}
`

// TestScriptcCompact_TypedBodies_StaticForm: under scriptc the compact families of a nested object type read and
// write C_<id> with no loose `any` or double cast.
func TestScriptcCompact_TypedBodies_StaticForm(t *testing.T) {
	assertCompactTyped(t, scanWithTarget(t, scriptcCompactHeader+`export const enc = createJsonEncoderFn<Cart>(undefined, {strategy: 'compact'});
export const dec = createJsonDecoderFn<Cart>(undefined, {strategy: 'compact'});
export const parse = createJsonParseFn<Cart>(undefined, {strategy: 'compact'});
`, constants.TargetScriptc))
}

// TestScriptcCompact_TypedBodies_ValueForm: the value forms reach the same typed compact bodies.
func TestScriptcCompact_TypedBodies_ValueForm(t *testing.T) {
	assertCompactTyped(t, scanWithTarget(t, scriptcCompactHeader+`const cart: Cart = {owner: {name: 'a'}, items: []};
export const enc = createJsonEncoderFn(cart, {strategy: 'compact'});
export const dec = createJsonDecoderFn(cart, {strategy: 'compact'});
export const parse = createJsonParseFn(cart, {strategy: 'compact'});
`, constants.TargetScriptc))
}

func assertCompactTyped(t *testing.T, resp protocol.Response) {
	t.Helper()
	familyTag := regexp.MustCompile(`familyTag:'([A-Za-z]+)'`)
	seen := map[string]bool{}
	for name, module := range resp.EntryModules {
		match := familyTag.FindStringSubmatch(module)
		if match == nil {
			continue
		}
		switch match[1] {
		case "cj", "cjr", "prc", "jeCO", "jdCO", "jpCO":
			seen[match[1]] = true
			for _, loose := range []string{": any", "as any", "as unknown as", "scriptc-allow"} {
				if strings.Contains(module, loose) {
					t.Errorf("%s module %q holds %q:\n%s", match[1], name, loose, module)
				}
			}
		}
	}
	for _, tag := range []string{"cj", "cjr", "prc", "jeCO", "jdCO", "jpCO"} {
		if !seen[tag] {
			t.Errorf("no %s module emitted", tag)
		}
	}
}
