package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const mockMarkerHeader = `import {createValidateFn, createGetValidationErrorsFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {CompTimeHints, InjectRunTypeId, InjectTypeFnArgs} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
declare const str: string;
declare const num: number;
declare function fakeOf<T>(id?: InjectTypeFnArgs<T, 'mock'>): T;
declare function like<T>(value: T, id?: InjectTypeFnArgs<T, 'mock'>): T;
declare function pair<A, B>(a?: InjectTypeFnArgs<A, 'mock'>, b?: InjectTypeFnArgs<B, 'mock'>): [A, B];
declare function pairOf<A, B>(x: A, y: B, a?: InjectTypeFnArgs<A, 'mock'>, b?: InjectTypeFnArgs<B, 'mock'>): [A, B];
declare function check<T>(fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): boolean;
declare function checkValue<T>(value: T, fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): boolean;
declare function mockFirst<T>(fns?: InjectTypeFnArgs<T, 'mock', 'validate'>): boolean;
declare function mockFirstValue<T>(value: T, fns?: InjectTypeFnArgs<T, 'mock', 'validate'>): boolean;
declare function idOnly<T>(id?: InjectRunTypeId<T>): T;
declare function idAndOptions<T>(options?: CompTimeHints<{mock?: {seed?: number}}>, id?: InjectRunTypeId<T>): T;
`

// mockSlots is what a marker slot injects: `type` is the type's own entry, anything else an operation's.
type mockSlots []string

// expectMockSlots checks, in every module mode, that each site injects its slots from modules that export them, and
// that the type's own entry loads exactly wantDeps.
func expectMockSlots(t *testing.T, code string, wantDeps []string, want ...mockSlots) {
	t.Helper()
	for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle, constants.ModuleModeAllModules} {
		t.Run(mode, func(t *testing.T) {
			session := setupInlineWith(t, map[string]string{"a.ts": mockMarkerHeader + code}, func(_ *program.Options, opts *resolver.Options) {
				opts.ModuleMode = mode
			})
			resp := scanWithModules(t, session, []string{"a.ts"})
			if len(resp.Sites) != len(want) {
				t.Fatalf("got %d sites, want %d: %+v", len(resp.Sites), len(want), resp.Sites)
			}
			for i, site := range resp.Sites {
				bindings := make([]string, 0, len(want[i]))
				for _, slot := range want[i] {
					bindings = append(bindings, slotBinding(slot, site.ID))
				}
				wantText := bindings[0]
				if len(bindings) > 1 {
					wantText = "[" + strings.Join(bindings, ", ") + "]"
				}
				if got := sourcerewrite.SlotBinding(site); got != wantText {
					t.Errorf("site %d injects %s, want %s", i, got, wantText)
				}
				for _, imported := range sourcerewrite.SiteImports(site) {
					source, ok := resp.EntryModules[imported.Basename]
					if !ok || moduleConsts(source)[imported.Binding] == nil {
						t.Errorf("site %d imports %s from %s, which does not export it", i, imported.Binding, imported.Basename)
					}
				}
				for _, unwanted := range []string{"formatTransform", "mock"} {
					if !slices.Contains(wantDeps, unwanted) && hasFamilyEntry(resp, unwanted) {
						t.Errorf("site %d brings %s in", i, unwanted)
					}
				}
				if !slices.Contains(want[i], "type") || len(wantDeps) == 0 {
					continue
				}
				var loaded []string
				_, deps := facadeDeps(t, resp, site.ID)
				for _, dep := range deps {
					if strings.HasSuffix(dep, "_"+site.ID) {
						loaded = append(loaded, dep)
					}
				}
				var wanted []string
				for _, operation := range wantDeps {
					wanted = append(wanted, slotBinding(operation, site.ID))
				}
				slices.Sort(loaded)
				slices.Sort(wanted)
				if !slices.Equal(loaded, wanted) {
					t.Errorf("site %d: the type entry loads %v, want %v", i, loaded, wanted)
				}
			}
		})
	}
}

func slotBinding(slot, id string) string {
	if slot == "type" {
		return constants.EntryBindingPrefix + id
	}
	return constants.EntryBindingPrefix + keyPrefixFor(slot) + id
}

var mockDeps = []string{"formatTransform", "mock"}

func TestMockMarker_Static(t *testing.T) {
	expectMockSlots(t, `createMockDataFn<string>(); fakeOf<number>(); pair<string, boolean>();`, mockDeps,
		mockSlots{"type"}, mockSlots{"type"}, mockSlots{"type"}, mockSlots{"type"})
	expectMockSlots(t, `check<string>(); mockFirst<number>();`, mockDeps, mockSlots{"validate", "type"}, mockSlots{"type", "validate"})
}

func TestMockMarker_Value(t *testing.T) {
	expectMockSlots(t, `createMockDataFn(str); like(num); pairOf(str, num);`, mockDeps,
		mockSlots{"type"}, mockSlots{"type"}, mockSlots{"type"}, mockSlots{"type"})
	expectMockSlots(t, `checkValue(str); mockFirstValue(num);`, mockDeps, mockSlots{"validate", "type"}, mockSlots{"type", "validate"})
}

func TestMockMarker_Schema(t *testing.T) {
	expectMockSlots(t, `const schema = TF.string({maxLength: 5}); createMockDataFn(schema);`, mockDeps, mockSlots{"type"}, mockSlots{"type"})
}

// The type graph alone loads no mock function; the options bag beside it still brings the transform.
func TestMockMarker_RunTypeIdHelpers(t *testing.T) {
	expectMockSlots(t, `idOnly<string>(); getRunTypeId(num);`, nil, mockSlots{"type"}, mockSlots{"type"})
	expectMockSlots(t, `idAndOptions<string>();`, []string{"formatTransform"}, mockSlots{"type"})
}

// TestMockMarker_ValidateKeepsItsOutput: 'mock' beside 'validate' changes nothing in validate's own module.
func TestMockMarker_ValidateKeepsItsOutput(t *testing.T) {
	for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle, constants.ModuleModeAllModules} {
		scan := func(code string) protocol.Response {
			session := setupInlineWith(t, map[string]string{"a.ts": mockMarkerHeader + code}, func(_ *program.Options, opts *resolver.Options) {
				opts.ModuleMode = mode
			})
			return scanWithModules(t, session, []string{"a.ts"})
		}
		alone, both := scan(`createValidateFn<string>();`), scan(`check<string>();`)
		basename := sourcerewrite.SiteImports(alone.Sites[0])[0].Basename
		if alone.EntryModules[basename] == "" || alone.EntryModules[basename] != both.EntryModules[basename] {
			t.Errorf("%s: validate's module moved:\n%s\n%s", mode, alone.EntryModules[basename], both.EntryModules[basename])
		}
		for name := range alone.EntryModules {
			if strings.Contains(name, keyPrefixFor("mock")) || strings.HasSuffix(name, "/mk") {
				t.Errorf("%s: a site without 'mock' loads %s", mode, name)
			}
		}
	}
}

// TestMockMarker_EntriesByKind: an unformatted atomic type gets a mock function, another one a missing stub.
func TestMockMarker_EntriesByKind(t *testing.T) {
	resp := scopeScan(t, mockMarkerHeader+`createMockDataFn<string>(); createMockDataFn<number>(); createMockDataFn<boolean>();
createMockDataFn<string[]>(); createMockDataFn<{a: string}>(); createMockDataFn<TF.Lowercase>();`)
	covered := 0
	for _, key := range familyEntryKeys(resp, "mock") {
		if resp.EntryModules[key] != "export const "+constants.EntryBindingPrefix+key+"=[3,,,'"+key+"'];\n" {
			covered++
		}
	}
	if len(resp.Diagnostics) > 0 || covered != 3 {
		t.Errorf("got %d mock functions, want 3, and diagnostics %+v", covered, resp.Diagnostics)
	}
}

func diagCount(resp protocol.Response, code string) int {
	count := 0
	for _, diagnostic := range resp.Diagnostics {
		if diagnostic.Code == code {
			count++
		}
	}
	return count
}

func TestMockMarker_BrokenFormatReportedOnce(t *testing.T) {
	for name, code := range map[string]string{
		"mock":            `fakeOf<Code>();`,
		"validate + mock": `check<Code>();`,
		"mock + validate": `mockFirst<Code>();`,
		"value":           `checkValue(code);`,
	} {
		t.Run(name, func(t *testing.T) {
			resp := scopeScan(t, mockMarkerHeader+tooLongSamples+"\ndeclare const code: Code;\n"+code)
			if count := diagCount(resp, diagnostics.CodeFMTSampleBounds); count != 1 {
				t.Errorf("reported %d times: %+v", count, resp.Diagnostics)
			}
		})
	}
}

func TestMockMarker_WrongNames(t *testing.T) {
	twice := scopeScan(t, mockMarkerHeader+`declare function twice<T>(fns?: InjectTypeFnArgs<T, 'mock', 'mock'>): T;
twice<string>();`)
	if diagCount(twice, diagnostics.CodeMarkerDuplicateFnKey) != 1 {
		t.Errorf("'mock' twice: %+v", twice.Diagnostics)
	}
	unknown := scopeScan(t, mockMarkerHeader+`declare function mok<T>(fns?: InjectTypeFnArgs<T, 'mok'>): T;
mok<string>();`)
	if found := findDiag(unknown, diagnostics.CodeMarkerUnresolvedFnName); found == nil || !strings.Contains(strings.Join(found.Args, " "), "`mock`") {
		t.Errorf("'mok': %+v", unknown.Diagnostics)
	}
}

// TestMockMarker_TwoMarkersBrokenFormat pins what two separate markers of one call report.
func TestMockMarker_TwoMarkersBrokenFormat(t *testing.T) {
	resp := scopeScan(t, mockMarkerHeader+tooLongSamples+`
declare function both<T>(a?: InjectTypeFnArgs<T, 'validate'>, b?: InjectTypeFnArgs<T, 'mock'>): T;
both<Code>();`)
	if count := diagCount(resp, diagnostics.CodeFMTSampleBounds); count != 1 {
		t.Errorf("reported %d times: %+v", count, resp.Diagnostics)
	}
}
