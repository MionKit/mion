---
type: feature
spec: guidelines
status: ready
created: 2026-12-03
---

# Type the thrown-errors slot as the errors a route's chain can throw

## Intent

`@thrownErrors` (the server's `ctx.request.thrownErrors` and the client's `response['@thrownErrors']`) is typed
`AnyRpcError`: any error, with an `errorData` of type `unknown`. So the client cannot switch on `error.type` there,
and a static build drops that `errorData` from the wire.

The build already knows every member of a route's chain: `<genDir>/api/chain.json` lists, per `initRoutes` call,
each member, its kind and ids. Use it to type the thrown-errors slot of each route as the exact union of the errors
its chain can throw: mion's own (`validation-error`, `response-validation-error`, `route-not-found`,
`request-payload-too-large`, the security codes, `unknown-error` for a plain thrown `Error`) plus, where a handler
throws a typed `RpcError`, that error.

## Why

- The client gets `@thrownErrors` typed like returned errors: autocompletion on `type` and typed `errorData`.
- A static build can then carry each thrown error's data, since its type is known, instead of dropping it.
- `AnyRpcError` stays only where code really takes every error (a logger, a generic error hook).

## Direction

- Start from the per-route chain rows the build writes. Decide whether the thrown union is computed in Go and
  written as a type (like the client's route types), or spelled in TypeScript from types the build emits.
- A handler that throws something untyped adds `unknown-error`, never `unknown` data.
- A `throw` of a typed `RpcError` in a handler is already reported by the `rpc-handler-throws` lint rule: decide
  whether a throw that keeps its type should count toward the union or stay discouraged.
- `platformError` (answered before any route runs) gets the union of the router's own errors.
- Keep both wire modes and every emit mode in step. Static builds: the union's `errorData` is typed, so it is on
  the wire.

## Done when

- The client's `@thrownErrors` and the server's `ctx.request.thrownErrors` are typed per route from the chain.
- A type test shows a switch on `error.type` narrowing `errorData` in `@thrownErrors`.
- A static build carries the `errorData` of a thrown `validation-error`.
- The error handling pages say what `@thrownErrors` holds.
