---
type: chore
spec: guidelines
status: ready
created: 2026-12-09
---

# `scriptc` benchmarks: typed inputs for `validate` and JSON round-trip lane

## Intent

Make the `scriptc` benchmark suite accurately measure real-world `scriptc` performance instead of penalizing
`scriptc` with untyped dynamic `any`/`unknown` inputs:

1. Construct valid payloads in `container/benchmarks/scriptc/` with their concrete TypeScript types
   (`const valid: MyType = ...`) so `validate` and `getValidationErrors` measure native struct validation (for
   example checking format constraints and runtime invariants on typed structs) rather than dynamic `any` objects.
2. Add `scriptc` to the existing **JSON round-trip** benchmark suite (`05.json-round-trip.md`: encode/stringify +
   decode/parse on JSON strings), where `scriptc`'s typed `JSON.stringify(w)` and `JSON.parse(s) as W_<id>` fast
   paths run end to end.

## Why

- In `scriptc 0.5.1`, an object built as untyped `any`/`unknown` lives on a slow dynamic heap representation
  (property reads and `JSON.stringify` are 3x to 5x slower than a typed struct). Passing dynamic `any` objects into
  `validate` makes `scriptc` look artificially slow (~2M/s vs V8's inline-cached 68M/s) even though real `scriptc`
  code holds typed structs.
- `05.json-round-trip.md` was intentionally skipped in the first `scriptc` benchmark PR; adding `scriptc` there
  measures the full JSON-string round-trip (`prepare`/`stringify` and `parse`/`restore`) where `scriptc` shines.

## Direction

- Inspect `container/benchmarks/scriptc/harness.ts` and `scripts/website/bench-data/scriptc-bench.mjs`.
- For `validate` and `getValidationErrors` valid payloads in the `scriptc` benchmark harness: type each valid input
  variable with its declared case type so `scriptc` allocates a native struct before calling `validate(valid)`
  (while invalid payloads stay `unknown` since they intentionally violate the type).
- Add `mion (scriptc)` (`clone` strategy) to the JSON round-trip benchmark suite (`container/benchmarks/` +
  `scripts/website/bench-data/` + `05.json-round-trip.md` + `08.scriptc.md`).
- Re-measure publishable numbers via `.github/workflows/pr-bench-report.yml` (`bench-report` label on the 8-vCPU
  Blacksmith arm64 runner).
- Keep fairness contracts (`packages/devtools/test/scriptc-bench-contracts.test.ts` and `bench-fairness.test.ts`)
  green and update `05.json-round-trip.md` + `08.scriptc.md`.

## Out of scope

- Changing `validate` or JSON codec runtime semantics.
- Benchmarking `mutate` strategy in `scriptc`.

## Done when

- Valid `scriptc` `validate` / `getValidationErrors` benchmark inputs are typed structs (not dynamic `any` objects).
- `scriptc` is included in the JSON round-trip benchmark suite and shown on `05.json-round-trip.md` and
  `08.scriptc.md`.
- `bench` and `website` CI lanes, contract tests, lint, format, and `docs-simplifier` / `comments-simplifier` passes
  are green.

## Plan: Typed inputs and JSON round-trip lane (approved 2026-12-10)

1. **Typed validation inputs**:
   - In `scripts/website/bench-data/scriptc-bench.mjs`, replace the blanket `getSamples: (): {valid: unknown[]; invalid: unknown[]} =>` rewrite with an AST transform that annotates only `invalid` as `unknown[]`, keeping `valid` strongly typed with concrete struct types.
   - In `container/benchmarks/scriptc/harness.ts`, make `runValidationCase` and `measureValidationMetric` generic over the valid sample element type so `valid` stays typed up to the validator call while `invalid` and interleaved `mixed` stay `unknown[]`.
2. **JSON round-trip (`serialization`) lane for `scriptc` (`clone` only)**:
   - In `container/benchmarks/scriptc/harness.ts`, add `runSerializationCase` (surviving-sample probe, UTF-8 byte length, timed encode and pre-encoded decode ops/sec, `--no-timing`, `@@scriptc-bench` output).
   - In `scripts/website/bench-data/scriptc-bench.mjs`, add `buildScriptcSerialization` / `runScriptcSerialization` and CLI commands `build-serialization` / `run-serialization`, staging `packages/run-types/test/suites/serialization/`, stripping `factoryThrows` and `scriptc.skip` cases, compiling with `mion compile --emit-mode ts --fixed-tuples` + `scriptc build`, and writing `container/benchmarks/results/serialization/mion-scriptc-clone.json`.
   - In `scripts/website/bench-data/columns.mjs`, add `'scriptc (clone)'` first in `BENCH_COLUMNS.serialization` and add `'scriptc-serialization': SCRIPTC_COLUMNS`.
   - In `scripts/website/bench-data/gen-docs.mjs`, merge `mion-scriptc-clone.json` into `public/bench-data/serialization/` and emit `public/bench-data/scriptc-serialization/` (`mion (scriptc)` vs `mion (node)`).
   - Wire into `scripts/website/bench-data/bench.mjs` (`cmdSerialization`, `cmdBuild`), `.github/workflows/pr-heavy.yml` (`mion-scriptc` bench item), and `.github/workflows/pr-bench-report.yml`.
3. **Tests and docs**:
   - Update `packages/devtools/test/scriptc-bench-contracts.test.ts` and `packages/devtools/test/repo-contracts.test.ts`.
   - Update `container/website/content/03.benchmarks/03.runtypes/05.json-round-trip.md` and `08.scriptc.md`.

