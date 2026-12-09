---
type: fix
spec: full-plan
status: done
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

1. In `packages/run-types/src/mocking/mockTypes.ts`, `createMockData.ts`, and `index.ts`:
   - Changed `MockTypeFn<T>` return type from `MockValue<T>` to `DataOnly<T>`.
   - Deleted `MockValue` and `NotData` (no trace left in exports, comments, or docs).
   - Widened `ValidationCase.mockType` / `mockTypeReflect` thunks in `packages/run-types/test/suites/validation/types.ts`
     to `AnyMockTypeFn` (matching `AnyValidateFn` and `AnyStandardSchema`) because `DataOnly<T>` is invariant across
     generic instantiations; cast the `nonDataTypes: true` check in `packages/run-types/test/features/regexpNotData.test.ts`.
   - Updated `container/website/content/02.runtypes/02.guide/07.mocking.md` (`nonDataTypes` row) to match `DataOnly<T>`.
2. Renamed `packages/run-types/test/types/mockValueType.test.ts` to `mockReturnType.test.ts` and updated type tests:
   - Function/`RegExp` object members (including nested) are stripped under `DataOnly<T>`.
   - Root/array/tuple/union non-data edge cases project through `DataOnly<T>`.
   - `Date`, `Map`, `Set`, and class data fields keep their expected `DataOnly<T>` shape.
3. Dropped stale `no-run` flags in `packages/run-types/test/suites/validation/Object.ts` (`interface_with_method`) and
   `Union.ts` (`union_with_methods`, fixing `mockTypeReflect` union narrowing) and updated pinned `noRun` counts in
   `scripts/core/scriptc-suites.mjs`.
4. Verified with single-worker Vitest, `scriptc-suites`, `pnpm run lint`, `pnpm run check-format`, `review-pr`,
   `docs-simplifier`, and `comments-simplifier`.

## Done when

- `MockTypeFn<T>` returns `DataOnly<T>` and `MockValue` is removed with no trace.
- Type tests and runtime suites pass in both Node and `scriptc-suites` (stale `no-run` flags dropped).
- `pnpm run lint`, `pnpm run check-format`, and CI are green.
