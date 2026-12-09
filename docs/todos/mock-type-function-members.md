---
type: fix
spec: full-plan
status: ready
created: 2026-12-06
---

# Mock return type should use `DataOnly<T>` instead of `MockValue<T>`

## Problem

A plain mock (no `nonDataTypes`) leaves a function or `RegExp` object member undefined, but `MockValue<T>` types it
as present:

```ts
const mock = createMockDataFn<{name: string; cb: () => void}>();
mock().cb(); // typechecks, throws at run time: cb is undefined
```

Every other RunTypes function (`ValidateFn`, `ParseFn`, `RestoreFromJsonFn`, `JsonParseFn`) already returns
`DataOnly<T>`, which strips functions, constructors, `RegExp`, symbols, promises, and binary buffers while keeping
`Date`, `URL`, `Temporal`, `Map`, `Set`, plain objects, tuples, arrays, and class data fields. `MockTypeFn<T>`
should return `DataOnly<T>` too instead of maintaining a separate `MockValue<T>` helper.

Keep changes minimal. A removed type (`MockValue`) leaves no trace (no alias, no fallback).

## Plan

1. In `packages/run-types/src/mocking/mockTypes.ts`, `createMockData.ts`, and `index.ts` (plus any barrel exports):
   - Change `MockTypeFn<T>` return type from `MockValue<T>` to `DataOnly<T>`.
   - Delete `MockValue` and `NotData` (no trace left in exports, comments, or docs).
   - Check root/array non-data edge cases (where `DataOnly<T>` collapses to `never` while runtime returns `undefined`
     unless `nonDataTypes` is on) against existing JS tests and `scriptc-suites`.
2. Update type tests (e.g. `packages/run-types/test/types/`):
   - Function/`RegExp` object members (including nested) are stripped under `DataOnly<T>`.
   - `Date`, `Map`, `Set`, and class data fields keep their expected `DataOnly<T>` shape.
3. Drop any `no-run` flags in `scriptc-suites` that this fix makes stale: run
   `pnpm miondevx core scriptc-suites --recheck-flags` and update pinned counts if changed.
4. Verify with single-worker tests (`--fileParallelism=false --maxWorkers=1`), `pnpm run lint`, `pnpm run check-format`,
   `review-pr`, and `comments-simplifier`.

## Done when

- `MockTypeFn<T>` returns `DataOnly<T>` and `MockValue` is removed with no trace.
- Type tests and runtime suites pass in both Node and `scriptc-suites` (stale `no-run` flags dropped).
- `pnpm run lint`, `pnpm run check-format`, and CI are green.
