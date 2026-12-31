package resolver_test

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// numberModeDTS declares createValidateFn with the numberMode ValidateOption so
// the scanner reads it off the call-site options literal and folds it into the
// injected fnId variant. Uses the function marker (InjectTypeFnArgs) so each
// Site carries a FnId to assert against operations.FnHashFor.
const numberModeDTS = `declare module '@mionjs/run-types' {
  export type InjectTypeFnArgs<T, Fn extends string> = string & {readonly __rtInjectTypeFnArgsBrand?: T; readonly __rtInjectTypeFnArgsFn?: Fn};
  export type CompTimeFnArgs<T> = T & {readonly __rtCompTimeFnArgsBrand?: never};
  export interface ValidateOptions {rejectCircularRefs?: boolean; numberMode?: 'isFinite' | 'typeof' | 'notNaN'}
  export function createValidateFn<T>(val?: T, options?: CompTimeFnArgs<ValidateOptions>, id?: InjectTypeFnArgs<T, 'validate'>): (v: unknown) => boolean;
}
`

func wantValFnId(t *testing.T, optionNames ...string) string {
	t.Helper()
	op, ok := operations.ByName("validate")
	if !ok {
		t.Fatal("validate op not registered")
	}
	return operations.FnHashFor(op, optionNames, "", false)
}

// TestNumberMode_PerSiteVariant pins that a per-call-site numberMode selects the
// validate variant: 'isFinite' (and an absent option) stays the plain entry,
// 'typeof' forks to the numberTypeof variant, 'notNaN' to numberNotNaN. Covers
// both createValidateFn call shapes (static <T>() and value-first (value)).
func TestNumberMode_PerSiteVariant(t *testing.T) {
	const code = `import {createValidateFn} from '@mionjs/run-types';
createValidateFn<number>();
createValidateFn<number>(undefined, {numberMode: 'isFinite'});
createValidateFn<number>(undefined, {numberMode: 'typeof'});
createValidateFn<number>(undefined, {numberMode: 'notNaN'});
const v: number = 1;
createValidateFn(v, {numberMode: 'typeof'});
`
	r := setupInline(t, map[string]string{"runtypes.d.ts": numberModeDTS, "call.ts": code})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 5 {
		t.Fatalf("expected 5 Sites, got %d: %+v", len(resp.Sites), resp.Sites)
	}
	plain := wantValFnId(t)
	typeofID := wantValFnId(t, "numberTypeof")
	notNaNID := wantValFnId(t, "numberNotNaN")
	want := []string{plain, plain, typeofID, notNaNID, typeofID}
	for i, s := range resp.Sites {
		if s.FnId != want[i] {
			t.Errorf("Site[%d].FnId = %q, want %q", i, s.FnId, want[i])
		}
	}
	// Every site validates the same structural type — numberMode never folds
	// into the type id, only the fnId variant.
	for i, s := range resp.Sites {
		if s.ID != resp.Sites[0].ID {
			t.Errorf("Site[%d].ID = %q, want %q (numberMode must not change the type id)", i, s.ID, resp.Sites[0].ID)
		}
	}
}

// TestNumberMode_GlobalDefaultPerFieldMerge pins that the validate.numberMode default fills in ONLY each site's numberMode field.
// A site's other options stay; its own numberMode, even an explicit 'isFinite', overrides the default.
func TestNumberMode_GlobalDefaultPerFieldMerge(t *testing.T) {
	const code = `import {createValidateFn} from '@mionjs/run-types';
createValidateFn<number>();
createValidateFn<number[]>(undefined, {rejectCircularRefs: true});
createValidateFn<number>(undefined, {numberMode: 'isFinite'});
createValidateFn<number>(undefined, {numberMode: 'notNaN'});
`
	r := setupInlineWith(t, map[string]string{"runtypes.d.ts": numberModeDTS, "call.ts": code},
		func(_ *program.Options, ro *resolver.Options) {
			ro.ValidateDefaults = resolver.ValidateDefaults{NumberMode: "typeof"}
		})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 4 {
		t.Fatalf("expected 4 Sites, got %d: %+v", len(resp.Sites), resp.Sites)
	}
	validateOp, _ := operations.ByName("validate")
	want := []string{
		wantValFnId(t, "numberTypeof"),                                       // global default fills in
		operations.FnHashFor(validateOp, []string{"numberTypeof"}, "", true), // site's rejectCircularRefs preserved + global numberMode
		wantValFnId(t),                 // explicit isFinite opts back out of the global default
		wantValFnId(t, "numberNotNaN"), // per-site override wins over the global default
	}
	for i, s := range resp.Sites {
		if s.FnId != want[i] {
			t.Errorf("Site[%d].FnId = %q, want %q", i, s.FnId, want[i])
		}
	}
}

// numberModeChildren hold a number in a child that gets a function of its own, so the option must reach that function.
var numberModeChildren = []struct{ name, declares, typeName string }{
	{"named child", "interface Item {n: number}\n", "{i: Item}"},
	{"two levels down", "interface Item {n: number}\ninterface Box {i: Item}\n", "{b: Box}"},
	{"array item", "interface Item {n: number}\n", "Item[]"},
	{"map value", "interface Item {n: number}\n", "Map<string, Item>"},
	{"holds itself", "interface Tree {n: number; kids: Tree[]}\n", "Tree"},
	{"hold each other", "interface Left {n: number; right?: Right}\ninterface Right {n: number; left?: Left}\n", "Left"},
	{"union member of another file", "import type {Member} from './member';\n", "Member | {s: string}"},
	{"named union", "type Many = {n: number} | {s: string}\n", "{u: Many}"},
}

const numberModeImports = "import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';\n"

// numberModeCalls is a static and a value-first call of each family that reads numberMode.
func numberModeCalls(options ...string) string {
	calls := ""
	for _, call := range []struct{ factory, option string }{
		{"createValidateFn", ""}, {"createValidateFn", "checkUnknowns: true"}, {"createValidateFn", "checkUnionUnknowns: true"},
		{"createValidateFn", "rejectCircularRefs: true"},
		{"createGetValidationErrorsFn", ""}, {"createGetValidationErrorsFn", "checkUnknowns: true"},
		{"createParseFn", ""}, {"createParseFn", "strategy: 'mutate'"}, {"createParseFn", "strategy: 'compact'"},
	} {
		list := strings.Join(append(append([]string(nil), options...), call.option), ", ")
		calls += fmt.Sprintf("%[1]s<Root>(undefined, {%[2]s});\n%[1]s(value, {%[2]s});\n", call.factory, strings.TrimSuffix(list, ", "))
	}
	return calls
}

func scanNumberMode(t *testing.T, declares, typeName, calls string, extra ...func(*resolver.Options)) protocol.Response {
	t.Helper()
	resp := scanFilesWith(t, map[string]string{
		"member.ts": "export interface Member {n: number}\n",
		"entry.ts":  numberModeImports + declares + "type Root = " + typeName + ";\ndeclare const value: Root;\n" + calls,
	}, constants.TargetJS, func(opts *resolver.Options) {
		opts.SingleThreaded = true
		for _, set := range extra {
			set(opts)
		}
	})
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("want no diagnostic, got %v", resp.Diagnostics)
	}
	for name, module := range resp.EntryModules {
		if strings.Contains(module, "=["+strconv.Itoa(constants.TupleKindMissing)+",") {
			t.Errorf("no function for %s", name)
		}
	}
	for index := 0; index < len(resp.Sites); index += 2 {
		static, value := resp.Sites[index], resp.Sites[index+1]
		if static.ID != value.ID || static.FnId != value.FnId {
			t.Errorf("the static and value-first forms must share one function, got %s_%s and %s_%s", static.FnId, static.ID, value.FnId, value.ID)
		}
	}
	return resp
}

// The option of the call, or of the project, holds in every child's function; one left out would answer with the default.
func TestNumberMode_ReachesEveryChild(t *testing.T) {
	for _, child := range numberModeChildren {
		for _, mode := range []string{"typeof", "notNaN"} {
			byCall := scanNumberMode(t, child.declares, child.typeName, numberModeCalls("numberMode: '"+mode+"'"))
			byProject := scanNumberMode(t, child.declares, child.typeName, numberModeCalls(), func(opts *resolver.Options) {
				opts.ValidateDefaults = resolver.ValidateDefaults{NumberMode: mode}
			})
			for source, resp := range map[string]protocol.Response{"call": byCall, "project": byProject} {
				t.Run(child.name+"/"+mode+"/"+source, func(t *testing.T) {
					checks := 0
					for name, module := range resp.EntryModules {
						if strings.Contains(module, "isFinite") {
							t.Errorf("%s checks a number with the default mode:\n%s", name, module)
						}
						checks += strings.Count(module, "'number\\'")
					}
					if checks == 0 {
						t.Error("no function checks a number, so this proves nothing")
					}
				})
			}
		}
	}
}

// A call without the option keeps its exact functions when another call has it, and the other way round.
func TestNumberMode_LeavesTheOtherCallsAlone(t *testing.T) {
	option := numberModeCalls("numberMode: 'typeof'")
	for _, child := range numberModeChildren {
		t.Run(child.name, func(t *testing.T) {
			both := scanNumberMode(t, child.declares, child.typeName, numberModeCalls()+option)
			for _, calls := range []string{numberModeCalls(), option} {
				for name, module := range scanNumberMode(t, child.declares, child.typeName, calls).EntryModules {
					if both.EntryModules[name] != module {
						t.Errorf("%s changes beside a call with another mode\nalone:\n%s\nboth:\n%s", name, module, both.EntryModules[name])
					}
				}
			}
		})
	}
}

// The cache holds functions of the default mode only: a build with the option must neither read one nor leave its own.
func TestNumberMode_DiskCacheKeepsTheModesApart(t *testing.T) {
	for _, child := range numberModeChildren {
		t.Run(child.name, func(t *testing.T) {
			dir := t.TempDir()
			cached := func(opts *resolver.Options) { opts.CacheDir = dir }
			plain, option := numberModeCalls(), numberModeCalls("numberMode: 'typeof'")
			scanNumberMode(t, child.declares, child.typeName, plain, cached)
			if cachedEntryCount(t, dir) == 0 {
				t.Fatal("the first build cached nothing, so the next one proves nothing")
			}
			for _, calls := range []string{option, plain} {
				cold := scanNumberMode(t, child.declares, child.typeName, calls).EntryModules
				warm := scanNumberMode(t, child.declares, child.typeName, calls, cached).EntryModules
				if !maps.Equal(cold, warm) {
					t.Errorf("a warm build differs from a cold one\ncold: %v\nwarm: %v", cold, warm)
				}
			}
		})
	}
}
