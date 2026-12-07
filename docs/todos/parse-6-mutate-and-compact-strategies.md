---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 6: `mutate` and `compact` strategies

## Problem

Blocked until `clone` passes all 5 type phases (Atomic through Recursive).

`ParseOptions` accepts `strategy?: 'clone' | 'mutate' | 'compact'` (matching `RestoreFromJsonOptions`). This phase adds `mutate` (in-place transform, keeping unknown keys unless `checkUnknowns` / `checkUnionUnknowns` is set) and `compact` (positional object wire) to `ParseEmitter`.

## Plan

### 1. Register `mutate` and `compact` parse operations (`ts-go-runtypes/`)
- `operations.go` (`:59-111`), `constants.go` (`:21-128`), `families.go` (`:25-61`), `tsmark.go` (`:111-121`), `entryTuple.ts:487`, `createRTFunctions.ts:385-413`:
  - Register `parseMutate`, `parseMutateStrict`, `parseMutateUnionKeys`, `parseCompact`, `parseCompactUnionKeys`.
- `scan.go` (`:993-1041`, `:1274-1324`): route `strategy: 'mutate'` and `strategy: 'compact'` combined with `checkUnknowns` / `checkUnionUnknowns` / `numberMode` / `rejectCircularRefs`.
- Refresh generated files via `pnpm miondevx core codegen all`.

### 2. `mutate` strategy in `ParseEmitter` (`parse.go`)
- Transform arrays, tuples, and objects in place (no `new Array` / `{}` clone), keeping undeclared keys unless `checkUnknowns` / `checkUnionUnknowns` is enabled.
- Preserve every wire guard BEFORE transforming (`Date`, `URL`, `Temporal`, `bigint`, `Map`, `Set`, unions, arrays).

### 3. `compact` strategy in `ParseEmitter` (`parse.go`)
- Mirror `json_compact_restore.go:151-213` and `union_flat_compact.go:15-100`:
  - Objects arrive as positional arrays: check `Array.isArray(v)` and exact positional length -> else `throw utl.serializationError('object')`.
  - Rebuild keyed object slot by slot, handling `firstFreeAbsentMarker` for optional slots, parsing each slot directly (zero path or error array allocations).
  - Compact unions use `buildCompactFlatLayout`.

## Tests

- Go emitter unit tests for `parseMutate*` and `parseCompact*` across objects, arrays, tuples, unions, and recursive types.
- Extend the `packages/run-types/test/suites/parse/` suites to run against `referenceParse` with `{strategy: 'mutate'}` (paired with `restoreFromJsonMutate`) and `{strategy: 'compact'}` (paired with `compactFromJson`), covering both static `createParseFn<T>()` and reflection `createParseFn(val)` forms.

## Docs

Docs: none, because final public docs land together with `createJsonParseFn` and `scriptc` parity in the final phase.

## Fuzzing

Cheap oracle: `assertParseMatchesOracle` across all 3 strategies (`clone`, `mutate`, `compact`), verifying `prepareForJson(strategy) -> parse(strategy)` round-trips identically to `restoreFromJson(strategy) + getValidationErrors`.

## Out of scope

- `createJsonParseFn<T>()` string wrapper.
- Router and client adoption.

## Done when

- `strategy: 'mutate'` and `strategy: 'compact'` pass all parse test suites against the reference oracle in both static and reflection call shapes.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
