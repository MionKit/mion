---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# The typed transform of a `Map` or `Set` with a `readonly` item field does not type-check

## Size

`small`: one place in the format transform's typed output.

## Order

After the breaking release, with the other TypeScript output todos.

## Intent

A TypeScript build (`emitMode: 'ts'`) must give modules that pass the user's type check.

## Context

Run on `main`, 2026-12-31, with `mion compile --emit-mode ts` and then `tsc`:

```ts
mion.route((ctx, byKey: Map<string, {readonly id: number; a: TF.Lowercase}>): void => {});
mion.route((ctx, items: Set<{readonly id: number; a: TF.Lowercase}>): void => {});
```

```ts
// generated
function f(v: any): any {const s0 = Array.from(v); for (const e0 of s0) {e0[1].a = …
// error TS18046: 'e0' is of type 'unknown'
```

- A `readonly` field makes the function take `any`, so `Array.from(v)` gives a list of `unknown`.
- Without `readonly` the function takes the real type, and the output is right.
- The JavaScript is right. Only the types fail.
- A `ReadonlyMap` or `ReadonlySet` works: `emitIterableFormat` (`typefunctions/formattransform.go`) casts the value to
  the writable type first.

## Direction

Use the same cast here. Output that compiles today stays the same.

## Docs

None: the output only gets valid types.

## Done when

- Both examples pass the strict type check, at the root and in a property.
- The JavaScript output is unchanged.
- The simplify-comments pass ran on every touched source file, as its own commit.
