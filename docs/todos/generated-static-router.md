---
type: feature
spec: full-plan
status: ready
created: 2026-12-02
---

# Generated static router: body parser file and calling file

Part 4 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 4 and
blocker 1 "Handler calls". This is the first goal of that plan.

Paths are from the repo root. `router/` means `packages/rpc-router/src/`, `resolver/` means
`ts-go-runtypes/pkg/compiler/resolver/`.

Words used here:

- **Chain**: the ordered list of middlewares and the one route that run for a route call.
- **Member**: one entry of a chain (a route or a middleware).
- **Static build**: a build in the `static` emit mode. Generated functions are plain typed functions, and
  `mion.route()` gets no injected functions.
- **Dynamic router**: today's runtime. It builds chains at start and runs them in one generic loop.
- **scriptc**: the Vercel Labs TypeScript to native compiler (v0.4.17 here). No JS engine inside.

It builds on three other pieces of work. Each is named by what it does, the plan below uses their outputs:

- **Wire types.** `<genDir>/types/w/<id>.ts` exports `W_<id>` (exact wire type) and `WP_<id>` (safe `JSON.parse`
  target: an enveloped union is `[number, unknown]`, a tuple with an optional or rest slot is `unknown[]`).
- **Full chain at build time.** `<genDir>/api/chain.json` lists, per `initRoutes` call, every member (raw, private,
  start, end, internal ones) and every route's ordered chain, with `complete: false` when a chain cannot be proven.
- **Static function emit.** Emit mode `static`. Module `<genDir>/types/<fnHash>_<typeId>.ts` exports plain typed
  functions. Validators export a typed core named `<fnHash>_<typeId>` and an `unknown` boundary named
  `__rt_<fnHash>_<typeId>`. Every other family exports one function named `__rt_<fnHash>_<typeId>`. Only the
  `clone` JSON strategy exists. `<genDir>/static-sites.json` lists the function names per marker slot of each
  route helper call.

## Problem

The dynamic router cannot be compiled by scriptc, and in a static build it cannot even start:

- It calls `executable.handler(context, ...params)` with `params: any[]` (`router/dispatch.ts:237`, `:247`).
  scriptc refuses a spread of `any[]` into fixed params.
- Every member sits in one slot typed `methodCaller: (...args: any[]) => any` and `handler: H`
  (`router/types/remoteMethods.ts:13-15`). scriptc refuses functions of different signatures in one slot.
- Functions come from the injected marker payload through a string registry
  (`packages/core/src/runtypes/mionAdapter.ts:206-243`). A static build injects none, so `initRoutes` throws
  `MissingRtFnsError` (`router/lib/reflection.ts:103-110`).
- The body is parsed once, untyped: `JSON.parse(context.request.rawBody as string)`
  (`router/routes/serializer.routes.ts:36`).

Wanted, from the general plan:

- a generated **body parser file**: per route, `JSON.parse(raw) as <full body wire type>`, where the body is
  `{"<memberId>": [params...]}` for every chain member with typed params;
- a generated **calling file**: one function per route that gets the context and the parsed params and calls each
  handler with its exact arguments;
- a way for that file to reach handlers that are written inline in `mion.route(...)`.

## What the runtime does today (what generated code must match)

| Step | Where | Rule |
| --- | --- | --- |
| Pick the runner | `router/dispatch.ts:58-66` | `alwaysAwait` on: async loop. Off: sync loop that hands over at the first async member |
| Skip rule | `dispatch.ts:108`, `:143` | once `response.stopped`, only `alwaysRun` members run |
| Await rule | `dispatch.ts:115`, `:144` | a member is awaited when `alwaysAwait` is on or the build says it is async |
| Promise backstop | `dispatch.ts:164-170` | first run of a "sync" member: a returned promise flips it to async |
| A throw | `dispatch.ts:122-125`, `router/lib/dispatchError.ts:70-83` | recorded under the member id in `@thrownErrors`, status 422 unless the error has one, header `x-rpc-error`, chain stops |
| Result | `dispatch.ts:173-205` | `undefined`: nothing. Returned `FatalError`: stays in the body, chain stops (status 400 default). Native `Error`: treated as thrown. `HeadersSubset` from a member that declares one: written as response headers. Else `response.body[id] = result` |
| Raw member | `dispatch.ts:209-219` | `handler(context, rawRequest, rawResponse, opts)`, a returned error is recorded like a thrown one (`:179-183`) |
| Params read | `dispatch.ts:286-324` | own key only. Falsy value: no params. Truthy non-array: `serialization-error` "params must be an array". Decode throws: `serialization-error` "can not deserialize". `RangeError`: `request-nesting-too-deep` (`:328-339`). Decoded params are written back to `request.body[id]` (`:306`) |
| Sanitize | `dispatch.ts:254-265` | only with `sanitizeParams` and a live `formatTransform`. A throw keeps the raw params |
| Validate | `dispatch.ts:341-361` | fails: `validation-error` with `typeErrors` |
| Headers member | `dispatch.ts:221-238` | order: params decode and sanitize, read declared header names, `trustedHeadersSubset`, validate headers (`:363-375`), validate params, call `handler(context, headersSubset, ...params)` |
| On-demand member | `router/router.ts:560-568` | `onEveryCall` runs always, the handler only when `request.body[id] !== undefined` |
| Body parse | `serializer.routes.ts:26-70` | skipped when `!readsBody` or stopped. No raw body: tries `?data=` (`:73-80`, `router/lib/queryBody.ts`). Size check (`:86-96`). Invalid JSON: `parsing-json-request-error`. Array body: rebuilt as `{[routeId]: body}` (`:53-58`). Not an object: `invalid-request-body`. Then `rawBody = ''` when `releaseRawBody` (`:69`) |
| Response | `serializer.routes.ts:102-141` | per member with return data and an own key in the body: encode, unless the encoder is a noop or the value is an undeclared `RpcError` (`:111-113`, `:155-161`). A failing encode is recorded (`:143-153`). Then `@thrownErrors` is added and encoded with the internal route's encoder (`:130-140`) |
| Not found | `router/router.ts:477-495`, `router/routes/errors.routes.ts:42-57` | chain `[thrower, ...start, ...end]`, `readsBody: false`, the thrower's error lands under `mion@notFound` |
| Platform error | `dispatch.ts:75-89` | error recorded first, then the chain runs: only `alwaysRun` members do work |
| Adapter contract | `packages/platform-node/src/mionHttp.ts:132`, `:140`, `:176-177`, `:261` | `resolveExecutionChain`, `chain.maxBodySize`, `createContextFromChain`, `dispatchMaybeSync`, then `JSON.stringify(response.body)` |

## scriptc experiments (0.4.17, Linux x64)

Files: `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/srouter/`. Scratch only, they
may be gone. `proto/` is the hand-written prototype of the design below, `gen/` is a real
`mion compile --emit-mode ts` of the bench app (it gave the real type ids used in the examples).

### The prototype (`proto/`)

- `src/router.ts`: stand-in for `@mionjs/router`. Same definition shapes (`RouteDef<H>` keeps `handler: H`), the
  static seam, and the shared steps of the plan.
- `src/routes.ts`: nested routes, **inline handlers**, a headers middleware, a params middleware, a raw
  `alwaysRun` middleware, an async route with `(order: Order, note?: string, ...tags: string[])` where `Order`
  holds a `Date` and an enveloped union, a void return. At the end, the three lines the build appends.
- `gen/bodies.generated.ts`, `gen/calls.generated.ts`: the two generated files, written by hand.
- `gen/fns.ts`: stand-ins for the static function modules and the `t/` and `w/` modules.
- `src/main.ts`: 14 requests (valid, bare array body, wrong types, non-array params, `null` params, broken JSON,
  a JSON number as body, bad union index, unknown path).

Results:

| Check | Result |
| --- | --- |
| `tsc --strict` | 0 errors. `routes.orders.save.handler(ctx, p[0], p[1], ...(p.slice(2) as string[]))` type checks against the inline handler's own type |
| `scriptc coverage src/main.ts` | **284 of 284 statements static (100%), 0 blockers.** `--fail-on blockers` exits 0 |
| Dynamic tier | 31 statements: the shared result step (takes `unknown`), the loose body path, the optional + rest tuple |
| Dynamic slots (SC6104) | 7, all from one type: the params tuple with an optional and a rest slot (`[order, note?, ...tags]`). A route with fixed params has none |
| Checked conversions | 19: the typed `JSON.parse` targets, the `unknown` result, the union payload casts |
| Build and run | binary 1,292,408 bytes. 17 of 20 output lines equal the Node run |
| The 3 lines that differ | by design, see "The typed parse error" in the plan. Natively the typed parse refuses `"id":"x"` and `[5]` before any mion code runs |
| Type-only import cycle | generated file imports a type from the routes module, the routes module imports a value from the generated file: compiles, runs |

### Findings

- **F1. A generic helper held as a value loses the handler type.** `const route: RouteHelper = (handler, …) => …`
  returned inside an object (the shape of `router/lib/handlers.ts:23-37` and `router/router.ts:216-223`) compiles
  until a handler returns an anonymous object type: SC1090 "passing this argument across the erased generic
  boundary". Probes `proto/probe/g1`, `g2`, `g4`, `g5` all fail, a **class method** (`g3`) is 100% static. A
  handler that returns a named interface passes in every shape.
- **F2. `HeadersSubset` is refused.** Its `headers` field is a mapped type over a type parameter
  (`packages/core/src/headers.ts:15-16`): SC2001 (`probe/h1`, also `Record<R, string>`, `h3`). A class generic
  over the record (`class HS<H extends Record<string, string>>`, `h2`) is 100% static.
- **F3. An object literal method with optional params is refused** (SC1090). `initRoutes(routes, buildVersion)`
  is written that way (`router/router.ts:225`).
- **F4. Under Node the typed parse checks nothing.** The first prototype let the body `7` through to the route.
  The parse step must keep today's "not an object" check after the typed parse.
- **F5. Passing a class instance to a validator typed with the structural `T_<id>` copies it natively** (SC6001).
  Harmless for a headers check, noted for the header step.

F1 to F3 are in the router and core packages, not in generated code. See Plan step 9.

## Decisions

1. **Switch: the `static` emit mode.** No new option. A static build whose program calls `initRoutes` always
   writes the static router, because the dynamic router cannot start there (Problem). Other modes never write it.
2. **Node and Bun run the same files.** The generated tree is plain TypeScript: Node runs it by type stripping,
   scriptc compiles it. One behaviour, tested under Node against a `both` build of the same source.
3. **Two files, three layers.**
   - `<genDir>/router/bodies.generated.ts`: body types and typed parse functions, one set per route.
   - `<genDir>/router/calls.generated.ts`: one caller per member, one runner per route, one switch over the
     chain id.
   - Why per-route parse functions and not one switch that returns the body: a switch has one return type, so
     every arm would go through `unknown` and be converted back (a checked conversion natively). The one big
     switch is kept where every arm has the same type: the runner switch.
   - Why one caller per member: a middleware that sits in 200 chains is written once, not 200 times.
4. **Injection: the generated file takes the typed routes object.** Details and the rejected options in step 5.
5. **Generated code is thin.** It holds only what needs per-route types: the typed parse, the decode call, the
   validator calls, the handler call, the encode call. Every rule of the table above lives in shared helpers in
   the router package, used by BOTH routers, so the two cannot drift.
6. **Nothing falls back to the dynamic path.** It does not exist in a static build. What v1 cannot do is a build
   error (step 8).
7. **A body the native typed parse refuses gets its own marked error** (decided by the user): error type
   `typed-parse-error`, so a client can tell "wrong layout, caught by the typed parse, one path, scriptc's
   wording" from "mion's validators said no" (`validation-error`). Native and Node answer differently for such a
   body. That is accepted for now. Details in step 1.

## Plan

### 1. Router package: shared steps (`router/static/chainSteps.ts`, new)

A leaf module: it imports `@mionjs/core`, `router/lib/dispatchError.ts`, `router/constants.ts` and types. Never
`router/router.ts` (that file is the dynamic router). Router options reach it through a small holder it owns
(`setStepOptions`, called by `initRouter`, `router/router.ts:247-259`).

| Helper | Does | Replaces |
| --- | --- | --- |
| `readBody<B>(ctx, empty: B, parse, parseArray, loose): B` | the whole body parse step. Never throws: records under `mionDeserializeRequest` and returns `empty` | `serializer.routes.ts:26-70` |
| `looseMember<W>(src, ctx, id, cast): W \| undefined` | one member of an untyped body: own key, falsy is absent. Non-array: the "params must be an array" error. Failed cast: `typedParseError(id, err)`. Both are stored in `request.paramErrors` | part of `dispatch.ts:286-300` |
| `typedParseError(id, err): TypedParseError` | builds the marked error from the caught `TypeError` | new |
| `memberParams<W>(ctx, id, wire): W \| undefined` | throws the stored `paramErrors[id]`. Falsy: `undefined`. Non-array: the "params must be an array" error | `dispatch.ts:286-300` |
| `decodeParams<W, T>(id, wire, decode): T` | calls `decode`, maps a throw to the "can not deserialize" or "nested too deep" error | `dispatch.ts:302-323`, `:328-339` |
| `sanitize<T>(params, transform): T` | calls `transform`, a throw returns `params` | `dispatch.ts:254-265` |
| `validateParams<T>(id, params, isType, typeErrors)` | throws `validation-error` | `dispatch.ts:341-361` |
| `missingParams<T>(id, typeErrors)` | the `validation-error` for an absent member with required params (today `validate([])`) | `dispatch.ts:292`, `:341-361` |
| `readHeaders(ctx, names)` and `validateHeaders<T>(id, subset, isType, typeErrors)` | the header map and its check | `dispatch.ts:228-234`, `:363-375` |
| `applyResult(ctx, id, hasReturnData, headersReturn, result: unknown): boolean` | the result rules. True when the value was stored in the body | `dispatch.ts:173-205` |
| `encodeReturn<T, W>(ctx, id, value: T \| undefined, encode, isType)` | encode one stored value, skip an undeclared `RpcError`, record a failing encode | `serializer.routes.ts:111-128`, `:143-161` |
| `finishBody(ctx)` | content type, `@thrownErrors` and its encode | `serializer.routes.ts:106`, `:130-140` |
| `throwNotFound(ctx, chainId)` | records the thrower's error under the chain id | `errors.routes.ts:42-57` |
| `rawOptions()` | the router options a raw handler gets as 4th argument | `dispatch.ts:218` |

- `recordUndeclaredError`, `markResponseFailed`, `endChain` stay where they are (`router/lib/dispatchError.ts`),
  already a leaf.
- **The dynamic router is rewritten on top of the same helpers.** `runRouteOrMiddleware`, `runHeadersMiddleware`,
  `applyResult` (`dispatch.ts`) and `deserializeRequestBody`, `prepareBodyForJson` (`serializer.routes.ts`) call
  them. No error text or status is written twice. This is a refactor with no behaviour change: the existing router
  suites are the gate.
- `readBody` details:
  - order as today: `readsBody` / stopped check, `?data=` read, size check, body type switch.
  - string body: first non-space char `[` picks `parseArray`, else `parse`. Inside one `try`.
  - after a typed parse that did not throw: `parsed === null || typeof parsed !== 'object'` is still checked
    (finding F4).
  - the typed parse threw: `JSON.parse(raw)` again, untyped. That throw is the `parsing-json-request-error`.
    A non-object is `invalid-request-body`. An object goes to `loose`.
  - an already parsed object body (`SerializerModes.json`, used by `dispatchRoute` callers and the gcloud
    adapter) goes straight to `loose`. An array one is wrapped first.
  - then `request.body = parsed` and `releaseRawBody`.
- **The typed parse error (the marker).**
  - New type in `packages/core/src/errors.ts`, beside `ValidationError` (`:16-21`):

```ts
export interface TypedParseErrorData {
  /** The native parser's own message: one path, its wording. Example: `expected number at $[0].id, got string` */
  parseError: string;
}
/** Raised only by a native build: the typed JSON parse refused the layout of a member's params before any validator ran. */
export type TypedParseError = RpcError<'typed-parse-error', TypedParseErrorData>;
```

  - The marker is the error `type`, `'typed-parse-error'`. It is what the client already switches on
    (`packages/rpc-client/src/dispatch.ts:285`), it is what the `x-rpc-error` header carries
    (`router/lib/dispatchError.ts:39-48`), and it follows the names of its neighbours (`validation-error`,
    `serialization-error`, `parsing-json-request-error`). No new field on `RpcError`.
  - Exact shape, status 422 like validation (the prototype used `serialization-error` here; the marker replaces
    it):

```ts
new FatalError({
  statusCode: StatusCodes.UNEXPECTED_ERROR,
  type: 'typed-parse-error',
  publicMessage: `Invalid params '${id}', the typed parse refused them.`,
  originalError: err,
  errorData: {parseError: err.message},
});
```

  - Where the `TypeError` is caught, two places, both in shared helpers, never in generated code:
    1. `readBody`: the `catch` around `parse(raw)` / `parseArray(raw)`. For a bare array body the member is the
       route, so the error is built at once with the route id and stored in `request.paramErrors`. For an object
       body the whole-body error does not name the member reliably, so the body is parsed again untyped and handed
       to `loose`.
    2. `looseMember`: the `catch` around `cast(v)` (the generated `v as WP_<id>`, a checked conversion natively).
       This is the `TypeError` that is reported. Its path starts at the member's params (`$[0].id`), not at the
       body.
  - The error is stored, not thrown: `memberParams` throws it at the member's turn, so members before it still
    run and it lands in `@thrownErrors` under the member id, exactly where a validation error lands today.
  - Why the parser's message may go on the wire, when the JS engine's may not (`serializer.routes.ts:38`): scriptc
    names a path and two kinds, never the value. A test pins that with a secret-looking value in the body.
  - **Under Node** the typed parse and the cast check nothing, so this error is never built. The same body is
    decoded and then refused by the validators: `validation-error` with the full `typeErrors` list, byte-identical
    to the dynamic router.
  - Client (`packages/rpc-client`):
    - `src/middlewares/fetchMetadata.ts:33-39` `failedOnWire`: add `'typed-parse-error'` to the list (it means the
      same thing there: the server could not read what the client wrote).
    - `src/dispatch.ts:278-286`: no change. Only `validation-error` goes into the typed response slot; the new
      type takes the `setThrownError` branch like `serialization-error` does.
    - the client error union that lists `ValidationError` gets `TypedParseError` beside it, so `error.type ===
      'typed-parse-error'` narrows and `errorData.parseError` is typed.
- Every helper takes typed function parameters, never `any`. All of them compiled statically in the prototype
  except `applyResult` (its `unknown` input) and the loose path.

### 2. Router package: the static seam (`router/static/staticRouter.ts`, new)

```ts
export type StaticRun = (chainId: string, ctx: CallContext, rawRequest: unknown, rawResponse: unknown) =>
  MionResponse | Promise<MionResponse>;
export interface StaticChain {
  id: string;                        // route id, or 'mion@notFound' / 'mion@batchNotFound'
  path: string | undefined;          // undefined on not-found chains
  readsBody: boolean;
  declaredBodySize: number | undefined;
  members: readonly string[];        // chain member ids, in order: for tools and tests
}
export interface StaticRouter {buildVersion: string | undefined; run: StaticRun; chains: readonly StaticChain[]}
export function setStaticRouter(table: StaticRouter): void;
export function getStaticRouter(): StaticRouter | undefined;
```

- `setStaticRouter` is called by the generated calls file at module load. The build appends an import of that file
  to the module that calls `initRoutes` (step 5), and ES modules run imports first, so the table is there before
  `initRoutes` runs. A second call throws. `resetRouter` (`router/router.ts:178-203`) clears it.
- `initRoutes` (`router/router.ts:225-231`): after `initRouter`, when a table is set, call the new
  `registerStaticChains(table)` in place of `registerRoutes(routes)`:
  - no reflection, no `RemoteMethod`, no `routesById` / `middlewaresById` entries;
  - one `MethodsExecutionChain` per table row in `flatRouter` / `notFoundChains` (`router.ts:85-89`), with
    `methods: []`, `routeIndex: -1`, `path`, `declaredBodySize`, `readsBody`, `maxBodySize` and the new field
    `id`. `applyMaxBodySizeCap` (`router.ts:733-743`) must skip the `methods[routeIndex]` write when `methods` is
    empty; `refreshChainBodyLimits` works as it is;
  - the table's `buildVersion` must equal the injected one, else throw "static router is from another build".
- No table and no injected functions: today's `MissingRtFnsError`, with one more sentence naming the `static`
  emit mode.
- `types/remoteMethods.ts:85-101`: `MethodsExecutionChain` gets `id?: string`. Set for dynamic chains too
  (`router.ts:450`, `:485`).
- `dispatchMaybeSync` (`dispatch.ts:58-66`): first line `const table = getStaticRouter(); if (table) return
  table.run(context.executionChain.id!, context, rawRequest, rawResponse);`. `dispatchRoute`,
  `dispatchWithContext`, `dispatchPlatformError`, `resolveExecutionChain` and `createContextFromChain`
  (`router/callContext.ts:26-76`) work unchanged, so every platform adapter keeps its contract.
- `types/context.ts:49-58`: `MionRequest` gets `readonly paramErrors?: Readonly<Record<string, RpcError<string>>>`,
  set to `undefined` in `createContextFromChain` (keeps one object shape). Only the loose path writes it.
- `index.ts` exports both new files.
- What a static process does not have, and how it fails: `getRouteExecutable`, `getMiddlewareExecutable`,
  `getAnyExecutable` return `undefined`; `context.executionChain.methods` is empty. Nothing in the static path
  reads them. Members that need them are refused at build time (step 8).

### 3. The body parser file

For the bench app (`container/mion-bench/apps/mion/routes.ts:17-25`, real ids from a compile of it):

```ts [.mion/router/bodies.generated.ts]
// GENERATED by mion (the static router). Do not edit.
import {looseMember, type CallContext} from '@mionjs/router';
import type {WP_aurv6FF} from '../types/w/aurv6FF.ts';
import type {WP_gDszA6N} from '../types/w/gDszA6N.ts';
import type {WP_l2PMUTp} from '../types/w/l2PMUTp.ts';
function cast_aurv6FF(v: unknown): WP_aurv6FF {return v as WP_aurv6FF}
function cast_gDszA6N(v: unknown): WP_gDszA6N {return v as WP_gDszA6N}
function cast_l2PMUTp(v: unknown): WP_l2PMUTp {return v as WP_l2PMUTp}
/** hello */
export type Body0 = {hello?: WP_l2PMUTp};
export const empty0: Body0 = {};
export function parse0(raw: string): Body0 {return JSON.parse(raw) as Body0}
export function parseArray0(raw: string): Body0 {return {hello: JSON.parse(raw) as WP_l2PMUTp}}
export function loose0(src: Record<string, unknown>, ctx: CallContext): Body0 {
  return {hello: looseMember(src, ctx, 'hello', cast_l2PMUTp)};
}
/** updateSimpleUser */
export type Body1 = {updateSimpleUser?: WP_gDszA6N};
export const empty1: Body1 = {};
export function parse1(raw: string): Body1 {return JSON.parse(raw) as Body1}
export function parseArray1(raw: string): Body1 {return {updateSimpleUser: JSON.parse(raw) as WP_gDszA6N}}
export function loose1(src: Record<string, unknown>, ctx: CallContext): Body1 {
  return {updateSimpleUser: looseMember(src, ctx, 'updateSimpleUser', cast_gDszA6N)};
}
/** updateUser */
export type Body2 = {updateUser?: WP_aurv6FF};
// … same four lines
```

Rules:

- Routes are numbered in sorted id order. The id is in the doc comment.
- A body type has one **optional** key per chain member that has a params type id, a member with `[]` params
  included (a client may send `hello: []`, and sending `hello: [1]` must still fail validation). Raw members and
  mion's two internal members have no key. Key order is chain order. Keys are quoted when not a safe identifier
  (`'orders/save'`).
- The value is always the **parse form** `WP_<paramsId>`. The exact form `W_` is never a parse target: narrowing a
  parsed exact envelope aborts the process natively.
- One `cast_<paramsId>` per distinct params id, shared by routes.
- `parseArray<N>` is the bare array body: the route's own params.
- For the harder example (step 4) the body type is:

```ts
/** orders/save */
export type Body1 = {auth?: WP_p0; 'orders/tenant'?: WP_p2; 'orders/save'?: WP_p3};
// WP_p3 is unknown[]: the params tuple has an optional and a rest slot
```

### 4. The calling file

Bench app, complete:

```ts [.mion/router/calls.generated.ts]
// GENERATED by mion (the static router). Do not edit.
import {applyResult, decodeParams, encodeReturn, finishBody, memberParams, missingParams, readBody,
  recordUndeclaredError, setStaticRouter, throwNotFound, validateParams} from '@mionjs/router';
import type {CallContext, MionResponse} from '@mionjs/router';
import type {__MionStaticRoutes} from '../../src/routes.ts';
import {empty0, empty1, empty2, loose0, loose1, loose2, parse0, parse1, parse2,
  parseArray0, parseArray1, parseArray2} from './bodies.generated.ts';
import {__rt_A0Qb_VUghorP} from '../types/A0Qb_VUghorP.ts';   // prepareForJson SimpleUser
import {__rt_A0Qb_enCjLh7} from '../types/A0Qb_enCjLh7.ts';   // prepareForJson User
import {__rt_Ky89_aurv6FF} from '../types/Ky89_aurv6FF.ts';   // restoreFromJson [user: User]
import {__rt_Ky89_gDszA6N} from '../types/Ky89_gDszA6N.ts';   // restoreFromJson [user: SimpleUser]
import {OBOg_aurv6FF} from '../types/OBOg_aurv6FF.ts';        // validationErrors core
import {OBOg_gDszA6N} from '../types/OBOg_gDszA6N.ts';
import {OBOg_l2PMUTp} from '../types/OBOg_l2PMUTp.ts';
import {Xhuv_VUghorP} from '../types/Xhuv_VUghorP.ts';        // validate core (return side)
import {Xhuv_aurv6FF} from '../types/Xhuv_aurv6FF.ts';        // validate core
import {Xhuv_enCjLh7} from '../types/Xhuv_enCjLh7.ts';
import {Xhuv_gDszA6N} from '../types/Xhuv_gDszA6N.ts';
import {Xhuv_l2PMUTp} from '../types/Xhuv_l2PMUTp.ts';
import type {T_NOZsBJO} from '../types/t/NOZsBJO.ts';
import type {T_VUghorP} from '../types/t/VUghorP.ts';
import type {T_enCjLh7} from '../types/t/enCjLh7.ts';
import type {WP_aurv6FF} from '../types/w/aurv6FF.ts';
import type {WP_gDszA6N} from '../types/w/gDszA6N.ts';
import type {WP_l2PMUTp} from '../types/w/l2PMUTp.ts';

let routes: __MionStaticRoutes;
export function bindStaticRouter(r: __MionStaticRoutes): void {routes = r}

/** hello */
function m0(ctx: CallContext, wire: WP_l2PMUTp | undefined): T_NOZsBJO | undefined {
  try {
    const w = memberParams(ctx, 'hello', wire);
    if (w !== undefined) validateParams('hello', w, Xhuv_l2PMUTp, OBOg_l2PMUTp);
    const r = routes.hello.handler();
    return applyResult(ctx, 'hello', true, false, r) ? r : undefined;
  } catch (err) {recordUndeclaredError(ctx, 'hello', err); return undefined}
}
/** updateSimpleUser */
function m1(ctx: CallContext, wire: WP_gDszA6N | undefined): T_VUghorP | undefined {
  try {
    const w = memberParams(ctx, 'updateSimpleUser', wire);
    if (w === undefined) throw missingParams('updateSimpleUser', OBOg_gDszA6N);
    const p = decodeParams('updateSimpleUser', w, __rt_Ky89_gDszA6N);
    validateParams('updateSimpleUser', p, Xhuv_gDszA6N, OBOg_gDszA6N);
    const r = routes.updateSimpleUser.handler(ctx, p[0]);
    return applyResult(ctx, 'updateSimpleUser', true, false, r) ? r : undefined;
  } catch (err) {recordUndeclaredError(ctx, 'updateSimpleUser', err); return undefined}
}
/** updateUser */
function m2(ctx: CallContext, wire: WP_aurv6FF | undefined): T_enCjLh7 | undefined {
  // same shape as m1 with aurv6FF / enCjLh7 and routes.updateUser.handler(ctx, p[0])
}

/** hello: mionDeserializeRequest, hello, mionSerializeResponse */
function r0(ctx: CallContext): MionResponse {
  const res = ctx.response;
  const b = readBody(ctx, empty0, parse0, parseArray0, loose0);
  if (!res.stopped) m0(ctx, b.hello);
  try {finishBody(ctx)} catch (err) {recordUndeclaredError(ctx, 'mionSerializeResponse', err)}
  return res;
}
/** updateSimpleUser: mionDeserializeRequest, updateSimpleUser, mionSerializeResponse */
function r1(ctx: CallContext): MionResponse {
  const res = ctx.response;
  const b = readBody(ctx, empty1, parse1, parseArray1, loose1);
  const v1 = res.stopped ? undefined : m1(ctx, b.updateSimpleUser);
  try {
    encodeReturn(ctx, 'updateSimpleUser', v1, __rt_A0Qb_VUghorP, Xhuv_VUghorP);
    finishBody(ctx);
  } catch (err) {recordUndeclaredError(ctx, 'mionSerializeResponse', err)}
  return res;
}
/** updateUser: … */
function r2(ctx: CallContext): MionResponse { /* same shape as r1 */ }
/** mion@notFound: mion@notFound, mionDeserializeRequest, mionSerializeResponse */
function n0(ctx: CallContext): MionResponse {
  throwNotFound(ctx, 'mion@notFound');
  try {finishBody(ctx)} catch (err) {recordUndeclaredError(ctx, 'mionSerializeResponse', err)}
  return ctx.response;
}

export function runStaticChain(chainId: string, ctx: CallContext, rawRequest: unknown, rawResponse: unknown):
  MionResponse | Promise<MionResponse> {
  switch (chainId) {
    case 'hello': return r0(ctx);
    case 'updateSimpleUser': return r1(ctx);
    case 'updateUser': return r2(ctx);
    case 'mion@batchNotFound': return n1(ctx);
    default: return n0(ctx);
  }
}
setStaticRouter({buildVersion: 'aThfzdL9Xfb4', run: runStaticChain, chains: [
  {id: 'hello', path: '/hello', readsBody: true, declaredBodySize: undefined,
   members: ['mionDeserializeRequest', 'hello', 'mionSerializeResponse']},
  // … one row per route, then the two not-found rows with path undefined and readsBody false
]});
```

Notes on the bench output:

- The bench router has `alwaysAwait: false` (`routes.ts:15`) and no async member, so every runner is sync.
- `hello` takes no context (`container/mion-bench/apps/mion/handlers.ts:13`): the call has no arguments. The
  generator passes as many arguments as the handler declares.
- `hello`'s return `{hello: string}` has a noop encoder, so `r0` has no `encodeReturn` line.

The harder example. Source (the prototype's routes, ids shortened to `p0`…`p3`):

```ts
const routes = {
  auth: mion.headersMiddleware((ctx, h: HeadersSubset<'authorization'>): void => {…}),
  orders: {
    tenant: mion.middleware((ctx, tenantId: string): void => {…}),
    save: mion.route(async (ctx, order: Order, note?: string, ...tags: string[]): Promise<void> => {…}),
    log: mion.rawMiddleware((ctx): void => {…}, {alwaysRun: true}),
  },
};
// interface Order {id: number; when: Date; alt: Date | number | string[]}
```

Generated callers and runner (text that was built and run, helper argument lists as in step 1):

```ts
/** auth (headers middleware) */
function m0(ctx: CallContext, wire: WP_p0 | undefined): void {
  try {
    const w = memberParams(ctx, 'auth', wire);
    const hs = readHeaders(ctx, HEADERS_m0) as HeadersSubset<'authorization'>;
    validateHeaders('auth', hs, Xhuv_hdr, OBOg_hdr);
    if (w !== undefined) validateParams('auth', w, Xhuv_p0, OBOg_p0);
    applyResult(ctx, 'auth', false, false, routes.auth.handler(ctx, hs));
  } catch (err) {recordUndeclaredError(ctx, 'auth', err)}
}
/** orders/tenant */
function m2(ctx: CallContext, wire: WP_p2 | undefined): void {
  try {
    const w = memberParams(ctx, 'orders/tenant', wire);
    if (w === undefined) throw missingParams('orders/tenant', OBOg_p2);
    const p = decodeParams('orders/tenant', w, __rt_Ky89_p2);
    validateParams('orders/tenant', p, Xhuv_p2, OBOg_p2);
    applyResult(ctx, 'orders/tenant', false, false, routes.orders.tenant.handler(ctx, p[0]));
  } catch (err) {recordUndeclaredError(ctx, 'orders/tenant', err)}
}
/** orders/save (async) */
async function m3(ctx: CallContext, wire: WP_p3 | undefined): Promise<void> {
  try {
    const w = memberParams(ctx, 'orders/save', wire);
    if (w === undefined) throw missingParams('orders/save', OBOg_p3);
    const p = decodeParams('orders/save', w, __rt_Ky89_p3);       // WP_p3 = unknown[], T_p3 = [order, note?, ...tags]
    validateParams('orders/save', p, Xhuv_p3, OBOg_p3);
    applyResult(ctx, 'orders/save', false, false,
      await routes.orders.save.handler(ctx, p[0], p[1], ...(p.slice(2) as string[])));
  } catch (err) {recordUndeclaredError(ctx, 'orders/save', err)}
}
/** orders/log (raw, alwaysRun) */
function m4(ctx: CallContext): void {
  try {applyResult(ctx, 'orders/log', false, false, routes.orders.log.handler(ctx))}
  catch (err) {recordUndeclaredError(ctx, 'orders/log', err)}
}
/** orders/save: mionDeserializeRequest, auth, orders/tenant, orders/save, orders/log, mionSerializeResponse */
async function r1(ctx: CallContext): Promise<MionResponse> {
  const res = ctx.response;
  const b = readBody(ctx, empty1, parse1, parseArray1, loose1);
  if (!res.stopped) m0(ctx, b.auth);
  if (!res.stopped) m2(ctx, b['orders/tenant']);
  if (!res.stopped) await m3(ctx, b['orders/save']);
  m4(ctx);                                                        // alwaysRun: no stopped check
  try {finishBody(ctx)} catch (err) {recordUndeclaredError(ctx, 'mionSerializeResponse', err)}
  return res;
}
```

The Date and the enveloped union need nothing here: `__rt_Ky89_p3` (restoreFromJson) turns the wire `Order` into
the data `Order`, casting the union payload per index inside the function module.

Generator rules:

- **Members** are numbered in sorted id order, written once. A caller's params: `ctx`, then `wire` when the member
  has a params id, then `rawRequest, rawResponse` for a raw member whose handler declares them.
- **Steps of a typed member**, in this order, each only when the build says it applies:
  1. `memberParams`.
  2. absent params: `paramsRequired > 0` gives `throw missingParams(…)`. Else the decode and validate lines sit
     under `if (w !== undefined)` and the call gets no params.
  3. `decodeParams` with the member's restoreFromJson function. A noop restore is still called: the static emit
     writes it as a typed identity, so `WP` becomes `T` with no cast.
  4. `sanitize` when the member's resolved `sanitizeParams` is on and its formatTransform is not a noop.
  5. headers member: `readHeaders`, `validateHeaders`.
  6. `validateParams` with the **typed cores** of the validate pair (never the `unknown` boundaries: measured 23
     times slower natively on typed data). Skipped when the validator is a noop.
  7. the call, wrapped in `applyResult`. `await` when the member is async or the router has `alwaysAwait`.
- **Arguments** come from the params tuple facts in the chain file (count, required count, rest flag):

| Handler params | Call |
| --- | --- |
| none declared | `h()` |
| context only | `h(ctx)` |
| fixed | `h(ctx, p[0], p[1])` |
| trailing optional | `h(ctx, p[0], p[1])`: a missing slot reads `undefined` |
| rest only | `h(ctx, ...p)` |
| fixed then rest | `h(ctx, p[0], ...(p.slice(1) as <rest element type>[]))` |
| optional then rest | `h(ctx, p[0], p[1], ...(p.slice(2) as <rest element type>[]))` |
| headers member | `h(ctx, hs, …)` with the same rules after `hs` |
| raw member | `h(ctx)`, `h(ctx, rawRequest)`, `h(ctx, rawRequest, rawResponse)` or `h(ctx, rawRequest, rawResponse, rawOptions())`, by declared count. `rawRequest as Parameters<typeof h>[1]` when the parameter is not `any` / `unknown` |

  The rest element type is spelled with the type module of that slot's id.
- **Which functions**: read from the static function emit's site list, by the route helper call of each member:
  `validateUnionKeys` and `validationErrorsUnionKeys` (cores), `restoreFromJsonClone`, `formatTransform` for the
  params slot; `prepareForJsonClone` and `validateUnionKeys` for the return slot; `validate` and
  `validationErrors` for the headers slot. The family names are the `clone` row of `PARSE_MODES`
  (`packages/core/src/constants.ts:81-87`). The router never rebuilds a name from a hash.
- **Member result**: a member with return data returns `T_<returnId> | undefined` (the value when `applyResult`
  stored it). The runner keeps it in a local and hands it to `encodeReturn`. So the encoder gets a typed value
  and nothing is converted back from the body.
- **Runner**: members in chain order.
  - `mionDeserializeRequest` is the `readBody` line, at its place in the chain (a start middleware added before
    it runs before the parse).
  - a member without `alwaysRun`: `if (!res.stopped) …`. With `alwaysRun`: no check.
  - `mionSerializeResponse` is the `try { encodeReturn… ; finishBody } catch` block: one `encodeReturn` per member
    with return data and a live encoder, in chain order.
  - members after it (end middlewares) follow as plain calls.
  - `async function` returning `Promise<MionResponse>` when the router's `alwaysAwait` is on or any member is
    async. Else a plain function returning `MionResponse`. That is the same return kind `dispatchMaybeSync` gives
    today.
- **On-demand member** (rule kept for when one is supported, see step 8): `onEveryCall(ctx)` first, then the
  caller only `if (b['<id>'] !== undefined)`.
- **Not-found runners**: `throwNotFound`, then the start and end members that are `alwaysRun`, then the finish
  block. `readBody` is left out: those chains never read a body.
- **The switch**: one `case` per route id, the batch not-found id, `default` is the not-found runner.
- **The table**: one row per chain. `path` and `declaredBodySize` straight from the chain file.
- Output is deterministic: sorted imports, sorted ids, no timestamps.

### 5. Injection

The open question of the general plan. Three options were tried.

| Option | Verdict |
| --- | --- |
| **1. The generated file exports a function typed against the routes object, the build appends the call** | **Chosen.** Proven under scriptc (experiments). Inline handlers, nested groups and definitions made inside a library function all work, because the handler is read off the object: `routes.orders.save.handler` has the exact type the author wrote (`RouteDef<H>` keeps `handler: H`, `router/types/definitions.ts:25-37`, `types/mionRouter.ts:123-134`) |
| 2. Rewrite each `mion.route(h)` call to pass a generated per-route caller | Rejected. A definition does not know its id or chain (one definition can sit under two keys). The chain would still need a table of callers by id, and callers have different param types: one slot for them is what scriptc refuses. A definition made inside an installed package cannot be rewritten. It adds a slot to every helper signature, which the type budget tracks |
| 3. Require exported handlers and import them by name | Rejected. Most routes are inline, many close over local state, and a factory-made middleware has no export |

How option 1 is written. For `mion.initRoutes(routes)` in `src/routes.ts`, the build appends at the end of that
file (one point insertion, so no existing line moves, like the batch import in `resolver/rpcgen.go:302-322`):

```ts
import {bindStaticRouter as __mionBind} from 'rtrouter:/calls.generated.ts';
export type __MionStaticRoutes = typeof routes;
__mionBind(routes);
```

- The import runs the generated module first (table set before `initRoutes`). The call at the end hands over the
  handlers. A request can only arrive after the module finished loading.
- The generated file imports `__MionStaticRoutes` as a type. The cycle is type-only on one side.
- When the build cannot write these lines, it is a build error (`rpc-static-routes-not-named`), never a guess:
  - the `initRoutes` argument must be an identifier bound at module scope of that file (a `const`, or an import).
    An inline object literal or a call result has no name the type export can use. Fix text: "store the routes in
    a const and pass it".
  - a list given to `addStartMiddlewares` / `addEndMiddlewares` with a handler the chain needs must also be a
    module-scope identifier **in the `initRoutes` module**. It then gets its own lines
    (`export type __MionStaticStart0 = typeof defs; __mionBindStart0(defs);`) and the generated file reads
    `start0.rateLimit.handler`.
- Exactly one `initRoutes` call per program in a static build (`rpc-static-many-routers`). The runtime allows one
  router per process anyway (`router/router.ts:210-214`).

### 6. Go: the generator (`resolver/routergen.go`, new, beside `rpcgen.go`)

- Runs in `opGenerate` after the function modules and the API bundle are written (`resolver/dispatch.go:764-786`),
  only when `sess.opts.EmitMode.EmitsStatic()`.
- Inputs, all already in memory in that pass. It reads no JSON file back:
  - the chain rows of the one router (the data behind `<genDir>/api/chain.json`): members, their kind, ids, param
    facts, `isAsync`, `alwaysRun`, `onDemand`, resolved options, per route `methods`, `path`, `declaredBodySize`,
    the not-found chains, router `alwaysAwait`, and `complete`;
  - the static site rows (the data behind `<genDir>/static-sites.json`), matched to members by the helper call's
    file and position;
  - the wire printer, to know that `WP_<paramsId>` exists and to spell a rest slot's element type;
  - the entry graph, to know which entries are noops (`typefunctions/module.go:578-591`).
- Refuses first, writes nothing and removes `<genDir>/router/` when any holds: see step 8.
- Rendering is two functions, `renderBodiesModule` and `renderCallsModule`, plain string building like
  `renderBatchesModule` (`rpcgen.go:185-226`). The member step list is ONE switch over the member kind (route,
  middleware, headers middleware, raw middleware, internal parse, internal serialize, not-found thrower), one
  function per arm, with a coverage test (the visitor rule in `ts-go-runtypes/AGENTS.md`).
- Constants beside `RpcModuleDir` (`ts-go-runtypes/pkg/constants/constants.go:366-401`): `RouterModuleDir =
  "router"`, `RouterBodiesFile = "bodies.generated.ts"`, `RouterCallsFile = "calls.generated.ts"`,
  `RouterModulePrefix = "rtrouter:/"`.
- `resolver/gendir.go:67-86`: register `{Name: constants.RouterModuleDir, Dir: true}` and add `router/` to the
  bullet line.
- Import paths (`resolver/relimports.go`):
  - generated to `types/`: relative inside the gen dir, `../types/<name>.ts`.
  - user file to the calls file: new `routerImportRE` and `relUserToRouter`, twins of `rpcImportRE` and
    `relUserToRpc` (`relimports.go:18-22`, `:100-108`), applied in `relativizeUserImports` (`:55-88`).
  - calls file to the user file: new `relRouterToUser(genDir, userFile)`. In the compile lane the user file is the
    REWRITTEN copy under the tsconfig outDir (`batchcompile/tstree.go:58-63`), because only that copy has the
    appended type export. `batchcompile` passes the source root and outDir to the session so the generator maps
    the path. In a bundler lane it is the source file.
  - `@mionjs/router` is imported by package name.
- Injection: new `sess.staticRouterReplacements(files)` beside `routerInitReplacements` (`rpcgen.go:302-322`). The
  site is the end of the file holding the `initRoutes` call (found by the chain work's call finder, not by
  `routerinit`, which finds `createMionRouter`). Called from the same place of the transform that calls
  `routerInitReplacements`.
- The whole generate is written with `writeIfChanged` semantics and pruned like `rpc/` (`rpcgen.go:153-165`).
- **Never feeds a type id, a fnHash, the build version or the disk cache key.** It only reads ids the marker
  sites already assigned. It adds no entry to the module graph. No extension point is added.
- No trace rule: no flag, option or fallback is added, so there is nothing to keep. In other emit modes the
  generator does not run and `<genDir>/router/` is removed if present.

### 7. Protocol and devtools

- `ts-go-runtypes/pkg/protocol`: `Response` gets `StaticRouterModule string` (absolute path of the calls file, ""
  when none) and `StaticRouterFiles []string` (the file that gets the appended lines), twins of `BatchesModule` /
  `RouterInitFiles` (`dispatch.go:789-790`).
- `packages/devtools/src/core/protocol.ts:394-396`, `core/resolver-client.ts:277-279`, `:393-394`,
  `core/unplugin.ts:32-33`, `:554`, `:642-643`: carry both fields, add the module path to the generate digest, and
  re-transform the listed file when the module first appears (same rule the batch module has,
  `src/vite/mionVitePlugin.ts:81-86`).
- `packages/devtools/test/protocol-response-keys.test.ts`: the two new keys.
- `mion compile --emit-mode static`: no new flag. `ts-go-runtypes/pkg/cli/cli.go:608` help text gets one line: a
  server program also gets `router/`.
- The mion vite preset does not take `static` (decided by the static function emit work), so only the plain
  adapters and `mion compile` reach this code.

### 8. What v1 does not do, and how it fails

No dynamic path exists in a static build, natively or under Node. So nothing "falls back": each row is a build
error, or it works through the shared helpers.

| Case | v1 | How |
| --- | --- | --- |
| Chain not proven (`complete: false`) | build error | `rpc-static-chain-incomplete`, listing the chain codes already reported. This is the gate the chain work left open |
| Batches (a `batch()` site in the program) | build error | `rpc-static-batches-unsupported`. A request to the batch path answers `batch-unknown-id` through the generated not-found runner |
| `mionFetchMetadata`, `mionSyncRoutes` in a chain | build error | `rpc-static-member-unsupported`. Both read the runtime registry (`router/middlewares/fetchMetadata.ts:55`, `:76`, `syncRoutes.ts:46`) and ship function code a static build does not have. The client uses bundled routes |
| `compact` or `mutate` parser, a class with `serialize` | build error | already refused by the static function emit. No new code here |
| GET `?data=` body | works | `readBody` calls the same `decodeQueryBody` (`router/lib/queryBody.ts:9-18`), the result is a string that goes to the typed parse. Natively it needs `atob`: checked by the opt in scriptc test, owned by the platform part |
| Byte body (`ArrayBuffer`, `Uint8Array`) | same error as today | thrown by `getRequestBodyType` (`router/callContext.ts:99-104`), shared code |
| Already parsed object body | works | the loose path |
| Raw middleware | works | called with its exact arguments. A typed raw request parameter is one cast from `unknown`; whether that cast holds for a native request object is the platform part's proof |
| `getRouteExecutable` and friends called by user code | returns `undefined` | documented |

Listed differences from the dynamic router (each has a test that pins it):

- **Wrong layout, native only** (decision 7). Natively `JSON.parse(raw) as Body` refuses a wrong primitive, a
  missing tuple slot or a wrong nesting. The loose path then finds the member and reports `typed-parse-error`
  under that member, at that member's turn, so earlier members still run as today. Under Node the same body
  passes the parse and fails validation: `validation-error` with the full `typeErrors` list. Same status (422),
  same key, different `type` and `errorData`. Under Node static and dynamic are byte-identical.
  What the native parse does not check (literals, formats, ranges, unknown keys) still reaches the validators
  and is a `validation-error` on both.
- **`request.body`** holds the body as parsed. Decoded and sanitized params are not written back (today:
  `dispatch.ts:260`, `:306`). A typed native record cannot hold the decoded value in the wire slot.
- **A handler that lies about its type** (returns a promise from a declared sync type) is not awaited: the
  promise backstop needs the per-member flag the static router does not keep.
- **A missing optional param** reaches the handler as an explicit `undefined`, not as a shorter argument list.

### 9. Router and core changes the native build needs (findings F1 to F3)

Generated code is proven. The definitions it reads are not yet compilable as mion ships them. The route
definitions DO keep the exact handler type; the helpers' shape is the problem.

- F1: helpers must be class methods for scriptc to keep `H`. `createMionRouter` returns an object of function
  values (`router/router.ts:216-223`) and promises they can be destructured (`router.ts:205-206`).
- F2: `HeadersSubset`'s mapped field type (`packages/core/src/headers.ts:15-16`).
- F3: the `initRoutes` shorthand method with an optional param (`router.ts:225`).

These three need a scriptc-compilable router entry, which is the platform part of the general plan (its blocker 7
is the same packaging question). This todo does NOT change the public helpers. It does two things:

- records the three findings in `docs/scriptc-native-compile-plan.md` under blocker 1, with the probe results;
- its opt in scriptc test (Tests) compiles the generated files against a small stand-in router with class-method
  helpers, kept in the test fixture, so the generated code stays proven while the real entry is built.

See Open question 2.

### 10. Diagnostics

Follow `.agents/skills/add-diagnostic/SKILL.md` steps 1, 2 and 8. Steps 3 to 7 do not apply: these codes come
from no type graph and emit no function.

- New area `rpc-static`: add it to `areas` (`ts-go-runtypes/pkg/diagnostics/catalog.go:267`), a subsystem row in
  `scripts/core/gen-diagnostics-catalog.mjs`, then `pnpm miondevx core codegen all`.
- New `ts-go-runtypes/pkg/diagnostics/codes_static_router.go`. Every row: `Family: FamilyMionRoute`,
  `Level: LevelError`, `Scope: ScopeNotSource`, `Raised: RaisedWholeProgram`, with `Headline`, `Summary`, `Fix`,
  written like the batch rows (`codes_batch.go:41-60`). All fire only in static mode.
- Why `LevelError`: no router file is produced, and a static build without it cannot start
  (`ts-go-runtypes/pkg/diagnostics/AGENTS.md`, question 1).

| Code | When | Args |
| --- | --- | --- |
| `rpc-static-chain-incomplete` | the chain data says `complete: false` | the unproven codes |
| `rpc-static-routes-not-named` | the `initRoutes` argument, or a needed global middleware list, is not a module-scope identifier in the `initRoutes` module | what, reason |
| `rpc-static-many-routers` | more than one `initRoutes` call in the program | the files |
| `rpc-static-batches-unsupported` | the program holds a `batch()` site | first site |
| `rpc-static-member-unsupported` | a chain holds a member v1 cannot run | member id, reason |
| `rpc-static-function-missing` | a member's slot has no row in the static site list, or names a function with no module | member id, family |

### 11. Phasing

Each step is its own reviewable change, tests with it.

1. Shared steps (plan step 1) and the dynamic router moved onto them. Needs nothing else. Gate: the existing
   router suites, unchanged.
2. The static seam (step 2) with a hand-written table in tests.
3. The generator, both files, golden tests (steps 3, 4, 6). Needs the chain data and the wire modules.
4. Function names from the static site list, injection, protocol and devtools (steps 5, 7). Needs the static
   function emit.
5. Refusals and diagnostics (steps 8, 10).
6. Parity corpus, fuzz lane, opt in scriptc test, docs.

## Tests

### Router package (`packages/rpc-router/test/`)

- `static/chainSteps.spec.ts` (new): every helper of step 1, one case per row of the "today" table: falsy and
  non-array params, decode throw, `RangeError`, sanitize throw, validation failure, every `applyResult` branch
  (undefined, declared `FatalError`, plain `RpcError`, native `Error`, `HeadersSubset`, raw member returning an
  error), encode skip for an undeclared error, encode throw, every `readBody` branch (stopped, no body, `?data=`,
  oversized, broken JSON, non-object, bare array, parsed object, loose member errors).
- The marker, in the same file, driven with a `parse` / `cast` stub that throws a `TypeError` (how the native
  parse behaves, so the path is tested under Node too):
  - object body: the error is `typed-parse-error`, status 422, `x-rpc-error: typed-parse-error`, key = the member
    id, `errorData.parseError` = the stub's message, `publicMessage` is the fixed text;
  - bare array body: the same, under the route id;
  - a member before the bad one still ran, a member after it did not, an `alwaysRun` one did;
  - two bad members: the first one in chain order is reported first, an `alwaysRun` bad one is reported too;
  - a `cast` that throws something that is not a `TypeError` is still reported as `typed-parse-error` (a cast has
    no other way to fail).
- `packages/core/test`: `TypedParseError` type test (the type narrows by `type`, `errorData.parseError` is a
  string).
- `packages/rpc-client/test`: a response with `@thrownErrors: {<id>: typed-parse-error}` resolves the sub request
  with that error, typed; `failedOnWire` counts it.
- `static/staticRouter.spec.ts` (new): a hand-written table and runner. `initRoutes` registers chains without
  reflection; `resolveExecutionChain`, `createContextFromChain`, `dispatchRoute`, `dispatchPlatformError` work;
  wrong `buildVersion` throws; `resetRouter` clears; the body size cap and refresh work on static chains.
- Existing suites that must pass untouched after the refactor of phase 1: `dispatch.spec.ts`,
  `dispatchMaybeSync.spec.ts`, `alwaysAwait.spec.ts`, `asyncGuard.spec.ts`, `endChain.spec.ts`,
  `fatalDispatch.spec.ts`, `notFound.spec.ts`, `maxBodySize.spec.ts`, `routes/serializer.routes.spec.ts`,
  `lib/headers.spec.ts`, `parser.spec.ts`, `recordUnionParams.spec.ts`.
- `packages/private-type-budget`: no new type cost per route (no helper signature changes).

### Parity: static router equals dynamic router

The core guarantee. Lives in `packages/private-test-router-fuzz` (it already has the router, the node adapter,
the plugin and the binary; the router's own test tree must not import a downstream package).

- `test/static/staticParityHarness.ts`:
  1. writes one router shape as source into a temp project inside the package;
  2. runs `mion compile --emit-mode both` and `mion compile --emit-mode static` on it;
  3. starts one Node child per build (the static tree runs by type stripping) and sends the same request list
     through `dispatchRoute`, and for a sample of them through a real socket with `@mionjs/platform-node`;
  4. compares per request, as bytes: status code, the response header list, `JSON.stringify(response.body)`.
- `test/static/staticParity.test.ts`, always in `pnpm test`. Shapes, one case each:
  - the bench app routes as written;
  - every handler kind: route, query, mutation, middleware, private middleware, headers middleware, raw;
  - three nesting levels with pre and post middlewares;
  - `addStartMiddlewares` / `addEndMiddlewares` (before and after the parse and the serialize step);
  - `alwaysRun` on each kind, with an earlier member that throws;
  - params: none, fixed, optional, rest, optional then rest, a `Date`, a `Map`, a bigint, an enveloped union, a
    `[-1, object]` union arm, `T | undefined`, `any`, `unknown`;
  - returns: void, data, a declared `RpcError`, a declared `FatalError`, a `HeadersSubset`, `null`;
  - handlers: sync, `async`, a plain function typed to return a promise, one that throws an `RpcError`, one that
    throws a native `Error`, one that calls `endChain`;
  - router options: `alwaysAwait` on and off, `basePath`, `suffix`, `sanitizeParams`, `releaseRawBody` off,
    `maxBodySizeFactor`; route option `maxBodySize`;
  - the fixture routes of `packages/private-test-server/src/test-server.ts`, minus the members step 8 refuses.
- Request list per shape: valid body, bare array body, parsed object body, GET with `?data=`, empty body, body
  for a member with required params left out, one wrong value per param, params not an array, `null` params,
  broken JSON, a JSON number, an oversized body, a missing and a wrong header, an unknown path, the batch path,
  and one `dispatchPlatformError` call.
- One case per listed difference of step 8, asserting the exact static answer.
- Negative control: change one error text in a copy of the static tree and check the comparer fails.
- Update `packages/private-test-router-fuzz/AGENTS.md`: it hosts this suite too.

### Golden tests of the generated code

- Go, `resolver/routergen_test.go` (new, beside `rpcgen`'s tests): for a server fixture, the two files equal
  committed golden files under `testdata/`. One fixture for the bench shape, one for the harder example, one with
  every member kind. Plus:
  - `TestRouterGen_EveryMemberKindHasAnArm`: loops the member kinds, fails on a kind with no arm. Break one arm on
    purpose once and watch it fail.
  - one row per argument rule of the call table;
  - noop restore, noop validator, noop encoder each drop their line as specified;
  - sync and async runner selection, `alwaysAwait` on and off;
  - the output is the same on a second run and for a shuffled declaration order of the same routes;
  - `<genDir>/router/` is removed in every other emit mode and when the program has no router;
  - type ids, fn hashes, the build version and every function module are byte-equal with and without the
    generator (compare a static build of a program with and without its `initRoutes` call's module).
  - Marker coverage rule, paired tests: the params id a body type names equals `getRunTypeId<[id: number]>()` and
    equals `getRunTypeId(value)`, and the two forms equal each other.
- Go, one test per refusal of step 8: the code is reported and nothing is written.
- Go, `sourcerewrite` / transform: the three appended lines in `go` and `edits` mode give the same text; add the
  fixture to the mode parity corpus.
- JS, `packages/devtools/test/compile-cli-static-router.test.ts` (new, built like `compile-cli-ts.test.ts`):
  `mion compile --emit-mode static` on a server project writes both files; `strictestTypeCheck`
  (`packages/devtools/test/helpers/typedEmit.ts:42-50`) passes over the whole tree, generated router files
  included; the tree runs under Node and answers a request.
- JS, `packages/devtools/test/vite/`: a plain adapter build in static mode writes the same two files.

### scriptc, opt in

- Not a CI gate here. The platform part of the general plan owns the scriptc install and the real gate.
- `packages/devtools/test/static-router-scriptc.test.ts` runs only when `MION_SCRIPTC_BIN` points at a scriptc
  binary, else it is skipped. The variable is documented in `.agents/docs/env-vars.md`.
- For the bench shape and the harder example: generate the two files, put them beside the stand-in router with
  class-method helpers (step 9), run `scriptc coverage --fail-on blockers`, build, run the request list, and
  compare with the Node run of the same tree: equal for valid requests.
- The marker, natively, one request per kind of layout fault (wrong primitive, missing tuple slot, extra tuple
  slot, object where an array is expected, wrong union envelope length): the binary answers `typed-parse-error`
  under the right member with a `parseError` that holds a `$` path, and the Node run of the same tree answers
  `validation-error` (or `serialization-error` for the envelope) for the same body. A body with the value
  `"s3cr3t-value"` at the faulty position: the native answer does not contain that text.
- Faults the native parse does not check (a wrong literal, a format, an unknown key): both answer
  `validation-error` with equal bytes.
- It keeps the three findings as guards: a helper held as a value (F1), the mapped `HeadersSubset` (F2), the
  optional-param shorthand method (F3) are each compiled once and must still be refused. When scriptc starts to
  accept one, the test fails and the stand-in can go.

## Docs

- `container/website/content/01.rpc/02.server/01.routes.md`: new section "Static Router": what a static build
  generates, the two files, that routes must be stored in a const passed to `initRoutes`.
- `container/website/content/01.rpc/02.server/02.middleware.md`, existing section "Execution Chain": where global
  middleware lists must sit for a static build, and that `mionFetchMetadata` / `mionSyncRoutes` are not available
  there.
- `container/website/content/01.rpc/02.server/05.error-handling.md`: new section "Typed Parse Error":
  `typed-parse-error`, when a native build returns it, its `parseError` text, and what a Node build returns for
  the same body.
- `container/website/content/01.rpc/04.client/02.error-handling.md`: the new type in the list of errors a call
  can get.
- `container/website/content/01.rpc/02.server/03.call-context.md`: `request.body` and `request.paramErrors` in a
  static build.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing section "Output Locations" (`:52`): a row
  for `<genDir>/router/`.
- `container/website/content/02.runtypes/07.diagnostics/02.all-diagnostics.md`: the `rpc-static` section, from
  the generated catalog.
- `.agents/docs/architecture.md`, "Request pipeline": two lines. The dispatch rules live in
  `router/static/chainSteps.ts` and both routers call them; a static build runs the generated runners.
- `packages/rpc-router/AGENTS.md`: a rule: a change to a dispatch rule goes into the shared steps, never into
  one router. Keep the file under its size limit (compact-agent-docs skill).
- `docs/scriptc-native-compile-plan.md`: blocker 1's open design point is answered; add findings F1 to F3.
- `docs/FUZZING.md` (lane list in "Running") and the fuzz README of the run-types package: the new lane.
- Could go stale once this merges: the general plan's sentence "Not yet proven under scriptc", the comment at
  `router/dispatch.ts:111-113` about the three callers, `packages/private-test-router-fuzz/AGENTS.md` ("Hosts ONE
  suite").

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

A good candidate. The oracle is cheap and strong: compare to a trusted source, the dynamic router. Read
`.agents/skills/fuzzy-testing/SKILL.md` and `docs/FUZZING.md` first.

- New lane `staticrouter` in the `FUZZ` table of `scripts/miondevx.mjs` (`:79`, model: the `apiids` row at
  `:122`), count based, driven by `MION_FUZZ_ITER`, replay with `MION_FUZZ_SEED`. Test file
  `packages/private-test-router-fuzz/test/fuzz/static/staticRouterFuzz.integration.test.ts`.
- Input maker, seeded with `withSeededRandom` / `mixSeed`:
  - a random router shape: depth 0 to 3, 1 to 5 entries per level, each a route, a middleware of any kind or a
    group, random `alwaysRun`, sync or async, 0 to 2 global lists. If the chain work's shape generator exists by
    then, reuse it; it only draws shapes the runtime accepts.
  - random handler types: params and returns drawn from the type generator of the run-types fuzz core
    (`packages/run-types/test/fuzz/core/typeGen.ts`), unions first, with optional and rest params.
  - handlers are generated echo bodies: they return their params, or throw when a marked param has a marked
    value, so both the result and the error paths run.
  - random bodies per route: a valid one from `createMockDataFn`, one corrupted position from `mutateToInvalid`,
    and `randomJunk`. Plus a random subset of chain members left out, and a random header set.
- Rules:
  - **SR1 same answer.** Status, headers and body bytes of the static build equal the `both` build, for every
    request.
  - **SR2 same text twice.** Two static builds of one shape write the same two files.
  - **SR3 strict types.** The generated tree passes the strictest type check.
  - **SR4 nothing else moved.** Function modules, type ids and the manifest equal the `both` build's ids.
  - **SR5 never crashes.** No request makes either process throw out of `dispatchRoute`.
- Count the rounds that drew an async member, an `alwaysRun` member after a throw, an optional param, a rest
  param and an enveloped union. The run fails when a count is zero.
- Negative controls inside the integration test, like the `apiids` lane: swap two members in a generated runner,
  drop one `stopped` check, change one error text; each must fire SR1.
- Every failure is shrunk and saved as a case of `staticParity.test.ts`.
- Add the lane to `packages/devtools/test/fuzz-lane-contracts.test.ts` and the lane summary in
  `scripts/lib/devx-registry.mjs:148`.

## Out of scope

- The native platform adapter, the scriptc-compilable router entry (findings F1 to F3), packaging of `@mionjs/*`
  for scriptc, the binary recipe and the scriptc CI gate.
- The `Int32` mapping.
- The benchmark lane.
- Batches, the `compact` parser, `mionFetchMetadata` and `mionSyncRoutes` in a static build.
- Removing `typeof` checks the typed parse already did.
- A typed `JSON.stringify` of the whole response. The adapter still stringifies `response.body`.
- Per-param functions that would remove the dynamic slots of an optional or rest params tuple.
- One parse function per params type that joins parse and validate, fails fast and returns the same errors under
  scriptc and under JS. That is a later, separate piece of work. When it lands, `typed-parse-error` and the
  native / Node difference can go.
- A static router in the `code`, `functions`, `both` or `ts` emit modes.

## Open questions

Each has a recommended answer. The plan follows the recommendation.

1. **Wrong layout natively.** DECIDED by the user: a marked error, native and Node may differ for now
   (decision 7). Still open, small: the marker's name. Recommended: `typed-parse-error` with
   `errorData.parseError`, as planned. It says who refused the body and does not collide with
   `parsing-json-request-error` (broken JSON) or the client's own `deserialization-error`.
2. **Who makes the helpers compilable (F1 to F3)?** Recommended: the platform part, as a static router entry with
   class-method helpers and a `HeadersSubset` generic over the header record. Changing `createMionRouter` for
   everyone would break destructured helpers. Until then headers middlewares and anonymous return types compile
   only against the stand-in.
3. **`initRoutes` argument must be a named const.** Recommended: yes, with the build error. The alternative
   (rewriting the call to hoist an inline literal into a const) edits the middle of a user line and moves source
   map columns.
4. **Global middleware lists outside the `initRoutes` module.** The chain work proves them, this plan refuses
   them. Recommended: refuse in v1; later, append the same lines to the module that declares the list.
5. **`request.body` without decoded params.** Recommended: accept and document. Keeping today's write-back would
   need a second untyped copy of the body per request.
6. **`mionFetchMetadata` in a static build.** Recommended: refuse now. A later version can generate a metadata
   table from the build's own data.
7. **`chains[].members` in the table.** It costs a few strings per route in a native binary and is only read by
   tools and tests. Recommended: keep it; drop it if the memory numbers of the benchmark part say so.
8. **Site list as the hand-off.** The static function emit writes the function names per marker slot.
   Recommended: read those rows in memory; if that file is later dropped, derive the names from the chain row's
   ids and the `clone` family row in one Go helper.

## Done when

- `mion compile --emit-mode static` on a server project writes `<genDir>/router/bodies.generated.ts` and
  `calls.generated.ts`, appends the three lines to the `initRoutes` module, and the tree passes the strictest type
  check.
- The static tree of the bench app and of the harder example runs under Node and answers like the `both` build.
- The dispatch rules live once, in the shared steps, and the dynamic router's existing suites pass unchanged.
- The parity corpus passes for every listed shape and request, each listed difference has its pinned case, and
  the negative control fails as it should.
- Golden tests cover both files, every member kind has an arm, and the coverage test proves it.
- Type ids, fn hashes, the build version and the function modules are unchanged by the generator.
- The six `rpc-static-*` codes exist, are errors, and each refusal writes no router file.
- A body the typed parse refuses answers `typed-parse-error` with the parser's path, typed in core and in the
  client; the same body under Node answers as the dynamic router does. Both are pinned by tests.
- The `staticrouter` fuzz lane runs SR1 to SR5 clean at its quick budget, with negative controls; any failure
  found is saved as a corpus case.
- With `MION_SCRIPTC_BIN` set, the opt in test reports zero blockers for both examples and equal output for valid
  requests.
- Findings F1 to F3 are recorded in the general plan.
- Docs listed above are updated.
- `pnpm test`, `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`, `pnpm run check:builds` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
