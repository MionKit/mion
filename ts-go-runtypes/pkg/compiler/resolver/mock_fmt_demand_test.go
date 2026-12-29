package resolver_test

// Pins what a createMockDataFn site loads beside the runtype graph: its type's fmt (formatTransform), mock and
// validate functions, as SoftDeps of the type's own entry, so a mock needs no createFormatTransformFn call. Plain getRunTypeId loads none.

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

// TestGetRunTypeId_NoFormatTransformDemand: plain reflection does not inherit the mock site's demand.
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

// assertMockFacadeDeps: a mock entry lists only its own transform, mock function and validator; plain entries share `rtL` when hoisted.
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
					var own []string
					for _, dep := range deps {
						if strings.HasSuffix(dep, "_"+site.ID) {
							own = append(own, dep)
						}
					}
					var want []string
					wantShared := wantHoist
					if len(site.Demand) > 0 {
						mocks++
						want = []string{slotBinding("formatTransform", site.ID), slotBinding("mock", site.ID), slotBinding("validate", site.ID)}
						slices.Sort(want)
						slices.Sort(own)
						wantShared = false
					}
					if !slices.Equal(own, want) || shared != wantShared || len(deps) != len(want)+1 {
						t.Errorf("entry %s: deps %v shared %v, want its own %v shared %v", site.ID, deps, shared, want, wantShared)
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

const nestedTransformTypes = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import {overrideFormatTransform, type TypeFormat} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type Low = TF.String<{maxLength: 41; transform: {lowercase: true}; mockSamples: ['A']}>;
type Later = TF.String<{maxLength: 42; transform: {trim: true}; mockSamples: ['A']}>;
type Mail = TypeFormat<string, 'email', {localPart: {maxLength: 43; mockSamples: ['A']; transform: {lowercase: true}}}, never>;
type Unmocked = TF.String<{maxLength: 44; transform: {trim: true}; mockSamples: ['A']}>;
type Plain = TF.String<{maxLength: 45; mockSamples: ['A']}>;
type Own = TF.String<{maxLength: 46; transform: {trim: true}; mockSamples: ['A']}>;
overrideFormatTransform<Own>((value) => value);
interface Holder {low: Low; list: Low[]; later: Promise<Later>; byKey: Map<string, Mail>; plain: Plain; own: Own; call(arg: Unmocked): Unmocked}
declare const holder: Holder;
export const lone = [createMockDataFn<Low>(), createMockDataFn<Later>(), createMockDataFn<Mail>()];
`

// A mock loads the transform of each rewriting string it can draw: no parameter, no return type, no overridden string.
func TestMockSite_LoadsNestedTransforms(t *testing.T) {
	for name, call := range map[string]string{"static": "createMockDataFn<Holder>()", "reflect": "createMockDataFn(holder)"} {
		for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle, constants.ModuleModeAllModules} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				session := setupInlineWith(t, map[string]string{"a.ts": nestedTransformTypes + "export const mock = " + call + ";\n"}, func(_ *program.Options, opts *resolver.Options) {
					opts.ModuleMode = mode
				})
				resp := scanWithModules(t, session, []string{"a.ts"})
				var mocks []string
				for _, site := range resp.Sites {
					if len(site.Demand) > 0 && site.Demand[0].LoadedByTypeEntry {
						mocks = append(mocks, site.ID)
					}
				}
				if len(mocks) != 4 {
					t.Fatalf("got %d mock sites, want 4", len(mocks))
				}
				want := []string{slotBinding("formatTransform", mocks[3])}
				for _, id := range mocks[:3] {
					want = append(want, slotBinding("formatTransform", id))
				}
				_, deps := facadeDeps(t, resp, mocks[3])
				prefix := strings.TrimSuffix(want[0], mocks[3])
				got := slices.DeleteFunc(deps, func(dep string) bool { return !strings.HasPrefix(dep, prefix) })
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Errorf("transforms loaded: %v, want %v", got, want)
				}
			})
		}
	}
}

// Only a formatted list or object that is overridden, or holds an overridden type, gets the transformOverride flag.
func TestMockRows_FlagOwnTransformOverride(t *testing.T) {
	const types = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import {overrideFormatTransform} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type List = TF.FormattedArray<string[], {minItems: 2}>;
type Text = TF.String<{maxLength: 47}>;
type Bare = {a: number};
type Bares = TF.FormattedArray<Bare[], {minItems: 1}>;
`
	const mocks = "export const mocks = [createMockDataFn<List>(), createMockDataFn<Text>(), createMockDataFn<Bare>(), createMockDataFn<{list: Bares}>()];\n"
	flags := func(overrides string) int {
		count := 0
		for _, source := range scopeScan(t, types+overrides+mocks).EntryModules {
			count += strings.Count(source, "transformOverride")
		}
		return count
	}
	if got := flags(""); got != 0 {
		t.Errorf("no override: %d flags, want none", got)
	}
	if got := flags("overrideFormatTransform<Text>((value) => value);\n"); got != 0 {
		t.Errorf("a string in no formatted list overridden: %d flags, want none", got)
	}
	if got := flags("overrideFormatTransform<Bare>((value) => value);\n"); got != 1 {
		t.Errorf("the items of a formatted list overridden: %d flags, want 1", got)
	}
	if got := flags("overrideFormatTransform<List>((value) => value);\n"); got != 1 {
		t.Errorf("a formatted list overridden: %d flags, want 1", got)
	}
}
