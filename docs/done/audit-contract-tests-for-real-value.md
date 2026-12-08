---
type: chore
spec: full-plan
status: done
created: 2026-11-14
---

# Trim contract tests: keep invariants, drop text copies

## Problem

`packages/devtools/test/*-contracts.test.ts` had 15 files (~7,931 lines) with hundreds of `toContain` / `toMatch`
assertions that read workflow YAML, scripts, and source as raw text. Many only restated lines already in the file
under test: they break on harmless wording edits and double maintenance without catching real bugs.

Goal: **trim aggressively**. The more brittle copy tests we remove, the better. Do NOT add new test suites or new
permanent dependencies. Any temporary script or parser used to help audit must be deleted before the PR.

## Plan

1. Read `.agents/docs/testing.md` first to see which contract checks are required rules. If a rule itself only enforces
   a text-copy check, trim the rule in `.agents/docs/testing.md` in the same PR.
2. Audit all 15 `packages/devtools/test/*-contracts.test.ts` files (`repo-contracts`, `website-deploy-contracts`,
   `ci-lane-contracts`, `bench-lane-contracts`, `fuzz-lane-contracts`, `ci-skip-defaults-contracts`,
   `ci-token-hash-contracts`, `container-images-workflow-contracts`, `drizzle-e2e-lane-contracts`,
   `parse-bench-contracts`, `pr-heavy-lane-contracts`, `release-binaries-contracts`, `test-batch-contracts`,
   `website-layer-contracts`, `website-theme-contracts`).
3. For every test / assertion, apply a strict keep-or-delete filter:
   - **Keep**: real cross-file invariants (e.g., script lane list matches workflow matrix, registry matches env vars)
     and critical safety gates (e.g., dry-run never deploys, `--clobber` forbidden, release write permissions, ref/secret
     guards).
   - **Delete**: any assertion that merely quotes a command, comment, step body, version string, or wording with no
     cross-file invariant or safety gate behind it.
   - **No bloat**: do NOT add a `yaml` devDependency to `package.json`, do NOT extract new scripts or add new test
     files just to replace deleted copy tests. Keep the diff focused on trimming.
4. If an entire `*-contracts.test.ts` file has no real invariants left after trimming, delete the file.
   (All 15 files retained genuine cross-file invariants, safety gates, or unit tests of repo scripts, so all 15 stayed
   with 2,212 lines removed overall: 7,931 -> 5,719 lines.)
5. Update `.agents/docs/testing.md` with a short rule: contract tests pin cross-file invariants and safety gates only,
   never restate source lines.
6. Run `pnpm run lint` and devtools tests (`pnpm test` / devtools-core). Include a per-file summary in the PR
   description of what was removed vs kept.

## Done when

- Pure copy assertions are removed across the contract test files; line count drops substantially.
- Real cross-file invariants and safety gates remain covered.
- No temporary audit tools or new dependencies left in the repo.
- `pnpm run lint` and devtools tests pass; simplify-comments and simplify-docs passes committed if applicable.
