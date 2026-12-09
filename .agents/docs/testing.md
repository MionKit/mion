# Tests, typecheck, lint

How to run and add JS + Go checks. Read before adding, running or reporting tests.

## Run tests

- JS = **Vitest** (root [vitest.config.ts](../../vitest.config.ts)). Files `.spec.ts` / `.test.ts` in each package's
  `test/` dir, mirroring `src/`, never beside the code (pinned by `repo-contracts.test.ts`).
- All JS: `pnpm test` (all 23 vitest projects). Single file: `pnpm exec vitest run <pattern>`.
  Single package: `pnpm --filter <name> test`.
- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`.
- `pnpm test` needs a bootstrapped host: plugin tests spawn `mion-bin/mion`. Needs the
  [third_party/](../../ts-go-runtypes/third_party/) submodules + patches, Go resolver built, `@mionjs/devtools` dist.
- `pnpm run pretest` ([build.mjs](../../scripts/core/build.mjs)) rebuilds all that.
  Fresh clone or host missing Go / pnpm → [setup skill](../skills/ts-runtypes-setup/) first.
- Stale `@mionjs/devtools` dist breaks typecheck + root lint too:
  [devtools/AGENTS.md](../../packages/devtools/AGENTS.md). `pnpm run check:builds` covers it when stale.

## Run less

- Only what a branch touched: `pnpm miondevx core test-pr [--base <ref>] [--list]`
  ([test-pr.mjs](../../scripts/core/test-pr.mjs)): changed packages + dependents, from the committed diff.
  CI's JS suite runs it on PRs, saves a narrower `js-pr` green marker a push to `main` never accepts.
- Only files whose inputs changed since they last passed: `pnpm miondevx core test-skip`
  ([test-skip.mjs](../../scripts/core/test-skip.mjs)), or `test-pr --skip-passed`.
- A file that starts a process, touches the file system or runs TypeScript / a bundler always runs,
  unless the module doing it is listed in `DECLARED` there with everything it reads.
  Adding such a helper → declare its inputs, or its files never skip.
- CI: PRs skip what the cached list proved. `main` runs `--audit`: runs everything, fails when a file the list
  would have skipped fails.
- A project set to `maxWorkers: 1` runs one file at a time AFTER every other file (vitest 4). CI runs those
  projects in their own job (`--project`), the rest with `--skip-project`. A contract test checks both lists match
  the configs that set it.
- Go suite in shards: `pnpm miondevx core go-shard <i>/<n>` (CI: 3 runners); its unit tests prove every test
  runs once.
- A Go test reading the repo outside `ts-go-runtypes/` goes through `testfixtures.Repo` (or `RepoRoot` +
  `DeclareInputs`): Go's test cache re-checks only files inside the module, so any other read can pass stale.

## Batches and bun

- One full run OOMs → `pnpm run test:ci`: SAME 23 projects in 7 batches, one vitest process each
  (resolver processes ~200 MB each).
- Batches live in [test-batches.mjs](../../scripts/core/test-batches.mjs), only GROUP the names `vitest.config.ts`
  declares. `pnpm run check:test-batches` (CI gate + the run's preflight) fails on a project in no batch or two.
  Adding a project → add it to a batch.
- `test:bun` runs platform-bun's bun:test suites (vitest cannot host them), all in ONE process.
  Runs bun with `--conditions=source`: `@mionjs/*` imports load source, never a framework `.dist`.
  Build the router in a hook or test, NEVER in a describe body (else whole file skipped, run still says `0 fail`).
  Detail: [rpc-router/AGENTS.md](../../packages/rpc-router/AGENTS.md).
- [test-bun.mjs](../../scripts/core/test-bun.mjs) is what `test:bun` runs. Fails when a test file reported no tests.

## scriptc suites

- `pnpm miondevx core scriptc-suites` ([scriptc-suites.mjs](../../scripts/core/scriptc-suites.mjs)) builds each covered
  run-types suite from the `emitMode: 'ts'` output into a native binary with scriptc, runs it, and compares test names
  with the same suite in the `runtypes-ts` vitest project, then runs the `--fixed-tuples` pass (`mion compile --emit-mode ts --fixed-tuples`
  against `vitest.fixedTuples.config.ts`). CI lane `scriptc`. Needs clang. The script fetches scriptc's compiler itself
  (`pnpm rebuild scriptc`, `ignoreScripts` blocks its install script).
- Covered suites: `SUITES` and `FIXED_TUPLES_SUITES` in that script, each with expected skip counts. New suite → add it
  there (and to `include` of `packages/run-types/vitest.ts-emit.config.ts` if needed), or add it to `JS_ONLY_FILES` with
  a one-line reason if it tests JS-only mechanics. A full run fails if any test file under `test/suites/` or
  `test/features/` is neither covered nor listed.
- `id-integrity/{dataonly,validators,serializers}` piggyback onto existing validation / serialization binaries during
  full runs (zero extra LLVM builds) and fall back to table batches when run standalone with `--suite`. Feature suites
  batch into shared binaries (`--no-batch` disables batching; `solo: true` isolates suites that mutate global cache or
  hit scriptc batch limits). Suites blocked whole-file by a scriptc compile limit set `noCompileReason` and pin their
  Vitest test count.
- A case scriptc cannot handle gets `scriptc: {skip, forms?, reason, version}` (`ScriptcSkip`,
  `test/suites/validation/types.ts`). Prefer `no-run` (built, reported skipped) over `no-compile` (left out of the
  build). `forms` limits a `no-run` to some forms. Then update the suite's counts.
- `--suite <name>` accepts a single suite, a prefix ending in `/`, or a comma-separated list; `--fixed-tuples` runs only
  the fixed-tuples pass; `--keep` keeps `test/scriptc-suites/` (gitignored). Each run prints one consolidated summary
  with skip counts grouped by reason.
- `--recheck-flags` (after a scriptc upgrade) lists the flags no longer needed: each `no-run` test that passes when
  run anyway, each `no-compile` case or whole-file `noCompileReason` suite that builds alone (slow: one compile and
  build per case). A crash stops the binary: the `no-run` tests after it are listed as not rechecked.

## Typecheck

- `pnpm run typecheck` checks EVERY package. ONE config per package serves both check and editor.
- `tsconfig.json`: non-composite, `noEmit`, NO `references` → cross-package imports resolve through the `source`
  export condition, not a sibling's built declarations.
  (Fresh checkout has no dists: that is the TS6305 "has not been built from source file" wall.)
- `tsconfig.build.json` = emit half, ONLY place dist appears: re-enables `composite` / `incremental` / `outDir`.
  Its `references` name sibling BUILD configs (a reference target must be composite). Root tsconfig does the same.
- No package keeps a second config for checking. `run-types` builds with
  `mion compile --tsconfig tsconfig.build.json`, `devtools` with `tsc --build tsconfig.build.json`.
  `examples` emits nothing → no `tsconfig.build.json`.
- `pnpm -r` silently skips a package with no `typecheck:test` script. `pnpm run check:typecheck-coverage`
  ([typecheck-coverage.mjs](../../scripts/core/typecheck-coverage.mjs), typecheck preflight + CI gate) fails
  on a package without it, or a shipped file in no project. Adding a package → add that script.
- Root typecheck then runs `pnpm run check:tsgo` ([tsgo-check.mjs](../../scripts/core/tsgo-check.mjs)):
  `mion compile --no-emit` over the same projects. Bundled tsgo rejects some code tsc accepts
  (a write through `readonly || mutable`), and a consumer's `mion compile` build would hit it first.

## Lint

- oxlint covers every package with the `mion/*` rules. This repo raises `mion/warning` to an error.
- eslint runs them again only over the mion package dirs, test helpers included, turned off for spec files.

## Contract tests

- `packages/devtools/test/*-contracts.test.ts` pin cross-file invariants and critical safety gates only.
- Never restate source, YAML, command, or wording lines from a single file with `toContain` / `toMatch`.
