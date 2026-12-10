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
