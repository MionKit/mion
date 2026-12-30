package resolver_test

// Pins what a createMockDataFn site adds to its type's own entry: the mock and validate functions. The mock function loads
// a format transform only where it hands on a whole value from user code. Plain getRunTypeId loads none.

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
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

// A string's rewrite is inside the mock function, so its transform function would be loaded for nobody.
func TestMockSite_LoadsNoTransformOfAString(t *testing.T) {
	const types = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {Lowercase} from '@mionjs/run-types/formats';
type Tag = Lowercase<{maxLength: 12}>;
declare const tag: {tag: Tag; tags: Tag[]};
`
	for name, code := range map[string]string{
		"static":  "export const mocks = [createMockDataFn<Tag>(), createMockDataFn<{tag: Tag; tags: Tag[]}>()];\n",
		"reflect": "export const mocks = [createMockDataFn(tag.tag), createMockDataFn(tag)];\n",
	} {
		t.Run(name, func(t *testing.T) {
			resp := scopeScan(t, types+code)
			if hasFamilyEntry(resp, "formatTransform") {
				t.Errorf("transforms loaded: %v, want none", familyEntryKeys(resp, "formatTransform"))
			}
		})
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

// assertMockFacadeDeps: a mock entry lists only its own functions; plain entries share `rtL` when hoisted.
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
						want = []string{slotBinding("mock", site.ID), slotBinding("validate", site.ID)}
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

func TestMockSites_EachListsItsOwnFunctions_Static(t *testing.T) {
	assertMockFacadeDeps(t, onePlainThreeMocksStatic, 3, false)
}

func TestMockSites_EachListsItsOwnFunctions_Reflect(t *testing.T) {
	assertMockFacadeDeps(t, onePlainThreeMocksReflect, 3, false)
}

func TestMockSites_PlainRootsStillShareTheirDeps_Static(t *testing.T) {
	assertMockFacadeDeps(t, threePlainTwoMocksStatic, 2, true)
}

func TestMockSites_PlainRootsStillShareTheirDeps_Reflect(t *testing.T) {
	assertMockFacadeDeps(t, threePlainTwoMocksReflect, 2, true)
}

const handedOnTypes = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import {overrideFormatTransform} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
type Low = TF.String<{maxLength: 41; transform: {lowercase: true}; mockSamples: ['A']}>;
type Lows = TF.FormattedArray<Low[], {minItems: 1}>;
type Own = TF.String<{maxLength: 46; transform: {trim: true}; mockSamples: ['A']}>;
overrideFormatTransform<Own>((value) => value);
interface Holder {lows: Lows; list: Low[]; own: Own}
declare const holder: Holder;
declare const own: Own;
`

// exportedEntries are the names of a family's entries, in any module mode.
func exportedEntries(resp protocol.Response, operation string) []string {
	var names []string
	for _, source := range resp.EntryModules {
		for name := range moduleConsts(source) {
			if strings.HasPrefix(name, slotBinding(operation, "")) {
				names = append(names, name)
			}
		}
	}
	return names
}

// A counted list may be the user's own, texts included. A string with its own transform is rewritten by it, but inside
// another type only where the program loads that transform for itself.
func TestMock_LoadsTheTransformOfAValueHandedOn(t *testing.T) {
	for name, calls := range map[string][2]string{
		"static":  {"createMockDataFn<Holder>()", "createMockDataFn<Own>()"},
		"reflect": {"createMockDataFn(holder)", "createMockDataFn(own)"},
	} {
		for _, mode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle, constants.ModuleModeAllModules} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				for i, call := range calls {
					session := setupInlineWith(t, map[string]string{"a.ts": handedOnTypes + "export const mock = " + call + ";\n"}, func(_ *program.Options, opts *resolver.Options) {
						opts.ModuleMode = mode
					})
					resp := scanWithModules(t, session, []string{"a.ts"})
					keys := exportedEntries(resp, "formatTransform")
					// The list's transform calls the one of its items.
					if want := []int{2, 1}[i]; len(keys) != want {
						t.Errorf("%s: transforms loaded: %v, want %d", call, keys, want)
					}
				}
			})
		}
	}
}

// A type with no function would only show as an error when the user's program creates its mock.
func TestMockSite_EveryTypeHasItsFunctions(t *testing.T) {
	sources := corpusSources()
	var files []string
	for _, trigger := range corpusTriggers {
		for _, position := range corpusPositions {
			siteType := position.wrap(trigger.inline)
			file := position.name + "__" + trigger.name + ".ts"
			sources[file] = corpusImports + "import {createMockDataFn} from '@mionjs/run-types/mocking';\ndeclare const value: " + siteType +
				";\nexport const mocks = [createMockDataFn<" + siteType + ">(), createMockDataFn(value)];\n"
			files = append(files, file)
		}
	}
	session := setupInline(t, sources)
	defer session.Close()
	for _, file := range files {
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{file}, IncludeEntryModules: true})
		if response.Error != "" {
			t.Fatalf("%s: scanFiles: %s", file, response.Error)
		}
		if len(response.Sites) != 2 {
			t.Fatalf("%s: got %d sites, want 2", file, len(response.Sites))
		}
		for _, site := range response.Sites {
			for _, operation := range []string{"mock", "validate"} {
				key := keyPrefixFor(operation) + site.ID
				source := response.EntryModules[key]
				if source == "" || strings.Contains(source, "=["+strconv.Itoa(constants.TupleKindMissing)+",") ||
					strings.Contains(source, diagnostics.CodeUnsupportedLeafNoCode) {
					t.Errorf("%s: no %s function for %s: %q", file, operation, site.ID, source)
				}
			}
		}
	}
}
