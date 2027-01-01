---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# `typedInput` output of an array of templates does not type-check

## Size

`small`: one place in the validator's typed output.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

A TypeScript build (`emitMode: 'ts'`) must give modules that pass the user's type check. With `typedInput: true` one
shape does not.

## Context

Reproduced on `main`, 2026-12-27, with `mion compile --emit-mode ts` and then `tsc`:

```ts
createValidateFn<(`id-${string}` | null)[]>(undefined, {typedInput: true});
```

```ts
// generated
if (!(v[i0] === null || (typeof v[i0] === 'string' && re0.test(v[i0])))) return false;
// error TS2345: Argument of type '`id-${string}` | null' is not assignable to parameter of type 'string'.
```

- TypeScript does not remember a check on `v[i0]` when the index can change, so `v[i0]` is still "text or null" inside
  `test(...)`.
- These work: `(string | null)[]`, since nothing uses the value after the check, the same union alone, and in an object
  property.
- The JavaScript is right. Only the types fail.
- Same kind, in the clone that parse builds (`main`, 2027-01-01): ``interface Item {link: `x-id-${string}`}`` gives
  ``error TS2322: Type 'string' is not assignable to type '`x-id-${string}`'``.
- No prior discussion.

## Direction

Read the item into a constant first (`const item = v[i0]`), as other typed output does, or cast at the use if that is
the pattern in this code. Look for the same shape in the errors function, in tuples with a rest, and in records, and for
every check that uses the value after `typeof`: patterns and formats. The implementer plans the details.

## Limits

None known.

## Docs

Docs: none, because the output only gets valid types.

## Done when

- Both examples pass the strict type check in all three module modes, and so do the errors function, tuple, record and
  format versions of it.
- The JavaScript output is unchanged, or the size change is reported.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
