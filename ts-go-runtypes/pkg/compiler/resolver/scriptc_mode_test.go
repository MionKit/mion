package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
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
interface Builtins { pattern: RegExp; bytes: Uint8Array }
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
		if diag.Level != diagnostics.LevelInfo {
			t.Fatalf("unexpected non-info diagnostic for clone/compact concrete types: %+v", diag)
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

func scanScriptcCastSite(t *testing.T, body string) protocol.Site {
	t.Helper()
	source := "import {createScriptcCastFn} from '@mionjs/run-types';\n" +
		"export interface User { id: number; name: string; active?: boolean }\n" + body + "\n"
	resp := scanWithTarget(t, source, constants.TargetScriptc)
	if len(resp.Sites) != 1 {
		t.Fatalf("expected 1 site, got %d", len(resp.Sites))
	}
	return resp.Sites[0]
}

func TestScriptcCast_Static(t *testing.T) {
	site := scanScriptcCastSite(t, `export const toUser = createScriptcCastFn<User>();`)
	if site.FnId != operations.PlainHash("scriptcCast") {
		t.Errorf("FnId = %q, want %q", site.FnId, operations.PlainHash("scriptcCast"))
	}
	assertHashID(t, site.ID)
}

func TestScriptcCast_Reflection(t *testing.T) {
	site := scanScriptcCastSite(t, `const sample: User = {id: 1, name: 'Ada'};
export const toUser = createScriptcCastFn(sample);`)
	if site.FnId != operations.PlainHash("scriptcCast") {
		t.Errorf("FnId = %q, want %q", site.FnId, operations.PlainHash("scriptcCast"))
	}
	assertHashID(t, site.ID)
}

func TestScriptcCast_FormEquivalence(t *testing.T) {
	staticSite := scanScriptcCastSite(t, `export const toUser = createScriptcCastFn<User>();`)
	valueSite := scanScriptcCastSite(t, `const sample: User = {id: 1, name: 'Ada'};
export const toUser = createScriptcCastFn(sample);`)
	if staticSite.ID != valueSite.ID {
		t.Errorf("static ID %q != reflection ID %q", staticSite.ID, valueSite.ID)
	}
	if staticSite.FnId != valueSite.FnId {
		t.Errorf("static FnId %q != reflection FnId %q", staticSite.FnId, valueSite.FnId)
	}
}
