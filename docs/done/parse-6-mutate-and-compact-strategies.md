---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 6: `mutate` and `compact` strategies

## Problem

`ParseOptions` accepts `strategy?: 'clone' | 'mutate' | 'compact'` (matching `RestoreFromJsonOptions`). This phase adds `mutate` (in-place transform, keeping unknown keys unless `checkUnknowns` / `checkUnionUnknowns` is set) and `compact` (positional object wire) to `ParseEmitter`.

## Shipped

### 1. Registered `mutate` and `compact` parse operations (`ts-go-runtypes/` + `packages/`)
- `operations.go`, `constants.go`, `families.go`, `override.go`, `tsmark.go`, `entryTuple.ts`, `createRTFunctions.ts`:
  - Registered `parseMutate`, `parseMutateStrict`, `parseMutateUnionKeys`, `parseCompact`, `parseCompactUnionKeys` and widened `ParseOptions.strategy` to `JsonValueStrategy`.
- `scan.go`: routed `strategy: 'mutate'` and `strategy: 'compact'` combined with `checkUnknowns` / `checkUnionUnknowns` / `numberMode` / `rejectCircularRefs`.
- Refreshed generated files via `pnpm miondevx core codegen all` and client size data.

### 2. `mutate` strategy in `ParseEmitter` (`parse.go`, `parse_union.go`)
- Transforms arrays, tuples, and objects in place (no `new Array` / `{}` clone), keeping undeclared keys unless `checkUnknowns` / `checkUnionUnknowns` is enabled.
- Preserves every wire guard before transforming (`Date`, `URL`, `Temporal`, `bigint`, `Map`, `Set`, unions, arrays).
- Probes non-last mutating union arms via `parseClone*` (and checks union member keys before mutating) so a failed arm never corrupts input for later arms; skips probing for non-mutating scalar/constructor arms.

### 3. `compact` strategy in `ParseEmitter` (`parse.go`, `parse_union.go`, `circular_skeleton.go`, `module.go`)
- Objects arrive as positional arrays: checks `Array.isArray(v)` and exact positional length -> else `throw utl.invalid('object')`.
- Rebuilds keyed objects slot by slot, handling `firstFreeAbsentMarker` for optional slots, parsing each slot directly.
- Compact unions use `buildCompactFlatLayout` and positional merged unpacking (both discriminated and non-discriminated, plus enveloped sub-wrapped props).
- Circular-reference skeletons emit positional `['a']` edges in compact wire mode.

## Tests

- Go emitter & resolver tests: `parse_strategies_test.go`, `parse_options_test.go`, `families_test.go`, `fnhash_test.go`, `nested_diag_corpus_test.go`.
- JS runtime oracle suites under `packages/run-types/test/suites/parse/`: `Strategies.test.ts`, `Plumbing.test.ts`, and `Tuple.test.ts`, covering `{strategy: 'mutate'}` (paired with `restoreFromJson` mutate) and `{strategy: 'compact'}` (paired with `restoreFromJson` compact) across objects, arrays, tuples, maps, sets, records, unions (discriminated, non-discriminated, enveloped, index-signature), `checkUnknowns`, `checkUnionUnknowns`, and `rejectCircularRefs` in both static `createParseFn<T>()` and reflection `createParseFn(val)` forms.

## Docs

Docs: none, because final public docs land together with `createJsonParseFn` and `scriptc` parity in the final phase.

## Fuzzing

Deferred to Phase 7 (the unified parse fuzz/oracle lane), as approved in the plan.

## Out of scope

- `createJsonParseFn<T>()` string wrapper.
- Router and client adoption.

## Done when

- `strategy: 'mutate'` and `strategy: 'compact'` pass the parse strategy, plumbing, and tuple suites against the reference oracle in both static and reflection call shapes.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
