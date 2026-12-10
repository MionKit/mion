---
type: feature
spec: guidelines
status: ready
created: 2026-12-09
---

# `scriptc` `(v: unknown) => T` struct-cloning helper over `removeUnknownKeys`

## Intent

Keep `createRemoveUnknownKeysFn<T>()` strictly typed `(v: T) => T` as-is, and add an explicit `scriptc`-focused
helper (taking `(v: unknown) => T`) that reuses the `removeUnknownKeys` single-pass typed clone body so `scriptc`
checks the runtime types at the struct boundary, throws `TypeError` if the shape does not match, and returns a fast
native `T` struct.

## Why

- `createRemoveUnknownKeysFn<T>()` takes `(v: T) => T`, so callers with an `unknown` object (non-JSON ingress like
  FFI, dynamic JS interop, or config objects) cannot pass `unknown` directly without first running a validator or
  casting.
- In `scriptc`, the single-pass typed clone body (`const _r: T_<id> = { ... }; return _r;`) already enforces every
  property's structural type natively and produces a fast native C struct (3x to 5x faster on field reads and
  `JSON.stringify` than a dynamic `unknown` object), throwing `TypeError` if any field has the wrong type.

## Direction

- **Reuse `removeUnknownKeys`:** expose a dedicated factory (explicitly named/documented for `scriptc`, e.g.
  `createScriptcCastFn<T>()` or `createNarrowToStructFn<T>()` — finalize exact name in planning) with signature
  `(v: unknown) => T` that reuses the `removeUnknownKeys` emitter (changing only the outer input parameter type from
  `T` to `unknown`).
- **Verify and document two key edge cases during planning:**
  1. **`TF.*` format constraints:** `scriptc`'s runtime struct check validates JS types (`string`, `number`, `Date`),
     not `TF.*` format constraints (`TF.Email`, `TF.Number<{min: 18}>`). Decide whether to keep this helper purely
     structural (documented clearly) or run format checks when the type carries `TF.*` annotations.
  2. **Node behavior:** in Node, `const _r = { ... }` without validation will not throw on wrong property types;
     document clearly that runtime type enforcement on this helper comes from `scriptc` (or decide whether Node
     behavior needs a note/guard).
- **Tests:** paired static `<T>()` + reflection `(sample)` tests in Go and JS, plus `scriptc-suites` native tests
  verifying both valid `unknown` -> fast native `T` struct and wrong-shape `unknown` -> `TypeError` in `scriptc`.
- **Docs:** document on the RunTypes `scriptc` guide page
  (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`) and in the compiled functions catalog; run
  `docs-simplifier` and `comments-simplifier`.

## Out of scope

- Renaming or widening `createRemoveUnknownKeysFn<T>()` (it stays `(v: T) => T`).
- Adding this helper to the website benchmarks section.

## Done when

- Explicit `scriptc` `(v: unknown) => T` wrapper over `removeUnknownKeys` exists, builds native `T` structs in
  `scriptc`, and throws on wrong shapes in `scriptc`.
- Paired static + reflection tests, `scriptc-suites`, docs (`06.native-scriptc.md`), simplify passes, lint, and
  format checks are green.
