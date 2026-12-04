package resolver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// setupStatic is an emitMode static session writing into genDir.
func setupStatic(t *testing.T, sources map[string]string, genDir string) *resolver.Session {
	t.Helper()
	return setupInlineWith(t, sources, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitMode("static")
		resolverOpts.GenDir = genDir
	})
}

func staticTransform(t *testing.T, session *resolver.Session, file string) string {
	t.Helper()
	response := session.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{file}})
	if response.Error != "" {
		t.Fatalf("transform %s: %s", file, response.Error)
	}
	return response.Transformed[file].Code
}

// applyEdits replays an edits-mode result over an ASCII source, so UTF-16 offsets are byte offsets.
func applyEdits(source string, result protocol.TransformResult) string {
	type splice struct {
		start, end int
		text       string
	}
	splices := []splice{{result.ImportAt, result.ImportAt, result.ImportBlock}}
	for _, edit := range result.Edits {
		splices = append(splices, splice{edit.Start, edit.End, edit.Text})
	}
	sort.SliceStable(splices, func(i, j int) bool { return splices[i].start > splices[j].start })
	for _, s := range splices {
		source = source[:s.start] + s.text + source[s.end:]
	}
	return source
}

var staticIdLiteral = regexp.MustCompile(`export const (\w+) = '([A-Za-z0-9_-]+)';`)

// TestStaticRewrite_GetRunTypeIdBothShapes: both call shapes of getRunTypeId become the same id literal, and
// the import they used goes.
func TestStaticRewrite_GetRunTypeIdBothShapes(t *testing.T) {
	source := "import {getRunTypeId} from '@mionjs/run-types';\ninterface User {name: string}\nconst sample: User = {name: 'a'};\nexport const a = getRunTypeId<User>();\nexport const b = getRunTypeId(sample);\n"
	session := setupStatic(t, map[string]string{"ids.ts": source}, t.TempDir())
	code := staticTransform(t, session, "ids.ts")
	ids := map[string]string{}
	for _, match := range staticIdLiteral.FindAllStringSubmatch(code, -1) {
		ids[match[1]] = match[2]
	}
	if ids["a"] == "" || ids["a"] != ids["b"] {
		t.Fatalf("getRunTypeId<T>() and getRunTypeId(value) must both become the one id literal, got %v:\n%s", ids, code)
	}
	if strings.Contains(code, "getRunTypeId") || strings.Contains(code, "@mionjs/run-types") {
		t.Errorf("the replaced calls' import must go:\n%s", code)
	}
}

// TestStaticRewrite_FactoryCallBothShapes: `createX<T>()` and `createX(value)` become the function binding, in
// both wire modes, and an import still read elsewhere stays.
func TestStaticRewrite_FactoryCallBothShapes(t *testing.T) {
	source := "import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';\n" +
		"interface User {name: string}\nconst sample: User = {name: 'a'};\n" +
		"export const isUser = createValidateFn<User>();\nexport const isSample = createValidateFn(sample);\n" +
		"export const factory = createGetValidationErrorsFn;\n"
	session := setupStatic(t, map[string]string{"fns.ts": source}, t.TempDir())
	code := staticTransform(t, session, "fns.ts")
	binding := regexp.MustCompile(`export const isUser = (__rt_\w+);`).FindStringSubmatch(code)
	if binding == nil {
		t.Fatalf("createValidateFn<User>() must become its binding:\n%s", code)
	}
	if !strings.Contains(code, "export const isSample = "+binding[1]+";") {
		t.Errorf("createValidateFn(sample) must become the same binding %s:\n%s", binding[1], code)
	}
	if !strings.Contains(code, "import {createGetValidationErrorsFn} from '@mionjs/run-types';") {
		t.Errorf("a name still read keeps its import, the replaced one goes:\n%s", code)
	}
	edits := session.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: []string{"fns.ts"}, EmitEdits: true})
	if edits.Error != "" {
		t.Fatalf("edits transform: %s", edits.Error)
	}
	if got := applyEdits(source, edits.Transformed["fns.ts"]); got != code {
		t.Errorf("edits mode must give the go-mode text\n--- edits ---\n%s\n--- go ---\n%s", got, code)
	}
}

const staticRouterDTS = `declare module '@mionjs/router' {
  import type {InjectTypeFnArgs, InjectRunTypeId} from '@mionjs/run-types';
  export function route<P extends unknown[], R>(handler: (ctx: unknown, ...params: P) => R, opts?: object, paramsFns?: InjectTypeFnArgs<P, 'validate', 'jsonDecoder'>, returnFns?: InjectTypeFnArgs<R, 'validate', 'jsonEncoder'>, paramsId?: InjectRunTypeId<P>): R;
}
`

// TestStaticRewrite_RouteSlots: a route helper's function slots get nothing and a static-sites.json row each; its
// id slot gets the literal, with `undefined` in the skipped slots.
func TestStaticRewrite_RouteSlots(t *testing.T) {
	genDir := t.TempDir()
	source := "import {route} from '@mionjs/router';\nexport const r = route((_ctx: unknown, id: string): number => id.length);\n"
	session := setupStatic(t, map[string]string{"router.d.ts": staticRouterDTS, "routes.ts": source}, genDir)
	if gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate}); gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	raw, err := os.ReadFile(filepath.Join(genDir, "static-sites.json"))
	if err != nil {
		t.Fatalf("static-sites.json: %v", err)
	}
	var rows []struct {
		File, Slot, TypeId string
		Fns                map[string]string
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("static-sites.json: %v\n%s", err, raw)
	}
	slots := map[string]map[string]string{}
	for _, row := range rows {
		if row.File != "routes.ts" {
			t.Errorf("row file = %q, want routes.ts", row.File)
		}
		slots[row.Slot] = row.Fns
		for family, key := range row.Fns {
			if !strings.HasSuffix(key, "_"+row.TypeId) {
				t.Errorf("%s %s = %q, want a key on type %s", row.Slot, family, key, row.TypeId)
			}
		}
	}
	// A static build writes no JSON encode / decode yet: a route slot keeps only its other families.
	if len(slots["paramsFns"]) != 1 || slots["paramsFns"]["validate"] == "" {
		t.Errorf("paramsFns row = %v, want validate only", slots["paramsFns"])
	}
	if len(slots["returnFns"]) != 1 || slots["returnFns"]["validate"] == "" {
		t.Errorf("returnFns row = %v, want validate only", slots["returnFns"])
	}
	code := staticTransform(t, session, "routes.ts")
	if !regexp.MustCompile(`id\.length, undefined, undefined, undefined, '[A-Za-z0-9_-]+'\);`).MatchString(code) {
		t.Errorf("the id slot gets its literal after undefined function slots:\n%s", code)
	}
	if strings.Contains(code, "__rt_") {
		t.Errorf("a route slot gets no function:\n%s", code)
	}
}

// TestStaticRewrite_RefusedSites: a wrapper's function slot and getRunType stop a static build.
func TestStaticRewrite_RefusedSites(t *testing.T) {
	source := "import {getRunType} from '@mionjs/run-types';\nimport type {InjectTypeFnArgs} from '@mionjs/run-types';\n" +
		"function check<T>(value: T, fns?: InjectTypeFnArgs<T, 'validate'>): boolean {return !!fns && !!value;}\n" +
		"export const ok = check<string>('a');\nexport const rt = getRunType<{a: string}>();\n"
	session := setupStatic(t, map[string]string{"refused.ts": source}, t.TempDir())
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	seen := map[string]diagnostics.Diagnostic{}
	for _, diag := range gen.Diagnostics {
		seen[diag.Code] = diag
	}
	wrapper, ok := seen[diagnostics.CodeStaticMarkerWrapperSlot]
	if !ok || len(wrapper.Args) == 0 || wrapper.Args[0] != "check" {
		t.Errorf("want %s naming `check`, got %+v", diagnostics.CodeStaticMarkerWrapperSlot, gen.Diagnostics)
	}
	if _, ok := seen[diagnostics.CodeStaticMarkerReflection]; !ok {
		t.Errorf("want %s, got %+v", diagnostics.CodeStaticMarkerReflection, gen.Diagnostics)
	}
}

// TestStaticDataFindings_Rules: where each data rule fires and where its exceptions hold.
func TestStaticDataFindings_Rules(t *testing.T) {
	cases := []struct {
		name, typeText, wantCode, wantPath string
	}{
		{"rest tuple of one type is an array", "[string, ...string[]]", "", ""},
		{"rest tuple of two types", "[number, ...string[]]", diagnostics.CodeStaticDataTupleLayout, "(root)"},
		{"optional slot deep in a map value", "{m: Map<string, [number, string?]>}", diagnostics.CodeStaticDataTupleLayout, ".m<value>"},
		{"empty object literal", "{a: {}}", diagnostics.CodeStaticDataUntyped, ".a"},
		{"unknown array item", "{list: unknown[]}", diagnostics.CodeStaticDataUntyped, ".list[]"},
		{"a method is not data", "{name: string; greet(): string}", "", ""},
		{"union arm class", "{item: string | Pet}", diagnostics.CodeStaticDataClassInstance, ".item"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := "import {createValidateFn} from '@mionjs/run-types';\nclass Pet {name = '';}\nexport type T = " + tc.typeText + ";\nexport const isT = createValidateFn<T>();\n"
			gen := setupStatic(t, map[string]string{"data.ts": source}, t.TempDir()).Dispatch(protocol.Request{Op: protocol.OpGenerate})
			if gen.Error != "" {
				t.Fatalf("generate: %s", gen.Error)
			}
			var got []diagnostics.Diagnostic
			for _, diag := range gen.Diagnostics {
				if strings.HasPrefix(diag.Code, "static-data-") {
					got = append(got, diag)
				}
			}
			if tc.wantCode == "" {
				if len(got) != 0 {
					t.Fatalf("want no data refusal, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != tc.wantCode || got[0].Args[0] != tc.wantPath {
				t.Fatalf("want %s at %s, got %+v", tc.wantCode, tc.wantPath, got)
			}
		})
	}
}

// staticFullRouterDTS declares a route helper with every family the real router's slots ask for.
const staticFullRouterDTS = `declare module '@mionjs/router' {
  import type {InjectTypeFnArgs} from '@mionjs/run-types';
  export function route<P extends unknown[], R>(handler: (ctx: unknown, ...params: P) => R, opts?: object,
    paramsFns?: InjectTypeFnArgs<P, 'validate', 'validationErrors', 'formatTransform', 'jsonEncoder', 'jsonDecoder'>,
    returnFns?: InjectTypeFnArgs<R, 'validate', 'validationErrors', 'jsonEncoder', 'jsonDecoder'>): R;
  export function jsonRoute<P extends unknown[], R>(handler: (ctx: unknown, ...params: P) => R, opts?: object,
    returnFns?: InjectTypeFnArgs<R, 'jsonEncoder', 'jsonDecoder'>): R;
}
`

// TestStaticRouteSlots_SkipJsonFamilies: a route slot in a static build writes its validate, validationErrors and
// formatTransform functions and no JSON encode / decode, with no error; a slot asking only for JSON gets no row.
// Both type spellings: the handler's inferred types and explicit type arguments.
func TestStaticRouteSlots_SkipJsonFamilies(t *testing.T) {
	for shape, call := range map[string]string{
		"inferred": "route((_ctx: unknown, at: Date): {ok: Date} => ({ok: at}))",
		"explicit": "route<[at: Date], {ok: Date}>((_ctx: unknown, at: Date) => ({ok: at}))",
	} {
		t.Run(shape, func(t *testing.T) {
			genDir := t.TempDir()
			source := "import {route, jsonRoute} from '@mionjs/router';\nexport const r = " + call + ";\n" +
				"export const j = jsonRoute((_ctx: unknown): number => 1);\n"
			session := setupStatic(t, map[string]string{"router.d.ts": staticFullRouterDTS, "routes.ts": source}, genDir)
			gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
			if gen.Error != "" || len(gen.Diagnostics) != 0 {
				t.Fatalf("generate: %s %+v", gen.Error, gen.Diagnostics)
			}
			raw, err := os.ReadFile(filepath.Join(genDir, "static-sites.json"))
			if err != nil {
				t.Fatalf("static-sites.json: %v", err)
			}
			var rows []struct {
				Slot string
				Fns  map[string]string
			}
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatalf("static-sites.json: %v", err)
			}
			want := map[string][]string{
				"paramsFns": {"formatTransform", "validate", "validationErrors"},
				"returnFns": {"validate", "validationErrors"},
			}
			if len(rows) != len(want) {
				t.Fatalf("want a params and a return row for the route and none for jsonRoute, got %s", raw)
			}
			for _, row := range rows {
				var families []string
				for family, key := range row.Fns {
					families = append(families, family)
					if _, err := os.Stat(filepath.Join(genDir, "types", key+".ts")); err != nil {
						t.Errorf("%s %s: no module %s", row.Slot, family, key)
					}
				}
				sort.Strings(families)
				if strings.Join(families, ",") != strings.Join(want[row.Slot], ",") {
					t.Errorf("%s row families = %v, want %v", row.Slot, families, want[row.Slot])
				}
			}
		})
	}
}
