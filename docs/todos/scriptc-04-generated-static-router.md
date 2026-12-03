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
- **Loose type**: a written `any` or `unknown`.
- **Dynamic tier**: scriptc's slow path for a value whose type is only known at run time.

**Strict rule** (user decision, general plan blocker 6, it overrides anything older): a static build is fully
typed across the whole program. No loose type in user types that reach a route, in generated code, or in mion's
runtime on the static path. A loose type there is a build error in a static build. Other emit modes keep today's
rule. The aim: a build that passes is known to compile fully static under scriptc. No escape hatch is designed
now. Where scriptc truly forces an untyped value, it is a named exception, proven by a scriptc run, of the
smallest scope. There are two, E1 and X1, both accepted by the user ("Named exceptions").

**The gate**, the same everywhere in the native work: `scriptc coverage <entry> --tier static-only --fail-on
blockers` exits 0 AND the report has no `in dynamic tier` line (count 0). `--tier static-only` turns every fall
to the dynamic tier into a blocker. The count catches statements on a runtime-typed value that static-only still
lets through. `--fail-on dynamic` and `--fail-on dynamic-slots` are not used: they only catch likely-hot
functions and one warning code.

**Needs first**, and what can start now. The status is `ready` because phases 1 and 2 of Plan step 11 (the
shared error texts, the strict types, the typed steps, the seam, `responseText`) need nothing and can start
now. Phase 3 (the generator) waits for the wire types and the full chain. Phases 4 to 6 also wait for the static
function emit.

It builds on three other pieces of work. Each is named by what it does, the plan below uses their outputs:

- **Wire types.** `<genDir>/types/w/<id>.ts` exports `W_<id>` (exact wire type) and `WP_<id>` (the fully typed
  `JSON.parse` target, never `unknown`). In a static build:
  - route params (every params root) are an object keyed by position, `{'0': A; '1'?: B; '2'?: C[]}`, for both
    `W_` and `WP_`: an absent optional param is a left out key (no `null`), the rest param is ONE optional array
    member, no params is `{[key: string]: never}`;
  - a union that travels in an envelope is `{i: '<index>', v: <payload>}`, the index a JSON string: `W_` is split
    per index (`{i: '0'; v: string} | {i: '-1'; v: {…}}`), `WP_` too, or `{i: string; v: <its payloads merged
    into one type>}` when merged. Why: scriptc's fast typed JSON parse takes records, optional members and
    unions told apart by a string literal only; a number literal or a tuple always takes its slow untyped route
    (measured on scriptc 0.4.17, `--emit llvm`, by counting `scr_json_parse_schema` calls);
  - a type with no fully typed parse form has no `WP_`, and a static build refuses it.
- **Full chain at build time.** `<genDir>/api/chain.json` lists, per `initRoutes` call, every member (raw, private,
  start, end, internal ones) and every route's ordered chain, with `complete: false` when a chain cannot be
  proven. Per member it also gives `handlerParams` (how many parameters the handler declares), `returnsError`
  (the return type holds an error), and `loose` (a raw request, raw response or context type that is loose).
  A raw member's row has no params or return type id.
- **Static function emit.** Emit mode `static`. Module `<genDir>/types/<fnHash>_<typeId>.ts` exports ONE plain
  typed function, `__rt_<fnHash>_<typeId>`, validators included: `(v: T) => boolean`. No function takes
  `unknown`. Only the `clone` JSON strategy exists.
  - Every route params root also gets the data form `TP_<id>` (in `t/<id>.ts`, beside the user's tuple `T_<id>`):
    the same object keyed by position over the data types, `{'0': T_Order; '1'?: string; '2': string[]}`. The
    rest key is required there, `[]` when the wire left it out. Every function of a params id (validate,
    validationErrors, restore, prepare, the string encoder `(v: TP_<id>) => string` and decoder
    `(v: string) => TP_<id>`) takes or returns `TP_<id>`. Error paths stay positional: slot `i` reports `[i]`,
    rest item `j` reports `[fixed + j]`.
  - `<genDir>/static-sites.json` lists the function names per marker slot of each route helper call. A params
    row is the slot `paramsFns`.
  - It refuses, with its own build errors, every type that has no typed form (step 8).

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
- Every result goes through one untyped step (`applyResult(…, result: any)`, `router/dispatch.ts:173`) into one
  untyped record, `ResponseBody extends Record<string, any>` (`router/types/context.ts:111`), which the adapter
  stringifies (`packages/platform-node/src/mionHttp.ts:261`). Natively that record is the dynamic tier.
- A thrown value is held untyped (`recordUndeclaredError(…, err: any)`, `router/lib/dispatchError.ts:70`).

Wanted, from the general plan and the strict rule:

- a generated **body parser file**: per route, `JSON.parse(raw) as <full body wire type>`, where the body is
  `{"<memberId>": {"0": …, "1": …}}` (params keyed by position) for every chain member with typed params, plus a
  tuple fallback for `{"<memberId>": [params...]}`;
- a generated **calling file**: one function per route that gets the context and the parsed params, calls each
  handler with its exact arguments, and builds and stringifies a response record typed for that route;
- a way for that file to reach handlers that are written inline in `mion.route(...)`;
- no loose type in any of it, and the gate above passing on it.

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
| Params read | `dispatch.ts:286-324` | own key only. Falsy value: no params. Truthy non-array: an object keyed by position becomes the params list (`router/lib/paramsObject.ts`, `paramsFromObject`), anything else is `serialization-error` "params must be an array, or an object keyed by position". Decode throws: `serialization-error` "can not deserialize". `RangeError`: `request-nesting-too-deep` (`:328-339`). Decoded params are written back to `request.body[id]` (`:306`) |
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

Files: `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/`. Scratch only, they may be
gone. `srouter/proto/` is the first hand-written prototype, `srouter/proto2/` is the strict one this plan is
written from, `srouter/gen/` is a real `mion compile --emit-mode ts` of the bench app (it gave the real type ids
used in the examples). Small probes are `rv/sr_*.ts`.

### The first prototype under the gate (`srouter/proto/`)

It parsed the body once typed and once untyped, cast each member from `unknown`, and passed every result through
one `unknown` step. Under the default tier it read 284 of 284 statements static. Under the gate it fails:

| Check | Result |
| --- | --- |
| `scriptc coverage src/main.ts --tier static-only` | 261 of 284 static (91%), 19 statements in the dynamic tier, 3 functions blocked |
| Blockers | the params tuple with an optional and a rest slot (`T_p3`, SC2001, SC2020 on `.slice`); a helper taking that wire type (SC2009) |
| Untyped reads | the `unknown` result read as `Error` / `RpcError`; the untyped `err`; `orders/save: unknown` in a body type; `v: unknown` in every cast function |

Every one of those is designed out below.

### The strict prototype (`srouter/proto2/`)

- `src/router.ts`: stand-in for the static entry of `@mionjs/router`. Class-method helpers, one concrete headers
  class, a `RawHandle` class, the static seam, and the typed steps of plan step 1.
- `src/routes.ts`: nested routes, **inline handlers**, a headers middleware, a params middleware, a raw
  `alwaysRun` middleware that reads the request, an async route with `(order: Order, note?: string, ...tags:
  string[])` where `Order` holds a `Date` and an enveloped union, a route with one optional param that returns
  `SimpleUser | RpcError`, a void return, a handler that throws a plain `Error`. At the end, the three lines the
  build appends.
- `gen/bodies.generated.ts`, `gen/calls.generated.ts`: the two generated files, written by hand as in steps 3
  and 4.
- `gen/fns.ts`: stand-ins for the static function modules and the `t/` and `w/` modules, with params and
  envelopes as tuples (a fixed length params tuple, a union of fixed length tuples, one merged array, a merged
  `[number, …]` envelope). The object forms of the wire types above take their place; the measured findings
  below do not depend on that.
- `src/main.ts`: 24 requests (valid, bare array body, wrong types, non-array params, `null` params, a missing
  member, broken JSON, a JSON number, a bare word, a short optional list, a `null` optional slot, a bad union
  index, a wrong rest item, a missing header, a thrown plain `Error`, a returned declared error, unknown path).

| Check | Result |
| --- | --- |
| `tsc --strict` | 0 errors |
| The words `any` / `unknown` in the two generated files and in the stand-in router | 0 (the only hit is the error type text `unknown-error`) |
| `scriptc coverage src/main.ts --tier static-only --fail-on blockers` | exit 0. **457 of 457 statements static (100%), 0 blockers, no `in dynamic tier` line** |
| `--explain-dynamic` | "0 functions already operate on dynamic values (0 statements)", 0 demotion requests |
| Checked conversions | 26, all of two kinds: a typed `JSON.parse` target (exception E1) and two fixed casts of the prototype (a tuple length arm, the raw handle) |
| Build and run | binary 962,192 bytes. 34 output lines, 26 equal to the Node run of the same files |
| The 8 lines that differ | all are a wrong layout or a missing header: the binary answers `typed-parse-error`, Node answers `validation-error` or `serialization-error`. By decision 7 |
| A secret-looking value at the faulty place (`"id":"s3cr3t-value"`) | not in the native answer: the parser names a path and two kinds |

### Findings

Earlier ones, still true:

- **F1. A generic helper held as a value loses the handler type.** `const route: RouteHelper = (handler, …) => …`
  returned inside an object (the shape of `router/lib/handlers.ts:23-37` and `router/router.ts:216-223`) compiles
  until a handler returns an anonymous object type: SC1090. A **class method** is 100% static
  (`srouter/proto/probe/g1` to `g5`).
- **F2. `HeadersSubset` is refused.** Its `headers` field is a mapped type over a type parameter
  (`packages/core/src/headers.ts:15-16`): SC2001 (`probe/h1`, `h3`). A class holding a plain string record is
  static.
- **F3. An object literal method with optional params is refused** (SC1090). `initRoutes(routes, buildVersion)`
  is written that way (`router/router.ts:225`).
- **F4. Under Node the typed parse checks nothing.** So what kind of JSON document the body is must be decided
  from the text, not from the parse result (step 1, `readBody`).

New in the strict round:

- **F5. A typed parse skips keys the target does not name.** `(JSON.parse(raw) as {a?: P}).a` passes when another
  key of `raw` is wrong, and fails only for `a` (`rv/sr_a1.ts`). So one member can be parsed alone, typed.
- **F6. Broken JSON and a wrong layout are different errors natively.** Broken JSON throws a `SyntaxError`, a
  layout mismatch a `TypeError` (`rv/sr_a1.ts`). Under Node only the first exists.
- **F7. An optional key hides the path.** Parsed as `{a?: P}`, a bad `a` reports `expected array | undefined at
  $.a`. Parsed as `{a: P}` it reports the exact place, `expected number at $.a[0].id` (`rv/sr_a1.ts`,
  `rv/sr_c1.ts`).
- **F8. A function passed where the parameter type differs in optional params is adapted at run time**: 1
  statement in the dynamic tier. A validationErrors function `(v, pth = [], er = [])` passed to a helper typed
  `(v, pth, er) => …` shows it; typed `(v, pth?, er?) => …` it is static (`srouter/proto2/cov.opt.txt`). Helper
  parameter types must repeat the function signatures exactly.
- **F9. `Object.hasOwn(record, key)` inside a generic helper is the dynamic tier.** A `Map` is static
  (`srouter/proto2`, first run: 3 dynamic statements, all from this).
- **F10. A class instance passed to a function typed with a structural object type is adapted at run time**
  (dynamic tier). So the headers validator gets a typed object literal, never the `HeadersSubset` instance.
- **F16. A fixed-shape object passed where a string record is expected is adapted at run time** (12 statements
  in the dynamic tier in the prototype, `srouter/proto2/cov.hv.txt`). So the headers class is built from the
  `Record<string, string>` that `readHeaders` returns, never from the typed object.
- **F11. A base class passed on as its subclass is static**, by `instanceof` and by an `as` cast (`rv/sr_b1.ts`,
  `rv/sr_b2.ts`). So a raw middleware's request needs no untyped value.
- **F12. A declared error in a return type narrows with `instanceof`**, static (`rv/sr_c1.ts`).
- **F13. An array of a union with two object shapes refuses valid data** ("not representable in the target
  union", `rv/sr_r6.ts`). A fixed length tuple with `| null` slots is fine for any shapes (`rv/sr_o6.ts`).
- **F14. `x!` really removes `null` natively.** A later `=== null` test on that value is dead code. Generated
  code never writes `!` on a value that may be `null`.
- **F15. `let routes: R;` read before a write is reported as a "runtime-optional slot"**, report only. It is not
  the dynamic tier and no flag fails on it.

F1 to F3 are in the router and core packages, not in generated code. See Plan step 9.

## Decisions

1. **Switch: the `static` emit mode.** No new option. A static build whose program calls `initRoutes` always
   writes the static router, because the dynamic router cannot start there (Problem). Other modes never write it.
2. **Node and Bun run the same files.** The generated tree is plain TypeScript: Node runs it by type stripping,
   scriptc compiles it. One behaviour, tested under Node against a `both` build of the same source.
3. **Two files, three layers.**
   - `<genDir>/router/bodies.generated.ts`: body types and typed parse functions, one set per route.
   - `<genDir>/router/calls.generated.ts`: one caller per member, one runner per route with its own response
     type, one switch over the chain id.
   - Why per-route parse functions and not one switch that returns the body: a switch has one return type, and
     no one type holds every route's body. The one big switch is kept where every arm has the same type: the
     runner switch.
   - Why one caller per member: a middleware that sits in 200 chains is written once, not 200 times.
4. **Injection: the generated file takes the typed routes object.** Details and the rejected options in step 5.
5. **Generated code is thin, and fixed.** It holds only what needs per-route types: the typed parse, the decode
   call, the validator calls, the exact handler call, the encode call, the typed response record. The generated
   calling file may use a fixed, exact call per route (decided by the user). Error texts and statuses live once,
   in one leaf file both routers read (step 1).
6. **Nothing falls back to the dynamic path.** It does not exist in a static build. What v1 cannot do is a build
   error (step 8).
7. **A body with the wrong layout gets its own marked error** (DECIDED by the user): under scriptc the answer is
   error type `typed-parse-error` with the parser's message. Node answers differently for such a body. That is
   accepted for now. One later, separate piece of work joins parse and validate errors. Details in step 1.
8. **Fully typed** (DECIDED by the user, the strict rule). No untyped holder anywhere: not for the parsed body,
   not for a member that failed its parse, not for a handler result, not for a thrown value, not for the
   response. Each has its typed form below, proven in `srouter/proto2`.
9. **The response is built and stringified by the runner.** Each route has its own response record type. The
   runner fills it, calls `JSON.stringify` on it, and puts the text on the response. The adapter writes the
   text. There is no shared record of every route's results in a static build.
10. **Client and server are always the same build** (DECIDED by the user). So union arm numbers and the exact
    wire forms need no cross-build guard.
11. **Decided by the user in the last pass:** the exceptions E1 and X1 are accepted. Routes must be a named
    const. A global middleware list a chain needs must sit in the `initRoutes` module. `mionFetchMetadata` and
    `mionSyncRoutes` are refused. Every refusal is a proper error: a named mion diagnostic, or a clear, located
    scriptc message quoted in step 8.
12. **Applied, for the user to confirm:** every "any mion error" slot is typed `AnyRpcError`, the base class with
    no type parameters under `RpcError`. `RpcError<string, ErrorData>` is refused natively as such a slot
    (SC1090, `fin/b1.ts`): two instantiations of a generic class are two native classes. And no `withTypes` in
    a static build: types are written on the handlers.
13. **Memory is the goal, not speed** (DECIDED by the user). A typed form that parses a refused body a second
    time, or copies a small array, is fine.

## Plan

### 1. Router package: typed steps and shared errors

Three new files. None imports `router/router.ts` (that file is the dynamic router). None holds a loose type.

**`router/lib/chainErrors.ts`**, a leaf, used by BOTH routers. Every error the request steps build, as one
function each, so no text or status is written twice:

| Function | Error | Replaces |
| --- | --- | --- |
| `paramsNotArray(id)` | `serialization-error`, "params must be an array, or an object keyed by position" | `dispatch.ts:296-306` |
| `cannotDeserialize(id, detail)` | `serialization-error`, "can not deserialize" | `dispatch.ts:311-320` |
| `nestingTooDeep(id, err)` | `request-nesting-too-deep` | `dispatch.ts:328-339` |
| `validationFailed(id, typeErrors)` | `validation-error` | `dispatch.ts:350-358`, `:365-373` |
| `invalidJsonBody(err)` | `parsing-json-request-error` | `serializer.routes.ts:37-45` |
| `invalidRequestBody()` | `invalid-request-body` | `serializer.routes.ts:59-64` |
| `payloadTooLarge()` | `request-payload-too-large` | `serializer.routes.ts:91-95` |
| `prepareFailed(id, err)` | `prepare-for-json-response-error` | `serializer.routes.ts:143-153` |
| `typedParseError(id, err)` | `typed-parse-error` | new |

The dynamic router calls them at the places listed. That is the whole change to the dynamic router here: a
refactor with no behaviour change, gated by the existing router suites. Its own untyped steps stay where they
are: it parses once untyped and keeps one body record, which is right for a JS engine and wrong for scriptc.
Why not one set of step functions for both routers: the steps differ exactly where the types differ (typed parse
per route against one untyped parse, a typed result against `any`, a typed record against one shared record). The
parity corpus and the fuzz lane (Tests) are what keeps the two from drifting.

**`router/static/types.static.ts`**: the strict types the steps and the generated files name. Only what they
touch: `CallContext`, `MionRequest`, `MionResponse`, `RawHandle`, `ErrorWire`, `ThrownErrorsWire`. The work that
builds the native entry of the router extends this same file with the rest (definitions, options, the headers
class). Until then the headers field uses the type the main entry has.

**`router/static/chainSteps.ts`**: the typed steps the generated files call.

| Helper | Does |
| --- | --- |
| `readBody<B>(ctx, routeId, empty: B, parse, parseTuple, parseArray, split): B` | the whole body parse step. Never throws: records under `mionDeserializeRequest` and returns `empty` |
| `splitMember<W>(ctx, id, raw, pick, why, pickTuple, whyTuple): W \| undefined` | one member of a body the whole typed parse refused, or of a body that mixes both params forms. Picks the object or the tuple pair by the member value's first byte. Stores a `typed-parse-error` for the member and returns `undefined` |
| `memberParams<W>(ctx, id, wire: W \| undefined): W \| undefined` | throws the stored error of this member. Falsy: `undefined`. Neither an object nor an array: `paramsNotArray` |
| `absentParams<T>(id, none: () => T, typeErrors): AnyRpcError` | the error for a member with required params that the body does not hold |
| `decodeParams<W, T>(id, wire: W, decode: (w: W) => T): T` | calls `decode`. A `TypeError` becomes `typedParseError`, a `RangeError` `nestingTooDeep`, anything else `cannotDeserialize` |
| `sanitize<T>(params: T, transform: (v: T) => T): T` | calls `transform`, a throw returns `params` |
| `validateParams<T>(id, params: T, isType, typeErrors): void` | throws `validationFailed` |
| `readHeaders(ctx, names: string[]): Record<string, string>` | the declared header names that have a non-empty value |
| `headersFault<T>(id, headers, parse, typeErrors): AnyRpcError` | the error for a missing required header |
| `headersSubset<Required, Optional>(headers: Record<string, string>): HeadersSubset<Required, Optional>` | the object a headers handler gets. One name in both entries: the main entry builds it like `trustedHeadersSubset` (`packages/core/src/headers.ts:39-43`), the native entry with its own class |
| `writeHeaders(ctx, headers: Record<string, string>): void` | a returned `HeadersSubset` written as response headers, own keys only |
| `markReturnedError(ctx, err: AnyRpcError): void` | a returned declared error that is fatal ends the chain and keeps its slot (status 400 by default) |
| `encodeReturn<T, W>(ctx, id, value: T \| undefined, encode: (v: T) => W): W \| undefined` | encodes one result. A throw is recorded with `prepareFailed` |
| `thrownErrorsWire(ctx): ThrownErrorsWire \| undefined` | the `@thrownErrors` record as typed wire objects |
| `finishResponse(ctx, text: string): void` | content type and the finished body text |
| `throwNotFound(ctx, chainId)` | records the not-found error under the chain id |
| `nonError(): Error` | the one place a thrown non-error becomes an `Error` |
| `rawOptions()` | the router options a raw handler gets as 4th argument |

- Function parameter types are written out exactly as the static functions declare them (finding F8):
  `isType: (v: T) => boolean`, `typeErrors: (v: T, pth?: RTValidationErrorPathSegment[], er?:
  RTValidationError[]) => RTValidationError[]`.
- `request.paramErrors` is a `Map<string, AnyRpcError>` (finding F9), set to `undefined` in `createContextFromChain`
  (keeps one object shape). Only `readBody` and `splitMember` write it.

**`readBody`**, in order:

1. `!ctx.readsBody` or `response.stopped`: return `empty`.
2. No raw body: try `?data=` with `decodeQueryBody` (`router/lib/queryBody.ts:9-18`). Still none: `empty`.
3. Size check: `payloadTooLarge`.
4. Look at the first non-space character of the text (finding F4: the same answer under Node and natively):
   - `[`: the route's own params, as a tuple: the tuple fallback (below). `parseArray(raw)` in a `try`. A
     `SyntaxError` is `invalidJsonBody`. Any other throw is the typed parse refusing the layout: store
     `typedParseError(routeId, err)` for the route, return `empty`.
   - `{`: the parse target is picked by the first non-whitespace byte of each member's params value, read by a
     byte scan of the text (no parse). Never by a failed parse: no body is parsed twice to find its form.
     - no value starts with `[`: `parse(raw)`, the object form. The fast path, the only one with a fast typed
       parse under scriptc.
     - every value starts with `[`: `parseTuple(raw)`, the tuple fallback.
     - both kinds: `split(raw, ctx)`, each member by its own first byte.
     - In each, a `SyntaxError` is `invalidJsonBody`. Any other throw: `split(raw, ctx)`, which parses each
       member alone (finding F5) and so finds which member is wrong.
   - anything else: the body is not an object. Parse it once as `number | string | boolean | null`: a throw is
     `invalidJsonBody`, no throw is `invalidRequestBody`.
5. `releaseRawBody`: `request.rawBody = ''`.

- No untyped parse, no second copy of the body. `request.body` stays empty in a static build.
- **The tuple fallback.** A client of a normal build, or one built outside mion, sends params as tuples and
  envelopes as `[index, payload]`, and a static server must answer it. The fallback set is generated apart from
  the fast path and only for params roots and the envelopes inside them: per params id, the tuple parse type
  `WT_<id>` (the normal build's wire form) and its restore function `WT_<id>` to `WP_<id>`, so the callers keep
  one path. This work adds both to the static emit. Under scriptc a tuple target always takes the slow untyped
  route: expected for this set, and a tuple body pays it. The fast path holds no tuple parse target.
- An already parsed object body (`SerializerModes.json`, used by `dispatchRoute` callers and one adapter) is
  turned into text with `JSON.stringify` at the seam (step 2), then takes the same road. It costs one stringify
  and exists only under Node: a native adapter hands over text.

**The typed parse error (the marker).**

- New type in `packages/core/src/errors.ts`, beside `ValidationError` (`:16-21`):

```ts
export interface TypedParseErrorData {
  /** The native parser's own message: one path, its wording. Example: `expected number at $[0].id, got string` */
  parseError: string;
}
/** Raised by a native build: the typed JSON parse refused the layout of a member's params or headers before any validator ran. */
export type TypedParseError = RpcError<'typed-parse-error', TypedParseErrorData>;
```

- The marker is the error `type`, `'typed-parse-error'`. It is what the client already switches on
  (`packages/rpc-client/src/dispatch.ts:285`), it is what the `x-rpc-error` header carries
  (`router/lib/dispatchError.ts:39-48`), and it follows the names of its neighbours (`validation-error`,
  `serialization-error`, `parsing-json-request-error`). No new field on `RpcError`.
- Exact shape, status 422 like validation:

```ts
new FatalError({
  statusCode: StatusCodes.UNEXPECTED_ERROR,
  type: 'typed-parse-error',
  publicMessage: `Invalid params '${id}', the typed parse refused them.`,
  originalError: err,
  errorData: {parseError: err.message},
});
```

- Where the `TypeError` is caught. Always in a step, never in generated code:
  1. `readBody`, bare array body: built at once with the route id.
  2. `splitMember`: `pick(raw)` parses `{<id>?: WP}` and returns the member (`pickTuple` parses `{<id>?: WT}`
     for a value that starts with `[`). When it throws, `why(raw)` (or `whyTuple`) parses the member as required
     only to get the exact path (finding F7), and its error is the one reported. Path example:
     `expected number at $.users/update.0.id, got string`.
  3. `decodeParams`: a restore function ends a payload that does not fit its union index, or a slot of the wrong
     kind, in `x as never`. Natively that is a `TypeError`.
  4. `absentParams`: `none()` is `JSON.parse('{}') as TP_<id>`, or `'{"<rest>":[]}'` with a rest param (the
     rest key is required in `TP_`). Natively that throws for params with a required key, and the answer is
     `typed-parse-error`. Under Node it returns the empty params, and the answer is `validationFailed(id,
     typeErrors(<empty>))`, the same errors the dynamic router gives for its empty list (`dispatch.ts:285-294`):
     error paths stay positional.
  5. `headersFault`: `parse(JSON.stringify({headers}))` as the member's headers type. Natively it throws for a
     missing required header. Under Node it returns the object, and the answer is `validationFailed` with the
     validator's own list.
- The error is stored, not thrown, in cases 1 and 2: `memberParams` throws it at the member's turn, so members
  before it still run and it lands in `@thrownErrors` under the member id, exactly where a validation error lands
  today.
- Why the parser's message may go on the wire, when the JS engine's may not (`serializer.routes.ts:38`): scriptc
  names a path and two kinds, never the value. A test pins that with a secret-looking value in the body.
- **Under Node** the typed parse checks nothing, so cases 1, 2, 4 and 5 never build this error: the same body is
  decoded and then refused by the validators with the full `typeErrors` list, byte-identical to the dynamic
  router. Case 3 can happen under Node too: see the listed differences in step 8.
- Client (`packages/rpc-client`):
  - `src/middlewares/fetchMetadata.ts:33-39` `failedOnWire`: add `'typed-parse-error'` to the list (it means the
    same thing there: the server could not read what the client wrote).
  - `src/dispatch.ts:278-286`: no change. Only `validation-error` goes into the typed response slot; the new
    type takes the `setThrownError` branch like `serialization-error` does.
  - the client error union that lists `ValidationError` gets `TypedParseError` beside it, so `error.type ===
    'typed-parse-error'` narrows and `errorData.parseError` is typed.

**Errors: one typed path from a throw to the response.**

1. Every generated caller ends in `catch (e) {recordUndeclaredError(ctx, '<id>', e instanceof Error ? e :
   nonError())}`. The binding has no annotation (TypeScript allows only a loose one there) and is narrowed in the
   same expression (exception X1, 0 dynamic statements).
2. `recordUndeclaredError(ctx, key, err: Error)`, typed form in new `router/static/dispatchError.static.ts`: an
   `RpcError` is kept, a plain `Error` becomes the `unknown-error` `FatalError` of
   `router/lib/dispatchError.ts:70-83`. Then the same marks: fatal, header, status, `stopped`, and the error
   stored under the key in `request.thrownErrors`, typed `Record<string, AnyRpcError>`.
   The main entry keeps its own file; both export the same name, so generated code imports one name.
3. `thrownErrorsWire(ctx)` copies each stored error into an `ErrorWire` object: `type`, `publicMessage`, `id`
   and `errorData` when set. Exactly the fields the dynamic router's encoder writes for an `RpcError`
   (`packages/core/src/errors.ts:88-103`, enumerable members only). A parity case pins it.
4. The runner puts that record under `@thrownErrors` in its response record and stringifies it (step 4).

- `errorData` needs ONE declared type on the static path. It must hold what mion itself writes there:
  `typeErrors: RTValidationError[]`, `parseError: string`, `deserializeError: string`, `methodId: string`. The
  static error class belongs to the work that builds the native entry; this is a requirement on its `ErrorData`
  type. The prototype used one interface with those four optional members.
- **`AnyRpcError` and `ErrorData`.** Every slot and parameter that holds "any mion error" is typed
  `AnyRpcError`: `request.thrownErrors`, `request.paramErrors`, `markReturnedError`, the results of
  `absentParams` and `headersFault`. `@mionjs/core` already exports `type AnyRpcError = RpcError<string, unknown>`
  (`ErrData` defaults to `undefined`); this work adds the `ErrorData` interface in a leaf file. The native entry
  later exports a class and the same interface under the same names, so one steps file type checks against
  both.
- No step takes or returns a loose type. Proven together in `srouter/proto2`.

### 2. Router package: the static seam (`router/static/staticRouter.ts`, new)

```ts
export type StaticRun = (chainId: string, ctx: CallContext, rawRequest: RawHandle, rawResponse: RawHandle) =>
  MionResponse | Promise<MionResponse>;
export interface StaticChain {
  id: string;                        // route id, or 'mion@notFound' / 'mion@batchNotFound'
  path: string | undefined;          // undefined: not-found chains, and a path only the runtime options give
  readsBody: boolean;
  declaredBodySize: number | undefined;
  members: string[];                 // chain member ids, in order: for tools and tests
}
export interface StaticRouter {buildVersion: string | undefined; run: StaticRun; chains: StaticChain[]}
export function setStaticRouter(table: StaticRouter): void;
export function getStaticRouter(): StaticRouter | undefined;
```

- `RawHandle` is an empty exported class. A native adapter wraps its request and response in subclasses of it.
  The type of the two raw arguments is never loose.
- `setStaticRouter` is called by the generated calls file at module load. The build appends an import of that file
  to the module that calls `initRoutes` (step 5), and ES modules run imports first, so the table is there before
  `initRoutes` runs. A second call throws. `resetRouter` (`router/router.ts:178-203`) clears it.
- `initRoutes` (`router/router.ts:225-231`): after `initRouter`, when a table is set, call the new
  `registerStaticChains(table)` in place of `registerRoutes(routes)`:
  - no reflection, no `RemoteMethod`, no `routesById` / `middlewaresById` entries;
  - one `MethodsExecutionChain` per table row in `flatRouter` / `notFoundChains` (`router.ts:85-89`), with
    `methods: []`, `routeIndex: -1`, `declaredBodySize`, `readsBody`, `maxBodySize` and the new field `id`.
    `path` is the row's, or `getRoutePath` over the id when the row has none (`router.ts:434`).
    `applyMaxBodySizeCap` (`router.ts:733-743`) must skip the `methods[routeIndex]` write when `methods` is
    empty; `refreshChainBodyLimits` works as it is;
  - the table's `buildVersion` must equal the injected one, else throw "static router is from another build".
- No table and no injected functions: today's `MissingRtFnsError`, with one more sentence naming the `static`
  emit mode.
- `types/remoteMethods.ts:85-101`: `MethodsExecutionChain` gets `id?: string`. Set for dynamic chains too
  (`router.ts:450`, `:485`).
- `dispatchMaybeSync` (`dispatch.ts:58-66`), in the main entry: when a table is set, turn an object body into
  text, then `return table.run(context.executionChain.id!, context, rawRequest, rawResponse)`. This is the one
  line where the main entry's loose context and raw values meet the strict `StaticRun` type. It is a file of the
  main entry, which the native build never loads (its entry has its own `dispatchMaybeSync`, the table call
  only). `dispatchRoute`, `dispatchWithContext`, `dispatchPlatformError`, `resolveExecutionChain` and
  `createContextFromChain` (`router/callContext.ts:26-76`) work unchanged, so every platform adapter keeps its
  contract.
- **The response text.** `MionResponse` gets `rawBody?: string` (`router/types/context.ts:67-81`): the finished
  JSON text, set by `finishResponse`. New exported `responseText(response): string`: `response.rawBody` when set,
  else `JSON.stringify(response.body)`. Every adapter writes `responseText(mionResp)` where it stringifies today
  (`packages/platform-node/src/mionHttp.ts:261`, `platform-uws/src/uwsHttp.ts:311`,
  `platform-gcloud/src/googleCF.ts:133`, `platform-aws/src/awsLambda.ts:111`, and the fetch-style ones). A
  dynamic build never sets `rawBody`, so its bytes do not change.
- `index.ts` exports the new files.
- What a static process does not have: the member registry (`getRouteExecutable`, `getMiddlewareExecutable`,
  `getAnyExecutable` would return `undefined`), and `context.executionChain.methods`, `request.body` and
  `response.body` are empty. Nothing in the static path reads them. A call of one of the three getters in the
  program is a build error, and members that need the registry are refused too (step 8). Nothing answers
  `undefined` quietly.

### 3. The body parser file

For the bench app (`container/mion-bench/apps/mion/routes.ts:17-25`, real ids from a compile of it):

```ts [.mion/router/bodies.generated.ts]
// GENERATED by mion (the static router). Do not edit.
import {splitMember, type CallContext} from '@mionjs/router';
import {__rt_Tf0r_aurv6FF} from '../types/Tf0r_aurv6FF.ts';   // tuple fallback: WT_ to WP_
import {__rt_Tf0r_gDszA6N} from '../types/Tf0r_gDszA6N.ts';
import {__rt_Tf0r_l2PMUTp} from '../types/Tf0r_l2PMUTp.ts';
import type {WP_aurv6FF, WT_aurv6FF} from '../types/w/aurv6FF.ts';
import type {WP_gDszA6N, WT_gDszA6N} from '../types/w/gDszA6N.ts';
import type {WP_l2PMUTp, WT_l2PMUTp} from '../types/w/l2PMUTp.ts';
/** hello */
function pick0(raw: string): WP_l2PMUTp | undefined {return (JSON.parse(raw) as {hello?: WP_l2PMUTp}).hello}
function why0(raw: string): WP_l2PMUTp {return (JSON.parse(raw) as {hello: WP_l2PMUTp}).hello}
/** updateSimpleUser */
function pick1(raw: string): WP_gDszA6N | undefined {
  return (JSON.parse(raw) as {updateSimpleUser?: WP_gDszA6N}).updateSimpleUser;
}
function why1(raw: string): WP_gDszA6N {return (JSON.parse(raw) as {updateSimpleUser: WP_gDszA6N}).updateSimpleUser}
/** updateUser */
function pick2(raw: string): WP_aurv6FF | undefined {return (JSON.parse(raw) as {updateUser?: WP_aurv6FF}).updateUser}
function why2(raw: string): WP_aurv6FF {return (JSON.parse(raw) as {updateUser: WP_aurv6FF}).updateUser}

/** hello */
export type Body0 = {hello?: WP_l2PMUTp};
export const empty0: Body0 = {};
export function parse0(raw: string): Body0 {return JSON.parse(raw) as Body0}
export function split0(raw: string, ctx: CallContext): Body0 {
  const b: Body0 = {};
  const m0 = splitMember(ctx, 'hello', raw, pick0, why0, pickT0, whyT0); if (m0 !== undefined) b.hello = m0;
  return b;
}
/** updateSimpleUser */
export type Body1 = {updateSimpleUser?: WP_gDszA6N};
export const empty1: Body1 = {};
export function parse1(raw: string): Body1 {return JSON.parse(raw) as Body1}
export function split1(raw: string, ctx: CallContext): Body1 {
  const b: Body1 = {};
  const m1 = splitMember(ctx, 'updateSimpleUser', raw, pick1, why1, pickT1, whyT1);
  if (m1 !== undefined) b.updateSimpleUser = m1;
  return b;
}
/** updateUser */
export type Body2 = {updateUser?: WP_aurv6FF};
// … same four lines

// tuple fallback: apart from the fast path, the slow untyped route under scriptc
/** hello */
function pickT0(raw: string): WP_l2PMUTp | undefined {
  const t = (JSON.parse(raw) as {hello?: WT_l2PMUTp}).hello;
  return t === undefined ? undefined : __rt_Tf0r_l2PMUTp(t);
}
function whyT0(raw: string): WP_l2PMUTp {return __rt_Tf0r_l2PMUTp((JSON.parse(raw) as {hello: WT_l2PMUTp}).hello)}
// … pickT1 / whyT1, pickT2 / whyT2 the same way
/** hello */
type BodyT0 = {hello?: WT_l2PMUTp};
export function parseTuple0(raw: string): Body0 {
  const t = JSON.parse(raw) as BodyT0;
  const b: Body0 = {};
  if (t.hello !== undefined) b.hello = __rt_Tf0r_l2PMUTp(t.hello);
  return b;
}
export function parseArray0(raw: string): Body0 {return {hello: __rt_Tf0r_l2PMUTp(JSON.parse(raw) as WT_l2PMUTp)}}
/** updateSimpleUser */
type BodyT1 = {updateSimpleUser?: WT_gDszA6N};
// … parseTuple1, parseArray1, then the same for updateUser
```

Rules:

- Routes are numbered in sorted id order, members too. The id is in the doc comment.
- A body type has one **optional** key per chain member that has a params type id, a member with no params
  included (a client may send `hello: {}`; a key past the last param, as in `hello: {"0": 1}`, is ignored in every build,
  the typed parse never reads it). Raw members and
  mion's two internal members have no key. Key order is chain order. Keys are quoted when not a safe identifier
  (`'orders/save'`).
- The value is always the **parse form** `WP_<paramsId>`, fully typed: the object keyed by position. The exact
  form `W_` is never a parse target.
- One `pick<N>` / `why<N>` pair per member, shared by every route whose chain holds it.
- The tuple fallback sits in its own part of the file, the only part that names a `WT_` type: `pickT<N>` /
  `whyT<N>` per member, `BodyT<N>` and `parseTuple<N>` per route, all parsing `WT_<paramsId>` and handing on
  `WP_<paramsId>` through the fallback restore. `parseArray<N>` is the bare array body: the route's own params,
  as a tuple.
- `split<N>` builds the body member by member and sets a key only when the member is there (the tree passes
  `exactOptionalPropertyTypes`).
- The only `as` in the file is on a `JSON.parse` call (exception E1). No function takes or returns a loose type.
- For the harder example (step 4) the body types are:

```ts
/** orders/save */
export type Body1 = {auth?: WP_p0; 'orders/tenant'?: WP_p2; 'orders/save'?: WP_p3};
// WP_p3 = {'0': WP_Order; '1'?: string; '2'?: string[]}   params (order, note?, ...tags): the rest is one array
/** users/find */
export type Body2 = {auth?: WP_p0; 'users/find'?: WP_p4};
// WP_p4 = {'0': string; '1'?: number}                  params (name, limit?): an absent optional is a left out key
```

### 4. The calling file

Bench app, complete:

```ts [.mion/router/calls.generated.ts]
// GENERATED by mion (the static router). Do not edit.
import {absentParams, decodeParams, encodeReturn, finishResponse, memberParams, nonError, readBody,
  recordUndeclaredError, setStaticRouter, throwNotFound, thrownErrorsWire, validateParams} from '@mionjs/router';
import type {CallContext, MionResponse, RawHandle, ThrownErrorsWire} from '@mionjs/router';
import type {__MionStaticRoutes} from '../../src/routes.ts';
import {empty0, empty1, empty2, parse0, parse1, parse2, parseArray0, parseArray1, parseArray2,
  parseTuple0, parseTuple1, parseTuple2, split0, split1, split2} from './bodies.generated.ts';
import {__rt_A0Qb_NOZsBJO} from '../types/A0Qb_NOZsBJO.ts';   // prepareForJson {hello: string}
import {__rt_A0Qb_VUghorP} from '../types/A0Qb_VUghorP.ts';   // prepareForJson SimpleUser
import {__rt_A0Qb_enCjLh7} from '../types/A0Qb_enCjLh7.ts';   // prepareForJson User
import {__rt_Ky89_aurv6FF} from '../types/Ky89_aurv6FF.ts';   // restoreFromJson [user: User]
import {__rt_Ky89_gDszA6N} from '../types/Ky89_gDszA6N.ts';   // restoreFromJson [user: SimpleUser]
import {__rt_OBOg_aurv6FF} from '../types/OBOg_aurv6FF.ts';   // validationErrors
import {__rt_OBOg_gDszA6N} from '../types/OBOg_gDszA6N.ts';
import {__rt_OBOg_l2PMUTp} from '../types/OBOg_l2PMUTp.ts';
import {__rt_Xhuv_aurv6FF} from '../types/Xhuv_aurv6FF.ts';   // validate
import {__rt_Xhuv_gDszA6N} from '../types/Xhuv_gDszA6N.ts';
import {__rt_Xhuv_l2PMUTp} from '../types/Xhuv_l2PMUTp.ts';
import type {T_NOZsBJO} from '../types/t/NOZsBJO.ts';
import type {T_VUghorP} from '../types/t/VUghorP.ts';
import type {TP_aurv6FF} from '../types/t/aurv6FF.ts';
import type {T_enCjLh7} from '../types/t/enCjLh7.ts';
import type {TP_gDszA6N} from '../types/t/gDszA6N.ts';
import type {W_NOZsBJO} from '../types/w/NOZsBJO.ts';
import type {W_VUghorP} from '../types/w/VUghorP.ts';
import type {W_enCjLh7} from '../types/w/enCjLh7.ts';
import type {WP_aurv6FF} from '../types/w/aurv6FF.ts';
import type {WP_gDszA6N} from '../types/w/gDszA6N.ts';
import type {WP_l2PMUTp} from '../types/w/l2PMUTp.ts';

let routes: __MionStaticRoutes;
export function bindStaticRouter(r: __MionStaticRoutes): void {routes = r}

function none1(): TP_gDszA6N {return JSON.parse('{}') as TP_gDszA6N}
function none2(): TP_aurv6FF {return JSON.parse('{}') as TP_aurv6FF}

/** hello */
function m0(ctx: CallContext, wire: WP_l2PMUTp | undefined): T_NOZsBJO | undefined {
  try {
    const w = memberParams(ctx, 'hello', wire);
    if (w !== undefined) validateParams('hello', w, __rt_Xhuv_l2PMUTp, __rt_OBOg_l2PMUTp);
    return routes.hello.handler();
  } catch (e) {recordUndeclaredError(ctx, 'hello', e instanceof Error ? e : nonError()); return undefined}
}
/** updateSimpleUser */
function m1(ctx: CallContext, wire: WP_gDszA6N | undefined): T_VUghorP | undefined {
  try {
    const w = memberParams(ctx, 'updateSimpleUser', wire);
    if (w === undefined) throw absentParams('updateSimpleUser', none1, __rt_OBOg_gDszA6N);
    const p = decodeParams('updateSimpleUser', w, __rt_Ky89_gDszA6N);
    validateParams('updateSimpleUser', p, __rt_Xhuv_gDszA6N, __rt_OBOg_gDszA6N);
    return routes.updateSimpleUser.handler(ctx, p[0]);
  } catch (e) {recordUndeclaredError(ctx, 'updateSimpleUser', e instanceof Error ? e : nonError()); return undefined}
}
/** updateUser */
function m2(ctx: CallContext, wire: WP_aurv6FF | undefined): T_enCjLh7 | undefined {
  // same shape as m1 with aurv6FF / enCjLh7, none2 and routes.updateUser.handler(ctx, p[0])
}

type Res0 = {hello?: W_NOZsBJO; '@thrownErrors'?: ThrownErrorsWire};
type Res1 = {updateSimpleUser?: W_VUghorP; '@thrownErrors'?: ThrownErrorsWire};
type Res2 = {updateUser?: W_enCjLh7; '@thrownErrors'?: ThrownErrorsWire};
type ResNone = {'@thrownErrors'?: ThrownErrorsWire};

/** hello: mionDeserializeRequest, hello, mionSerializeResponse */
function r0(ctx: CallContext): MionResponse {
  const res = ctx.response;
  const b = readBody(ctx, 'hello', empty0, parse0, parseTuple0, parseArray0, split0);
  const v0 = res.stopped ? undefined : m0(ctx, b.hello);
  const out: Res0 = {};
  const e0 = encodeReturn(ctx, 'hello', v0, __rt_A0Qb_NOZsBJO); if (e0 !== undefined) out.hello = e0;
  const te = thrownErrorsWire(ctx); if (te !== undefined) out['@thrownErrors'] = te;
  finishResponse(ctx, JSON.stringify(out));
  return res;
}
/** updateSimpleUser: mionDeserializeRequest, updateSimpleUser, mionSerializeResponse */
function r1(ctx: CallContext): MionResponse {
  const res = ctx.response;
  const b = readBody(ctx, 'updateSimpleUser', empty1, parse1, parseTuple1, parseArray1, split1);
  const v1 = res.stopped ? undefined : m1(ctx, b.updateSimpleUser);
  const out: Res1 = {};
  const e1 = encodeReturn(ctx, 'updateSimpleUser', v1, __rt_A0Qb_VUghorP); if (e1 !== undefined) out.updateSimpleUser = e1;
  const te = thrownErrorsWire(ctx); if (te !== undefined) out['@thrownErrors'] = te;
  finishResponse(ctx, JSON.stringify(out));
  return res;
}
/** updateUser: … */
function r2(ctx: CallContext): MionResponse { /* same shape as r1 */ }
/** mion@notFound: mion@notFound, mionDeserializeRequest, mionSerializeResponse */
function n0(ctx: CallContext): MionResponse {
  throwNotFound(ctx, 'mion@notFound');
  const out: ResNone = {};
  const te = thrownErrorsWire(ctx); if (te !== undefined) out['@thrownErrors'] = te;
  finishResponse(ctx, JSON.stringify(out));
  return ctx.response;
}

export function runStaticChain(chainId: string, ctx: CallContext, rawRequest: RawHandle, rawResponse: RawHandle):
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
  generator passes as many arguments as the handler declares (`handlerParams` of the chain data).
- No bench chain holds a raw middleware, so no runner takes the raw handles.

The harder example. Source (the strict prototype's routes, ids shortened to `p0`…`p4`, `r1`, `r4`, `hdr`):

```ts
const routes = {
  auth: mion.headersMiddleware((ctx, h: HeadersSubset<'authorization'>): void => {…}),
  users: {
    find: mion.route((ctx, name: string, limit?: number): SimpleUser | RpcError<'user-not-found', {}> => {…}),
  },
  orders: {
    tenant: mion.middleware((ctx, tenantId: string): void => {…}),
    save: mion.route(async (ctx, order: Order, note?: string, ...tags: string[]): Promise<void> => {…}),
    log: mion.rawMiddleware((ctx, req: TestRequest): void => {…}, {alwaysRun: true}),   // TestRequest extends RawHandle
  },
};
// interface Order {id: number; when: Date; alt: Date | number | string[]}
```

The types the other pieces of work print for it:

```ts
type WP_Order = {alt: {i: string; v: number | string | string[]}; id: number; when: string};  // merged envelope
type WP_p3 = {'0': WP_Order; '1'?: string; '2'?: string[]};
type TP_p3 = {'0': T_Order; '1'?: string; '2': string[]};    // the rest key always set
type WP_p4 = {'0': string; '1'?: number};                     type TP_p4 = {'0': string; '1'?: number};
type T_hdr = {headers: {authorization: string}};
type W_r4 = {i: '0'; v: W_r1} | {i: '1'; v: W_err};          // SimpleUser | RpcError (indexes illustrative)
```

Generated callers and runners (the text of `srouter/proto2`, which passes the gate; function names there are the
stand-in's):

```ts
const HEADERS_m0: string[] = ['authorization'];
function parse_hdr(raw: string): T_hdr {return JSON.parse(raw) as T_hdr}
function none2(): TP_p2 {return JSON.parse('{}') as TP_p2}
function none3(): TP_p3 {return JSON.parse('{"2":[]}') as TP_p3}
function none5(): TP_p4 {return JSON.parse('{}') as TP_p4}
type RawReq_m4 = Parameters<__MionStaticRoutes['orders']['log']['handler']>[1];

/** auth (headers middleware) */
function m0(ctx: CallContext, wire: WP_p0 | undefined): void {
  try {
    const w = memberParams(ctx, 'auth', wire);
    const hm = readHeaders(ctx, HEADERS_m0);
    const h0 = hm['authorization'];
    if (h0 === undefined) throw headersFault('auth', hm, parse_hdr, __rt_OBOg_hdr);
    const hv: T_hdr = {headers: {authorization: h0}};
    validateParams('auth', hv, __rt_Xhuv_hdr, __rt_OBOg_hdr);
    if (w !== undefined) validateParams('auth', w, __rt_Xhuv_p0, __rt_OBOg_p0);
    routes.auth.handler(ctx, headersSubset<'authorization'>(hm));
  } catch (e) {recordUndeclaredError(ctx, 'auth', e instanceof Error ? e : nonError())}
}
/** orders/tenant */
function m2(ctx: CallContext, wire: WP_p2 | undefined): void {
  try {
    const w = memberParams(ctx, 'orders/tenant', wire);
    if (w === undefined) throw absentParams('orders/tenant', none2, __rt_OBOg_p2);
    const p = decodeParams('orders/tenant', w, __rt_Ky89_p2);
    validateParams('orders/tenant', p, __rt_Xhuv_p2, __rt_OBOg_p2);
    routes.orders.tenant.handler(ctx, p[0]);
  } catch (e) {recordUndeclaredError(ctx, 'orders/tenant', e instanceof Error ? e : nonError())}
}
/** orders/save (async, optional then rest params) */
async function m3(ctx: CallContext, wire: WP_p3 | undefined): Promise<void> {
  try {
    const w = memberParams(ctx, 'orders/save', wire);
    if (w === undefined) throw absentParams('orders/save', none3, __rt_OBOg_p3);
    const p = decodeParams('orders/save', w, __rt_Ky89_p3);       // WP_p3 to TP_p3, a left out rest becomes []
    validateParams('orders/save', p, __rt_Xhuv_p3, __rt_OBOg_p3);
    await routes.orders.save.handler(ctx, p[0], p[1], ...p[2]);
  } catch (e) {recordUndeclaredError(ctx, 'orders/save', e instanceof Error ? e : nonError())}
}
/** orders/log (raw, alwaysRun) */
function m4(ctx: CallContext, rawRequest: RawHandle): void {
  try {routes.orders.log.handler(ctx, rawRequest as RawReq_m4)}
  catch (e) {recordUndeclaredError(ctx, 'orders/log', e instanceof Error ? e : nonError())}
}
/** users/find (optional param, a declared error in the return type) */
function m5(ctx: CallContext, wire: WP_p4 | undefined): T_r4 | undefined {
  try {
    const w = memberParams(ctx, 'users/find', wire);
    if (w === undefined) throw absentParams('users/find', none5, __rt_OBOg_p4);
    const p = decodeParams('users/find', w, __rt_Ky89_p4);        // WP_p4 to TP_p4
    validateParams('users/find', p, __rt_Xhuv_p4, __rt_OBOg_p4);
    const r = routes.users.find.handler(ctx, p[0], p[1]);
    if (r instanceof RpcError) markReturnedError(ctx, r);
    return r;
  } catch (e) {recordUndeclaredError(ctx, 'users/find', e instanceof Error ? e : nonError()); return undefined}
}

type Res1 = {'@thrownErrors'?: ThrownErrorsWire};
type Res2 = {'users/find'?: W_r4; '@thrownErrors'?: ThrownErrorsWire};
/** orders/save: mionDeserializeRequest, auth, orders/tenant, orders/save, orders/log, mionSerializeResponse */
async function r1(ctx: CallContext, rawRequest: RawHandle): Promise<MionResponse> {
  const res = ctx.response;
  const b = readBody(ctx, 'orders/save', empty1, parse1, parseTuple1, parseArray1, split1);
  if (!res.stopped) m0(ctx, b.auth);
  if (!res.stopped) m2(ctx, b['orders/tenant']);
  if (!res.stopped) await m3(ctx, b['orders/save']);
  m4(ctx, rawRequest);                                            // alwaysRun: no stopped check
  const out: Res1 = {};
  const te = thrownErrorsWire(ctx); if (te !== undefined) out['@thrownErrors'] = te;
  finishResponse(ctx, JSON.stringify(out));
  return res;
}
/** users/find: mionDeserializeRequest, auth, users/find, mionSerializeResponse */
function r2(ctx: CallContext): MionResponse {
  const res = ctx.response;
  const b = readBody(ctx, 'users/find', empty2, parse2, parseTuple2, parseArray2, split2);
  if (!res.stopped) m0(ctx, b.auth);
  const v5 = res.stopped ? undefined : m5(ctx, b['users/find']);
  const out: Res2 = {};
  const e5 = encodeReturn(ctx, 'users/find', v5, __rt_A0Qb_r4); if (e5 !== undefined) out['users/find'] = e5;
  const te = thrownErrorsWire(ctx); if (te !== undefined) out['@thrownErrors'] = te;
  finishResponse(ctx, JSON.stringify(out));
  return res;
}
```

What needs nothing here:

- The Date and the enveloped union: `__rt_Ky89_p3` (restoreFromJson) turns the wire `Order` into the data
  `Order`. It narrows the union payload by index and kind inside the function module, with no cast.
- The optional and rest params: restore returns the object `TP_` (the rest key always set), so the call is three
  plain reads: TypeScript reads key `'0'` through `p[0]`.
- The void return of `orders/save`: no result, no key in `Res1`.

Generator rules:

- **Members** are numbered in sorted id order, written once. A caller's params: `ctx`, then `wire` when the member
  has a params id, then `rawRequest: RawHandle`, `rawResponse: RawHandle` for a raw member whose handler
  declares them. A runner takes the raw handles only when one of its members does.
- **Steps of a typed member**, in this order:
  1. `memberParams`.
  2. absent params: `paramsRequired > 0` gives `throw absentParams(…)`. Else the decode and validate lines sit
     under `if (w !== undefined)` and the call gets no params.
  3. `decodeParams` with the member's restoreFromJson function. A restore with nothing to do is still called:
     the static emit writes it as a typed identity, so `WP` becomes `T` with no cast.
  4. `sanitize` when the member's resolved `sanitizeParams` is on and its formatTransform is not the identity.
  5. headers member: `readHeaders`; one `const h<i>` per REQUIRED name with the `headersFault` throw; the typed
     object for the validator (required names in the literal, each optional name set under an `if`); the two
     validator calls; the handler gets `headersSubset<…>(hm)`, built from the string record (findings F10 and
     F16: the validator never gets the class instance, the class never gets the fixed-shape object).
  6. `validateParams` with the validate and validationErrors functions.
  7. the call. `await` when the member is async or the router has `alwaysAwait`.
- **Arguments** come from the chain data (`handlerParams`, count, required count, rest flag). Every params id
  uses `TP_<id>`, the object keyed by position:

| Handler params | Params type the functions use | Call |
| --- | --- | --- |
| none declared | `TP_` (`{}`) | `h()` |
| context only | `TP_` (`{}`) | `h(ctx)` |
| fixed | `TP_`: one key per param | `h(ctx, p[0], p[1])` |
| trailing optional, no rest | `TP_`: an optional key, absent is `undefined` | `h(ctx, p[0], p[1])` |
| a rest param | `TP_`: fixed keys, then ONE array key, `[]` when absent | `h(ctx, p[0], ...p[1])`, `h(ctx, ...p[0])` |
| optional then rest | `TP_` | `h(ctx, p[0], p[1], ...p[2])` |
| headers member | as above | `h(ctx, headersSubset<…>(hm), …)` with the same rules after it |
| raw member | none | `h(ctx)`, `h(ctx, rawRequest as RawReq_m<N>)`, `…, rawResponse as RawRes_m<N>)`, `…, rawOptions())`, by declared count |

  - `RawReq_m<N>` is `Parameters<…['handler']>[1]` read off the routes type, so the generated file names no
    platform type. The cast is base class to subclass: static (finding F11, `m4` in the prototype, and the
    stand-in probes `try/raw/o2.ts` and `try/raw/o2d.ts`). The build checks first that the written type is a class that extends `RawHandle`
    (step 8), so the cast always type checks.
  - No `slice`, no cast of a param, no `unknown`.
- **Result**, by the member's facts. There is no shared result step:

| The member's return type | Generated |
| --- | --- |
| no return data, no error in it (`void`) | the bare call. Nothing is read |
| no return data, but it may return an error (a raw member whose return type holds one, `returnsError`) | `const r = h(…); if (r instanceof Error) recordUndeclaredError(ctx, id, r);` With `await` for an async one |
| data | `return h(…);` The caller's return type is `T_<returnId> \| undefined` |
| data with a declared error (`returnsError`) | `const r = h(…); if (r instanceof RpcError) markReturnedError(ctx, r); return r;` |
| a `HeadersSubset` (`returnHeaderNames` not empty) | `writeHeaders(ctx, h(…).headers);` With data beside it: an `instanceof HeadersSubset` test first |

  - The two classes used in `instanceof` tests, `RpcError` and `HeadersSubset`, are imported as values from
    `@mionjs/core`: `import {HeadersSubset, RpcError} from '@mionjs/core';`, written only when a caller needs
    one. `@mionjs/router` re-exports neither, and both entries of core export both classes. A member can only
    return one of them when the user's own source names the class, so the project already depends on core.
    `instanceof RpcError` is true for every instantiation and for a `FatalError` (`fin/b3.ts`).
  - **A raw middleware is not part of the JSON types** (DECIDED by the user). `mion.rawMiddleware` is unchanged
    for every build: `(ctx, request, response, opts) => MayReturnError`
    (`router/types/handlers.ts:30-35`, `router/types/publicMethods.ts:28`). It takes no params and returns no
    data, so it has NO key in a body type of `bodies.generated.ts`, NO key in a response record `Res<N>`, no
    `T_`, `TP_`, `W_` or `WP_` module and no generated function. It appears only in `calls.generated.ts`, as
    one direct call at its place in the chain: `routes.<path>.handler(ctx, rawRequest as <its request type>,
    rawResponse as <its response type>, rawOptions())`, cut to the number of parameters the handler declares.
    The only thing read back is a returned error.
  - What was run for that call (scriptc 0.4.17, the gate). Both are **stand-ins**, not mion's real source:
    `try/raw/o2.ts` (1, 2 and 3 parameters, sync and async, `void`): 33 of 33 static, 0 dynamic.
    `try/raw/o2d.ts` (the real signature: a 4th `opts` parameter that is read, a returned `RpcError<'x'> |
    void` sync and `Promise<RpcError<'x'> | void>` async, the result tested with `instanceof Error`): 45 of 45
    static, 0 dynamic, output equal to Node. Not verified: the same against the real native router entry,
    which does not exist yet. The opt in scriptc test of this work pins it on the stand-in router.

  - A returned plain `Error` or an undeclared `RpcError` from a member whose type does not say so cannot happen
    in a fully typed program. The dynamic router's checks for them (`dispatch.ts:179-190`) have no static twin.
- **Runner**: members in chain order.
  - `mionDeserializeRequest` is the `readBody` line, at its place in the chain (a start middleware added before
    it runs before the parse).
  - a member without `alwaysRun`: `if (!res.stopped) …`, or `const v<N> = res.stopped ? undefined : …` when it
    has return data. With `alwaysRun`: no check.
  - `mionSerializeResponse` is the response block: `const out: Res<N> = {}`; one `encodeReturn` line per member
    with return data, in chain order, with the member's prepareForJson function; the `@thrownErrors` line;
    `finishResponse(ctx, JSON.stringify(out))`. An encode that throws is recorded inside `encodeReturn`, so the
    `@thrownErrors` line after it sees it.
  - members after it (end middlewares) follow as plain calls.
  - `async function` returning `Promise<MionResponse>` when the router's `alwaysAwait` is on or any member is
    async. Else a plain function returning `MionResponse`. That is the same return kind `dispatchMaybeSync` gives
    today.
- **Response type** `Res<N>`: one optional key per chain member with return data, typed `W_<returnId>` (the exact
  wire type, the right one for the stringify side), then `'@thrownErrors'?: ThrownErrorsWire`. Routes with the
  same key set share one type. `JSON.stringify` of it is static (it is a plain typed record).
- **Which functions**: read from the static function emit's site list, by the route helper call of each member:
  validate, validationErrors, restoreFromJson and formatTransform for the params slot; prepareForJson for the
  return slot; validate and validationErrors for the headers slot. The family of each is the `clone` row of
  `PARSE_MODES` (`packages/core/src/constants.ts:81-87`). The import name is `__rt_<name>`. The router never
  rebuilds a name from a hash.
- **On-demand member** (rule kept for when one is supported, see step 8): `onEveryCall(ctx)` first, then the
  caller only `if (b['<id>'] !== undefined)`.
- **Not-found runners**: `throwNotFound`, then the start and end members that are `alwaysRun`, then the response
  block. `readBody` is left out: those chains never read a body.
- **The switch**: one `case` per route id, the batch not-found id, `default` is the not-found runner.
- **The table**: one row per chain. `path` and `declaredBodySize` straight from the chain data (`null` there is
  `undefined` here).
- **The only `as` forms** in the file: on a `JSON.parse` call (E1), and the raw handle casts. Nothing else.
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
- `typeof routes` is the user's own fully typed object. Every handler call in the generated file is checked
  against it, so a handler whose signature the build read wrongly is a type error, not a wrong call.
- When the build cannot write these lines, it is a build error (`static-rpc-routes-not-named`), never a guess:
  - the `initRoutes` argument must be an identifier bound at module scope of that file (a `const`, or an import).
    An inline object literal or a call result has no name the type export can use. Fix text: "store the routes in
    a const and pass it".
  - a list given to `addStartMiddlewares` / `addEndMiddlewares` with a handler the chain needs must also be a
    module-scope identifier **in the `initRoutes` module**. It then gets its own lines
    (`export type __MionStaticStart0 = typeof defs; __mionBindStart0(defs);`) and the generated file reads
    `start0.rateLimit.handler`.
- Exactly one `initRoutes` call per program in a static build (`static-rpc-many-routers`). The runtime allows one
  router per process anyway (`router/router.ts:210-214`).

### 6. Go: the generator (`resolver/routergen.go`, new, beside `rpcgen.go`)

- Runs in `opGenerate` after the function modules and the API bundle are written (`resolver/dispatch.go:764-786`),
  only when `sess.opts.EmitMode.EmitsStatic()`.
- Inputs, all already in memory in that pass. It reads no JSON file back:
  - the chain rows of the one router (the data behind `<genDir>/api/chain.json`): members, their kind, ids, param
    facts, `handlerParams`, `returnsError`, `rawRequestType` / `rawResponseType`, `loose`, `isAsync`,
    `alwaysRun`, `onDemand`, resolved options, per route `methods`, `path`, `declaredBodySize`, the not-found
    chains, router `alwaysAwait` and `sharedLoose`, and `complete`;
  - the static site rows (the data behind `<genDir>/static-sites.json`), matched to members by the helper call's
    file and position;
  - the wire printer's answer that `WP_<paramsId>`, `WT_<paramsId>` (the tuple fallback) and `W_<returnId>`
    exist. It never spells a type itself: every type in the two files is a `T_`, `TP_`, `W_`, `WP_` or `WT_`
    name, or built from those;
  - the reflection row of a headers type, for its required and optional names
    (`getHeaderNamesFromRunType`, `packages/core/src/runtypes/mionAdapter.ts:374`).
- Refuses first, writes nothing and removes `<genDir>/router/` when any holds: see step 8.
- Rendering is two functions, `renderBodiesModule` and `renderCallsModule`, plain string building like
  `renderBatchesModule` (`rpcgen.go:185-226`). The member step list is ONE switch over the member kind (route,
  middleware, headers middleware, raw middleware, internal parse, internal serialize, not-found thrower), one
  function per arm, with a coverage test (the visitor rule in `ts-go-runtypes/AGENTS.md`). The result step is
  one more switch over the five result rows of step 4, same rule.
- The renderer has no way to write a loose type: it has no `any` / `unknown` text in its string constants, and
  a Go test greps the package source for those two words inside generated-text literals.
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
  - Two packages are imported by name: `@mionjs/router` (the steps, the seam, the types) and `@mionjs/core`
    (only `RpcError` and `HeadersSubset`, as values, for `instanceof`). Nothing else.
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
error, or it works through the typed steps.

Refused by this work:

| Case | How |
| --- | --- |
| Chain not proven (`complete: false`) | `static-rpc-chain-incomplete`, listing the `static-chain-*` codes already reported. This is the gate the chain work left open |
| A raw request, raw response, context or shared data type that is loose (`loose`, `sharedLoose` of the chain data): a raw `request` or `response` parameter with no annotation, or typed `any` / `unknown`. Or a raw request or response type that is not a class extending `RawHandle`. This is the ONE rule a static build adds for raw middlewares; a handler that declares only `ctx`, or `ctx` and `request`, is fine | `static-rpc-loose-type`, naming the member, the slot and the type as written |
| `createMionRouter.withTypes` anywhere in the program | `static-rpc-with-types-unsupported`. Fix text: "write the types on the handlers: `ctx: CallContext<MyShared>`". Without this code a native user would only see scriptc's `error SC0001: Property 'withTypes' does not exist on type '() => Router'.`, which names no fix, and a static build run by Node would accept the call |
| A call of `getRouteExecutable`, `getMiddlewareExecutable` or `getAnyExecutable` | `static-rpc-api-unsupported`, naming the function and the call site. A static process has no member registry, so each would answer `undefined` |
| Batches (a `batch()` site in the program) | `static-rpc-batches-unsupported`. A request to the batch path answers `batch-unknown-id` through the generated not-found runner |
| `mionFetchMetadata`, `mionSyncRoutes` in a chain (accepted by the user) | `static-rpc-member-unsupported`. Both read the runtime registry (`router/middlewares/fetchMetadata.ts:55`, `:76`, `syncRoutes.ts:46`) and ship function code a static build does not have. The client uses bundled routes |
| The routes object or a needed global list has no module-scope name | `static-rpc-routes-not-named` (step 5) |
| More than one `initRoutes` call | `static-rpc-many-routers` |
| A member's slot has no function in the static site list | `static-rpc-function-missing` |

Refused before this work runs, by the work that emits the static functions and by the wire printer. Their build
errors already stop a static build, this work adds no code for them and writes no router file when one fired.
Listed here because each one is a handler shape a static build refuses:

| A handler whose params, return or headers type holds | Its error |
| --- | --- |
| a written `any`, `unknown`, `object` or `{}`, at any depth (`any[]`, `Record<string, unknown>`, a whole param) | `static-data-untyped` |
| a tuple with an optional or rest slot as DATA (a member, an array item). It is allowed only as the root of a route's params | `static-data-tuple-layout` |
| two different object shapes in one parse payload: an enveloped union or a sub wrapped key (finding F13) | `static-data-union-overlap` |
| a type that is not data (no `w/` module) | its encoder's existing per-site error; the static build still refuses it when that error is silenced (code owned by the static emit work) |
| a type the data printer cannot spell | `static-marker-type-not-printable` |
| a user class as data (mion's own error classes and `HeadersSubset` excepted) | `static-data-class-instance` |
| a class with a custom `serialize` (DECIDED by the user) | `static-json-prepare-class-serializer` |
| the `mutate` or `compact` parser on the route or the router | `static-json-prepare-strategy`, `static-json-restore-strategy` |
| a `checkUnknowns` validator | `static-unknown-keys-strict` |
| a site armed with `rejectCircularRefs` | `static-marker-circular-guard` |
| an override (`overrideX<T>(pureFn)`) | `static-override-unsupported` |
| a pure function that is not fully annotated | `static-purefn-untyped` |

Refused by another piece of work, at `mion compile`: error data with a member not declared in `ErrorData`
(`static-rpc-error-data-undeclared`, owned by the work that builds the native entries).

Refused by scriptc itself, natively only. No mion code: the message is clear and located (measured on 0.4.17,
`try/raw/ref/m1.ts`), and under Node these four work in a static build:

| Case | What the user sees at `scriptc build` |
| --- | --- |
| an import of `dispatchRoute`, `replyFetch`, `readRequestBody` or `getPublicApi` | `src/server.ts:1:27 - error SC0001: Module '"@mionjs/router"' has no exported member 'dispatchRoute'.` with the source line and a caret under the name |

Works:

| Case | How |
| --- | --- |
| GET `?data=` body | `readBody` calls the same `decodeQueryBody`, the result is text that goes to the typed parse. Natively it needs `atob`: checked by the opt in scriptc test |
| Byte body (`ArrayBuffer`, `Uint8Array`) | same error as today, thrown by `getRequestBodyType` (`router/callContext.ts:99-104`), shared code |
| Already parsed object body | stringified once at the seam, then the typed parse (step 2). Node only |
| Raw middleware | called with its exact arguments, typed (finding F11). The helper and the handler shape are today's |
| bigint | travels only as a string (DECIDED by the user). A JSON number for a bigint is a wrong layout natively |

Listed differences from the dynamic router (each has a test that pins it):

- **Wrong layout, native only** (decision 7). Natively the typed parse refuses a wrong primitive, a missing
  required param key, a wrong nesting, a member that is `null` or neither an object nor an array, a missing
  required member, a missing required header. The answer is `typed-parse-error` under that member, at that
  member's turn, so earlier members still run as today. Under Node the same body passes the parse and gets the
  dynamic router's answer (`validation-error`, or `serialization-error` for a member that is neither an object
  nor an array). Same status (422), same key,
  different `type` and `errorData`. Under Node static and dynamic are byte-identical for these.
  What the native parse does not check (literals, formats, ranges, unknown keys) still reaches the validators
  and is a `validation-error` on both.
- **A restore that throws a `TypeError`.** `decodeParams` answers `typed-parse-error`. Natively that is the
  restore's `as never` path. Under Node a restore function can also throw a `TypeError` on junk (a member read
  off `undefined`), where the dynamic router answers `serialization-error`. So for such a body static-on-Node
  and dynamic differ in the error `type`. Accepted with decision 7, pinned, see Open question 2.
- **`request.body` and `response.body` are empty.** The parsed body is a typed record per route and the response
  is a typed record per route; neither fits one shared field. Decoded params are not written back (today:
  `dispatch.ts:260`, `:306`). The answer text is in `response.rawBody` after the serialize step. A middleware
  that reads another member's result from `response.body` does not work in a static build.
- **A handler that lies about its type** (returns a promise from a declared sync type, returns an `Error` from
  a `void` type) is not caught: the promise backstop and the returned-error checks need untyped reads.
- **A missing optional param** reaches the handler as an explicit `undefined`, not as a shorter argument list.
- **Identity calls stay.** A validator, restore or prepare function with nothing to do is still called (the
  static emit writes it as a typed identity). The dynamic router skips it. Same answers.

### 9. Router and core changes the native build needs (findings F1 to F3)

Generated code is proven. The definitions it reads are not yet compilable as mion ships them. The route
definitions DO keep the exact handler type; the helpers' shape is the problem.

- F1: helpers must be class methods for scriptc to keep `H`. `createMionRouter` returns an object of function
  values (`router/router.ts:216-223`) and promises they can be destructured (`router.ts:205-206`).
- F2: `HeadersSubset`'s mapped field type (`packages/core/src/headers.ts:15-16`).
- F3: the `initRoutes` shorthand method with an optional param (`router.ts:225`).

These three need a scriptc-compilable router entry, which is the platform part of the general plan (its blocker 7
is the same packaging question). This todo does NOT change the public helpers. It does two things:

- records the findings in `docs/scriptc-native-compile-plan.md` under blocker 1, with the probe results;
- its opt in scriptc test (Tests) compiles the generated files against a small stand-in router with class-method
  helpers, kept in the test fixture, so the generated code stays proven while the real entry is built. The
  stand-in holds no loose type either.

What this todo DOES add to the router, all with no loose type: `router/lib/chainErrors.ts`,
`router/static/types.static.ts`, `router/static/chainSteps.ts`, `router/static/dispatchError.static.ts`,
`router/static/staticRouter.ts`. The platform part builds its entry on top of them.

### 10. Diagnostics

Follow `.agents/skills/add-diagnostic/SKILL.md` steps 1, 2 and 8. Steps 3 to 7 do not apply: these codes come
from no type graph and emit no function.

- These codes use the existing `static` area and `FamilyStatic`, like every static-only code, so the All Diagnostics
  page lists them under "Static builds". Run `pnpm miondevx core codegen all` after adding them.
- New `ts-go-runtypes/pkg/diagnostics/codes_static_router.go`. Every row: `Family: FamilyStatic`,
  `Level: LevelError`, `Scope: ScopeNotSource`, `Raised: RaisedWholeProgram`, with `Headline`, `Summary`, `Fix`,
  written like the batch rows (`codes_batch.go:41-60`). All fire only in static mode.
- Why `LevelError`: no router file is produced, and a static build without it cannot start
  (`ts-go-runtypes/pkg/diagnostics/AGENTS.md`, question 1).

| Code | When | Args |
| --- | --- | --- |
| `static-rpc-chain-incomplete` | the chain data says `complete: false` | the unproven `static-chain-*` codes |
| `static-rpc-loose-type` | a member's `loose` list is not empty, the router's `sharedLoose` is true, or a raw request or response type is not a class extending `RawHandle` | member id or `router`, slot, the type as written |
| `static-rpc-routes-not-named` | the `initRoutes` argument, or a needed global middleware list, is not a module-scope identifier in the `initRoutes` module | what, reason |
| `static-rpc-many-routers` | more than one `initRoutes` call in the program | the files |
| `static-rpc-batches-unsupported` | the program holds a `batch()` site | first site |
| `static-rpc-member-unsupported` | a chain holds a member v1 cannot run: `mionFetchMetadata`, `mionSyncRoutes` | member id, reason |
| `static-rpc-with-types-unsupported` | the program calls `createMionRouter.withTypes` (found by the factory call finder, `routerinit`) | the call site |
| `static-rpc-api-unsupported` | the program calls `getRouteExecutable`, `getMiddlewareExecutable` or `getAnyExecutable` (found by resolved signature declared by `@mionjs/router`, with a text pre-filter) | function, call site |
| `static-rpc-function-missing` | a member's slot has no row in the static site list, or names a function with no module | member id, family |

Who owns a loose type, so nothing is reported twice and nothing slips through:

- inside a params, return or headers type (anything with a type id): the static function emit,
  `static-data-untyped`. It sees every type a route helper names, because those slots demand its functions.
- a raw request, raw response, context or shared data type (no type id): this work, `static-rpc-loose-type`,
  from the facts the chain work records. `Fix` text: "type the raw request and response on the handler with
  the platform's classes, and give `CallContext` and the shared data a real type".
- in generated code and in mion's static steps: nobody may write one. The golden tests and the fuzz lane fail
  on the word (Tests).

### 11. Phasing

Each step is its own reviewable change, tests with it.

1. The shared error file (plan step 1) and the dynamic router moved onto it. Needs nothing else. Gate: the
   existing router suites, unchanged.
2. The strict types, the typed steps, the static seam and `responseText` in every adapter (steps 1, 2), with a
   hand-written table in tests.
3. The generator, both files, golden tests (steps 3, 4, 6). Needs the chain data and the wire modules.
4. Function names from the static site list, injection, protocol and devtools (steps 5, 7). Needs the static
   function emit.
5. Refusals and diagnostics (steps 8, 10).
6. Parity corpus, fuzz lane, opt in scriptc test, docs.

## Tests

### Router package (`packages/rpc-router/test/`)

- `lib/chainErrors.spec.ts` (new): every function gives the exact type, status, public message and error data
  the dynamic router gives today (compare against errors caught from `dispatchRoute` on a real router).
- `static/chainSteps.spec.ts` (new): every helper of step 1:
  - `readBody`: stopped, no body, `?data=`, oversized, broken JSON starting with `{`, with `[`, with a bare word,
    a JSON number, a JSON string, `null`, leading spaces, a bare array, a good object;
  - `readBody` params form pick: every member value an object (the object parse only), every one a tuple (the
    tuple fallback only), both kinds (`split`), leading spaces before a value, and that no body is parsed twice
    to find its form;
  - `memberParams`: stored error thrown, falsy, neither an object nor an array;
  - `decodeParams`: a plain throw, a `RangeError`, a `TypeError`;
  - `sanitize` throw, validation failure, `absentParams` and `headersFault` with a parse that returns (the Node
    road: `validation-error` with the validator's list) and one that throws (the native road);
  - `encodeReturn` throw: recorded, and `thrownErrorsWire` called after it holds it;
  - `markReturnedError`: fatal and not fatal; `writeHeaders`: own keys only.
- The marker, in the same file, driven with a `parse` / `pick` stub that throws a `TypeError` (how the native
  parse behaves, so the path is tested under Node too):
  - object body: the error is `typed-parse-error`, status 422, `x-rpc-error: typed-parse-error`, key = the member
    id, `errorData.parseError` = the message of `why`, `publicMessage` is the fixed text;
  - bare array body: the same, under the route id;
  - a member before the bad one still ran, a member after it did not, an `alwaysRun` one did;
  - two bad members: the first one in chain order is reported first, an `alwaysRun` bad one is reported too;
  - a stub that throws a `SyntaxError`: `parsing-json-request-error`, never the marker.
- Errors, one path: a caller whose handler throws an `RpcError`, a `FatalError`, a plain `Error`, a string. Each
  lands in `@thrownErrors` under the member id with the right type, status and header. The string becomes the
  `unknown-error` (through `nonError`).
- `thrownErrorsWire`: for an `RpcError` with and without `id` and `errorData`, the wire object stringifies to
  the same bytes as the dynamic router's `@thrownErrors` entry for the same error.
- `packages/core/test`: `TypedParseError` type test (the type narrows by `type`, `errorData.parseError` is a
  string).
- `packages/rpc-client/test`: a response with `@thrownErrors: {<id>: typed-parse-error}` resolves the sub request
  with that error, typed; `failedOnWire` counts it.
- `static/staticRouter.spec.ts` (new): a hand-written table and runner. `initRoutes` registers chains without
  reflection; `resolveExecutionChain`, `createContextFromChain`, `dispatchRoute`, `dispatchPlatformError` work;
  an object body reaches the runner as text; a row with no path gets the router's computed path; wrong
  `buildVersion` throws; `resetRouter` clears; the body size cap and refresh work on static chains.
- `responseText`: returns `rawBody` when set, the stringified body otherwise. One test per adapter package that
  it writes `rawBody` when the response has one (extend each adapter's existing reply test).
- **No loose type in the static files**, always in `pnpm test`, in
  `packages/devtools/test/repo-contracts.test.ts`: `router/lib/chainErrors.ts` and every file under
  `router/static/` are parsed with the TypeScript parser; an `any` or `unknown` keyword node fails, and so does
  an `as` expression. One allowed form: a `JSON.parse` call as the direct operand of an `as` (E1).
- Existing suites that must pass untouched after phase 1: `dispatch.spec.ts`, `dispatchMaybeSync.spec.ts`,
  `alwaysAwait.spec.ts`, `asyncGuard.spec.ts`, `endChain.spec.ts`, `fatalDispatch.spec.ts`, `notFound.spec.ts`,
  `maxBodySize.spec.ts`, `routes/serializer.routes.spec.ts`, `lib/headers.spec.ts`, `parser.spec.ts`,
  `recordUnionParams.spec.ts`.
- `packages/private-type-budget`: no new type cost per route (no helper signature changes).

### Parity: static router equals dynamic router

The core guarantee. Lives in `packages/private-test-router-fuzz` (it already has the router, the node adapter,
the plugin and the binary; the router's own test tree must not import a downstream package).

- `test/static/staticParityHarness.ts`:
  1. writes one router shape as source into a temp project inside the package;
  2. runs `mion compile --emit-mode both` and `mion compile --emit-mode static` on it;
  3. starts one Node child per build (the static tree runs by type stripping) and sends the same request list
     through `dispatchRoute`, and for a sample of them through a real socket with `@mionjs/platform-node`;
  4. compares per request, as bytes: status code, the response header list, and the body text
     (`responseText(response)` on both sides).
- `test/static/staticParity.test.ts`, always in `pnpm test`. Shapes, one case each, every one fully typed:
  - the bench app routes as written;
  - every handler kind: route, query, mutation, middleware, private middleware, headers middleware (required and
    optional names), raw with 1, 2, 3 and 4 declared parameters, sync and async, one that returns an error;
  - three nesting levels with pre and post middlewares;
  - `addStartMiddlewares` / `addEndMiddlewares` (before and after the parse and the serialize step);
  - `alwaysRun` on each kind, with an earlier member that throws;
  - params: none, fixed, one optional, two optionals, rest only, fixed then rest, optional then rest, a `Date`, a
    `Map`, a bigint, an enveloped union, a `{i: '-1', v: object}` union arm, `T | undefined`, two params of the
    same object shape, a rest param of two object types;
  - returns: void, data, a declared `RpcError`, a declared `FatalError`, a `HeadersSubset`, `null`;
  - handlers: sync, `async`, a plain function typed to return a promise, one that throws an `RpcError`, one that
    throws a native `Error`, one that throws a string, one that calls `endChain`;
  - router options: `alwaysAwait` on and off, `basePath`, `suffix`, `sanitizeParams`, `releaseRawBody` off,
    `maxBodySizeFactor`; route option `maxBodySize`;
  - the fixture routes of `packages/private-test-server/src/test-server.ts`, minus the members and types step 8
    refuses.
- Request list per shape: valid body with params as objects, the same with params as tuples and envelopes as
  `[index, payload]` (the tuple fallback), one body mixing both, bare array body, parsed object body, GET with
  `?data=`, empty body, body for a member with required params left out, a short and a full optional list, one
  wrong value per param, params neither an object nor an array, `null` params, broken JSON, a JSON number, an
  oversized body, a missing and a wrong header, an unknown path, the batch path, and one
  `dispatchPlatformError` call.
- One case per listed difference of step 8, asserting the exact static answer.
- Negative control: change one error text in a copy of the static tree and check the comparer fails.
- Update `packages/private-test-router-fuzz/AGENTS.md`: it hosts this suite too.

### Golden tests of the generated code

- Go, `resolver/routergen_test.go` (new, beside `rpcgen`'s tests): for a server fixture, the two files equal
  committed golden files under `testdata/`. One fixture for the bench shape, one for the harder example, one with
  every member kind. Plus:
  - `TestRouterGen_EveryMemberKindHasAnArm` and `TestRouterGen_EveryResultRowHasAnArm`: loop the kinds, fail on
    one with no arm. Break one arm on purpose once and watch it fail.
  - one row per argument rule of the call table;
  - the tuple fallback: written apart from the fast path, only for params roots and the envelopes inside them,
    and no fast path function or body type names a `WT_` type;
  - one row per result rule of the result table;
  - a headers member with required and optional names;
  - sync and async runner selection, `alwaysAwait` on and off;
  - `TestRouterGen_NoLooseText`: over every fixture, neither file holds the word `any` or `unknown` outside a
    quoted member id or a comment, and the only ` as ` forms are the allowed ones of step 4;
  - the output is the same on a second run and for a shuffled declaration order of the same routes;
  - `<genDir>/router/` is removed in every other emit mode and when the program has no router;
  - type ids, fn hashes, the build version and every function module are byte-equal with and without the
    generator (compare a static build of a program with and without its `initRoutes` call's module).
  - Marker coverage rule, paired tests: the params id a body type names equals `getRunTypeId<[id: number]>()` and
    equals `getRunTypeId(value)`, and the two forms equal each other.
- Go, one test per refusal of step 8 that this work owns: the code is reported and nothing is written.
  `static-rpc-loose-type` gets one case per slot: raw request (also a class that does not extend `RawHandle`), raw
  response, context, shared data. And one test that a static error of another piece of work (a param typed
  `unknown`) leaves no router file behind.
- Go, `sourcerewrite` / transform: the three appended lines in `go` and `edits` mode give the same text; add the
  fixture to the mode parity corpus.
- JS, `packages/devtools/test/compile-cli-static-router.test.ts` (new, built like `compile-cli-ts.test.ts`):
  `mion compile --emit-mode static` on a server project writes both files; `strictestTypeCheck`
  (`packages/devtools/test/helpers/typedEmit.ts:42-50`) passes over the whole tree, generated router files
  included; `staticRouterViolation(name, source)` (new helper, TypeScript parser) finds no `any` / `unknown`
  keyword node and no `as` outside the allowed forms; the tree runs under Node and answers a request.
  - Refusals, end to end, one project each: a handler param typed `unknown`, a param typed `any[]`, a return
    type with `Record<string, unknown>`, a headers handler typed `any`, a raw middleware whose `request`
    parameter has no annotation, `CallContext<any>`, a `createMionRouter.withTypes` call, a `getRouteExecutable` call. Each
    build fails with the code named in step 8 and writes no `router/` directory. The same eight projects build
    and run in emit mode `both`.
- JS, `packages/devtools/test/vite/`: a plain adapter build in static mode writes the same two files.

### scriptc, opt in

- Not a CI gate here. The platform part of the general plan owns the scriptc install and the real gate.
- `packages/devtools/test/static-router-scriptc.test.ts` runs only when `MION_SCRIPTC_BIN` points at a scriptc
  binary, else it is skipped. The variable is documented in `.agents/docs/env-vars.md`.
- For the bench shape and the harder example: generate the two files, put them beside the stand-in router with
  class-method helpers (step 9), then run **the gate**: `scriptc coverage <entry> --tier static-only --fail-on
  blockers` exits 0, the report has no `in dynamic tier` line, and `--explain-dynamic` says 0 functions operate
  on dynamic values. Then build with `--tier static-only`, run the request list, and compare with the Node run
  of the same tree: equal for valid requests.
- Checked conversions: every one the report lists is a typed `JSON.parse` target or the `RawHandle` to subclass
  cast.
  The test reads `--print=diagnostics` and fails on any other.
- Parse route, with gdb breakpoints on `scr_json_parse` and `scr_json_parse_schema` as in
  `packages/devtools/test/static-emit-scriptc.test.ts`: a valid body with params as objects takes the fast parse
  only; a body with params as tuples takes the slow untyped route, and only in the tuple fallback.
- The marker, natively, one request per kind of layout fault (wrong primitive, a missing required param key,
  an array where an object is expected inside params, a `null` member, a missing required member, a wrong union
  envelope index, a wrong rest item, a missing required header): the binary answers `typed-parse-error` under the
  right member with a `parseError` that holds a `$` path, and the Node run of the same tree answers as the dynamic
  router does for the same body. A body with the value `"s3cr3t-value"` at the faulty position: the native
  answer does not contain that text.
- Faults the native parse does not check (a wrong literal, a format, an unknown key): both answer
  `validation-error` with equal bytes.
- Errors natively: a handler that throws an `RpcError`, a plain `Error` and a string; a returned declared error,
  fatal and not.
- Guards, each compiled once and expected to stay as written here. When scriptc changes one, the test fails and
  the plan can be simplified:
  - a helper held as a value (F1), the mapped `HeadersSubset` (F2), the optional-param shorthand method (F3):
    still refused;
  - a validationErrors function passed to a parameter type with different optional params (F8), `Object.hasOwn`
    in a generic helper (F9), a class instance passed as a structural object (F10), a fixed-shape object passed
    as a string record (F16): each still counts in the dynamic tier;
  - an array of a union with two object shapes still refuses valid data (F13).

## Docs

- `container/website/content/01.rpc/02.server/01.routes.md`: new section "Static Router": what a static build
  generates, the two files, that routes must be stored in a const passed to `initRoutes`, and the strict rule:
  every param, return, headers, raw and context type must be fully typed, with the list of refused shapes and
  their codes (link to the diagnostics page).
- `container/website/content/01.rpc/02.server/02.middleware.md`, existing section "Execution Chain": where global
  middleware lists must sit for a static build, that `mionFetchMetadata` / `mionSyncRoutes` are not available
  there, and existing section "Raw Middleware": a static build needs the `request` and `response` parameters
  written with the platform's request and response classes.
- `container/website/content/01.rpc/02.server/05.error-handling.md`: new section "Typed Parse Error":
  `typed-parse-error`, when a native build returns it, its `parseError` text, and what a Node build returns for
  the same body.
- `container/website/content/01.rpc/04.client/02.error-handling.md`: the new type in the list of errors a call
  can get.
- `container/website/content/01.rpc/02.server/03.call-context.md`: in a static build `request.body` and
  `response.body` are empty, the answer text is `response.rawBody`, and `request.paramErrors`.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing section "Output Locations" (`:52`): a row
  for `<genDir>/router/`.
- `container/website/content/02.runtypes/07.diagnostics/02.all-diagnostics.md`: the `rpc-static` section, from
  the generated catalog.
- `.agents/docs/architecture.md`, "Request pipeline": three lines. Request error texts live in
  `router/lib/chainErrors.ts` and both routers read them; a static build runs the generated runners over
  `router/static/chainSteps.ts`; files under `router/static/` hold no `any` and no `unknown`.
- `packages/rpc-router/AGENTS.md`: two rules. A change to a dispatch rule goes into BOTH routers, with a parity
  case. No loose type and no cast under `router/static/`. Keep the file under its size limit
  (compact-agent-docs skill).
- Every `packages/platform-*/AGENTS.md` or README that describes the reply step, if one does: `responseText`.
- `docs/scriptc-native-compile-plan.md`: blocker 1's open design point is answered and its call table is the one
  of step 4 (no `unknown[]`, no `slice`); blocker 6's gate is `--tier static-only` plus a dynamic tier count of
  0, and its paragraph about `unknown` in generated code goes; add the findings.
- `docs/FUZZING.md` (lane list in "Running") and the fuzz README of the run-types package: the new lane.
- Could go stale once this merges: the general plan's sentence "Not yet proven under scriptc", the comment at
  `router/dispatch.ts:111-113` about the three callers, `packages/private-test-router-fuzz/AGENTS.md` ("Hosts ONE
  suite"), the adapter comments beside each `JSON.stringify(mionResp.body)`.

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
    (`packages/run-types/test/fuzz/core/typeGen.ts`), unions first, with optional and rest params. Fully typed
    types only. In a marked share of rounds the maker plants ONE refused thing on purpose (a loose type in a
    param, a return, a headers type, a raw or context type; an enveloped union of two object shapes) and expects
    the build to fail with its code.
  - handlers are generated echo bodies: they return their params, or throw when a marked param has a marked
    value (an `RpcError`, a plain `Error` or a string, by seed), so the result and every error path run.
  - random bodies per route: a valid one from `createMockDataFn`, sent with params as objects and as tuples, one
    corrupted position from `mutateToInvalid`, and `randomJunk`. Plus a random subset of chain members left out,
    short optional lists, and a random header set.
- Rules:
  - **SR1 same answer.** Status, headers and body text of the static build equal the `both` build, for every
    request, except the listed differences of step 8, which are matched by their exact rule.
  - **SR2 same text twice.** Two static builds of one shape write the same two files.
  - **SR3 strict types.** The generated tree passes the strictest type check.
  - **SR4 nothing else moved.** Function modules, type ids and the manifest equal the `both` build's ids.
  - **SR5 never crashes.** No request makes either process throw out of `dispatchRoute`.
  - **SR6 no loose text.** `staticRouterViolation` passes on both generated files of every round: no `any` /
    `unknown` keyword, no `as` outside the allowed forms.
  - **SR7 refusals fire.** A round with a planted refused thing fails the static build with the expected code,
    writes no `router/` directory, and its `both` build still answers.
  - **SR8 the gate, when scriptc is there.** With `MION_SCRIPTC_BIN` set, a sample of rounds (default 1 in 20,
    it is slow) runs the gate on the generated tree against the stand-in router. Without the variable the rule
    is skipped and the summary says so.
- Count the rounds that drew an async member, an `alwaysRun` member after a throw, an optional param, a rest
  param, an enveloped union, a raw member that reads its request, a returned declared error, and a planted
  refusal. The run fails when a count is zero.
- Negative controls inside the integration test, like the `apiids` lane: swap two members in a generated runner,
  drop one `stopped` check, change one error text (each must fire SR1); write `: unknown` into a generated file
  (SR6); let a planted loose type through (SR7).
- Every failure is shrunk and saved as a case of `staticParity.test.ts`.
- Add the lane to `packages/devtools/test/fuzz-lane-contracts.test.ts` and the lane summary in
  `scripts/lib/devx-registry.mjs:148`.

## Named exceptions

Places where the rule cannot be met by spelling a type. Each was measured in `srouter/proto2` under the gate.
Both are ACCEPTED by the user:

| # | Place | Why | Scope | Evidence |
| --- | --- | --- | --- | --- |
| E1 | `JSON.parse(s) as <type>`: the body parse, each `pick` / `why`, each `none`, `parse_hdr`, the scalar parse of `readBody` | TypeScript's own lib types the call result `any` (scriptc's lib: `unknown`) for the length of that one expression. The word is never written, and no untyped value exists at run time: scriptc parses straight into the layout of the target | one expression each. scriptc reports a checked conversion, 0 dynamic statements | 24 of the 26 checked conversions of the prototype |
| X1 | `catch (e)` bindings in the generated callers and the steps | TypeScript allows only a loose annotation there, so none is written. The binding is narrowed in the same statement: `e instanceof Error ? e : nonError()` | one expression each, 0 dynamic statements | prototype: 0 functions on dynamic values |

Not exceptions, solved:

- the raw request and response of a raw middleware: typed `RawHandle`, passed on with a class cast (F11);
- the response body: a typed record per route (decision 9);
- the union envelope: the parse form is fully typed.

Reported by scriptc, not part of the gate: `let routes: __MionStaticRoutes` is listed as a "runtime-optional
slot" (F15), because the binding is written by `bindStaticRouter` after the module loads. It is static code. See
Open question 4.

## Out of scope

- The native platform adapter, the scriptc-compilable router entry (findings F1 to F3), the static error and
  headers classes, packaging of `@mionjs/*` for scriptc, the binary recipe and the scriptc CI gate.
- The `Int32` mapping.
- The benchmark lane.
- Batches, the `compact` parser, `mionFetchMetadata` and `mionSyncRoutes` in a static build.
- Removing `typeof` checks the typed parse already did, and dropping identity calls.
- An escape hatch for loose types. None is designed now.
- One parse function per params type that joins parse and validate, fails fast and returns the same errors under
  scriptc and under JS. That is a later, separate piece of work. When it lands, `typed-parse-error` and the
  native / Node difference can go.
- A static router in the `code`, `functions`, `both` or `ts` emit modes.

## Open questions

Each has a recommended answer. The plan follows the recommendation. What the user already decided is in
"Decisions".

1. **Who makes the helpers compilable (F1 to F3)?** Recommended: the platform part, as a static router entry with
   class-method helpers and a `HeadersSubset` over a string record. Changing `createMionRouter` for everyone
   would break destructured helpers. Until then the generated code compiles only against the stand-in.
2. **A restore `TypeError` under Node** answers `typed-parse-error` where the dynamic router answers
   `serialization-error` (step 8). Recommended: accept, it is the same family of answer as decision 7 and goes
   away with the later joined parse. Alternative: map it only when the message starts with scriptc's wording,
   which ties mion to a message text.
3. **`dispatchRoute`, `replyFetch`, `readRequestBody`, `getPublicApi` natively.** They work in a static build run
   by Node and are missing from the native router entry, so scriptc reports "has no exported member" (step 8).
   Recommended: that message is enough, it is located and names the member. Alternative: a mion code at
   `mion compile`, which would also refuse them under Node, where they work.
4. **The `routes` binding (F15).** Recommended: keep `let routes` and the appended bind call. Alternative with
   no late write: the generated file exports one `makeStaticRouter(routes)` that returns the table, and the
   appended line calls `setStaticRouter(makeStaticRouter(routes))`; every caller then lives in that closure. It
   removes the report line, costs one closure, and needs its own scriptc run before it is chosen.
5. **Absent required params natively** read the parser's message for the empty params object (`none()`: a
   missing key `0` at `$`).
   Recommended: accept. Alternative: call `why<N>(raw)` for a clearer "got undefined" message, at the price of
   keeping the raw body until the member's turn.
6. **A member sent as `null` or as neither an object nor an array** is `typed-parse-error` natively, and "no
   params" or `serialization-error` under Node. Recommended: accept (decision 7). The mion client never sends either.
7. **`chains[].members` in the table.** It costs a few strings per route in a native binary and is only read by
   tools and tests. Recommended: keep it; drop it if the memory numbers of the benchmark part say so.
8. **One steps file for both routers?** Rejected in this plan (step 1): only the error texts are shared.
   Recommended: keep it so, and rely on the parity corpus. Revisit if the two drift in practice.
9. **A declared error in a return type** travels through the return type's own prepare function, by the
    class's data members. That needs the static error class to keep the same enumerable members as today's.
    Recommended: pin it with a parity case; the class itself belongs to the platform part.

## Done when

- `mion compile --emit-mode static` on a server project writes `<genDir>/router/bodies.generated.ts` and
  `calls.generated.ts`, appends the three lines to the `initRoutes` module, and the tree passes the strictest type
  check.
- Neither generated file, nor any file under `router/static/`, nor `router/lib/chainErrors.ts` holds an `any` or
  `unknown` keyword or an `as` outside the allowed forms. Golden tests, the repo contract test and the fuzz lane
  enforce it.
- A loose type that reaches a route fails a static build: `static-rpc-loose-type` for a raw, context or shared
  data type, the static function emit's error for a params, return or headers type. No router file is written.
  The same source builds and runs in the other emit modes.
- The static tree of the bench app and of the harder example runs under Node and answers like the `both` build.
- Request error texts live once, in `router/lib/chainErrors.ts`, and the dynamic router's existing suites pass
  unchanged.
- The response of a static build is a typed record per route, stringified by the runner, written by every
  adapter through `responseText`. A dynamic build's bytes are unchanged.
- The parity corpus passes for every listed shape and request, each listed difference has its pinned case, and
  the negative control fails as it should.
- Golden tests cover both files, every member kind and every result row has an arm, and the coverage tests prove
  it.
- Type ids, fn hashes, the build version and the function modules are unchanged by the generator.
- The nine `static-rpc-*` codes of step 10 exist, are errors, and each refusal writes no router file. Every
  refusal of step 8 has a mion code or a quoted scriptc message.
- A body the typed parse refuses answers `typed-parse-error` with the parser's path, typed in core and in the
  client; the same body under Node answers as the dynamic router does. Both are pinned by tests.
- The `staticrouter` fuzz lane runs SR1 to SR8 clean at its quick budget, with negative controls; any failure
  found is saved as a corpus case.
- With `MION_SCRIPTC_BIN` set, the opt in test passes the gate for both examples (`--tier static-only --fail-on
  blockers`, dynamic tier count 0, only allowed checked conversions) and gives equal output for valid requests.
  A valid body with params as objects takes the fast parse only; a tuple body is answered through the tuple
  fallback.
- The named exceptions E1 and X1 are the only ones, each with its test.
- The findings are recorded in the general plan.
- Docs listed above are updated.
- `pnpm test`, `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`, `pnpm run check:builds` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
