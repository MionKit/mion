---
type: feature
spec: guidelines
status: ready
created: 2026-12-08
---

# Add `parse` benchmarks and website benchmark page

## Intent

Publish a benchmark comparing Mion `createParseFn` (wire object in, decoded + validated value out) against Mion `restoreFromJson` + `validate` and competitor parse functions (`typia`, `zod`, `typebox`, `ajv`), so users can see the speed win of the fused single-pass `parse` function and compare strategies.

## Direction

The implementer plans the exact benchmark layout, competitor cases, and chart wiring:

- **Input shape**: wire objects (`createParseFn`), matching what the existing validation/serialization benchmarks measure (valid inputs and invalid inputs; even if invalid-input numbers are kept internal or secondary on the page, the runner must measure and report invalid-input fail-fast throughput so we can compare Mion strategies on bad data).
- **Mion entries**: `createParseFn` with `strategy: 'clone'` and `strategy: 'mutate'` (plus `restoreFromJson` + `validate` equivalents for both `clone` and `mutate` as the Mion baseline).
- **Competitors**: add matching parse entries under `container/benchmarks/competitors/` (`mion`, `typia`, `zod`, `typebox`, `ajv`) using the existing isolated per-competitor container build and totality rules (`pnpm miondevx bench typecheck`). Follow fair comparison rules in `container/benchmarks/README.md`.
- **Runner + data**: wire into `scripts/website/bench-data/` (`pnpm miondevx bench`) so results aggregate cleanly and write website bench JSON alongside the existing suites.
- **Website page**: add a new page under `container/website/content/03.benchmarks/03.runtypes/` (e.g. `06.parse.md`) using the existing benchmark chart components, matching the style and concise prose of `01.is-valid.md` through `05.json-round-trip.md`.

## Docs

- New page: `container/website/content/03.benchmarks/03.runtypes/06.parse.md` (exact slot decided by the implementer).
- Update `container/benchmarks/README.md` if new CLI flags or suite names are added.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `pnpm miondevx bench typecheck` and the `parse` benchmark suite run cleanly across Mion (`parse` clone/mutate + `restoreFromJson`+`validate` baselines) and all competitors, covering both valid and invalid inputs.
- Website benchmark data and the new `03.benchmarks/03.runtypes/` page render cleanly and pass `website-links` and CI docs/container checks.
- `pnpm run lint` and `pnpm run check-format` are green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.

## Plan: parse benchmarks and website page (approved 2026-12-08)

- **Shared cases (`container/benchmarks/shared/parse-cases/`)**: zero-dep wire-object suites (`REALWORLD`, `OBJECTS`, `UNIONS`, `WIRE_TYPES`, `FORMATS`), one PascalCase file per group, exporting `ParseCaseKey` (totality union) and `iterateParseCases()`. Each case provides valid + invalid wire samples and optional `verifyDecoded` runtime checks.
- **Harness (`container/benchmarks/shared/harness/parseTypes.ts`, `parseRunner.ts`)**: fresh cloned pools built off the clock for mutating parsers, measuring valid (decode + validate) and invalid (fail-fast reject) ops/sec; writes per-column results to `results/parse/<slug>.json`; `container/benchmarks/aggregate.mjs --parse` prints valid and invalid tables and exits non-zero on fail/errored cases.
- **Competitors (`container/benchmarks/competitors/{mion,zod,typebox,typia,ajv}/`)**: `parseCases.ts` (`ParseCompetitorCases` total over `ParseCaseKey`) + `parseMain.ts`, wired into each `tsconfig.json` and build config (`dist/run.mjs` + `dist/parse.mjs`, zero `_deps/` changes). Mion emits 4 columns (`parse · clone`, `parse · mutate`, `restore + validate · clone`, `restore + validate · mutate`).
- **Runner, data, CI, and website**: add `BENCH_COLUMNS.parse` in `columns.mjs`, `pnpm miondevx bench parse` in `bench.mjs` / `miondevx.mjs` / `devx-registry.mjs` (also called by `website-bench`), `buildParseBench()` in `gen-docs.mjs` (emitting `parse` and `parseInvalid` metrics), `bench parse --quick --only` in `.github/workflows/pr-heavy.yml`, new page `container/website/content/03.benchmarks/03.runtypes/06.parse.md` with `:runtypes-bench-bars{bench="parse" metric="parse,parseInvalid"}`, and README update.
- **Tests**: `packages/devtools/test/parse-bench-contracts.test.ts` plus existing contract and website-link suites, `pnpm run lint`, and `pnpm run check-format`.

