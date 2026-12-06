---
type: fix
spec: full-plan
status: ready
created: 2026-12-06
---

# Mock return type claims function members that the mock leaves out

## Problem

A plain mock (no `nonDataTypes`) leaves a function or RegExp member undefined, but `MockValue<T>` types it as
present:

```ts
const mock = createMockDataFn<{name: string; cb: () => void}>();
mock().cb(); // typechecks, throws at run time: cb is undefined
```

`MockValue` covers a non-data root and a non-data array item, not an object member. A scriptc binary checks the
mock against its type, so the validation suites flag these forms `no-run` (Object "Method property", "Callable
interface", the Union method-member mocks).

## Why it is not a one-line fix

Mapping every object whose members hold a function would also rewrite `Date`, `Map`, `Set`, `Promise` and class
instance types, since their keys hold methods. The mapping must apply to plain object members only.

## Plan

1. In `packages/run-types/src/mocking/mockTypes.ts`, extend `MockValue` to object types, excluding built-ins with
   methods (`Date`, `Map`, `Set`, `Promise`, `RegExp`, typed arrays, Temporal) and class instances. Decide how a
   class instance is told apart from a plain object at the type level (for example: map only members that are
   function-typed properties, not methods).
2. Type tests in `packages/run-types/test/types/mockValueType.test.ts`: a function member becomes `F | undefined`,
   nested too; `Date`, `Map` and a class keep their type.
3. Drop the `no-run` flags the fix makes stale: run `pnpm miondevx core scriptc-suites --recheck-flags` and update
   the pinned counts.
