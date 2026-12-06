---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 5: recursive and circular types (`clone`)

## Problem

Blocked until union arms land in `ParseEmitter`.

Named and recursive types are not inlined; they compile into separate child factories called via `EmitDependencyCall` (`walker.go:606,651`). `ParseEmitter` must call child `parse` factories with zero happy-path allocations while still reporting exact full error paths for deep `SerializationError`s and collecting nested lazy `ValidationError`s, plus supporting `{rejectCircularRefs: true}`.

## Plan

### 1. External dependency calls & cold-path path unwinding (`parse.go`, `walker.go`)
- Implement `ParseEmitter.EmitDependencyCall` (`emitter.go:56`):
  - Hot path: invoke child `prs_<child>(val)` with no path array allocated.
  - Cold path for `SerializationError`: catch `SerializationError`, push the current key/index segment onto its reverse path, and rethrow; root entry reverses the path once before throwing to the caller.
  - Cold path for `ValidationError`: pass or merge lazy error list so nested format errors keep their full path prefix without allocating `er = []` when valid.
  - Benchmark unwind-prepend vs optional path arg on a deep tree in Node to confirm zero hot-path overhead.

### 2. Circular reference guard (`{rejectCircularRefs: true}`)
- Implement `ParseEmitter.EmitCircularGuard(fcpAlias, skeletonConst)` (`walker.go:515-524`), mirroring `ValidateEmitter` / `jsonEncoder`:
  - When armed and `findCycle` finds a cycle on an in-memory JS object passed to `parse`, throw `CircularReferenceError(cyR)` (reusing `utl.circularError` at `packages/run-types/src/runtypes/rtUtils.ts:199`).

### 3. Recursive shapes
- Verify self-referential interfaces (`TreeNode`, `LinkedList`), mutually recursive types (`A <-> B`), recursive arrays, and recursive unions (`JsonValue`) compile without infinite recursion and pass exact deep paths on error.

## Tests

- Go emitter unit tests in `parse_recursive_test.go` pinning `EmitDependencyCall` codegen, `EmitCircularGuard`, and recursive dep graph resolution.
- JS suite `packages/run-types/test/suites/parse/Recursive.test.ts` and `CircularGuard.test.ts`:
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: deep trees (valid + wire error at depth 5 checking exact `path` + format error at depth 5 checking exact `path`), mutually recursive types, `JsonValue`, `{rejectCircularRefs: true}` on cyclic inputs.

## Docs

Docs: none, because `mutate`/`compact` strategies and `scriptc` native parity are still pending.

## Fuzzing

Cheap oracle: `assertParseMatchesOracle` over randomly generated recursive trees and `JsonValue` payloads with injected wire and format faults at random depths.

## Out of scope

- `mutate` and `compact` strategies.
- `createJsonParseFn<T>()` string entrypoint.

## Done when

- All recursive and mutually recursive types pass oracle comparison tests with exact full error paths.
- `{rejectCircularRefs: true}` throws `CircularReferenceError` on cyclic inputs.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
