package resolver_test

// Pins the createMockDataFn fmt demand: a mock-shaped reflection site (a
// signature with a CompTimeHints options param) demands the fmt
// (formatTransform) family alongside the runtype graph — riding the facade's
// SoftDeps — so generated mocks resolve declared format transforms without a
// separate createFormatTransformFn call site. Plain getRunTypeId reflection
// stays fmt-free (the demand keys off the signature shape, not reflection
// itself).

import (
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// moduleBasenames lists every emitted entry-module basename, sorted — for
// failure messages only.
func moduleBasenames(resp protocol.Response) []string {
	names := make([]string, 0, len(resp.EntryModules))
	for basename := range resp.EntryModules {
		names = append(names, basename)
	}
	sort.Strings(names)
	return names
}

// TestMockSite_DemandsFormatTransform: a createMockDataFn site demands the fmt family, and the reflection facade
// soft-imports the entry so the injected import loads it.
func TestMockSite_DemandsFormatTransform(t *testing.T) {
	resp := scopeScan(t, `import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {Lowercase} from '@mionjs/run-types/formats';
type Tag = Lowercase<{maxLength: 12}>;
export const mock = createMockDataFn<Tag>();
`)
	fmtKeys := familyEntryKeys(resp, "formatTransform")
	if len(fmtKeys) == 0 {
		t.Fatal("a createMockDataFn site must demand the fmt family for its type")
	}
	rootID := strings.SplitN(fmtKeys[0], "_", 2)[1]
	facade := reflectionModule(resp, rootID)
	if facade == "" {
		t.Fatalf("no reflection facade module for mock root %q (basenames: %v)", rootID, moduleBasenames(resp))
	}
	if !strings.Contains(facade, fmtKeys[0]) {
		t.Errorf("the facade must import the fmt entry %q as a soft dep, got: %s", fmtKeys[0], facade)
	}
}

// TestGetRunTypeId_NoFormatTransformDemand — plain reflection does NOT inherit
// the mock site's fmt demand: the signal is the CompTimeHints options param on
// the callee's signature, which getRunTypeId does not have.
func TestGetRunTypeId_NoFormatTransformDemand(t *testing.T) {
	resp := scopeScan(t, `import {getRunTypeId} from '@mionjs/run-types';
import type {Lowercase} from '@mionjs/run-types/formats';
type Tag = Lowercase<{maxLength: 12}>;
export const id = getRunTypeId<Tag>();
`)
	if hasFamilyEntry(resp, "formatTransform") {
		t.Errorf("getRunTypeId must not demand fmt entries, got %v", familyEntryKeys(resp, "formatTransform"))
	}
}

const mockFacadeTypes = `import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
type Low = TF.String<{transform: {lowercase: true}; mockSamples: ['ABC']}>;
type Up = TF.String<{transform: {uppercase: true}; mockSamples: ['abc']}>;
type Trim = TF.String<{transform: {trim: true}; mockSamples: [' a ']}>;
declare const low: Low;
declare const up: Up;
declare const trim: Trim;
declare const num: number;
declare const flag: boolean;
declare const big: bigint;
`

// The marker coverage pairs: each source once with explicit types, once with values.
const (
	onePlainThreeMocksStatic = mockFacadeTypes + `export const plain = getRunTypeId<number>();
export const mocks = [createMockDataFn<Low>(), createMockDataFn<Up>(), createMockDataFn<Trim>()];
`
	onePlainThreeMocksReflect = mockFacadeTypes + `export const plain = getRunTypeId(num);
export const mocks = [createMockDataFn(low), createMockDataFn(up), createMockDataFn(trim)];
`
	threePlainTwoMocksStatic = mockFacadeTypes + `export const plain = [getRunTypeId<number>(), getRunTypeId<boolean>(), getRunTypeId<bigint>()];
export const mocks = [createMockDataFn<Low>(), createMockDataFn<Up>()];
`
	threePlainTwoMocksReflect = mockFacadeTypes + `export const plain = [getRunTypeId(num), getRunTypeId(flag), getRunTypeId(big)];
export const mocks = [createMockDataFn(low), createMockDataFn(up)];
`
)

// assertMockFacadeDeps: each mock entry lists its own transform only, and plain entries share `rtL` when hoisted.
func assertMockFacadeDeps(t *testing.T, code string, wantMocks int, wantHoist bool) {
	t.Helper()
	for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle} {
		for _, emit := range []constants.EmitMode{constants.EmitCode, constants.EmitTS} {
			t.Run(mode+"/"+string(emit), func(t *testing.T) {
				session := setupInlineWith(t, map[string]string{"a.ts": code}, func(_ *program.Options, opts *resolver.Options) {
					opts.ModuleMode = mode
					opts.EmitMode = emit
				})
				resp := scanWithModules(t, session, []string{"a.ts"})
				mocks := 0
				for _, site := range resp.Sites {
					source, deps := facadeDeps(t, resp, site.ID)
					if got := strings.Contains(source, "const rtL="); got != wantHoist {
						t.Errorf("shared rtL = %v, want %v:\n%s", got, wantHoist, source)
					}
					if len(site.Demand) == 0 {
						if strings.Contains(deps, keyPrefixFor("formatTransform")) || (deps == "rtL") != wantHoist {
							t.Errorf("plain entry %s has deps %q (shared: %v)", site.ID, deps, wantHoist)
						}
						continue
					}
					mocks++
					own := constants.EntryBindingPrefix + keyPrefixFor("formatTransform") + site.ID
					if !strings.HasPrefix(deps, "()=>[") || !strings.Contains(deps, own) || strings.Count(deps, keyPrefixFor("formatTransform")) != 1 {
						t.Errorf("mock entry %s has deps %q, want its own %s only", site.ID, deps, own)
					}
				}
				if mocks != wantMocks {
					t.Errorf("got %d mock sites, want %d", mocks, wantMocks)
				}
			})
		}
	}
}

// facadeDeps returns the module holding rootID's facade and the facade's deps slot, in either output form.
func facadeDeps(t *testing.T, resp protocol.Response, rootID string) (source, deps string) {
	t.Helper()
	forms := []struct{ head, end string }{
		{"export const " + constants.EntryBindingPrefix + rootID + "=[5,", ",,"},
		{"export const " + constants.EntryBindingPrefix + rootID + ": RunTypeFacadeEntry={entryKind:5,deps:", ",key:"},
	}
	for _, source := range resp.EntryModules {
		for _, form := range forms {
			if _, rest, ok := strings.Cut(source, form.head); ok {
				deps, _, _ := strings.Cut(rest, form.end)
				return source, deps
			}
		}
	}
	t.Fatalf("no reflection entry for %s in %v", rootID, moduleBasenames(resp))
	return "", ""
}

func TestMockSites_EachListsItsOwnTransform_Static(t *testing.T) {
	assertMockFacadeDeps(t, onePlainThreeMocksStatic, 3, false)
}

func TestMockSites_EachListsItsOwnTransform_Reflect(t *testing.T) {
	assertMockFacadeDeps(t, onePlainThreeMocksReflect, 3, false)
}

func TestMockSites_PlainRootsStillShareTheirDeps_Static(t *testing.T) {
	assertMockFacadeDeps(t, threePlainTwoMocksStatic, 2, true)
}

func TestMockSites_PlainRootsStillShareTheirDeps_Reflect(t *testing.T) {
	assertMockFacadeDeps(t, threePlainTwoMocksReflect, 2, true)
}
