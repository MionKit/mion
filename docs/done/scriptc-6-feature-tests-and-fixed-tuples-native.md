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

1. All 128 feature test files under `packages/run-types/test/features/`.
2. The `runtypes-fixed-tuples` pass (`packages/run-types/vitest.fixedTuples.config.ts`, built with `--fixed-tuples`).
3. Extending the lane's uncovered-file coverage check (`findCoverageProblems` in `scripts/core/scriptc-suites.mjs`)
   from `test/suites/` to also cover `test/features/` so no new feature test file can be forgotten.

`findCoverageProblems`, `JS_ONLY_FILES`, and the reason-grouped summary (`summarizeRun`, `formatRunSummary`) are
already wired in `scripts/core/scriptc-suites.mjs`. This task adds the feature-file list, Vitest global import
injection (for feature tests that rely on `globals: true`), any extra `nativeRunner.ts` hooks/matchers the feature
tests call, and the `--fixed-tuples` pass.

## Guidelines

### Mandatory upfront triage pass first

Before fixing individual files, run **one upfront triage sweep** over all 128 `test/features/*.test.ts` files to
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

## Plan: feature tests and fixed-tuples pass native (approved 2026-12-09)

1. Extend `packages/run-types/test/util/nativeRunner.ts` with hooks (`test`, `beforeAll`, `afterAll`, `beforeEach`, `afterEach`, `it.each`/`test.each`/`describe.each`, `it.skip`), missing matchers (`toStrictEqual`, `toMatchObject`, `toHaveProperty`, `toBeFalsy`, `toBeTruthy`, `toContainEqual`, `toBeCloseTo`, `expect.any`, `expect.objectContaining`, `expect.stringContaining`, `.not.*`), and `inject('fixedTuples')` support.
2. Extend `scripts/core/scriptc-suites.mjs` to support `features/` entries alongside `suites/`, extend `findCoverageProblems` to walk both `test/suites/` and `test/features/`, add the `--fixed-tuples` pass (built with `mion compile --emit-mode ts --fixed-tuples`, compared against `vitest.fixedTuples.config.ts`), and populate `JS_ONLY_FILES` with one-line reasons (splitting mixed files where native-capable tests can run in the binary).
3. Run a single batch compile/build/run sweep across all native feature candidates and fixed-tuples suites, group failures by root cause, and batch-fix by root cause (emitter/runtime -> test/runner -> `no-run` / `no-compile` with scriptc 0.5.1 reason).
4. Run `--recheck-flags`, update unit tests (`packages/devtools/test/scriptc-compare.test.ts`, `packages/devtools/test/scriptc-suites-rewrite.test.ts`), update `.agents/docs/testing.md` and `container/website/content/02.runtypes/01.introduction/04.configuration.md`, run `review-pr` + `docs-simplifier` + `comments-simplifier`, move reconciled spec to `docs/done/`, open PR, and drive CI green.

