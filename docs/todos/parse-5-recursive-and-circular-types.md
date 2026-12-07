---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 5: recursive and circular types (`clone`)

## Problem

Blocked until error parity with `restoreFromJson` + `validate` lands on `main`.

Named and recursive types are not inlined; they compile into separate child factories called via `EmitDependencyCall` (`walker.go:606,651`). Because `parse` is fail-fast with no path or error-list arrays, child calls need zero `try/catch` overhead and zero array allocations: `v = prs_<child>(v)` propagates `ValidationError` and decode errors straight up the stack. Also wire `{rejectCircularRefs: true}` for in-memory JS objects with cycles.

## Plan

### 1. External dependency calls (`parse.go`, `walker.go`)
- Verify `ParseEmitter.EmitDependencyCall` (`emitter.go:56`) emits a plain direct call `ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)` (zero `try/catch`, zero path/error arguments).
- Verify self-referential interfaces (`TreeNode`, `LinkedList`), mutually recursive types (`A <-> B`), recursive arrays, and recursive unions (`JsonValue`) compile without infinite recursion and propagate `ValidationError` and decode errors cleanly from arbitrary depth.

### 2. Circular reference guard (`{rejectCircularRefs: true}`)
- Implement `ParseEmitter.EmitCircularGuard(fcpAlias, skeletonConst)` (`walker.go:515-524`), mirroring `ValidateEmitter` / `jsonEncoder`:
  - When armed and `findCycle` finds a cycle on an in-memory JS object passed to `parse`, throw `CircularReferenceError(cyR)` (reusing `utl.circularError` at `packages/run-types/src/runtypes/rtUtils.ts:203`).

## Tests

- Go emitter unit tests in `parse_recursive_test.go` pinning direct `EmitDependencyCall` codegen (no `try/catch`, no path/er args), `EmitCircularGuard`, and recursive dep graph resolution.
- JS suites `packages/run-types/test/suites/parse/Recursive.test.ts` and `CircularGuard.test.ts`:
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: deep trees (valid + wire error at depth 5 + format error at depth 5), mutually recursive types, `JsonValue`, `{rejectCircularRefs: true}` on cyclic inputs.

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
