---
type: feature
spec: full-plan
status: done
created: 2026-12-02
---

# Full Execution Chain Known at Build Time

One part of [the scriptc general plan](../scriptc-native-compile-plan.md) ("Work split" item 3, blocker 5).

**Needs first:** nothing. It can start now.

Words used here:

- **Chain**: the ordered list of middlewares and the one route that run for a route call.
- **Member**: one entry of a chain (a route or a middleware).
- **Raw middleware**: a middleware that gets the platform's request and response, no body params, no return data.
- **Private middleware**: a typed middleware with no params, no headers and no return data. Clients never see it.
- **Carrier**: an optional parameter nobody passes. Its type holds types the build reads. Example:
  `initRoutes(routes, buildVersion?, chainTypes?: ChainTypes<R, O>)`.
- **Static build**: a build in the `static` emit mode, the one a native compiler (scriptc) takes.
- **Loose type**: a written `any` or `unknown`.

**Strict rule** (user decision, general plan blocker 6): a static build is fully typed across the whole program.
No loose type in user types that reach a route, in generated code, or in mion's runtime on the static path. A
loose type there is a build error in a static build. Other emit modes keep today's rule: a written `any` /
`unknown` is data. No escape hatch is designed now.

What that means for this work, which runs in EVERY emit mode:

- It never fails a Node build for a loose type.
- A loose type inside a params, return or headers type is NOT this work's business. Those types have a type id,
  and the work that emits the static functions walks them and refuses them with its own build error.
- What that walk cannot see has no type id: the raw request and response types of a raw middleware, the context
  type a handler declares, the shared data type. This work records where one of those is loose (step 4, `loose`).
  The work that writes the static router turns a non-empty list into a build error. It owns that diagnostic,
  this work owns the fact. So every loose type has exactly one owner.
- `chain.json` itself is plain typed JSON: every field has one fixed type, no free-form value.

## Problem

A later piece of work writes a static router file for native builds: one arm per route that parses the whole body
and calls every chain member directly. For that the build must know, per route, the exact chain the runtime builds,
and for each member its kind, type ids, async flag, options, how many parameters its handler declares, whether
its return type holds an error, and whether its raw or context types are loose. Today the build knows only part
of it.

### How the runtime builds a chain today

All in `packages/rpc-router/src/router.ts` unless said.

1. **Global lists.** Start list begins as `{mionDeserializeRequest}`, end list as `{mionSerializeResponse}`
   (109-116). Both are raw, `alwaysRun: true` (`routes/serializer.routes.ts` 165-168).
2. **`addStartMiddlewares(defs, appendBeforeExisting = true)`** (275-282): default is `{...defs, ...existing}`, so
   added ones run BEFORE the body is parsed. With `false`: `{...existing, ...defs}`.
   **`addEndMiddlewares(defs, prependAfterExisting = true)`** (285-292): default `{...existing, ...defs}`, so added
   ones run AFTER the response is prepared. With `false`: `{...defs, ...existing}`.
   Both throw once the router is initialized (276, 286). Order is plain JS spread order: a repeated key keeps its
   first position and takes the last value.
3. **`mion.initRoutes(routes)`** (225-231) runs `initRouter` (247-259), which registers mion's two internal routes
   first (258, `routes/errors.routes.ts` 21-36), then `registerRoutes` (261-272). `registerRoutes` turns the two
   global lists into members (263-264, 673-687, ids are the keys, nest level 0), then walks the routes.
4. **`recursiveFlatRoutes`** (325-401) walks `Object.entries(routes)` in key order. It refuses: more than 10 levels
   (332), an empty level (336), a numeric key (344), `,` or `#` in a key (346, 348), an unsafe key (350), the batch
   key (352), `then` (355), a root key equal to a start or end key (359), an on-demand middleware not at the root
   before every route and group (362-368), a duplicated id (370, 375), a value that is no definition (383-386).
5. **`recursiveCreateExecutionChain`** (403-474). For a route:
   `levelMethods = [...pre, ...preLevel, route, ...postLevel, ...post]` (436-442) and
   `methods = [...startMiddlewares, ...levelMethods, ...endMiddlewares]` (443).
   `preLevel` / `postLevel` are the middlewares of any kind before / after the entry at the same level (421-429).
   A group passes `[...pre, ...preLevel]` and `[...postLevel, ...post]` down (464-470).
   `routeIndex` = start + pre + preLevel counts (451). The chain is stored by path:
   `getRoutePath(pointer, routerOptions)` = `basePath` + id + `suffix` (434, `packages/core/src/routerUtils.ts` 197).
6. **Body limit** per chain (445-449, `lib/bodyLimit.ts` 29-42): the route's own `maxBodySize`, else the sum of each
   member's `maxBodySize` option or its params' JSON maximum, times `maxBodySizeFactor`, floor 64, else unknown.
   Raw members and members with no params add nothing (17-23). The platform adapter can lower it later (733-743).
7. **Member facts.**
   - Route / middleware / headers middleware (506-557, 600-635): facts come from the injected marker payload
     (`packages/core/src/runtypes/mionAdapter.ts` 314-358): params count, names, rest flag, type ids,
     `hasReturnData`, returned header names, `isAsync` from the injected literal (305-311), JSON maximum.
     Options: `alwaysRun`, `parser` (route, then router, then default), `sanitizeParams` (route, then router),
     `maxBodySize`, `isMutation`, plus added keys (541-547, 620-627).
   - Raw (570-598): no type info at all (`lib/reflection.ts` 67-84, 114-120). `isAsync` is a runtime guess:
     `handler.constructor.name === 'AsyncFunction'` (`mionAdapter.ts` 299-301). A plain function returning a
     promise reads as sync until its first run (`dispatch.ts` 164-170).
   - On-demand (`lib/handlers.ts` 105-116, used only by `mionFetchMetadata`, `middlewares/fetchMetadata.ts` 97):
     kept in a runtime `WeakMap`. The member runs `onEveryCall` on every call and its handler only when the body
     has its key (560-568).
8. **Not-found chains** (477-495): `[thrower, ...start, ...end]` for `mion@notFound` and `mion@batchNotFound`.
9. **Batches** (`batches.ts` 207-257): `[...start, ...middle, ...end]`, where `middle` is each member chain's
   methods in route order, start / end ids skipped, duplicates dropped, mapping steps inserted (265).
10. **Dispatch** (`dispatch.ts` 93-128): members run in order. After a failure only `alwaysRun` members run (108).
    A member is awaited when `alwaysAwait` is on or it is async (115). Callers per kind: 209-248.
    The request body array form `/route [p1, p2]` is rebuilt as `{routeId: [...]}` (`serializer.routes.ts` 53-58).

### What the build sees today

The Go resolver writes `<genDir>/api/manifest.json` (`ts-go-runtypes/pkg/compiler/resolver/apigen.go` 480-516).
It finds `x.initRoutes(...)` calls (602-628), takes the call's RETURN type, which is `PublicApi<R>`, and walks it
(`pkg/compiler/apimeta/tree.go` 82-172).

| Input | Seen by the build today? |
| --- | --- |
| Routes, public middlewares, headers middlewares | Yes (`tree.go` 183-225) |
| Private middlewares | No. `PublicApi` drops them (`types/publicMethods.ts` 44-47, 55-66) |
| Raw middlewares | No. Dropped by the same filter; `tree.go` 14-18 knows types 1 to 3 only |
| Raw middleware options (`alwaysRun`) | No. `RawMiddlewareDef<H>` does not keep the options literal (`types/definitions.ts` 69-73, `types/mionRouter.ts` 180-185) |
| Raw middleware `isAsync` | No. Runtime guess only |
| Raw middleware request / response types | No. Both are `any` (`types/handlers.ts` 30-35) |
| How many parameters a handler declares | No. Only the params tuple, without the context |
| A loose raw request, raw response, context or shared data type | No. Nothing lists it |
| `addStartMiddlewares` / `addEndMiddlewares` | No. Nothing scans those calls |
| Internal start / end, internal routes, not-found chains | No. `tree.go` 109-110 says "minus the router's own start / end middlewares" |
| On-demand flag | Only by name, for `mionFetchMetadata` (`tree.go` 132-133, 339-353) |
| Nesting, pre / post per level | Yes, merged into one `middlewareIds` list per route, public ones only (`tree.go` 143-170) |
| Member order inside a level | Only when no spread is used. See finding 1 |
| Resolved options, widened ones | Yes (`tree.go` 278-314, `WidenedOptions`) |
| Router options (`basePath`, `suffix`, `alwaysAwait`, `maxBodySizeFactor`) | No |
| Chain body limit | No |
| Several `initRoutes` calls | Merged into one table, a differing id is listed as `ambiguous` (`apigen.go` 501-512) |
| A walk problem | Silently skipped (`apigen.go` 494-497) |

### Findings from this investigation (fix in this work)

1. **Spread order is wrong at build time.** `GetPropertiesOfType` in tsgo sorts members by where each key was
   declared (`third_party/tsgolint/typescript-go/internal/checker/checker.go` 21949-21974, `utilities.go` 343-390),
   not by JS spread order. Checked with the built binary: for `const a = {m1}; const b = {m2};
   initRoutes({...b, ...a, ...routes})` the manifest says `middlewareIds: ["m1", "m2"]`, the runtime runs `m2, m1`.
   The client only uses that list as a set (`packages/rpc-client/src/dispatch.ts` 400), so nothing breaks today.
   A static router would run the wrong order.
2. **A destructured `initRoutes` writes no manifest.** `initRoutesApiTypes` only matches `x.initRoutes(...)`
   (`apigen.go` 611). Checked with the built binary: `const {initRoutes} = createMionRouter(); initRoutes({...})`
   writes no `api/` directory. The build version slot is still filled, because that path reads the resolved
   signature (`apimeta/clientfetch.go` 142-157). The router says helpers are safe to destructure (`router.ts` 205-206).
3. **`serializeResponseBody(context, opts)`** (`routes/serializer.routes.ts` 102) names its second parameter
   `opts`, but a raw middleware is called with `(context, rawRequest, rawResponse, opts)` (`dispatch.ts` 218). The
   parameter is unused, and `RawReq = any` hides the mismatch (`types/handlers.ts` 30-35).

## What shipped, where it differs from the plan below

- **Names.** `InitRoutesCalls` shipped as `RouterCalls(checker, markerOpts, sourceFile, name)`: one finder for
  `initRoutes`, `addStartMiddlewares` and `addEndMiddlewares`, matched by declaration name and router module.
- **`ChainApi` distributes over a union** (`ChainEntry<Entry>`), so a member typed "one of two handlers" stays a
  union. The build refuses a union member or a union handler with `rpc-chain-routes-unreadable` ("one of several
  handlers") instead of guessing. TypeScript can still reduce `flag ? syncDef : asyncDef` to the sync type before
  the build sees it (a promise is assignable where `void` is expected): a known limit.
- **`mionSecurity`** got overloads: a list of origins returns a sync middleware type, a lookup function an async
  one. It used to return a union of both, which the chain could not read.
- **Module order follows the emitted JS.** An import whose bindings are all unused (or `import {} from`) is dropped
  by TypeScript, so its module never runs. `ModuleOrder` asks the checker's emit resolver which imports stay,
  unless `verbatimModuleSyntax` keeps them all. A global call in such a module is unproven. Found by the fuzz lane.
- **An unproven start or end list** writes `start: []`, `end: []` and no `notFound` chains, not a partial list.
  A global warning points at the add call, not at `initRoutes`.
- **Private middleware types fixed** (`IsPrivateDef`): an `async` handler with no params that resolves to nothing
  is private, as at run time. It was kept in `PublicApi`, so `manifest.json` listed it. Such an API gets a new
  build version once. A middleware that may return an error stays public, as at run time. Found by the fuzz lane.
- **`declaredBodySize`** mirrors `bodyLimit.ts` exactly, with or without `--json-max-bytes`; it is `null` only when
  the runtime limit is unknown.
- **Widened options.** A widened `basePath`, `suffix` or `maxBodySizeFactor` nulls only that value; another widened
  router option makes the router incomplete. A widened member option other than `description` leaves the member's
  chains out. A computed options value (`rawMiddleware(handler, options)`) types `alwaysRun` as an optional
  boolean: `AlwaysRunOf` reads that as widened, not as `false`. The helpers default their options to `NoOptions`
  (an empty object) so a call without options still reads `false`.
- **Start and end calls are unproven, not guessed**, when a module outside the router module's imports imports a
  call module first (the run order then starts elsewhere), or when the router module reaches a package the build
  reads only as types (`.d.ts`, `node_modules`) that imports `@mionjs/router`. mion's own packages are exempt.
  `import x = require(...)` is followed like an import.
- **A user middleware under mion's own key** (`mionDeserializeRequest`, `mionSerializeResponse`) replaces mion's row.
- **The carrier is found by its parameter name** `chainTypes`, so a routes object with groups named `routes` and
  `router` is not taken for it.
- **A spread copy of an on-demand middleware** (an object literal, in place or through `const`s) is not on demand:
  `markOnDemand` keys on the object it saw, so the runtime treats the copy as a plain middleware.
- **Numeric route keys** follow JS `Number()`: its whitespace set, one sign, and values past float64 (`1e1000`).
- **The site names no static build**, which has not shipped: the planned Raw Middleware sentence and the "only a
  static build refuses them" note are left out, with their `middlewares-raw-typed.routes.ts` example. The static
  router work adds them.
- **Internal members** come from the Go table: ids are `null` on mion's two internal routes and their `loose` lists
  are empty.
- **`addStartMiddlewares` / `addEndMiddlewares`** are an overload plus an implementation, so the unused type-only
  parameter trips no lint rule.
- **Tests.** The vite lane check is a Rollup-entry test (`build-rollup.test.ts`); both entries share the same
  generate step. The Go tests share one router stub, `testfixtures.RouterChainDTS`, pinned by
  `TestRouterChainDTS_SpellsTheShippedChainTypes`.

## Plan

Summary: the build reads member FACTS from types, member ORDER from source, and writes a server-only file
`<genDir>/api/chain.json`. `manifest.json` keeps its exact shape. What cannot be proven is listed in the file and
reported as a warning that a native build can turn into a failure.

### 1. Router types: carry the whole chain by type (`packages/rpc-router`)

- New `src/types/chainApi.ts`, type-only:
  - `ChainApi<R extends Routes>`: like `PublicApi` (`types/publicMethods.ts` 55-66) with three changes: no
    `IsPrivateDef` filter, one more arm for `{type: typeof HandlerType.rawMiddleware}`, no `Prettify`.
  - Each member keeps the four field names `PublicRoute` has (`type`, `handler`, `options`, `types`), so the Go
    reader `treeWalker.method` (`tree.go` 183-225) reads both shapes.
    `options` = `ResolvedRouteOptions` / `ResolvedMiddlewareOptions` (`types/resolvedOptions.ts` 32-34), and for raw
    a new `ResolvedRawMiddlewareOptions<RO>` (`alwaysRun`, `description`, added keys).
    `types` = `HandlerMethodTypes` / `HeadersHandlerMethodTypes` (`publicMethods.ts` 97-113), and for raw a new
    `RawMethodTypes<H>`: `{params: []; return: ReturnType<H>; headers: never; isAsync: HandlerIsAsync<H>}`.
    A raw member has no params and no return data: `ChainApi` gives it no type id of either kind.
    The raw request and response types are read from `handler` itself (step 4), not copied into `types`.
  - One more type-only field per member: `onDemand: true | false`, read from a type-only brand (step 3).
  - `ChainTypes<R, O, T>`: `{readonly routes?: ChainApi<R>; readonly router?: O; readonly shared?: SharedOf<T>}`.
    `shared` is the type of `ctx.shared` (the return type of `sharedDataFactory`, or the `withTypes` part). The
    build only reads it to look for a loose type.
- `types/mionRouter.ts` 200-203: `initRoutes` gets a third, type-only parameter
  `chainTypes?: ChainTypes<R, O, T>`. Never passed, never read at runtime. tsc never resolves it, so it costs no
  type work; only the build asks for it. Nothing returns `ChainApi`, so no client and no published API types see
  a private member.
- `router.ts` 275, 285: `addStartMiddlewares` / `addEndMiddlewares` become
  `<const M extends MiddlewaresCollection>(defs: M, flag?: boolean, chainTypes?: ChainTypes<M, never, never>)`.
- Type tests in `packages/rpc-router/test/types/`: every handler kind maps to the right member, a private and a
  raw middleware are kept, `Version` is still inferred on `initRoutes`.
- Keep `packages/private-type-budget/test/routerOptionKeys.test.ts` green: no new type cost per route.
- `packages/run-types/test/fuzz/apiids/routerStubPin.test.ts` pins the `initRoutes` spelling; it must still pass.

### 2. Raw middlewares: the helper does not change (DECIDED by the user)

No new helper and no new type. `mion.rawMiddleware` stays exactly as it is, for every build: the same handler
signature `(ctx, request, response, opts) => MayReturnError` (`types/handlers.ts` 30-35; `MayReturnError` is
`void | RpcError<string> | Promise<RpcError<string> | void>`, `types/publicMethods.ts` 28), the same options
(`description`, `alwaysRun`, `types/remoteMethods.ts` 83), the same runtime (`lib/handlers.ts` 94-98,
`dispatch.ts` 209-219).

What a raw middleware is, for the build:

- It takes no params and returns no data. So it is **not part of the JSON types**: no params type id, no return
  type id, no generated function, no key in a request body, no key in a response.
- It is one member of the chain with: its place, `alwaysRun`, `isAsync`, how many parameters its handler
  declares, whether it may return an error, and how its `request` and `response` parameters are typed.

How the build reads those facts, from what exists:

- **The handler type is already kept.** `RawMiddlewareDef<H>` has `handler: H` (`types/definitions.ts` 69-73),
  so `isAsync` (`HandlerIsAsync<H>`), `handlerParams`, `returnsError` and the raw parameter types are all read
  from the member's `handler` type. No marker slot is added: at run time the dynamic router keeps its own
  `isAsync` check (`mionAdapter.ts` 299-301).
- **The options literal is lost today, and one type-only change fixes it.** The helper already captures the
  literal (`const RO`, `types/mionRouter.ts` 180-184), but it returns `RawMiddlewareDef<H>`, whose `options` is
  declared `RawMiddlewareOptions` (`types/definitions.ts` 72). The Go walk reads a member's options from the
  type of its `options` property (`apimeta/tree.go` 219-223, `readOptions` at 278), so for a raw member it would
  see `alwaysRun?: boolean`, never `true`. `MiddlewareDef` does carry `RO` (`types/definitions.ts` 39-44).
  The change, the smallest one that works:
  - `types/definitions.ts` 69-73: `RawMiddlewareDef<H, RO extends object = RawMiddlewareOptions>` with
    `options?: RO`;
  - `types/mionRouter.ts` 184: the helper returns `RawMiddlewareDef<H, RO>`.
  It is type-only: no runtime line changes, and nothing a user writes changes. Options were never made
  literal-only: a computed options value still compiles, as today, and the build then reports
  `rpc-chain-option-widened` for it, as for every other helper.
  Not verified: this change was not type checked against the repo (the host is not built here). The type
  budget test and the router type tests are the check.
- **In a static build only, one rule:** the handler's `request` and `response` parameters must be written with
  a real type, the classes the platform adapter hands over. An unannotated, `any` or `unknown` raw parameter is
  listed in `loose` (step 4), and the static router work turns it into its build error. A handler that declares
  fewer parameters (only `ctx`, or `ctx` and `request`) has nothing loose there. Every other build keeps the
  `any` default (`types/handlers.ts` 30-35) and is not affected.

What was run under scriptc 0.4.17 for this shape (the gate: `scriptc coverage <entry> --tier static-only
--fail-on blockers` exits 0 AND no `in dynamic tier` line). Both probes are **stand-ins**, not mion's real
source: mion's real router entry does not compile natively today, the native build gets a second entry. Folder
`/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/raw/`, scratch only:

| Probe | Shape | Result |
| --- | --- | --- |
| `o2.ts` (stand-in) | a class-method `rawMiddleware<H>(handler, opts)`, handlers with 1, 2 and 3 parameters typed with platform classes, sync and async, `void` return, generated call with a base class to subclass cast | 33 of 33 static, 0 dynamic, output equal to Node |
| `o2d.ts` (stand-in, the real signature) | bound `(ctx, request: never, response: never, opts: RouterOptions) => MayReturnError`, `const RO` kept on the definition; one async handler with all four parameters that reads `opts` and returns `Promise<RpcError<'no-put'> \| void>`, one sync handler with two parameters that returns `RpcError<'no-del'> \| void`; the generated call passes the options record and tests the result with `instanceof Error` | 45 of 45 static, 0 dynamic, output equal to Node. The literal `alwaysRun: true` is read back from the definition |

So the 4th `opts` parameter and the `MayReturnError` return both compile static in the stand-in. Not verified:
the same against mion's real types, which waits for the native router entry.

Also in this step:

- Fix finding 3: drop the unused `opts` parameter of `serializeResponseBody`.
- The comment at `types/mionRouter.ts` 179 ("nothing compiled") stays true.

### 3. On-demand by type

- `lib/handlers.ts` 105: `markOnDemand` returns `Def & OnDemandDef`, where `OnDemandDef` is a type-only brand
  (`readonly onDemand?: true`). `ChainApi` copies it to `onDemand`. Pin the exact conditional with a type test:
  a plain `MiddlewareDef` must read `false`.
- The name-based check (`tree.go` 132-133) stays for the client lane, which reads published types.

### 4. Go: find every router and read its facts (`ts-go-runtypes/pkg/compiler`)

- `apimeta/tree.go` 14-18: add `TypeRawMiddleware = 4`.
- New `apimeta/chain.go`:
  - `InitRoutesCalls(checker, markerOpts, sourceFile)`: every call whose resolved signature is declared by
    `@mionjs/router` and is named `initRoutes` (`marker.CalleeIdentifierName`), whatever the call shape. Replaces
    the property-access test at `apigen.go` 611 for the manifest too (finding 2).
  - `ChainParam(checker, call)`: the parameter whose type has `routes` and `router` (the `ChainTypes` carrier).
  - `WalkChain(checker, chainApiType)`: a visitor with one arm per handler kind (route, middleware, headers
    middleware, raw middleware, group). It reuses `treeWalker.method`; raw skips the params / return checks
    through a flag inside the arm, never a second dispatch (`ts-go-runtypes/AGENTS.md`, visitor rule).
    It returns members by key per level. It does NOT decide order.
  - Member facts come from the reflection rows the runtime reads, looked up by type id in the session cache:
    params count, names, rest flag, required count, `hasReturnData`, header names, returned header names, JSON
    maximum. Mirror `runTypeHasData`, `getParamsFromRunType`, `getHeaderNamesFromRunType`
    (`packages/core/src/runtypes/mionAdapter.ts` 292, 271, 374). Never re-derive them from checker types.
  - `isPublic` mirrors `isPublicExecutable` (`types/guards.ts` 44-50).
  - `handlerParams`: how many parameters the handler's signature declares, the context included (`hello()` is 0,
    `(ctx, user)` is 2, a rest parameter counts as one). Read from the resolved signature of the member's
    `handler` type. The static router passes exactly that many arguments.
  - `returnsError`: true when the member's return type has an error member (core's `RpcError` or a subclass, or
    a plain `Error`). Read from the resolved return type of the member's `handler` with the checker, promise
    unwrapped, so it works for a raw member too (it has no return type id). The static router writes an
    `instanceof` test only for such a member.
  - `rawRequestType` / `rawResponseType`, raw members only: `"none"` (the handler does not declare the
    parameter), `"class"` (a class or interface type) or `"loose"`.
  - `loose`: every place the member names a loose type outside its type ids, as `{slot, text}`. `slot` is one
    of `rawRequest`, `rawResponse`, `context`. `text` is the type as written. Empty for a fully typed member.
    Read from the handler's resolved signature with the checker: the `any` / `unknown` flag on the parameter
    type, and for `context` on the type argument of `CallContext`. One level only: these are single named types,
    not data graphs.
  - An inferred `any` counts like a written one: what matters is what the type IS.
  - The router entry gets `sharedLoose`: true when the `shared` part of the carrier is `any` / `unknown` or has
    a member that is.
- Router options: read the `router` half of the carrier with `readOptions` (`tree.go` 278). Function values
  (`pathTransform`, `sharedDataFactory`) become presence flags. Defaults mirror `DEFAULT_ROUTE_OPTIONS`
  (`packages/rpc-router/src/constants.ts` 10-25) in Go constants.

### 5. Go: member order from source

Member facts come from types. Order comes from the `initRoutes` argument's syntax, because types lose spread order
(finding 1). Order only matters at a level that holds at least one middleware.

- New `apimeta/chainorder.go`: a visitor over the argument expression, one arm per node kind, with the coverage
  test the visitor rule asks for.
  - Object literal with no spread: key order is the literal's own property order.
  - Spread element: resolve its expression, then merge like JS (a repeated key keeps its first position).
  - Identifier: follow imports and aliases to a `const` with an initializer, then recurse.
  - `as const`, `satisfies`, parentheses, non-null: unwrap.
  - A group value (`users: usersRoutes`): the same walk on the value expression.
  - Anything else (call result, `let`, conditional, property access, a type-only declaration): not proven.
- The key set from syntax must equal the key set of the level's type, else not proven.
- Not proven AND the level holds a middleware: `rpc-chain-order-unproven`. Not proven with routes and groups only:
  fine, sibling order changes no chain.
- Known limit, documented: an object mutated after its declaration is not seen.

### 6. Go: `addStartMiddlewares` / `addEndMiddlewares`

- New `apimeta/chainglobals.go`: finds calls by resolved signature declared by `@mionjs/router`, like
  `routerinit.IsFactoryCall` does for the factory (`routerinit/routerinit.go` 118-145), with a text pre-filter.
- A call is proven when all of these hold:
  1. It is a statement at the top level of its module, not inside a function, `if`, loop or `try`.
  2. It sits in the `initRoutes` module before that call, or in a module that module imports statically (any
     depth). Order across modules is ES module order: depth first, in import order, each module once.
  3. Argument 1 resolves through the step 5 walk, and every value has a literal handler type.
  4. Argument 2 is absent or a `true` / `false` literal.
- One more accepted shape: the calls and `initRoutes` in the same block of one function, in that order.
- The build replays the proven calls on `{mionDeserializeRequest}` / `{mionSerializeResponse}` with the spread
  rules of `router.ts` 277-281, 287-291.
- Anything else is `rpc-chain-global-middlewares-unproven`: a call inside a function or a branch, a dynamic
  `import()`, an argument built at runtime, a non-literal flag, or a call in a module no `initRoutes` module imports
  (the build cannot tell which router it belongs to). The message names the fix: write the list as an object
  literal, at the top of the module that calls `initRoutes` or of one it imports.
- A root route key equal to a start or end key is refused like the runtime does (`router.ts` 359).

### 7. Go: assemble chains (`resolver/chaingen.go`, new)

- Per `initRoutes` call: internal members first, then the walk of steps 4 to 6, then per route
  `methods = [...start, ...pre, ...preLevel, route, ...postLevel, ...post, ...end]` and `routeIndex`.
- Internal members and routes are a small Go table (ids, kind, `alwaysRun`, async flag): `mionDeserializeRequest`,
  `mionSerializeResponse`, the `mion@notFound` and `mion@batchNotFound` throwers, the `@thrownErrors` and
  `mion@platformError` routes (`packages/core/src/constants.ts` 36-46). A parity case pins the table against the
  real router.
- `declaredBodySize` mirrors `resolveChainMaxBodySize` (`lib/bodyLimit.ts` 29-42); `null` when a member has no
  JSON maximum, when `maxBodySizeFactor` is not a literal, or when the build runs with `--json-max-bytes=false`.
- `path` is written only when `basePath` and `suffix` are literals and there is no `pathTransform`; else `null`.
- Mirror the structural refusals of `recursiveFlatRoutes` (step 4 of the runtime list). A router the runtime would
  refuse gets `rpc-chain-routes-unreadable` with the reason.
- Batches are not written. The merge rule of `batches.ts` 207-257 works on the rows as they are; a parity case
  proves it.

### 8. Output: a separate server-only file

Decision: do NOT extend `manifest.json`.

- Its rows are hashed into the build version every client compares (`apimeta/manifest.go` 39-61,
  `resolver/apiversion.go` 174-188) and compared field by field by `mion api-check` (`manifest.go` 150-165).
  A new field changes every build version and every check.
- `mion api-types` copies `manifest.json` into a published types package (`pkg/cli/apitypes_cli.go` 118). Private
  and raw middleware names must not ship to clients.

New file `<genDir>/api/chain.json`, constant `ApiChainFile` next to `ApiManifestFile`
(`pkg/constants/constants.go` 378-379). Written by `generateApiBundle` beside the server manifest
(`apigen.go` 339-384) with `writeIfChanged`, removed when the program has no `initRoutes` call. It is a `.json`
file like the manifests, which already survive the module prune at `apigen.go` 373. `api-types` and `api-check`
never read it.

```json
{
  "kind": "chain",
  "version": 1,
  "routers": [
    {
      "file": "src/server.ts",
      "complete": true,
      "router": {"basePath": "", "suffix": "", "pathTransform": false, "alwaysAwait": true,
                 "maxBodySizeFactor": 2, "releaseRawBody": true, "widened": [], "sharedLoose": false},
      "start": ["rateLimit", "mionDeserializeRequest"],
      "end": ["mionSerializeResponse", "accessLog"],
      "members": {
        "auth": {
          "type": 3, "pointer": ["auth"], "nestLevel": 0, "internal": false,
          "isAsync": false, "isPublic": true, "onDemand": false, "handlerParams": 2, "returnsError": false,
          "loose": [],
          "options": {"alwaysRun": false, "parser": {"params": "clone", "return": "clone"}},
          "widenedOptions": [],
          "paramsId": "a7xysOB", "returnId": "I75q8Dz", "headersId": "Qw12abc",
          "paramsCount": 0, "paramsRequired": 0, "paramNames": [], "paramsRest": false,
          "hasReturnData": false, "headerNames": ["authorization"], "returnHeaderNames": [],
          "paramsJsonMaxBytes": 2
        }
      },
      "routes": {
        "users/getById": {
          "path": "/users/getById", "routeIndex": 3,
          "methods": ["rateLimit", "mionDeserializeRequest", "auth", "users/getById", "mionSerializeResponse", "accessLog"],
          "declaredBodySize": 128
        }
      },
      "notFound": {"mion@notFound": ["mion@notFound", "rateLimit", "mionDeserializeRequest", "mionSerializeResponse", "accessLog"]},
      "unproven": []
    }
  ]
}
```

- One `routers` entry per `initRoutes` call, in file then position order. `file` is relative to the tsconfig
  directory, with `/`. No merge, so no "ambiguous" list.
- Raw members carry no `paramsId`, `returnId` or `headersId` and none of the params facts: a raw middleware is
  not part of the JSON types. They carry `rawRequestType` / `rawResponseType`, and `options` with the literal
  `alwaysRun` (step 2). Keys sorted,
  newline at the end, like `Manifest.Render` (`manifest.go` 73-83).
- `loose` and `sharedLoose` do NOT touch `complete`. A loose type breaks nothing in a Node build, and the chain
  is still proven. `complete` only says "the order and the members are known". The static router work checks
  both: `complete` must be true AND every `loose` list empty.
- Every field has one fixed type (string, number, boolean, a list or a record of those, or `null` for "not
  known"). Go writes it from typed structs, and a reader can declare one exact type for the whole file. There is
  no free-form value in it.
- `complete: false` when anything is unproven. `unproven` lists `{code, id, reason}`. A route whose chain is not
  proven is left out of `routes`; its members stay in `members`.
- **Never feeds a type id, a fn hash, the build version or the disk cache key.** The pass only reads ids the marker
  sites already assigned (`AssignIDUnder`, as `apigen.go` 632-653 does). No extension point is added.

### 9. Diagnostics

Follow `.agents/skills/add-diagnostic/SKILL.md` steps 1, 2 and 8. Steps 3 to 7 do not apply: these codes are not
raised from a type graph and emit no function.

- New area `rpc-chain`: add it to `areas` (`pkg/diagnostics/catalog.go` 267), add a subsystem row in
  `scripts/core/gen-diagnostics-catalog.mjs`, run `pnpm miondevx core codegen all`.
- New `pkg/diagnostics/codes_chain.go`. Every row: `Family: FamilyMionRoute`, `Level: LevelWarning`,
  `Completeness: true`, `Scope: ScopeNotSource`, `Raised: RaisedWholeProgram`, with `Headline`, `Summary`, `Fix`,
  written like the batch rows (`codes_batch.go` 41-60).

| Code | When | Args |
| --- | --- | --- |
| `rpc-chain-routes-unreadable` | The routes of an `initRoutes` call cannot be read: `any`, a widened `Routes`, an unresolved type parameter, a member that is no definition, or a router the runtime refuses at start | reason |
| `rpc-chain-order-unproven` | A level holds a middleware and its key order cannot be read from source | level path, reason |
| `rpc-chain-global-middlewares-unproven` | An `addStartMiddlewares` / `addEndMiddlewares` call the build cannot place or read | callee, reason |
| `rpc-chain-option-widened` | An option the chain file carries is not a literal (`alwaysRun`, `parser`, `maxBodySize`, a router option) | option, member id or `router` |

Why a warning with the completeness bit: for a Node build nothing is broken, the runtime builds its own chain. The
chain file is unfinished content. `pkg/diagnostics/AGENTS.md` says such a code is a warning, and a gate that fails
on unfinished content keys on the bit (`catalog.go` 180-181, 391-393). The static router build is that gate: it
raises its own error (`static-rpc-chain-incomplete`) when `complete` is false. So "the chain is visible or the
build fails" holds for static builds and breaks no existing Node build.

No code here for a loose type. This work reports no diagnostic for one, in any mode: it only fills `loose`. The
error (`static-rpc-loose-type`) belongs to the static router work, is an error, and fires only in a static build.
One owner, so a type is never reported twice by these two pieces of work.

Add one line to the Gotchas of `pkg/diagnostics/AGENTS.md` saying this.

### 10. Small fixes that ride along

- `manifest.go` 31 and `tree.go` 38-39 say `MiddlewareIds` is "in execution order". It is the API type's order
  (finding 1). Fix both comments: the list is a set. Do not change the rows.
- `apigen.go` 494-497: a routes type the walk cannot read is no longer skipped in silence; the chain pass reports it.

## Tests

### Go

- `apimeta/chain_test.go` (new):
  - `WalkChain` reads every handler kind, a private middleware, a raw middleware, nested groups.
  - Coverage test for the kind switch: loops the four handler kinds plus group, fails on a kind with no arm.
    Break one arm on purpose once and watch it fail.
  - Widened `alwaysRun` lands in `WidenedOptions`.
  - `handlerParams`: no parameter, context only, context plus two, context plus a rest parameter, a headers
    middleware, a raw handler with 1, 2, 3 and 4 parameters.
  - `returnsError`: a return type with `RpcError`, with a subclass, with a union holding one, with none, `void`.
  - `returnsError` on a raw member that returns an error or `void`.
  - `loose`, one row per slot: `any` and `unknown` as the raw request, as the raw response, as the
    `CallContext` type argument; `sharedLoose` for a loose shared data type and for one loose member of it. A
    fully typed member gives an empty list. An inferred `any` (a parameter with no annotation in a non-strict
    fixture) is listed too.
  - A param typed `unknown` does NOT show in `loose`: that slot has a type id and another piece of work owns it.
  - `rawRequestType`: `none`, `class`, `loose`. A raw row has no `paramsId` and no `returnId`.
  - a raw member's literal `alwaysRun: true` is read from its `options` type, and a computed one is widened.
  - `complete` stays `true` when the only finding is a loose type, and no diagnostic is raised for it.
- `apimeta/chainorder_test.go` (new): one row per syntax kind (literal, shorthand, spread of a local const, spread
  of an imported const, `as const`, `satisfies`, parentheses, computed key from a const, nested group by name) and
  one row per refused kind (call, conditional, `let`, property access). The exact case of finding 1 must give
  `m2, m1`.
- `apimeta/chainglobals_test.go` (new): default and `false` flags for both functions, two calls in one module, a
  call in an imported module, import order across two modules, a repeated key; and each unproven shape.
- `resolver/chaingen_test.go` (new, beside `apigen_test.go`): `chain.json` content for a server fixture; removed
  when the program has no router; `manifest.json` bytes and build version equal with and without private and raw
  members; two `initRoutes` calls give two entries; a destructured `initRoutes` writes both files (finding 2).
- Marker coverage rule, paired tests: a chain row's `paramsId` equals `getRunTypeId<[id: number]>()` and equals
  `getRunTypeId(value)`, and the two forms equal each other. Model:
  `TestApiGen_MarkerFormsAgreeWithTheBundledParamsId` (`apigen_test.go` 637).
- Raw `isAsync` by type: a `rawMiddleware` member reads `true` for an `async` handler and for a plain function
  typed to return a promise, `false` for a sync one. No marker slot is filled.
- The Go fixtures use a small router stub, like `apiServerRouterDTS` (`apigen_test.go` 380-391). Add a test that
  pins the stub's `ChainApi` and `ChainTypes` spellings against `packages/rpc-router/src/types/chainApi.ts`, read
  through `testfixtures.Repo`.
- `diagnostics`: catalog tests pass with the four rows; one test per code that it is raised by generate only.

### JS, unit level

- `packages/rpc-router/test/router.spec.ts`: every existing `rawMiddleware` case passes untouched; a hand-built
  raw definition still registers. The "add start and end global middlewares" case
  (368) still passes with the generic signatures.
- `packages/rpc-router/test/types/`: the type tests of step 1 and 3.
- `packages/rpc-router/test/types/`: `rawMiddleware` returns `RawMiddlewareDef<H, RO>` with the options literal
  kept; it still accepts a computed options value, handlers with 1 to 4 parameters, class typed raw parameters,
  and a returned error; with no annotation its raw parameters stay `any` (a type test, so the helper cannot
  drift).
- `packages/devtools/test/compile-cli-mion.test.ts`: `mion compile` writes `api/chain.json` beside
  `manifest.json`; `mion api-types` output does not contain it (extend the file list assert at 499).
- `packages/devtools/test/vite/`: the vite lane writes the same file.

### Parity: runtime chain equals build chain

The guarantee that the two cannot drift. Lives in `packages/private-test-router-fuzz` (it already has the router,
the plugin and the binary; the router's own test tree must not import a downstream package).

- `test/chain/chainParityHarness.ts`:
  1. Writes one router shape as source into a temp project inside the package (so `@mionjs/router` resolves).
  2. Runs the real `mion compile` once: it emits the JS and `chain.json`.
  3. Loads the emitted JS in a fresh module graph (`vi.resetModules()`), then dumps the runtime through public
     getters only: `getAllExecutablesIds`, `getRouteExecutable`, `getRouteExecutionChain`, `getRoutePath`,
     `getRouterOptions`, `getNotFoundExecutionChain`, `startMiddlewares`, `endMiddlewares`, `isPublicExecutable`.
  4. Compares, per route: `methods` ids in order, `routeIndex`, `declaredBodySize`. Per member: `type`,
     `alwaysRun`, `isAsync`, `hasReturnData`, `paramsCount`, `paramNames`, `paramsRest`, params and return ids,
     `headerNames`, resolved `parser` and `sanitizeParams`, `pointer`, `nestLevel`, `isPublic`, and
     `handlerParams` against `handler.length` of the runtime definition (skipped for a handler with a default
     value or a rest parameter, where `length` means something else). Also the start list, the end list and both
     not-found chains.
  5. Cross-check: the manifest's `middlewareIds`, as a set, equals the runtime route's `middlewareIds`.
  6. `chain.json` is read through ONE declared type (`ChainFile`, exported by the harness, no loose type in it)
     with a strict reader that fails on a missing or extra key. So the file's shape is pinned, and a later
     consumer can copy the type.
- `test/chain/chainParity.test.ts`, always in `pnpm test`, one case per shape:
  - every handler kind alone: route, query, mutation, middleware, private middleware, headers middleware, raw;
  - three nesting levels with pre and post middlewares at each level;
  - a middleware between two routes, and a route between two middlewares;
  - `addStartMiddlewares` and `addEndMiddlewares`, default flags, `false` flags, two calls each, a typed
    middleware with params in the start list;
  - the docs example `packages/private-examples/src/router/middlewares-failed-requests.ts` as written;
  - `alwaysRun` on each kind;
  - `mionFetchMetadata` (on-demand) and `mionSyncRoutes` at the root;
  - a `mionSecurity(...)` middleware (made inside a factory function);
  - routes built with spreads, local and imported (finding 1);
  - destructured helpers and a destructured `initRoutes` (finding 2);
  - router options: `basePath`, `suffix`, router-wide `parser`, `sanitizeParams`, `alwaysAwait: false`,
    `maxBodySizeFactor`;
  - route options: per-route `parser`, `maxBodySize`, added handler keys through `withTypes`;
  - async forms: `async` function, plain function returning a promise, sync, for typed and raw members. For a
    raw member that is a plain function returning a promise the runtime reads sync until its first run, the
    build says async: the harness asserts exactly that pair;
  - a raw middleware with class typed `request` and `response` parameters (empty `loose`), and one with no
    annotation that reads its request (`loose` lists `rawRequest`, the build still succeeds: these cases run
    in a non-static mode);
  - a handler that declares `CallContext<any>`: `loose` lists `context`, `complete` is `true`, the Node run works;
  - a batch: register one with `registerBatches`, compare the runtime merged chain with the merge rule applied to
    the build rows;
  - the internal table: the two default members, the two internal routes, the two throwers.
- Unproven shapes, one case each: the build reports the code, `complete` is `false`, and the route is absent from
  `routes`: add call inside a function, add call after a dynamic import, runtime-built list, non-literal flag,
  routes from a function call with a middleware at that level, widened `alwaysRun`, a generic wrapper around
  `initRoutes`.
- Runtime refusals, one case each (numeric key, reserved name, on-demand below the root): the runtime throws and
  the build reports `rpc-chain-routes-unreadable`.
- Negative control: swap two ids in a good `chain.json` and check the comparer fails.
- Update `packages/private-test-router-fuzz/AGENTS.md`: it now hosts two suites.

## Docs

- `container/website/content/01.rpc/02.server/02.middleware.md`:
  - existing section "Raw Middleware": nothing changes for a Node build. One sentence: a static build needs
    the `request` and `response` parameters written with the platform's classes;
  - new section under "Execution Chain": what the build can read (object literals, spreads of consts, where
    `addStartMiddlewares` / `addEndMiddlewares` must sit) and what it reports when it cannot.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing section "Output Locations": a row for
  `<genDir>/api/chain.json`, server only, not part of `api-check`. One sentence: it also lists a raw or context
  type written as `any` or `unknown`, which only a static build refuses.
- `container/website/content/02.runtypes/07.diagnostics/02.all-diagnostics.md`: the `rpc-chain` section, from the
  generated catalog.
- Examples under `packages/private-examples/src/router/`: one raw middleware with typed `request` and
  `response`; the existing raw ones must still compile, unchanged.
- Could go stale once this merges: blocker 5 in `docs/scriptc-native-compile-plan.md`,
  `packages/private-test-router-fuzz/AGENTS.md`,
  `ts-go-runtypes/pkg/diagnostics/AGENTS.md`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

A good candidate. The oracle is cheap and strong: compare to a trusted source, the running router.

- Generator `test/fuzz/chain/chainShapeGen.ts` in `packages/private-test-router-fuzz`, seeded with
  `withSeededRandom` / `mixSeed` from the run-types fuzz core. It draws: depth 0 to 3, 1 to 5 entries per level,
  each entry a route, a middleware of any kind or a group; options from a small set; 0 to 2 add calls per list
  with random flags; spreads of local or imported consts; inline or named definitions.
  It only draws shapes the runtime accepts, so every run must come out `complete: true`.
- Rules: C1 the parity compare of the harness holds. C2 two builds of one shape write the same bytes.
  C3 `manifest.json` is byte-equal to the one built from the same shape with its private and raw members removed.
  C4 the `loose` lists are exact: the generator types the raw request, the raw response or the context of some
  members as `any` / `unknown` and remembers where; every planted place is listed, and a member with none
  planted has an empty list. Count the rounds that planted one; the run fails when the count is zero.
  C5 the file parses through the strict `ChainFile` reader of the harness.
- `test/fuzz/chain/chainParityFuzz.integration.test.ts`, lane `chainparity` in the `FUZZ` table of
  `scripts/miondevx.mjs` (model: the `apiids` row at 122), driven by `MION_FUZZ_ITER`, replay with
  `MION_FUZZ_SEED`.
- Negative controls inside the integration test, like the `apiids` lane has: swap two ids in a chain (C1), and
  drop one entry from a `loose` list (C4).
- Each failure is shrunk and saved as a case of `chainParity.test.ts`.
- Use the `fuzzy-testing` skill when building it.

## Out of scope

- The static router file, the generated body parser and the generated calling file.
- The static build errors. The static router work raises them from this file's facts: `complete: false` and a
  non-empty `loose` list both stop a static build there.
- The native adapter, packaging, the scriptc build and its CI gate.
- The `RawHandle` class a native raw middleware is typed with: the static router work creates it, and that work
  checks a raw parameter's class against it.
- Any change to what `rawMiddleware` accepts or does at run time (step 2: one type-only change, nothing else).
- Checking a loose type inside a params, return or headers type, or in a type a `createX` call site names. The
  static function emit owns that, with its own build error.
- Printing wire types. A chain row gives type ids; another part of the general plan prints the types.
- A `batches` section in `chain.json`, GET `?data=` bodies, the compact parser.
- Changing `manifest.json` rows, `mion api-check` or `mion api-types` output.
- A new public API for global middlewares (for example a list passed to `initRoutes`).
- Where each handler value lives, so a generated file can import it.

## Open questions

Each has a recommended answer the plan above already follows. Confirm or change before building.

1. **Level of the new codes.** Warning with the completeness bit, or an error in every build? Recommended: the
   warning. An error would stop Node builds, and this repo's own router specs, that call `addStartMiddlewares`
   inside a test body.
2. **Carrier.** A type-only third parameter, or a type-only `types` field on every definition? Recommended: the
   parameter. It costs tsc nothing; the field adds type work to every route declaration.
3. **Global middlewares.** Keep the call scan with its limits, or add a typed list on `initRoutes`? Recommended:
   keep the scan now.
4. **Manifest `middlewareIds` order** (finding 1). Leave it as a set, or fix the order? Recommended: leave it. A
   client build reading published types cannot see source order, so both sides could never agree on a fixed order.
5. **File place.** `<genDir>/api/chain.json` or under `rpc/`? Recommended: `api/`, beside the server manifest.
   `rpc/` is removed when the program has no batch (`resolver/rpcgen.go` 125-131).
6. **Internal members.** A Go table pinned by a parity case, or read from the router package's types? Recommended:
   the table. The carrier does not exist inside the router's own module-level definitions.
7. **`declaredBodySize` in version 1.** Recommended: yes, the static router needs the limit per route.
8. **An inferred `any` in `loose`.** A parameter with no annotation in a project without `noImplicitAny` is
   `any` without the word being written. Recommended: list it. The rule is about what compiles fully static,
   not about spelling.
9. **`loose` in every mode, or only in static mode?** Recommended: every mode. The walk is cheap, the file then
    has one shape, and a Node user can see what a static build would refuse before switching.

## Done when

- A server build writes `<genDir>/api/chain.json` with one entry per `initRoutes` call: every member (routes, public,
  private, headers, raw, internal, start and end ones) and every route's ordered chain.
- `manifest.json`, the build version, every type id and fn hash are unchanged for an unchanged API; `api-check`
  and `api-types` behave as before.
- `rawMiddleware` is unchanged for users and at run time. `RawMiddlewareDef` carries its options literal
  (type-only), so the build reads `alwaysRun`; `isAsync` comes from the handler type. A raw row has no type ids.
- Every member row carries `handlerParams`, `returnsError` and an exact `loose` list; the router entry carries
  `sharedLoose`. A loose type never changes `complete` and raises no diagnostic here.
- `chain.json` reads through one strict declared type with no loose type in it.
- The three findings are fixed: spread order, destructured `initRoutes`, the `serializeResponseBody` parameter.
- The four `rpc-chain-*` codes exist as warnings with the completeness bit and show in the generated catalog.
- The parity corpus passes for every listed shape, the unproven and refusal cases report their code, and the
  negative control fails as it should.
- The `chainparity` fuzz lane runs C1 to C5 clean at its quick budget; any failure found is saved as a corpus case.
- `pnpm test`, `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`, `pnpm run check:builds` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own.
