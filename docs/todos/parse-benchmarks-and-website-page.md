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
