package resolver_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// repeated_types_test.go covers types that use the same type more than once at every level. Written out in full they
// double (or worse) per level, so a small source gave megabytes or ran out of memory. Generated modules, type ids and
// JSON Schema documents must all stay near the size of the source.

// maxRepeatedModule is far above what any case writes (about 20 KB) and far below one written out in full.
const maxRepeatedModule = 64 * 1024

var repeatedTypeCases = []struct {
	name     string
	declares string
	typeName string
}{
	{"class with 2 fields of itself", "declare class C {a: C; b: C; d: Date}\n", "DataOnly<C>"},
	{"class with 3 fields of itself", "declare class C {a: C; b: C; c: C}\n", "DataOnly<C>"},
	{"class with 10 fields of itself", "declare class C {a: C; b: C; c: C; d: C; e: C; f: C; g: C; h: C; i: C; j: C}\n", "DataOnly<C>"},
	{"depth limited type of the user", `type Below = [never, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11];
type Deep<T, D extends number = 12> = D extends 0 ? T : T extends object ? {[K in keyof T]: Deep<T[K], Below[D]>} : T;
declare class C {a: C; b: C}
`, "Deep<C>"},
	{"chain of interfaces", chainedInterfaces("L", 24, "v: number; w: string"), "L24"},
	{"interfaces that all hold each other", strings.Join(linkedInterfaces("M", 12, "last: string"), ""), "M1"},
	{"union member", chainedInterfaces("L", 24, "v: number; w: string"), "L24 | {x: string}"},
	{"union members that differ in a format", "import type {String} from '@mionjs/run-types/formats';\n" +
		chainedInterfaces("A", 24, "v: number; w: String<{minLength: 3}>") + chainedInterfaces("B", 24, "v: number; w: String<{maxLength: 9}>"), "A24 | B24"},
	{"models linked by null", linkedModels(12, "r%[1]d: M%[1]d | null"), "M1"},
	{"models linked by optional and null", linkedModels(12, "r%[1]d?: M%[1]d | null"), "M1"},
	{"models linked by a union of several objects", linkedModels(8, "r%[1]d?: M%[1]d | {v: number} | {v: string} | null"), "M1"},
	{"chain of null links", chainedModels(16, "interface L%d {a: L%[2]d | null; b?: L%[2]d | null}"), "L16"},
	{"chain of unions of objects", chainedModels(16, "type L%d = {a: L%[2]d; k: 1} | {a: string; b: L%[2]d}"), "L16"},
	{"unique items", chainedInterfaces("L", 24, "v: number"), "TF.FormattedArray<L24[], {uniqueItems: true}>"},
}

// linkedModels declares M1..M<count>, all linked to each other.
func linkedModels(count int, link string) string {
	return strings.Join(testfixtures.LinkedInterfaces("M", count, link, func(int) string { return "id: string" }), "")
}

// chainedModels declares L0..L<count>, each built on the last.
func chainedModels(count int, step string) string {
	out := "interface L0 {at: Date}\n"
	for level := 1; level <= count; level++ {
		out += fmt.Sprintf(step+"\n", level, level-1)
	}
	return out
}

// repeatedTypeCalls is one call of every generated family and of each option that selects another function.
func repeatedTypeCalls(target constants.Target) []string {
	calls := []string{"getRunTypeId<Root>()", "getRunTypeId(value)", "createValidateFn<Root>()", "createValidateFn(value)",
		"createGetValidationErrorsFn<Root>()", "createRemoveUnknownKeysFn<Root>()", "formatTransformFn<Root>()", "createJsonSchemaFn<Root>()"}
	add := func(factory string, options ...string) {
		calls = append(calls, factory+"<Root>(undefined, {"+strings.Join(options, ", ")+"})")
	}
	for _, option := range []string{"checkUnknowns: true", "checkUnionUnknowns: true", "rejectCircularRefs: true", "typedInput: true", "numberMode: 'typeof'"} {
		add("createValidateFn", option)
		add("createGetValidationErrorsFn", option)
	}
	add("createRemoveUnknownKeysFn", "sharedValues: 'share'")
	add("createRemoveUnknownKeysFn", "sharedValues: 'refuse'")
	strategies := []string{"clone", "compact"}
	if !target.IsScriptc() {
		// scriptc refuses it.
		strategies = append(strategies, "mutate")
	}
	for _, name := range strategies {
		strategy := "strategy: '" + name + "'"
		for _, factory := range []string{"createJsonEncoderFn", "createJsonDecoderFn", "createPrepareForJsonFn", "createRestoreFromJsonFn", "createParseFn", "createJsonParseFn"} {
			add(factory, strategy)
		}
		for _, factory := range []string{"createParseFn", "createJsonParseFn"} {
			add(factory, strategy, "checkUnionUnknowns: true")
			if name != "compact" {
				add(factory, strategy, "checkUnknowns: true")
			}
		}
	}
	return calls
}

func scanRepeated(t *testing.T, source string, target constants.Target, mode constants.InlineMode) protocol.Response {
	t.Helper()
	return scanFilesWith(t, map[string]string{"entry.ts": source}, target, func(opts *resolver.Options) {
		opts.SingleThreaded = true
		opts.InlineMode = mode
	})
}

func TestRepeatedTypes_GeneratedModulesStaySmall(t *testing.T) {
	for _, tc := range repeatedTypeCases {
		for _, mode := range []constants.InlineMode{constants.InlineModeDefault, constants.InlineModeAllInternal} {
			for _, target := range []constants.Target{constants.TargetJS, constants.TargetScriptc} {
				t.Run(fmt.Sprintf("%s/%s/%s", tc.name, mode, target), func(t *testing.T) {
					t.Parallel()
					calls := repeatedTypeCalls(target)
					resp := scanRepeated(t, formatTransformMarker+`import * as rt from '@mionjs/run-types';
import type {DataOnly} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
`+tc.declares+"type Root = "+tc.typeName+";\ndeclare const value: Root;\nexport const built = [\n  rt."+strings.ReplaceAll(strings.Join(calls, ",\n  rt."), "rt.formatTransformFn", "formatTransformFn")+",\n];\n", target, mode)
					if len(resp.Sites) != len(calls) {
						t.Fatalf("want %d sites, got %d: %v", len(calls), len(resp.Sites), resp.Diagnostics)
					}
					for _, site := range resp.Sites {
						if site.ID != resp.Sites[0].ID {
							t.Errorf("the static and value-first forms must share one id, got %q and %q", resp.Sites[0].ID, site.ID)
						}
					}
					for name, module := range resp.EntryModules {
						if len(module) > maxRepeatedModule {
							t.Errorf("module %s has %d bytes, want at most %d", name, len(module), maxRepeatedModule)
						}
					}
				})
			}
		}
	}
}

// A large type that does not repeat keeps its place in the parent, whatever its size. In a validator a field is 2 nodes
// and the type itself 1, so 16 fields are the first size over the limit of 32.
func TestRepeatedTypes_LargeTypeUsedOnceStaysInline(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fields  int
		holder  string
		entries int
	}{
		{"once", 60, "{one: Part}", 1},
		{"twice", 60, "{one: Part; two: Part}", 2},
		{"twice, first size over the limit", 16, "{one: Part; two: Part}", 2},
		{"twice, last size under the limit", 15, "{one: Part; two: Part}", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := setupInlineModeAllInternal(t, map[string]string{"a.ts": `import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
interface Part ` + numberFields(tc.fields) + `
interface Holder ` + tc.holder + `
declare const value: Holder;
export const isHolder = createValidateFn<Holder>();
export const staticId = getRunTypeId<Holder>();
export const reflectedId = getRunTypeId(value);
`})
			resp := scanWithModules(t, session, []string{"a.ts"})
			if keys := valEntryKeys(resp); len(keys) != tc.entries {
				t.Errorf("want %d validate modules, got %v", tc.entries, keys)
			}
			if len(resp.Sites) != 3 || resp.Sites[1].ID != resp.Sites[2].ID {
				t.Errorf("the static and value-first forms must share one id: %v", resp.Sites)
			}
		})
	}
}

// numberFields is an interface body of count number fields.
func numberFields(count int) string {
	var fields strings.Builder
	for index := range count {
		fmt.Fprintf(&fields, "n%d: number; ", index)
	}
	return "{" + fields.String() + "}"
}

// An option of the call holds inside a type that moved to a function of its own, as it does in a type written in place.
func TestRepeatedTypes_NumberModeReachesTheMovedType(t *testing.T) {
	source := "interface Large " + numberFields(40) + `
interface Holder {one: Large; two: Large}
declare const value: Holder;
export const isHolder = createValidateFn<Holder>(undefined, {numberMode: 'typeof'});
export const isHolderValue = createValidateFn(value, {numberMode: 'typeof'});
export const errors = createGetValidationErrorsFn<Holder>(undefined, {numberMode: 'typeof'});
export const parse = createParseFn<Holder>(undefined, {numberMode: 'typeof', strategy: 'clone'});
`
	for _, target := range []constants.Target{constants.TargetJS, constants.TargetScriptc} {
		t.Run(string(target), func(t *testing.T) {
			resp := scanRepeated(t, "import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';\n"+source, target, constants.InlineModeAllInternal)
			if len(resp.Sites) != 4 || len(resp.Diagnostics) != 0 {
				t.Fatalf("want 4 sites and no diagnostic, got %v, %v", resp.Sites, resp.Diagnostics)
			}
			moved := map[string]bool{}
			for name, module := range resp.EntryModules {
				if strings.Contains(module, "isFinite") {
					t.Errorf("%s checks a number without the option of its call", name)
				}
				for _, family := range []string{"val", "verr", "prs"} {
					if strings.Contains(module, "'"+family+"'") && strings.Contains(module, "'Large'") {
						moved[family] = true
					}
				}
			}
			if len(moved) != 3 {
				t.Errorf("want a function of Large for each of the 3 calls, got %v", moved)
			}
		})
	}
}

// The function is compiled twice, and both times report the same.
func TestRepeatedTypes_FindingsAreReportedOnce(t *testing.T) {
	for _, mode := range []constants.InlineMode{constants.InlineModeDefault, constants.InlineModeAllInternal} {
		t.Run(string(mode), func(t *testing.T) {
			part := "{run: () => void; inner: " + numberFields(40) + "}"
			resp := scanRepeated(t, "import {createValidateFn} from '@mionjs/run-types';\ninterface Holder {one: "+part+"; two: "+part+`}
declare const value: Holder;
export const isHolder = createValidateFn<Holder>();
export const isHolderValue = createValidateFn(value);
`, constants.TargetJS, mode)
			lines := map[int]int{}
			for _, finding := range resp.Diagnostics {
				lines[finding.Site.StartLine]++
			}
			if len(resp.Diagnostics) != 2 || len(lines) != 2 {
				t.Errorf("want one finding for each of the 2 calls, got %v", resp.Diagnostics)
			}
		})
	}
}
