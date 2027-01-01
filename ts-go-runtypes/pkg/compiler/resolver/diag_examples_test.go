package resolver_test

import (
	"sort"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// TestDiagExamples_TriggerTheirCode is the standardized error-example suite.
// pkg/diagnostics code rows give diagnostic codes an Example: a complete
// TypeScript snippet (import + type + marker call) meant to trigger exactly
// that code. This test feeds each Example through the real scan pipeline and
// asserts the code fires at its registered severity, so a shipped example can
// never drift from the diagnostic it demonstrates — and the very same string
// is what the website renders under "what triggers this".
//
// The gate is a non-empty Example, never the whole catalog: codes with no
// simple type-only trigger (internal invariants, etc.) carry no Example and
// are skipped here.
func TestDiagExamples_TriggerTheirCode(t *testing.T) {
	codes := make([]string, 0, len(diagnostics.Definitions))
	for code, definition := range diagnostics.Definitions {
		if definition.Example != "" {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	if len(codes) == 0 {
		t.Fatal("no diagnostic Examples registered — the code rows should populate at least the validation family")
	}

	for _, code := range codes {
		definition := diagnostics.Definitions[code]
		t.Run(code, func(t *testing.T) {
			r := setupInlineWith(t, map[string]string{"example.ts": definition.Example}, exampleOptionsFor(code))
			resp := r.Dispatch(protocol.Request{
				Op:                  protocol.OpScanFiles,
				Files:               []string{"example.ts"},
				IncludeEntryModules: true,
				// The mion route rules are opt-in (a build must never fail on a
				// lint finding), so their examples only fire with the flag set.
				CheckRouterRules: true,
			})
			if resp.Error != "" {
				t.Fatalf("scanFiles: %s\n--- example ---\n%s", resp.Error, definition.Example)
			}

			var found *diagnostics.Diagnostic
			seen := map[string]bool{}
			for i := range resp.Diagnostics {
				seen[resp.Diagnostics[i].Code] = true
				if resp.Diagnostics[i].Code == code {
					found = &resp.Diagnostics[i]
				}
			}
			if found == nil {
				t.Fatalf("Example for %s did not emit %s; codes seen: %v\n--- example ---\n%s",
					code, code, sortedKeys(seen), definition.Example)
			}
			if found.Severity != definition.Severity {
				t.Errorf("%s severity: example fired %d, catalog says %d (Title %q)",
					code, found.Severity, definition.Severity, definition.Title)
			}
		})
	}
}

// marker-tuple-rest-not-last needs fixedTuples, the data-only-types-* codes need onlyDataTypes.
// marker-scriptc-* and scriptc-* alone need TargetScriptc.
func exampleOptionsFor(code string) func(*program.Options, *resolver.Options) {
	return func(_ *program.Options, resolverOpts *resolver.Options) {
		resolverOpts.FixedTuples = true
		resolverOpts.OnlyDataTypes = code == diagnostics.CodeOnlyDataTypesNonData || code == diagnostics.CodeOnlyDataTypesNoValue
		if code == diagnostics.CodeMarkerScriptcMutateStrategy || code == diagnostics.CodeMarkerScriptcAnyOrUnknown ||
			code == diagnostics.CodeMarkerScriptcClassNotImportable || code == diagnostics.CodeMarkerScriptcClassRegistrationsDiffer ||
			code == diagnostics.CodeMarkerScriptcClassWireAny ||
			code == diagnostics.CodeScriptcUnionNotDiscriminated {
			resolverOpts.Target = constants.TargetScriptc
			resolverOpts.EmitMode = constants.EmitTS
		}
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// TestDiagExamples_TriggerAtDepth is the resolver half of the depth gate. A
// ScopeGraph code says its trigger fires wherever it sits in the type, so its
// prose carries a NestedExample: the Example with the trigger moved one
// object deeper (pkg/diagnostics catalog_test pins that the twin exists).
// This feeds every twin through the real scan and asserts the code still
// fires. A rule that only looks at the root node passes its root Example and
// fails here, which is the "same test, one level deeper" detector this bug
// class has, run for every graph code instead of the ones someone remembered.
func TestDiagExamples_TriggerAtDepth(t *testing.T) {
	codes := make([]string, 0, len(diagnostics.Definitions))
	for code, definition := range diagnostics.Definitions {
		if definition.Scope == diagnostics.ScopeGraph && definition.NestedExample != "" {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	if len(codes) == 0 {
		t.Fatal("no NestedExample registered; the code rows should carry one per ScopeGraph code that has an Example")
	}
	for _, code := range codes {
		definition := diagnostics.Definitions[code]
		t.Run(code, func(t *testing.T) {
			r := setupInlineWith(t, map[string]string{"nested.ts": definition.NestedExample}, exampleOptionsFor(code))
			resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"nested.ts"}, IncludeEntryModules: true, CheckRouterRules: true})
			if resp.Error != "" {
				t.Fatalf("scanFiles: %s\n--- nested example ---\n%s", resp.Error, definition.NestedExample)
			}
			seen := map[string]bool{}
			var found *diagnostics.Diagnostic
			for i := range resp.Diagnostics {
				seen[resp.Diagnostics[i].Code] = true
				if resp.Diagnostics[i].Code == code {
					found = &resp.Diagnostics[i]
				}
			}
			if found == nil {
				t.Fatalf("NestedExample for %s did not emit %s one object deeper: the rule reaches the root only; codes seen: %v\n--- nested example ---\n%s",
					code, code, sortedKeys(seen), definition.NestedExample)
			}
			if found.Severity != definition.Severity {
				t.Errorf("%s severity at depth: fired %d, catalog says %d", code, found.Severity, definition.Severity)
			}
		})
	}
}
