package resolver_test

// Pins the createMockDataFn fmt demand: a mock-shaped reflection site (a
// signature with a CompTimeHints options param) demands the fmt
// (formatTransform) family alongside the runtype graph — riding the facade's
// SoftDeps — so generated mocks resolve declared format transforms without a
// separate createFormatTransformFn call site. Plain getRunTypeId reflection
// stays fmt-free (the demand keys off the signature shape, not reflection
// itself).

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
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
					shared, deps := facadeDeps(t, resp, site.ID)
					var transforms []string
					for _, dep := range deps {
						if strings.HasPrefix(dep, constants.EntryBindingPrefix+keyPrefixFor("formatTransform")) {
							transforms = append(transforms, dep)
						}
					}
					var want []string
					wantShared := wantHoist
					if len(site.Demand) > 0 {
						mocks++
						want = []string{constants.EntryBindingPrefix + keyPrefixFor("formatTransform") + site.ID}
						wantShared = false
					}
					if !slices.Equal(transforms, want) || shared != wantShared || len(deps) != len(want)+1 {
						t.Errorf("entry %s: deps %v shared %v, want transforms %v shared %v", site.ID, deps, shared, want, wantShared)
					}
				}
				if mocks != wantMocks {
					t.Errorf("got %d mock sites, want %d", mocks, wantMocks)
				}
			})
		}
	}
}

// facadeDeps returns the names in the deps list of rootID's facade, and whether that list is the shared `rtL`.
func facadeDeps(t *testing.T, resp protocol.Response, rootID string) (shared bool, deps []string) {
	t.Helper()
	for _, source := range resp.EntryModules {
		consts := moduleConsts(source)
		facade := consts[constants.EntryBindingPrefix+rootID]
		if facade == nil {
			continue
		}
		thunk := depsSlot(facade)
		if thunk != nil && ast.IsIdentifier(thunk) {
			shared = thunk.Text() == "rtL"
			thunk = consts[thunk.Text()]
		}
		if thunk == nil || !ast.IsArrowFunction(thunk) {
			t.Fatalf("no deps list on the entry of %s", rootID)
		}
		for _, dep := range thunk.AsArrowFunction().Body.AsArrayLiteralExpression().Elements.Nodes {
			deps = append(deps, dep.Text())
		}
		return shared, deps
	}
	t.Fatalf("no reflection entry for %s in %v", rootID, moduleBasenames(resp))
	return false, nil
}

// moduleConsts maps each top-level const of a generated module to its initializer.
func moduleConsts(text string) map[string]*ast.Node {
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/module.ts", Path: tspath.Path("/module.ts")}, text, core.ScriptKindTS)
	consts := map[string]*ast.Node{}
	for _, statement := range sourceFile.Statements.Nodes {
		if !ast.IsVariableStatement(statement) {
			continue
		}
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
			consts[declaration.Name().Text()] = declaration.Initializer()
		}
	}
	return consts
}

// depsSlot is slot 1 of a tuple entry, or the `deps` member of a typed one.
func depsSlot(entry *ast.Node) *ast.Node {
	if ast.IsArrayLiteralExpression(entry) {
		return entry.AsArrayLiteralExpression().Elements.Nodes[1]
	}
	for _, member := range entry.AsObjectLiteralExpression().Properties.Nodes {
		if member.Name().Text() == "deps" {
			return member.Initializer()
		}
	}
	return nil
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
