---
type: feature
spec: guidelines
status: ready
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
