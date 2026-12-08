package requestbatch

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// routesType is the route map every fixture instantiates the client with.
const routesType = testfixtures.BatchRouteLeaf + `type Routes = {
  users: {getById: Route<(id: number) => {id: number; name: string}>; search: Route<(name: string, limit?: number) => string[]>};
  orders: {
    list: Route<(userId: number) => string[]>;
    getById: Route<(id: number) => {id: number}>;
    report: Route<(userId: number, status: string, limit: number) => string[]>;
    tail: Route<(userId: number, ...ids: number[]) => string[]>;
  };
};
`

// fixture prefixes a consumer body with the client import + route map.
func fixture(body string) string {
	return "import {initClient, batch, inputFrom, type RouteSubRequest} from '@mionjs/client';\n" + routesType + body
}

// overlayProgram builds an inferred program over the relative sources plus the
// ambient client module and the real marker package, and returns the handles
// the extractors need. abs holds the callers' files in map-iteration order, so
// tests that index in use a single consumer file.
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
	overlay[clientPath] = testfixtures.BatchClientDTS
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

func extractFromOverlay(t *testing.T, files map[string]string) ([]Site, []diagnostics.Diagnostic) {
	t.Helper()
	return setupOverlay(t, files).extract()
}

// oneSite asserts exactly one clean site came out of the fixture.
func oneSite(t *testing.T, body string) Site {
	t.Helper()
	sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(body)})
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
	}
	if len(sites) != 1 {
		t.Fatalf("expected 1 site, got %d: %+v", len(sites), sites)
	}
	return sites[0]
}

func diagnosticsDebug(diags []diagnostics.Diagnostic) string {
	lines := make([]string, 0, len(diags))
	for _, diag := range diags {
		lines = append(lines, diagnostics.FormatDebug(diag))
	}
	return strings.Join(lines, "\n")
}

func TestExtract_InlineElements(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": fixture(`
const {routes} = initClient<Routes>();
export const b = batch([routes.users.getById(1), routes.orders.list(2)]);
`)})
	sites, diags := overlay.extract()
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
	}
	if len(sites) != 1 {
		t.Fatalf("expected 1 site, got %d", len(sites))
	}
	site := sites[0]
	if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
		t.Errorf("RouteIds = %q", got)
	}
	if !strings.HasPrefix(site.BatchId, BatchIdPrefix) || len(site.BatchId) != len(BatchIdPrefix)+14 {
		t.Errorf("BatchId = %q, want b_<14 chars>", site.BatchId)
	}
	if site.BatchId != BatchId(site.RouteIds, site.Mappings) {
		t.Errorf("BatchId %q != BatchId(RouteIds, Mappings) %q", site.BatchId, BatchId(site.RouteIds, site.Mappings))
	}
	if want := ", {'users/getById,orders/list': '" + site.BatchId + "'}"; site.InjectText != want {
		t.Errorf("InjectText = %q, want %q", site.InjectText, want)
	}
	source := overlay.prog.SourceFile(site.FilePath)
	if source == nil {
		t.Fatalf("source file %s missing from program", site.FilePath)
	}
	if text := source.Text(); site.InjectPos >= len(text) || text[site.InjectPos] != ')' {
		t.Errorf("InjectPos %d does not sit on the call's closing paren", site.InjectPos)
	}
	if site.InjectPos != site.End-1 {
		t.Errorf("InjectPos = %d, want End-1 = %d", site.InjectPos, site.End-1)
	}
	if len(site.Mappings) != 0 {
		t.Errorf("unexpected mappings %+v", site.Mappings)
	}
	if site.CalleeName != "batch" || site.CalleeModule != ClientModule {
		t.Errorf("callee attribution = %q / %q", site.CalleeName, site.CalleeModule)
	}
}

// ---------------------------------------------------------------------------
// Shape coverage. The extractor is a static resolution over arbitrary client
// code, so every shape a client author writes is pinned here: the exact
// RouteIds / Mappings / InjectText it produces, or the exact diagnostic code,
// args and location it fails with.
// ---------------------------------------------------------------------------

// markerImport is the type-only import the wrapper-forwarding fixtures need.
const markerImport = "import type {PureFunction, InjectPureFnId, InjectBatchId} from '@mionjs/run-types';\n"

// routesBound is the standard client bootstrap of a single-file fixture.
const routesBound = "const {routes} = initClient<Routes>();\n"

// anyMapper stands in for a mapper's id in an expected mapping string: every
// mapper is written inline, so its id is its location plus a body hash, which the
// pure-fn lane test pins rather than this one.
const anyMapper = "*"

// mappingString renders a mapping as `from>to#index@key`, with the mapper id
// shortened to anyMapper.
func mappingString(mapping Mapping) string {
	key := anyMapper
	if mapping.MapperKey == "" {
		key = ""
	}
	return mapping.FromId + ">" + mapping.ToId + "#" + strconv.Itoa(mapping.ParamIndex) + "@" + key
}

func mappingsString(mappings []Mapping) string {
	parts := make([]string, 0, len(mappings))
	for _, mapping := range mappings {
		parts = append(parts, mappingString(mapping))
	}
	return strings.Join(parts, " ")
}

// assertSite pins a site's route ids, mappings and injected text; wantInject "" means `, {'<lookup key>': 'b_<id>'}`.
func assertSite(t *testing.T, site Site, wantRoutes, wantMappings, wantInject string) {
	t.Helper()
	if got := strings.Join(site.RouteIds, ","); got != wantRoutes {
		t.Errorf("RouteIds = %q, want %q", got, wantRoutes)
	}
	if got := mappingsString(site.Mappings); got != wantMappings {
		t.Errorf("Mappings = %q, want %q", got, wantMappings)
	}
	if wantInject == "" {
		wantInject = ", {'" + batchLookupKey(site) + "': '" + site.BatchId + "'}"
	}
	if site.InjectText != wantInject {
		t.Errorf("InjectText = %q, want %q", site.InjectText, wantInject)
	}
	if site.BatchId != BatchId(site.RouteIds, site.Mappings) {
		t.Errorf("BatchId %q is not BatchId(RouteIds, Mappings)", site.BatchId)
	}
}

// endLineOf returns the 1-based line the first occurrence of needle ends on,
// the line a diagnostic reported at that node must end on (a node's start
// swallows leading trivia, its end is exact).
func endLineOf(t *testing.T, source, needle string) int {
	t.Helper()
	offset := strings.Index(source, needle)
	if offset < 0 {
		t.Fatalf("needle %q not in fixture", needle)
	}
	return strings.Count(source[:offset+len(needle)], "\n") + 1
}

// assertDiagAt pins a diagnostic's args and the line it ends on.
func assertDiagAt(t *testing.T, diag diagnostics.Diagnostic, source, needle, wantArgs string) {
	t.Helper()
	if got := strings.Join(diag.Args, "|"); got != wantArgs {
		t.Errorf("%s args = %q, want %q", diag.Code, got, wantArgs)
	}
	if want := endLineOf(t, source, needle); diag.Site.EndLine != want {
		t.Errorf("%s reported ending on line %d, want line %d (%q)", diag.Code, diag.Site.EndLine, want, needle)
	}
}

// singleDiag asserts a fixture yields no site and exactly one diagnostic of code.
func singleDiag(t *testing.T, body, code string) diagnostics.Diagnostic {
	t.Helper()
	sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(body)})
	if len(sites) != 0 {
		t.Fatalf("expected no site, got %+v", sites)
	}
	if len(diags) != 1 || diags[0].Code != code {
		t.Fatalf("expected exactly one %s, got: %s", code, diagnosticsDebug(diags))
	}
	if diags[0].Site.StartLine == 0 || diags[0].Site.EndLine == 0 {
		t.Errorf("%s must carry a source location", code)
	}
	return diags[0]
}

// Shape 1: inline, const-bound, let-bound and mixed elements all read the same
// ordered route list and therefore the same id; order changes the id.
func TestShapes_ElementBindings(t *testing.T) {
	cases := map[string]string{
		"inline":      routesBound + "export const b = batch([routes.users.getById(1), routes.orders.list(2)]);",
		"const-bound": routesBound + "const user = routes.users.getById(1);\nconst orders = routes.orders.list(2);\nexport const b = batch([user, orders]);",
		"let-bound":   routesBound + "let user = routes.users.getById(1);\nlet orders = routes.orders.list(2);\nexport const b = batch([user, orders]);",
		"mixed":       routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.list(2)]);",
	}
	ids := map[string]string{}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			site := oneSite(t, body)
			assertSite(t, site, "users/getById,orders/list", "", "")
			ids[name] = site.BatchId
		})
	}
	for name, id := range ids {
		if id != ids["inline"] {
			t.Errorf("%s hashed %q, inline hashed %q", name, id, ids["inline"])
		}
	}
	reversed := oneSite(t, routesBound+"export const b = batch([routes.orders.list(2), routes.users.getById(1)]);")
	if reversed.BatchId == ids["inline"] {
		t.Errorf("route order must change the id, both %q", reversed.BatchId)
	}
}

// Shape 2: every way of reaching the routes proxy from initClient().
func TestShapes_RootShapes(t *testing.T) {
	cases := map[string]string{
		"destructured":                       routesBound + "export const b = batch([routes.users.getById(1)]);",
		"destructured renamed":               "const {routes: r} = initClient<Routes>();\nexport const b = batch([r.users.getById(1)]);",
		"client object":                      "const c = initClient<Routes>();\nexport const b = batch([c.routes.users.getById(1)]);",
		"client object let":                  "let c = initClient<Routes>();\nexport const b = batch([c.routes.users.getById(1)]);",
		"nested destructuring":               "const {routes: {users}} = initClient<Routes>();\nexport const b = batch([users.getById(1)]);",
		"sub-proxy const":                    routesBound + "const users = routes.users;\nexport const b = batch([users.getById(1)]);",
		"sub-proxy chain two deep":           "const c = initClient<Routes>();\nconst r = c.routes;\nconst users = r.users;\nexport const b = batch([users.getById(1)]);",
		"element access":                     routesBound + "export const b = batch([routes['users'].getById(1)]);",
		"element access whole chain":         "const c = initClient<Routes>();\nexport const b = batch([c['routes']['users']['getById'](1)]);",
		"renamed initClient import":          "import {initClient as makeClient, batch} from '@mionjs/client';\n" + routesType + "const {routes} = makeClient<Routes>();\nexport const b = batch([routes.users.getById(1)]);",
		"destructured from a client":         "const client = initClient<Routes>();\nconst {routes} = client;\nexport const b = batch([routes.users.getById(1)]);",
		"destructured renamed from a client": "const client = initClient<Routes>();\nconst {routes: api} = client;\nexport const b = batch([api.users.getById(1)]);",
		"nested from a client":               "const client = initClient<Routes>();\nconst {routes: {users}} = client;\nexport const b = batch([users.getById(1)]);",
		"destructured from client.routes":    "const client = initClient<Routes>();\nconst {users} = client.routes;\nexport const b = batch([users.getById(1)]);",
		"destructured through a const chain": "const client = initClient<Routes>();\nconst alias = client;\nconst {routes} = alias;\nexport const b = batch([routes.users.getById(1)]);",
		"destructured from a wrapped client": "const client = initClient<Routes>();\nconst {routes} = (client as typeof client)!;\nexport const b = batch([routes.users.getById(1)]);",
		"initClient() inline in the chain":   "export const b = batch([initClient<Routes>().routes.users.getById(1)]);",
		"routes read off initClient()":       "const routes = initClient<Routes>().routes;\nexport const b = batch([routes.users.getById(1)]);",
		"namespace initClient import":        "import * as client from '@mionjs/client';\nimport {batch} from '@mionjs/client';\n" + routesType + "const {routes} = client.initClient<Routes>();\nexport const b = batch([routes.users.getById(1)]);",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			source := body
			if !strings.HasPrefix(body, "import ") {
				source = fixture(body)
			}
			sites, diags := extractFromOverlay(t, map[string]string{"a.ts": source})
			if len(diags) != 0 || len(sites) != 1 {
				t.Fatalf("sites=%+v diags=%s", sites, diagnosticsDebug(diags))
			}
			assertSite(t, sites[0], "users/getById", "", "")
		})
	}
}

// Shape 3: the routes proxy imported from another module, as a named import,
// a namespace import, through a re-export barrel and through `export *`.
func TestShapes_ImportedRoutes(t *testing.T) {
	const apiTs = "import {initClient} from '@mionjs/client';\n" + routesType + "export const {routes} = initClient<Routes>();\nexport const client = initClient<Routes>();\n"
	consumer := func(imports, element string) string {
		return "import {batch} from '@mionjs/client';\n" + imports + "export const b = batch([" + element + "]);\n"
	}
	files := map[string]string{
		"api.ts":       apiTs,
		"barrel.ts":    "export {routes} from './api.ts';\n",
		"star.ts":      "export * from './api.ts';\n",
		"named.ts":     consumer("import {routes} from './api.ts';\n", "routes.users.getById(1)"),
		"renamed.ts":   consumer("import {routes as r} from './api.ts';\n", "r.users.getById(1)"),
		"namespace.ts": consumer("import * as api from './api.ts';\n", "api.routes.users.getById(1)"),
		"nsclient.ts":  consumer("import * as api from './api.ts';\n", "api.client.routes.users.getById(1)"),
		"client.ts":    consumer("import {client} from './api.ts';\n", "client.routes.users.getById(1)"),
		"barreled.ts":  consumer("import {routes} from './barrel.ts';\n", "routes.users.getById(1)"),
		"starred.ts":   consumer("import {routes} from './star.ts';\n", "routes.users.getById(1)"),
		"nsstar.ts":    consumer("import * as all from './star.ts';\n", "all.routes.users.getById(1)"),
		"nsbarrel.ts":  consumer("import * as all from './barrel.ts';\n", "all.routes.users.getById(1)"),
		"subproxy.ts":  consumer("import {routes} from './api.ts';\nconst users = routes.users;\n", "users.getById(1)"),
		"nssub.ts":     consumer("import * as api from './api.ts';\nconst users = api.routes.users;\n", "users.getById(1)"),
		"destruct.ts":  consumer("import {client} from './api.ts';\nconst {routes} = client;\n", "routes.users.getById(1)"),
		"nsdestr.ts":   consumer("import * as api from './api.ts';\nconst {routes} = api.client;\n", "routes.users.getById(1)"),
	}
	sites, diags := extractFromOverlay(t, files)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
	}
	if len(sites) != 13 {
		t.Fatalf("expected 13 sites (one per consumer), got %d", len(sites))
	}
	for _, site := range sites {
		assertSite(t, site, "users/getById", "", "")
		if site.BatchId != sites[0].BatchId {
			t.Errorf("%s hashed %q, want the shared id %q", site.FilePath, site.BatchId, sites[0].BatchId)
		}
	}
}

// Shape 3b: the id rides the type, so any client a typed value hands over reads, however it was reached.
func TestShapes_AnyTypedClient(t *testing.T) {
	const client = "type Client = ReturnType<typeof initClient<Routes>>;\n"
	cases := map[string]string{
		"vue inject()":                            client + "declare function inject<T>(key: string): T;\nconst {routes} = inject<Client>('api');\nexport const b = batch([routes.users.getById(1)]);",
		"composable":                              "function useApi() { return initClient<Routes>(); }\nconst {routes} = useApi();\nexport const b = batch([routes.users.getById(1)]);",
		"nuxt useNuxtApp()":                       client + "declare function useNuxtApp(): {$client: Client};\nexport const b = batch([useNuxtApp().$client.routes.users.getById(1)]);",
		"client from a parameter":                 client + "export function f(client: Client) { const {routes} = client; return batch([routes.users.getById(1)]); }",
		"this.routes in a class":                  "export class Store {\n  routes = initClient<Routes>().routes;\n  plan() { return batch([this.routes.users.getById(1)]); }\n}",
		"optional chaining":                       client + "const c = initClient<Routes>() as Client | undefined;\nexport const b = batch([c?.routes.users.getById(1)!]);",
		"computed member":                         routesBound + "declare const name: 'users';\nexport const b = batch([routes[name].getById(1)]);",
		"inferred helper":                         routesBound + "function getUser(id: number) { return routes.users.getById(id); }\nexport const b = batch([getUser(1)]);",
		"route from a parameter":                  routesBound + "export function f(u: RouteSubRequest<any, 'users/getById'>) { return batch([u]); }",
		"object property":                         routesBound + "const obj = {req: routes.users.getById(1)};\nexport const b = batch([obj.req]);",
		"array index":                             routesBound + "const arr = [routes.users.getById(1)];\nexport const b = batch([arr[0]]);",
		"element from map":                        routesBound + "const ids = [1, 2];\nexport const b = batch([ids.map((id) => routes.users.getById(id))[0]]);",
		"await element":                           routesBound + "export async function f() { return batch([await routes.users.getById(1)]); }",
		"var binding":                             routesBound + "var r = routes.users.getById(1);\nexport const b = batch([r]);",
		"let reassigned":                          routesBound + "let r = routes.users.getById(1);\nr = routes.users.getById(2);\nexport const b = batch([r]);",
		"let assigned later":                      routesBound + "let r;\nr = routes.users.getById(1);\nexport const b = batch([r]);",
		"routes reassigned":                       "let {routes} = initClient<Routes>();\nroutes = initClient<Routes>().routes;\nexport const b = batch([routes.users.getById(1)]);",
		"ternary on the same route":               routesBound + "declare const cond: boolean;\nexport const b = batch([cond ? routes.users.getById(1) : routes.users.getById(2)]);",
		"destructured from ternary":               "const client = initClient<Routes>();\ndeclare const flag: boolean;\nconst {routes} = flag ? client : client;\nexport const b = batch([routes.users.getById(1)]);",
		"destructured through a long alias chain": depthChain(20) + "const {routes} = alias0;\nexport const b = batch([routes.users.getById(1)]);",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			assertSite(t, oneSite(t, body), "users/getById", "", "")
		})
	}
}

// Shape 4: `()`, `satisfies` and `!` around an element, the array or the chain root read the same; a lying cast is trusted.
func TestShapes_Wrappers(t *testing.T) {
	cases := map[string]struct{ body, routes string }{
		"parenthesized element": {routesBound + "export const b = batch([(routes.users.getById(1))]);", "users/getById"},
		"satisfies element":     {routesBound + "export const b = batch([routes.users.getById(1) satisfies RouteSubRequest<any>]);", "users/getById"},
		"non-null element":      {routesBound + "export const b = batch([routes.users.getById(1)!]);", "users/getById"},
		"stacked wrappers":      {routesBound + "export const b = batch([((routes.users.getById(1)!)) satisfies RouteSubRequest<any>]);", "users/getById"},
		"wrapped array":         {routesBound + "export const b = batch(([routes.users.getById(1)]));", "users/getById"},
		"non-null chain root":   {routesBound + "export const b = batch([routes!.users.getById(1)]);", "users/getById"},
		"parenthesized chain":   {routesBound + "export const b = batch([(routes.users).getById(1)]);", "users/getById"},
		"wrapped bound element": {routesBound + "const user = (routes.users.getById(1))!;\nexport const b = batch([user!]);", "users/getById"},
		"cast keeping an id":    {routesBound + "export const b = batch([routes.orders.list(1) as unknown as RouteSubRequest<any, 'users/getById'>]);", "users/getById"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			assertSite(t, oneSite(t, testCase.body), testCase.routes, "", "")
		})
	}
}

// Shape 5: only the route identity is static; arguments never matter, and the
// batch call can sit anywhere an expression can.
func TestShapes_DynamicArgumentsAndPositions(t *testing.T) {
	body := routesBound + `
declare const cond: boolean;
export function inFunction(id: number, ...rest: number[]) {
  return batch([routes.users.getById(id), routes.orders.list(...rest)]);
}
export const inArrow = (payload: {id: number}) => batch([routes.users.getById(payload.id), routes.orders.getById({...payload}.id)]);
export class Loader {
  async load(id: Promise<number>) {
    const result = await batch([routes.users.getById(await id), routes.orders.report(cond ? 1 : 2, 'open', 10)]);
    return result;
  }
}
export async function chained() {
  const user = routes.users.getById(1);
  return await (batch([user, routes.orders.list(2)]) as any).call();
}
export const assigned = (() => {
  let plan: unknown;
  plan = batch([routes.orders.getById(1)]);
  return plan;
})();
`
	sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(body)})
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
	}
	want := []string{
		"users/getById,orders/list",
		"users/getById,orders/getById",
		"users/getById,orders/report",
		"users/getById,orders/list",
		"orders/getById",
	}
	if len(sites) != len(want) {
		t.Fatalf("expected %d sites, got %d", len(want), len(sites))
	}
	for i, site := range sites {
		assertSite(t, site, want[i], "", "")
	}
	if sites[0].BatchId != sites[3].BatchId {
		t.Errorf("the function-body and the chained batch name the same routes and must share an id")
	}
}

// mappingFixture batches users/getById then orders/getById, feeding the
// second from the first through the mapper expression `mapper`.
func mappingFixture(prelude, mapper string) string {
	return routesBound + "const user = routes.users.getById(1);\n" + prelude + "\nexport const b = batch([user, routes.orders.getById(" + mapper + ")]);\n"
}

func TestMappings_InlineAsArg_KeyMatchesPureFnLane(t *testing.T) {
	overlay := setupOverlay(t, map[string]string{"a.ts": fixture(mappingFixture("", "inputFrom(user, (u: {id: number}) => u.id).asArg()"))})
	sites, diags := overlay.extract()
	if len(diags) != 0 || len(sites) != 1 {
		t.Fatalf("sites=%+v diags=%s", sites, diagnosticsDebug(diags))
	}
	assertSite(t, sites[0], "users/getById,orders/getById", "users/getById>orders/getById#0@*", "")
	mapping := sites[0].Mappings[0]
	// The pure-fn lane extracts the very same inputFrom call (nested inside the
	// batch) and must intern it under the key the batch report recorded.
	entries, pureDiags := purefunctions.ExtractFromProgramCached(overlay.typeChecker, overlay.markerOpts, overlay.prog, overlay.files, nil)
	if len(pureDiags) != 0 {
		t.Fatalf("pure-fn diagnostics: %s", diagnosticsDebug(pureDiags))
	}
	var keys []string
	for _, entry := range entries {
		keys = append(keys, entry.Key())
	}
	if len(entries) != 1 || entries[0].Key() != mapping.MapperKey {
		t.Errorf("pure-fn lane keys %v, want exactly [%s]", keys, mapping.MapperKey)
	}
	if entries[0].IDInjectText == "" {
		t.Errorf("the nested inputFrom call must still get its own id injected")
	}
}

// Shape 6: every way of writing one mapping.
func TestMappings_ReferenceShapes(t *testing.T) {
	cases := map[string]struct{ prelude, mapper, wantKey string }{
		"bare ref":                   {"", "inputFrom(user, (u: {id: number}) => u.id)", "*"},
		"asArg at the call":          {"", "inputFrom(user, (u: {id: number}) => u.id).asArg()", "*"},
		"const-bound ref":            {"const ref = inputFrom(user, (u: {id: number}) => u.id);", "ref", "*"},
		"const-bound asArg":          {"const ref = inputFrom(user, (u: {id: number}) => u.id).asArg();", "ref", "*"},
		"const-bound then asArg":     {"const ref = inputFrom(user, (u: {id: number}) => u.id);", "ref.asArg()", "*"},
		"let-bound ref":              {"let ref = inputFrom(user, (u: {id: number}) => u.id);", "ref", "*"},
		"block-body arrow":           {"", "inputFrom(user, (u: {id: number}) => { const id = u.id; return id; })", "*"},
		"function expression":        {"", "inputFrom(user, function (u: {id: number}) { return u.id; })", "*"},
		"typed parameter arrow":      {"", "inputFrom(user, (u: {id: number; name: string}): number => u.id)", "*"},
		"untyped parameter arrow":    {"", "inputFrom(user, (u) => u.id)", "*"},
		"wrapper forwarding":         {"function myInputFrom<S extends RouteSubRequest<any>, M>(source: S, mapper: PureFunction<(v: any) => M>, hash?: InjectPureFnId<(v: any) => M>) { return inputFrom(source, mapper as never, hash as never); }", "myInputFrom(user, (u: {id: number}) => u.id)", "*"},
		"wrapped in parens":          {"", "(inputFrom(user, (u: {id: number}) => u.id))", "*"},
		"non-null wrapped":           {"", "inputFrom(user, (u: {id: number}) => u.id)!", "*"},
		"as-cast asArg":              {"", "inputFrom(user, (u: {id: number}) => u.id).asArg() as number", "*"},
		"source wrapped":             {"", "inputFrom(user!, (u: {id: number}) => u.id)", "*"},
		"source inline call":         {"", "inputFrom(routes.users.getById(1), (u: {id: number}) => u.id)", "*"},
		"source bound through alias": {"const alias = user;", "inputFrom(alias, (u: {id: number}) => u.id)", "*"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			site := oneSite(t, markerImport+mappingFixture(testCase.prelude, testCase.mapper))
			assertSite(t, site, "users/getById,orders/getById", "users/getById>orders/getById#0@"+testCase.wantKey, "")
		})
	}
}

// Shape 6 (continued): positions, fan-in, chains and fan-out.
func TestMappings_Topologies(t *testing.T) {
	cases := map[string]struct{ body, routes, mappings string }{
		"param index 1": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.report(7, inputFrom(user, (u: {id: number}) => String(u.id)), 10)]);",
			"users/getById,orders/report", "users/getById>orders/report#1@*",
		},
		"param index 2": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.report(7, 'open', inputFrom(user, (u: {id: number}) => u.id + 1))]);",
			"users/getById,orders/report", "users/getById>orders/report#2@*",
		},
		"two mappings into one route": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.report(inputFrom(user, (u: {id: number}) => u.id), 'open', inputFrom(user, (u: {id: number}) => u.id + 1))]);",
			"users/getById,orders/report", "users/getById>orders/report#0@*" + " users/getById>orders/report#2@*",
		},
		"two sources into one route": {
			routesBound + "const user = routes.users.getById(1);\nconst orders = routes.orders.list(1);\nexport const b = batch([user, orders, routes.orders.report(inputFrom(user, (u: {id: number}) => u.id), inputFrom(orders, (u: {id: number}) => String(u.id)), 10)]);",
			"users/getById,orders/list,orders/report", "users/getById>orders/report#0@*" + " orders/list>orders/report#1@*",
		},
		"chain A to B to C": {
			routesBound + "const user = routes.users.getById(1);\nconst orders = routes.orders.list(inputFrom(user, (u: {id: number}) => u.id));\nexport const b = batch([user, orders, routes.orders.getById(inputFrom(orders, (o: {id: number}) => o.id + 2))]);",
			"users/getById,orders/list,orders/getById", "orders/list>orders/getById#0@*" + " users/getById>orders/list#0@*",
		},
		"one source two targets": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.list(inputFrom(user, (u: {id: number}) => u.id)), routes.orders.getById(inputFrom(user, (o: {id: number}) => o.id + 2))]);",
			"users/getById,orders/list,orders/getById", "users/getById>orders/getById#0@*" + " users/getById>orders/list#0@*",
		},
		"mapping into an optional parameter": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.users.search('ann', inputFrom(user, (u: {id: number}) => u.id + 1))]);",
			"users/getById,users/search", "users/getById>users/search#1@*",
		},
		"mapping into a rest parameter": {
			routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.tail(1, 2, 3, inputFrom(user, (u: {id: number}) => u.id + 3))]);",
			"users/getById,orders/tail", "users/getById>orders/tail#3@*",
		},
		"spread after the mapping": {
			routesBound + "const user = routes.users.getById(1);\nconst ids = [2, 3];\nexport const b = batch([user, routes.orders.tail(inputFrom(user, (u: {id: number}) => u.id), ...ids)]);",
			"users/getById,orders/tail", "users/getById>orders/tail#0@*",
		},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			assertSite(t, oneSite(t, testCase.body), testCase.routes, testCase.mappings, "")
		})
	}
}

func TestMappings_PlainArgumentsAreNotMappings(t *testing.T) {
	site := oneSite(t, routesBound+"const id = 7;\nlet later = 8;\nlater = 9;\nexport const b = batch([routes.users.getById(id), routes.orders.getById(later)]);")
	assertSite(t, site, "users/getById,orders/getById", "", "")
}

// Shape 7: syntax around the call, and the calls that yield no site at all.
func TestShapes_CallSyntax(t *testing.T) {
	t.Run("trailing comma in the array", func(t *testing.T) {
		assertSite(t, oneSite(t, routesBound+"export const b = batch([routes.users.getById(1), routes.orders.list(2),]);"), "users/getById,orders/list", "", "")
	})
	t.Run("trailing comma in the call", func(t *testing.T) {
		site := oneSite(t, routesBound+"export const b = batch([routes.users.getById(1)],);")
		assertSite(t, site, "users/getById", "", "{'users/getById': '"+site.BatchId+"'}")
	})
	t.Run("multiline with comments", func(t *testing.T) {
		site := oneSite(t, routesBound+`export const b = batch([
  // the user first
  routes.users.getById(1), // trailing note
  /* then the orders */ routes.orders.list(2),
]);`)
		assertSite(t, site, "users/getById,orders/list", "", "")
	})
	t.Run("wrapper forwarding the brand", func(t *testing.T) {
		body := markerImport + routesBound + `
export function myBatch<R extends RouteSubRequest<any>[]>(routes: [...R], id?: InjectBatchId<R>) {
  return batch(routes, id as never);
}
export const b = myBatch([routes.users.getById(1)]);`
		site := oneSite(t, body)
		assertSite(t, site, "users/getById", "", "")
		if site.CalleeName != "myBatch" {
			t.Errorf("CalleeName = %q, want the wrapper", site.CalleeName)
		}
	})
}

func TestShapes_Silent(t *testing.T) {
	cases := map[string]string{
		// A user's own `batch` with no InjectBatchId brand: the name filter lets
		// it through, the brand check rejects it.
		"same-named batch without the brand": "import {initClient} from '@mionjs/client';\n" + routesType + "function batch(routes: unknown[], id?: string) { return routes; }\nconst {routes} = initClient<Routes>();\nexport const b = batch([routes.users.getById(1)]);",
		"empty route list":                   fixture("export const b = batch([]);"),
		"brand lost through a cast":          fixture(routesBound + "const untransformed = batch as unknown as (routes: any[]) => unknown;\nexport const b = untransformed([routes.users.getById(1)]);"),
		"id slot already written":            fixture(routesBound + "export const b = batch([routes.users.getById(1)], 'b_manual');"),
		"routes proxy used outside a batch":  fixture(routesBound + "export const one = routes.users.getById(1);"),
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			sites, diags := extractFromOverlay(t, map[string]string{"a.ts": source})
			if len(sites) != 0 || len(diags) != 0 {
				t.Fatalf("expected no site and no diagnostic, got sites=%+v diags=%s", sites, diagnosticsDebug(diags))
			}
		})
	}
}

// depthChain binds the client through `n` aliases, alias0 the farthest from initClient().
func depthChain(n int) string {
	chain := "const alias" + strconv.Itoa(n) + " = initClient<Routes>();\n"
	for i := n - 1; i >= 0; i-- {
		chain += "const alias" + strconv.Itoa(i) + " = alias" + strconv.Itoa(i+1) + ";\n"
	}
	return chain
}

// Shape 9: rpc-batch-element-unreadable, every route list the build cannot determine.
func TestShapes_Rejections_RpcBatchElementUnreadable(t *testing.T) {
	cases := map[string]struct{ body, at, reason string }{
		"spread":                       {routesBound + "const prepared = [routes.users.getById(1)];\nexport const b = batch([...prepared, routes.orders.list(1)]);", "...prepared", reasonSpread},
		"routes argument identifier":   {routesBound + "const list = [routes.users.getById(1)];\nexport const b = batch(list);", "batch(list", reasonRuntimeList},
		"routes argument concat":       {routesBound + "export const b = batch([].concat(routes.users.getById(1) as never));", "as never)", reasonRuntimeList},
		"annotation widens the id":     {routesBound + "const r: RouteSubRequest<any> = routes.users.getById(1);\nexport const b = batch([r]);", "batch([r", reasonIdNotLiteral},
		"cast widens the id":           {routesBound + "export const b = batch([routes.users.getById(1) as RouteSubRequest<any>]);", "RouteSubRequest<any>]", reasonIdNotLiteral},
		"widened parameter":            {routesBound + "export function f(u: RouteSubRequest<any>) { return batch([u, routes.users.getById(1)]); }", "batch([u", reasonIdNotLiteral},
		"widened helper":               {routesBound + "function makeReq(): RouteSubRequest<any> { return routes.users.getById(1); }\nexport const b = batch([makeReq()]);", "makeReq()]", reasonIdNotLiteral},
		"arbitrary expression":         {routesBound + "export const b = batch([routes.users.getById(1), Promise.resolve(1) as unknown as RouteSubRequest<any>]);", "RouteSubRequest<any>]", reasonIdNotLiteral},
		"any value":                    {routesBound + "declare const anything: any;\nexport const b = batch([anything]);", "batch([anything", reasonAnyType},
		"lookalike outside the client": {"interface RouteSubRequest<P, Id extends string = string> { id: Id }\ndeclare const fake: RouteSubRequest<unknown, 'users/getById'>;\nexport const b = batch([fake]);", "batch([fake", reasonNotRoute},
		"one union member widened":     {routesBound + "declare const cond: boolean;\ndeclare const other: RouteSubRequest<any>;\nexport const b = batch([cond ? routes.users.getById(1) : other]);", "other]", reasonIdNotLiteral},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			source := fixture(testCase.body)
			if strings.HasPrefix(testCase.body, "interface ") {
				source = "import {batch} from '@mionjs/client';\n" + testCase.body
			}
			sites, diags := extractFromOverlay(t, map[string]string{"a.ts": source})
			if len(sites) != 0 || len(diags) != 1 || diags[0].Code != diagnostics.CodeBatchElementNotReadable {
				t.Fatalf("expected exactly one %s, got sites=%+v diags=%s", diagnostics.CodeBatchElementNotReadable, sites, diagnosticsDebug(diags))
			}
			assertDiagAt(t, diags[0], source, testCase.at, testCase.reason)
		})
	}
}

// Shape 9b: a union-of-routes item, whatever wrote it, compiles one batch per combination behind a lookup object.
func TestUnions_OneBatchPerCombination(t *testing.T) {
	const flag = "declare const flag: boolean;\ndeclare const n: number;\n"
	cases := map[string]struct {
		body   string
		routes []string
	}{
		"ternary":                 {routesBound + flag + "export const b = batch([flag ? routes.users.getById(1) : routes.users.search('a'), routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"if else into a let":      {routesBound + flag + "let user;\nif (flag) { user = routes.users.getById(1); } else { user = routes.users.search('a'); }\nexport const b = batch([user, routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"switch":                  {routesBound + flag + "let user: ReturnType<typeof routes.users.getById> | ReturnType<typeof routes.users.search>;\nswitch (n) { case 1: user = routes.users.getById(1); break; default: user = routes.users.search('a'); }\nexport const b = batch([user, routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"helper with two returns": {routesBound + flag + "function pick() { if (flag) return routes.users.getById(1); return routes.users.search('a'); }\nexport const b = batch([pick(), routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"array index":             {routesBound + flag + "export const b = batch([[routes.users.getById(1), routes.users.search('a')][n], routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"union id argument":       {routesBound + "declare const user: RouteSubRequest<any, 'users/getById' | 'users/search'>;\nexport const b = batch([user, routes.orders.list(1)]);", []string{"users/getById,orders/list", "users/search,orders/list"}},
		"two union items": {routesBound + flag + "export const b = batch([flag ? routes.users.getById(1) : routes.users.search('a'), flag ? routes.orders.list(1) : routes.orders.getById(2)]);", []string{
			"users/getById,orders/getById", "users/getById,orders/list", "users/search,orders/getById", "users/search,orders/list",
		}},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(testCase.body)})
			if len(diags) != 0 {
				t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
			}
			if len(sites) != len(testCase.routes) {
				t.Fatalf("expected %d sites, got %d: %+v", len(testCase.routes), len(sites), sites)
			}
			var entries []string
			for i, site := range sites {
				routes := strings.Join(site.RouteIds, ",")
				if routes != testCase.routes[i] {
					t.Errorf("site %d RouteIds = %q, want %q", i, routes, testCase.routes[i])
				}
				if site.BatchId != BatchId(site.RouteIds, site.Mappings) || site.Start != sites[0].Start || (i > 0 && site.InjectText != "") {
					t.Errorf("site %d must share the call span, with its own id and only the first splicing: %+v", i, site)
				}
				entries = append(entries, "'"+routes+"': '"+site.BatchId+"'")
			}
			if want := ", {" + strings.Join(entries, ", ") + "}"; sites[0].InjectText != want {
				t.Errorf("InjectText = %q, want %q", sites[0].InjectText, want)
			}
			if replacements := Replacements(sites); len(replacements) != 1 {
				t.Errorf("one call, one splice: got %d replacements", len(replacements))
			}
		})
	}
}

// unionItems writes `count` items that may each be one of two routes.
func unionItems(count int) string {
	var items []string
	for i := 0; i < count; i++ {
		items = append(items, "(flag ? routes.users.getById(1) : routes.users.search('a')) as unknown as RouteSubRequest<any, 'r"+strconv.Itoa(i)+"a' | 'r"+strconv.Itoa(i)+"b'>")
	}
	return routesBound + "declare const flag: boolean;\nexport const b = batch([" + strings.Join(items, ", ") + "]);"
}

func TestUnions_CombinationCap_RpcBatchTooManyCombinations(t *testing.T) {
	sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(unionItems(6))})
	if len(diags) != 0 || len(sites) != maxCombinations {
		t.Fatalf("six two-way items are %d batches: sites=%d diags=%s", maxCombinations, len(sites), diagnosticsDebug(diags))
	}
	body := unionItems(7)
	diag := singleDiag(t, body, diagnostics.CodeBatchTooManyCombinations)
	assertDiagAt(t, diag, fixture(body), "'r6a' | 'r6b'>]", strconv.Itoa(maxCombinations))
}

func TestUnions_EveryCombinationMustHold(t *testing.T) {
	t.Run("a combination lists a route twice", func(t *testing.T) {
		body := routesBound + "declare const flag: boolean;\nconst user = routes.users.getById(1);\nexport const b = batch([flag ? user : routes.users.search('a'), routes.users.getById(2)]);"
		diag := singleDiag(t, body, diagnostics.CodeBatchDuplicateRoute)
		assertDiagAt(t, diag, fixture(body), "getById(2)", "users/getById")
	})
	t.Run("a combination leaves the source out", func(t *testing.T) {
		body := routesBound + "declare const flag: boolean;\nconst user = routes.users.getById(1);\nexport const b = batch([flag ? user : routes.users.search('a'), routes.orders.getById(inputFrom(user, (u: {id: number}) => u.id))]);"
		diag := singleDiag(t, body, diagnostics.CodeBatchSourceNotInBatch)
		assertDiagAt(t, diag, fixture(body), "inputFrom(user, (u: {id: number}) => u.id)", "users/getById|orders/getById")
	})
}

// Shape 10: rpc-batch-source-not-before, the source must be an earlier element of the same batch.
func TestMappings_SourceOrder_RpcBatchSourceNotBefore(t *testing.T) {
	cases := map[string]struct{ body, at, args string }{
		"source outside the batch": {routesBound + "const user = routes.users.getById(1);\nexport const b = batch([routes.orders.list(1), routes.orders.getById(inputFrom(user, (u: {id: number}) => u.id))]);", "inputFrom(user, (u: {id: number}) => u.id)", "users/getById|orders/getById"},
		"source after the target":  {routesBound + "const user = routes.users.getById(1);\nexport const b = batch([routes.orders.getById(inputFrom(user, (u: {id: number}) => u.id)), user]);", "inputFrom(user, (u: {id: number}) => u.id)", "users/getById|orders/getById"},
		"source is the target":     {routesBound + "const self: RouteSubRequest<any, 'orders/getById'> = routes.orders.getById(inputFrom(self, (u: {id: number}) => u.id));\nexport const b = batch([routes.users.getById(1), self]);", "inputFrom(self, (u: {id: number}) => u.id)", "orders/getById|orders/getById"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			diag := singleDiag(t, testCase.body, diagnostics.CodeBatchSourceNotInBatch)
			assertDiagAt(t, diag, fixture(testCase.body), testCase.at, testCase.args)
		})
	}
}

// Shape 11: rpc-batch-mapper-unreadable, every mapper the build cannot read.
func TestMappings_MapperNotReadable_RpcBatchMapperUnreadable(t *testing.T) {
	const user = routesBound + "const user = routes.users.getById(1);\n"
	cases := map[string]struct{ body, at, reason string }{
		"mapper identifier":       {user + "const pickId = (u: {id: number}) => u.id;\nexport const b = batch([user, routes.orders.getById(inputFrom(user, pickId))]);", "pickId)", "mapper is not an inline arrow or function expression"},
		"mapper via bind":         {user + "const pickId = (u: {id: number}) => u.id;\nexport const b = batch([user, routes.orders.getById(inputFrom(user, pickId.bind(null)))]);", "bind(null)", "mapper is not an inline arrow or function expression"},
		"mapper method reference": {user + "const picker = {id(u: {id: number}) { return u.id; }};\nexport const b = batch([user, routes.orders.getById(inputFrom(user, picker.id))]);", "picker.id)", "mapper is not an inline arrow or function expression"},
		"mapper from a parameter": {user + "export function f(pick: (u: {id: number}) => number) { return batch([user, routes.orders.getById(inputFrom(user, pick))]); }", "pick)", "mapper is not an inline arrow or function expression"},
		"mapper let reassigned":   {user + "let pick = (u: {id: number}) => u.id;\npick = (u: {id: number}) => u.id + 1;\nexport const b = batch([user, routes.orders.getById(inputFrom(user, pick))]);", "pick)", "mapper is not an inline arrow or function expression"},
		"unreadable source":       {routesBound + "export function f(u: RouteSubRequest<any>) { return batch([routes.users.getById(1), routes.orders.getById(inputFrom(u, (u: {id: number}) => u.id))]); }", "inputFrom(u", "source is not a route call the build can read: " + reasonIdNotLiteral},
		"mapping after a spread":  {user + "const ids = [2, 3];\nexport const b = batch([user, routes.orders.tail(...ids, inputFrom(user, (u: {id: number}) => u.id + 3))]);", "inputFrom(user, (u: {id: number}) => u.id + 3)", reasonMapperAfterSpread},
		"mapping let reassigned":  {user + "let ref = inputFrom(user, (u: {id: number}) => u.id);\nref = inputFrom(user, (o: {id: number}) => o.id + 2);\nexport const b = batch([user, routes.orders.getById(ref)]);", "getById(ref", reasonMapperReassigned},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			diag := singleDiag(t, testCase.body, diagnostics.CodeBatchMapperNotReadable)
			assertDiagAt(t, diag, fixture(testCase.body), testCase.at, testCase.reason)
		})
	}
}

// Shape 11b: a mapping is read only off a route call the build sees; anywhere else it is reported, never dropped.
func TestMappings_OnlyOffARouteCall_RpcBatchMapperUnreadable(t *testing.T) {
	const user = routesBound + "declare const flag: boolean;\nconst user = routes.users.getById(1);\n"
	const mapper = "inputFrom(user, (u: {id: number}) => u.id)"
	cases := map[string]struct{ body, at, reason string }{
		"helper argument":                     {user + "function getOrder(id: number) { return routes.orders.getById(id); }\nexport const b = batch([user, getOrder(" + mapper + ".asArg())]);", "asArg())]", reasonMapperOutsideRouteCall},
		"ternary arm":                         {user + "export const b = batch([user, flag ? routes.orders.getById(" + mapper + ") : routes.orders.getById(2)]);", "getById(2)]", reasonMapperOutsideRouteCall},
		"const bound to a ternary":            {user + "const order = flag ? routes.orders.getById(" + mapper + ") : routes.orders.getById(2);\nexport const b = batch([user, order]);", "batch([user, order", reasonMapperOutsideRouteCall},
		"let reassigned, initializer":         {user + "let order = routes.orders.getById(" + mapper + ");\norder = routes.orders.getById(2);\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"let reassigned, later write":         {user + "let order = routes.orders.getById(2);\nif (flag) order = routes.orders.getById(" + mapper + ");\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"let assigned in branches":            {user + "let order;\nif (flag) { order = routes.orders.getById(" + mapper + "); } else { order = routes.orders.getById(2); }\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"target may be two routes":            {user + "export const b = batch([user, routes.orders.getById(" + mapper + ") as unknown as RouteSubRequest<any, 'orders/getById' | 'orders/list'>]);", "u.id)", reasonMapperTargetUnion},
		"let reassigned, destructuring write": {user + "let order = routes.orders.getById(2);\n[order] = [routes.orders.getById(" + mapper + ")];\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"let reassigned, ??=":                 {user + "let order = routes.orders.getById(2);\norder ??= routes.orders.getById(" + mapper + ");\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"let reassigned, shorthand":           {user + "let order = routes.orders.getById(2);\n({order} = {order: routes.orders.getById(" + mapper + ")});\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"let reassigned, for-of head":         {user + "let order = routes.orders.getById(2);\nfor (order of [routes.orders.getById(" + mapper + ")]) {}\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"var reassigned":                      {user + "var order = routes.orders.getById(" + mapper + ");\norder = routes.orders.getById(2);\nexport const b = batch([user, order]);", "batch([user, order", reasonMappedRouteReassigned},
		"destructured array binding":          {user + "const [order] = [routes.orders.getById(" + mapper + ")];\nexport const b = batch([user, order]);", "batch([user, order", reasonMapperOutsideRouteCall},
		"destructured object binding":         {user + "const {order} = {order: routes.orders.getById(" + mapper + ")};\nexport const b = batch([user, order]);", "batch([user, order", reasonMapperOutsideRouteCall},
		"helper body":                         {user + "function makeOrder() { return routes.orders.getById(" + mapper + "); }\nexport const b = batch([user, makeOrder()]);", "makeOrder()]", reasonMapperOutsideRouteCall},
		"helper via const":                    {user + "function makeOrder() { return routes.orders.getById(" + mapper + "); }\nconst order = makeOrder();\nexport const b = batch([user, order]);", "batch([user, order", reasonMapperOutsideRouteCall},
		"ternary argument":                    {user + "export const b = batch([user, routes.orders.getById(flag ? " + mapper + ".asArg() : 2)]);", "asArg() : 2", reasonMapperOutsideRouteCall},
		"helper returning a mapping":          {user + "function idOf() { return " + mapper + ".asArg(); }\nexport const b = batch([user, routes.orders.getById(idOf())]);", "getById(idOf()", reasonMapperOutsideRouteCall},
		"mapping inside a spread":             {user + "export const b = batch([user, routes.orders.tail(1, ...[" + mapper + ".asArg()])]);", "asArg()]", reasonMapperInSpread},
		"reassigned argument":                 {user + "let id = 0;\nif (flag) id = " + mapper + ".asArg();\nexport const b = batch([user, routes.orders.getById(id)]);", "getById(id", reasonMapperReassigned},
		"source may be two routes":            {user + "const other = routes.users.search('a');\nexport const b = batch([user, other, routes.orders.getById(inputFrom(flag ? user : other, (u: {id: number}) => u.id))]);", "flag ? user : other", reasonMapperSourceUnion},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			diag := singleDiag(t, testCase.body, diagnostics.CodeBatchMapperNotReadable)
			assertDiagAt(t, diag, fixture(testCase.body), testCase.at, testCase.reason)
		})
	}
	// A var bound to a mapped route call reads like a const.
	assertSite(t, oneSite(t, user+"var order = routes.orders.getById("+mapper+");\nexport const b = batch([user, order]);"), "users/getById,orders/getById", "users/getById>orders/getById#0@*", "")
	// A var-bound mapping reads like a const-bound one.
	assertSite(t, oneSite(t, user+"var ref = "+mapper+";\nexport const b = batch([user, routes.orders.getById(ref)]);"), "users/getById,orders/getById", "users/getById>orders/getById#0@*", "")
	// A reassigned let with no mapping anywhere is read by its type.
	assertSite(t, oneSite(t, user+"let order = routes.orders.getById(2);\norder = routes.orders.getById(3);\nexport const b = batch([user, order]);"), "users/getById,orders/getById", "", "")
	// A redeclared var may run either initializer: no mapping is read, the runtime key checks what ran.
	assertSite(t, oneSite(t, user+"var order = routes.orders.getById("+mapper+");\nvar order = routes.orders.getById(2);\nexport const b = batch([user, order]);"), "users/getById,orders/getById", "", "")
}

// Shape 11c: the lookup key names each route's mapped arguments, so a mapping the build cannot see throws at runtime.
func TestMappings_LookupKeyNamesMappedArguments(t *testing.T) {
	const user = routesBound + "const user = routes.users.getById(1);\n"
	const mapper = "inputFrom(user, (u: {id: number}) => u.id)"
	cases := map[string]string{
		"object property": user + "const holder = {order: routes.orders.getById(" + mapper + ")};\nexport const b = batch([user, holder.order]);",
		"array element":   user + "const list = [routes.orders.getById(" + mapper + ")];\nexport const b = batch([user, list[0]]);",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			site := oneSite(t, body)
			assertSite(t, site, "users/getById,orders/getById", "", ", {'users/getById,orders/getById': '"+site.BatchId+"'}")
		})
	}
	t.Run("a mapping the build read is in the key", func(t *testing.T) {
		site := oneSite(t, user+"const order = routes.orders.report(1, "+mapper+", 3);\nexport const b = batch([user, order]);")
		assertSite(t, site, "users/getById,orders/report", "users/getById>orders/report#1@*", ", {'users/getById,orders/report#1': '"+site.BatchId+"'}")
	})
	t.Run("two mappings into one route, in argument order", func(t *testing.T) {
		site := oneSite(t, user+"export const b = batch([user, routes.orders.report("+mapper+", 'open', "+mapper+")]);")
		assertSite(t, site, "users/getById,orders/report", "users/getById>orders/report#0@* users/getById>orders/report#2@*", ", {'users/getById,orders/report#0#2': '"+site.BatchId+"'}")
	})
}

// Shape 12: rpc-batch-duplicate-route, one route listed twice; reported at the second element.
func TestShapes_DuplicateRoute_RpcBatchDuplicateRoute(t *testing.T) {
	cases := map[string]struct{ body, at string }{
		"inline twice":         {routesBound + "export const b = batch([routes.users.getById(1), routes.users.getById(2)]);", "getById(2)"},
		"same binding twice":   {routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, user]);", "[user, user"},
		"binding then inline":  {routesBound + "const user = routes.users.getById(1);\nexport const b = batch([user, routes.orders.list(1), routes.users.getById(2)]);", "getById(2)"},
		"through a sub-proxy":  {routesBound + "const users = routes.users;\nexport const b = batch([routes.users.getById(1), users.getById(2)]);", "users.getById(2)"},
		"different arguments":  {routesBound + "export const b = batch([routes.orders.list(1), routes.orders.list(inputFrom(routes.users.getById(1), (u: {id: number}) => u.id))]);", "(u: {id: number}) => u.id))"},
		"third element repeat": {routesBound + "export const b = batch([routes.users.getById(1), routes.orders.list(1), routes.orders.list(2)]);", "list(2)"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			diag := singleDiag(t, testCase.body, diagnostics.CodeBatchDuplicateRoute)
			wantId := "users/getById"
			if strings.Contains(testCase.at, "list") || strings.Contains(testCase.at, "=> u.id") {
				wantId = "orders/list"
			}
			assertDiagAt(t, diag, fixture(testCase.body), testCase.at, wantId)
		})
	}
	// Three copies: one diagnostic per duplicate element, no site.
	sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + "export const b = batch([routes.users.getById(1), routes.users.getById(2), routes.users.getById(3)]);")})
	if len(sites) != 0 || len(diags) != 2 || diags[0].Code != diagnostics.CodeBatchDuplicateRoute || diags[1].Code != diagnostics.CodeBatchDuplicateRoute {
		t.Errorf("three copies must yield two rpc-batch-duplicate-route and no site, got sites=%+v diags=%s", sites, diagnosticsDebug(diags))
	}
}

// Shape 12: rpc-batch-argument-out-of-range, a mapping at an argument position the route does not
// declare; the count is the handler's own parameter list.
func TestMappings_ParamOutOfRange_RpcBatchArgumentOutOfRange(t *testing.T) {
	const user = routesBound + "const user = routes.users.getById(1);\n"
	cases := map[string]struct{ body, at, args string }{
		"one past a single param":  {user + "export const b = batch([user, routes.orders.getById(1, inputFrom(user, (u: {id: number}) => u.id))]);", "inputFrom(user, (u: {id: number}) => u.id)", "1|orders/getById|1"},
		"far past":                 {user + "export const b = batch([user, routes.orders.getById(1, 2, 3, inputFrom(user, (u: {id: number}) => u.id))]);", "inputFrom(user, (u: {id: number}) => u.id)", "3|orders/getById|1"},
		"past an optional param":   {user + "export const b = batch([user, routes.users.search('ann', 5, inputFrom(user, (u: {id: number}) => u.id + 1))]);", "inputFrom(user, (u: {id: number}) => u.id + 1)", "2|users/search|2"},
		"past three params":        {user + "export const b = batch([user, routes.orders.report(1, 'open', 10, inputFrom(user, (u: {id: number}) => u.id + 5))]);", "inputFrom(user, (u: {id: number}) => u.id + 5)", "3|orders/report|3"},
		"bound ref out of range":   {user + "const ref = inputFrom(user, (u: {id: number}) => u.id);\nexport const b = batch([user, routes.orders.getById(1, ref.asArg())]);", "ref.asArg()", "1|orders/getById|1"},
		"inline mapper past param": {user + "export const b = batch([user, routes.orders.getById(1, inputFrom(user, (u: {id: number}) => u.id))]);", "u.id)", "1|orders/getById|1"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			diag := singleDiag(t, testCase.body, diagnostics.CodeBatchMappingParamOutOfRange)
			assertDiagAt(t, diag, fixture(testCase.body), testCase.at, testCase.args)
		})
	}
	// Two mappings on one call, one in range and one out: only the second reports.
	diag := singleDiag(t, user+"export const b = batch([user, routes.orders.getById(inputFrom(user, (u: {id: number}) => u.id), inputFrom(user, (u: {id: number}) => u.id + 6))]);", diagnostics.CodeBatchMappingParamOutOfRange)
	if got := strings.Join(diag.Args, "|"); got != "1|orders/getById|1" {
		t.Errorf("rpc-batch-argument-out-of-range args = %q", got)
	}
}

func TestCheckConflicts(t *testing.T) {
	same := []string{"users/getById", "orders/list"}
	mappingA := Mapping{FromId: "users/getById", ToId: "orders/list", ParamIndex: 0, MapperKey: "@acme/app/src/a:aaa"}
	mappingB := Mapping{FromId: "users/getById", ToId: "orders/list", ParamIndex: 0, MapperKey: "mionjs::toUserId"}
	// Same routes, different mappings: two batches with two ids, never a conflict.
	if BatchId(same, []Mapping{mappingA}) == BatchId(same, []Mapping{mappingB}) {
		t.Fatalf("different mappings must give different ids")
	}
	if extra := CheckConflicts([]Site{
		{FilePath: "/a.ts", Start: 0, BatchId: BatchId(same, []Mapping{mappingA}), RouteIds: same, Mappings: []Mapping{mappingA}},
		{FilePath: "/b.ts", Start: 10, BatchId: BatchId(same, []Mapping{mappingB}), RouteIds: same, Mappings: []Mapping{mappingB}},
		{FilePath: "/c.ts", Start: 0, BatchId: BatchId(same, []Mapping{mappingA}), RouteIds: same, Mappings: []Mapping{mappingA}},
	}); len(extra) != 0 {
		t.Errorf("same routes with different mappings are two batches, not a conflict: %s", diagnosticsDebug(extra))
	}
	// A hash collision (synthetic: two definitions forced under one id) is rpc-batch-id-collision, pointing at the first site.
	collided := BatchId(same, nil)
	diags := CheckConflicts([]Site{
		{FilePath: "/b.ts", Start: 10, BatchId: collided, RouteIds: same, Mappings: []Mapping{mappingB}},
		{FilePath: "/a.ts", Start: 0, BatchId: collided, RouteIds: same},
		{FilePath: "/a.ts", Start: 50, BatchId: collided, RouteIds: []string{"orders/list"}},
	})
	if len(diags) != 2 {
		t.Fatalf("expected two rpc-batch-id-collision, got: %s", diagnosticsDebug(diags))
	}
	for _, diag := range diags {
		if diag.Code != diagnostics.CodeBatchIdCollision || diag.Args[0] != collided || len(diag.Related) != 1 || diag.Related[0].FilePath != "/a.ts" {
			t.Errorf("rpc-batch-id-collision = %+v", diag)
		}
	}
	// Same routes, same mappings in a different order: one batch, no conflict.
	if extra := CheckConflicts([]Site{
		{FilePath: "/a.ts", BatchId: "b_x", RouteIds: same, Mappings: []Mapping{mappingA, {FromId: "users/getById", ToId: "orders/list", ParamIndex: 1, MapperKey: "@acme/app/src/a:bbb"}}},
		{FilePath: "/b.ts", BatchId: "b_x", RouteIds: same, Mappings: []Mapping{{FromId: "users/getById", ToId: "orders/list", ParamIndex: 1, MapperKey: "@acme/app/src/a:bbb"}, mappingA}},
	}); len(extra) != 0 {
		t.Errorf("mapping order must not count as a conflict: %s", diagnosticsDebug(extra))
	}
}

func TestBatchId_DeterministicAndVersionIndependent(t *testing.T) {
	routes := []string{"users/getById", "orders/list"}
	first := BatchId(routes, nil)
	if first != BatchId([]string{"users/getById", "orders/list"}, nil) {
		t.Errorf("BatchId is not deterministic")
	}
	if !strings.HasPrefix(first, BatchIdPrefix) {
		t.Errorf("BatchId %q lacks the %q prefix", first, BatchIdPrefix)
	}
	if first == BatchId([]string{"orders/list", "users/getById"}, nil) {
		t.Errorf("order must change the id")
	}
	mapping := Mapping{FromId: "users/getById", ToId: "orders/list", ParamIndex: 0, MapperKey: "@acme/app/src/a:aaa"}
	if first == BatchId(routes, []Mapping{mapping}) {
		t.Errorf("a mapping must change the id")
	}
	if BatchId(routes, []Mapping{mapping}) == BatchId(routes, []Mapping{{FromId: "users/getById", ToId: "orders/list", ParamIndex: 0, MapperKey: "@acme/app/src/a:bbb"}}) {
		t.Errorf("the mapper key must change the id")
	}
	originalVersion := constants.Version
	t.Cleanup(func() { constants.Version = originalVersion })
	constants.Version = "v-batch-A"
	idA := BatchId(routes, nil)
	constants.Version = "v-batch-B"
	idB := BatchId(routes, nil)
	if idA != idB || idA != first {
		t.Errorf("the batch id is a wire contract and must not move with the binary version: %q / %q / %q", first, idA, idB)
	}
}

func TestReportAndFiles(t *testing.T) {
	sites := []Site{
		{FilePath: "/b.ts", Start: 5, End: 9, BatchId: "b_2", RouteIds: []string{"x/y"}, CalleeName: "batch", CalleeModule: ClientModule},
		{FilePath: "/a.ts", Start: 30, End: 40, BatchId: "b_1", RouteIds: []string{"a/b", "c/d"}, Mappings: []Mapping{{FromId: "a/b", ToId: "c/d", ParamIndex: 1, MapperKey: "@acme/app/src/a:k"}}},
		{FilePath: "/a.ts", Start: 1, End: 4, BatchId: "b_0", RouteIds: []string{"a/b"}},
	}
	report := Report(sites)
	if len(report) != 3 || report[0].BatchId != "b_0" || report[1].BatchId != "b_1" || report[2].BatchId != "b_2" {
		t.Fatalf("Report order = %+v", report)
	}
	if len(report[1].Mappings) != 1 || report[1].Mappings[0].MapperKey != "@acme/app/src/a:k" || report[1].Mappings[0].ParamIndex != 1 {
		t.Errorf("Report mappings = %+v", report[1].Mappings)
	}
	if report[2].CalleeName != "batch" || report[2].CalleeModule != ClientModule {
		t.Errorf("Report callee = %+v", report[2])
	}
	if files := Files(sites); strings.Join(files, ",") != "/a.ts,/b.ts" {
		t.Errorf("Files = %v", files)
	}
}

func TestExtract_FixedTupleVariables(t *testing.T) {
	t.Run("as const tuple", func(t *testing.T) {
		site := oneSite(t, routesBound+`
const list = [routes.users.getById(1), routes.orders.list(2)] as const;
export const b = batch(list);
`)
		if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
			t.Errorf("RouteIds = %q", got)
		}
		if want := ", {'users/getById,orders/list': '" + site.BatchId + "'}"; site.InjectText != want {
			t.Errorf("InjectText = %q, want %q", site.InjectText, want)
		}
	})

	t.Run("explicit tuple annotation", func(t *testing.T) {
		site := oneSite(t, routesBound+`
const a = routes.users.getById(1);
const bRoute = routes.orders.list(2);
const list: [typeof a, typeof bRoute] = [a, bRoute];
export const b = batch(list);
`)
		if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
			t.Errorf("RouteIds = %q", got)
		}
	})

	t.Run("tuple with union element", func(t *testing.T) {
		sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + `
declare const flag: boolean;
const second = flag ? routes.orders.list(1) : routes.orders.getById(1);
const list = [routes.users.getById(1), second] as const;
export const b = batch(list);
`)})
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %s", diagnosticsDebug(diags))
		}
		if len(sites) != 2 {
			t.Fatalf("expected 2 combination sites, got %d", len(sites))
		}
		if got := strings.Join(sites[0].RouteIds, ",") + "|" + strings.Join(sites[1].RouteIds, ","); got != "users/getById,orders/getById|users/getById,orders/list" {
			t.Errorf("combinations = %q", got)
		}
	})

	t.Run("opaque fixed tuple expression", func(t *testing.T) {
		site := oneSite(t, routesBound+`
const sampleA = routes.users.getById(1);
const sampleB = routes.orders.list(2);
declare function getList(): readonly [typeof sampleA, typeof sampleB];
export const b = batch(getList());
`)
		if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
			t.Errorf("RouteIds = %q", got)
		}
	})

	t.Run("empty fixed tuple", func(t *testing.T) {
		sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + `
const empty = [] as const;
export const b = batch(empty);
`)})
		if len(diags) != 0 || len(sites) != 0 {
			t.Fatalf("expected 0 sites and 0 diags, got %d sites, %s", len(sites), diagnosticsDebug(diags))
		}
	})

	t.Run("as const tuple with inputFrom mapping", func(t *testing.T) {
		site := oneSite(t, routesBound+`
const user = routes.users.getById(1);
const list = [user, routes.orders.list(inputFrom(user, (u) => u.id).asArg())] as const;
export const b = batch(list);
`)
		if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
			t.Errorf("RouteIds = %q", got)
		}
		if len(site.Mappings) != 1 || site.Mappings[0].FromId != "users/getById" || site.Mappings[0].ToId != "orders/list" || site.Mappings[0].ParamIndex != 0 {
			t.Fatalf("Mappings = %+v", site.Mappings)
		}
		if !strings.Contains(site.InjectText, "'users/getById,orders/list"+constants.BatchKeyMappedArgMark+"0'") {
			t.Errorf("InjectText missing mapped lookup key: %q", site.InjectText)
		}
	})

	t.Run("plain mutable array still rejected", func(t *testing.T) {
		sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + `
const list = [routes.users.getById(1), routes.orders.list(2)];
export const b = batch(list);
`)})
		if len(sites) != 0 || len(diags) != 1 || diags[0].Code != diagnostics.CodeBatchElementNotReadable {
			t.Fatalf("expected rpc-batch-element-unreadable, got %d sites, %s", len(sites), diagnosticsDebug(diags))
		}
	})

	t.Run("variadic and optional tuples still rejected", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			decl string
		}{
			{"variadic", "declare const list: [typeof a, ...(typeof b)[]];"},
			{"optional", "declare const list: [typeof a, (typeof b)?];"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + `
const a = routes.users.getById(1);
const b = routes.orders.list(2);
` + tc.decl + `
export const res = batch(list);
`)})
				if len(sites) != 0 || len(diags) != 1 || diags[0].Code != diagnostics.CodeBatchElementNotReadable {
					t.Fatalf("expected rpc-batch-element-unreadable, got %d sites, %s", len(sites), diagnosticsDebug(diags))
				}
			})
		}
	})

	t.Run("non-null assertion and as tuple cast preserved", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			body string
		}{
			{"non-null", `
const a = routes.users.getById(1);
const b = routes.orders.list(2);
declare const maybeList: readonly [typeof a, typeof b] | undefined;
export const res = batch(maybeList!);
`},
			{"as tuple cast", `
const a = routes.users.getById(1);
const b = routes.orders.list(2);
const list = [a, b];
export const res = batch(list as [typeof a, typeof b]);
`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				site := oneSite(t, routesBound+tc.body)
				if got := strings.Join(site.RouteIds, ","); got != "users/getById,orders/list" {
					t.Errorf("RouteIds = %q", got)
				}
			})
		}
	})

	t.Run("reassigned let tuple with inputFrom rejected", func(t *testing.T) {
		sites, diags := extractFromOverlay(t, map[string]string{"a.ts": fixture(routesBound + `
const user = routes.users.getById(1);
let list: readonly [typeof user, ReturnType<typeof routes.orders.list>] = [user, routes.orders.list(inputFrom(user, (u) => u.id).asArg())];
list = [user, routes.orders.list(2)];
export const res = batch(list);
`)})
		if len(sites) != 0 || len(diags) != 1 || diags[0].Code != diagnostics.CodeBatchMapperNotReadable {
			t.Fatalf("expected rpc-batch-mapper-unreadable, got %d sites, %s", len(sites), diagnosticsDebug(diags))
		}
	})
}
