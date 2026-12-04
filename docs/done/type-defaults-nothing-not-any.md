---
type: fix
spec: guidelines
status: ready
created: 2026-12-03
---

# Default type parameters to "nothing", not `any`

## Intent

Several public types default a type parameter to `any` only so TypeScript stops complaining when the
user writes no argument. The result is unchecked code: `(ctx: CallContext) => ctx.shared.anything` compiles.
The intended meaning of "no argument" is "no data". Errors already moved to that rule: `ErrData` defaults
to `undefined`, the data type is read from the value where the error is created, and one explicit catch-all
type (`AnyRpcError`) covers the places that really mean "any error". Apply the same rule to the remaining
cases.

It also matters for native (static) builds: a loose shared data type is listed as loose in the build's
chain data, and the generated static router refuses it. Today every app that writes `CallContext` with
no argument would fail a static build. This must land before the generated static router work.

## Direction

In scope:

- `packages/rpc-router/src/types/context.ts:16`: `CallContext<SharedData extends Record<string, any> = any>`.
  Default to "no shared data" (pick the type that makes reading `ctx.shared.x` a type error), and add an
  explicit catch-all (e.g. `AnyCallContext`) for router internals that accept any context.
- `packages/rpc-router/src/types/general.ts:25`: the `SharedData` parameter of `RouterOptions`, same rule.
  The factory's written return type stays the source of `ctx.shared`'s type.
- `packages/rpc-client/src/subRequest.ts:17`: `MionSubRequest<S = any, E = any>`: `unknown` /
  `AnyRpcError`, or no default where the client always knows them.
- Sweep for other `= any` defaults that follow the same "no argument means no data" intent, and treat
  them the same way. Replace each catch-all use of the bare form with the explicit catch-all type.

Out of scope (the `any` is needed or correct):

- Catch-all function types: `Handler`, `AnyHandler`, `RouteMethod`, `MiddlewareMethod`, `HeadersMethod`,
  `RawMethod`, `PublicRoute`, `PublicMiddleware`, `RawMiddlewareDef`, the client's `RequestHandler`. With
  strict function types only `any` (or `never`) accepts every handler.
- `unknown` defaults that mean "not known yet": run-types function and mock types, the Standard Schema
  types (they mirror an external spec), the Cloudflare `Env`.
- `RouterOptions`' `Req` (the platform's raw request): a static build already refuses a loose raw type.

This is a breaking change for users: a handler that reads `ctx.shared` must type its context, and code
that used the bare form as a catch-all switches to the catch-all type. Mark it as breaking. Type tests:
no argument means no data, a typed argument is checked, the catch-all accepts every form. Check that a
static build no longer reports loose shared data for an app that writes no shared data. The implementer
plans the details.

## Docs

`container/website/content/01.rpc/02.server/03.call-context.md`, existing section on shared data: the
default and when to type the context. The client page that documents sub-requests, if it shows the
types.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `CallContext`, `RouterOptions` and `MionSubRequest` default to "nothing", with explicit catch-all types
  where any value is meant, and every mion use site is updated.
- Type tests pin the defaults and the catch-alls. Marked as a breaking change.
- A static build of an app with no shared data reports no loose shared data.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own.

## Plan: defaults to "nothing" (approved 2026-12-04)

- `CallContext<SharedData = {}>`: `{}` is what the runtime sets without a factory, reading `ctx.shared.x` is a
  type error, and a bare-context handler still fits a router that has a factory (`{user}` is assignable to `{}`,
  not to `never`). New `AnyCallContext = CallContext<any>` for code that takes any context.
- `RouterOptions<Req = any, SharedData = {}>`. `MionSubRequest<S = unknown, E = AnyRpcError>`.
- Handler constraints, the context builders and `MionSecurityOptions.origins` switch to `AnyCallContext`.
- Sweep: the other `= any` defaults are catch-alls or always inferred (`inputFrom`'s `MappedInput`, run-types
  class registry types, `RouteSubRequest`'s `RA`, handler / def / method types), left as is.
- The Go test stub's `CallContext` mirrors the new default.
- Type tests pin the defaults and the catch-all, including `(ctx: CallContext) => ctx.shared.x` failing.
  A chain parity case proves a static build of a bare-context app with no factory lists no loose context and
  raises no `static-*` diagnostic.
- Docs: the call context page's shared data section. Breaking: `fix(router)!:`.

## What shipped

- The default is the exported `NoSharedData` (`object`): any non-object is refused too, and hovers name the meaning.
- `RawMiddlewareHandler`'s `opts` default takes any shared data, like the other handler catch-alls.
- `createCallContext` / `createContextFromChain` return `AnyCallContext`: they build the context of any router.
- mion's own middlewares and internal helpers keep the bare `CallContext`: they never read `ctx.shared`, the bare
  form accepts every context, and a static build lists no loose context for them.
- The call context example types a handler written apart as `CallContext<SharedData>`.
- Found while proving the static build: every static build of a mion app stopped on `static-data-untyped` at the
  router's own `mion@thrownErrors` / `mion@platformError` return slots (a regression from PRs 636 and 637: a
  route helper slot and a JSON reader both skipped the slot root exemption). The return slot of a route the
  `@mionjs/router` package declares is now a slot root; user routes and user readers of the catch-all stay refused.
