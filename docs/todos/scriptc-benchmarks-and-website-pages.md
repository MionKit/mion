---
type: feature
spec: guidelines
status: blocked
created: 2026-12-08
---

# `scriptc` native benchmarks and website benchmark pages

## Intent

Measure RunTypes compiled to native binaries with `scriptc` against the existing Node/JS competitors across
`validate`, `getValidationErrors`, and `parse` / `jsonParse`, and publish those results on the website benchmark
pages. All publishable runs must execute on the high-CPU CI benchmark runner rather than small dev VMs.

## Why

- Native compilation with `scriptc` (typed output + typed `JSON.parse(s) as W_<id>` + single-pass typed object
  cloning) is a headline RunTypes capability, and readers need real apples-to-apples numbers alongside Node results.
- Small dev VMs produce noisy, non-comparable numbers. The repo already has a dedicated high-CPU benchmark workflow
  (`.github/workflows/pr-bench-report.yml`, triggered via the `bench-report` PR label on the `linux-arm64` runner)
  that measures against the live site and posts a PR report.

## Direction

### 1. Benchmark lanes in `container/benchmarks/`
- Add a `scriptc` native competitor lane in `container/benchmarks/` covering three suites:
  1. `validate` (`is-valid`)
  2. `getValidationErrors` (`get-errors`)
  3. `parse` / `jsonParse` (`parse`)
- **Skip for now:** `prepareForJson` and `restoreFromJson` (`05.json-round-trip.md`) are intentionally out of scope
  here and will be added later.
- Build the `scriptc` benchmark binaries with `mion compile --emit-mode ts` (plus `--fixed-tuples` where needed) and
  `scriptc build`, using the same payloads, schemas, and timing/iteration methodology as the existing Node lanes so
  numbers are directly comparable.
- Wire the new `scriptc` lane into `container/benchmarks/aggregate.mjs` and the benchmark runner scripts so it runs
  cleanly inside the benchmark container and CI.

### 2. High-CPU measurement workflow
- Use `.github/workflows/pr-bench-report.yml` (the `bench-report` PR label on the `linux-arm64` high-CPU runner) to
  run and capture the publishable benchmark numbers (and any temporary measurement runs needed while tuning).
- Ensure `pr-bench-report.yml` and `scripts/ci/lanes.mjs` include the new `scriptc` benchmark lane and that the
  `bench` + `website` CI labels run cleanly on the PR.

### 3. Website benchmark pages
- Add the `scriptc` native series to the existing RunTypes benchmark pages:
  - `container/website/content/03.benchmarks/03.runtypes/01.is-valid.md`
  - `container/website/content/03.benchmarks/03.runtypes/03.get-errors.md`
  - `container/website/content/03.benchmarks/03.runtypes/06.parse.md`
- Add a dedicated `scriptc` native benchmark page under `container/website/content/03.benchmarks/03.runtypes/`
  (and update `.navigation.yml`) summarizing the native vs Node speedup across `validate`, `getValidationErrors`, and
  `parse`, plus how the native binaries were compiled.
- Follow `container/website/AGENTS.md` and `.agents/docs/website-writing.md`; run `docs-simplifier` and
  `comments-simplifier` subagents, each committed on its own.

## Blocked on

- Native `scriptc` support for `parse`, format, and remaining RunTypes suites landing on `main`.

## Out of scope

- `prepareForJson` and `restoreFromJson` (`05.json-round-trip.md`) benchmarks.
- RPC router native benchmarks.

## Done when

- `scriptc` native lanes for `validate`, `getValidationErrors`, and `parse` run in `container/benchmarks/` and in
  `.github/workflows/pr-bench-report.yml`.
- Publishable numbers from the high-CPU `bench-report` workflow are recorded on `01.is-valid.md`, `03.get-errors.md`,
  `06.parse.md`, and the new `scriptc` benchmark page.
- `bench` and `website` CI lanes, lint, and format checks are green, and simplify passes are committed.
