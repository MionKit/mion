---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# `ReadonlyMap` and `ReadonlySet` are not treated as data

## Size

`complex`: one more spelling of two known kinds, but every function follows it. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`ReadonlyMap<string, number>` is a `Map` nobody may change. Every function must treat it as one.

## Context

Each example was run on `main`, 2026-12-30.

```ts
type Stock = {m: ReadonlyMap<string, number>};
createValidateFn<Stock>()({m: 5}); // true
createJsonEncoderFn<Stock>()({m: new Map([['a', 1]])}); // '{}', the Map is gone
createValidateFn<ReadonlySet<string>>(); // build error: no data to check
```

- `readonly string[]` already works as a list.
- Owner, 2026-12-31: they are data like `Map` and `Set`, in **all** functions.

## Direction

Read the two names as the `Map` and `Set` kinds, only when they come from the standard library. `DataOnly<T>` must
agree. Decoders give a real `Map` or `Set`. Decide the type id with the plan: the same id as `Map` is the least code,
if the printed types still fit a `ReadonlyMap`. Check mocks, `FormattedMap` / `FormattedSet` and the native build too.
The disk cache version goes up, main's value + 1 at merge time. The implementer plans the details.

## Docs

The supported types page: the two names next to `Map` and `Set`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both types work at the root, in a property, a list and a union, in every function family, in JavaScript and in a
  scriptc build, through both call shapes.
- The release notes name the change.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
