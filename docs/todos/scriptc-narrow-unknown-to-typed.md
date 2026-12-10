---
type: feature
spec: guidelines
status: ready
created: 2026-12-09
---

# Narrow `unknown` values into fast typed native structs for `scriptc`

## Intent

Provide a clean, zero-boilerplate RunTypes function/helper that validates an untrusted `unknown` value (from
non-JSON sources such as FFI, query params, environment/config objects, or dynamic JS interop) and returns it as a
fast native typed struct `T` in `scriptc` (for example returning `T | false` or `T | undefined`, or cloning into `T`
on success).

## Why

- Measured in `scriptc 0.5.1`: calling a type predicate `if (isValid(raw))` narrows the TypeScript type at compile
  time, **without** converting `raw`'s runtime heap representation inside the same function (`JSON.stringify(raw)`
  stays at 430 ns/op and field reads at 4.5 ns/op, identical to untyped `unknown`).
- As soon as a validated value crosses a typed boundary (returning as `T` from a typed function, or cloning into a
  single-pass `const r: T = { ... }`), `scriptc` materializes a native C struct (`JSON.stringify` drops to 80 ns/op,
  5.4x faster; field reads drop to 1.5 ns/op, 3x faster).
- For JSON strings, `createJsonParseFn<T>()` already hits `JSON.parse(s) as W_<id>` directly. For non-JSON
  `unknown` objects that do not need JSON wire decoding (no `string -> Date` conversion, already JS values), users
  need a simple validated narrowing helper (such as `const user = narrowUser(raw)` returning `User | false` or
  `User | undefined`, or a `scriptc`-friendly typed wrapper around `validate` + typed return/clone) so downstream
  code never accidentally operates on slow dynamic objects.

## Direction

- **Measure first in `scriptc 0.5.1`:** compare two implementations on valid `unknown` inputs:
  1. Thin typed-boundary wrapper around `validate`: `(v: unknown): T | false => (validate(v) ? v : false)` (or
     `T | undefined`) to confirm whether returning `T | false` triggers `scriptc`'s native struct conversion and
     how fast the returned value is on downstream field reads and `JSON.stringify`.
  2. Single-pass typed clone (`const r: T = { ... }` after validation, without JSON wire transforms) vs (1),
     including behavior on optional fields, arrays, nested objects, and extra keys.
- **API design:** choose the cleanest public API name and return convention (e.g. `createNarrowFn<T>()` or
  `createAsTypedFn<T>()` or an option on an existing factory) in line with `packages/run-types/src/createRTFunctions.ts`
  conventions, supporting both static `<T>()` and reflection `(sample)` forms (paired marker tests).
- **Tests:** Go + JS paired static/reflection tests, `scriptc-suites` native parity, and a `scriptc 0.5.1` micro
  verification proving the returned value runs on the fast native struct path.
- **Docs:** document the helper on the RunTypes `scriptc` guide page and in the compiled functions catalog; run
  `docs-simplifier` and `comments-simplifier`.

## Out of scope

- Changing `createValidateFn<T>()`'s `(v: unknown) => v is T` signature.
- Replacing `createJsonParseFn<T>()` for JSON string inputs.

## Done when

- A validated narrowing helper converts `unknown` inputs into fast native `T` structs in `scriptc` with identical
  behavior in Node.
- Paired static + reflection tests, `scriptc-suites`, docs, simplify passes, lint, and format checks are green.
