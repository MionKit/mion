package routerrules

import (
	"context"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// routerDts mirrors packages/rpc-router/src/types/mionRouter.ts minus the marker parameters, which these rules ignore.
// The package's own helpers are consts typed by these interfaces, so helperInterfaces needs no entry for them.
const routerDts = `declare module '@mionjs/router' {
  export interface CallContext { path: string }
  export interface HeadersSubset<K extends string> { headers: Record<K, string> }
  export type Handler = (ctx: CallContext, ...params: any[]) => any;
  export type HeaderHandler = (ctx: CallContext, headers: HeadersSubset<any>, ...params: any[]) => any;
  export interface RouteDef<H> { handler: H }
  export interface RouteHelper { <H extends Handler>(handler: H, opts?: unknown): RouteDef<H> }
  export interface MiddlewareHelper { <H extends Handler>(handler: H, opts?: unknown): RouteDef<H> }
  export interface HeadersMiddlewareHelper { <H extends HeaderHandler>(handler: H, opts?: unknown): RouteDef<H> }
  export interface RawMiddlewareHelper { <H extends (...a: any[]) => any>(handler: H, opts?: unknown): RouteDef<H> }
  export interface MionRouter {
    readonly route: RouteHelper;
    readonly query: RouteHelper;
    readonly mutation: RouteHelper;
    readonly middleware: MiddlewareHelper;
    readonly headersMiddleware: HeadersMiddlewareHelper;
    readonly rawMiddleware: RawMiddlewareHelper;
  }
  export function createMionRouter(opts?: unknown): MionRouter;
  export interface TypedRouterFactory { (opts?: unknown): MionRouter }
  export namespace createMionRouter {
    function withTypes<T = {}>(): TypedRouterFactory;
  }
  // The package's OWN internal helper bodies (lib/handlers.ts), typed by the same
  // interfaces, which is how the framework declares its built-in routes.
  export const route: RouteHelper;
  export const rawMiddleware: RawMiddlewareHelper;
}
`

// coreDts is the ambient stand-in for `@mionjs/core`: the error hierarchy the
// returned-error rule walks. TypedError carries the brand and RpcError adds the
// public answer, which is why only RpcError and its subclasses are accepted.
const coreDts = `declare module '@mionjs/core' {
  export class TypedError<T extends string = string> extends Error { readonly type: T }
  export class RpcError<T extends string = string, D = unknown> extends TypedError<T> {
    constructor(params?: unknown);
    readonly publicMessage: string;
    readonly statusCode: number;
  }
  export class FatalError<T extends string = string, D = unknown> extends RpcError<T, D> {}
}
`

// prelude is the ordinary way a route file opens.
const prelude = `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
`

// check builds a one-file program over the ambients and runs every rule.
func check(t *testing.T, files map[string]string) []diagnostics.Diagnostic {
	t.Helper()
	cwd := tspath.NormalizePath(t.TempDir())
	overlay := map[string]string{}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var abs []string
	for _, name := range names {
		path := tspath.ResolvePath(cwd, name)
		overlay[path] = files[name]
		abs = append(abs, path)
	}
	for name, content := range map[string]string{"router.d.ts": routerDts, "core.d.ts": coreDts} {
		path := tspath.ResolvePath(cwd, name)
		overlay[path] = content
		abs = append(abs, path)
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
	markerOpts := marker.WithDefaults(marker.Options{FS: prog.FS})
	var found []diagnostics.Diagnostic
	for _, name := range names {
		sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, name))
		if sourceFile == nil {
			t.Fatalf("source file %s not in program", name)
		}
		found = append(found, CheckSourceFile(typeChecker, markerOpts, sourceFile, name)...)
	}
	return found
}

// checkBody runs the rules over one file made of the prelude plus body.
func checkBody(t *testing.T, body string) []diagnostics.Diagnostic {
	t.Helper()
	return check(t, map[string]string{"routes.ts": prelude + body})
}

func codes(found []diagnostics.Diagnostic) []string {
	out := make([]string, 0, len(found))
	for _, one := range found {
		out = append(out, one.Code)
	}
	return out
}

func assertCodes(t *testing.T, found []diagnostics.Diagnostic, want ...string) {
	t.Helper()
	got := codes(found)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("codes = %v, want %v\n%s", got, want, render(found))
	}
}

// assertAt is assertCodes plus the reported position, for the cases where WHERE
// a finding lands is the point.
func assertAt(t *testing.T, found []diagnostics.Diagnostic, code string, file string, line int) {
	t.Helper()
	for _, one := range found {
		if one.Code != code {
			continue
		}
		if one.Site.FilePath != file || one.Site.StartLine != line {
			t.Fatalf("%s reported at %s:%d, want %s:%d\n%s", code, one.Site.FilePath, one.Site.StartLine, file, line, render(found))
		}
		return
	}
	t.Fatalf("%s never fired\n%s", code, render(found))
}

func render(found []diagnostics.Diagnostic) string {
	var out strings.Builder
	for _, one := range found {
		out.WriteString(diagnostics.FormatDebug(one))
		out.WriteString("\n")
	}
	return out.String()
}

// ─────────────────────────── missing return / param types ───────────────────────────

func TestStrongTypedRoutes_InlineHandler(t *testing.T) {
	assertCodes(t, checkBody(t, "export const ok = mion.route((ctx, name: string): string => name);"))
	assertCodes(t, checkBody(t, "export const bad = mion.route((ctx, name: string) => name);"),
		diagnostics.CodeRouteMissingReturnType)
	assertCodes(t, checkBody(t, "export const bad = mion.route((ctx, name): string => name);"),
		diagnostics.CodeRouteMissingParamType)
	assertCodes(t, checkBody(t, "export const bad = mion.route((ctx, name) => name);"),
		diagnostics.CodeRouteMissingParamType, diagnostics.CodeRouteMissingReturnType)
}

func TestStrongTypedRoutes_ContextParamsAreExempt(t *testing.T) {
	// The context is never annotated in real code and never crosses the wire.
	assertCodes(t, checkBody(t, "export const ok = mion.route((ctx): string => 'x');"))
	// headersMiddleware takes TWO context parameters.
	assertCodes(t, checkBody(t, "export const ok = mion.headersMiddleware((ctx, headers): void => undefined);"))
	assertCodes(t, checkBody(t, "export const bad = mion.headersMiddleware((ctx, headers, id): void => undefined);"),
		diagnostics.CodeRouteMissingParamType)
}

func TestStrongTypedRoutes_DestructuredParamIsNamed(t *testing.T) {
	found := checkBody(t, "export const bad = mion.route((ctx, {name}): string => name);")
	assertCodes(t, found, diagnostics.CodeRouteMissingParamType)
	if got := found[0].Args; !slices.Equal(got, []string{"route", "<destructured>"}) {
		t.Fatalf("args = %v, want [route <destructured>]", got)
	}
}

// `Parameters<H>` leaves a TypeScript `this` out, so the context is the param after it.
func TestStrongTypedRoutes_ThisParamIsNotTheContext(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `
/** @mion:route */
export function ok(this: unknown, ctx, name: string): string { return name; }
`}))
}

func TestStrongTypedRoutes_RawMiddlewareIsNotAHandler(t *testing.T) {
	// A raw middleware takes no typed params and declares no return type.
	assertCodes(t, checkBody(t, "export const raw = mion.rawMiddleware((ctx, req) => undefined);"))
}

// Four handler shapes only a resolved call can see.

func TestStrongTypedRoutes_NamedFunctionReference(t *testing.T) {
	assertCodes(t, checkBody(t, `
function myHandler(ctx: unknown, name: string) { return name; }
export const bad = mion.route(myHandler);
`), diagnostics.CodeRouteMissingReturnType)
}

func TestStrongTypedRoutes_ArrowBoundToAConst(t *testing.T) {
	assertCodes(t, checkBody(t, `
const myHandler = (ctx: unknown, name: string) => name;
export const bad = mion.route(myHandler);
`), diagnostics.CodeRouteMissingReturnType)
}

func TestStrongTypedRoutes_SatisfiesExpression(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter, type Handler} from '@mionjs/router';
const mion = createMionRouter();
export const bad = mion.route(((ctx, name: string) => name) satisfies Handler);
`}), diagnostics.CodeRouteMissingReturnType)
}

func TestStrongTypedRoutes_HandlerTypedConst(t *testing.T) {
	// Never passed to a helper: the annotation alone declares it a handler.
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {type Handler} from '@mionjs/router';
export const bad: Handler = (ctx, name: string) => name;
`}), diagnostics.CodeRouteMissingReturnType)
}

func TestStrongTypedRoutes_JsdocTag(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `
/** @mion:route */
export const bad = (ctx: unknown, name: string) => name;
`}), diagnostics.CodeRouteMissingReturnType)
	assertCodes(t, check(t, map[string]string{"routes.ts": `
/** @mion:headersMiddleware */
export function ok(ctx: unknown, headers: unknown): void {}
`}))
	// Only a recognised tag gives the handler two context parameters, so a third unannotated one is reported.
	assertCodes(t, check(t, map[string]string{"routes.ts": `
/** @mion:headersMiddleware */
export function bad(ctx: unknown, headers: unknown, id): void {}
`}), diagnostics.CodeRouteMissingParamType)
}

// A file that never names the router package is only picked up by the helper call text.
func TestStrongTypedRoutes_HeadersMiddlewareCallSignal(t *testing.T) {
	assertCodes(t, check(t, map[string]string{
		"mion.ts": prelude + "export {mion};\n",
		"routes.ts": `import {mion} from './mion';
export const bad = mion.headersMiddleware((ctx, headers, id): void => undefined);
`,
	}), diagnostics.CodeRouteMissingParamType)
}

// The router shapes an import-reading rule could not see.

func TestRouterShapes(t *testing.T) {
	cases := map[string]string{
		"alias": `import {createMionRouter as create} from '@mionjs/router';
const mion = create();
export const bad = mion.route((ctx, name: string) => name);
`,
		"namespace": `import * as router from '@mionjs/router';
const mion = router.createMionRouter();
export const bad = mion.route((ctx, name: string) => name);
`,
		"destructured": `import {createMionRouter} from '@mionjs/router';
const {route} = createMionRouter();
export const bad = route((ctx, name: string) => name);
`,
		"renamedHelper": `import {createMionRouter} from '@mionjs/router';
const {route: declare_} = createMionRouter();
export const bad = declare_((ctx, name: string) => name);
`,
		"withTypes": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter.withTypes<{handler: {cors?: false}}>()();
export const bad = mion.route((ctx, name: string) => name);
`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			assertCodes(t, check(t, map[string]string{"routes.ts": source}), diagnostics.CodeRouteMissingReturnType)
		})
	}
}

func TestRouterShapes_LocalBarrel(t *testing.T) {
	// The router is created in one module and imported from another.
	assertCodes(t, check(t, map[string]string{
		"mion.ts": `import {createMionRouter} from '@mionjs/router';
export const mion = createMionRouter();
`,
		"routes.ts": `import {mion} from './mion.ts';
export const bad = mion.route((ctx, name: string) => name);
`,
	}), diagnostics.CodeRouteMissingReturnType)
}

func TestRouterShapes_WithTypesFactoryInAnotherModule(t *testing.T) {
	assertCodes(t, check(t, map[string]string{
		"appRouter.ts": `import {createMionRouter} from '@mionjs/router';
export const createAppRouter = createMionRouter.withTypes<{handler: {cors?: false}}>();
`,
		"mion.ts": `import {createAppRouter} from './appRouter.ts';
export const mion = createAppRouter();
`,
		"routes.ts": `import {mion} from './mion.ts';
export const bad = mion.route((ctx, name: string) => name);
`,
	}), diagnostics.CodeRouteMissingReturnType)
}

func TestRouterShapes_PackageOwnInternalHelper(t *testing.T) {
	// The framework's built-in routes call the bare `route` const from the router
	// package rather than a helper off the factory result. It is typed by the same
	// interface, so it resolves to the same call signature and is checked the same.
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {route} from '@mionjs/router';
export const builtIn = route((ctx, name: string) => name);
`}), diagnostics.CodeRouteMissingReturnType)
}

func TestRouterShapes_RawMiddlewareFunctionIsNotAHandler(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {rawMiddleware} from '@mionjs/router';
export const raw = rawMiddleware((ctx, req) => undefined);
`}))
}

func TestRouterShapes_SameNamedCallElsewhereIsIgnored(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `
const app = {route: (path: string, handler: unknown) => handler};
export const ok = app.route('/x', (ctx: unknown, name: unknown) => name);
`}))
}

// ───────────────────── handlers from another module ─────────────────────────

// crossModuleFiles: the handlers live in one module and the routes that declare
// them in another, which is a normal way to lay a mion server out.
func crossModuleFiles() map[string]string {
	return map[string]string{
		"handlers.ts": `import {RpcError} from '@mionjs/core';
export function noReturn(ctx: unknown, name: string) { return name; }
export const untypedParam = (ctx: unknown, name): string => 'x';
export const thrower = (ctx: unknown, name: string): string => { throw new Error(name); };
export const badError = (ctx: unknown, name: string): string | Error => 'x';
export const fine = (ctx: unknown, name: string): string | RpcError => name;
`,
		"routes.ts": `import {createMionRouter} from '@mionjs/router';
import {noReturn, untypedParam, thrower, badError, fine} from './handlers.ts';
const mion = createMionRouter();
export const a = mion.route(noReturn);
export const b = mion.route(untypedParam);
export const c = mion.route(thrower);
export const d = mion.route(badError);
export const e = mion.route(fine);
`,
	}
}

// TestCrossModule_HandlersAreChecked pins that a handler imported from another
// module is checked at all, not only a function literal written into the call.
func TestCrossModule_HandlersAreChecked(t *testing.T) {
	found := check(t, crossModuleFiles())
	assertCodes(t, found,
		diagnostics.CodeRouteMissingReturnType,
		diagnostics.CodeRouteMissingParamType,
		diagnostics.CodeRouteThrowInHandler,
		diagnostics.CodeRouteReturnedErrorType,
	)
}

// TestCrossModule_ReportedAtTheRouterCall is the other half, and the one that
// matters for a lint host: a report carries a line and column but no file, so
// the host pins it to the file it is linting. A position taken from handlers.ts
// would land on an unrelated line of routes.ts, or on no line at all. Every
// finding is therefore reported at the argument of the route call that names the
// handler, which is where routes.ts can act on it.
func TestCrossModule_ReportedAtTheRouterCall(t *testing.T) {
	found := check(t, crossModuleFiles())
	for _, one := range found {
		if one.Site.FilePath != "routes.ts" {
			t.Errorf("%s reported in %s; a cross-module finding belongs in the file that declares the route", one.Code, one.Site.FilePath)
		}
	}
	// routes.ts line 4 is `mion.route(noReturn)`, and so on down the list.
	assertAt(t, found, diagnostics.CodeRouteMissingReturnType, "routes.ts", 4)
	assertAt(t, found, diagnostics.CodeRouteMissingParamType, "routes.ts", 5)
	assertAt(t, found, diagnostics.CodeRouteThrowInHandler, "routes.ts", 6)
	assertAt(t, found, diagnostics.CodeRouteReturnedErrorType, "routes.ts", 7)
}

// TestCrossModule_HandlerFileAloneIsSilent pins the other side of it: the module
// that only DEFINES the functions declares no route, so linting it on its own
// reports nothing. The finding belongs to the file that made them handlers.
func TestCrossModule_HandlerFileAloneIsSilent(t *testing.T) {
	files := crossModuleFiles()
	found := check(t, map[string]string{"handlers.ts": files["handlers.ts"]})
	assertCodes(t, found)
}

// TestSameModule_ReportedAtTheHandler is the contrast: when the handler is in
// the file being checked, the finding sits on the handler itself, which is where
// the annotation goes.
func TestSameModule_ReportedAtTheHandler(t *testing.T) {
	found := check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
function local(ctx: unknown, name: string) { return name; }
export const a = mion.route(local);
`})
	assertAt(t, found, diagnostics.CodeRouteMissingReturnType, "routes.ts", 3)
}

// ─────────────────────────── rpc-handler-throws ───────────────────────────

func TestRouterShapes_SameNamedFunctionFromAnotherPackageIsIgnored(t *testing.T) {
	assertCodes(t, check(t, map[string]string{
		"other.d.ts": "declare module 'other-framework' {\n  export function route<H>(handler: H): H;\n}\n",
		"routes.ts": `import {route} from 'other-framework';
export const notMine = route((ctx: unknown, name: unknown) => name);
`,
	}))
}

func TestNoThrowInHandlers(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
import {RpcError} from '@mionjs/core';
const mion = createMionRouter();
export const bad = mion.route((ctx, name: string): string => { throw new Error(name); });
`}), diagnostics.CodeRouteThrowInHandler)
}

func TestNoThrowInHandlers_CaughtThrowIsFine(t *testing.T) {
	assertCodes(t, checkBody(t, `
export const ok = mion.route((ctx, name: string): string => {
  try { throw new Error(name); } catch { return 'caught'; }
});
`))
}

func TestNoThrowInHandlers_ThrowInACatchStillEscapes(t *testing.T) {
	assertCodes(t, checkBody(t, `
export const bad = mion.route((ctx, name: string): string => {
  try { return name; } catch (e) { throw e; }
});
`), diagnostics.CodeRouteThrowInHandler)
}

func TestNoThrowInHandlers_ThrowInsideACallbackEscapes(t *testing.T) {
	assertCodes(t, checkBody(t, `
export const bad = mion.route((ctx, names: string[]): string[] =>
  names.map((one) => { throw new Error(one); }));
`), diagnostics.CodeRouteThrowInHandler)
}

func TestNoThrowInHandlers_ThrowOutsideAHandlerIsIgnored(t *testing.T) {
	assertCodes(t, checkBody(t, `
export function helper(name: string): string { throw new Error(name); }
`))
}

// ─────────────────────────── rpc-handler-returns-non-rpc-error ───────────────────────────

func TestReturnedErrorType_RpcErrorIsFine(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
import {RpcError, FatalError} from '@mionjs/core';
const mion = createMionRouter();
export const ok = mion.route((ctx, id: string): string | RpcError => 'x');
export const alsoOk = mion.middleware((ctx): void | FatalError => undefined);
`}))
}

func TestReturnedErrorType_PlainErrorIsReported(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
export const bad = mion.route((ctx, id: string): string | Error => 'x');
`}), diagnostics.CodeRouteReturnedErrorType)
}

// The author's own `Error` is a plain answer; a merge into the global one is still the global one.
func TestReturnedErrorType_AnOwnErrorIsNotTheGlobalOne(t *testing.T) {
	const merge = "declare global { interface Error { k: string } }\n"
	for returned, source := range map[string]string{
		"Error":  "class Error { k = '' }\n",
		"Error ": "interface Error { k: string }\n",
		"Mine":   "class Error { k = '' }\nclass Mine extends Error { j = '' }\n",
	} {
		assertCodes(t, checkBody(t, source+"export const r = mion.route((ctx): "+returned+" => null as any);\n"))
	}
	for returned, source := range map[string]string{"Error": merge, "Mine": merge + "class Mine extends Error { j = '' }\n"} {
		assertCodes(t, checkBody(t, source+"export const r = mion.route((ctx): "+returned+" => null as any);\n"), diagnostics.CodeRouteReturnedErrorType)
	}
}

func TestReturnedErrorType_CustomErrorSubclassIsReported(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
class NotFound extends Error {}
export const bad = mion.route((ctx, id: string): string | NotFound => 'x');
`}), diagnostics.CodeRouteReturnedErrorType)
}

func TestReturnedErrorType_TypedErrorIsReported(t *testing.T) {
	// TypedError carries the brand at run time, but it has no publicMessage, no
	// errorData and no status code, so it is not an answer a client can use.
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
import {TypedError} from '@mionjs/core';
const mion = createMionRouter();
export const bad = mion.route((ctx, id: string): string | TypedError => 'x');
`}), diagnostics.CodeRouteReturnedErrorType)
}

func TestReturnedErrorType_PromiseIsUnwrapped(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
export const bad = mion.route(async (ctx, id: string): Promise<string | Error> => 'x');
`}), diagnostics.CodeRouteReturnedErrorType)
}

func TestReturnedErrorType_NonErrorArmsAreLeftAlone(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"routes.ts": `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
export const ok = mion.route((ctx, id: string): string | {code: number} | null => null);
`}))
}

// ─────────────────────────── rpc-handler-non-data-property ───────────────────────────

func TestUnsafePropertyNames(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"types.ts": `
export interface Settings { ok: number; __proto__: string }
`}), diagnostics.CodeRouteUnsafePropertyName)
	assertCodes(t, check(t, map[string]string{"types.ts": `
export type Nested = {outer: {__proto__?: string}};
`}), diagnostics.CodeRouteUnsafePropertyName)
	assertCodes(t, check(t, map[string]string{"types.ts": `
export class Thing { __proto__ = 'x'; }
`}), diagnostics.CodeRouteUnsafePropertyName)
	assertCodes(t, check(t, map[string]string{"types.ts": `
export interface Settings { ok: number; parent: string }
`}))
}

// `prototype` and `constructor` are ordinary property names, in an interface,
// a type literal or a class alike, so the rule leaves them alone.
func TestUnsafePropertyNames_PrototypeAndConstructorAreOrdinary(t *testing.T) {
	assertCodes(t, check(t, map[string]string{"types.ts": `
export interface Settings { ok: number; constructor: string; prototype: string }
`}))
	assertCodes(t, check(t, map[string]string{"types.ts": `
export class Thing { prototype = 'x'; }
`}))
	assertCodes(t, check(t, map[string]string{"types.ts": `
export class Thing { constructor(public ok: number) {} }
`}))
}

func TestUnsafePropertyNames_FiresWithoutAnyRoute(t *testing.T) {
	// The point of the rule: it reports the declaration, so it works for a type
	// no route reaches yet, which is exactly what data-proto-property-dropped cannot do.
	found := check(t, map[string]string{"types.ts": `export type Wire = {__proto__: string};`})
	assertCodes(t, found, diagnostics.CodeRouteUnsafePropertyName)
	if got := found[0].Args; len(got) != 1 || got[0] != "__proto__" {
		t.Fatalf("args = %v, want [__proto__]", got)
	}
}

// TestArgsFollowTheHeadlineSlots: headlines name the handler first; swapped, one reads "mion `name` handler parameter `route`".
func TestArgsFollowTheHeadlineSlots(t *testing.T) {
	found := check(t, crossModuleFiles())
	for code, want := range map[string][]string{
		diagnostics.CodeRouteMissingParamType:  {"route", "name"},
		diagnostics.CodeRouteReturnedErrorType: {"route", "Error"},
	} {
		index := slices.IndexFunc(found, func(one diagnostics.Diagnostic) bool { return one.Code == code })
		if index < 0 || !slices.Equal(found[index].Args, want) {
			t.Errorf("%s args, want %q\n%s", code, want, render(found))
		}
	}
}

// rpc-handler-shared-factory-untyped: a client infers `ctx.shared` from the factory's body unless its return is written.
func TestSharedDataFactory_InferredReturnIsReported(t *testing.T) {
	const imp = "import {createMionRouter} from '@mionjs/router';\n"
	cases := map[string]map[string]string{
		"inline":             {"router.ts": imp + "export const mion = createMionRouter({sharedDataFactory: () => ({user: null})});\n"},
		"functionExpression": {"router.ts": imp + "export const mion = createMionRouter({sharedDataFactory: function () { return {user: null}; }});\n"},
		"method":             {"router.ts": imp + "export const mion = createMionRouter({sharedDataFactory() { return {user: null}; }});\n"},
		"stringKey":          {"router.ts": imp + "export const mion = createMionRouter({'sharedDataFactory': () => ({user: null})});\n"},
		"computedKey":        {"router.ts": imp + "export const mion = createMionRouter({['sharedDataFactory']: () => ({user: null})});\n"},
		"withTypes": {"router.ts": imp +
			"export const mion = createMionRouter.withTypes<{handler: {cors?: false}}>()({sharedDataFactory: () => ({user: null})});\n"},
		"variable": {"router.ts": imp + "const getShared = () => ({user: null});\n" +
			"export const mion = createMionRouter({sharedDataFactory: getShared});\n"},
		"shorthand": {"router.ts": imp + "function sharedDataFactory() { return {user: null}; }\n" +
			"export const mion = createMionRouter({sharedDataFactory});\n"},
		"spread": {"router.ts": imp + "const base = {sharedDataFactory: () => ({user: null})};\n" +
			"export const mion = createMionRouter({...base, basePath: 'x'});\n"},
		"optionsVariable": {"router.ts": imp + "const opts = {sharedDataFactory: () => ({user: null})};\n" +
			"export const mion = createMionRouter(opts);\n"},
		"callResult": {"router.ts": imp + "const makeShared = () => () => ({user: null});\n" +
			"export const mion = createMionRouter({sharedDataFactory: makeShared()});\n"},
		"propertyAccess": {"router.ts": imp + "const factories = {shared: () => ({user: null})};\n" +
			"export const mion = createMionRouter({sharedDataFactory: factories.shared});\n"},
		"alias": {"router.ts": "import {createMionRouter as create} from '@mionjs/router';\n" +
			"export const mion = create({sharedDataFactory: () => ({user: null})});\n"},
		"namespace": {"router.ts": "import * as router from '@mionjs/router';\n" +
			"export const mion = router.createMionRouter({sharedDataFactory: () => ({user: null})});\n"},
		"importedVariable": {
			"shared.ts": "export const getShared = () => ({user: null});\n",
			"router.ts": imp + "import {getShared} from './shared.ts';\n" +
				"export const mion = createMionRouter({sharedDataFactory: getShared});\n",
		},
		"withTypesInAnotherModule": {
			"appRouter.ts": imp + "export const createAppRouter = createMionRouter.withTypes<{handler: {cors?: false}}>();\n",
			"router.ts": "import {createAppRouter} from './appRouter.ts';\n" +
				"export const mion = createAppRouter({sharedDataFactory: () => ({user: null})});\n",
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			assertCodes(t, check(t, files), diagnostics.CodeRouteSharedFactoryUntyped)
		})
	}
}

func TestSharedDataFactory_WrittenReturnIsFine(t *testing.T) {
	const imp = "import {createMionRouter} from '@mionjs/router';\n"
	cases := map[string]string{
		"inline":    imp + "export const mion = createMionRouter({sharedDataFactory: (): {user: null} => ({user: null})});\n",
		"method":    imp + "export const mion = createMionRouter({sharedDataFactory(): {user: null} { return {user: null}; }});\n",
		"noFactory": imp + "export const mion = createMionRouter({basePath: 'x'});\n",
		"variable": imp + "const getShared = (): {user: null} => ({user: null});\n" +
			"export const mion = createMionRouter({sharedDataFactory: getShared});\n",
		"typedVariable": imp + "const getShared: () => {user: null} = () => ({user: null});\n" +
			"export const mion = createMionRouter({sharedDataFactory: getShared});\n",
		"typedVariableAlias": imp + "const typed: () => {user: null} = () => ({user: null});\nconst getShared = typed;\n" +
			"export const mion = createMionRouter({sharedDataFactory: getShared});\n",
		"typedCallResult": imp + "const makeShared = (): (() => {user: null}) => () => ({user: null});\n" +
			"export const mion = createMionRouter({sharedDataFactory: makeShared()});\n",
		"typedOptionsVariable": imp + "const opts: {sharedDataFactory: () => {user: null}} = {sharedDataFactory: () => ({user: null})};\n" +
			"export const mion = createMionRouter(opts);\n",
		"sameNamedLocal": "function createMionRouter(opts: unknown) { return opts; }\n" +
			"export const mion = createMionRouter({sharedDataFactory: () => ({user: null})});\n",
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			assertCodes(t, check(t, map[string]string{"router.ts": source}))
		})
	}
}
