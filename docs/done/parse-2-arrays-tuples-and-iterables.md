---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 2: arrays, tuples, `Set`, and `Map` (`clone`)

## Problem

Implement `KindArray`, `KindTuple`, `KindTupleMember`, `SubKindSet`, and `SubKindMap` in `ParseEmitter` under the default `clone` strategy, validating container wire shapes before iterating, throwing `SerializationError` on wrong wire shapes and `ValidationError` on failed container rules (`minItems`, `maxItems`, `uniqueItems`, `contains`) with zero error/path array allocations.

## Plan

### 1. `KindArray` (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Guard `if (!Array.isArray(v)) throw utl.serializationError('array');` (prevents `{length: 1e9}` DoS, matching `json_shared.go:111-115`).
- Allocate `const r = new Array(v.length)`.
- Loop `i = 0..v.length - 1`: parse `v[i]` into `r[i]` (any child `SerializationError` or `ValidationError` propagates directly, no `try/catch`, no path, no `er`).
- Rebind `v = r`.
- Run array formats (`minItems`, `maxItems`, `uniqueItems`) via `emitter.EmitValidateCheck` and `contains` (leaf-inlined or cross-family `ValidateEmitter` lookup over restored `v`, emitting `containsContradictions` build diagnostics) on `r`: if any fails, `throw utl.validationError(...)`.

### 2. `KindTuple` & `KindTupleMember`
- Mirror `json_restore.go:235-320` and `validate.go:528-650`.
- Guard `if (!Array.isArray(v)) throw utl.serializationError('tuple');`.
- Enforce length bounds (both standard wire and `fixedTuples` wire with absent markers and rest slots): wrong length or non-array rest slot throws `utl.serializationError('tuple')`.
- Build a fresh cloned array `r`, parsing each fixed, optional (`null`/`undefined` -> `undefined`), and rest slot directly.
- Handle non-serializable slots (`resolved == nil` -> must be `undefined`, else `SerializationError`).

### 3. `SubKindSet` & `SubKindMap`
- Mirror `json_restore.go:343-390` and `validate.go:432-435,755-850`.
- `SubKindSet`: guard `if (!Array.isArray(v)) throw utl.serializationError('set');`. Allocate `new Set()`, loop items, parse each element, add to set. Run Set formats (`utl.validationError('formattedSet')`) / `contains` (`utl.validationError('set')`).
- `SubKindMap`: guard `if (!Array.isArray(v)) throw utl.serializationError('map');`. Allocate `new Map()`, for each entry guard `if (!Array.isArray(entry) || entry.length !== 2) throw utl.serializationError('tuple');`, parse key and value, insert into map. Run Map formats (`utl.validationError('formattedMap')`) / `contains` (`utl.validationError('map')`).

## Tests

- Go emitter unit tests in `parse_array_test.go` pinning `Array.isArray` guard, `fixedTuples` wire handling, `Map`/`Set` entry guards, `contains`/formats, and zero error/path array allocations.
- JS suites under `packages/run-types/test/suites/parse/`: `Array.test.ts`, `Tuple.test.ts`, `Iterables.test.ts` (and add `Tuple.test.ts` to `vitest.fixedTuples.config.ts` and `tsconfig.fixedTuples.json`).
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: nested arrays (`Date[][]`, `bigint[]`), `{length: 1e9}` hostile objects, bad elements, `contains`/`minItems`/`maxItems`/`uniqueItems` `ValidationError`, `fixedTuples` on/off, `Map`/`Set` key and value errors, input immutability.

## Docs

Docs: none, because `parse` is not yet complete across all type kinds.

## Fuzzing

Deferred to Phase 7 once all type kinds and strategies are implemented.

## Out of scope

- Interfaces, object literals, classes, records, unions, recursive types.
- `mutate` and `compact` strategies.

## Done when

- Arrays, tuples (standard + `fixedTuples`), `Set`, and `Map` pass all oracle comparison tests in both static and reflection call shapes.
- Zero error or path arrays emitted inside `parse`.
- Input arrays/tuples are never mutated in `clone` mode.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests (including fixedTuples) are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
