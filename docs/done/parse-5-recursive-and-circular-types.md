---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 5: recursive and circular types (`clone`)

## Problem

Named and recursive types are not inlined; they compile into separate child factories called via `EmitDependencyCall` (`walker.go`). Because `parse` is fail-fast with no path or error-list arrays, child calls need zero `try/catch` overhead and zero array allocations: `v = prs_<child>(v)` propagates `ValidationError` and decode errors straight up the stack. Also wire `{rejectCircularRefs: true}` for in-memory JS objects with cycles.

## Plan

### 1. External dependency calls (`parse.go`, `walker.go`)
- Verified `ParseEmitter.EmitDependencyCall` emits a plain direct call `ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)` (zero `try/catch`, zero path/error arguments).
- Verified self-referential interfaces (`TreeNode`, `LinkedNode`), mutually recursive types (`A <-> B`), recursive arrays, and recursive unions (`JsonValue`) compile without infinite recursion and propagate `ValidationError` and decode errors cleanly from arbitrary depth.

### 2. Circular reference guard (`{rejectCircularRefs: true}`)
- Implemented `ParseEmitter.EmitCircularGuard(fcpAlias, skeletonConst)` (inherited by `ParseStrictEmitter` and `ParseUnionKeysEmitter`), mirroring `ValidateEmitter` / `jsonEncoder`:
  - When armed and `findCycle` finds a cycle on an in-memory JS object passed to `parse`, throws `CircularReferenceError(cyR)` via `utl.circularError`.
- Added `wireMode` to `buildCircularSkeleton` (`circular_skeleton.go`, `module.go`) so JSON-wire shapes (`Set<T>` arrays, `Map<K, V>` entry tuples, enveloped `[tag, payload]` unions, and reshaped rest tuples) are also caught without altering `findCycle` or live-value families.

## Tests

- Go emitter unit tests in `parse_recursive_test.go` pinning direct `EmitDependencyCall` codegen (no `try/catch`, no path/er args), `EmitCircularGuard`, wire circular skeletons (Set, Map, enveloped union, rest tuple), walk kind coverage, and recursive dep graph resolution, plus paired static/reflection resolver inline-guard coverage in `circular_guard_inline_test.go`.
- JS suites `packages/run-types/test/suites/parse/Recursive.test.ts` and `CircularGuard.test.ts`:
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests with `getRunTypeId` hash equivalence.
  - Verified against `createReferenceParse` oracle: deep trees (valid + wire error at depth 5 + format error at depth 5), linked lists, mutually recursive types, recursive arrays, `JsonValue`, `{rejectCircularRefs: true}` on cyclic inputs (including wire Set/Map cycles, enveloped union cycles, diamond DAG non-cycles, and strict/union-keys variants).

## Docs

Docs: none, because `mutate`/`compact` strategies and `scriptc` native parity are still pending.

## Fuzzing

Deferred to Phase 7 once all strategies are implemented.

## Out of scope

- `mutate` and `compact` strategies.
- `createJsonParseFn<T>()` string entrypoint.

## Done when

- All recursive and mutually recursive types pass oracle comparison tests with zero `try/catch` or path allocations on child calls.
- `{rejectCircularRefs: true}` throws `CircularReferenceError` on cyclic inputs.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
