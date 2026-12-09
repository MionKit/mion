---
type: feature
spec: guidelines
status: done
created: 2026-12-08
---

# Parse `scriptc` typed JSON fast path, typed transforms, and remaining native suites

## Problem

`createParseFn<T>()` and `createJsonParseFn<T>()` work in Node, and `parse/JsonParse` passes in `scriptc-suites`,
but four `scriptc` gaps remained until `W_<id>` wire-type modules and JSON-serialization native support landed:

1. **Typed `JSON.parse` fast path missing:** `jsonParse*` composites emitted `return pFn(JSON.parse(s))`
   in both JS and `emitMode: 'ts'`, instead of casting `JSON.parse(s) as W_<id>` under `emitMode: 'ts'`.
2. **Object transform not single-pass / untyped:** `parse.go` (`emitKeyedObjectParse`, `emitCompactObjectParse`)
   built `const r = {}` (`any`) and assigned properties one by one instead of building a typed `T_<id>` literal
   in one pass.
3. **`parse*` / `jsonParse*` typed signatures needed review:** verify clone vs compact vs mutate typing in
   `emitMode: 'ts'` without introducing union wire types for `mutate`.
4. **Remaining 13 `parse/` suites not wired into `scriptc-suites.mjs`:** only `parse/JsonParse` ran natively.

## What shipped

1. **Typed `JSON.parse(s) as W_<id>` with `TypeError` fallback in `json_composite.go`**:
   - For `clone` `jsonParse*` (`jpCL`, `jpCLS`, `jpCLU`), emits
     `let w: unknown;try{w=JSON.parse(s) as W_<id>;}catch(e){if(!(e instanceof TypeError))throw e;w=JSON.parse(s);}return pFn(w);`
     with only `: unknown` and ` as W_<id>` inside `tsAnnIf(typed, ...)` for byte-identical stripped JS parity.
   - Skips `as W_<id>` when the primitive throws, when `runType.Overrides["parseClone"] != ""`, or when `runType` is `void` / `undefined`.
   - Keeps `mutate` and `compact` `jsonParse*` on plain `return pFn(JSON.parse(s));`.
   - Fixed `typemodules.go` unprintable wire-type stripping via `typefunctions.StripWireTypeRef` (identifier-boundary matching) so cache keys ending in `W_<id>` (such as `E6RW_<id>`) are never corrupted to `E6Runknown`.
2. **Single-pass typed object rebuild in `parse.go` + `tsmark.go` review**:
   - Shared `canTypeRestoreObject` / `restoreObjectTypeAnn` across `rjs` and `prs`/`prst`/`pruk`/`prc`/`prck` (`clone` and `compact` parse).
   - `emitKeyedObjectParse` (`!mutate`) and `emitCompactObjectParse` validate/decode required props first, construct `const r0: T_<id> = { ... }` in one pass, then write optional properties onto `r0`. `mutate` stays in-place and untyped.
   - Fixed `tsannotate.go` to annotate recursive arrow/function expressions with `: any` return types so `noImplicitAny` / `SC0001` passes.
   - Hoisted `stack` and `safe` locals in `packages/run-types/src/runtypes/circular-pure-fns.ts` (`findCycle`) and regenerated builtin pure-fn IDs so `tsannotate` emits `: any[]` instead of leaving `never[]` inside an `any`-typed object literal in `scriptc`.
3. **Wired all 14 `parse/` suites into `scripts/core/scriptc-suites.mjs`**:
   - Added `createReferenceParse` scriptc return-type `TypeError` (`/^expected /`) handling, `expectThrowsTypeError`, and `encodeToWire` in `packages/run-types/test/suites/parse/oracle.ts`.
   - Added `NO_COMPILE_TESTS` support for standalone `it(...)` tests, full `describe > it` matching in `NO_RUN_TESTS` / `nativeRunner.ts`, and `--suite <group>/` prefix support in `scripts/core/scriptc-suites.mjs`.
   - Pinned genuine `scriptc 0.5.1` limits only (`10` `noCompile`: 1 branded `URL` `SC2008`, 9 `Temporal` `SC2020`; `28` `noRun`: `Record<string, T>` segfaults, mutually-recursive / `Set<Self>` / `Map<..., Self>` boundary stack overflows, per-call closure wrapper identity on non-primitive return types, and class/`Date`/mutate layout conversion on return boundaries). All 139 remaining tests pass natively.

