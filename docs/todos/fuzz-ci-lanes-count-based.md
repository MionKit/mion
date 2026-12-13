---
type: fix
spec: guidelines
status: ready
created: 2026-12-13
---

# Fuzz: PR and main lanes run a fixed count, time budgets only for soaks

## Intent

CI results must not depend on runner speed. Today 12 JS fuzz lanes (value, types, cloning, nondata, roundtrip,
elision, jsonsize, typedemit, secjson, secformat, secgen, sechttp) run on a wall clock in the `--quick` tier
(`MION_FUZZ_*_SOAK_MS=10000` in `scripts/miondevx.mjs`, run by the `js fuzz time-boxed` job in
`.github/workflows/ci.yml`). Some assert coverage afterwards (typedemit: `roundTrips > 0`), so the same seed can pass
or fail by timing alone; main went red that way at 9f000ed (fixed by pinning a seed in #778).

## Decisions (owner, 2026-12-13)

- Every `--quick` (PR and main) fuzz lane is count-based: a fixed number of generated cases per entry seed, like the
  lanes that already use `MION_FUZZ_ITER` (convert, convertcli, apiids, apitypes, drizzletypes). Same seed + same
  count → same result on every run.
- Pick each count so the lane takes about as long as its 10 s box does today on a CI runner; list the counts.
- Wall-clock budgets stay only for opt-in soaks (`--soak`, the scheduled soak workflows). Soaks assert no coverage
  minimum that depends on how much fit in the time.
- Coverage asserts (anti-vacuity) stay and become deterministic.

## Direction

- One knob per lane for the quick tier (an iteration count), read by each fuzz entry; keep the soak env vars.
- Update the FUZZ registry, the `fuzz-lane-contracts.test.ts` pins, the ci.yml comments ("time-boxed" job name and
  the contention note, which no longer applies to the quick tier), and the fuzzing docs/AGENTS.md notes.
- The quick lanes may then share a runner again if that is faster; decide by measured CI time.

## Done when

- No `--quick` lane reads a wall-clock budget; each runs a fixed count; CI green twice in a row on the same commit with
  identical fuzz reports.
- Soaks unchanged in behaviour.
- simplify-docs and simplify-comments passes, each its own commit.
