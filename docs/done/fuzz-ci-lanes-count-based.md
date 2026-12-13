---
type: fix
spec: guidelines
status: done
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

## Plan: count-based quick tier (approved 2026-12-13)

- Per-lane quick knob `MION_FUZZ_<X>_ROUNDS`, named after each lane's soak var (value: `MION_FUZZ_VALUE_ROUNDS`).
  Soak vars stay.
- `laneBudget(roundsVar, soakVar)` in `test/fuzz/core/soakBudget.ts` → `{rounds}` | `{durationMs}` | none; both set
  throws. Count mode's vitest timeout is a hang guard only.
- The `runXForDuration` runners become `runXBudgeted(budget, …)`: a count run is the first N rounds of a soak on the
  same seed. typedemit wires the same knob into its `iterations`.
- Count runs skip the clock-based pathology tripwire; coverage asserts stay.
- `miondevx`: quick blocks set the ROUNDS vars; only a `--soak` multi-lane run goes sequential.
- ci.yml: `js-fuzz-timeboxed` → `js-fuzz-lanes` ("js fuzz lanes"), lanes.mjs item `timeboxed` → `lanes`.
- Counts from the median of 4 CI runs of the 10 s boxes.

## What shipped

- Quick counts (median of 4 CI runs of the 10 s boxes, in rounds): value 3000, cloning 1430, types 80, nondata 80,
  roundtrip 100, elision 60, jsonsize 90, typedemit 8 (timed locally: CI logs no round count), secjson 95,
  secformat 105, secgen 80, sechttp 90000.
- Two local runs of all 12 lanes at `--quick` gave identical reports (~230 s wall in parallel).
- Resolver compiles: a soak keeps its 10 s limit; a count run gets a 240 s hang guard that throws with the seed.
  Before, secjson and secgen silently skipped a type whose compile passed 10 s, so coverage hung on runner speed.
- CI keeps the quick lanes one file at a time (`--no-file-parallelism`) so one lane's load never slows another's. `miondevx` itself only forces sequential runs
  for wall-clock budgets (`scripts/lib/fuzz-schedule.mjs`).
- A set `*_ROUNDS` or `*_SOAK_MS` that is not a positive integer throws instead of silently skipping the lane.
- typedemit's soak keeps `roundTrips > 0` / `wrongShapes > 0`: its pinned seeds alone give 40 / 40 (plain) and
  5 / 5 (scriptc), so the asserts never depend on how much fit in the time.
- `scripts/core/test-skip.mjs` still never caches a fuzz integration file: the budget env vars are invisible to its key.
- Every new knob is in the env registry (`scripts/lib/env.mjs`) and `.env.sample`.
- CI: `js fuzz lanes` green twice on the same commit (f956131) with identical reports for all 12 lanes, which also
  match the two local runs. The job takes about 5 min (one file at a time).
- The time oracles (SJ-TIME, SF-TIME, SF-PATTERN-TIME, SH-TIME) and the nondata mock-speed smoke assert stay in
  the quick tier on purpose: owner decision, fuzz is the accepted exception for timing checks.
