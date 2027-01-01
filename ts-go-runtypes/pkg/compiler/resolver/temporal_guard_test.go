package resolver_test

import (
	"testing"

	_ "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/all"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// temporalNotLoadedDiags scans `code` and returns the marker-temporal-lib-missing diagnostics.
// When suppressAmbient is true, an EMPTY temporal.d.ts is overlaid so the
// `Temporal` namespace is NOT declared — simulating a consumer whose tsconfig
// lib doesn't load Temporal (the type resolves to `any`).
func temporalNotLoadedDiags(t *testing.T, code string, suppressAmbient bool) []diagnostics.Diagnostic {
	t.Helper()
	sources := map[string]string{"a.ts": code}
	if suppressAmbient {
		sources["temporal.d.ts"] = "// no Temporal namespace declared\n"
	}
	r := setupInline(t, sources)
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	var out []diagnostics.Diagnostic
	for _, d := range resp.Diagnostics {
		if d.Code == diagnostics.CodeTemporalNotLoaded {
			out = append(out, d)
		}
	}
	return out
}

func TestTemporalGuard_FiresWhenLibMissing(t *testing.T) {
	code := `import {getRunTypeId} from '@mionjs/run-types';
export const _ = getRunTypeId<Temporal.PlainDate>();
`
	diags := temporalNotLoadedDiags(t, code, true)
	if len(diags) != 1 {
		t.Fatalf("expected 1 marker-temporal-lib-missing when Temporal lib missing, got %d", len(diags))
	}
	if diags[0].Severity != diagnostics.SeverityError {
		t.Errorf("expected Error severity, got %d", diags[0].Severity)
	}
	if len(diags[0].Args) == 0 || diags[0].Args[0] != "Temporal.PlainDate" {
		t.Errorf("expected arg Temporal.PlainDate, got %+v", diags[0].Args)
	}
}

func TestTemporalGuard_SilentWhenLibLoaded(t *testing.T) {
	code := `import {getRunTypeId} from '@mionjs/run-types';
export const _ = getRunTypeId<Temporal.PlainDate>();
`
	// Ambient present (default) → Temporal.PlainDate is a real type → no diag.
	if diags := temporalNotLoadedDiags(t, code, false); len(diags) != 0 {
		t.Fatalf("expected NO marker-temporal-lib-missing when Temporal lib loaded, got %+v", diags)
	}
}

func TestTemporalGuard_FiresForNestedTemporalProperty(t *testing.T) {
	code := `import {getRunTypeId} from '@mionjs/run-types';
export const _ = getRunTypeId<{createdAt: Temporal.Instant; name: string}>();
`
	diags := temporalNotLoadedDiags(t, code, true)
	if len(diags) != 1 {
		t.Fatalf("expected 1 marker-temporal-lib-missing for nested Temporal.Instant, got %d", len(diags))
	}
	if diags[0].Args[0] != "Temporal.Instant" {
		t.Errorf("expected Temporal.Instant, got %+v", diags[0].Args)
	}
}

// The predicate split from the marker-any-from-unresolved-name sibling, pinned. A consumer-side stub
// (`declare namespace Temporal { type PlainDate = any }`) resolves to the TRUE
// `any` intrinsic — not the checker's error type — so the generic guard treats
// it as deliberate `any` and stays silent, while the Temporal guard still
// refuses the WRITTEN reference: no builtin Temporal name may mean `any`. The
// value-first shape writes no type syntax at the call, so a stubbed value
// passes as deliberate `any` — the guards only see call-site syntax.
func TestTemporalGuard_AnyStub(t *testing.T) {
	stub := "declare namespace Temporal { type PlainDate = any }\n"
	countCodes := func(resp protocol.Response) (markerTemporalLibMissing, markerAnyFromUnresolvedName int) {
		for _, d := range resp.Diagnostics {
			switch d.Code {
			case diagnostics.CodeTemporalNotLoaded:
				markerTemporalLibMissing++
			case diagnostics.CodeMarkerUnresolvedTypeName:
				markerAnyFromUnresolvedName++
			}
		}
		return markerTemporalLibMissing, markerAnyFromUnresolvedName
	}
	t.Run("static getRunTypeId<T>() refuses the stubbed reference", func(t *testing.T) {
		r := setupInline(t, map[string]string{
			"temporal.d.ts": stub,
			"a.ts": `import {getRunTypeId} from '@mionjs/run-types';
export const _ = getRunTypeId<Temporal.PlainDate>();
`,
		})
		resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
		if resp.Error != "" {
			t.Fatalf("scan: %s", resp.Error)
		}
		markerTemporalLibMissing, markerAnyFromUnresolvedName := countCodes(resp)
		if markerTemporalLibMissing != 1 {
			t.Fatalf("stubbed Temporal.PlainDate must fire marker-temporal-lib-missing, got %d", markerTemporalLibMissing)
		}
		if markerAnyFromUnresolvedName != 0 {
			t.Errorf("the generic guard must not double-report the stub (true `any` intrinsic), got %d marker-any-from-unresolved-name", markerAnyFromUnresolvedName)
		}
	})
	t.Run("value-first getRunTypeId(value) passes the stub as deliberate any", func(t *testing.T) {
		r := setupInline(t, map[string]string{
			"temporal.d.ts": stub,
			"a.ts": `import {getRunTypeId} from '@mionjs/run-types';
declare const when: Temporal.PlainDate;
export const _ = getRunTypeId(when);
`,
		})
		resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}})
		if resp.Error != "" {
			t.Fatalf("scan: %s", resp.Error)
		}
		markerTemporalLibMissing, markerAnyFromUnresolvedName := countCodes(resp)
		if markerTemporalLibMissing != 0 || markerAnyFromUnresolvedName != 0 {
			t.Fatalf("value-first over a stubbed (true-any) Temporal must stay silent, got marker-temporal-lib-missing=%d marker-any-from-unresolved-name=%d", markerTemporalLibMissing, markerAnyFromUnresolvedName)
		}
	})
}

// A user type literally named `Temporal.Foo` (not a builtin) or a bare
// `PlainDate` must NOT trip the guard.
func TestTemporalGuard_IgnoresNonBuiltinNames(t *testing.T) {
	code := `import {getRunTypeId} from '@mionjs/run-types';
interface PlainDate { y: number }
export const _ = getRunTypeId<PlainDate>();
`
	if diags := temporalNotLoadedDiags(t, code, true); len(diags) != 0 {
		t.Fatalf("bare PlainDate should not trip the guard, got %+v", diags)
	}
}

// An `any` in the author's own namespace is a deliberate one; a global stub or an unresolved import still fires.
func TestTemporalGuard_IgnoresTheAuthorsOwnNamespace(t *testing.T) {
	const head = "import {getRunTypeId} from '@mionjs/run-types';\n"
	for label, row := range map[string]struct {
		source string
		want   int
	}{
		"own, static":         {"namespace Temporal {export type PlainDate = any}\nexport const _ = getRunTypeId<Temporal.PlainDate>();\n", 0},
		"own, value":          {"namespace Temporal {export type PlainDate = any}\ndeclare const when: Temporal.PlainDate;\nexport const _ = getRunTypeId(when);\n", 0},
		"own, member":         {"namespace Temporal {export type PlainDate = any}\nexport const _ = getRunTypeId<{when: Temporal.PlainDate}>();\n", 0},
		"global stub, static": {"declare global {namespace Temporal {type PlainDate = any}}\nexport const _ = getRunTypeId<Temporal.PlainDate>();\n", 1},
		"global stub, value":  {"declare global {namespace Temporal {type PlainDate = any}}\ndeclare const when: {at: Temporal.PlainDate};\nexport const _ = getRunTypeId(when);\n", 1},
		"unresolved import":   {"import type {Temporal} from 'missing-polyfill';\nexport const _ = getRunTypeId<Temporal.PlainDate>();\n", 1},
	} {
		if diags := temporalNotLoadedDiags(t, head+row.source, true); len(diags) != row.want {
			t.Errorf("%s: want %d marker-temporal-lib-missing, got %+v", label, row.want, diags)
		}
	}
}

// The Temporal guard one object deeper: the reference is written on a member
// of a named interface, not at the call, so only the graph walk over the
// resolved type can see it. Both marker shapes fire once, naming the type.
func TestTemporalGuard_FiresForMemberOfNamedInterface(t *testing.T) {
	for label, code := range map[string]string{
		"static": `import {getRunTypeId} from '@mionjs/run-types';
interface Profile {name: string; when: Temporal.PlainDate}
export const _ = getRunTypeId<Profile>();
`,
		"value-first": `import {getRunTypeId} from '@mionjs/run-types';
interface Profile {name: string; when: Temporal.PlainDate}
declare const profile: Profile;
export const _ = getRunTypeId(profile);
`,
	} {
		diags := temporalNotLoadedDiags(t, code, true)
		if len(diags) != 1 {
			t.Fatalf("[%s] expected 1 marker-temporal-lib-missing for the nested Temporal.PlainDate member, got %d: %+v", label, len(diags), diags)
		}
		if diags[0].Args[0] != "Temporal.PlainDate" {
			t.Errorf("[%s] expected Temporal.PlainDate, got %+v", label, diags[0].Args)
		}
		if silent := temporalNotLoadedDiags(t, code, false); len(silent) != 0 {
			t.Errorf("[%s] with the lib loaded the nested member must be silent, got %+v", label, silent)
		}
	}
}
