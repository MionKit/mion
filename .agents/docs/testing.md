# Tests, typecheck, lint

How to run and add JS + Go checks. Read before adding, running or reporting tests.

## Run tests

- JS = **Vitest** (root [vitest.config.ts](../../vitest.config.ts)). Files `.spec.ts` / `.test.ts` in each package's
  `test/` dir, mirroring `src/`, never beside the code (pinned by `repo-contracts.test.ts`).
- `run-types` tests: `features/` vs `suites/` vs the rest.
  Read [test/AGENTS.md](../../packages/run-types/test/AGENTS.md) before adding a file there.
- All JS: `pnpm test` (all 23 vitest projects). Single file: `pnpm exec vitest run <pattern>`.
  Single package: `pnpm --filter <name> test`.
- `pnpm test` leaves `build-gate.test.ts` out: it can replace `mion-bin/mion` under a live resolver.
  Run it alone: `pnpm run test:build-gate`.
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
  suite from `emitMode: 'ts'` into a scriptc binary, runs it, compares with `runtypes-ts`, then runs `--fixed-tuples`
  (`mion compile --emit-mode ts --fixed-tuples` vs `vitest.fixedTuples.config.ts`). CI lane `scriptc`; needs clang;
  fetches scriptc itself (`pnpm rebuild scriptc`).
- Covered: `SUITES` + `FIXED_TUPLES_SUITES` (with skip counts). New suite → add there (and `vitest.ts-emit.config.ts`
  if needed) or to `JS_ONLY_FILES` with a one-line reason. Full run fails on any uncovered file in `test/suites/` or
  `test/features/`.
- `id-integrity/*` piggybacks onto existing binaries on full runs (falls back on `--suite`). Feature suites batch into
  shared binaries (`--no-batch` disables; `solo: true` isolates global-cache/batch cases). Whole-file compile blocks set
  `noCompileReason` and pin their Vitest count.
- Unbuildable/unrunnable case: `scriptc: {skip, forms?, reason, version}` (`ScriptcSkip` in
  `test/suites/validation/types.ts`). Prefer `no-run` over `no-compile`; `forms` scopes `no-run`. Update counts.
- Flags: `--suite <name|prefix/|a,b>`, `--fixed-tuples`, `--no-batch`, `--keep`, `--recheck-flags` (retests `no-run`
  and `no-compile` / `noCompileReason` after a scriptc upgrade; a crash marks remaining `no-run` not rechecked).

## Generated output comparison

- `pnpm miondevx core output-compare` ([output-compare.mjs](../../scripts/core/output-compare.mjs)): same inputs
  (the working tree), two generators: `mion` built from the merge-base with `origin/main` (`--base <ref>`) vs
  `mion-bin/mion`. Compares every generated module, rewritten file, log and exit code, byte for byte.
- Corpus: run-types in every emit mode, `scriptc` and the option variants, rpc-router, rpc-client, the Go fixtures.
  `--list` prints it. Inline TypeScript inside Go tests is not covered.
- A warm pass re-runs run-types `code` + `ts` and rpc-client `ts` on the disk cache the head run filled: warm must
  equal cold. Every run sets `MION_CACHE_DIR`, which forces the disk cache on, same on both sides.
- Verdict: `SAME: N runs` (exit 0), `SAME (partial …)` for a narrowed run, `DIFFERENT` (exit 1) with the first
  changed bytes per file and `node_modules/.cache/mion-compare/report.diff`, or `TOOL ERROR` (exit 2: build failure,
  killed run, a run under its file-count floor, lock held).
- Edit loop: `--quick` (run-types `code` + `ts`). A PR that must keep output byte for byte the same runs the full
  comparison after its final rebase and pastes the summary in the PR description. A partial run does not count.
- One run per checkout (a lock). Full run: about 5 to 6 minutes on 4 cores, heavy runs need about 7 GB each;
  `--jobs` lowers it. First base build: about 3 minutes, cached by base after.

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
