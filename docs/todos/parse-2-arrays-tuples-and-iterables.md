---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 2: arrays, tuples, `Set`, and `Map` (`clone`)

## Problem

Blocked until atomic types land in `ParseEmitter`.

Implement `KindArray`, `KindTuple`, `KindTupleMember`, `SubKindSet`, and `SubKindMap` in `ParseEmitter` under the default `clone` strategy, validating container wire shapes before iterating and attaching index / map-entry paths on errors.

## Plan

### 1. `KindArray` (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Check `Array.isArray(v)` first -> else throw `SerializationError([], 'array')` (prevents `{length: 1e9}` DoS, matching `json_shared.go:111-115`).
- Allocate `const r = new Array(v.length)`.
- Loop `i = 0..v.length - 1`: parse `v[i]` into `r[i]`.
  - If element throws `SerializationError`, attach index `i` and rethrow immediately (fail-fast).
  - If element records lazy `ValidationError`s, tag each with index `i` and continue collecting.
- After the loop, run array formats (`minItems`, `maxItems`, `uniqueItems`) and `contains` (`validate.go:148-176`, `validationerrors.go:137-179`) on `r`, pushing into the lazy error list if violated.

### 2. `KindTuple` & `KindTupleMember`
- Mirror `json_restore.go:235-320`, `validate.go:528-650`, `validationerrors.go:397,734-940`.
- Check `Array.isArray(v)` first -> else throw `SerializationError([], 'tuple')`.
- Enforce length bounds (both standard wire and `fixedTuples` wire with absent markers and rest slots): wrong length or non-array rest slot throws `SerializationError`.
- Build a fresh cloned array `r`, parsing each fixed, optional, and rest slot with its index path segment.

### 3. `SubKindSet` & `SubKindMap`
- Mirror `json_restore.go:343-390`, `validate.go:432-435,755-850`, `validationerrors.go:366-369,773-900`.
- `SubKindSet`: check `Array.isArray(v)` -> else throw `SerializationError([], 'Set')`. Parse each element (index path `{key: i, failed: 'setKey'}`) and add to `new Set()`. Run Set formats if present.
- `SubKindMap`: check `Array.isArray(v)` -> else throw `SerializationError([], 'Map')`. For each entry `i`, check `Array.isArray(entry) && entry.length === 2` -> else throw `SerializationError([{key: i}], 'tuple')`. Parse key (`{key: i, failed: 'mapKey'}`) and value (`{key: i, failed: 'mapValue'}`), insert into `new Map()`. Run Map formats if present.

## Tests

- Go emitter unit tests in `parse_array_test.go` pinning `Array.isArray` guard, `fixedTuples` wire handling, and `Map`/`Set` entry checks.
- JS suites under `packages/run-types/test/suites/parse/`: `Array.test.ts`, `Tuple.test.ts`, `Iterables.test.ts`.
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: nested arrays (`Date[][]`, `bigint[]`), `{length: 1e9}` hostile objects, bad element at index `i` (verifying exact `path`), `contains`/`minItems`/`uniqueItems` lazy `ValidationError`, `fixedTuples` on/off, `Map`/`Set` key and value errors, input immutability.

## Docs

Docs: none, because `parse` is not yet complete across all type kinds.

## Fuzzing

Cheap oracle: `assertParseMatchesOracle` over nested arrays, tuples, `Set`, and `Map` with random wire corruptions and format violations.

## Out of scope

- Interfaces, object literals, classes, records, unions, recursive types.
- `mutate` and `compact` strategies.

## Done when

- Arrays, tuples (standard + `fixedTuples`), `Set`, and `Map` pass all oracle comparison tests in both static and reflection call shapes.
- Input arrays/tuples are never mutated in `clone` mode.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
