---
type: feature
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-10
---

# Parse applies the format rewrites

## Size

`complex`: a breaking change that crosses the Go generator, the router, the client and the docs.

Final: `complex`, as planned. Most of the work was in the callers, not in the generator.

## Order

Part of the one breaking release. After the union member order (#1005).

## Intent

A format can declare a rewrite: `transform: {trim: true, lowercase: true}`. Today only a separate function applies it, and
a route only with `sanitizeParams: true`, which makes it decode, rewrite and validate in three walks. Parse refuses a value
that only needs its rewrite.

```ts
type Email = TF.Email<{transform: {trim: true; lowercase: true}}>;
createParseFn<Email>()(' Ada@Example.com '); // today: throws. After: 'ada@example.com'
```

## Direction

Owner, 2027-01-01:

- Parse applies the rewrites by default, and is the only way to sanitize.
- Decode (`restoreFromJson`) and validate never rewrite, and get no option for it.
- A route sanitizes because it uses parse. What is not compatible with that leaves the router, `sanitizeParams` included.
- No new option. Removing other options is a separate change.

One order for every case: the base check (is it a string, a list, a record?), then the rewrite, then the rules (the format,
the fixed text of a template, which union member fits).

## Docs

- `02.runtypes/02.guide/05.parse.md`: a short new section.
- `01.rpc/02.server/06.validation.md`: "Sanitizing Params" and "Sanitizing on the Client".
- `02.runtypes/03.type-formats/02.string.md`: "String Transformations" and "Transformation Rules".
- The release note opens with it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- `createParseFn` and `createJsonParseFn` rewrite in `clone`, `mutate` and `compact`, in unions, and natively.
- Every route rewrites its params. `sanitizeParams` is gone from the router, the client and the metadata.
- Listed errors judge the rewritten value.
- A type with no rewrite gives the same parse function, byte for byte.
- Paired static and reflection tests, and a fuzz reference of decode, rewrite, validate.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## What shipped

1. `parse.go`, `typed_wire.go`: the rewrite sits between the base check and the rules. In a template joined to a format, it
   sits between the `typeof` check and the regex.
2. Unions: a member with a rewrite is tried last (`rewritingMembersLast`), as a value a plain member takes stays as
   written. `TF.Lowercase | 'ABC'` keeps `'ABC'`, and gives `'abx'` for `'ABX'`. Only the try order moves, no number in the
   JSON, and the encoder tries in the same order. A named class keeps its place, or its plain base class would take its
   values. So does a member with an object inside, as parse would drop the inner keys that only it declares.
3. `formattransform.go`: the live rewrite leaves a value of another shape alone. In a union it rewrites a key that only a
   larger member declares, and each of two objects with no key in common.
4. Router: parse is the path. Listing all errors decodes the untouched JSON, rewrites a copy, then lists. Mapped params mix
   JSON and live values, which parse does not read: they are decoded, rewritten on a copy and validated. The target route's
   type decides, so a mapped value is rewritten too.
5. Client: it checks a rewritten copy and never changes the caller's params. It sends the value as written when that is
   valid, else the rewritten copy, as the encoder cannot place an invalid value in a union.
6. Returns are never rewritten and load no parse function: with `validateServerResponses` the client decodes and validates
   them.
7. The public `createFormatTransformFn` is removed. The function stays inside for mocks, listed errors, mapped params and
   the client.
8. `mutate` decode leaves a value of another shape alone, in its own commit.
9. A type with `overrideFormatTransform` keeps its function under every `numberMode` and natively.
10. The function given to `overrideFormatTransform` takes a usable type: a `Map`, a `Set`, a `Date` and a tuple keep theirs.

Limits:

- `replace` runs twice when the client had to send the rewritten copy.
- `TF.Lowercase | string`: `string` takes every value as written.
- Two objects told apart only after the rewrite (`{a: CleanEmail} | {b: CleanEmail}`): parse reads them, the client's check
  and mapped params refuse the value. When both fit, parse takes the first that fits once
  rewritten, the live check the one valid as written.
- Headers are never rewritten.
- `overrideFormatTransform` on an object: parse rewrites its fields first, the live rewrite runs only the user's function.
