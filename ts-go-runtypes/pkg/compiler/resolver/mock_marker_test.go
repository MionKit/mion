package resolver_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const mockMarkerHeader = `import {createValidateFn, createGetValidationErrorsFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {CompTimeHints, InjectRunTypeId, InjectTypeFnArgs, RunType} from '@mionjs/run-types';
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
declare function likeSchema<T>(schema: RunType<T>, id?: InjectTypeFnArgs<T, 'mock'>): T;
declare function encodeAndMock<T>(fns?: InjectTypeFnArgs<T, 'jsonEncoder', 'mock'>): T;
declare function errorsAndMock<T>(fns?: InjectTypeFnArgs<T, 'validationErrors', 'mock'>): T;
declare function errorsAndMockValue<T>(value: T, fns?: InjectTypeFnArgs<T, 'validationErrors', 'mock'>): T;
declare function idAndOptionsValue<T>(value: T, options?: CompTimeHints<{mock?: {seed?: number}}>, id?: InjectRunTypeId<T>): T;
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
			resp := scanMockMarker(t, mode, code)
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

var mockDeps = []string{"formatTransform", "mock", "validate"}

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
	expectMockSlots(t, `const schema = TF.string({maxLength: 5}); createMockDataFn(schema); likeSchema(schema);`, mockDeps,
		mockSlots{"type"}, mockSlots{"type"}, mockSlots{"type"})
}

// The type graph alone loads no mock function; the options bag beside it still brings the transform and the validator.
func TestMockMarker_RunTypeIdHelpers(t *testing.T) {
	expectMockSlots(t, `idOnly<string>(); getRunTypeId(num);`, nil, mockSlots{"type"}, mockSlots{"type"})
	expectMockSlots(t, `idAndOptions<string>(); idAndOptionsValue(num);`, []string{"formatTransform", "validate"}, mockSlots{"type"}, mockSlots{"type"})
}

// TestMockMarker_ValidateKeepsItsOutput: 'mock' beside 'validate' changes nothing in validate's own module.
func TestMockMarker_ValidateKeepsItsOutput(t *testing.T) {
	for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle, constants.ModuleModeAllModules} {
		for name, pair := range map[string][2]string{
			"static": {`createValidateFn<string>();`, `check<string>();`},
			"value":  {`createValidateFn(str);`, `checkValue(str);`},
		} {
			alone, both := scanMockMarker(t, mode, pair[0]), scanMockMarker(t, mode, pair[1])
			basename := sourcerewrite.SiteImports(alone.Sites[0])[0].Basename
			if alone.EntryModules[basename] == "" || alone.EntryModules[basename] != both.EntryModules[basename] {
				t.Errorf("%s, %s: validate's module moved:\n%s\n%s", mode, name, alone.EntryModules[basename], both.EntryModules[basename])
			}
			for module := range alone.EntryModules {
				if strings.Contains(module, keyPrefixFor("mock")) || strings.HasSuffix(module, "/mk") {
					t.Errorf("%s, %s: a site without 'mock' loads %s", mode, name, module)
				}
			}
		}
	}
}

// TestMockMarker_SeveralNamesWithoutMock pins the modules of a marker that names several functions and no 'mock'.
func TestMockMarker_SeveralNamesWithoutMock(t *testing.T) {
	for mode, want := range map[string][]string{
		constants.ModuleModeDefault:    nil,
		constants.ModuleModeAllSingle:  {"fns/val", "fns/verr"},
		constants.ModuleModeAllModules: nil,
	} {
		for _, code := range []string{`two<string>();`, `twoValue(str);`} {
			site := scanMockMarker(t, mode, `declare function two<T>(fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors'>): T;
declare function twoValue<T>(value: T, fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors'>): T;
`+code).Sites[0]
			if !slices.Equal(site.Modules, want) || (want == nil) != (site.Module == "") {
				t.Errorf("%s, %s: module %q, modules %v, want %v", mode, code, site.Module, site.Modules, want)
			}
		}
	}
}

func scanMockMarker(t *testing.T, mode, code string) protocol.Response {
	t.Helper()
	return scanWithModules(t, setupInlineMode(t, map[string]string{"a.ts": mockMarkerHeader + code}, mode), []string{"a.ts"})
}

// TestMockMarker_FormEquivalence: a type and a value of it give one id and one demand.
func TestMockMarker_FormEquivalence(t *testing.T) {
	for _, pair := range [][2]string{
		{`createMockDataFn<string>();`, `createMockDataFn(str);`},
		{`fakeOf<string>();`, `like(str);`},
		{`check<string>();`, `checkValue(str);`},
	} {
		static, value := scanMockMarker(t, constants.ModuleModeDefault, pair[0]).Sites[0], scanMockMarker(t, constants.ModuleModeDefault, pair[1]).Sites[0]
		if static.ID != value.ID || !reflect.DeepEqual(static.FnIds, value.FnIds) || !reflect.DeepEqual(static.Demand, value.Demand) {
			t.Errorf("%s and %s differ:\n%+v\n%+v", pair[0], pair[1], static, value)
		}
	}
}

// TestMockMarker_EntriesByKind: every type here gets a mock function, a formatted list too.
func TestMockMarker_EntriesByKind(t *testing.T) {
	resp := scopeScan(t, mockMarkerHeader+`createMockDataFn<string>(); createMockDataFn<number>(); createMockDataFn<boolean>();
declare const tag: unique symbol; declare const list: string[]; declare const obj: {a: string};
createMockDataFn(str); createMockDataFn(list); createMockDataFn(obj);
createMockDataFn<string[]>(); createMockDataFn<[string, number?, ...boolean[]]>();
createMockDataFn<{a: string}[]>(); createMockDataFn<{a: string}>(); createMockDataFn<{a: Date}>(); createMockDataFn<TF.Lowercase>(); createMockDataFn<typeof tag>(); createMockDataFn<TF.FormattedArray<string[], {contains: string}>>();`)
	if covered := len(mockFunctionKeys(resp)); len(resp.Diagnostics) > 0 || covered != 11 {
		t.Errorf("got %d mock functions, want 11, and diagnostics %+v", covered, resp.Diagnostics)
	}
}

// mockFunctionKeys are the mock entries that hold a function: a missing stub starts with a number, not its family tag.
func mockFunctionKeys(resp protocol.Response) []string {
	var keys []string
	for _, key := range familyEntryKeys(resp, "mock") {
		entry := moduleConsts(resp.EntryModules[key])[constants.EntryBindingPrefix+key]
		if ast.IsStringLiteral(entry.AsArrayLiteralExpression().Elements.Nodes[0]) {
			keys = append(keys, key)
		}
	}
	return keys
}

func TestMockMarker_BrokenFormatReportedOnce(t *testing.T) {
	for name, code := range map[string]string{
		"mock":            `fakeOf<Code>();`,
		"validate + mock": `check<Code>();`,
		"mock + validate": `mockFirst<Code>();`,
		"value":           `checkValue(code);`,
		// No other function here checks the samples.
		"errors + mock":        `errorsAndMock<Code>();`,
		"errors + mock, value": `errorsAndMockValue(code);`,
		"encoder + mock":       `encodeAndMock<Code>();`,
		"id + options":         `idAndOptions<Code>();`,
		"id + options, value":  `idAndOptionsValue(code);`,
	} {
		t.Run(name, func(t *testing.T) {
			resp := scopeScan(t, mockMarkerHeader+tooLongSamples+"\ndeclare const code: Code;\n"+code)
			if count := countCode(resp.Diagnostics, diagnostics.CodeFMTSampleBounds); count != 1 {
				t.Errorf("reported %d times: %+v", count, resp.Diagnostics)
			}
		})
	}
}

func TestMockMarker_WrongNames(t *testing.T) {
	for _, call := range []string{`<string>();`, `(str);`} {
		twice := scopeScan(t, mockMarkerHeader+`declare function twice<T>(value?: T, fns?: InjectTypeFnArgs<T, 'mock', 'mock'>): T;
twice`+call)
		if countCode(twice.Diagnostics, diagnostics.CodeMarkerDuplicateFnKey) != 1 {
			t.Errorf("'mock' twice%s: %+v", call, twice.Diagnostics)
		}
		unknown := scopeScan(t, mockMarkerHeader+`declare function mok<T>(value?: T, fns?: InjectTypeFnArgs<T, 'mok'>): T;
mok`+call)
		if found := findDiag(unknown, diagnostics.CodeMarkerUnresolvedFnName); found == nil || !strings.Contains(strings.Join(found.Args, " "), "`mock`") {
			t.Errorf("'mok'%s: %+v", call, unknown.Diagnostics)
		}
	}
}

// TestMockMarker_TwoMarkersBrokenFormat pins what two separate markers of one call report.
func TestMockMarker_TwoMarkersBrokenFormat(t *testing.T) {
	for _, call := range []string{`<Code>();`, `(code);`} {
		resp := scopeScan(t, mockMarkerHeader+tooLongSamples+`
declare const code: Code;
declare function both<T>(value?: T, a?: InjectTypeFnArgs<T, 'validate'>, b?: InjectTypeFnArgs<T, 'mock'>): T;
both`+call)
		if count := countCode(resp.Diagnostics, diagnostics.CodeFMTSampleBounds); count != 1 {
			t.Errorf("both%s reported %d times: %+v", call, count, resp.Diagnostics)
		}
	}
}
