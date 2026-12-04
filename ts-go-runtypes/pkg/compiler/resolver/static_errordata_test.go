package resolver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// staticCoreDTS is the part of @mionjs/core a static build reads: mion's error class, declared in that module.
const staticCoreDTS = `declare module '@mionjs/core' {
  export interface RpcErrorWithPublic<ErrType extends string, ErrData = undefined> {type: ErrType; publicMessage: string; id?: string; statusCode?: number; errorData?: ErrData}
  export class RpcError<ErrType extends string, ErrData = undefined> {
    readonly 'mion@isΣrrθr': true;
    readonly type: ErrType;
    readonly publicMessage: string;
    readonly id?: string;
    readonly statusCode?: number;
    readonly errorData?: unknown extends ErrData ? ErrData : Readonly<ErrData>;
    constructor(params: RpcErrorWithPublic<ErrType, ErrData>);
  }
  export type AnyRpcError = RpcError<string, unknown>;
}
`

// TestStaticEmit_ErrorData: a no-data error sends no errorData, a typed one keeps its type, and nothing is left untyped.
func TestStaticEmit_ErrorData(t *testing.T) {
	genDir := t.TempDir()
	source := "import {createJsonEncoderFn, createJsonDecoderFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';\n" +
		"import {RpcError} from '@mionjs/core';\n" +
		"type Untyped = {ok: string} | RpcError<'not-found'>;\n" +
		"type Typed = {ok: string} | RpcError<'bad', {when: Date}>;\n" +
		"const untyped: Untyped = {ok: 'a'};\nconst typed: Typed = {ok: 'a'};\n" +
		"export const encU = createJsonEncoderFn<Untyped>();\nexport const encUv = createJsonEncoderFn(untyped);\n" +
		"export const decU = createJsonDecoderFn<Untyped>();\nexport const decUv = createJsonDecoderFn(untyped);\n" +
		"export const valU = createValidateFn<Untyped>();\nexport const valUv = createValidateFn(untyped);\n" +
		"export const errU = createGetValidationErrorsFn<Untyped>();\nexport const errUv = createGetValidationErrorsFn(untyped);\n" +
		"export const encT = createJsonEncoderFn<Typed>();\nexport const encTv = createJsonEncoderFn(typed);\n" +
		"export const decT = createJsonDecoderFn<Typed>();\nexport const decTv = createJsonDecoderFn(typed);\n"
	session := setupStatic(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source}, genDir)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	for _, diag := range gen.Diagnostics {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	code := staticTransform(t, session, "errors.ts")
	for _, pair := range [][2]string{{"encU", "encUv"}, {"decU", "decUv"}, {"valU", "valUv"}, {"errU", "errUv"}, {"encT", "encTv"}, {"decT", "decTv"}} {
		assertSameBinding(t, code, pair[0], pair[1])
	}
	var notFound, bad, restoreBad string
	validatesNoData := false
	for path, text := range readGenFiles(t, filepath.Join(genDir, "types")) {
		// an error with no data checks errorData is absent, as other builds do
		validatesNoData = validatesNoData || strings.Contains(text, "v.type === 'not-found' && typeof v.publicMessage === 'string'") &&
			strings.Contains(text, "(v.errorData === undefined || typeof v.errorData === 'undefined')")
		if match := untypedWord.FindString(text); match != "" {
			t.Errorf("%s holds `%s`:\n%s", path, match, text)
		}
		if strings.Contains(text, "new RpcError(") && strings.Contains(text, "errorData") {
			restoreBad = text
		}
		if strings.HasPrefix(path, "w/") {
			if strings.Contains(text, "type: 'not-found'") {
				notFound = text
			}
			if strings.Contains(text, "type: 'bad'") {
				bad = text
			}
		}
	}
	if notFound == "" || strings.Contains(notFound, "errorData") {
		t.Errorf("the error with no data must carry no errorData on its wire:\n%s", notFound)
	}
	if !regexp.MustCompile(`\.errorData = __rt_\w+\(v\.errorData\)`).MatchString(restoreBad) {
		t.Errorf("the typed error's decoder must restore its errorData before building the error:\n%s", restoreBad)
	}
	if bad == "" || !strings.Contains(bad, "errorData?:") {
		t.Errorf("the typed error's wire must carry errorData:\n%s", bad)
	}
	if !validatesNoData {
		t.Errorf("the validator of the error with no data must check its errorData is absent")
	}
}

var untypedWord = regexp.MustCompile(`\b(any|unknown)\b`)

func assertSameBinding(t *testing.T, code, static, value string) {
	t.Helper()
	bound := regexp.MustCompile(`export const ` + static + ` = (__rt_\w+);`).FindStringSubmatch(code)
	if bound == nil || !strings.Contains(code, "export const "+value+" = "+bound[1]+";") {
		t.Errorf("%s and %s must bind the same function:\n%s", static, value, code)
	}
}

func readGenFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return files
}

// moduleClosure lists the module of fn (`__rt_<fnHash>_<typeId>`) and every module it imports, transitively.
func moduleClosure(files map[string]string, fn string) []string {
	importFrom := regexp.MustCompile(`from '(\.{1,2}/[^']+)'`)
	seen := map[string]bool{}
	queue := []string{strings.TrimPrefix(fn, "__rt_") + ".ts"}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		if seen[path] {
			continue
		}
		seen[path] = true
		for _, match := range importFrom.FindAllStringSubmatch(files[path], -1) {
			queue = append(queue, filepath.ToSlash(filepath.Join(filepath.Dir(path), match[1])))
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// staticSlotSource demands the thrown errors slot functions at both slot roots, in both call shapes, beside a route.
const staticSlotSource = "import {createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';\n" +
	"import {RpcError, type AnyRpcError} from '@mionjs/core';\nimport {route} from '@mionjs/router';\n" +
	"type Slot = Record<string, AnyRpcError>;\n" +
	"const slot: Slot = {};\nconst one: AnyRpcError = new RpcError({type: 'x', publicMessage: 'x'});\n" +
	"export const encS = createJsonEncoderFn<Slot>();\nexport const encSv = createJsonEncoderFn(slot);\n" +
	"export const valS = createValidateFn<Slot>();\nexport const valSv = createValidateFn(slot);\n" +
	"export const encP = createJsonEncoderFn<AnyRpcError>();\nexport const encPv = createJsonEncoderFn(one);\n" +
	"export const save = route((_ctx: unknown, id: string): {ok: string} | RpcError<'bad', {x: number}> => ({ok: id}));\n"

// TestStaticEmit_ThrownErrorsSlot: `unknown` only on the catch-all's errorData at a slot root; route functions reach none.
func TestStaticEmit_ThrownErrorsSlot(t *testing.T) {
	genDir := t.TempDir()
	session := setupStatic(t, map[string]string{"core.d.ts": staticCoreDTS, "router.d.ts": staticRouterDTS, "slot.ts": staticSlotSource}, genDir)
	gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		t.Fatalf("generate: %s", gen.Error)
	}
	for _, diag := range gen.Diagnostics {
		t.Errorf("no diagnostic expected, got %s %v", diag.Code, diag.Args)
	}
	code := staticTransform(t, session, "slot.ts")
	for _, pair := range [][2]string{{"encS", "encSv"}, {"valS", "valSv"}, {"encP", "encPv"}} {
		assertSameBinding(t, code, pair[0], pair[1])
	}
	files := readGenFiles(t, filepath.Join(genDir, "types"))
	all := ""
	for _, path := range sortedPaths(files) {
		all += files[path] + "\n"
	}
	for _, want := range []string{"errorData?: unknown}", "if (v.errorData !== undefined) {"} {
		if !strings.Contains(all, want) {
			t.Errorf("want `%s`: the slot sends a thrown error's errorData:\n%s", want, all)
		}
	}
	for path, text := range files {
		for _, line := range strings.Split(text, "\n") {
			if untypedWord.MatchString(line) && !strings.Contains(line, "errorData") {
				t.Errorf("%s: `unknown` outside the catch-all's errorData:\n%s", path, line)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(genDir, "static-sites.json"))
	if err != nil {
		t.Fatalf("static-sites.json: %v", err)
	}
	var rows []struct{ Fns map[string]string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("static-sites.json: %v", err)
	}
	routeFns := 0
	for _, row := range rows {
		for _, fn := range row.Fns {
			routeFns++
			for _, path := range moduleClosure(files, fn) {
				if _, ok := files[path]; !ok {
					t.Errorf("route function %s imports %s, which was not generated", fn, path)
				}
				if match := untypedWord.FindString(files[path]); match != "" {
					t.Errorf("route function %s reaches %s, which holds `%s`:\n%s", fn, path, match, files[path])
				}
			}
		}
	}
	if routeFns == 0 {
		t.Fatalf("want the route's functions in static-sites.json:\n%s", raw)
	}
}

// TestStaticEmit_CatchAllOutsideTheSlot: the catch-all off a slot root, in a route or a decoder stops a static build.
// The slot is only sent: a decoder of it reads untyped data, so it needs the opt-in like any untyped type.
func TestStaticEmit_CatchAllOutsideTheSlot(t *testing.T) {
	for _, spelling := range []string{"{ok: string} | AnyRpcError", "{err: AnyRpcError}", "AnyRpcError[]", "Record<string, AnyRpcError[]>"} {
		source := "import {createJsonEncoderFn} from '@mionjs/run-types';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"type T = " + spelling + ";\ndeclare const sample: T;\n" +
			"export const enc = createJsonEncoderFn<T>();\nexport const encV = createJsonEncoderFn(sample);\n"
		diags, _ := staticBuild(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source})
		if got := untypedErrorDataCount(diags); got < 2 {
			t.Errorf("%s: want static-data-untyped at .errorData at both calls, got %+v", spelling, diags)
		}
	}
	for _, reader := range []string{"createJsonDecoderFn", "createRestoreFromJsonFn"} {
		source := "import {" + reader + "} from '@mionjs/run-types';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"declare const sample: Record<string, AnyRpcError>;\n" +
			"export const dec = " + reader + "<Record<string, AnyRpcError>>();\nexport const decV = " + reader + "(sample);\n"
		diags, _ := staticBuild(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source})
		if got := untypedErrorDataCount(diags); got < 2 {
			t.Errorf("slot %s: want static-data-untyped at .errorData at both calls, got %+v", reader, diags)
		}
	}
	for _, slot := range []string{"(_ctx: unknown, id: string): AnyRpcError", "(_ctx: unknown, err: AnyRpcError): number"} {
		source := "import {route} from '@mionjs/router';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"export const r = route(" + slot + " => { throw new Error('x'); });\n"
		diags, _ := staticBuild(t, map[string]string{"core.d.ts": staticCoreDTS, "router.d.ts": staticRouterDTS, "routes.ts": source})
		if untypedErrorDataCount(diags) == 0 {
			t.Errorf("route %s: want static-data-untyped at .errorData, got %+v", slot, diags)
		}
	}
}

func untypedErrorDataCount(diags []diagnostics.Diagnostic) int {
	count := 0
	for _, diag := range diags {
		if diag.Code == "static-data-untyped" && strings.Contains(strings.Join(diag.Args, " "), ".errorData") {
			count++
		}
	}
	return count
}

// TestStaticEmit_ErrorDataHoldingUnknown: a typed errorData is data like any other, so an `unknown` inside it stops a
// static build, in both call shapes, instead of reaching the generated modules.
func TestStaticEmit_ErrorDataHoldingUnknown(t *testing.T) {
	for _, call := range []string{"createJsonEncoderFn<T>()", "createJsonEncoderFn(sample)"} {
		genDir := t.TempDir()
		source := "import {createJsonEncoderFn} from '@mionjs/run-types';\nimport {RpcError} from '@mionjs/core';\n" +
			"type T = {ok: string} | RpcError<'bad', {meta: unknown}>;\nconst sample: T = {ok: 'a'};\n" +
			"export const enc = " + call + ";\n"
		session := setupStatic(t, map[string]string{"core.d.ts": staticCoreDTS, "errors.ts": source}, genDir)
		gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
		if gen.Error != "" {
			t.Fatalf("generate: %s", gen.Error)
		}
		found := false
		for _, diag := range gen.Diagnostics {
			if diag.Code == "static-data-untyped" && strings.Contains(strings.Join(diag.Args, " "), "errorData.meta") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want static-data-untyped at errorData.meta, got %+v", call, gen.Diagnostics)
		}
	}
}

// TestStaticEmit_UnknownErrorDataOutsideCatchAll: only the AnyRpcError catch-all may hold untyped errorData.
// Any other error's `unknown` data stops a static build at its errorData, in both call shapes.
func TestStaticEmit_UnknownErrorDataOutsideCatchAll(t *testing.T) {
	coreDTS := strings.TrimSuffix(staticCoreDTS, "}\n") +
		"  export class FatalError<ErrType extends string, ErrData = undefined> extends RpcError<ErrType, ErrData> {readonly isFatal?: true}\n}\n"
	for _, spelling := range []string{"RpcError<'x', unknown>", "FatalError<string, unknown>"} {
		for _, call := range []string{"createJsonEncoderFn<T>()", "createJsonEncoderFn(sample)"} {
			genDir := t.TempDir()
			source := "import {createJsonEncoderFn} from '@mionjs/run-types';\nimport {RpcError, FatalError} from '@mionjs/core';\n" +
				"type T = {ok: string} | " + spelling + ";\nconst sample: T = {ok: 'a'};\nexport const enc = " + call + ";\n"
			session := setupStatic(t, map[string]string{"core.d.ts": coreDTS, "errors.ts": source}, genDir)
			gen := session.Dispatch(protocol.Request{Op: protocol.OpGenerate})
			if gen.Error != "" {
				t.Fatalf("generate: %s", gen.Error)
			}
			found := false
			for _, diag := range gen.Diagnostics {
				if diag.Code == "static-data-untyped" && strings.Contains(strings.Join(diag.Args, " "), ".errorData") {
					found = true
				}
			}
			if !found {
				t.Errorf("%s, %s: want static-data-untyped at .errorData, got %+v", spelling, call, gen.Diagnostics)
			}
		}
	}
}

// staticOwnRouter is a package named @mionjs/router declaring its own two thrown errors routes, as the real one does.
var staticOwnRouter = map[string]string{
	"router/package.json": `{"name": "@mionjs/router"}`,
	"router/handlers.ts": "import type {InjectTypeFnArgs} from '@mionjs/run-types';\n" +
		"export declare function route<P extends unknown[], R>(handler: (ctx: unknown, ...params: P) => R, opts?: object, " +
		"paramsFns?: InjectTypeFnArgs<P, 'validate'>, returnFns?: InjectTypeFnArgs<R, 'prepareForJsonClone', 'restoreFromJsonClone'>): R;\n",
	"router/errors.routes.ts": "import {route} from './handlers.ts';\nimport {RpcError, type AnyRpcError} from '@mionjs/core';\n" +
		"export const thrownErrors = route((_ctx: unknown): Record<string, AnyRpcError> => ({}));\n" +
		"export const platformError = route((_ctx: unknown): AnyRpcError => new RpcError({type: 'platform-error', publicMessage: 'x'}));\n",
}

// TestStaticEmit_RouterOwnSlotRoutes: the router's own thrown errors routes are the slot, so their encoder and
// reader pass the catch-all's errorData with no diagnostic; the same reader in user code is still refused.
func TestStaticEmit_RouterOwnSlotRoutes(t *testing.T) {
	sources := map[string]string{"core.d.ts": staticCoreDTS}
	for name, source := range staticOwnRouter {
		sources[name] = source
	}
	diags, files := staticBuild(t, sources)
	for _, diag := range diags {
		t.Errorf("no diagnostic expected for the router's own routes, got %s %v", diag.Code, diag.Args)
	}
	all := ""
	for _, path := range sortedPaths(files) {
		all += files[path] + "\n"
	}
	for _, want := range []string{"errorData?: unknown}", "p0.errorData = v.errorData"} {
		if !strings.Contains(all, want) {
			t.Errorf("want `%s`: the slot routes pass a thrown error's errorData:\n%s", want, all)
		}
	}
}

// TestStaticEmit_UserReaderOfTheSlotStaysRefused: next to the router's own routes, a user reader of the slot shape is
// refused in both call shapes, as is a user route returning the catch-all.
func TestStaticEmit_UserReaderOfTheSlotStaysRefused(t *testing.T) {
	sources := map[string]string{"core.d.ts": staticCoreDTS, "router.d.ts": staticRouterDTS,
		"reader.ts": "import {createRestoreFromJsonFn} from '@mionjs/run-types';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"export const restoreT = createRestoreFromJsonFn<Record<string, AnyRpcError>>();\n",
		"readerValue.ts": "import {createRestoreFromJsonFn} from '@mionjs/run-types';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"declare const sample: Record<string, AnyRpcError>;\nexport const restoreV = createRestoreFromJsonFn(sample);\n",
		"userRoute.ts": "import {route} from '@mionjs/router';\nimport {type AnyRpcError} from '@mionjs/core';\n" +
			"export const r = route((_ctx: unknown, id: string): AnyRpcError => { throw new Error(id); });\n",
	}
	for name, source := range staticOwnRouter {
		sources["own/"+name] = source
	}
	diags, _ := staticBuild(t, sources)
	refused := map[string]bool{}
	for _, diag := range diags {
		if diag.Code != "static-data-untyped" {
			continue
		}
		file := filepath.Base(diag.Site.FilePath)
		if strings.Contains(diag.Site.FilePath, "/own/") {
			t.Errorf("the router's own routes must report nothing, got %v at %s", diag.Args, diag.Site.FilePath)
		}
		refused[file] = true
	}
	for _, file := range []string{"reader.ts", "readerValue.ts", "userRoute.ts"} {
		if !refused[file] {
			t.Errorf("%s: want static-data-untyped, got %+v", file, diags)
		}
	}
}
