---
type: feature
spec: full-plan
status: blocked
created: 2026-12-02
---

# scriptc platform adapter and a running native binary

Part 5 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 5 and
blocker 7 "Packaging". End goal of that plan: a mion server running as a scriptc binary. Main goal is **memory**,
not speed.

Paths are from the repo root. `router/` means `packages/rpc-router/src/`, `core/` means `packages/core/src/`,
`node/` means `packages/platform-node/src/`, `bench/` means `container/mion-bench/`.

Words used here:

- **scriptc**: the Vercel Labs TypeScript to native compiler (npm `scriptc` 0.4.17 here). No JS engine inside.
- **Static build**: a build in the `static` emit mode: plain typed generated functions, a generated router.
- **Dynamic router**: today's runtime. It builds chains at start and runs them in one generic loop.
- **Static entry**: a second entry file of a package that holds only code scriptc can compile.
- **Native closure**: every file the static entries load, directly or through imports.

**Blocked until** two other pieces of work are merged. Each is named by what it does:

- **The static function emit.** Emit mode `static`, modules of plain typed functions, the narrow
  `@mionjs/run-types/static` entry, `<genDir>/static-sites.json`.
- **The generated static router.** `<genDir>/router/bodies.generated.ts` and `calls.generated.ts`, the shared
  steps `router/static/chainSteps.ts`, the seam `router/static/staticRouter.ts` (`setStaticRouter`,
  `getStaticRouter`, `StaticRouter`, `StaticChain`), `dispatchMaybeSync` calling the generated runner when a table
  is set, the error type `typed-parse-error`, the three lines appended to the `initRoutes` module.

That second work hands three fixes to this one (its findings F1 to F3). They are Plan step 2 here.

**Strict rule** (general plan, blocker 6): a static build is fully typed across the whole program. No `any` and
no `unknown` in user types that reach a route, in mion's runtime on the static path (the two static entries, the
adapter), or in generated files. A written one is a build error. The scriptc gate is `--fail-on blockers`,
`--fail-on dynamic` and `--fail-on dynamic-slots`, always on. A type the wire printer cannot spell is a build
error too, never an `unknown` fallback. Where scriptc forces a loose type, the place is a named exception with a
test (Plan step 2, "Exceptions").

## Problem

A static build of a mion server cannot be compiled by scriptc today, for four reasons outside generated code:

1. **mion's own runtime does not compile.** Measured below: the router entry has 6 type errors under scriptc's
   rules, then about 44 groups of blockers. The error classes of `@mionjs/core` are refused, so no file that
   throws an `RpcError` compiles.
2. **No adapter.** `@mionjs/platform-node` has 5 type errors against scriptc's `node:http` types and loads the
   whole dynamic router.
3. **scriptc cannot find `@mionjs/*`.** It ignores the `source` export condition the packages use
   (`packages/platform-node/package.json` `exports`), and the built JS holds the same blockers as the source.
4. **No recipe, no proof, no gate.** Nothing builds the binary, compares it with Node, or stops a regression.

## Measured (scriptc 0.4.17, Linux x64, Node 26)

Scratch files: `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/plat/` (`e*.ts` raw
entries, `m/` a patched copy of the packages, `n/` entries over the patched copy, `p/` small probes) and
`.../try/pkg/` (packaging probes). Scratch only, they may be gone. Sources were reached through tsconfig `paths`,
the repo has no built JS here.

### 1. Type errors come first

scriptc type checks every source it loads with the project's flags and stops on any error. The repo builds with
`noImplicitAny: false` (`tsconfig.json:11`). A user project has `strict` alone.

| Entry | Flags | Result |
| --- | --- | --- |
| core only (`e1.ts`) | `strict` | type check passes |
| router (`e3.ts`) | `strict` | **6 errors**: `router/dispatch.ts:212`, `:213` (untyped `req`, `resp`), `router/lib/remoteMethods.ts:152` (2), `:159`, `:160` (`for in` key used as index) |
| router (`e3.ts`) | `strict` + `noImplicitAny: false` | passes, analysis below |
| node adapter (`e4.ts`) | `strict` | the 6 above plus **5 errors** against scriptc's node types: `node/constants.ts:14` (`ServerOptions` from `https` needs `cert` and `key`), `node/mionHttp.ts:198` (2: `ServerResponse` has no `'error'` event), `:230` (no `httpVersionMajor`), `:265` (`end(text, 'utf8')` not declared) |
| the patched native closure (`n/s1.ts`) | `strict` | passes |
| the same closure | `strict` + `noUncheckedIndexedAccess` + `exactOptionalPropertyTypes` + `noImplicitOverride` | **62 errors**. 34 are in `packages/run-types/src` (formats 30, `runtypes/` 12 of them reached by type imports only), the rest in core and router files |

### 2. The real router under `scriptc coverage`

Entry `e3.ts`: `createMionRouter`, `route`, `middleware`, `initRoutes`, `resolveExecutionChain`,
`createContextFromChain`, `dispatchMaybeSync`, `dispatchPlatformError`, `headersFromRecord`,
`getRouterFatalErrorResponse`, `toRpcError`, `requestPayloadTooLarge`, `setPlatformConfig`.

- 2286 statements, 2075 static (90%), 318 in the dynamic tier, 21 functions with a blocked signature,
  **142 dynamic slots**, 84 "differs from Node" sites, 36 checked conversions.
- `scriptc build` stops at the first group (the error classes). No binary.

Blockers on the entry path, grouped by cause. Counts are distinct sites.

| # | Cause | Sites | Where (first sites) |
| --- | --- | --- | --- |
| A | Error classes: base class is a cast of `Error`, a generic class extends a generic class | 3 + 23 uses | `core/errors.ts:33`, `:36`, `:89`, `:135`. Every `new FatalError` / `new RpcError` then fails (`router/batches.ts:219`, `:275`, `:283` and 20 more), and `instanceof RpcError` (`router/lib/dispatchError.ts:60`, `:72`), and reads of `.type` / `.statusCode` (`dispatchError.ts:13`, `:15`, `:42`, `:45`) |
| B | `Object.defineProperty` on an error | 1 reached | `core/errors.ts:153` (`markFatal`). The ones in the constructors (`:54`, `:60`, `:72`, `:121`, `:142`) sit behind A |
| C | `Error.isError` read through a cast | 1 | `core/errors.ts:192` |
| D | Class serializer registration pulls the run-types registry | 12 | `core/errors.ts:200` (import at `:11`), `core/headers.ts:50` (import at `:9`). Then `packages/run-types/src/runtypes/rtUtils.ts:63`, `:164`, `:253`, `:273`, `:282`, `entryTuple.ts:302`, `:522`, `:664`, `pureFn.ts:28`, `classSerializerRegistry.ts:104`, `createRTFunctions.ts:424` |
| E | `HeadersSubset`: mapped field type over type parameters, `Object.assign(Object.create(proto))`, generic class passed as a value | 3 | `core/headers.ts:16`, `:42`, `:50` |
| F | Handler calls: `any` handler, spread of `any[]`, callers of different signatures in one slot | 6 | `router/dispatch.ts:218`, `:237`, `:247`, `:270`, `:271`, `:272` |
| G | Method tables: maps and unions of `RemoteMethod`, `RouterEntry`, `MionTypeFn` | 14 | `router/batches.ts:50`, `router/router.ts:294`, `:374`, `:497`, `:600`, `:649`, `:673`, `router/types/guards.ts:28`, `:36`, `router/lib/reflection.ts:114`, `core/routerUtils.ts:124`, `:144`, `:158`, `:220`, `core/runtypes/mionAdapter.ts:234`, `:252`, `:378`, `:422` |
| H | Writes scriptc has no form for: assignment through a cast, a property on a function | 2 | `router/dispatch.ts:168`, `router/router.ts:242` (`createMionRouter.withTypes`) |
| I | Helper shapes: a handler passed through a generic helper held as a value | 1 + uses | `e3.ts:8` (`mion.route(hello)` where `hello` returns an anonymous object). Same finding as F1 of the static router work |
| J | Small ones | 5 | `router/lib/headers.ts:225` (`.join` on a `string \| number`), `router/lib/remoteMethods.ts:46`, `:58`, `:84`, `router/router.ts:253` (`a && b \|\| undefined` over `boolean \| string`), `router/dispatch.ts:88` (generic `Req` value) |

Dynamic tier hot spots (compile, but slow and checked at run time):

- **Every `CallContext` parameter is a dynamic slot.** `CallContext.executionChain` (`router/types/context.ts:23`)
  is a `MethodsExecutionChain`, whose `methods` hold `handler: H` (`router/types/remoteMethods.ts:10`, `:88`) with
  `H = AnyHandler`, a function with an `any` parameter (`router/types/handlers.ts:16-19`, `:38`). scriptc:
  "its parameter 'context' has type 'any', which does not compile". So every handler's `ctx` is checked-dynamic.
- A `Map<string, MethodsExecutionChain>` (`router/router.ts:85`) passes coverage, then **the build dies with an
  internal compiler error** (SC9001 "mapIntrinsic set arg 1: expected record, got dyn").
- The 20 largest slots are loops over `RemoteMethod` and chains (`router/batches.ts:231`, `router/router.ts:736`,
  `:749`, `router/lib/bodyLimit.ts:33`) and the entry tuples of run-types.

### 3. Suspects that are fine

Each line was built and run natively and under Node, same output (`p/z1.ts`, `p/z2.ts`, `n/n1.ts`):

- `crypto.randomUUID()`, `btoa`, `atob`, `process.env` (`core/utils.ts:10-14`, `:17-22`, `:27-29`, `:41-43`).
- `Object.freeze` on an array and on a record (`router/dispatch.ts:283-284`, `router/callContext.ts:78`).
- `Object.create(null)` tables and `Object.assign(Object.create(null), {...})`
  (`router/lib/headers.ts:233`, `router/lib/httpMethod.ts:11-22`).
- `for...in`, `Object.hasOwn`, a `WeakMap` keyed by objects, `fn.constructor?.name === 'AsyncFunction'`.
- A `RangeError` from deep recursion is thrown and caught natively (`router/dispatch.ts:328-330`).
- `Object.setPrototypeOf(this, new.target.prototype)` in an `Error` subclass.
- `JSON.stringify` of an `Error` subclass instance writes its declared own fields only, like Node. A plain
  `new Error()` is refused by `JSON.stringify` at build time (SC1090).
- Web `Request`, `Response`, `Headers`, `TextDecoder` (`router/lib/bodyReader.ts:32`, `router/lib/headers.ts:129`,
  `:199`) are reached only through the main index. A static entry that leaves those files out never loads them.

### 4. What the error classes need (probes `p/a*` to `p/h*`)

| Fact | Result |
| --- | --- |
| `class X extends (Error as unknown as …)` | refused (A) |
| `class B<T> extends A<T>` | refused: "extending generic classes" |
| `class B<T, D> extends A<string>` (concrete base arguments) | compiles |
| `class C<T, D> extends B<string, unknown>` with `declare readonly errorData?: D` | compiles |
| `Readonly<D>` as a field type when `D` is `unknown` | refused (SC2009). `core/errors.ts:98` |
| `new RpcError({...})` when `ErrData` falls to its default `any` | refused (SC2001). With default `unknown` it compiles |
| `RpcError<'x', {id: number}>` passed where `RpcError<string, any>` is expected | compiles (a checked slot) |
| the same value where `RpcError<string, unknown>` is expected | refused: two different native classes |
| `new FatalError(...)` written directly where an `RpcError<string, any>` is expected | refused: `ErrData` is inferred `any`. Bind it to a `const` first |
| `Object.defineProperty` on an `Error` subclass, key other than `'message'` | refused (SC2020), declared field or not |
| the same call through `function hide(e: object, key: string, value: unknown)` | compiles and works in a small class (`p/e1.ts`) |
| any `defineProperty` inside the constructors of the three class chain | compiles, then **the binary segfaults at start** (`p/e6.ts`, `p/e8.ts`, `p/e9.ts`). Not reduced to a minimal case |
| the chain with **no** `defineProperty`, a `#fatal` private field and a `get isFatal()` | 100% static, output equal to Node on every line (`p/e10.ts`): wire JSON, `instanceof` up the chain, brand, `isFatal`, thrown and caught, `originalError` stack |
| a type guard with two statements called on a catch binding | refused (SC1090). `core/errors.ts:168-171`. One `return` compiles |
| `X.prototype.name = '…'` on a generic class | refused. So `error.name` stays `'Error'` natively |

### 5. The patched native closure runs

`m/` is a copy of core and router with the fixes of Plan steps 1 to 3 applied by hand, plus a hand-written adapter
(`m/platform-scriptc/src/scriptcHttp.ts`) and a hand-written table in place of the generated router (`n/s1.ts`).

| Check | Result |
| --- | --- |
| `scriptc coverage n/s1.ts` | **420 of 420 statements static (100%), 0 blockers, 0 dynamic slots**, 23 statements in the dynamic tier |
| Still reported | 2 copies per request (SC6001): the request header record changes type at `router/lib/headers.ts:229` and at the adapter's `headersFromRecord` call |
| Build | binary 1,859,248 bytes |
| Requests through a real socket | valid body 200, thrown `RpcError` with its status, broken JSON 422, unknown path 404 with `x-rpc-error: route-not-found`, oversize by `content-length` and by chunked size both refused, UTF-8 body round trip, `server: mionjs`, `content-type`, `content-length` all right |
| Memory | RSS 3.3 MB at rest, 3.7 MB after 310 requests, 1 thread |
| Shutdown | SIGTERM and SIGINT with `server.close(() => process.exit(0))`: the process exits after **1.5 to 1.9 s** |

What was NOT run: the real generated router files (they do not exist yet), a build of the bench app's real
`User` types, HTTPS, the `mion compile` step, the published packages.

### 6. Packaging probes (`try/pkg/`)

| Package shape | Result |
| --- | --- |
| JS + `.d.ts`, today's export map (`source`, `types`, `default`) | compiles from the JS, `source` is ignored. Works for a tiny package; mion's JS has the blockers of table 2 |
| only the `source` condition | "nothing installed resolves it" |
| `"scriptc": "./src/x.ts"` in the map, a top level `types` pointing at a `.d.ts` | refused (SC2013), with and without `"scriptc": {"source": true}` |
| `"scriptc": "./x.js"` after a leading `types` | compiles the JS file |
| `{"source": …, "scriptc": "./src/x.ts", "default": {"types": "./dist/x.d.ts", "default": "./dist/x.js"}}` plus `"scriptc": {"source": true}` | **works.** scriptc compiles the TS file, Node still loads `dist/x.js` |
| the same map on a symlinked workspace package, no `scriptc.source` field | works |
| `"imports": {"#impl": {"scriptc": "./a.native.ts", "default": "./a.ts"}}` inside such a package | works: scriptc takes the `scriptc` branch |
| a type error inside an installed source package | reported with the USER's tsconfig flags and fails the build |

From scriptc's docs (`docs/dependencies.mdx`): the `scriptc` condition is chosen before `node`, `import`,
`default`; `scriptc.source` marks a package that ships TypeScript to compile; Node never matches `scriptc`.

### 7. Strict typing: what the flags catch and what is left

**The three flags are not enough alone.** Measured:

| Program | `blockers` | `dynamic` | `dynamic-slots` | Report says |
| --- | --- | --- | --- | --- |
| the patched closure (`n/s1.ts`) | pass | pass | pass | 23 statements in the dynamic tier, 7 checked conversions |
| `p/dy1.ts`: a hot loop over an `any` param, an `unknown` param, a `Record<string, unknown>` | pass | **fail** | pass | 3 statements in the dynamic tier |

- `--fail-on dynamic` fails only on SC6101: functions that use untyped values AND likely run often (scriptc
  `--help` and `docs/coverage.mdx`). A cold `unknown` passes.
- `--fail-on dynamic-slots` fails on SC6104 only. An `unknown` param or record value is not such a slot.
- `--fail-on type-claims` cannot be used: every typed `JSON.parse(x) as T` is a "claim" and fails it.
- The line `in dynamic tier N` and the list of `--explain-dynamic` are report only. No flag fails on them.

So the gate needs two more parts: a lint ban on the words `any` and `unknown`, and a check of the dynamic tier
list against a short allow list (Plan step 7).

**Written `any` / `unknown` in files the closure loads** (word count outside comments, a few are string hits):
about 81 `any` and 33 `unknown` in 14 files.

| File | `any` | `unknown` | What they are |
| --- | --- | --- | --- |
| `router/types/handlers.ts` | 23 | 0 | handler shapes: `Handler`, `AnyHandler`, defaults |
| `core/types/general.types.ts` | 15 | 1 | `AnyFn`, `AnyObject`, `AnyClass`, `MionTypeFn` |
| `router/types/publicMethods.ts` | 14 | 8 | client facing method types |
| `router/types/mionRouter.ts` | 2 | 9 | the helper types |
| `router/types/definitions.ts` | 6 | 0 | `H extends Handler = any` defaults (`:25`, `:40`, `:55`, `:69`, `:78`, `:79`) |
| `router/types/remoteMethods.ts` | 6 | 0 | `methodCaller: (...args: any[]) => any` (`:13`), defaults (`:24-35`) |
| `core/errors.ts` | 6 | 5 | `ErrData = any` (`:88`, `:135`), guards taking `any` (`:168`, `:175`, `:181`), `isNativeError` (`:191-194`) |
| `router/types/context.ts` | 4 | 0 | `CallContext<SharedData … = any>` (`:16`), `:108`, `ResponseBody extends Record<string, any>` (`:111`) |
| `router/types/general.ts` | 4 | 2 | `RouterOptions<Req = any, …>` (`:25`), `RouterEntry` (`:15`), `:73` |
| `router/callContext.ts` | 0 | 3 | `rawRequest: unknown` (`:26`, `:84`, `:110`) |
| `router/lib/headers.ts` | 0 | 2 | `as unknown` on a header value (`:97`, `:215`) |
| `router/lib/dispatchError.ts` | 1 | 1 | `toRpcError(err: unknown)` (`:59`), `recordUndeclaredError(…, err: any)` (`:70`) |
| `core/headers.ts`, `core/types/method.types.ts` | 0 | 2 | `fns: unknown` (`:27`), `[addedKey: string]: unknown` (`:72`) |
| model for the adapter: `node/mionHttp.ts`, `node/headers.ts` | 2 | 2 | `reqRawBody: any` (`:173`), `err: unknown` (`:192`), `as any` (`node/headers.ts:12`) |

**The 23 dynamic tier statements of the patched closure**, by cause, with the typed form that was probed alone
(`p/q1.ts` to `p/q11.ts`, each built and run):

| Cause | Sites in the patched copy | Typed form | Probe result |
| --- | --- | --- | --- |
| Headers reached through an interface with methods (`MionHeaders`) | `lib/dispatchError.ts:13`, `:42`, `lib/headers.ts:71`, the adapter's headers class | hold headers as ONE concrete class | interface, one or two classes behind it: dynamic (`q8`, `q10`). Concrete class: 0 dynamic (`q9`, `q11`) |
| Error value of type `unknown` or `any`, then `instanceof` | `lib/dispatchError.ts:60`, `:72` | catch, narrow with `e instanceof Error`, pass an `Error` | 0 dynamic (`q3`) |
| `promise.then(ok).catch(fail)` | the adapter's dispatch | `await` inside `try` / `catch` in an async function | callbacks: dynamic (`q6`). `await`: 0 dynamic (`q7`) |
| `Object.create(null)` tables | `lib/headers.ts:232`, `lib/httpMethod.ts:11` | a plain `{}` record | `Object.create(null)`: dynamic (`q5`). `{}`: 0 dynamic (`q4`) |
| `Object.freeze({})` as `Record<string, unknown>`, `Number(header)` | the context builder, the adapter | a typed empty record, `parseInt(text ?? '', 10)` | 0 dynamic (`q4`) |
| Header value read as `unknown` | `lib/headers.ts:217` | a `string` record on the static path | not needed once headers are one class |
| The response body: a record of every route's result | the hand-written runner, 3 sites plus 7 key helpers | see Exceptions | not solved here |
| `this.stack = originalError.stack` | the error class constructor | see Exceptions | not solved here |
| A raw request passed as `object` or an empty interface, then cast | not in the closure run | see Exceptions | 1 dynamic statement per cast (`q1`, `q2`) |
| A module constant with a web type | `lib/bodyReader.ts:32` (`new TextDecoder()`) | keep the file out of the closure (Plan step 1 already moves the one function needed) | by construction |

The fixes were proven one by one, not yet together. The combined count after all of them is unmeasured.

## Decisions

1. **Static entries, not a rewrite.** `@mionjs/core` and `@mionjs/router` each get a second entry file selected
   by the `scriptc` export condition. The main entries, the helpers people destructure and every public type stay
   as they are for Node and Bun.
2. **Six things get a static twin** (three change a public type, three exist for the strict rule, Plan step 2):
   the types file, the headers class, the error steps, the error classes, `HeadersSubset`,
   the router helpers. Everything else the closure needs is the SAME file for both entries, moved into leaf
   modules where needed.
3. **Packages ship their TypeScript source for native builds**, beside the built JS.
4. **The adapter is its own package**, `@mionjs/platform-scriptc`. Plain `node:http` TypeScript, no scriptc API.
   Its unit tests run on Node.
5. **Two documented commands** build a binary: `mion compile --emit-mode static`, then `scriptc build`. No new
   mion command in this work.
6. **scriptc is not a workspace dependency.** It is installed on demand into its own folder.
7. **The static path is written with zero `any` and zero `unknown`.** The static entries get their own type
   file, so the loose public types (`AnyHandler`, `CallContext<any>`, `ErrData = any`) never load in a native
   build. Lint enforces the words, a dynamic tier check enforces what scriptc compiled.

Reasons are with each plan step. Open questions list what the user may want to change.

## Plan

### 1. Shared files the closure needs (no behaviour change)

Each change keeps Node and Bun output byte for byte. Gate: the existing suites of core, router and every adapter.

- **Leaf module for chains and options**, new `router/lib/chainTable.ts`. Move out of `router/router.ts`: the two
  chain maps (`:85-89`), `routerOptions` (`:96`), `responseDefaults` (`:102`), `buildVersion` (`:104`),
  `platformConfig` and `platformMaxBodySize` (`:100`, `:106`), their getters (`:122-134`), `setPlatformConfig`
  (`:140-152`), `applyMaxBodySizeCap`, `refreshChainBodyLimits`, `mergeResponseDefaults`. `router.ts` imports and
  re-exports them, so its public names do not move. Batch limits reach the leaf through two hooks that
  `router/batches.ts` sets when it loads.
- `router/lib/headers.ts:10` imports `getResponseDefaults` from `router.ts`, which drags the dynamic router into
  every file that needs headers. Import it from the leaf.
- `router/callContext.ts:8`, `:14` import `router.ts` and `batches.ts`. Take the chain lookups from the leaf and
  the batch lookup through a hook (`:117`).
- **Chain type split**, `router/types/remoteMethods.ts:85-101`: new `ChainInfo` (`id`, `path`, `batchId`,
  `batchRouteIds`, `declaredBodySize`, `maxBodySize`, `readsBody`). `MethodsExecutionChain extends ChainInfo` and
  adds `routeIndex`, `methods`. Runtime objects do not change.
- **Type errors under `strict`**: type the two params at `router/dispatch.ts:212-213`.
  `router/lib/remoteMethods.ts` is not in the closure, but fix `:152`, `:159`, `:160` too so the whole router
  passes `noImplicitAny`.
- `router/lib/headers.ts:224-227` `toSingleHeader`: its parameter is `string | number` but the body tests
  `Array.isArray`. Give it the type it handles (`string | number | string[]`), narrow, return a string.
- `core/errors.ts:168-177`, `:181-186`: write `isRpcError`, `isFatalError`, `isAnyError` as one `return` each.
  Same answers.
- **Class serializer registration** moves out of `core/errors.ts:196-212` and `core/headers.ts:45-52` into new
  `core/runtypes/registerMionClasses.ts`, imported for its side effect by `packages/core/index.ts` (whose header
  comment already describes it). The static entry does not import it: a static build refuses class serializers.
- `router/lib/bodyReader.ts:11-17` `requestPayloadTooLarge`: move to `router/lib/dispatchError.ts`, re-export from
  `bodyReader.ts`. The closure must not load `TextDecoder` and `Request` code.
- The shared steps of the static router work already forbid importing `router.ts`. Add `router/dispatch.ts`,
  `router/batches.ts` and `core/runtypes/*` to that rule for every closure file.

### 2. The static entries (findings F1 to F3 of the static router work, and group A)

New files. Twins exist only where a public type must differ.

**`packages/core/index.static.ts`** exports:

- as today's files: `src/constants.ts`, `src/utils.ts`, `src/types/general.types.ts`, `src/types/method.types.ts`;
- types only (`export type *`) from `src/parser.ts`, `src/routerUtils.ts`, `src/runtypes/mionAdapter.ts`,
  `src/runtypes/inputMappers.ts`, `src/types/pureFunctions.types.ts`. Proven needed: router types name
  `RtMarkerPayload` and `DefaultParser` (`router/types/definitions.ts:9`, `router/types/parser.ts:8`);
- `src/static/errors.static.ts` and `src/static/headers.static.ts` in place of `errors.ts` and `headers.ts`.

`core/static/errors.static.ts`, the shape proven in `p/e10.ts` and run inside the closure:

```ts
export class TypedError<ErrType extends string> extends Error {
  public readonly 'mion@isΣrrθr': true = true;
  public readonly type: ErrType;
  #fatal = false;
  constructor({message, originalError, type}: TypedErrorParams<ErrType>) {
    super(message || originalError?.message || '');
    this.type = type;
    if (originalError?.stack) this.stack = originalError.stack;
    Object.setPrototypeOf(this, new.target.prototype);
  }
  get isFatal(): true | undefined {return this.#fatal ? true : undefined}
  static markFatal(e: TypedError<string>): void {e.#fatal = true}
}
export type ErrorData = Record<string, string | number | boolean | null>;
export class RpcError<ErrType extends string, ErrData extends ErrorData> extends TypedError<string> {
  declare readonly type: ErrType;
  public readonly id?: number | string;
  public readonly publicMessage: string;
  public readonly errorData?: ErrData;
  statusCode?: number;
  // same constructor body as core/errors.ts:106-119, no defineProperty
}
export class FatalError<ErrType extends string, ErrData extends ErrorData> extends RpcError<string, ErrorData> {
  declare readonly type: ErrType;
  declare readonly errorData?: ErrData;
  constructor(params: AnyErrorParams<ErrType, ErrData>) {super(params); TypedError.markFatal(this)}
}
export function markFatal<Err extends RpcError<string, ErrorData>>(error: Err): Err {TypedError.markFatal(error); return error}
// no isNativeError: a static caller already holds an Error
```

- Same exports as `errors.ts`: the guards (shared text, one `return`), `setErrorOptions`, `ValidationError`,
  `ValidationErrorData`, and the `TypedParseError` types the static router work adds.
- Differences a native user can see, each pinned by a test and written in the docs:
  - `ErrData` has no default and a bound (`ErrorData`). The probes ran with `unknown` in that slot; the bounded
    form is the strict rule's and is re-run first thing. An error with no data is `RpcError<'x', {}>`.
    Reading `err.errorData.x` without a declared data type is a type
    error at `scriptc build`.
  - `errorData` is `ErrData`, not `Readonly<ErrData>`.
  - `error.name` is `'Error'` for the three classes. It is never on the wire.
  - `isFatal` is an accessor, not an own property. Reads (`core/errors.ts:176`, `router/dispatch.ts:186`) work
    the same.
- Closure code never writes `new FatalError(...)` straight into a wider error slot: bind to a `const`
  first (`router/lib/dispatchError.ts:59-63`, `:70-80`). Under Node this is the same code.
- Slots that hold any mion error are typed `RpcError<string, ErrorData>` in the static types file. The main
  entry keeps `RpcError<string>` (`router/types/context.ts:64`, `:80`, `:112`).

`core/static/headers.static.ts` (F2). Same two type parameters, a field scriptc can lay out (probe `p/hs.ts`:
100% static, `instanceof` holds across instantiations):

```ts
export class HeadersSubset<Required extends string, Optional extends string = never> {
  readonly headers: Record<string, string>;
  declare readonly __names?: [Required, Optional];
  constructor(headers: Record<string, string>) {this.headers = headers}
}
export function trustedHeadersSubset<Required extends string, Optional extends string = never>(
  headers: Record<string, string>
): HeadersSubset<Required, Optional> {return new HeadersSubset<Required, Optional>(headers)}
```

- No marker slot and no check in the constructor: a static build injects nothing there, and the generated caller
  validates headers.
- Seen by a native user: `h.headers.authorization` is typed `string` for every name. The static router work's
  example casts the result of `readHeaders` to the handler's `HeadersSubset<…>`, which keeps working.

**`packages/rpc-router/index.static.ts`** exports:

- types: new `src/static/types.static.ts`, NOT the files under `src/types/` (they hold about 60 `any`, table 7).
  Same names, strict shapes:
  - `Handler`, `HeaderHandler`, `RawMiddlewareHandler` as generic function types with typed parameters and no
    `any` default. No `AnyHandler`.
  - `RouteDef<H>`, `MiddlewareDef<H>`, `HeadersMiddlewareDef<H>`, `RawMiddlewareDef<H>` with `H` required.
  - `CallContext<SharedData extends object = EmptyShared>` with `executionChain: ChainInfo`.
  - `MionRequest` and `MionResponse` with `headers: StaticHeaders`, the one concrete headers class (below).
  - `RouterOptions` without the `Req` parameter; `Routes` as a record of the four definition types.
  - No `RemoteMethod`, `publicMethods.ts`, `mionRouter.ts`: nothing on the static path reads them.
  - `ChainInfo`, `resolvedOptions.ts` and `HttpMethod` are shared files (already free of both words);
- shared values: `src/constants.ts`, `src/lib/dispatchError.ts`, `src/lib/httpMethod.ts`, `src/lib/chainTable.ts`,
  `headersFromRecord` and `assertHeaderSafe` from `src/lib/headers.ts`, the shared steps and the seam of the
  static router work (`src/static/chainSteps.ts`, `src/static/staticRouter.ts`);
- new `src/static/staticEntry.ts`:

```ts
export class StaticMionRouter<O, T> {
  readonly options: Readonly<O>;
  route<H extends Handler>(handler: H, opts?: object, paramsFns?: undefined, returnFns?: undefined,
    paramsId?: string, returnId?: string, isAsyncId?: string, syncId?: string): RouteDef<H> {…}
  query<H …>(…): RouteDef<H> {…}        // isMutation: false
  mutation<H …>(…): RouteDef<H> {…}     // isMutation: true
  middleware<H …>(…): MiddlewareDef<H> {…}
  headersMiddleware<H …>(…): HeadersMiddlewareDef<H> {…}
  rawMiddleware<H …>(handler: H, opts?: RawMiddlewareOptions): RawMiddlewareDef<H> {…}
  initRoutes<R extends Routes>(routes: R, buildVersion?: string): void {…}
}
export function createMionRouter<const O …>(opts?: O): StaticMionRouter<O, …>
export function resolveExecutionChain(path, urlQuery, rawRequest): ChainInfo
export function createContextFromChain(chain: ChainInfo, …): CallContext   // same params as router/callContext.ts:33-42
export function dispatchMaybeSync(context, rawRequest, rawResponse): MionResponse | Promise<MionResponse>
export function dispatchPlatformError(chain, path, urlQuery, method, platformError, reqHeaders, respHeaders, rawRequest, rawResponse)
export function addStartMiddlewares(defs, flag?): void   // records nothing: the generated runner holds the order
export function addEndMiddlewares(defs, flag?): void
export function resetRouter(): void
```

- F1: helpers are **class methods**. They read no `this`, so a destructured helper still works under Node.
  The marker slots are declared, typed `undefined` or `string`: the static emit leaves function slots empty and
  writes id literals into id slots.
- F3: `initRoutes` is a class method. It runs the checks of `initRouter` that still apply
  (`router/router.ts:247-259`: merge options, response defaults, build version, `validateSharedDataFactory`,
  `setErrorOptions`), then the `registerStaticChains(table)` of the static router work, writing `ChainInfo` rows
  into the leaf table. No table set: throw "a native build needs the generated static router".
- `resolveExecutionChain` and `createContextFromChain` are the bodies of `router/callContext.ts:26-76` and
  `:106-134` without the batch branch, built as typed literals with every field set (no `as` cast).
  `pathTransform` is called when set.
- `dispatchMaybeSync` is the table call only. `dispatchPlatformError` is `router/dispatch.ts:75-89`.
- `CallContext` in the static entry has `executionChain: ChainInfo`. That one line is why the context is fully
  static natively (Measured 2 and 5). The main entry keeps `MethodsExecutionChain` (Open question 2).
- **One headers class.** `StaticHeaders` in `src/static/headers.static.ts`: a record-backed class with the
  methods of `MionHeaders` (`router/types/context.ts:96-105`), the logic of `MionHeadersImpl` and
  `RecordResponseHeaders` (`router/lib/headers.ts:21-108`). Request and response both use it. An interface with
  methods is dynamic dispatch natively even with one class behind it (Measured 7). `headersFromRecord` in the
  static entry returns it. The table is a plain `{}` record, not `Object.create(null)`; a test sends the header
  names `__proto__`, `constructor`, `toString` natively and on Node and compares.
- **Typed errors in.** `toRpcError(err: Error)`, `recordUndeclaredError(ctx, key, err: Error)`,
  `getRouterFatalErrorResponse(err: RpcError<string, ErrorData>, headers)` in `src/static/dispatchError.static.ts`.
  Callers narrow a catch binding with `instanceof Error` first; a thrown non-error becomes
  `new Error('non-error thrown')`. The Node file `lib/dispatchError.ts` keeps its loose signatures.
- **Typed errors data.** In `errors.static.ts`, `ErrData` has NO default and is bounded:
  `ErrData extends ErrorData`, with `type ErrorData = Record<string, string | number | boolean | null>` as a
  first cut. `RpcError<string, ErrorData>` is the one slot type for "any mion error". Check under scriptc that a
  declared data interface is accepted where `ErrorData` is expected; if not, slots hold the wire form instead.
  The guards take `Error`, not `any`.
- So the twins grow from three to six: errors, `HeadersSubset`, the helpers, the types file, the headers class,
  the error steps.
  Shared and already clean: `constants.ts`, `lib/httpMethod.ts` (table written as a plain record), `core/utils.ts`,
  `core/constants.ts`, `lib/chainTable.ts`.

**Exceptions: places where a loose type stays.** Each is one line, cast or narrowed on the next line, and listed
in `packages/private-test-native-e2e/dynamic-allow.json`. The gate fails on any site not in that file.

| # | Place | Why it cannot be typed | Scope |
| --- | --- | --- | --- |
| X1 | `catch (e)` bindings in the adapter, the static entry and the shared steps | TypeScript allows only `unknown` or `any` there. The word is not written; the next statement is `e instanceof Error ? e : new Error(…)` | 0 dynamic statements measured (`p/q3.ts`) |
| X2 | The raw request and raw response handed to a raw middleware | the router cannot name `IncomingMessage`. Typed `RawHandle` (an empty exported class the adapter's wrapper extends), never `unknown`. The generated call casts to the member's declared type | 1 dynamic statement per raw member call (`p/q1.ts`, `p/q2.ts`). Only in chains with a raw middleware |
| X3 | The response body: one record holding each member's result | every route has its own result type. Not solved in this work, see Open question 13 | today 10 dynamic statements in the hand-written runner |
| X4 | `this.stack = originalError.stack` in the error class | writing `stack` on an `Error` subclass goes through a dynamic property write | 1 statement. Drop it from the static twin if no typed form is found, and document that `originalError`'s stack is not kept natively |

X2 and X3 belong to generated code and the shared steps, which the static router work owns. This spec names them
because its measurements found them; that work lists its own (the union envelope, the result step).
- Not exported, on purpose: `dispatchRoute`, `getRouteExecutable` and friends, `mionFetchMetadata`,
  `mionSyncRoutes`, batches, `readRequestBody`, `replyFetch`, `getPublicApi`. Using one is a clear type error at
  `scriptc build` ("has no exported member").
- A contract test (Tests) keeps the adapter-facing names equal in both entries.

### 3. The adapter package `packages/platform-scriptc`

Name: `@mionjs/platform-scriptc`, the pattern of the seven `platform-*` packages (`packages/AGENTS.md`).

Files, modelled on `packages/platform-node`:

- `index.ts`, `src/scriptcHttp.ts`, `src/headers.ts`, `src/bodyDecode.ts`, `src/types.ts`, `src/constants.ts`.
- `package.json`: `dependencies` `@mionjs/core` and `@mionjs/router` as `workspace:*`, no dev dependency
  (root level rule), `"engines": {"node": ">=24"}`, the export map of step 4 with `scriptc` and `source` both on
  `./index.ts`, `"scriptc": {"source": true}`, `files` with `.dist`, `index.ts`, `src`.
- `tsconfig.json`, `tsconfig.build.json`, `vite.config.ts`, `vitest.config.ts`: copies of platform-node's
  (project name `platform-scriptc`).
- `README.md`: thin, per the rule in `packages/AGENTS.md`: one line of description, the sibling adapters, the
  website link, license. No options, no commands.

Public API:

```ts
export interface ScriptcHttpOptions {
  port: number;
  /** Bytes a route takes when its own maxBodySize and its types say nothing. */
  maxBodySize: number;
  /** The platform's request ceiling no option can raise; unset by default. */
  maxBodySizeCap?: number;
  /** node:http maxHeaderSize, default 8192. */
  maxHeaderSize: number;
}
export function startScriptcServer(options?: Partial<ScriptcHttpOptions>): Promise<Server>;
export function setScriptcHttpOpts(options?: Partial<ScriptcHttpOptions>): ScriptcHttpOptions;
export function resetScriptcHttpOpts(): void;
export function httpRequestHandler(req: IncomingMessage, res: ServerResponse): void;
```

**Zero `any`, zero `unknown` in the adapter.** What changes against the prototype of Measured 5:

- Request headers: build a `Record<string, string>` from `req.headers` in a typed loop (join array values with
  `', '`), then `headersFromRecord`. No `as any` (`node/headers.ts:12`), and the two record copies go away.
- Response headers: a `StaticHeaders` (router) or `RecordResponseHeaders` (Node) from the router, flushed onto
  the node response in `reply` with `setHeader`. No adapter headers class, so no second implementation.
- `dispatch(rawBody: string, …)`, not `any` (`node/mionHttp.ts:173`).
- The dispatch is an `async` function with `await` in `try` / `catch`; the sync fast path stays as an
  `instanceof Promise` test before it. No `.then(ok).catch(fail)`.
- `parseInt(text ?? '', 10)` for `content-length`, not `Number(…)`.
- The raw handles are a `RawHandle` subclass wrapping the node objects (X2).

The adapter runs against both router entries, so every name it imports must have a signature that fits both.
Where the two differ (headers type, error type), the adapter calls a function the router exports in both entries
and never names the type itself. If that cannot hold for a line, the package gets a two-line `#router` import map
with a `scriptc` branch (probed, Measured 6).

Left out against `startNodeServer` (`node/mionHttp.ts:63-110`), each with its reason:

- `protocol: 'https'` and `options: ServerOptions` (`node/types.ts`): scriptc's `ServerOptions` from `https`
  needs `cert` and `key`, and HTTPS was not tested. v1 is HTTP behind a proxy.
- `asMiddleware` and `handOverToHost` (`node/mionHttp.ts:68`, `:85-89`): the Vite dev host does not exist in a
  binary.

The platform contract, step by step. Left column is what the adapter does, right is the model and what scriptc
needed (all proven in `m/platform-scriptc/src/scriptcHttp.ts`):

| Step | Model | Note for scriptc |
| --- | --- | --- |
| Split `req.url` into path and query, `toHttpMethod(req.method)` | `node/mionHttp.ts:117-121` | same code |
| Request headers: a typed loop over `req.headers` into a `Record<string, string>`, then `headersFromRecord(record, true)` | `node/headers.ts:11-13` | no cast, no layout copy |
| Response headers: a record-backed headers object from the router, seeded with `getResponseDefaults()`, flushed with `setHeader` in `reply` | `node/headers.ts:15-53` | no adapter headers class (Measured 7) |
| `resolveExecutionChain` in a `try`, a throw answers bare and destroys the stream | `node/mionHttp.ts:130-138` | same |
| `maxBodySize = chain.maxBodySize`; a `content-length` above it is refused before a byte is read | `:140-148` | same |
| Refusal: `dispatchPlatformError(chain, …, requestPayloadTooLarge(), …)`, reply, `req.destroy()` | `:151-171` | `await` in `try` / `catch`, the result may be sync |
| Not-found chain (`!chain.readsBody`): dispatch with `''`, no data listener | `:211-214` | same |
| No `content-length` and no `transfer-encoding`: no body, dispatch in a microtask | `:227-233` | no `httpVersionMajor` in scriptc's types: read `req.httpVersion` (`'1.0'`, `'1.1'`) |
| `data`: count bytes, refuse past the limit, else keep the chunk. `end`: decode ONCE as UTF-8 | `:235-249`, `node/bodyDecode.ts:11-22` | `Buffer.concat(chunks, size).toString('utf8')` works |
| `createContextFromChain(…, rawBody, SerializerModes.stringifyJson)`, `dispatchMaybeSync`, answer sync or after `await` | `:173-184` | no `.then().catch()` |
| Reply: status, `JSON.stringify(response.body)`, `content-length` from `Buffer.byteLength`, `content-type`, `end(text)` | `:259-266` | `end(text, 'utf8')` is not declared: pass the text only |
| Fatal path: `getRouterFatalErrorResponse(toRpcError(err), respHeaders)` | `:192-196`, `:253-257` | the catch binding is narrowed to `Error` first (X1) |
| Request stream `'error'`: a `FatalError` `request-connection-error` | `:216-225` | same |
| Response `'error'` listener | `:198-207` | not declared in scriptc's types. Left out: a write to a closed socket does not throw there (scriptc `limitations/server-and-socket-errors.mdx`). Open question 7 |
| Start: `createServer({maxHeaderSize}, handler)`, `server.on('error', reject)`, `listen(port, cb)`, then `setPlatformConfig` | `:78-98` | same |
| Stop: SIGINT and SIGTERM call `server.close(() => process.exit(0))` | `:100-108` | works, takes 1.5 to 1.9 s natively. Open question 6 |

Shared with platform-node or copied:

- Shared through `@mionjs/router`: everything the router exports. Nothing is imported from
  `@mionjs/platform-node` (it loads `https` and the main router entry).
- Copied, about 15 lines: `decodeBody`. A comment names the twin file.
- The adapter imports only names both router entries export, so the same file runs on Node against the main
  entry (unit tests) and natively against the static entry.

### 4. Packaging

**Export maps.** For `@mionjs/core`, `@mionjs/router`, `@mionjs/platform-scriptc`, and the
`@mionjs/run-types/static` entry the static function emit adds:

```json
"scriptc": {"source": true},
"exports": {
  ".": {
    "source": "./index.ts",
    "scriptc": "./index.static.ts",
    "default": {"types": "./.dist/esm/index.d.ts", "default": "./.dist/esm/index.js"}
  }
}
```

- `types` moves inside `default`: with a top level `types` that points at a `.d.ts`, scriptc refuses the
  TypeScript branch (Measured 6). tsc, Node, Bun and every bundler read the nested form the same way.
- Only `.` gets a `scriptc` branch. `@mionjs/core/testing`, `@mionjs/core/middlewares`,
  `@mionjs/router/middlewares` keep today's map: importing one in a native build fails on its blockers, which is
  the honest answer.
- `files` gains the TypeScript the closure needs: `index.static.ts` and `src` (tests are outside `src`). Size
  goes up by the source text. Record the packed size before and after in the PR.
- The published TS uses `.ts` import specifiers and type-only syntax Node strips, so nothing is built for it.
- Inside the workspace no flag is needed: the packages are symlinked and scriptc compiles them as source.

**How a user project resolves `@mionjs/*`:** it installs the published packages. `mion compile` and tsc read the
built JS and `.d.ts` (`default`). `scriptc build` reads the static entries (`scriptc`). No tsconfig `paths`.

**The user's tsconfig.** scriptc reads strictness flags, `paths`, `types`, `verbatimModuleSyntax` from the
nearest `tsconfig.json` (scriptc `limitations/type-checking.mdx`), and `lib` does not change its own library.

- Required: `"strict": true`, `"module": "ESNext"`, `"moduleResolution": "Bundler"`,
  `"allowImportingTsExtensions": true`, `"types": ["node"]`, and `"type": "module"` in `package.json`.
- The compile tsconfig has an `outDir`: `mion compile --emit-mode static` writes the rewritten sources there, and
  scriptc builds from that tree. The generated tree needs a `tsconfig.json` beside it for scriptc; the recipe
  copies the project's.

**Strict flags (the hand-off from the static function emit work).** It measured 57 errors in the `formats` type
entry under the strictest flags. This work measured the wider fact: scriptc checks every loaded source, type-only
ones included, with the USER's flags, and the closure has 62 errors under them (Measured 1).

- Fix: the closure and every file it reaches by type passes the strictest tsconfig of the typed emit tests
  (`packages/devtools/test/helpers/typedEmit.ts:13-37`).
  - core and router closure files: fix in place (`exactOptionalPropertyTypes` on the error fields, the
    `override` modifiers at `router/lib/headers.ts:86`, `:92`, index reads at `:106`, `:134`, `:234`,
    `router/constants.ts:10`).
  - run-types: the static entry and `@mionjs/run-types/formats` must not reach `formats/**/*-pure-fns.ts`,
    `runtypes/entryTuple.ts`, `runtypes/pureFn.ts`, `runtypes/classSerializerRegistry.ts` by type. Move the
    format brand types into leaf type files the `formats` entry re-exports, or fix the 34 lines. Pick per file,
    whichever is smaller.
- A test type checks an entry importing each static entry and `@mionjs/run-types/formats` under those flags.

### 5. Build recipe and DX

```bash
# 1. generate: rewritten sources, typed functions, the static router
mion compile --emit-mode static --tsconfig tsconfig.native.json
# 2. see what would not compile, before building
scriptc coverage dist-native/server.ts --coverage=reached \
  --fail-on blockers --fail-on dynamic --fail-on dynamic-slots
# 3. build
scriptc build dist-native/server.ts -o dist/server --optimization release --no-keep-llvm
```

- The server entry is three lines, like `bench/apps/mion/server-node.ts`: import the adapter, import the routes
  module, `startScriptcServer({port, maxBodySize})`. The promise is not awaited at top level in the docs example
  unless a probe shows top-level `await` compiles (not tested).
- Two commands, documented. No `mion build-native` wrapper in this work: the scriptc flags a user wants
  (`--optimization`, `--target-cpu`, `--strip`, `SCRIPTC_TARGET`) are scriptc's own. Open question 4.
- Flags worth naming in the docs (scriptc `docs/cli.mdx`): `--optimization release` (default) `| dev | speed`,
  `--strip`, `--no-keep-llvm` (else a `.ll` file stays beside the output), `--define process.env.NAME=value`.
  `--static` is refused for a `node:http` program on glibc.
- Output: scriptc writes temp files beside `-o`, so that folder must be writable.
- The three `--fail-on` flags are part of the recipe, not an option (general plan, blocker 6). Check during
  implementation that scriptc takes the flag three times or as one comma list; if neither, run coverage three
  times. A user's own `any` or `unknown` that reaches a route is refused earlier, by `mion compile`.
- A user's cold `unknown` outside any route passes all three flags (Measured 7). The docs say so and point at
  `scriptc coverage --explain-dynamic`.
- Cross builds (scriptc `docs/platforms.mdx`): the compiler builds for its own machine out of the box. Another
  target needs zig, the target's `@scriptc/runtime-<os>-<arch>` pack at the same version, and `SCRIPTC_TARGET`.
  Linux needs glibc 2.34 or later, or musl. Documented as a pointer, not tested here.
- Installing scriptc in a user project: `npm install --save-dev --save-exact scriptc`. It needs Node 24 or later
  to install, its postinstall script to run (pnpm users: `allowBuilds: {scriptc: true}`), and **clang** as linker
  on glibc Linux (gcc fails). About 650 MB per architecture.

**scriptc inside this repo.** Not a root dev dependency:

- 650 MB would land in every clone and every CI job.
- Its postinstall is blocked by `ignoreScripts: true` (`SETUP.md:383`); only `esbuild` is allowed
  (`pnpm-workspace.yaml`, `allowBuilds`).
- 0.4.17 was published 2026-11-26. The 30 day rule (`pnpm-workspace.yaml`, `minimumReleaseAge: 43200`,
  `SETUP.md:382`) refuses it until 2026-12-26.

So: new folder `container/native-e2e/_deps/scriptc/`, outside the workspace globs, with its own `package.json`
(one dependency, `scriptc`, exact version), `.npmrc` and `pnpm-workspace.yaml` (`allowBuilds: {scriptc: true}`,
the same `minimumReleaseAge`, `savePrefix: ''`, a committed lockfile, `frozenLockfile: true`). This is an
exception to "devDependencies live root-level"; write it and its reason into `packages/AGENTS.md`.

- New dev command `pnpm miondevx native setup`: checks `clang --version`, runs `pnpm install` in that folder,
  runs `scriptc --version`, prints the binary path. Registered in `scripts/lib/devx-registry.mjs`.
- New dev command `pnpm miondevx native build <entry> -o <out>`: the three recipe commands for a workspace app.
  Used by the e2e test and later by the benchmark lane.
- Release age: if the pinned version is younger than 30 days on the day this is implemented, add `scriptc@<v>`
  and each `@scriptc/*@<v>` it resolves to that folder's `minimumReleaseAgeExclude`, with a dated comment.
  Otherwise add nothing.
- Upgrade policy: one exact version in that one manifest. A bump is its own PR that runs the native lane.

### 6. End-to-end proof: the bench app as a binary

- New `bench/apps/mion/server-scriptc.ts` (import `@mionjs/platform-scriptc`, `./routes.ts`, `./config.ts`) and
  `bench/apps/mion/tsconfig.native.json` (the app tsconfig, `bench/apps/mion/tsconfig.json`, with an `outDir` and
  without `noEmit`). Output name: `dist/server-scriptc`, the name the benchmark lane work assumes.
  The routes are `hello`, `updateUser`, `updateSimpleUser` (`bench/apps/mion/routes.ts`), whose models hold
  `Date` fields and a literal union `role` (`bench/shared/models.ts:21`, `:69`, `:74-76`).
- The comparison test lives in a new private package `packages/private-test-native-e2e` (the router's test tree
  must not import an adapter, `packages/rpc-router/AGENTS.md`). File `test/nativeParity.test.ts`:
  1. `mion compile --emit-mode static` of the bench app into a temp folder, once;
  2. start the **Node reference**: the same static tree run by Node with `@mionjs/platform-scriptc`;
  3. start the **Node lane twin**: `server-node.ts` built in `both` mode, as the benchmark runs it;
  4. build and start the binary;
  5. send one corpus to all three through real sockets, compare status, the header set
     (`content-type`, `content-length`, `server`, `x-rpc-error`) and the body **as bytes**.
- Corpus, bodies built with `bench/shared/payloads.mjs` (`buildSimpleUser`, `buildUser`, `mionBody`):

| Request | Binary against both Node servers |
| --- | --- |
| `GET /hello` | equal |
| valid `updateSimpleUser`, valid `updateUser`, as object body and as bare array body | equal, after masking the three `Date` values the handlers set to "now" (`bench/apps/mion/handlers.ts`) |
| a non-ASCII name (multi-byte UTF-8, an emoji) | equal |
| wrong literal: `role: "not-a-role"` | equal: `validation-error`. The native parse does not check literals |
| bad date: `lastUpdate: "not-a-date"` | equal: `validation-error` |
| unknown key in the user | equal |
| wrong layout: `id: "not-a-number"`, a missing tuple slot | **asserted difference.** Binary: `typed-parse-error` with `errorData.parseError` holding a `$` path, status 422, `x-rpc-error: typed-parse-error`. Node: `validation-error`. Same status, same `@thrownErrors` key. The test asserts both sides exactly |
| params not an array, `null` params, `{}` | equal |
| broken JSON, a JSON number as body | equal: `parsing-json-request-error`, `invalid-request-body` |
| unknown route | equal: 404, `route-not-found` under `mion@notFound` |
| oversize by `content-length`, oversize sent chunked | equal: `request-payload-too-large` under `mion@platformError`, connection closed |
| a body just under the limit | equal |

- The two Node servers must be equal to each other on every row. That proves the adapter and the static router
  on Node, so a native-only difference points at scriptc.
- Engine error text never reaches the wire in these rows (mion uses fixed texts). A row that would carry one is
  a bug in the corpus.
- **Skipped without scriptc.** The file reads `MION_SCRIPTC_BIN` (the variable the opt-in scriptc tests of the
  static emit and static router work use). Unset: `describe.skip` with the reason printed, steps 2 and 3 still
  run as a Node-only parity test so `pnpm test` covers the adapter contract. Add the variable to the `REGISTRY`
  in `scripts/lib/env.mjs` (scope `dev`), `.env.sample` and `.agents/docs/env-vars.md` if the earlier work has
  not. Ports come from `MION_TEST_PORT` plus an offset.
- Informational output, never asserted: binary size, time to first 200, RSS at rest (after 100 ms), RSS after
  the corpus, thread count, read from `/proc/<pid>/status`. Printed as one table and written to
  `packages/private-test-native-e2e/.native-report.json` (git-ignored) for the PR text.
- Shutdown: send SIGTERM, wait up to 5 s for exit, assert exit code 0.

### 7. Regression gate

- **Coverage fixture**, `packages/private-test-native-e2e/fixtures/closure.ts`: imports every name of the two
  static entries and the adapter and uses each once (like `n/n1.ts` and `n/s1.ts`). The native lane runs
  `scriptc coverage fixtures/closure.ts` with `--fail-on blockers`, `--fail-on dynamic` and
  `--fail-on dynamic-slots`. The bench build of step 6 runs the same three before `scriptc build`.
- **Dynamic tier check.** The flags pass with dynamic statements left (Measured 7). So a script
  (`scripts/native/check-dynamic.mjs`, run by `miondevx native build` and the lane) runs
  `scriptc coverage --explain-dynamic`, keeps the lines that point at a source file and line, and fails on any
  site missing from `dynamic-allow.json` (the Exceptions table, as `file`, `cause`, `exception id`). It also fails
  on an allow entry that no longer appears, so the list only shrinks. Checked conversions are compared the same
  way: only typed `JSON.parse` targets and the listed casts may appear.
- **Lint, always in `pnpm run lint`.** `eslint.config.js:54` turns `@typescript-eslint/no-explicit-any` off for
  the repo. Add a block for the static path globs (`packages/core/index.static.ts`, `packages/core/src/static/**`,
  `packages/rpc-router/index.static.ts`, `packages/rpc-router/src/static/**`, `packages/rpc-router/src/lib/chainTable.ts`,
  `packages/platform-scriptc/**`, `packages/private-test-native-e2e/fixtures/**`):
  - `@typescript-eslint/no-explicit-any: error`;
  - `no-restricted-syntax` on `TSUnknownKeyword` and `TSAnyKeyword`, message naming this rule;
  - `@typescript-eslint/no-unsafe-assignment`, `no-unsafe-call`, `no-unsafe-member-access`, `no-unsafe-return`,
    `no-unsafe-argument: error` (an `any` that comes from a library type);
  - no `eslint-disable` for these rules in those globs (a contract test counts them: zero).
- **tsc.** Those files are type checked with `strict` plus `noUncheckedIndexedAccess`,
  `exactOptionalPropertyTypes`, `noImplicitOverride` (the strictest set, step 4). `strict` brings `noImplicitAny`
  and `useUnknownInCatchVariables`.
- **Node-side guards, always in `pnpm test`** (no scriptc needed), in `packages/devtools/test/repo-contracts.test.ts`:
  - the import closure of each static entry (walked with the TypeScript parser) holds none of:
    `router/router.ts`, `router/dispatch.ts`, `router/batches.ts`, `router/lib/reflection.ts`,
    `router/lib/remoteMethods.ts`, `core/routerUtils.ts`, `core/runtypes/*` as a value import, any value import
    from `@mionjs/run-types` other than its `static` entry;
  - no closure file calls `Object.defineProperty`, `Object.assign(Object.create(`, `Object.create(null)`, or
    reads `Error.isError`;
  - no closure file holds the type keyword `any` or `unknown` (walked with the TypeScript parser, so a shared
    file outside the lint globs is covered too), and no closure type names an interface with methods as a field;
  - every `@mionjs/*` package with a `scriptc` export branch has `"scriptc": {"source": true}`, no top level
    `types` key in that map entry, and ships the branch's file in `files`.
- **CI lane.** New label `native-e2e` in `.github/workflows/pr-heavy.yml`, written like its `bench` job (label
  check plus the content gate). New lane row in `scripts/ci/lanes.mjs` with paths `packages/core/`,
  `packages/rpc-router/`, `packages/platform-scriptc/`, `packages/private-test-native-e2e/`,
  `packages/run-types/src/static/`, `container/native-e2e/`, `container/mion-bench/apps/mion/`,
  `container/mion-bench/shared/`, `version.json` and the Go tree. Steps: restore the Go binaries, install clang
  (`apt-get install -y --no-install-recommends clang`), restore or install the scriptc folder
  (`actions/cache`, key = hash of `container/native-e2e/_deps/scriptc/pnpm-lock.yaml` + runner OS and arch),
  `pnpm miondevx native setup`, export `MION_SCRIPTC_BIN`, run the coverage gate, run
  `packages/private-test-native-e2e`. Runner: `ubuntu-latest` x64.
- Add the label to `.agents/docs/pr-ready.md` ("Labels"): for `packages/core`, `packages/rpc-router`,
  `packages/platform-scriptc`, or a scriptc version bump.
- Also run the lane in `release-gate.yml` so a release cannot ship a closure scriptc refuses.

### 8. Wiring a new package

- `tsconfig.json:43-46`: a reference to `packages/platform-scriptc/tsconfig.build.json`.
- `vitest.config.ts:51`: the two new vitest configs. `scripts/core/test-batches.mjs:39`: `platform-scriptc` in
  the `mion-platforms` batch, the private package in its own batch (it spawns servers).
- `package.json:51`, `:72`: both package names in the eslint and lint-staged globs.
- `website.config.json:15-19`: the adapter row.
- `packages/devtools/test/publish-order.test.ts:138`: router before `@mionjs/platform-scriptc`.
  `packages/devtools/test/test-batch-contracts.test.ts:113`: the new project names.
- `packages/AGENTS.md`: the adapter in the `platform-*` list, the private package, the dev dependency exception.
- `container/pre-publish-e2e/mion-consumer/src/tests/packaged-sources.spec.ts`: packed packages hold the static
  entry files (label `pre-publish-e2e` on the PR, it changes export maps).
- `pnpm run check:tree` must stay clean: the private package depends on router, core, both adapters; nothing
  depends on it.

### 9. Phasing

Each step is its own reviewable change, tests with it.

1. Shared refactors of step 1. Gate: existing suites unchanged.
2. Static entries (step 2) with the twin parity tests and the Node-side closure guard.
3. Export maps and shipped source (step 4), the strict flag fixes. Label `pre-publish-e2e`.
4. The adapter package (step 3) with its Node unit tests. Needs nothing from scriptc.
5. `container/native-e2e`, the two `miondevx native` commands, the coverage fixture, the CI lane.
6. The bench entry and the parity test (step 6). Needs the generated static router.
7. Docs.

Steps 1 to 5 need neither blocker and can start now. Step 6 is what the `blocked` status is about.

## Tests

### Core (`packages/core/test/`)

- `static/errors.static.spec.ts`: one table of cases run over BOTH `errors.ts` and `errors.static.ts`, asserting
  equal results: `JSON.stringify` of each class with and without `errorData`, `statusCode`, `id`,
  `originalError`; `instanceof` up the chain; the brand; `isRpcError`, `isFatalError`, `isAnyError` on instances,
  wire copies, `null`, a native `Error`; `markFatal`; `message` and `stack` taken from `originalError`;
  `Object.keys`. Plus the listed differences, each asserted for the static twin: `name === 'Error'`, `isFatal`
  not an own key.
- `static/headers.static.spec.ts`: same idea for `HeadersSubset` and `trustedHeadersSubset`.
- `types/`: a type test per listed difference (`ErrData` default, `errorData` not readonly, header value type).
- `registerMionClasses`: importing `@mionjs/core` still registers the four classes (the existing decoder suites
  cover it; add one direct assert).

### Router (`packages/rpc-router/test/`)

- `lib/chainTable.spec.ts`: body size cap and refresh on dynamic and static rows, the batch hooks unset.
- `static/staticEntry.spec.ts`, run with vitest `resolve.conditions: ['scriptc', 'source']` so `@mionjs/router`
  and `@mionjs/core` resolve to the static entries on Node:
  - destructured `route`, `middleware`, `initRoutes` work; each helper returns the same definition object as the
    main helper for the same input (compare with `router/lib/handlers.ts:29-98`);
  - `initRoutes` without a table throws; with a hand table it registers `ChainInfo` rows, `resolveExecutionChain`
    finds a route and falls to the not-found chain, `basePath` and `suffix` paths, `pathTransform`;
  - `createContextFromChain` returns the same field set and values as the main one for the same input;
  - `dispatchPlatformError` records under `mion@platformError` and runs the table;
  - `resetRouter` clears everything.
- Entry contract test: the adapter-facing names (`resolveExecutionChain`, `createContextFromChain`,
  `dispatchMaybeSync`, `dispatchPlatformError`, `getRouterFatalErrorResponse`, `toRpcError`, `setPlatformConfig`,
  `getResponseDefaults`, `requestPayloadTooLarge`, `toHttpMethod`, `headersFromRecord`) are exported by both
  entries with assignable signatures (a type test).
- The existing suites pass untouched after step 1.

### Adapter (`packages/platform-scriptc/test/`), all on Node

Copies of the platform-node suites that apply, against `startScriptcServer`: `mionHttp.spec.ts`,
`bodyDecode.spec.ts`, `headers.spec.ts`, `responseHeaders.spec.ts`, `syncReply.spec.ts`, `security.spec.ts`.
They run against the main router entry with ordinary routes, so they need no static build. Must cover: 413 by
`content-length` and mid-stream, the stream destroyed after a refusal, a not-found chain never reading the body,
a request with no length headers, a multi-chunk body that splits a UTF-8 character, a throwing `pathTransform`,
`maxBodySize` and `maxBodySizeCap` reaching `setPlatformConfig`, SIGTERM closing the server (spawned child).

### Packaging

- `repo-contracts.test.ts` guards of Plan step 7.
- A type test: an entry importing both static entries, `@mionjs/platform-scriptc`, `@mionjs/run-types/static`
  and `@mionjs/run-types/formats` passes `strictestTypeCheck` (`typedEmit.ts:42`).
- Pre-publish consumer lane: the packed tarballs resolve under Node (`default`) and hold the static files.

### Native (needs `MION_SCRIPTC_BIN`)

- The coverage fixture gate and `nativeParity.test.ts` of Plan steps 6 and 7.
- Negative control, once, written in the PR: add `Object.defineProperty(this, 'x', {})` to
  `errors.static.ts` and see both the Node-side guard and the coverage gate fail.
- Strict rule controls, each seen failing once and kept as a test of the checker script over a small fixture:
  - a param typed `unknown` in a closure file: lint fails, the closure guard fails;
  - a cold `Record<string, unknown>` in the fixture: the three flags pass, the dynamic tier check fails;
  - a hot loop over an `any` value: `--fail-on dynamic` fails;
  - a new dynamic site not in `dynamic-allow.json` fails; a stale allow entry fails.
- One test per exception X1 to X4: the site exists, is the listed kind, and the next statement narrows or casts.
- The bench build fails when `bench/shared/models.ts` gets a field typed `unknown` (build error from
  `mion compile`, asserted by its code).

## Docs

Website words to avoid: "lane", "honest", "pin", "carry", "land" (`.agents/docs/website-writing.md`).

- New page `container/website/content/01.rpc/06.platforms/08.native-binary.md`, title "Native Binary (scriptc)".
  It is a new job no page covers (`container/website/AGENTS.md:51-58`): the other adapters each have their page
  in that folder (`01.node-js.md` to `07.uwebsockets.md`). Sections:
  - "Installing": the adapter, scriptc, clang, Node 24, the pnpm `allowBuilds` line, the size;
  - "Building the Binary": the tsconfig and the three commands, from a compiled example under
    `packages/private-examples/src/scriptc/` (`<code-import>`, root `typecheck` covers it);
  - "Adapter Options": the options table;
  - "What Differs From Node": no HTTPS, no dev host, the error class differences of Plan step 2, the header
    value type, `typed-parse-error` (link to the error handling page), what the static router refuses (link),
    shutdown time, strings are UTF-8 natively, memory is reference counted, error text of the engine differs;
  - "Experimental": scriptc is pre 1.0, which version mion is tested with (read from
    `container/native-e2e/_deps/scriptc/package.json` by the docs build, not typed on the page).
- `container/website/content/01.rpc/01.introduction/03.manual-install.md`: existing list of adapters, one row.
- `container/website/content/01.rpc/02.server/05.error-handling.md`: existing section on `RpcError`: two
  sentences on the native differences, linking to the new page.
- `packages/platform-scriptc/README.md` (thin).
- `SETUP.md`: the `miondevx native` commands, clang, the separate install folder and why it is outside the
  workspace (near `:382-392`).
- `.agents/docs/pr-ready.md`: the `native-e2e` label. `.agents/docs/env-vars.md`: `MION_SCRIPTC_BIN` if missing.
- `.agents/docs/architecture.md`, "Request pipeline": two lines: the static entries, and the rule that a closure
  file never imports the dynamic router.
- `packages/rpc-router/AGENTS.md` and `packages/AGENTS.md`: the closure rule, the twin rule (a change to
  `errors.ts`, `headers.ts` or a route helper is mirrored in its static twin, the parity spec fails otherwise),
  the dev dependency exception. Keep each under its size limit (compact-agent-docs skill).
- `docs/scriptc-native-compile-plan.md`: blocker 7 answered (the export map, shipped source); correct the line
  "`Object.defineProperty` and `Object.setPrototypeOf` on `Error` subclasses work" with Measured 4; mark item 5.

Could go stale once this merges: the general plan's "Packaging" paragraph and its claim about
`Object.defineProperty`, the header comment of `packages/core/index.ts` about where classes register, the
`packages/AGENTS.md` line "devDependencies live root-level, never per package. THREE exceptions".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Not a candidate for a new lane. This work adds no parser, codec or generated code. The oracle that fits (same
request, static against dynamic) is the fuzz lane of the static router work; once the adapter exists, that lane's
socket sample can send through `@mionjs/platform-scriptc` on Node too. A native fuzz run would need scriptc on
every fuzz runner and a rebuild per shape (seconds each): not worth it before scriptc is stable.

## Risks

- **scriptc is experimental and pre 1.0.** Found in one day of probes: a segfault at start from code that passed
  coverage at 100% (Measured 4), an internal compiler error after a clean coverage report (Measured 2), and a
  coverage report cut off by type errors. "Coverage passes" is not "the binary runs": the parity test is the gate.
- **Twins can drift.** Three files exist twice. The parity specs and the closure guard are the only defence.
- **Types differ between tsc and scriptc** for the three twins (`ErrData` default, header value type,
  `executionChain`). A program can pass `mion compile` and fail `scriptc build` with a type error. It fails at
  build time with a file and line, never at run time.
- **Behaviour differences from Node** that scriptc documents and that can reach a mion app: strings are UTF-8
  (lone surrogates), memory is reference counted (a cycle is not freed), `localeCompare` and `Intl` are partial,
  record copies where a value changes type (SC6001), key order notes (SC6014), engine error text.
  The parity corpus covers what mion itself does; user handlers are the user's to check with `scriptc coverage`.
- **The dynamic tier check can be noisy.** scriptc reports helper functions of its own beside source sites.
  The check reads only lines with a source file and line. A scriptc bump can rename causes; the allow list is
  reviewed in the bump PR.
- **The strict types are narrower than Node's.** A handler that compiles for Node can fail the static build on
  `CallContext`, `RpcError` data or header types. It fails at build time with a file and line.
- **Version drift.** One exact pin, bumped only by a PR that runs the native lane. A scriptc release can turn a
  refused shape into an accepted one: the static router work's guard tests say when the twins can be dropped.
- **650 MB and clang** on the CI runner: cached, but the first run of a new pin downloads it all.

## Open questions

Each has a recommended answer. The plan follows the recommendation.

1. **Twins or one shared error file?** One file would need public type changes for everyone (`ErrData` default
   `unknown`, no `Readonly`, `isFatal` as accessor, no hidden `name`) and a new major version.
   Recommended: twins now. Revisit when scriptc accepts generic class chains, or at the next major.
2. **`CallContext.executionChain` type.** Recommended: the static entry declares `ChainInfo`, the main entry
   keeps `MethodsExecutionChain`. Alternative: change the public type to `ChainInfo` for everyone (one
   declaration, but `ctx.executionChain.methods` stops type checking for Node users).
3. **`error.name` natively.** `'Error'` for the three classes. Recommended: accept and document. Report the
   segfault upstream with `p/e9.ts`; when fixed, set the name through the `hide(object, key, value)` helper.
4. **A one-command wrapper (`mion build-native`)?** Recommended: no, document two commands, keep
   `pnpm miondevx native build` for this repo. Add a wrapper when the flag set has settled.
5. **Where scriptc is installed in this repo.** Recommended: its own folder outside the workspace
   (`container/native-e2e/_deps/scriptc/`). Alternative: a root dev dependency plus `allowBuilds`, simpler but
   650 MB for every contributor and job.
6. **Shutdown takes 1.5 to 1.9 s natively.** Not explained. Recommended: keep `server.close` then
   `process.exit(0)`, test with a 5 s bound, and try `server.closeAllConnections()` first during implementation
   (check it is declared in scriptc's types). The benchmark harness kills without waiting, so it is not blocked.
7. **No response `'error'` listener.** Recommended: leave it out and add a test that a client closing mid-reply
   does not end the process (run in the native lane).
8. **HTTPS.** Recommended: out of v1. A reverse proxy ends TLS.
9. **Release age.** 0.4.17 is allowed from 2026-12-26. Recommended: if implemented earlier, add the dated
   exclude entries in the scriptc folder's own policy file only, never in the root one.
10. **Strictest flags for user projects.** Recommended: fix the closure so any flag set works (Plan step 4). If
    the run-types part proves large, ship with `strict` documented as the supported set and keep the test red
    behind a todo-free skip list of files, each with its count.
11. **Assumptions about the generated router**, taken from the static router work's plan, to re-check when it
    merges: the table shape (`buildVersion`, `run`, `chains` with `id`, `path`, `readsBody`,
    `declaredBodySize`, `members`), that generated files import only from `@mionjs/router` by package name,
    that the routes module ends with the three appended lines, that `mionFetchMetadata`, `mionSyncRoutes` and
    batches are refused at build time. If its helpers import a name the static entry does not export, add the
    export here, never a second copy.
12. **Top-level `await` in the server entry** was not tested under scriptc. Recommended: test it first; if it
    is refused, the entry calls an `async function main()` and the docs example shows that.
13. **The response body under the strict rule (X3).** Today one `Record<string, any>` holds every member's
    result (`router/types/context.ts:111`) and the adapter stringifies it once. Natively that is a dynamic record.
    Recommended: the generated runner of each chain builds a typed body for that chain and stringifies it there
    with its exact type; the response carries the finished text, and the adapter writes it. It belongs to the
    static router work (its result step takes `unknown` today). Until it lands, X3 stays on the allow list.
14. **How strict is the dynamic tier check?** Recommended: fail on any site outside the allow list, as planned.
    If scriptc reports internal helper sites that no source change removes, allow them by cause name, each with
    a comment, never by a count.
15. **`ErrData` bound** (`Record<string, string | number | boolean | null>`). It may be too narrow for nested
    error data. Recommended: start narrow, widen to a recursive JSON type only if scriptc lays it out statically.

## Out of scope

- The benchmark lane: lane row, image changes, memory and startup charts.
- The `Int32` mapping.
- Bun precompiled binaries, a uWebSockets native build.
- Making the dynamic router compile: groups F, G, H of the blocker table stay. A static build never loads them.
- Batches, `mionFetchMetadata`, `mionSyncRoutes`, the `compact` and `mutate` parsers in a native build.
- HTTPS, HTTP/2, the Vite dev host (`asMiddleware`).
- Cross-compiled and macOS or Windows binaries in CI. Linux x64 only.
- A `mion build-native` command.
- Removing the per-request header copies, any speed work.
- Fixing scriptc. Bugs are reported upstream with the probe files.

## Done when

- `@mionjs/core` and `@mionjs/router` have static entries selected by the `scriptc` export condition, with twins
  only for the types file, the headers class, the error steps, the error classes, `HeadersSubset` and the router helpers, and the
  parity specs prove each twin equal to its original except for the listed, tested differences.
- The shared refactors are in, and every existing suite of core, router and the adapters passes unchanged.
- `@mionjs/platform-scriptc` exists with the API above, a thin README, and its unit suites green on Node.
- The export maps ship TypeScript for scriptc, Node and bundlers resolve as before, and the pre-publish consumer
  lane is green.
- The closure and its type imports pass the strictest type check, or Open question 10's fallback is written
  down with counts.
- `pnpm miondevx native setup` installs the pinned scriptc outside the workspace; `pnpm miondevx native build`
  builds `bench/apps/mion/server-scriptc.ts` into `dist/server-scriptc`.
- `scriptc coverage` passes on the closure fixture and on the bench entry with `--fail-on blockers`,
  `--fail-on dynamic` and `--fail-on dynamic-slots`, and the dynamic tier check passes with only the listed
  exceptions.
- The static entries, the adapter and the fixture hold no `any` and no `unknown`, enforced by the lint block, the
  closure guard and the strictest tsc flags; each exception X1 to X4 has its test, or is gone.
- With `MION_SCRIPTC_BIN` set, the binary answers every corpus row like both Node servers, byte for byte, and the
  wrong-layout rows match their asserted `typed-parse-error` answers. Without it, the Node-only half runs and
  `pnpm test` is green.
- The memory, startup and size table is printed and pasted in the PR text.
- The `native-e2e` label runs the lane, with the scriptc folder cached, and the release gate runs it too.
- The Node-side closure guards are in `repo-contracts.test.ts` and the negative control was seen failing.
- Docs listed above are updated, including the corrected line in the general plan.
- `pnpm test`, `pnpm run lint`, `pnpm run check:tree`, `pnpm run check:builds` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
