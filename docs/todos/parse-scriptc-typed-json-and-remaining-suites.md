---
type: feature
spec: guidelines
status: blocked
created: 2026-12-08
---

# Parse `scriptc` typed JSON fast path, typed transforms, and remaining native suites

## Problem

`createParseFn<T>()` and `createJsonParseFn<T>()` work in Node, and `parse/JsonParse` passes in `scriptc-suites`,
but four `scriptc` gaps remain until `W_<id>` wire-type modules and JSON-serialization native support land:

1. **Typed `JSON.parse` fast path missing:** `jsonParse*` composites currently emit `return pFn(JSON.parse(s))`
   in both JS and `emitMode: 'ts'`, instead of casting `JSON.parse(s) as W_<id>` under `emitMode: 'ts'` (with a
   `TypeError` fallback to plain `JSON.parse(s)` so invalid inputs still throw `rt-parse-validation-error`).
2. **Object transform not single-pass / untyped:** `parse.go` (`emitKeyedObjectParse`, `emitCompactObjectParse`)
   currently builds `const r = {}` (`any`) and assigns properties one by one. In `scriptc`, wire-to-JS object
   transforms should build the target object in one go (typed as `T_<id>`, no intermediate object copies).
3. **`parse*` / `jsonParse*` typed signatures need review:** all 8 `parse*` and 8 `jsonParse*` families share
   `sigFromJson` / `sigDecoder` (`tsmark.go`) with `any` inner args and `loose: true`. Verify clone vs compact vs
   mutate typing in `emitMode: 'ts'`. Do NOT introduce union wire types for `mutate` (scriptc 0.5.1 warns `SC6001`
   and copies on layout conversion anyway); `clone` is the native fast-path strategy, while `mutate` stays plain /
   untyped (or flagged `no-run` where scriptc refuses in-place type change).
4. **Remaining 13 `parse/` suites not wired into `scriptc-suites.mjs`:** only `parse/JsonParse` runs natively.
   The other 13 suites under `packages/run-types/test/suites/parse/` call
   `createReferenceParse(createRestoreFromJsonFn<T>(), ...)` (`oracle.ts`) on invalid inputs, which throws
   `TypeError` on the typed return value in `scriptc`.

## Guidelines

### 1. Typed `JSON.parse(s) as W_<id>` with fallback in `jsonParse*` composites
- In `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go`, for `clone` `jsonParse*` composites under
  `emitMode: 'ts'` (when `W_<id>` exists), emit:
  ```ts
  let w: unknown;
  try { w = JSON.parse(s) as W_<id>; }
  catch (e) { if (!(e instanceof TypeError)) throw e; w = JSON.parse(s); }
  return pFn(w);
  ```
  (preserving byte-identical stripped JS parity where required, or keeping the plain fallback identical across
  emit modes so strip parity holds).
- Keep `mutate` and `compact` `jsonParse*` on plain `JSON.parse(s)`.
- Verify in `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite_test.go` that `emitMode: 'ts'` emits the
  `W_<id>` cast and that `JsText` matches `both` byte-for-byte.

### 2. Single-pass typed object rebuild and signature review in `parse.go` / `tsmark.go`
- Review `familySignatures` (`tsmark.go`) and `createParseFn` / `createJsonParseFn` emitted modules for all 8
  `parse*` and 8 `jsonParse*` families (clone, mutate, compact; strict and union-keys variants).
- For `clone` (and `compact`) object parse in `parse.go`, build the target object in a single pass with required
  members in an object literal typed as `T_<id>` and optional members assigned onto that same local, avoiding
  intermediate object allocations and in-place input writes.
- Do not add union wire types for `mutate`; keep `mutate` untyped (or flag `no-run` if scriptc rejects an
  in-place type change).

### 3. Wire remaining 13 `parse/` suites into `scriptc-suites.mjs`
- Update `packages/run-types/test/suites/parse/oracle.ts` (or the invalid-input assertions) so invalid-input
  cases compare `parse` natively without tripping `createRestoreFromJsonFn<T>()`'s typed-return `TypeError` in
  `scriptc`.
- Add the remaining 13 suites under `packages/run-types/test/suites/parse/` to `scripts/core/scriptc-suites.mjs`
  with pinned `noCompile` / `noRun` counts (flagging only true scriptc limits like `Temporal`, variable-size
  tuples if hit, or `mutate` in-place type changes if rejected).
- Run `pnpm miondevx core scriptc-suites` across all 14 `parse/` suites.

## Blocked on

- Wire-type `W_<id>` module emission and JSON-serialization native support in `scriptc`.

## Done when

- `jsonParse*` (`clone`) emits `JSON.parse(s) as W_<id>` with `TypeError` fallback under `emitMode: 'ts'` and
  keeps byte-identical stripped JS parity.
- Clone object parse builds the typed `T_<id>` object in a single pass with no intermediate copies.
- All 14 `packages/run-types/test/suites/parse/` suites run natively under `pnpm miondevx core scriptc-suites`,
  with flags only for genuine scriptc limits.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
