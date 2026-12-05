---
type: fix
spec: guidelines
status: done
created: 2026-12-04
---

# Default type parameters to "nothing", not `any`

## Intent

Several public types default a type parameter to `any` only so TypeScript stops complaining when the user writes
no argument. The result is unchecked code:

```ts
function getUser(): User | RpcError<'not-found'> { ... }
// client: error.errorData is `any`, so `error.errorData.anything.at.all` compiles
```

The intended meaning of "no argument" is "no data". mion is also getting ready for native builds (scriptc), where
`any` runs on a slow untyped path, so loose types matter for speed later too. This change does not depend on
scriptc: it is about correct types.

Decisions (user):

- `errorData` defaults to `undefined`: an error type written without data carries no data.
- One explicit catch-all, `AnyRpcError = RpcError<string, unknown>`, for the places that really mean "any error"
  (`@thrownErrors`, guards, internal plumbing).
- A bare `CallContext` means "no shared data", with an explicit catch-all for code that takes any context.

## Where the code is today (main, verified)

### Errors (`packages/core`)

- `src/errors.ts:88` `export class RpcError<ErrType extends string, ErrData = any>`; member
  `public readonly errorData?: Readonly<ErrData>` (:98); constructor (:106) infers `ErrData` from the
  `errorData` literal when no generic is written. `FatalError<ErrType, ErrData = any>` (:135).
- `src/types/general.types.ts`: `ErrData = any` on `RpcErrorParams` (:64, member :73), `RpcErrorWithPublic` (:80),
  `RpcErrorWithPrivate` (:84), `PublicRpcError` (:89, member :95), `AnyErrorParams` (:100).
- Typed today: `ValidationError = RpcError<'validation-error', ValidationErrorData>` (`errors.ts:16-21`);
  `core/src/headers.ts:30` passes its data type explicitly.
- Guards and helpers use the bare `RpcError<string>` (so `any` data): `markFatal` (:152), `isRpcError` (:168),
  `isFatalError` (:175), `isAnyError` (:181, also `TypedError<any>`), serializer registrations (:204-212).
  These become `AnyRpcError`.
- **No `AnyRpcError` exists on main.** Add it in `errors.ts`, exported.

### Code that puts data into an error declared without a data type (breaks when the default changes)

- `packages/rpc-router/src/middlewares/fetchMetadata.ts:40-44` returns `errorData: notFound` where the handler type
  declares `RpcError<'rpc-metadata-not-found'>` (`packages/core/src/types/middlewares.types.ts:44-48`): declare the
  data type.
- Thrown `FatalError`s with inferred data that land in `@thrownErrors` as `RpcError<string>`:
  `rpc-router/src/batches.ts` (:223, :279, :287, :302, :314, :386, :408), `dispatch.ts` (:299, :319, :355, :369),
  `routes/serializer.routes.ts:150`, `middlewares/syncRoutes.ts` (:32, :39). Their slots become `AnyRpcError`.

### Router error slots (`packages/rpc-router`)

- `src/types/context.ts`: `thrownErrors?: Readonly<Record<string, RpcError<string>>>` (:64),
  `fatalError?: RpcError<string>` (:80), `ResponseBody` `'@thrownErrors'?: Record<string, RpcError<string>>`
  (:111-113).
- `src/types/publicMethods.ts:28` `MayReturnError = void | RpcError<string> | Promise<RpcError<string> | void>`:
  check whether `void | AnyRpcError` is right or whether returning data-less errors is the meaning.
- `src/routes/errors.routes.ts`: the `@thrownErrors` route returns `Record<string, RpcError<string>>` (:22); the
  `mion@platformError` route returns `RpcError<string>` (:29-35). `src/dispatch.ts:80` `platformError`.
  These are catch-alls: `AnyRpcError`.

### Client (`packages/rpc-client`)

- `src/types.ts`: `HandlerErrors` (:135-137, `RpcError<string, any>`), `HandlerFailResponse` (:76),
  `ErrorOfType<E extends RpcError<string, any>>` (:84), `ErrorHandler<E extends RpcError<string, any>>` (:91),
  `ClientResponse` `'@thrownErrors'?: RpcError<string>[]` (:258-261). Constraints become `AnyRpcError`; a route's
  declared errors keep their own data type.
- Reads of `errorData` with no declared type, which rely on `any` today: `src/dispatch.ts:99`
  (`subRequest.error?.errorData?.typeErrors`), `src/middlewares/syncRoutes.ts:20,27`,
  `src/lib/fetchRemoteMethodsMetadata.ts:48-50`. Type them through the declared error (e.g. `ValidationError`).
- `src/lib/serializer.ts:165,174,180` rebuild errors as `new RpcError<string>(value)`: `AnyRpcError`.
- `src/subRequest.ts:17` `MionSubRequest<S = any, E extends RpcError<string, any> = any>` (internal, not exported):
  `S = unknown`, `E = AnyRpcError`, or no default where the client always knows them. `params: any[]` (:21),
  `serializedParams?: any[]` (:24), `call(): Promise<any>` (:47).
- `src/lib/typedEvent.ts:13` `TypedEvent<S = void, E ... = never, P ...>`: already "no data".

### Shared data (`packages/rpc-router`)

- `src/types/context.ts:16` `CallContext<SharedData extends Record<string, any> = any>`, `shared: SharedData` (:22).
- `src/types/general.ts:25` `RouterOptions<Req = any, SharedData extends Record<string, any> = any>`
  (`sharedDataFactory?: SharedDataFactory<SharedData>` :33). `Req` is the platform's raw request: out of scope.
- Router helpers already type a missing factory: `src/types/mionRouter.ts:54-55` (`WithShared`, `SharedOf` →
  `never`), `RouterCallContext<T> extends CallContext<SharedOf<T>>` (:102-104). Runtime: `src/callContext.ts:61,71`
  sets `shared: {}` without a factory. So today `ctx.shared` is typed `never` through the router's own helpers,
  `{}` at runtime, and `any` for a handler annotated with a bare `CallContext`.
- `src/types/publicMethods.ts:151` comment: "`ctx: any`, since `CallContext` is not assignable to a
  `ctx.shared: never` one".
- Tests that pin it: `packages/rpc-router/test/mionRouter.spec.ts:99-188` (incl. :106-110 "types ctx.shared as
  never without a sharedDataFactory", :118 "still accepts a handler annotated with a plain CallContext").

## Direction

- `ErrData` defaults to `undefined` on `RpcError`, `FatalError` and the five param / public types. Add and export
  `AnyRpcError = RpcError<string, unknown>` and use it at every catch-all place listed above. The same change was
  made once on branch `failed/initial-script-tc`, commit `b726b3e1f` ("feat(core)!: errorData defaults to
  undefined, add the AnyRpcError catch-all"): read it for the call sites it touched; the static-build commits
  around it are not part of this work. A user error type
  that carries data must declare it (or have it inferred from the constructor literal, as today).
- Bare `CallContext` = no shared data. A previous attempt (branch `failed/initial-script-tc`, commit
  "fix(router)!: a bare CallContext has no shared data, not any") settled on an exported `NoSharedData` = `object` (refuses
  non-objects, reading a key is an error, and a bare-context handler still fits a router that has a factory),
  plus `AnyCallContext = CallContext<any>` for router internals (context builders, handler constraints,
  `MionSecurityOptions.origins`). mion's own middlewares keep the bare form (they never read `ctx.shared`). Reuse
  that reasoning; check it against main, where `ctx.shared` without a factory is `never` through the helpers, and
  pick one consistent answer for both paths.
- `RouterOptions`' `SharedData` follows the same default.
- `MionSubRequest`: `unknown` / `AnyRpcError`.
- Sweep the other `= any` defaults in exported types of core, router, client and run-types. Out of scope (the
  `any` is a genuine catch-all): handler and method function types (`Handler`, `HeaderHandler`,
  `RawMiddlewareHandler`, `AnyHandler`, `RouteDef`, `MiddlewareDef`, `HeadersMiddlewareDef`, `RawMiddlewareDef`,
  `RouteMethod`, `MiddlewareMethod`, `HeadersMethod`, `RawMethod`, `PublicRoute`, `PublicMiddleware`,
  `PublicHeadersMiddleware`, the client's `RequestHandler`), `RouterOptions`' `Req`, core's `ctx: any` in
  `SyncRoutesHandler` / `FetchMetadataHandler` (so the client needs no router import), JIT fn types and `AnyFn`,
  `InputFromRef`, run-types class registry types (`AnyClass`, `SerializableClass`, `ClassSerializerEntry`).
  Arguable, decide and say why: `inputFrom`'s `MappedInput = any` (`rpc-client/src/batch.ts:82`), `RouteSubRequest`'s
  `RA = any` (`types.ts:177`).
- A breaking change for users: an error type that carries data must declare it; code reading `ctx.shared` must
  type its context. Mark it (`fix(core)!:` / `fix(router)!:`).
- The `rpc-handler-throws` lint rule (`ts-go-runtypes/pkg/diagnostics/codes_mionroute.go:19`) already steers users
  to return errors: keep it.
- The implementer plans the details.

## Tests

- Type tests (`expectTypeOf`, `@ts-expect-error`): `RpcError<'x'>['errorData']` is `undefined`; reading
  `errorData.foo` on it is an error; `RpcError<'x', {id: string}>` is typed; `AnyRpcError` accepts every error;
  a route returning `RpcError<'x'>` gives the client `errorData: undefined`; `(ctx: CallContext) => ctx.shared.x`
  fails; `AnyCallContext` accepts every context; a bare-context handler works in a router with and without a factory.
- Existing runtime tests that use `errorData: expect.anything()` (`rpc-router/test/lib/headers.spec.ts:147,426`,
  `dispatch.spec.ts:286,410`) and tests that read `errorData` untyped (`rpc-client/test/batch.spec.ts:911`,
  `lib/parity.ts:51`, `middlewareMode.e2e.spec.ts:83`) still pass, typed where needed.
- `packages/private-examples` type-checks (e.g. `src/introduction/eslint-rule-test.routes.ts:240`,
  `src/client/server.routes.ts`, `src/client/client.ts:44-51`).

## Docs

- `container/website/content/01.rpc/02.server/05.error-handling.md`, existing sections "Return Errors" and
  "Error Response Format": an error without a declared data type has no `errorData`; declare it to send data.
- `container/website/content/01.rpc/04.client/02.error-handling.md`, existing section "Handling Typed Errors".
- `container/website/content/01.rpc/02.server/03.call-context.md`, existing section "Sharing Data Between
  Handlers" (line 23 says "Without a factory, `ctx.shared` is typed `never`"): the bare `CallContext` rule and
  `AnyCallContext`; its example `packages/private-examples/src/router/call-context-shared-data.routes.ts`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `RpcError` / `FatalError` and their param types default `ErrData` to `undefined`; `AnyRpcError` exists and is
  used at every catch-all; the client gets `errorData: undefined` for a data-less declared error.
- Bare `CallContext` and `RouterOptions` mean no shared data, with `AnyCallContext` for internals.
- `MionSubRequest` and the swept types have no `any` default where "no data" is meant.
- Type tests pin the defaults and the catch-alls. Marked breaking.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: defaults mean "nothing" (approved 2026-12-05)

- Errors: `ErrData = undefined` on `RpcError`, `FatalError` and the five param / public types. Export
  `AnyRpcError = RpcError<string, unknown>` from `errors.ts`; every catch-all in core, router, client and the
  platforms uses it. The fetch-metadata handler type declares its not-found data.
- Shared data: `CallContext` defaults to an exported `NoSharedData = object`, `AnyCallContext = CallContext<any>`
  for router internals. The router helpers' no-factory path (`SharedOf`) also gives `NoSharedData` instead of
  `never`, so both paths agree. `RouterOptions`' `SharedData` follows.
- Client: `MionSubRequest<S = unknown, E extends AnyRpcError = AnyRpcError>`. Arguable ones: `inputFrom`'s
  `MappedInput = unknown` (the mapper's return always infers it), `RouteSubRequest`'s `RA = RemoteApi` (the
  constraint already is the catch-all); kept as `any` only where a real call site breaks.
- Tests: type tests for both defaults and both catch-alls; existing runtime tests typed where needed.
- Docs: server and client error-handling pages, call-context page and its example.

## What shipped (2026-12-05)

- As planned, with these decisions:
  - `RpcError.errorData` is `unknown extends ErrData ? ErrData : Readonly<ErrData>`, so `AnyRpcError`'s data reads
    `unknown`. The plain `Readonly<ErrData>` (as on main) makes it `Readonly<unknown>`, which is `{}`, and the
    generated encoders then write every thrown error's data as an empty object. A router test pins the data
    reaching `@thrownErrors` intact.
  - That member form costs 7 instantiations on the route step of `private-type-budget`'s lane comparison:
    budgets raised type-only 500 -> 507, builder 496 -> 502 (pg, mysql, sqlite). `initClient` drops 8, so the
    chain totals go down.
  - `MayReturnError` is `void | AnyRpcError | Promise<AnyRpcError | void>`: it means "may return any error".
  - `AnyRpcError` lives in `src/types/general.types.ts` with the other shared error types. `isAnyError` narrows to
    `TypedError<string>`, not `TypedError<any>`. The handler-type constraints keep `CallContext`: with
    `NoSharedData = object` a bare `CallContext` already takes every context. `AnyCallContext` stays where `any`
    does work: the context builders and `MionSecurityOptions.origins`.
  - `inputFrom`'s new default is breaking for a caller that writes only the source type: `asArg()` gives
    `unknown`. Marked `fix(client)!:`.
  - Found while typing the client's `typeErrors()` read: a params validator that threw made `typeErrors()` resolve
    to `[]`, which reads as valid. It now rejects with the `unexpected-validation-error`, with a test.
  - The router helpers' no-factory path gives `NoSharedData`, not `never`, the same as a bare `CallContext`.
    Tests that wrote `CallContext<never>` now write `CallContext`.
  - `inputFrom`'s `MappedInput` defaults to `unknown`. `RouteSubRequest`'s `RA` keeps `any`: a concrete API is not
    assignable to `RemoteApi` in that slot (its methods take the API as a parameter), and `RouteSubRequest<any>` is
    the catch-all every sub request fits.
  - Type tests for the error defaults live in `core/test/errors.spec.ts`, beside the runtime error tests.
  - Docs: the error-data text first went into "Return Errors" and "Error Response Format". The simplify-docs pass
    moved it to its own "Typing Error Data" section, one example per section, saying it once per page.
