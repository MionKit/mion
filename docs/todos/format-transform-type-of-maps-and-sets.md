---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# `createFormatTransformFn` gives a `Map` or `Set` a wrong TypeScript type

## Size

`small`: one or two branches in one type. Only types change, no result.

## Order

Any time after `readonly-map-and-set-as-data`.

## Intent

The type of a transformed value must be usable.

## Context

Run on `main`, 2026-12-31:

```ts
type Low = {m: Map<TF.Lowercase, string>};
createFormatTransformFn<Low>()(low).m.keys(); // error TS2349: not callable
```

- The value is right when the program runs.
- `FormatTransformValue` in `packages/run-types/src/createRTFunctions.ts` maps over every object, so each method of a
  `Map` becomes `{}`. It has a branch for lists only.
- Not checked: a `Date`, a class with methods and a tuple take the same path.

## Direction

A branch for `Map`, `Set` and their read-only forms, and for each other kind found wrong. Keep the type cost flat.

## Docs

None.

## Done when

- A type test covers each kind that was wrong, at the root and in a property.
- The simplify-comments pass ran on every touched source file, as its own commit.
