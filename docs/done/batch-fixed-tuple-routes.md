---
type: feature
spec: full-plan
status: done
created: 2026-12-07
---

# Allow fixed tuple variables in `batch()`

## Problem

Today `batch()` only works when the route list is written as an inline array literal:

```ts
const userWithOrders = [routes.users.getById(id), routes.orders.list(id)] as const;
batch(userWithOrders).call(); // fails today: TS rejects readonly tuple, and Go rejects non-literal arg
```

Because a fixed tuple's type already names every route in order, the compiler can read it the same way it reads an
inline array literal. Only a dynamic array (e.g. `const list = [a, b]` typed as `(A | B)[]`) cannot be compiled.

Keep the change minimal: touch only `packages/rpc-client/src/batch.ts`, `ts-go-runtypes/pkg/compiler/requestbatch/`,
and their tests (plus readonly tuple support in `packages/rpc-client/src/{types,client,callContext}.ts` and
`ts-go-runtypes/pkg/testfixtures/batchclient.go`). Do not rewrite docs pages in this PR.

## Plan

1. **Client type signature (`packages/rpc-client/src/batch.ts`, `types.ts`, `client.ts`, `callContext.ts`)**:
   - Allow readonly tuples in `batch()` (`Routes extends readonly RouteSubRequest<any>[]`, `routes: readonly [...Routes]`),
     and widen `pickBatchId`, `BatchBuilder`, `BatchResult` (`-readonly`), `ApiOf`, and `batchSubRequests` so `as const`
     tuples typecheck cleanly without breaking inline arrays.
2. **Go compiler extraction (`ts-go-runtypes/pkg/compiler/requestbatch/batch.go` & `routes.go`)**:
   - In `extractOne`, when `routesArg` is not an `ast.KindArrayLiteralExpression`:
     - Check its resolved TypeScript type. If it is a fixed tuple type (not an open array `(A | B)[]` and not variadic/rest),
       read each tuple element's route ids using the same type-based logic as `itemRouteIds` (unions included).
     - Otherwise keep emitting `CodeBatchElementNotReadable` (`reasonRuntimeList`).
   - For `inputFrom()` mappings: if `routesArg` is an identifier initialized to a visible array literal in the same
     scope, read mappings off that initializer; otherwise rely on the lookup key's runtime check and never drop a
     mapping silently.
3. **Tests**:
   - Go tests in `ts-go-runtypes/pkg/compiler/requestbatch/`:
     - `const list = [routes.a(), routes.b()] as const; batch(list)` compiles and injects the batch id.
     - Explicit tuple type annotation `[typeof a, typeof b]` compiles.
     - Plain `const list = [routes.a(), routes.b()]` (typed as array) still emits `rpc-batch-element-unreadable`.
     - Tuple with `inputFrom()` mapping works without dropping mappings.
   - JS type + runtime tests in `packages/rpc-client` (or batch integration suite) covering `as const` tuple passed to
     `batch()`.
4. **Verify**:
   - Run Go tests, JS tests, `pnpm run lint`, and simplify-comments pass on touched files.

## Done when

- `batch(tupleVar)` works for `as const` and explicitly typed fixed tuples (with and without `inputFrom()`).
- Plain mutable arrays `(A | B)[]` still fail compilation with `rpc-batch-element-unreadable`.
- All Go/JS tests, `pnpm run lint`, and CI are green.
