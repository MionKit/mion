---
type: feature
spec: guidelines
status: blocked
created: 2026-12-08
---

# Parse `scriptc` typed JSON fast path and remaining native suites

## Problem

Two `scriptc` follow-ups were deferred because their prerequisites are not on `main` yet:

1. `jsonParse*` composites currently emit `return pFn(JSON.parse(s))` in both JS and `emitMode: 'ts'`, instead of casting `JSON.parse(s) as W_<id>` under `emitMode: 'ts'` so `scriptc` can take its typed JSON fast path.
2. Only `parse/JsonParse` is wired into `scripts/core/scriptc-suites.mjs`. The other 13 suites under `packages/run-types/test/suites/parse/` call `createReferenceParse(createRestoreFromJsonFn<T>(), ...)` on invalid inputs, which currently throws `TypeError` on the typed return value in `scriptc` until JSON-serialization native support lands.

## Guidelines

### 1. Typed `JSON.parse(s) as W_<id>` in `jsonParse*` composites
- Once `W_<id>` wire-type modules are available in `emitMode: 'ts'`, update `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go` so `jsonParse*` composites emit `pFn(JSON.parse(s)` + `tsAnnIf(typed, " as "+WireTypeRef(runType.ID))` + `)` (preserving byte-identical JS output when `tsAnnIf` spans are stripped).
- Verify in `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite_test.go` that `emitMode: 'ts'` emits the `W_<id>` cast and that `JsText` matches `both` byte-for-byte.

### 2. Wire remaining `parse/` suites into `scriptc-suites.mjs`
- Once JSON-serialization native support lands for `createRestoreFromJsonFn<T>()`, add the remaining 13 suites under `packages/run-types/test/suites/parse/` to `scripts/core/scriptc-suites.mjs` with `noCompile: 0, noRun: 0`.
- Run `pnpm miondevx core scriptc-suites` across all 14 `parse/` suites and confirm zero skipped or uncompiled tests.

## Blocked on

- Wire-type `W_<id>` module emission and JSON-serialization native support in `scriptc`.

## Done when

- `jsonParse*` emits `JSON.parse(s) as W_<id>` under `emitMode: 'ts'` with byte-identical stripped JS.
- All 14 `packages/run-types/test/suites/parse/` suites pass natively under `pnpm miondevx core scriptc-suites` (`noCompile: 0, noRun: 0`).
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
