---
type: feature
spec: guidelines
status: done
created: 2026-12-03
---

# Thrown errors: type what is knowable, send the rest on a slow path in native builds

## Intent

`@thrownErrors` (the server's `ctx.request.thrownErrors`, the client's `response['@thrownErrors']`) holds errors
outside a route's return type: mion's own (validation, route not found, payload too large, the security codes),
`unknown-error` for any thrown value that is not an `RpcError` (`toRpcError` / `recordUndeclaredError` in
`packages/rpc-router/src/lib/dispatchError.ts`), and any `RpcError` user code throws, from anywhere, libraries
included. That last group cannot be known at build time: a throw can carry any `errorData`.

Today the slot is `AnyRpcError` and a static (native) build drops its `errorData`, while Node sends it. Native must
send it too, like Node, without slowing down the normal response.

## Direction

- Two response shapes on the server, picked per response:
  - fast: no thrown errors. Fully typed, encoded on the fast path, no `any` / `unknown` anywhere in its types or
    generated code. This is every successful or declared-error response.
  - slow: the response has thrown errors. The catch-all `errorData` is encoded with scriptc's untyped path, the one
    exception to the static "no `unknown`" rule, limited to this slot. Error responses are rare, so speed matters
    little.
- The server's serialization is what must be fast; the client (usually a browser) parsing `@thrownErrors` is not a
  concern.
- Type the slot with what is knowable, for client autocompletion: mion's own errors plus `unknown-error`, plus a
  catch-all member for user-thrown `RpcError`s (`errorData: unknown`). Never claim to list user throws: no build can
  find every throw a handler reaches.
- `platformError` (answered before any route runs) follows the same rule.
- The `rpc-handler-throws` lint rule already steers users to return errors instead of throwing: keep it.
- Remove the static build's drop of catch-all `errorData` (`staticDropsMember` and what it serves). Node vs native
  then match for thrown errors.
- The implementer plans the details: how the two shapes are chosen, how scriptc's untyped encode is reached from
  generated code, and where the exception is enforced so it cannot spread past this slot.

## Docs

The error handling pages, existing sections on `@thrownErrors`: what the slot holds, that a thrown error's data is
sent in every build, and that returning errors is the typed way.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A native build sends a thrown error's `errorData`, same as Node (test both, under scriptc opt-in).
- A response with no thrown errors uses only fully typed, fast-path code: a test proves no `unknown` / `any`
  reaches its types or generated functions.
- A type test: switching on `error.type` in `@thrownErrors` narrows mion's own errors; a user-thrown error is
  reachable through the catch-all member.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: thrown errors slot (approved 2026-12-03)

Measured before planning:

- scriptc 0.4.17: `JSON.stringify` of `{type: string; publicMessage: string; errorData?: unknown}`, filled by
  `if (e.errorData !== undefined) w.errorData = e.errorData`, passes `coverage --tier static-only --fail-on
  blockers`; its native run prints Node's bytes.
- TypeScript 6.0.3: `switch (e.type)` over `MionOwn | RpcError<string, unknown>` keeps the catch-all in every case
  (a literal is comparable to `string`), branded string types included. `Extract<…, {type: 'x'}>` does narrow.

Plan:

1. Static emit: the `AnyRpcError` catch-all keeps its `errorData` as `unknown` (prepare copies it, restore and
   validate pass it, `W_` holds `errorData?: unknown`). `staticDropsMember` goes. The catch-all is allowed only
   as a static root `AnyRpcError` or a root `Record<string, AnyRpcError>` (the two slot shapes), outside any route
   helper slot; anywhere else it is `static-data-untyped`.
2. Types: core exports `MionThrownError` (what mion's server throws, typed errorData, plus `unknown-error`),
   `UserThrownError = RpcError<string, unknown>`, `ThrownError`, `MionThrownErrorOf<T>` and the guard
   `isMionThrownError(e, type)`. mion's error type names are reserved. Server and client slots use them.
3. Tests: Go (slot roots send errorData, a route-shaped union holds no `any` / `unknown`, a nested catch-all is
   refused, both call shapes), scriptc opt-in (native = Node for the slot encoder), a type test (guard narrows,
   catch-all reachable).
4. Docs: error handling page, `@thrownErrors` section: a user's thrown error data is sent untyped (slower in
   native); returning errors is the typed, fast way.

## What shipped

- A thrown error's data is sent untyped, in every build. In a native build it takes scriptc's slower untyped path;
  returning errors is the typed, fast way.
- Static emit: the `AnyRpcError` catch-all sends its `errorData` as `unknown` only at a slot root (`AnyRpcError` or
  `Record<string, AnyRpcError>`, outside every route helper slot, not inside a union). Anywhere else it is
  `static-data-untyped`. The slot has an encoder, never a static decoder: a parse target is never untyped, and the
  client parses `@thrownErrors` without one. `staticDropsMember` is gone; an `undefined` errorData stays absent.
- A refused parse target now names its path in `static-data-untyped` / `static-data-union-overlap` (it had none).
- A static validator of an error with no data now checks `errorData` is absent, as other builds do.
- Types (`@mionjs/core`, `src/types/thrownErrors.types.ts`; the guard in `errors.ts`): `MionThrownError` (mion's
  server, platform and client errors, typed data; `deserialization-error` keeps the decoder's data as `unknown`),
  `UserThrownError`, `ThrownError`, `ThrownErrors`, `MionThrownErrorOf<T>`, `isMionThrownError(e, type)`. The server's
  `request.thrownErrors`, `ResponseBody['@thrownErrors']` and the client's `response['@thrownErrors']` use
  `ThrownError`; the client's list is the interface `ThrownErrors`, so `initClient` stays in its type budget. A
  `switch` on `type` keeps the catch-all member (measured), so the guard narrows.
- scriptc 0.4.17, measured in the opt-in test: the slot encoder compiles fully static and the native output parses
  to the Node output. The bytes can differ in key order: a member typed `unknown` set after the literal is written
  before typed members set after it.
- Docs: server and client error handling pages (thrown error data sent untyped; reading `@thrownErrors`).
- The scriptc-04 and scriptc-05 todos now use the generated slot encoder for thrown error data instead of one
  declared `ErrorData` type for the catch-all.
