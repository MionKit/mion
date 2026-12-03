---
type: chore
spec: guidelines
status: blocked
created: 2026-12-03
---

# Full wire round trip over every suite type, through a real handler on every platform

**Needs first:** the generated static router and the native platform binary work, merged.

## Intent

The wire types and the static functions are tested by a hand-picked table (one row per wire rule) plus
random-type fuzzing. Most types in `packages/run-types/test/suites/` (serialization, format-serialization,
validation, …) never go through the wire. The static test run leaves `test/suites` out entirely: every suite
reaches its functions through a harness wrapper's marker slot, which a static build refuses.

Goal: one end to end suite that sends every suite type through a real mion handler, as a parameter and as a
return value, and checks the round trip. The suite is compiled like a real app and run as a real server on every
platform mion supports (each `packages/platform-*` adapter and the native scriptc binary), not on one alone.
scriptc will not support every type for a while: there the run reports, per type, what works and what doesn't.

## Direction

- Reuse the existing suites as the single list of types and samples. Never copy them into a second list.
  The implementer picks how to get each entry's type and samples out (the type lives only in the generic
  argument of the entry's function thunks, the samples in `getTestData`): e.g. a generator that reads the suite
  modules and writes a router file with one route per entry.
- Each route takes the type as a parameter and returns it. The test calls it through the client with every sample:
  - the value comes back equal (the suites' own equality helpers);
  - each bad sample the suite has is refused with the validation error.
- Format types (number, bigint, string formats …) are in. A format may have no typed wire form, but its value
  must still survive the trip.
- Every platform: the same generated app is built with the normal mion build for each adapter and run as a real
  server (or the adapter's local runtime where it has no plain server), in every build mode the router supports
  (dynamic and static). A type a static build refuses is listed with its refusal code, not silently skipped.
- scriptc: opt-in, as the other scriptc tests. Builds the same app natively, runs the same samples, writes a
  per-type table: passes, refused at build (code), wrong value, slow parse path. Not a gate while scriptc lacks
  types; the table is the output. The other platforms are a gate.
- The implementer plans the details: where the generated file lives, which package hosts the suite (the router
  fuzz package already hosts router-level suites), how platforms share one runner, how the table is stored.

## Docs

None, because this adds tests only; no user-visible behavior changes.

## Done when

- Every entry of the serialization, format-serialization and validation suites goes through a handler, as a param
  and a return value, built and run on every platform adapter, in every build mode; failures fail the test.
- A static-refused type shows its refusal code in the output; nothing is dropped without a reason.
- The scriptc run (opt-in) builds the same app, runs it, and writes a per-type pass/fail table.
- `pnpm test`, `pnpm run lint` green.
- The simplify-comments pass ran on every touched source file, committed on its own.
