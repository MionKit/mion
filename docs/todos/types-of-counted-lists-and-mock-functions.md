---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# Two TypeScript types say something else than the functions do

## Size

`medium`: types only, but the type cost budget must hold.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

What a type says and what the function gives must be the same.

## Context

Each example was run on `main`, 2026-12-30.

```ts
// 1. DataOnly leaves everything under a counted list or object as it is
type Items = DataOnly<TF.FormattedArray<{s: symbol; n: number}[], {maxItems: 3}>>; // still has `s`, encoders drop it

// 2. A mock function does not fit the bare type of mock functions
const mock: MockTypeFn = createMockDataFn<User>(); // error TS2322, also in a MockTypeFn[]
```

- The same as 1 under `TF.FormattedObject`.
- Way round 2 today: `(options?: RunTypeMockOptions) => unknown`.

## Direction

1. `DataOnly<T>` walks into a counted list, set, map or object and keeps the format. Measure the type cost first: over
   the budget → show the owner before building.
2. Make the bare `MockTypeFn` take a mock function of any type. The answer type `DataOnly<T>` stands in the way.

The implementer plans the details.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- A type test pins both, 1 for each counted format.
- The type cost checks pass with the budgets they have today.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
