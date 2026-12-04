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
- **The generated static router.** `<genDir>/router/bodies.generated.ts` and `calls.generated.ts`. In the router
  package: the shared error texts `router/lib/chainErrors.ts`, the strict types `router/static/types.static.ts`
  (`CallContext`, `MionRequest`, `MionResponse`, `RawHandle`, `ErrorWire`, `ThrownErrorsWire`), the typed steps
  `router/static/chainSteps.ts`, the typed error step `router/static/dispatchError.static.ts`, the seam
  `router/static/staticRouter.ts` (`setStaticRouter`, `getStaticRouter`, `StaticRouter`, `StaticChain`,
  `StaticRun`), `dispatchMaybeSync` calling the generated runner when a table is set, `responseText(response)`
  in every adapter, the error type `typed-parse-error`, the three lines appended to the `initRoutes` module.

That second work hands three fixes to this one (its findings on the helper shapes: class methods, `HeadersSubset`,
the `initRoutes` shorthand), and one requirement on the error data type. They are Plan step 2 here.

**Strict rule** (general plan, "The strict rule"): a static build is fully typed across the whole program. No
`any` and no `unknown` in user types that reach a route, in mion's runtime on the static path (the two static
entries, the adapter), or in generated files. A written one is a build error. A type the wire printer cannot
spell is a build error too, never an `unknown` fallback. No escape hatch is designed now.

**The gate**, the same everywhere in the native work: `scriptc coverage <entry> --tier static-only --fail-on
blockers` exits 0 AND the report has no `in dynamic tier` line (count 0). `--fail-on dynamic` and `--fail-on
dynamic-slots` are not used: they do not prove the rule (Measured 7). There is no allow list: the count is 0.

**Named exceptions**, the same two in every part of the native work, ACCEPTED by the user:

- **E1**: `JSON.parse(s) as <type>`. TypeScript types that one call result `any`. The word is never written.
  scriptc reports a checked conversion, 0 dynamic statements.
- **X1**: `catch (e)` bindings. No annotation, narrowed with `instanceof Error` in the same statement. 0 dynamic
  statements.

Nothing else is an exception (Plan step 2, "No other exception").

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
`.../try/pkg/` (packaging probes), `.../try/fin/` (the error classes under the gate). Scratch only, they may be
gone. Sources were reached through tsconfig `paths`,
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
| I | Helper shapes: a handler passed through a generic helper held as a value | 1 + uses | `e3.ts:8` (`mion.route(hello)` where `hello` returns an anonymous object). The static router work found the same: a class method keeps the handler type |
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

Each line was built and run natively and under Node, same output (`p/z1.ts`, `p/z2.ts`, `n/n1.ts`). "Fine" means
it compiles and answers the same. Some still count in the dynamic tier under the gate: Measured 7 lists those.

- `crypto.randomUUID()`, `btoa`, `atob`, `process.env` (`core/utils.ts:10-14`, `:17-22`, `:27-29`, `:41-43`).
- `Object.freeze` on an array and on a record (`router/dispatch.ts:283-284`, `router/callContext.ts:78`).
- `Object.create(null)` tables and `Object.assign(Object.create(null), {...})`
  (`router/lib/headers.ts:233`, `router/lib/httpMethod.ts:11-22`).
- `for...in`, `Object.hasOwn`, a `WeakMap` keyed by objects, `fn.constructor?.name === 'AsyncFunction'`.
- A `RangeError` from deep recursion is thrown and caught natively (`router/dispatch.ts:328-330`).
- `Object.setPrototypeOf(this, new.target.prototype)` in an `Error` subclass runs right, but it is not static
  (Measured 4).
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
| the chain with **no** `defineProperty`, a `#fatal` private field and a `get isFatal()` | 100% static in the default tier, output equal to Node on every line (`p/e10.ts`): wire JSON, `instanceof` up the chain, brand, `isFatal`, thrown and caught, `originalError` stack |
| that chain under the gate (`fin/a1.ts`) | passes `--tier static-only`, but **3 statements in the dynamic tier**: `this.stack = originalError.stack` is a dynamic property write, and so is a later read of `.stack` |
| the same without the `stack` write, still with `Object.setPrototypeOf(this, new.target.prototype)` (`fin/a2.ts`) | **2 statements in the dynamic tier**: once a prototype is replaced, `instanceof` on a caught value and class property reads go through the dynamic tier |
| no `stack` write and no `setPrototypeOf` (`fin/a3.ts`) | 57 of 57 static, **0 dynamic**. Output equal to Node: `instanceof` up the chain still holds, natively and under Node (real classes, no downlevel) |
| `RpcError<'x', {userId: number}>` passed where `RpcError<string, ErrorData>` is expected (`fin/b1.ts`) | refused (SC1090): two instantiations of a generic class are two native classes |
| the same value passed where a base class with NO type parameters is expected (`fin/b2.ts`, `fin/lib2.ts`) | static. The whole design of Plan step 2 in one file: 60 of 60 static, 0 dynamic, output equal to Node, binary 590,704 bytes |
| `e instanceof RpcError` on a value typed `Error` that holds another instantiation, or a `FatalError` (`fin/b3.ts`) | true natively, as under Node. 0 dynamic |
| an error data interface holding `typeErrors` with the real path and format detail shapes, stringified (`fin/c1.ts`) | static, 0 dynamic, same text as Node |
| a type guard with two statements called on a catch binding | refused (SC1090). `core/errors.ts:168-171`. One `return` compiles |
| `X.prototype.name = '…'` on a generic class | refused. So `error.name` stays `'Error'` natively |
| `readonly name: 'Error' = 'Error'` in the base class (`dec/n1.ts`, `raw/n4.ts`) | compiles, same output natively and on Node. But `name` becomes an own enumerable property: `JSON.stringify(error)` writes `"name":"Error"` |
| `declare readonly name: 'Error'` in the base class (`raw/n5.ts`) | compiles, same output, the literal type holds, and `JSON.stringify(error)` does not change |
| the whole chain of `fin/lib2.ts` with `declare readonly name: 'Error'` added to `TypedError` (`raw/nb2.ts`) | 62 of 62 static, **0 dynamic**, output equal to Node, `@thrownErrors` bytes unchanged |

### 5. The patched native closure runs

`m/` is a copy of core and router with the fixes of Plan steps 1 to 3 applied by hand, plus a hand-written adapter
(`m/platform-scriptc/src/scriptcHttp.ts`) and a hand-written table in place of the generated router (`n/s1.ts`).

| Check | Result |
| --- | --- |
| `scriptc coverage n/s1.ts` (default tier, before the strict rule) | **420 of 420 statements static (100%), 0 blockers, 0 dynamic slots**, 23 statements in the dynamic tier. Under the gate those 23 must go: Measured 7 |
| Still reported | 2 copies per request (SC6001): the request header record changes type at `router/lib/headers.ts:229` and at the adapter's `headersFromRecord` call |
| Build | binary 1,859,248 bytes |
| Requests through a real socket | valid body 200, thrown `RpcError` with its status, broken JSON 422, unknown path 404 with `x-rpc-error: route-not-found`, oversize by `content-length` and by chunked size both refused, UTF-8 body round trip, `server: mionjs`, `content-type`, `content-length` all right |
| Memory | RSS 3.3 MB at rest, 3.7 MB after 310 requests, 1 thread |
| Shutdown | SIGTERM and SIGINT with `server.close(() => process.exit(0))`: the process exits after **1.5 to 1.9 s** |

What was NOT run: the real generated router files (they do not exist yet), a build of the bench app's real
`User` types, HTTPS, the `mion compile` step, the published packages, and this closure under the gate with every
typed form of Measured 7 applied together.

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

**Why the gate is `--tier static-only` plus a dynamic tier count of 0, and not the `--fail-on dynamic` flags.**
Measured:

| Program | `blockers` | `dynamic` | `dynamic-slots` | Report says |
| --- | --- | --- | --- | --- |
| the patched closure (`n/s1.ts`) | pass | pass | pass | 23 statements in the dynamic tier, 7 checked conversions |
| `p/dy1.ts`: a hot loop over an `any` param, an `unknown` param, a `Record<string, unknown>` | pass | **fail** | pass | 3 statements in the dynamic tier |

- `--fail-on dynamic` fails only on SC6101: functions that use untyped values AND likely run often (scriptc
  `--help` and `docs/coverage.mdx`). A cold `unknown` passes.
- `--fail-on dynamic-slots` fails on SC6104 only. An `unknown` param or record value is not such a slot.
- `--fail-on type-claims` cannot be used: every typed `JSON.parse(x) as T` is a "claim" and fails it.
- The line `in dynamic tier N` and the list of `--explain-dynamic` are report only. No flag fails on them.
- `--tier static-only` turns every fall to the dynamic tier into a blocker. A statement on a runtime-typed value
  still passes it and is only counted, so the count must be read too.

So the gate has three parts: `--tier static-only --fail-on blockers`, a script that fails when the report has an
`in dynamic tier` line, and a lint ban on the words `any` and `unknown` (Plan step 7).

**Written `any` / `unknown` in files the closure loads** (word count outside comments, a few are string hits):
about 81 `any` and 33 `unknown` in 14 files.

| File | `any` | `unknown` | What they are |
| --- | --- | --- | --- |
| `router/types/handlers.ts` | 23 | 0 | handler shapes: `Handler`, `AnyHandler`, defaults |
| `core/types/general.types.ts` | 10 | 1 | `AnyFn`, `AnyObject`, `AnyClass`, `MionTypeFn` |
| `router/types/publicMethods.ts` | 14 | 8 | client facing method types |
| `router/types/mionRouter.ts` | 2 | 9 | the helper types |
| `router/types/definitions.ts` | 6 | 0 | `H extends Handler = any` defaults (`:25`, `:40`, `:55`, `:69`, `:78`, `:79`) |
| `router/types/remoteMethods.ts` | 6 | 0 | `methodCaller: (...args: any[]) => any` (`:13`), defaults (`:24-35`) |
| `core/errors.ts` | 4 | 7 | guards taking `any` (`:168`, `:175`, `:181`), `isNativeError` (`:191-194`) |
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
| The response body: a record of every route's result | the hand-written runner, 3 sites plus 7 key helpers | a typed record per route, built and stringified by the generated runner; the adapter writes the text | 0 dynamic in the static router prototype (457 of 457 static) |
| `this.stack = originalError.stack` | the error class constructor | none found: dropped from the static twin | with it 3 dynamic statements, without it 0 (`fin/a1.ts`, `fin/a3.ts`) |
| `Object.setPrototypeOf(this, new.target.prototype)` | the error class constructors | dropped from the static twin: real classes need no prototype fix | 2 dynamic statements with it, 0 without (`fin/a2.ts`, `fin/a3.ts`) |
| A raw request passed as `object` or an empty interface, then cast | not in the closure run | an empty exported class `RawHandle`; the adapter's wrappers extend it, the generated call casts base class to subclass | `object` or an interface: 1 dynamic statement per cast (`q1`, `q2`). Class to subclass: 0 dynamic, proven by the static router work |
| A module constant with a web type | `lib/bodyReader.ts:32` (`new TextDecoder()`) | keep the file out of the closure (Plan step 1 already moves the one function needed) | by construction |

The fixes were proven one by one and in two prototypes (the static router prototype over a stand-in router, and
the error chain of `fin/b2.ts`), not yet together in the real closure. Reaching a count of 0 on the real closure
is the first acceptance check of Plan step 2.

## Decisions

1. **Static entries, not a rewrite.** `@mionjs/core` and `@mionjs/router` each get a second entry file selected
   by the `scriptc` export condition. The main entries, the helpers people destructure and every public type stay
   as they are for Node and Bun.
2. **Six things have a static twin** (three change a public type, three exist for the strict rule, Plan step 2).
   Four are made here: the error classes, `HeadersSubset`, the one headers class, the router helpers. Two are
   made by the static router work and extended here: the types file `router/static/types.static.ts` and the
   error step `router/static/dispatchError.static.ts`. Everything else the closure needs is the SAME file for
   both entries, moved into leaf modules where needed.
3. **Packages ship their TypeScript source for native builds**, beside the built JS.
4. **The adapter is its own package**, `@mionjs/platform-scriptc`. Plain `node:http` TypeScript, no scriptc API.
   Its unit tests run on Node.
5. **Three documented commands** build a binary: `mion compile --emit-mode static`, the gate
   (`scriptc coverage --tier static-only --fail-on blockers` plus the dynamic tier count), then `scriptc build`.
   No new mion command in this work.
6. **scriptc is not a workspace dependency.** It is installed on demand into its own folder.
7. **The static path is written with zero `any` and zero `unknown`.** The static entries get their own type
   file, so the loose public types (`AnyHandler`, `CallContext<any>`, `AnyRpcError`'s `unknown`) never load in a native
   build. Lint enforces the words, the gate enforces what scriptc compiled.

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
- `router/lib/bodyReader.ts:11-17` `requestPayloadTooLarge`: it is the same error as `payloadTooLarge()` of the
  shared error texts (`router/lib/chainErrors.ts`). Make it a re-export of that function under its public name,
  from `chainErrors.ts`, and re-export it from `bodyReader.ts`. The closure must not load `TextDecoder` and
  `Request` code, and must not load `router/lib/dispatchError.ts` (it holds loose types).
- The shared steps of the static router work already forbid importing `router.ts`. Add `router/dispatch.ts`,
  `router/batches.ts` and `core/runtypes/*` to that rule for every closure file.

### 2. The static entries (the helper findings of the static router work, and group A)

Twins exist only where a public type must differ or the strict rule needs another shape.

**First acceptance check of this step:** the closure fixture (Plan step 7) passes the gate with a dynamic tier
count of 0. Every typed form below was proven alone or in a prototype; this is where they meet.

**`packages/core/index.static.ts`** exports:

- as today's files: `src/constants.ts`, `src/utils.ts`, `src/types/general.types.ts`, `src/types/method.types.ts`.
  The loose helper types in them (`AnyFn`, `AnyObject`, `AnyClass`, `MionTypeFn`, an `[addedKey: string]: unknown`
  member) move to a file only the main entry exports, so the static entry's closure holds neither word;
- types only (`export type *`) from `src/parser.ts`, `src/routerUtils.ts`, `src/runtypes/mionAdapter.ts`,
  `src/runtypes/inputMappers.ts`, `src/types/pureFunctions.types.ts`. Proven needed: router types name
  `RtMarkerPayload` and `DefaultParser` (`router/types/definitions.ts:9`, `router/types/parser.ts:8`). The closure
  check of step 7 covers type-only files too, so a loose word in one of these is fixed there or the type is
  re-declared strictly in the static types file;
- `src/static/errors.static.ts` and `src/static/headers.static.ts` in place of `errors.ts` and `headers.ts`.

`core/static/errors.static.ts`, the shape proven in `fin/lib2.ts` and `fin/b2.ts` (60 of 60 static, 0 dynamic,
output equal to Node):

```ts
/** The data of any mion error: ONE declared type. A program adds its own optional members by declaration merging. */
export interface ErrorData {
  typeErrors?: RTValidationError[];   // validation-error
  parseError?: string;                // typed-parse-error
  deserializeError?: string;          // serialization-error
  methodId?: string;                  // prepare-for-json-response-error
}
export class TypedError<ErrType extends string> extends Error {
  public readonly 'mion@isΣrrθr': true = true;
  /** Always 'Error', in every build. Type only: no own property, so nothing new on the wire. */
  declare readonly name: 'Error';
  public readonly type: ErrType;
  #fatal = false;
  constructor({message, originalError, type}: TypedErrorParams<ErrType>) {
    super(message || originalError?.message || '');
    this.type = type;
  }
  get isFatal(): true | undefined {return this.#fatal ? true : undefined}
  static markFatal(e: TypedError<string>): void {e.#fatal = true}
}
/** Every RpcError and FatalError is one of these. The ONE type a slot for "any mion error" names. */
export class AnyRpcError extends TypedError<string> {
  public readonly id?: number | string;
  public readonly publicMessage: string;
  public readonly errorData?: ErrorData;
  statusCode?: number;
  // same constructor body as core/errors.ts:106-119. No defineProperty, no setPrototypeOf, no stack write
}
export class RpcError<ErrType extends string, ErrData extends ErrorData> extends AnyRpcError {
  declare readonly type: ErrType;
  declare readonly errorData?: ErrData;
  constructor(params: AnyErrorParams<ErrType, ErrData>) {super(params)}
}
export class FatalError<ErrType extends string, ErrData extends ErrorData> extends RpcError<string, ErrorData> {
  declare readonly type: ErrType;
  declare readonly errorData?: ErrData;
  constructor(params: AnyErrorParams<ErrType, ErrData>) {super(params); TypedError.markFatal(this)}
}
export function markFatal<Err extends AnyRpcError>(error: Err): Err {TypedError.markFatal(error); return error}
// no isNativeError: a static caller already holds an Error
```

- Decided after this design (user): a thrown error can carry any data, so `AnyRpcError.errorData` is `unknown`,
  sent through the static build's generated thrown errors slot encoder (the one untyped encode a static build
  allows). Re-measure this class shape under scriptc with `errorData?: unknown` before building it. With no
  `ErrorData` bound left, `ErrorData` and `static-rpc-error-data-undeclared` (below) go; keep them only if the
  re-measure still finds a bound, and then never for an error that is thrown.
- `RTValidationError` is a type import from `@mionjs/run-types/static`, the entry that exports types only.
- Same exports as `errors.ts`: the guards (shared text, one `return`, taking `Error`), `setErrorOptions`,
  `ValidationError`, `ValidationErrorData`, and the `TypedParseError` types the static router work adds. Plus
  `ErrorData` and `AnyRpcError`.
- **The main entry exports the same two names**, so one shared file and one user program type check against both
  entries: `ErrorData` (the same interface, in a leaf file both entries export) and
  `type AnyRpcError = RpcError<string, unknown>` (already in core). The static router work adds `ErrorData`; this work adds
  the class of the same name to the static entry. Shared files use `AnyRpcError` as a type only.
- **`error.name` is the literal `'Error'` in every build** (DECIDED by the user), so nobody relies on it.
  Clients use `type` or `instanceof`.
  - The static twin: `declare readonly name: 'Error'` in `TypedError`, as above.
  - The shared class, `core/errors.ts`: the same line replaces `declare name?: string` (`:46`), and the three
    `Object.defineProperty(this, 'name', …)` calls go (`:60`, `:121`, `:142`). Today they set `'TypedError'`,
    `'RpcError'` and `'FatalError'`.
  - Spelling: the user's form was `readonly name: 'Error' = 'Error'`. With an initializer `name` is an own
    enumerable property and `JSON.stringify(error)` gains `"name":"Error"` (Measured 4). The `declare` form
    gives the same literal type and the same value (it is `Error.prototype.name`) and adds nothing to the
    wire. Open question 1.
  - A small breaking change for code that reads `error.name`: mark the commit `feat(core)!`. It was never on
    the wire, so no client changes.
  - Natively a read of `.name` on a value that came out of a `catch` counts in the dynamic tier, like any
    property read through the caught value (`dec/n1.ts` counts 2 under the gate). mion's static path never
    reads it. The docs say: do not read `error.name`.
- **Why four classes.** Two instantiations of a generic class are two native classes: a returned
  `RpcError<'user-not-found', {userId: number}>` is refused where `RpcError<string, ErrorData>` is expected
  (`fin/b1.ts`, SC1090). A subclass passed as its base class is static. So every slot and every parameter that
  holds "any mion error" is typed `AnyRpcError`: `request.thrownErrors`, `request.paramErrors`, the error
  parameters of `markReturnedError`, `toRpcError`'s result, `getRouterFatalErrorResponse`. `instanceof RpcError`
  still answers right for every instantiation and for a `FatalError` (`fin/b3.ts`), so tests keep that form.
- **Error data is one declared type** (the requirement of the static router work: it must hold `typeErrors`,
  `parseError`, `deserializeError` and `methodId`). The four members are what mion itself writes. All are
  optional, so `{}` and each mion data type (`{typeErrors: RTValidationError[]}`, `{parseError: string}`) fit the
  bound. Stringifying it with the real `typeErrors` shape, path segments and format detail included, is static
  (`fin/c1.ts`).
- **User error data** is added by declaration merging, once per program:

```ts
declare module '@mionjs/core' {
  interface ErrorData {userId?: number; reason?: string}
}
// then, anywhere: RpcError<'user-not-found', {userId: number}> fits the bound, returned or thrown
```

  Proven in `fin/b2.ts`: a returned declared error, a thrown error with its own data, a thrown validation error,
  a thrown plain `Error` and an error with `{}` data all land in one typed `@thrownErrors` record, static, same
  bytes as Node. The same lines type check in a Node build, where they change nothing. Data that is not declared
  this way is a build error at `mion compile` ("What a native build refuses" below). The merge through the package name and the export map
  is re-run first thing with the real packages (the probe merged into a relative module).
- Differences a native user can see, each pinned by a test and written in the docs:
  - `ErrData` has no default and a bound (`ErrorData`). An error with no data is `RpcError<'x', {}>`.
  - `errorData` is `ErrData`, not `Readonly<ErrData>`.
  - `isFatal` is an accessor, not an own property. Reads (`core/errors.ts:176`, `router/dispatch.ts:186`) work
    the same.
  - **The stack of `originalError` is not copied.** `this.stack = originalError.stack` is a dynamic property
    write natively (Measured 4), and no typed form was found. The static twin drops the line: a native error
    keeps its own stack, and its `message` still comes from `originalError`. Applied, see "Decided and applied".
  - No `Object.setPrototypeOf` in the constructors: it is not static either (Measured 4), and a real class needs
    none. `instanceof` up the chain holds natively and under Node.
- Closure code never writes `new FatalError(...)` straight into a wider error slot: bind to a `const`
  first (`router/lib/dispatchError.ts:59-63`, `:70-80`). Under Node this is the same code.

`core/static/headers.static.ts`. Same two type parameters, a field scriptc can lay out (probe `p/hs.ts`:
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
- Seen by a native user: `h.headers.authorization` is typed `string` for every name.
- The generated caller builds the object with `headersSubset<Required, Optional>(headers: Record<string, string>)`,
  one name in both router entries (a typed step of the static router work). In the static entry it resolves to
  the class above. The class is always built from the string record `readHeaders` returns, never from a
  fixed-shape object: that conversion is the dynamic tier.

**`packages/rpc-router/index.static.ts`** exports:

- types: `src/static/types.static.ts`, NOT the files under `src/types/` (they hold about 60 `any`, Measured 7).
  The static router work creates that file with `CallContext`, `MionRequest`, `MionResponse`, `RawHandle`,
  `ErrorWire` and `ThrownErrorsWire`. This work **extends** it with the rest, same names as the main entry,
  strict shapes:
  - `Handler`, `HeaderHandler`, `RawMiddlewareHandler` as generic function types with typed parameters and no
    `any` default. No `AnyHandler`. The raw handler keeps today's shape (DECIDED by the user: `rawMiddleware`
    does not change): `(ctx, request, response, opts: RouterOptions) => MayReturnError`, with `MayReturnError`
    spelled `void | AnyRpcError | Promise<AnyRpcError | void>` here. A raw handler writes its own request and
    response types (a subclass of `RawHandle` each); the helper's bound says `never` for both, so it names no
    platform type. Run as a **stand-in** of this exact signature (`raw/o2d.ts`): a 4th `opts` parameter that
    is read, a returned error sync and async, `const RO` kept on the definition: 45 of 45 static, 0 dynamic,
    output equal to Node. Not verified: the same in the real static entry, which this work builds. It is part
    of the first acceptance check of this step.
  - `RouteDef<H>`, `MiddlewareDef<H>`, `HeadersMiddlewareDef<H>`, `RawMiddlewareDef<H>` with `H` required.
  - `CallContext<SharedData extends object = EmptyShared>` with `executionChain: ChainInfo`.
  - `MionRequest` and `MionResponse` with `headers: StaticHeaders`, the one concrete headers class (below). It
    replaces the headers type the file borrowed from the main entry.
  - error slots typed `AnyRpcError`; a thrown error's `errorData` travels untyped through the generated slot
    encoder, the one place a static build allows it.
  - `RouterOptions` without the `Req` parameter; `Routes` as a record of the four definition types.
  - No `RemoteMethod`, `publicMethods.ts`, `mionRouter.ts`: nothing on the static path reads them.
  - `ChainInfo`, `resolvedOptions.ts` and `HttpMethod` are shared files (already free of both words);
- shared values: `src/constants.ts`, `src/lib/chainErrors.ts`, `src/lib/httpMethod.ts`, `src/lib/chainTable.ts`,
  `headersFromRecord` and `assertHeaderSafe` from `src/lib/headers.ts`, and the files of the static router work:
  `src/static/chainSteps.ts`, `src/static/staticRouter.ts`, `src/static/dispatchError.static.ts`. NOT
  `src/lib/dispatchError.ts`: it holds loose types;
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
  rawMiddleware<H …, const RO …>(handler: H, opts?: RO): RawMiddlewareDef<H, RO> {…}
  initRoutes<R extends Routes>(routes: R, buildVersion?: string): void {…}
}
export function createMionRouter<const O …>(opts?: O): StaticMionRouter<O, …>
export function resolveExecutionChain(path: string, urlQuery: string | undefined, rawRequest: RawHandle): ChainInfo
export function createContextFromChain(chain: ChainInfo, …): CallContext   // same params as router/callContext.ts:33-42, rawRequest: RawHandle
export function dispatchMaybeSync(context: CallContext, rawRequest: RawHandle, rawResponse: RawHandle): MionResponse | Promise<MionResponse>
export function dispatchPlatformError(chain, path, urlQuery, method, platformError: AnyRpcError, reqHeaders, respHeaders, rawRequest: RawHandle, rawResponse: RawHandle)
export function addStartMiddlewares(defs, flag?): void   // records nothing: the generated runner holds the order
export function addEndMiddlewares(defs, flag?): void
export function resetRouter(): void
```

- Helpers are **class methods**: a generic helper held as a value loses the handler type under scriptc. They
  read no `this`, so a destructured helper still works under Node. The marker slots are declared, typed
  `undefined` or `string`: the static emit leaves function slots empty and writes id literals into id slots.
- **No `createMionRouter.withTypes` in the static entry.** A property on a function is refused (group H), and
  `Object.assign(create, {withTypes})` breaks the router class it returns (`fin/w7.ts`, SC2001). A standalone
  generic function that returns the typed router class is static (`fin/w8.ts`), but that is not today's public
  name. So in a native build the types `withTypes` carries are written where they are used: `ctx:
  CallContext<MyShared>` on a handler, `req: ScriptcRequest` on a raw handler. Both forms also type check
  against the main entry. A program that calls `createMionRouter.withTypes` is refused at `mion compile` by the
  static router's build error (`static-rpc-with-types-unsupported`), which names this fix.
- `initRoutes` is a class method (an object literal method with an optional param is refused). It runs the
  checks of `initRouter` that still apply (`router/router.ts:247-259`: merge options, response defaults, build
  version, `validateSharedDataFactory`, `setErrorOptions`), then the `registerStaticChains(table)` of the static
  router work, writing `ChainInfo` rows into the leaf table. No table set: throw "a native build needs the
  generated static router".
- `resolveExecutionChain` and `createContextFromChain` are the bodies of `router/callContext.ts:26-76` and
  `:106-134` without the batch branch, built as typed literals with every field set (no `as` cast).
  `pathTransform` is called when set. `request.paramErrors` and `request.thrownErrors` start as `undefined`.
- `dispatchMaybeSync` is the table call only: `table.run(chain.id, context, rawRequest, rawResponse)`. The type
  of `run` is the `StaticRun` of the static router work, whose two raw arguments are `RawHandle`, never loose.
  `dispatchPlatformError` is `router/dispatch.ts:75-89`.
- `CallContext` in the static entry has `executionChain: ChainInfo`. That one line is why the context is fully
  static natively (Measured 2 and 5). The main entry keeps `MethodsExecutionChain` (Open question 3).
- **One headers class.** `StaticHeaders` in `src/static/headers.static.ts`: a record-backed class with the
  methods of `MionHeaders` (`router/types/context.ts:96-105`), the logic of `MionHeadersImpl` and
  `RecordResponseHeaders` (`router/lib/headers.ts:21-108`). Request and response both use it. An interface with
  methods is dynamic dispatch natively even with one class behind it (Measured 7). `headersFromRecord` in the
  static entry returns it. The table is a plain `{}` record, not `Object.create(null)`; a test sends the header
  names `__proto__`, `constructor`, `toString` natively and on Node and compares.
- **Typed errors in.** The static router work creates `src/static/dispatchError.static.ts` with
  `recordUndeclaredError(ctx, key, err: Error)`. This work **extends** that file with `toRpcError(err: Error):
  AnyRpcError` and `getRouterFatalErrorResponse(err: AnyRpcError, headers)`. Callers narrow a catch binding with
  `instanceof Error` first (X1); a thrown non-error becomes the `Error` that `nonError()` of the typed steps
  returns. The Node file `lib/dispatchError.ts` keeps its loose signatures and is not in the closure.
- **The reply text.** A static response carries its finished JSON in `response.rawBody`, set by the generated
  runner. Every adapter writes `responseText(response)`. Nothing on the static path stringifies `response.body`.
- Shared and already clean: `constants.ts`, `lib/httpMethod.ts` (table written as a plain record), `core/utils.ts`,
  `core/constants.ts`, `lib/chainTable.ts`, `lib/chainErrors.ts`.

**Names both router entries must export**, with signatures that fit both. Generated files and the adapter import
one name, whichever entry is loaded:

| Name | Kind | Note |
| --- | --- | --- |
| `headersSubset<Required, Optional>(headers: Record<string, string>)` | typed step | main entry: built like `trustedHeadersSubset`. Static entry: the class above |
| `RawHandle` | class | the type of both raw arguments of `StaticRun` and of the adapter's wrappers |
| `ThrownErrorsWire` | type | the `@thrownErrors` member of every generated response type |
| `recordUndeclaredError(ctx, key, err: Error)` | function | static entry: the typed file. Main entry: its own file, whose loose parameter accepts an `Error` |
| every other typed step the generated files import (`readBody`, `splitMember`, `memberParams`, `absentParams`, `decodeParams`, `sanitize`, `validateParams`, `readHeaders`, `headersFault`, `writeHeaders`, `markReturnedError`, `encodeReturn`, `thrownErrorsWire`, `finishResponse`, `throwNotFound`, `nonError`, `rawOptions`), `setStaticRouter`, `responseText`, and the types `CallContext`, `MionResponse` | shared files | one file for both entries |
| the adapter-facing names (Tests, "Entry contract test") | functions | |

- `RpcError` and `HeadersSubset` are tested with `instanceof` in generated callers. The generated files import
  both from `@mionjs/core`, whose static entry exports both classes. The router entries re-export neither.
- `@mionjs/run-types/static` exports **types only**. Nothing in the closure imports a value from run-types.

**No other exception.** E1 and X1 are the only named exceptions. What the first measurements listed beside them
is solved, not excepted:

| Was | Now |
| --- | --- |
| The raw request and response handed to a raw middleware | `RawHandle`, an empty exported class. The adapter's wrappers extend it, and the generated call casts base class to subclass: static, 0 dynamic statements |
| The response body: one record holding each member's result | a typed record per route. The generated runner fills it, stringifies it and sets `response.rawBody`. The adapter writes `responseText(response)` |
| `this.stack = originalError.stack` in the error class | dropped from the static twin (documented difference) |

- Not exported, on purpose: `dispatchRoute`, `getRouteExecutable` and friends, `mionFetchMetadata`,
  `mionSyncRoutes`, batches, `readRequestBody`, `replyFetch`, `getPublicApi`.

**What a native build refuses, and the error for each** (user rule: every refusal is a proper error):

| Used in the program | Error the user sees | Owner |
| --- | --- | --- |
| `mionFetchMetadata`, `mionSyncRoutes` | `static-rpc-member-unsupported`, at `mion compile` | the static router work |
| a raw middleware whose `request` or `response` parameter has no annotation, is `any` / `unknown`, or is not a class extending `RawHandle` | `static-rpc-loose-type`, at `mion compile` | the static router work |
| batches | `static-rpc-batches-unsupported`, at `mion compile` | the static router work |
| `createMionRouter.withTypes` | `static-rpc-with-types-unsupported`, at `mion compile` | the static router work |
| `getRouteExecutable`, `getMiddlewareExecutable`, `getAnyExecutable` | `static-rpc-api-unsupported`, at `mion compile` | the static router work |
| error data with a member not declared in `ErrorData` (only if the `AnyRpcError.errorData` re-measure above still finds a bound) | `static-rpc-error-data-undeclared`, at `mion compile` | **this work** |
| `dispatchRoute`, `replyFetch`, `readRequestBody`, `getPublicApi` | scriptc's own, at `scriptc build`: `src/server.ts:1:27 - error SC0001: Module '"@mionjs/router"' has no exported member 'dispatchRoute'.` with the source line and a caret (measured, `raw/ref/m1.ts`). Clear and located, so no mion code. Under Node these four work in a static build | scriptc |
| HTTPS options, the Vite dev host | not in `ScriptcHttpOptions`: a TypeScript error on the unknown option key, in the editor and at `mion compile` | tsc |

**The new code `static-rpc-error-data-undeclared`.** Without it a native user sees only scriptc's bound error,
`error SC0001: Type '{ userId: number; }' has no properties in common with type 'ErrorData'.` (measured,
`raw/ref/m3.ts`). It is located, but it names no fix, a Node run of the same static build accepts the program,
and data that shares one member with `ErrorData` slips past the bound.

- Raised in static mode only, `LevelError` (the build cannot produce a working binary), `Family:
  FamilyStatic`, `Scope: ScopeNotSource`, `Raised: RaisedWholeProgram`, a row in the static router's
  `codes_static_router.go`. Follow `.agents/skills/add-diagnostic/SKILL.md` steps 1, 2 and 8.
- When: an `RpcError` or `FatalError` type whose data type argument has a member that the program's merged
  `ErrorData` does not declare. Checked on every `new RpcError` / `new FatalError` expression (found by
  resolved class declared by `@mionjs/core`, with a text pre-filter) and on every handler return type that
  names one of the two classes.
- Args: the member name, the error type, the site. Fix text: "declare it once: `declare module '@mionjs/core'
  {interface ErrorData {userId?: number}}`".
- Tests: paired per site kind (thrown, returned), a member merged in is accepted, a member that only shares a
  name with a mion member is still checked by type.
- A contract test (Tests) keeps the names of the table above equal in both entries.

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
/** What a raw middleware gets from this adapter. Both extend the router's RawHandle. */
export class ScriptcRequest extends RawHandle {readonly raw: IncomingMessage; …}
export class ScriptcResponse extends RawHandle {readonly raw: ServerResponse; …}
```

A raw middleware of a native build types its parameters with these two classes, written on the handler itself:
`mion.rawMiddleware((ctx, req: ScriptcRequest, res: ScriptcResponse): void => {…})`. That form type checks
against both router entries, and the build reads the classes off the handler's signature. A raw middleware
whose request or response type is loose is refused by the static build.

**Zero `any`, zero `unknown` in the adapter.** What changes against the prototype of Measured 5:

- Request headers: build a `Record<string, string>` from `req.headers` in a typed loop (join array values with
  `', '`), then `headersFromRecord`. No `as any` (`node/headers.ts:12`), and the two record copies go away.
- Response headers: a `StaticHeaders` (router) or `RecordResponseHeaders` (Node) from the router, flushed onto
  the node response in `reply` with `setHeader`. No adapter headers class, so no second implementation.
- `dispatch(rawBody: string, …)`, not `any` (`node/mionHttp.ts:173`).
- The dispatch is an `async` function with `await` in `try` / `catch`; the sync fast path stays as an
  `instanceof Promise` test before it. No `.then(ok).catch(fail)`.
- `parseInt(text ?? '', 10)` for `content-length`, not `Number(…)`.
- The raw handles are `ScriptcRequest` and `ScriptcResponse`, one pair per request, wrapping the node objects.
- The reply writes `responseText(response)`. No `JSON.stringify(response.body)` in the adapter.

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
| `createContextFromChain(…, rawBody, SerializerModes.stringifyJson)`, `dispatchMaybeSync(context, new ScriptcRequest(req), new ScriptcResponse(res))`, answer sync or after `await` | `:173-184` | no `.then().catch()`. The handles are class instances, never a loose value |
| Reply: status, `const text = responseText(response)` (the finished `response.rawBody` in a static build), `content-length` from `Buffer.byteLength`, `content-type`, `end(text)` | `:259-266` | `end(text, 'utf8')` is not declared: pass the text only |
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
`@mionjs/run-types/static` entry the static function emit adds (it exports types only, and scriptc still loads
and type checks its source):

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
    `router/constants.ts:10`). The count of 62 was taken on the hand-patched closure. Take it again once the
    static router's files exist (`router/lib/chainErrors.ts` and everything under `router/static/` are in the
    closure and must pass the same flags), and once the static twins replace the patched error and headers
    files: errors in files a twin replaces go away with them.
  - run-types: the static entry and `@mionjs/run-types/formats` must not reach `formats/**/*-pure-fns.ts`,
    `runtypes/entryTuple.ts`, `runtypes/pureFn.ts`, `runtypes/classSerializerRegistry.ts` by type. Move the
    format brand types into leaf type files the `formats` entry re-exports, or fix the 34 lines. Pick per file,
    whichever is smaller.
- A test type checks an entry importing each static entry and `@mionjs/run-types/formats` under those flags.

### 5. Build recipe and DX

```bash
# 1. generate: rewritten sources, typed functions, the static router
mion compile --emit-mode static --tsconfig tsconfig.native.json
# 2. the gate: exit 0, and the report must have no "in dynamic tier" line
scriptc coverage dist-native/server.ts --tier static-only --fail-on blockers
# 3. build
scriptc build dist-native/server.ts -o dist/server --tier static-only --optimization release --no-keep-llvm
```

- The server entry is three lines, like `bench/apps/mion/server-node.ts`: import the adapter, import the routes
  module, `startScriptcServer({port, maxBodySize})`. The promise is not awaited at top level in the docs example
  unless a probe shows top-level `await` compiles (not tested).
- Three commands, documented. No `mion build-native` wrapper in this work: the scriptc flags a user wants
  (`--optimization`, `--target-cpu`, `--strip`, `SCRIPTC_TARGET`) are scriptc's own. Open question 4.
- Flags worth naming in the docs (scriptc `docs/cli.mdx`): `--optimization release` (default) `| dev | speed`,
  `--strip`, `--no-keep-llvm` (else a `.ll` file stays beside the output), `--define process.env.NAME=value`.
  `--static` is refused for a `node:http` program on glibc.
- Output: scriptc writes temp files beside `-o`, so that folder must be writable.
- The gate is part of the recipe, not an option (general plan, "The strict rule"). Step 2 has two halves:
  the exit code, and the report line. scriptc has no flag that fails on the `in dynamic tier` line, so the docs
  show the check (`| grep -q 'in dynamic tier' && exit 1`) and `pnpm miondevx native build` runs it as a script.
- A user's own `any` or `unknown` that reaches a route is refused earlier, by `mion compile`. One written
  anywhere else in the program (a helper no route type names) is caught by the gate: the build stops, and
  `scriptc coverage --explain-dynamic` names the place. The docs say so.
- `--tier static-only` is passed to `scriptc build` too, so the binary is built the way the gate checked it.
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
- New dev command `pnpm miondevx native build <entry> -o <out>`: the three recipe commands for a workspace app,
  the gate with both halves. Used by the e2e test. The benchmark lane runs the same three commands inside its
  own image.
- Release age: if the pinned version is younger than 30 days on the day this is implemented, add `scriptc@<v>`
  and each `@scriptc/*@<v>` it resolves to that folder's `minimumReleaseAgeExclude`, with a dated comment.
  Otherwise add nothing.
- Upgrade policy: one exact version in that one manifest. A bump is its own PR that runs the native lane.

### 6. End-to-end proof: the bench app as a binary

- New `bench/apps/mion/server-scriptc.ts` (import `@mionjs/platform-scriptc`, `./routes.ts`, `./config.ts`) and
  `bench/apps/mion/tsconfig.native.json` (the app tsconfig, `bench/apps/mion/tsconfig.json`, with
  `outDir: "dist/native-src"` and without `noEmit`). The binary is `dist/server-scriptc`. The benchmark lane work
  uses these same four names: the entry, the tsconfig, the outDir, the binary.
  The routes are `hello`, `updateUser`, `updateSimpleUser` (`bench/apps/mion/routes.ts`), whose models hold
  `Date` fields and a literal union `role` (`bench/shared/models.ts:21`, `:69`, `:74-76`).
  That file already fits a static build: one `initRoutes` call, the routes in a named `const`, no batch. Its
  `satisfies Routes` compiles static (`fin/d1.ts`).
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
| valid `updateSimpleUser`, valid `updateUser`, params as objects keyed by position, as tuples (the static router's tuple fallback), and as bare array body | equal, after masking the three `Date` values the handlers set to "now" (`bench/apps/mion/handlers.ts`) |
| a non-ASCII name (multi-byte UTF-8, an emoji) | equal |
| wrong literal: `role: "not-a-role"` | equal: `validation-error`. The native parse does not check literals |
| bad date: `lastUpdate: "not-a-date"` | equal: `validation-error` |
| unknown key in the user | equal |
| wrong layout: `id: "not-a-number"`, a missing required param key (`{"updateUser": {}}`) | **asserted difference.** Binary: `typed-parse-error` with `errorData.parseError` holding a `$` path, status 422, `x-rpc-error: typed-parse-error`. Node: `validation-error`. Same status, same `@thrownErrors` key. The test asserts both sides exactly |
| the member sent as `null` (`{"updateUser": null}`) | **asserted difference.** Binary: `typed-parse-error`. Node: read as "no params", then `validation-error` for the missing required param |
| the member sent as neither an object nor an array (`{"updateUser": "x"}`) | **asserted difference.** Binary: `typed-parse-error`. Node: `serialization-error` |
| a missing required member (`{}` sent to `updateUser`) | **asserted difference.** Binary: `typed-parse-error`. Node: `validation-error` |
| `{}`, `{"hello": {}}` and `{"hello": []}` sent to `hello` (no params) | equal |
| a secret-looking value at the faulty place (`"id": "s3cr3t-value"`) | the binary's answer does not contain that text |
| broken JSON, a JSON number as body | equal: `parsing-json-request-error`, `invalid-request-body` |
| unknown route | equal: 404, `route-not-found` under `mion@notFound` |
| oversize by `content-length`, oversize sent chunked | equal: `request-payload-too-large` under `mion@platformError`, connection closed |
| a body just under the limit | equal |

- The two Node servers must be equal to each other on every row. That proves the adapter and the static router
  on Node, so a native-only difference points at scriptc.
- The asserted differences are exactly the native-only list of the static router work: a wrong primitive, a
  missing required param key, a wrong nesting, a member that is `null` or neither an object nor an array, a
  missing required member, a missing required header. No other row may differ.
- **A second app, for what the bench app does not have.** `packages/private-test-native-e2e/fixtures/chain-app/`:
  a headers middleware with a required and an optional name, a params middleware, an async route with
  `(order, note?, ...tags)` params where the order holds a `Date` and an enveloped union, a route with one
  optional param that returns `Data | RpcError<…>`, a raw `alwaysRun` middleware that reads the request through
  `ScriptcRequest`, a handler that throws an `RpcError` with its own data (merged into `ErrorData`), one that
  throws a plain `Error`, one that throws a string. Same three servers, same compare. Rows:
  - valid calls of each route, a short and a full optional list, rest items: equal;
  - **a missing required header: asserted difference.** Binary: `typed-parse-error`. Node: the dynamic router's
    headers validation answer;
  - a wrong header value the validator refuses: equal;
  - a wrong rest item, a wrong union envelope index: asserted difference (`typed-parse-error`);
  - the returned declared error, each thrown value: equal bytes, with the right status and `x-rpc-error`;
  - the raw middleware saw the request (it echoes the method into a response header): equal.
  This is the first place the real generated router, the real static entries and the adapter compile together.
- **Refusals.** The build errors of a static build are tested by the works that own the codes. Here: one test
  that a project importing `dispatchRoute` or `replyFetch` passes `mion compile` and fails `scriptc build` with
  "has no exported member" naming it, one that undeclared error data fails `mion compile` with
  `static-rpc-error-data-undeclared`, and one that the chain app with a raw middleware whose request is
  typed `any` fails `mion compile` with the static router's loose type error.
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
  static entries and the adapter and uses each once (like `n/n1.ts` and `n/s1.ts`). It holds no `any` and no
  `unknown`.
- **The gate script**, `scripts/native/check-gate.mjs`, run by `miondevx native build` and by the lane on the
  closure fixture, the bench entry and the chain app entry. It fails when any of these holds:
  1. `scriptc coverage <entry> --tier static-only --fail-on blockers` exits non-zero;
  2. the report has an `in dynamic tier` line. The count must be 0. There is no allow list and no exception
     file: E1 and X1 put nothing in the dynamic tier;
  3. `--explain-dynamic` does not say "0 functions already operate on dynamic values";
  4. a checked conversion in `--print=diagnostics` is not one of two kinds: a typed `JSON.parse` target (E1),
     the `RawHandle` to subclass cast.
  `--fail-on dynamic` and `--fail-on dynamic-slots` are not used.
- **Lint, always in `pnpm run lint`.** `eslint.config.js:54` turns `@typescript-eslint/no-explicit-any` off for
  the repo. Add a block for the static path globs (`packages/core/index.static.ts`, `packages/core/src/static/**`,
  `packages/rpc-router/index.static.ts`, `packages/rpc-router/src/static/**`, `packages/rpc-router/src/lib/chainTable.ts`,
  `packages/rpc-router/src/lib/chainErrors.ts`, `packages/platform-scriptc/**`,
  `packages/private-test-native-e2e/fixtures/**`):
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
    reads `Error.isError`, calls `Object.setPrototypeOf`, or assigns `.stack`;
  - no closure file holds the type keyword `any` or `unknown` (walked with the TypeScript parser, so a shared
    file outside the lint globs is covered too, type-only files included), and no closure type names an
    interface with methods as a field;
  - the only `as` expressions in the closure are a `JSON.parse` call as the direct operand (E1), and every
    `catch` binding has no annotation and is narrowed with `instanceof Error` in its first statement (X1);
  - every `@mionjs/*` package with a `scriptc` export branch has `"scriptc": {"source": true}`, no top level
    `types` key in that map entry, and ships the branch's file in `files`.
- **CI lane.** New label `native-e2e` in `.github/workflows/pr-heavy.yml`, written like its `bench` job (label
  check plus the content gate). New lane row in `scripts/ci/lanes.mjs` with paths `packages/core/`,
  `packages/rpc-router/`, `packages/platform-scriptc/`, `packages/private-test-native-e2e/`,
  `packages/run-types/src/static/`, `container/native-e2e/`, `container/mion-bench/apps/mion/`,
  `container/mion-bench/shared/`, `version.json` and the Go tree. Steps: restore the Go binaries, install clang
  (`apt-get install -y --no-install-recommends clang`), restore or install the scriptc folder
  (`actions/cache`, key = hash of `container/native-e2e/_deps/scriptc/pnpm-lock.yaml` + runner OS and arch),
  `pnpm miondevx native setup`, export `MION_SCRIPTC_BIN`, run the gate script on the closure fixture, run
  `packages/private-test-native-e2e` (it runs the gate on both apps before building them). With the variable
  set, the same job also runs the opt-in scriptc tests of the wire type, static function and static router
  works, which are skipped everywhere else. Runner: `ubuntu-latest` x64.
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

What can start when:

- Steps 1, 3 and 5 need neither blocker and can start now. One line of step 1 waits: the
  `requestPayloadTooLarge` re-export needs the shared error texts file.
- Steps 2 and 4 need the router package part of the static router work (the shared error texts, the strict
  types, the typed steps, the seam, `responseText`), which that work lands before its generator.
- Step 6 needs all of both blockers. It is what the `blocked` status is about.

## Tests

### Core (`packages/core/test/`)

- `static/errors.static.spec.ts`: one table of cases run over BOTH `errors.ts` and `errors.static.ts`, asserting
  equal results: `JSON.stringify` of each class with and without `errorData`, `statusCode`, `id`,
  `originalError`; `instanceof` up the chain; the brand; `isRpcError`, `isFatalError`, `isAnyError` on instances,
  wire copies, a native `Error`; `markFatal`; `message` taken from `originalError`; `Object.keys`. Plus the
  equal in BOTH: `name === 'Error'`, typed as the literal, `name` not an own key and not in `JSON.stringify`.
  The listed differences, each asserted for the static twin: `isFatal` not an own key, the
  stack is the error's own and not `originalError`'s, every `RpcError` and `FatalError` is an `AnyRpcError`.
- `ErrorData`: a type test that mion's own data types fit the bound, that `{}` fits, that an undeclared member
  does not, and that a member merged in by `declare module '@mionjs/core'` does, against BOTH entries.
- `static/headers.static.spec.ts`: same idea for `HeadersSubset` and `trustedHeadersSubset`.
- `types/`: a type test per listed difference (`ErrData` bound and no default, `errorData` not readonly, header
  value type).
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
  `getResponseDefaults`, `requestPayloadTooLarge`, `toHttpMethod`, `headersFromRecord`, `responseText`,
  `RawHandle`) and the names generated files import (`headersSubset`, `ThrownErrorsWire`,
  `recordUndeclaredError`, `setStaticRouter`, every typed step of the table in Plan step 2) are exported by both
  entries with assignable signatures (a type test). `recordUndeclaredError` is called with an `Error` in both.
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

- The gate script on the closure fixture, and `nativeParity.test.ts` over both apps (Plan steps 6 and 7).
- Negative control, once, written in the PR: add `Object.defineProperty(this, 'x', {})` to
  `errors.static.ts` and see both the Node-side guard and the gate fail.
- Strict rule controls, each seen failing once and kept as a test of the gate script over a small fixture:
  - a param typed `unknown` in a closure file: lint fails, the closure guard fails;
  - a cold `Record<string, unknown>` in the fixture: `--tier static-only` still exits 0, and the gate script
    fails on the `in dynamic tier` line. This is the case the count exists for;
  - `this.stack = other.stack` in an error class: the same, caught by the count only;
  - a value typed `any` spread into a call: `--tier static-only` exits non-zero;
  - a cast that is not one of the three allowed conversions: the conversion check fails.
- Guards kept from the measurements, each compiled once and expected to stay as written. When scriptc changes
  one, the test fails and the twin can be simplified: a generic class passed as another instantiation is refused
  (`fin/b1.ts`); `Object.setPrototypeOf` in a constructor and a `stack` write count in the dynamic tier
  (`fin/a1.ts`, `fin/a2.ts`); `defineProperty` in the constructors of the chain segfaults at start.
- One test per named exception: every `JSON.parse` in the closure is the direct operand of an `as` (E1), every
  `catch` binding is narrowed with `instanceof Error` in its first statement (X1), and neither adds a dynamic
  statement.
- User error data: the chain app merges two members into `ErrorData` and throws an error that carries them. The
  binary's `@thrownErrors` bytes equal Node's. A project whose error data is not declared fails `mion compile`
  with `static-rpc-error-data-undeclared`.
- The bench build fails when `bench/shared/models.ts` gets a field typed `unknown` (build error from
  `mion compile`, asserted by its code).

## Docs

Website words to avoid: "lane", "honest", "pin", "carry", "land" (`.agents/docs/website-writing.md`).

- New page `container/website/content/01.rpc/06.platforms/08.native-binary.md`, title "Native Binary (scriptc)".
  It is a new job no page covers (`container/website/AGENTS.md:51-58`): the other adapters each have their page
  in that folder. Sections:
  - "Installing": the adapter, scriptc, clang, Node 24, the pnpm `allowBuilds` line, the size;
  - "Building the Binary": the tsconfig and the three commands, from a compiled example under
    `packages/private-examples/src/scriptc/` (`<code-import>`, root `typecheck` covers it);
  - "Adapter Options": the options table;
  - "Fully Typed": the strict rule in one paragraph, the gate command with both halves, the two named
    exceptions, and what a static build refuses (the list of the general plan, with links to the diagnostics);
  - "What Differs From Node": no HTTPS, no dev host, the error class differences of Plan step 2 (declared error
    data through `ErrorData`, no copied stack), the header value type, no `withTypes` (types are written on the
    handlers), raw middlewares typed with `ScriptcRequest` / `ScriptcResponse`, `typed-parse-error` (link to the error handling page), shutdown time,
    strings are UTF-8 natively, memory is reference counted, error text of the engine differs;
  - "Experimental": scriptc is pre 1.0, which version mion is tested with (read from
    `container/native-e2e/_deps/scriptc/package.json` by the docs build, not typed on the page).
- `container/website/content/01.rpc/01.introduction/03.manual-install.md`: existing list of adapters, one row.
- `container/website/content/01.rpc/02.server/05.error-handling.md`: existing section on `RpcError`: two
  sentences on the native differences, linking to the new page. And one line for every build: `error.name` is
  always `'Error'`, tell errors apart with `type` or `instanceof`.
- `packages/platform-scriptc/README.md` (thin).
- `SETUP.md`: the `miondevx native` commands, clang, the separate install folder and why it is outside the
  workspace (near `:382-392`).
- `.agents/docs/pr-ready.md`: the `native-e2e` label. `.agents/docs/env-vars.md`: `MION_SCRIPTC_BIN` if missing.
- `.agents/docs/architecture.md`, "Request pipeline": two lines: the static entries, and the rule that a closure
  file never imports the dynamic router.
- `packages/rpc-router/AGENTS.md` and `packages/AGENTS.md`: the closure rule, the twin rule (a change to
  `errors.ts`, `headers.ts` or a route helper is mirrored in its static twin, the parity spec fails otherwise),
  the dev dependency exception. Keep each under its size limit (compact-agent-docs skill).
- `docs/scriptc-native-compile-plan.md`: its "Error classes" notes and blocker 7 already say what this plan
  builds. Replace the second row of its prototype table with the real closure's numbers under the gate, and mark
  item 5.

Could go stale once this merges: the general plan's prototype table, the header comment of
`packages/core/index.ts` about where classes register, the `packages/AGENTS.md` line "devDependencies live
root-level, never per package. THREE exceptions".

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
- **Twins can drift.** Six files exist twice. The parity specs and the closure guard are the only defence.
- **Types differ between tsc and scriptc** for the twins (`ErrData` bound and no default, header value type,
  `executionChain`). A program can pass `mion compile` and fail `scriptc build` with a type
  error. It fails at build time with a file and line, never at run time.
- **Behaviour differences from Node** that scriptc documents and that can reach a mion app: strings are UTF-8
  (lone surrogates), memory is reference counted (a cycle is not freed), `localeCompare` and `Intl` are partial,
  record copies where a value changes type (SC6001), key order notes (SC6014), engine error text.
  The parity corpus covers what mion itself does; user handlers are the user's to check with `scriptc coverage`.
- **The count of 0 is strict.** A scriptc bump can start to count a form that was static before. There is no
  allow list to absorb it: the bump PR finds a typed form or does not merge.
- **The real closure has not passed the gate yet.** Each typed form was proven alone or in a prototype. If one
  place cannot reach 0, it is brought to the user as a new named exception. It is never allowed quietly.
- **The strict types are narrower than Node's.** A handler that compiles for Node can fail the static build on
  `CallContext`, `RpcError` data or header types. It fails at build time with a file and line.
- **Version drift.** One exact pin, bumped only by a PR that runs the native lane. A scriptc release can turn a
  refused shape into an accepted one: the static router work's guard tests say when the twins can be dropped.
- **650 MB and clang** on the CI runner: cached, but the first run of a new pin downloads it all.

## Decided and applied

Decided by the user:

- The exceptions E1 and X1 are accepted.
- `error.name` is typed as the literal `'Error'` inside `TypedError`, in EVERY build (Plan step 2).
- HTTPS is out of version 1. A reverse proxy ends TLS.
- `mionFetchMetadata` and `mionSyncRoutes` are refused in native builds.
- Every refusal is a proper error (Plan step 2, "What a native build refuses").

Applied because a probe leaves no other typed form. For the user to confirm:

- Error slots are typed `AnyRpcError`, a base class with no type parameters under `RpcError`, exported by both
  core entries (`fin/b1.ts`, `fin/b2.ts`).
- User error data natively goes through declaration merging into the `ErrorData` interface (`fin/b2.ts`).
- The copied `originalError` stack and `Object.setPrototypeOf(this, new.target.prototype)` are dropped from the
  static twin: each puts statements in the dynamic tier (`fin/a1.ts`, `fin/a2.ts`, `fin/a3.ts`).
- No `withTypes` natively in version 1. Types are written on the handlers (`fin/w7.ts`, `fin/w4.ts`).

## Open questions

Each has a recommended answer. The plan follows the recommendation.

1. **How the literal `error.name` is spelled.** The user's form, `readonly name: 'Error' = 'Error'`, makes
   `name` an own enumerable property, so `JSON.stringify(error)` gains `"name":"Error"` (measured,
   `try/raw/n4.ts`). Recommended, and applied: `declare readonly name: 'Error'`. Same literal type, same value
   at run time, nothing on the wire (`try/raw/n5.ts`, `try/raw/nb2.ts`).
2. **Twins or one shared error file?** One file would need public type changes for everyone (`ErrData` default
   `unknown`, no `Readonly`, `isFatal` as accessor) and a new major version.
   Recommended: twins now. Revisit when scriptc accepts generic class chains, or at the next major.
3. **`CallContext.executionChain` type.** Recommended: the static entry declares `ChainInfo`, the main entry
   keeps `MethodsExecutionChain`. Alternative: change the public type to `ChainInfo` for everyone (one
   declaration, but `ctx.executionChain.methods` stops type checking for Node users).
4. **A one-command wrapper (`mion build-native`)?** Recommended: no, document the three commands, keep
   `pnpm miondevx native build` for this repo. Add a wrapper when the flag set has settled.
5. **Where scriptc is installed in this repo.** Recommended: its own folder outside the workspace
   (`container/native-e2e/_deps/scriptc/`). Alternative: a root dev dependency plus `allowBuilds`, simpler but
   650 MB for every contributor and job.
6. **Shutdown takes 1.5 to 1.9 s natively.** Not explained. Recommended: keep `server.close` then
   `process.exit(0)`, test with a 5 s bound, and try `server.closeAllConnections()` first during implementation
   (check it is declared in scriptc's types). The benchmark harness kills without waiting, so it is not blocked.
7. **No response `'error'` listener.** Recommended: leave it out and add a test that a client closing mid-reply
   does not end the process (run in the native lane).
8. **Release age.** 0.4.17 is allowed from 2026-12-26. Recommended: if implemented earlier, add the dated
   exclude entries in the scriptc folder's own policy file only, never in the root one.
9. **Strictest flags for user projects.** Recommended: fix the closure so any flag set works (Plan step 4). If
    the run-types part proves large, ship with `strict` documented as the supported set and keep the test red
    behind a todo-free skip list of files, each with its count.
10. **Assumptions about the generated router**, taken from the static router work's plan, to re-check when it
    merges: the table shape (`buildVersion`, `run`, `chains` with `id`, `path`, `readsBody`,
    `declaredBodySize`, `members`), `StaticRun` taking two `RawHandle` arguments, that generated files import
    by package name from `@mionjs/router`, and `RpcError` and `HeadersSubset` from `@mionjs/core`, that the
    routes module ends with the three appended lines, that the reply is `response.rawBody`, that its error
    slots are typed `AnyRpcError`, and its refusal list. If its helpers import a name the static entry does
    not export, add the export here, never a second copy.
11. **Top-level `await` in the server entry** was not tested under scriptc. Recommended: test it first; if it
    is refused, the entry calls an `async function main()` and the docs example shows that.
12. **Error data that shares a member with `ErrorData`.** `{parseError: string; userId: number}` passes the
    TypeScript bound although `userId` is not declared. Recommended: the new build error
    (`static-rpc-error-data-undeclared`) checks member by member, so it catches this too.

## Out of scope

- The benchmark lane: lane row, image changes, memory and startup charts.
- The `Int32` mapping.
- Bun precompiled binaries.
- A native build of any other adapter.
- Making the dynamic router compile: groups F, G, H of the blocker table stay. A static build never loads them.
- Batches, `mionFetchMetadata`, `mionSyncRoutes`, the `compact` and `mutate` parsers in a native build.
- HTTPS (out of version 1, accepted by the user), HTTP/2, the Vite dev host (`asMiddleware`).
- Cross-compiled and macOS or Windows binaries in CI. Linux x64 only.
- A `mion build-native` command.
- Removing the per-request header copies, any speed work.
- Fixing scriptc. Bugs are reported upstream with the probe files.

## Done when

- `@mionjs/core` and `@mionjs/router` have static entries selected by the `scriptc` export condition, with twins
  only for the error classes, `HeadersSubset`, the headers class and the router helpers (made here), and the
  types file and the error step (made by the static router work, extended here). The parity specs prove each
  twin equal to its original except for the listed, tested differences.
- Both router entries export `headersSubset`, `RawHandle`, `ThrownErrorsWire`, the typed
  `recordUndeclaredError(ctx, key, err: Error)` and every typed step the generated files import; both core
  entries export `ErrorData` and `AnyRpcError`. The contract test proves it.
- `ErrorData` holds `typeErrors`, `parseError`, `deserializeError` and `methodId`, takes a program's own members
  by declaration merging, and every "any mion error" slot is typed `AnyRpcError`. Undeclared error data fails
  `mion compile` with `static-rpc-error-data-undeclared`.
- `error.name` is the literal `'Error'` in both the shared class and the twin, with its test and its docs line.
- The shared refactors are in, and every existing suite of core, router and the adapters passes unchanged.
- `@mionjs/platform-scriptc` exists with the API above, a thin README, and its unit suites green on Node.
- The export maps ship TypeScript for scriptc, Node and bundlers resolve as before, and the pre-publish consumer
  lane is green.
- The closure and its type imports pass the strictest type check, or Open question 9's fallback is written
  down with counts.
- `pnpm miondevx native setup` installs the pinned scriptc outside the workspace; `pnpm miondevx native build`
  builds `bench/apps/mion/server-scriptc.ts` into `dist/server-scriptc`.
- The gate passes on the closure fixture, the bench entry and the chain app entry: `scriptc coverage --tier
  static-only --fail-on blockers` exits 0, the report has no `in dynamic tier` line, and the only checked
  conversions are the three allowed kinds. No allow list exists.
- The static entries, the adapter and the fixtures hold no `any` and no `unknown`, enforced by the lint block,
  the closure guard and the strictest tsc flags. E1 and X1 are the only named exceptions, each with its test.
- The adapter writes `responseText(response)` and hands raw middlewares `ScriptcRequest` / `ScriptcResponse`.
- With `MION_SCRIPTC_BIN` set, the binaries of both apps answer every corpus row like both Node servers, byte
  for byte, and the listed native-only rows match their asserted `typed-parse-error` answers. Without it, the
  Node-only half runs and `pnpm test` is green.
- The memory, startup and size table is printed and pasted in the PR text.
- The `native-e2e` label runs the lane, with the scriptc folder cached, and the release gate runs it too.
- The Node-side closure guards are in `repo-contracts.test.ts` and the negative control was seen failing.
- Docs listed above are updated, including the corrected line in the general plan.
- `pnpm test`, `pnpm run lint`, `pnpm run check:tree`, `pnpm run check:builds` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
