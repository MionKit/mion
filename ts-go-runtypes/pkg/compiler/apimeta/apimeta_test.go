package apimeta

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// clientDts is an ambient stand-in for the `@mionjs/client` surface the lane
// reads: the subrequest interfaces carrying the route id and the API in their
// type parameters, the dispatch methods with their trailing marker slot, the
// routes / middlewares proxies threading the key path, the batch builder and
// `initClient`, which carries no marker: the lane rides a generated module.
// The marker comes from the REAL
// `@mionjs/run-types` package, so the brand checks run against the shipped
// declaration.
const clientDts = `declare module '@mionjs/client' {
  import type {InjectApiMetadata} from '@mionjs/run-types';
  export interface RouteSubRequest<PH, Id extends string = string, RA = any> {
    id: Id;
    call(setup?: unknown, apiMetadata?: InjectApiMetadata<RA, Id>): Promise<unknown>;
    typeErrors(apiMetadata?: InjectApiMetadata<RA, Id>): Promise<unknown>;
  }
  export interface MiddlewareHooks<PH> {
    onRequest(handler: (call: (...params: Parameters<PH>) => void) => void): MiddlewareHooks<PH>;
  }
  type Handler = (...args: any[]) => any;
  export type ClientRoutes<RA, Prefix extends string = '', Root = RA> = {
    [K in keyof RA as RA[K] extends {type: 1} ? K : RA[K] extends {type: number} ? never : K]: RA[K] extends {type: 1; handler: infer H extends Handler}
      ? (...params: Parameters<H>) => RouteSubRequest<H, ` + "`${Prefix}${K & string}`" + `, Root>
      : ClientRoutes<RA[K], ` + "`${Prefix}${K & string}/`" + `, Root>;
  };
  export type ClientMiddlewares<RA, Prefix extends string = '', Root = RA> = {
    [K in keyof RA as RA[K] extends {type: 2 | 3} ? K : RA[K] extends {type: number} ? never : K]: RA[K] extends {type: 2 | 3; handler: infer H extends Handler}
      ? MiddlewareHooks<H>
      : ClientMiddlewares<RA[K], ` + "`${Prefix}${K & string}/`" + `, Root>;
  };
  export type ApiOf<Routes extends {id: string}[]> = Routes[number] extends RouteSubRequest<any, any, infer RA> ? RA : never;
  export interface BatchBuilder<Routes extends RouteSubRequest<any>[]> {
    call(setup?: unknown, apiMetadata?: InjectApiMetadata<ApiOf<Routes>, Routes[number]['id']>): Promise<unknown>;
  }
  export function batch<R extends RouteSubRequest<any>[]>(routes: [...R]): BatchBuilder<R>;
  export function initClient<RA>(o?: unknown): {routes: ClientRoutes<RA>; middlewares: ClientMiddlewares<RA>};
}
`

// apiType is the shape PublicApi<typeof routes> takes: every public method
// with its handler type number, the options the router resolved and the
// compiled types, nested under sub-trees. A headers middleware (auth), a plain
// middleware before the users group, one after it, and routes at two levels.
const apiType = `type Headers = {headers: {authorization: string}};
type Opts<M> = {alwaysRun: false; description: undefined; parser: {params: 'clone'; return: 'clone'}; isMutation: M};
type MfOpts = {alwaysRun: false; description: undefined; parser: {params: 'clone'; return: 'clone'}};
export type Api = {
  auth: {type: 3; handler: (h: Headers) => Promise<void>; options: MfOpts; types?: {params: []; return: void; headers: Headers; isAsync: false}};
  log: {type: 2; handler: (line: string) => Promise<string>; options: MfOpts; types?: {params: [line: string]; return: string; headers: never; isAsync: false}};
  users: {
    getById: {type: 1; handler: (id: number) => Promise<{id: number; name: string}>; options: Opts<false>; types?: {params: [id: number]; return: {id: number; name: string}; headers: never; isAsync: true}};
    audit: {type: 2; handler: (why: string) => Promise<void>; options: MfOpts; types?: {params: [why: string]; return: void; headers: never; isAsync: false}};
    remove: {type: 1; handler: (id: number) => Promise<boolean>; options: {alwaysRun: false; description: 'drop'; parser: {params: 'compact'; return: 'mutate'}; isMutation: true; sanitizeParams: true; maxBodySize: undefined}; types?: {params: [id: number]; return: boolean; headers: never; isAsync: false}};
  };
  after: {type: 2; handler: (n: number) => Promise<number>; options: MfOpts; types?: {params: [n: number]; return: number; headers: never; isAsync: false}};
  sum: {type: 1; handler: (a: number, b: number) => Promise<number>; options: Opts<undefined>; types?: {params: [a: number, b: number]; return: number; headers: never; isAsync: false}};
};
`

// fixture prefixes a consumer body with the client import and the API type.
func fixture(body string) string {
	return "import {initClient, batch} from '@mionjs/client';\n" + apiType + "const {routes, middlewares} = initClient<Api>({baseURL: 'x'});\n" + body
}

type overlayProgram struct {
	typeChecker *checker.Checker
	markerOpts  marker.Options
	prog        *program.Program
	files       []string
}

func setupOverlay(t *testing.T, files map[string]string) overlayProgram {
	t.Helper()
	realMarker, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package unavailable: %v", err)
	}
	cwd := tspath.NormalizePath(t.TempDir())
	overlay := map[string]string{}
	var abs []string
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := tspath.ResolvePath(cwd, name)
		overlay[path] = files[name]
		abs = append(abs, path)
	}
	clientPath := tspath.ResolvePath(cwd, "client.d.ts")
	overlay[clientPath] = clientDts
	abs = append(abs, clientPath)
	for rel, content := range realMarker {
		overlay[tspath.ResolvePath(cwd, rel)] = content
	}
	prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: overlay}, abs)
	if err != nil {
		t.Fatalf("program.NewInferred: %v", err)
	}
	typeChecker, releaseLease := prog.TS.GetTypeChecker(context.Background())
	if typeChecker == nil {
		t.Fatalf("GetTypeChecker returned nil")
	}
	t.Cleanup(func() {
		if releaseLease != nil {
			releaseLease()
		}
	})
	return overlayProgram{typeChecker: typeChecker, markerOpts: marker.WithDefaults(marker.Options{FS: prog.FS}), prog: prog, files: abs}
}

func (overlay overlayProgram) extract() ([]Site, []diagnostics.Diagnostic) {
	return ExtractFromProgramCached(overlay.typeChecker, overlay.markerOpts, overlay.prog, overlay.files, nil)
}

func extractBody(t *testing.T, body string) ([]Site, []diagnostics.Diagnostic) {
	t.Helper()
	return setupOverlay(t, map[string]string{"a.ts": fixture(body)}).extract()
}

func idsOf(site Site) string { return strings.Join(site.Ids, ",") }

func TestExtract_EveryDispatchKindNamesItsRouteAndTheApi(t *testing.T) {
	sites, diags := extractBody(t, `
export const a = routes.users.getById(1).call();
export const b = routes.users.getById(1).typeErrors();
export const c = routes.sum(1, 2).call({signal: undefined});
// a middleware is hooks only, it carries no dispatch point
export const d = middlewares.auth.onRequest((auth) => auth({headers: {authorization: 'x'}}));
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	got := sites
	want := []struct{ callee, ids string }{
		{"call", "users/getById"},
		{"typeErrors", "users/getById"},
		{"call", "sum"},
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d dispatch sites, got %d: %+v", len(want), len(got), got)
	}
	for i, site := range got {
		if site.CalleeName != want[i].callee || idsOf(site) != want[i].ids {
			t.Errorf("site %d: got %s %q, want %s %q", i, site.CalleeName, idsOf(site), want[i].callee, want[i].ids)
		}
		if site.ApiType == nil || site.Checker == nil {
			t.Errorf("site %d carries no API type", i)
		}
		if site.InjectPos != site.End-1 {
			t.Errorf("site %d injects at %d, want the closing paren at %d", i, site.InjectPos, site.End-1)
		}
	}
	// a call with no written argument pads the setup slot; one with the setup
	// written pads nothing
	if got[0].InjectPad != 1 || got[2].InjectPad != 0 {
		t.Errorf("padding: call() %d (want 1), call(setup) %d (want 0)", got[0].InjectPad, got[2].InjectPad)
	}
	// typeErrors carries the marker in slot 0
	if got[1].InjectPad != 0 {
		t.Errorf("typeErrors must pad nothing: %d", got[1].InjectPad)
	}
	for _, site := range sites {
		if site.CalleeName == "initClient" {
			t.Fatalf("initClient carries no marker any more, so it is not a site: %+v", site)
		}
	}
}

func TestExtract_IdSurvivesDestructuringAliasingAndStoredSubrequests(t *testing.T) {
	sites, diags := extractBody(t, `
const {users} = routes;
const {getById} = users;
const alias = getById;
const stored = alias(1);
export const a = stored.call();
function run<S extends {call(setup?: unknown): unknown}>(sub: S) { return sub.call(); }
export const b = run(routes.users.remove(2));
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	got := sites
	// The stored subrequest keeps its id. The call inside the structural
	// helper resolves against the helper's own constraint, which carries no
	// marker, so it is not a site (and not a widened one either): nothing is
	// bundled through such a helper, which the docs say.
	if len(got) != 1 || idsOf(got[0]) != "users/getById" {
		t.Fatalf("expected the stored call only, got %+v", got)
	}
}

func TestExtract_BatchNamesTheUnionOfItsRoutes(t *testing.T) {
	sites, diags := extractBody(t, `
export const b = batch([routes.users.getById(1), routes.sum(1, 2), routes.users.getById(3)]).call();
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	got := sites
	if len(got) != 1 || idsOf(got[0]) != "sum,users/getById" {
		t.Fatalf("expected one batch site over sum + users/getById, got %+v", got)
	}
	if got[0].ModuleBasename() != got[0].ModuleBasename() || !strings.HasPrefix(got[0].ModuleBasename(), "s/b_") {
		t.Errorf("a batch site module is hashed over its id set: %q", got[0].ModuleBasename())
	}
}

// TestExtract_WidenedIdIsAnUnreportedSite: the extractor cannot pick rpc-client-route-id-widened or rpc-client-route-id-widened-fetched, fetching is a program fact.
func TestExtract_WidenedIdIsAnUnreportedSite(t *testing.T) {
	body := `
function run(sub: {call(setup?: unknown): unknown}) { return sub.call(); }
export const a = run(routes.sum(1, 2));
import type {RouteSubRequest} from '@mionjs/client';
function wide(sub: RouteSubRequest<any>) { return sub.call(); }
export const b = wide(routes.sum(1, 2));
`
	sites, diags := extractBody(t, body)
	if len(diags) != 0 {
		t.Fatalf("a widened id is reported by the session, got %+v", diags)
	}
	if len(sites) != 1 || !sites[0].Widened || sites[0].Ids != nil || sites[0].ApiType == nil {
		t.Fatalf("expected one widened site carrying its API type, got %+v", sites)
	}
	if reps := Replacements(sites); len(reps) != 0 {
		t.Errorf("nothing is spliced into a widened call, got %+v", reps)
	}
	if files := Files(sites); len(files) != 0 {
		t.Errorf("a widened call's file is not a bundle site file, got %v", files)
	}
}

func TestExtract_WrittenSlotIsAPassThrough(t *testing.T) {
	sites, diags := extractBody(t, `
export const a = routes.sum(1, 2).call(undefined, 'already' as any);
`)
	if len(diags) != 0 || len(sites) != 0 {
		t.Fatalf("a written marker slot must not be spliced again: sites %+v diags %+v", sites, diags)
	}
}

func TestExtract_UnrelatedCallsAreNotSites(t *testing.T) {
	sites, diags := extractBody(t, `
const other = {call(): number { return 1; }, typeErrors(): void {}};
export const a = other.call();
export const b = other.typeErrors();
`)
	if len(diags) != 0 || len(sites) != 0 {
		t.Fatalf("same-named methods without the brand must not match: %+v %+v", sites, diags)
	}
}

func TestReplacements_EverySiteGetsItsModuleBinding(t *testing.T) {
	sites, _ := extractBody(t, `
export const a = routes.users.getById(1).call();
`)
	reps := Replacements(sites)
	if len(reps) != 1 {
		t.Fatalf("expected one site replacement and nothing else, got %+v", reps)
	}
	site := reps[0]
	if site.ImportFrom != importpath.ApiModule("s/users/getById") || site.Text != "undefined, __rt_s$2Fusers$2FgetById" || site.ImportBinding != "__rt_s$2Fusers$2FgetById" {
		t.Errorf("site replacement %+v", site)
	}
	// a written setup argument gets the separator, a trailing comma none
	withSetup, _ := extractBody(t, "export const a = routes.users.getById(1).call({signal: undefined});\nexport const b = routes.sum(1, 2).call(\n  {},\n);\n")
	texts := map[string]bool{}
	for _, rep := range Replacements(withSetup) {
		texts[rep.Text] = true
	}
	if !texts[", __rt_s$2Fusers$2FgetById"] || !texts["__rt_s$2Fsum"] {
		t.Errorf("splice texts %v", texts)
	}
}

func walkFixture(t *testing.T) *Tree {
	t.Helper()
	overlay := setupOverlay(t, map[string]string{"a.ts": fixture("export const a = routes.sum(1, 2).call();\n")})
	sites, diags := overlay.extract()
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	site := sites[0]
	tree, problem := WalkApi(site.Checker, site.ApiType)
	if problem != "" {
		t.Fatalf("WalkApi: %s", problem)
	}
	return tree
}

func TestWalkApi_ReadsEveryMethodInOrderWithItsChain(t *testing.T) {
	tree := walkFixture(t)
	wantOrder := []string{"auth", "log", "users/getById", "users/audit", "users/remove", "after", "sum"}
	var gotOrder []string
	for _, method := range tree.Methods {
		gotOrder = append(gotOrder, method.Id)
	}
	if strings.Join(gotOrder, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("method order %v, want %v", gotOrder, wantOrder)
	}
	// chains: the router runs the middlewares declared before a route at its
	// level before it, the ones after it after, nested inside the parent's
	getById := tree.ById["users/getById"]
	if strings.Join(getById.MiddlewareIds, ",") != "auth,log,users/audit,after" {
		t.Errorf("users/getById chain %v", getById.MiddlewareIds)
	}
	remove := tree.ById["users/remove"]
	if strings.Join(remove.MiddlewareIds, ",") != "auth,log,users/audit,after" {
		t.Errorf("users/remove chain %v", remove.MiddlewareIds)
	}
	sum := tree.ById["sum"]
	if strings.Join(sum.MiddlewareIds, ",") != "auth,log,after" {
		t.Errorf("sum chain %v", sum.MiddlewareIds)
	}
	if tree.ById["log"].MiddlewareIds != nil {
		t.Errorf("a middleware has no chain of its own: %v", tree.ById["log"].MiddlewareIds)
	}
	if getById.NestLevel != 1 || sum.NestLevel != 0 || strings.Join(getById.Pointer, "/") != "users/getById" {
		t.Errorf("nesting: getById nest %d pointer %v, sum nest %d", getById.NestLevel, getById.Pointer, sum.NestLevel)
	}
	if getById.Type != TypeRoute || tree.ById["auth"].Type != TypeHeadersMiddleware || tree.ById["log"].Type != TypeMiddleware {
		t.Errorf("types: getById %d auth %d log %d", getById.Type, tree.ById["auth"].Type, tree.ById["log"].Type)
	}
	if !getById.IsAsync || remove.IsAsync {
		t.Errorf("isAsync: getById %v remove %v", getById.IsAsync, remove.IsAsync)
	}
	if tree.ById["auth"].Headers == nil || getById.Headers != nil {
		t.Errorf("only the headers middleware carries a HeadersSubset type")
	}
	if getById.Params == nil || getById.Return == nil {
		t.Errorf("compiled types missing on getById")
	}
}

func TestWalkApi_ReadsResolvedOptionsAndDropsUndefinedKeys(t *testing.T) {
	tree := walkFixture(t)
	remove := tree.ById["users/remove"].Options
	if remove["description"] != "drop" || remove["isMutation"] != true || remove["sanitizeParams"] != true || remove["alwaysRun"] != false {
		t.Errorf("remove options %v", remove)
	}
	if _, present := remove["maxBodySize"]; present {
		t.Errorf("an undefined option must be absent, got %v", remove["maxBodySize"])
	}
	parser, _ := remove["parser"].(map[string]any)
	if parser["params"] != "compact" || parser["return"] != "mutate" {
		t.Errorf("remove parser %v", parser)
	}
	getById := tree.ById["users/getById"].Options
	if getById["isMutation"] != false {
		t.Errorf("query pins isMutation false, got %v", getById["isMutation"])
	}
	if _, present := tree.ById["sum"].Options["isMutation"]; present {
		t.Errorf("route() leaves isMutation undefined, so absent")
	}
	if len(tree.ById["sum"].WidenedOptions) != 0 {
		t.Errorf("no widened option expected: %v", tree.ById["sum"].WidenedOptions)
	}
}

// A number enum member reaches the client as its number, not as the text `Size.Big`.
func TestWalkApi_EnumMemberOptionIsItsValue(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": `import {initClient} from '@mionjs/client';
enum Size {Big = 1 << 10}
type Api = {r: {type: 1; handler: (n: number) => Promise<number>; options: {alwaysRun: false; description: undefined; parser: {params: 'clone'; return: 'clone'}; isMutation: undefined; sanitizeParams: true; maxBodySize: Size.Big}; types?: {params: [n: number]; return: number; headers: never; isAsync: false}}};
const {routes} = initClient<Api>({});
export const a = routes.r(1).call();
`})
	sites, _ := overlay.extract()
	tree, problem := WalkApi(sites[0].Checker, sites[0].ApiType)
	if problem != "" {
		t.Fatalf("WalkApi: %s", problem)
	}
	if size := tree.ById["r"].Options["maxBodySize"]; size != float64(1024) {
		t.Errorf("maxBodySize %#v, want 1024", size)
	}
}

func TestWalkApi_WidenedOptionIsReportedNotGuessed(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": `import {initClient} from '@mionjs/client';
type Api = {r: {type: 1; handler: (n: number) => Promise<number>; options: {alwaysRun: false; description: undefined; parser: {params: 'clone'; return: 'clone'}; isMutation: undefined; sanitizeParams: boolean}; types?: {params: [n: number]; return: number; headers: never; isAsync: false}}};
const {routes} = initClient<Api>({});
export const a = routes.r(1).call();
`})
	sites, _ := overlay.extract()
	site := sites[0]
	tree, problem := WalkApi(site.Checker, site.ApiType)
	if problem != "" {
		t.Fatalf("WalkApi: %s", problem)
	}
	if strings.Join(tree.ById["r"].WidenedOptions, ",") != "sanitizeParams" {
		t.Errorf("widened %v", tree.ById["r"].WidenedOptions)
	}
	if _, present := tree.ById["r"].Options["sanitizeParams"]; present {
		t.Errorf("a widened option must stay unset")
	}
}

// Added `handler` keys ride the options as an intersection (rpc-router ResolvedRouteOptions); widened ones are reported.
func TestWalkApi_ReadsAddedOptionKeysOffTheIntersection(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": `import {initClient} from '@mionjs/client';
type Base = {alwaysRun: false; description: undefined; parser: {params: 'clone'; return: 'clone'}; isMutation: undefined};
type Types = {params: [n: number]; return: number; headers: never; isAsync: false};
type Auth = {headers: {authorization: string}};
type Api = {
  hidden: {type: 1; handler: (n: number) => Promise<number>; options: Base & {cors: false; audit: {level: 'high'}}; types?: Types};
  wide: {type: 1; handler: (n: number) => Promise<number>; options: Base & {cors: boolean}; types?: Types};
  log: {type: 2; handler: (n: number) => Promise<void>; options: Base & {cors: false}; types?: Types};
  token: {type: 3; handler: (h: Auth) => Promise<void>; options: Base & {cors: false}; types?: {params: []; return: void; headers: Auth; isAsync: false}};
};
const {routes} = initClient<Api>({});
export const a = routes.hidden(1).call();
export const b = routes.wide(1).call();
`})
	sites, _ := overlay.extract()
	for _, site := range sites {
		tree, problem := WalkApi(site.Checker, site.ApiType)
		if problem != "" {
			t.Fatalf("WalkApi: %s", problem)
		}
		hidden := tree.ById["hidden"].Options
		if hidden["cors"] != false || hidden["alwaysRun"] != false {
			t.Errorf("hidden options %v", hidden)
		}
		if audit, _ := hidden["audit"].(map[string]any); audit["level"] != "high" {
			t.Errorf("a nested added key is read whole, got %v", hidden["audit"])
		}
		for _, middlewareId := range []string{"log", "token"} {
			if tree.ById[middlewareId].Options["cors"] != false {
				t.Errorf("%s options %v", middlewareId, tree.ById[middlewareId].Options)
			}
		}
		if strings.Join(tree.ById["wide"].WidenedOptions, ",") != "cors" {
			t.Errorf("widened %v", tree.ById["wide"].WidenedOptions)
		}
		if _, present := tree.ById["wide"].Options["cors"]; present {
			t.Errorf("a widened added key must stay unset")
		}
	}
}

// Every value shape readOptions meets has a row: read whole, or reported widened, never guessed.
func TestReadOptions_EveryValueShapeHasARow(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": `import {initClient} from '@mionjs/client';
type Api = {r: {type: 1; handler: (n: number) => Promise<number>; options: {
  literal: 'x'; optional?: 7; union: boolean; nested: {inner: true}; wide: number; gone: undefined;
}; types?: {params: [n: number]; return: number; headers: never; isAsync: false}}};
const {routes} = initClient<Api>({});
export const a = routes.r(1).call();
`})
	sites, _ := overlay.extract()
	tree, problem := WalkApi(sites[0].Checker, sites[0].ApiType)
	if problem != "" {
		t.Fatalf("WalkApi: %s", problem)
	}
	options := tree.ById["r"].Options
	read := map[string]any{"literal": "x", "optional": float64(7), "nested": map[string]any{"inner": true}}
	for name, want := range read {
		if fmt.Sprint(options[name]) != fmt.Sprint(want) {
			t.Errorf("%s: read %v, want %v", name, options[name], want)
		}
	}
	if got := strings.Join(tree.ById["r"].WidenedOptions, ","); got != "union,wide" {
		t.Errorf("widened %s", got)
	}
	if _, present := options["gone"]; present {
		t.Errorf("an undefined option must be absent")
	}
	if len(options) != len(read) {
		t.Errorf("unexpected options %v", options)
	}
}

func TestWalkApi_RefusesALooseApi(t *testing.T) {
	cases := map[string]string{
		"remote api":      `type Api = {[key: string]: {type: number; handler: any; options: any; types?: unknown}};`,
		"no handler":      `type Api = {r: {type: 1; options: {}}};`,
		"untyped params":  `type Api = {r: {type: 1; handler: (n: number) => Promise<number>; options: {}; types?: {params: unknown; return: number; headers: never; isAsync: false}}};`,
		"unknown isAsync": `type Api = {r: {type: 1; handler: (n: number) => Promise<number>; options: {}; types?: {params: [n: number]; return: number; headers: never; isAsync: boolean}}};`,
		"empty group":     `type Api = {users: {}};`,
	}
	for name, api := range cases {
		t.Run(name, func(t *testing.T) {
			overlay := setupOverlay(t, map[string]string{"a.ts": "import {initClient} from '@mionjs/client';\n" + api + "\ndeclare const routes: {r: () => {call(setup?: unknown, m?: import('@mionjs/run-types').InjectApiMetadata<Api, 'r'>): unknown}};\nexport const a = routes.r().call();\n"})
			sites, _ := overlay.extract()
			got := sites
			if len(got) != 1 {
				t.Fatalf("expected the call site, got %+v", got)
			}
			if _, problem := WalkApi(got[0].Checker, got[0].ApiType); problem == "" {
				t.Errorf("%s: expected a problem", name)
			}
		})
	}
}

func TestSelect_RoutePlusChainAndMissingIds(t *testing.T) {
	tree := walkFixture(t)
	methods, missing := tree.Select([]string{"users/getById", "nope"})
	var ids []string
	for _, method := range methods {
		ids = append(ids, method.Id)
	}
	if strings.Join(ids, ",") != "auth,log,users/getById,users/audit,after" {
		t.Errorf("selected %v", ids)
	}
	if strings.Join(missing, ",") != "nope" {
		t.Errorf("missing %v", missing)
	}
	only, _ := tree.Select([]string{"log"})
	if len(only) != 1 || only[0].Id != "log" {
		t.Errorf("a middleware selects itself only: %v", only)
	}
}

func TestEscapeId_KeepsFoldersAndEscapesTheRest(t *testing.T) {
	if got := EscapeId("users/get-by_id.v2/x y"); got != "users/get-by_id$2Ev2/x$20y" {
		t.Errorf("EscapeId = %q", got)
	}
	if got := MethodModuleBasename("users/getById"); got != "m/users/getById" {
		t.Errorf("MethodModuleBasename = %q", got)
	}
}

// Marker test coverage rule: the lane reads the marker API through the same
// alias detection every marker uses, so both `getRunTypeId` call shapes still
// resolve beside a dispatch site and are not mistaken for one.
func TestExtract_GetRunTypeIdShapesBesideASiteAreNotSites(t *testing.T) {
	sites, diags := extractBody(t, `
import {getRunTypeId} from '@mionjs/run-types';
export const staticId = getRunTypeId<{id: number}>();
const value: {id: number} = {id: 1};
export const valueId = getRunTypeId(value);
export const a = routes.sum(1, 2).call();
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	if got := sites; len(got) != 1 || idsOf(got[0]) != "sum" {
		t.Fatalf("only the dispatch call is a site: %+v", got)
	}
}
