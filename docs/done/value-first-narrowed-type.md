---
type: fix
spec: full-plan
status: done
created: 2026-12-06
---

# Value-first calls: resolve narrowed type and warn when narrower than declared type

## Problem

A value annotated with a union and initialized with one member is narrowed by TypeScript:

```ts
type U = Date | number | string;
const v: U = 'hello'; // `v` reads as `string` from here on
const mock = createMockDataFn(v); // T = string, so mock(): string
mock(); // returns a Date, a number or a string: the marker resolved U
```

The marker currently resolves the declared type `U`, while TypeScript infers `T` from the narrowed type `string`.
Every value-first call has this mismatch; in a `scriptc` binary it fails at runtime (`expected string at $, got Date`).

## Decision (agreed)

**Resolve the narrowed type (matching TypeScript's `T`) AND emit a build/lint warning diagnostic** when a value-first
identifier's type at the call site is narrower than its declared type, telling the user that it was narrowed and to
pass `<U>` or `v as U` if they want the declared type `U`.

Keep changes minimal.

## Plan

1. **Resolver (`ts-go-runtypes/pkg/compiler/resolver/`)**:
   - Locate where value-first marker calls (`InjectRunTypeId<T>` / `InjectTypeFnArgs<T, …>`) resolve an identifier
     argument's type.
   - Resolve the **location (narrowed) type** so the generated RunType ID matches TypeScript's inferred `T` (while
     preserving `locationType` for untrusted-brand fallback, `never`, and enum-flag loss through optional `value?: T`
     inference).
   - Compare the identifier's declared type vs its location type; when the location type is narrower, emit
     `marker-narrowed-value` (`LevelWarning`) at the argument explaining that the value was narrowed from `<declared>`
     to `<narrowed>` and to pass `<Declared>` or `v as Declared` if the broader type is intended.
2. **Tests (paired for both `getRunTypeId` call shapes per `ts-go-runtypes/AGENTS.md`)**:
   - Go resolver test: annotated union `const` initialized with one member resolves the narrowed type ID AND emits
     `marker-narrowed-value`.
   - JS test: `createMockDataFn(v)` over that `const` returns only the narrowed member, and compiler scan / lint
     emits `marker-narrowed-value`.
   - Control cases: a `let` reassigned later, a function parameter (not narrowed), and `const v = 'hello' as U`
     keep today's ID with no warning.
3. **Update existing test thunks**:
   - Update value-first `const` declarations in `packages/run-types/test/suites/validation/*.ts` (plus narrowed
     union/boolean test fixtures in `test/features/*.ts`, `test/suites/format-validation/StructuralFormat.ts`,
     `test/suites/parse/*.ts`, and `ts-go-runtypes/pkg/compiler/resolver/typeid_collision_test.go`) that relied on
     the declared union/boolean/enum through an annotated `const` to use `as U` (or unannotated `Color.Red` for
     enums) so they keep testing `U` without triggering the narrowing warning.
4. **Docs**:
   - Update the value-first section of the RunTypes website docs (`03.validation.md`) to state that value-first calls
     follow TypeScript's narrowed type at the call site (and warn with `marker-narrowed-value` when narrowed from a
     broader annotation), and run `docs-simplifier`.
5. **Verify**:
   - Rebuild `mion-bin/mion` and `@mionjs/devtools`, run Go tests (`-p 1`), single-worker JS tests
     (`--fileParallelism=false --maxWorkers=1`), `pnpm run lint`, `pnpm run check-format`, `review-pr`,
     `docs-simplifier`, and `comments-simplifier`.

## Done when

- Value-first calls resolve the narrowed type matching TypeScript's `T` and emit a warning diagnostic when narrowed
  from a broader declared annotation.
- Paired Go + JS tests cover narrowed `const`, un-narrowed `let`/param/`as U`, and the warning diagnostic.
- Validation suites, RunTypes docs, `pnpm run lint`, `pnpm run check-format`, and CI are green.
