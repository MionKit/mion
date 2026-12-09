---
type: feature
spec: guidelines
status: done
created: 2026-12-08
---

# `scriptc` native benchmarks and website benchmark pages

## Intent

Measure RunTypes compiled to native binaries with `scriptc` against the existing Node/JS competitors across
`validate`, `getValidationErrors`, and `parse` (clone strategy), and surface those results on the website
benchmark pages. Publishable runs execute on the high-CPU CI benchmark runner (`blacksmith-8vcpu-ubuntu-2604-arm`).

## Why

- Native compilation with `scriptc` (typed output + single-pass typed object cloning) is a headline RunTypes
  capability, and readers need real apples-to-apples numbers alongside Node results.
- Small dev VMs produce noisy, non-comparable numbers. The repo's high-CPU benchmark workflows
  (`.github/workflows/pr-bench-report.yml` and `.github/workflows/website-deploy.yml`) measure on the
  dedicated 8-vCPU `linux-arm64` runner.

## What shipped

### 1. Host-native `scriptc` benchmark lane
- `container/benchmarks/scriptc/harness.ts`: AOT-compatible timing harness mirroring `shared/harness/measure.ts`
  and `shared/harness/parseRunner.ts` (same warmup, `TIME_MS` window, `CALLS_PER_CLOCK_READ = 1000`, DCE sink,
  valid/invalid correctness checks) without `new Function`.
- `scripts/website/bench-data/scriptc-bench.mjs` + `scripts/lib/scriptc.mjs`: builds and runs native binaries
  directly on the host with `mion compile --emit-mode ts --fixed-tuples` and `scriptc build` (no `tsrt-website`
  container image rebuild needed; compiles natively for `amd64` and `arm64`).
- Covers `validate`, `getValidationErrors`, and `parse` (`clone` strategy only: `mion (scriptc · parse · clone)`).
- Cases hitting `scriptc` 0.5.1 limits (`Temporal`, `URL`, `Symbol`, `NATIVE.map_string_number`,
  `NATIVE.promise_string`, `NATIVE.awaited_promise`, `CIRCULAR_REFS.*`, `TUPLE.full_mion_tuple`,
  `TUPLE.tuple_multiple_trailing_optionals`, `UNION.circular_union`, `OBJECT.rpc_error_class`) are recorded as
  `not-supported` with reasons so slowest-participant fairness applies.
- Merged results land at `container/benchmarks/results/mion-scriptc.json` and
  `container/benchmarks/results/parse/mion-scriptc-parse-clone.json`, wired into `container/benchmarks/aggregate.mjs`,
  `scripts/website/bench-data/bench.mjs`, `scripts/website/bench-data/columns.mjs`,
  `scripts/website/bench-data/gen-docs.mjs`, and `scripts/website/bench-data/pr-report.mjs` (excluding
  `mion (scriptc)` from `machineDrift`).

### 2. High-CPU measurement & CI wiring
- `scripts/ci/lanes.mjs`: added `mion-scriptc` to `LANES.bench.items` so `pr-heavy.yml` (`bench` label) runs
  `pnpm miondevx bench --quick --only mion-scriptc` and `pnpm miondevx bench parse --quick --only mion-scriptc`.
- `.github/workflows/pr-bench-report.yml`: added `pnpm miondevx bench parse` and uploaded `results/parse/*.json`,
  `bench-data/parse`, `bench-data/scriptc`, and `bench-data/scriptc-parse`.

### 3. Website benchmark pages
- Website benchmark pages render data-driven charts (`:runtypes-bench-bars`) from `bench-data/` regenerated on
  deploy (`website-deploy.yml`) and measured on PRs (`pr-bench-report.yml`).
- Updated `01.is-valid.md`, `03.get-errors.md`, and `06.parse.md` to explain the `mion (scriptc)` series.
- Added `container/website/content/03.benchmarks/03.runtypes/08.scriptc.md` (`Native with scriptc`, comparing
  `mion (scriptc)` vs `mion (node)` via `bench="scriptc"` and `bench="scriptc-parse"`; `.navigation.yml` auto-discovers
  it with no edit needed).
- Updated `docs/WEBSITE-DOCGEN.md`.

## Out of scope

- `prepareForJson` and `restoreFromJson` (`05.json-round-trip.md`) benchmarks.
- RPC router native benchmarks.

## Done when

- `scriptc` native lanes for `validate`, `getValidationErrors`, and `parse` (clone) run in `container/benchmarks/`,
  `scripts/ci/lanes.mjs`, and `.github/workflows/pr-bench-report.yml`.
- `01.is-valid.md`, `03.get-errors.md`, `06.parse.md`, and `08.scriptc.md` wire the `mion (scriptc)` and
  `scriptc` / `scriptc-parse` datasets from `gen-docs.mjs`.
- Contract tests, `bench` + `website` + `bench-report` CI lanes, lint, format, and `docs(simplify):` +
  `chore(comments):` passes are green.
