---
type: feature
spec: guidelines
status: done
created: 2026-12-09
---

# scriptc step 6: feature tests and fixed-tuples pass run native

## Problem

All 98 files under `packages/run-types/test/suites/` now run natively in `pnpm miondevx core scriptc-suites`.
What remains in `packages/run-types/test/` are:

1. All 131 feature test files under `packages/run-types/test/features/` (128 original + 3 split JS-only files: 118 covered, 13 `JS_ONLY_FILES`).
2. The `runtypes-fixed-tuples` pass (`packages/run-types/vitest.fixedTuples.config.ts`, 7 suites built with `--fixed-tuples`).
3. Extending the lane's uncovered-file coverage check (`findCoverageProblems` in `scripts/core/scriptc-suites.mjs`)
   from `test/suites/` to also cover `test/features/` so no new feature test file can be forgotten.

`findCoverageProblems`, `JS_ONLY_FILES`, and the reason-grouped summary (`summarizeRun`, `formatRunSummary`) were
already wired in `scripts/core/scriptc-suites.mjs`. This task added the feature-file list (with feature batching,
`solo: true` isolation, `--no-batch`, and whole-file `noCompileReason`), extra `nativeRunner.ts` hooks/matchers, and
the `--fixed-tuples` pass.

## Guidelines

### Mandatory upfront triage pass first

Before fixing individual files, run **one upfront triage sweep** over all `test/features/*.test.ts` files to
classify every file into three buckets:

1. **JS-only (`JS_ONLY_FILES`)**: files that test JS-only mechanics (`new Function` / code-string inspection,
   bundler/resolver spawning, repo-file reads, `vi.*` fake timers/spies/stubs, type-only `toEqualTypeOf`, engine
   comparisons). Mixed files that combine native-capable tests with JS-only tests should be split into two files rather
   than skipping the whole file.
2. **Builds and passes**: files that compile and pass natively with zero changes.
3. **Fails, grouped by root cause**: cluster every remaining failure by its underlying emitter, runtime, runner, or
   scriptc 0.5.1 limitation, then batch-fix by root cause instead of grinding file by file.

### Rules

- Prefer fixing the emitter or runtime (for every emit mode, with its own test) -> fixing test code -> flagging
  `no-run` (or `no-compile` only when it cannot build) with the scriptc version and reason.
- Never change an expected test result.
- Run `--recheck-flags` at close-out and drop any stale flags.
- Update `.agents/docs/testing.md` (fixed-tuples pass + `test/features/` coverage gate) and
  `container/website/content/02.runtypes/01.introduction/04.configuration.md` if any new native build limit surfaces.

## Out of scope

- The router, the client, the platform packages and their tests.
- Benchmarks and speed work.
- Publishing a native build of anything.
- Scriptc fuzz lane (separate future candidate).

## Done when

- Every file under `packages/run-types/test/suites` and `packages/run-types/test/features` is in the lane or on
  `JS_ONLY_FILES` with a one-line reason, and the lane enforces that.
- The lane is green in node and in the binary, in CI, including the `--fixed-tuples` pass.
- Every flagged case names a scriptc limit; no expected result changed.
- Docs match what the lane proves, with `docs-simplifier` and `comments-simplifier` passes committed.

## Shipped

1. Fixed Go typed-TS emitter bugs uncovered by the sweep (`ts-go-runtypes/pkg/convert/print.go` & `printtype.go`, `ts-go-runtypes/pkg/cachegen/typefunctions/walker.go`, `json_prepare_clone.go`, `json_restore_clone.go`) and runtime issues in `packages/run-types/src/createRTFunctions.ts` and `packages/run-types/src/fnHash.ts`, with unit tests.
2. Extended `packages/run-types/test/util/nativeRunner.ts` with `test`, `afterEach`, `it.each`/`test.each`, `it.skip`, `expectTypeOf`, `setCurrentSuite`, `inject('fixedTuples')`, and matchers (`toStrictEqual`, `toMatchObject`, `toHaveProperty`, `toBeFalsy`, `toBeTruthy`, `toContainEqual`, `toBeCloseTo`, `expect.any`, `expect.objectContaining`, `expect.stringContaining`, `.not.*`).
3. Split 3 mixed feature files (`classSerializerGenericsWarn.test.ts`, `jsonSchemaDialectSpecCoverage.test.ts`, `nativeDateFormatRelative.test.ts`), extended `scripts/core/scriptc-suites.mjs` to cover all 131 `test/features/` files (118 covered, 13 `JS_ONLY_FILES`) with batching (`--no-batch`, `solo: true`), whole-file `noCompileReason`, `findCoverageProblems` over both `test/suites/` and `test/features/`, and the `--fixed-tuples` pass (7 suites).
4. Ran `--recheck-flags`, updated `packages/devtools/test/scriptc-suites-rewrite.test.ts`, `scripts/lib/devx-registry.mjs`, `.agents/docs/testing.md`, and `container/website/content/02.runtypes/01.introduction/04.configuration.md`, and completed `review-pr`, `docs-simplifier`, and `comments-simplifier`.

