package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const mockValidatorTypes = `import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
interface Inner {call(): void; text: string}
interface Holder {id: number; inner: Inner; tag: symbol; later: Promise<string>}
type Key = symbol;
declare const holder: Holder;
declare const key: Key;
`

// The marker coverage pairs: static and value calls.
var mockValidatorCalls = map[string][2]string{
	"static": {"[createMockDataFn<Holder>(), createMockDataFn<Key>()]", "[createValidateFn<Holder>(), createValidateFn<Key>()]"},
	"value":  {"[createMockDataFn(holder), createMockDataFn(key)]", "[createValidateFn(holder), createValidateFn(key)]"},
}

func scanMockValidator(t *testing.T, sources map[string]string, cacheDir string) protocol.Response {
	t.Helper()
	session := setupInlineWith(t, sources, func(programOpts *program.Options, opts *resolver.Options) {
		programOpts.SingleThreaded = true
		opts.SingleThreaded = true
		opts.CacheDir = cacheDir
	})
	files := []string{"a.ts"}
	if _, two := sources["b.ts"]; two {
		files = append(files, "b.ts")
	}
	return scanWithModules(t, session, files)
}

// validatorFindings lists every finding of the validate family as `code severity file args`, by file so a moved line does not count.
func validatorFindings(resp protocol.Response) []string {
	var found []string
	for _, diag := range resp.Diagnostics {
		if strings.HasPrefix(diag.Code, "validate-") {
			found = append(found, fmt.Sprintf("%s %v %s %v", diag.Code, diag.Severity, diag.Site.FilePath[strings.LastIndex(diag.Site.FilePath, "/")+1:], diag.Args))
		}
	}
	slices.Sort(found)
	return found
}

func TestMockSite_LoadsItsValidatorWithoutItsFindings(t *testing.T) {
	for name, calls := range mockValidatorCalls {
		t.Run(name, func(t *testing.T) {
			resp := scanMockValidator(t, map[string]string{"a.ts": mockValidatorTypes + "export const mocks = " + calls[0] + ";\n"}, "")
			if found := validatorFindings(resp); len(found) > 0 {
				t.Errorf("a mock alone reports on its validator: %v", found)
			}
			for _, site := range resp.Sites {
				if _, deps := facadeDeps(t, resp, site.ID); !slices.Contains(deps, slotBinding("validate", site.ID)) {
					t.Errorf("the entry of %s does not load its validator: %v", site.ID, deps)
				}
			}
		})
	}
}

// A validator written by the user keeps every finding, whether or not the same type is mocked, on a cold and a warm cache.
func TestMockSite_HidesNoFindingOfAWrittenValidator(t *testing.T) {
	for name, calls := range mockValidatorCalls {
		mocks, validators := "export const mocks = "+calls[0]+";\n", "export const checks = "+calls[1]+";\n"
		want := validatorFindings(scanMockValidator(t, map[string]string{"a.ts": mockValidatorTypes + validators}, ""))
		if len(want) < 3 {
			t.Fatalf("%s: the validators alone report too little: %v", name, want)
		}
		mocksOnly := map[string]string{"a.ts": mockValidatorTypes + mocks}
		for place, sources := range map[string]map[string]string{
			"same file":  {"a.ts": mockValidatorTypes + mocks + validators},
			"other file": {"a.ts": mockValidatorTypes + validators, "b.ts": mockValidatorTypes + mocks},
		} {
			t.Run(name+"/"+place, func(t *testing.T) {
				cacheDir := t.TempDir()
				// Mocks only first, so the cached validator entries come from a build that reported nothing.
				scanMockValidator(t, mocksOnly, cacheDir)
				for _, build := range []struct{ title, cacheDir string }{{"cold", ""}, {"after a mock-only build", cacheDir}, {"warm", cacheDir}} {
					if got := validatorFindings(scanMockValidator(t, sources, build.cacheDir)); !slices.Equal(got, want) {
						t.Errorf("%s:\n got %v\nwant %v", build.title, got, want)
					}
				}
			})
		}
	}
}

func TestMockSite_LoadsNoValidatorForScriptc(t *testing.T) {
	for name, calls := range mockValidatorCalls {
		t.Run(name, func(t *testing.T) {
			session := setupInlineWith(t, map[string]string{"a.ts": mockValidatorTypes + "export const mocks = " + calls[0] + ";\n"}, func(_ *program.Options, opts *resolver.Options) {
				opts.EmitMode = constants.EmitTS
				opts.Target = constants.TargetScriptc
				opts.FixedTuples = true
			})
			resp := scanWithModules(t, session, []string{"a.ts"})
			for _, site := range resp.Sites {
				if _, deps := facadeDeps(t, resp, site.ID); slices.Contains(deps, slotBinding("validate", site.ID)) {
					t.Errorf("the entry of %s loads a validator: %v", site.ID, deps)
				}
			}
		})
	}
}

// One marker that names the validator beside the mock keeps its findings, in either order and in two markers.
func TestMockSite_HidesNoFindingOfAMarkerWithBoth(t *testing.T) {
	helpers := mockValidatorTypes + `import type {InjectTypeFnArgs} from '@mionjs/run-types';
declare function alone<T>(fns?: InjectTypeFnArgs<T, 'validate'>): void;
declare function validateFirst<T>(fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): void;
declare function mockFirst<T>(fns?: InjectTypeFnArgs<T, 'mock', 'validate'>): void;
declare function two<T>(mock?: InjectTypeFnArgs<T, 'mock'>, validate?: InjectTypeFnArgs<T, 'validate'>): void;
declare function aloneOf<T>(value: T, fns?: InjectTypeFnArgs<T, 'validate'>): void;
declare function validateFirstOf<T>(value: T, fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): void;
declare function mockFirstOf<T>(value: T, fns?: InjectTypeFnArgs<T, 'mock', 'validate'>): void;
declare function twoOf<T>(value: T, mock?: InjectTypeFnArgs<T, 'mock'>, validate?: InjectTypeFnArgs<T, 'validate'>): void;
`
	for form, call := range map[string]string{"static": "%s<Holder>(); %s<Key>();", "value": "%sOf(holder); %sOf(key);"} {
		findings := func(helper string) []string {
			code := helpers + fmt.Sprintf(call, helper, helper)
			return validatorFindings(scanMockValidator(t, map[string]string{"a.ts": code}, ""))
		}
		want := findings("alone")
		if len(want) < 3 {
			t.Fatalf("%s: the validator alone reports too little: %v", form, want)
		}
		for _, helper := range []string{"validateFirst", "mockFirst", "two"} {
			if got := findings(helper); !slices.Equal(got, want) {
				t.Errorf("%s %s:\n got %v\nwant %v", form, helper, got, want)
			}
		}
	}
}
