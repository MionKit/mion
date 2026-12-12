---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# Typed emit: fix the type errors the long typed-emit soak finds

## Why

`MION_FUZZ_TYPEDEMIT_SOAK_MS=600000 pnpm miondevx core fuzz typedemit` (entry seed 3264864230, 526 types) fails
with 56 violations on `main` (1d2e3eb). The 30-round lane in CI passes, so nobody sees them. Typed modules that fail
`tsc` strictest break `emitMode: 'ts'` users and keep scriptc off its static tier. Replay of the 11 failing type
seeds gave the same 56 on `main` and on the typed dep lookups branch: none come from that change.

## What fails (family, error, sample)

1. `prs` / `prst` / `pruk` decoders: `Type 'number' is not assignable to type 'number & T_x & T_y'` (seeds
   2147590778, 2182446945, 3653558009, 3997574374). A primitive intersected with object members: the typed
   construct `const r0: T_<id> = {...}` gets a plain decoded primitive. Decoded value needs the branded type.
2. `prst` decoder: `TS6133 'el0' is declared but its value is never read` (seeds 2182446945, 4266849256). A tuple
   member read into a const that a later branch never uses.
3. `rjs`: `TS18046 'v' is of type 'unknown'` inside a context fn `function(v: unknown){ ... v.p1 ...}`
   (seeds 2273936998, 2682728202). Context fn param typed `unknown` for a read that needs a narrowed type.
4. `pjs`: `TS18048 'v.m1_1' is possibly 'undefined'` (seed 2822485226) and `TS2532 Object is possibly 'undefined'`
   on `v[0].p0` (seed 3927834291). A context fn reads an optional member without the guard the caller already did.
5. `ruk`: `Type 'any[]' is not assignable to type 'T_<id>'` (seed 2617989465).
6. `pjs` strip parity (TE1, seed 816231472): the ts emit wraps `(v[k0]).kind` where `both` emits `v[k0].kind`, so
   the stripped module differs from the `both` twin.
7. Clone decoder typed literal: `TS2339 Property 'm0_0' does not exist on type 'object'` (seed 1346312334). The
   object guard narrows `el0` to `object`, then `const r0: T_<id> = {m0_0:el0.m0_0}` reads it.
8. Hoisted ctx fn: `TS18046 'el0' is of type 'unknown'` (seed 811108967), the class 3 error on an outer local passed
   in as `el0: unknown`.

A later 10 minute soak at the same entry seed (941 types) found classes 7 and 8; both fail the same on `main`.

## Replay

Every seed comes from the same soak run. Whole run (about 11 min):

```bash
MION_FUZZ_SEED=0xc299dfe6 MION_FUZZ_TYPEDEMIT_SOAK_MS=600000 pnpm miondevx core fuzz typedemit
```

The lane has no switch for one type seed. One seed alone: copy `test/fuzz/type/typedEmitFuzz.ts` next to it, replace
the `runFuzzLoop(...)` call in `runTypedEmitFuzz` with `await fuzzOneType(both, typed, <seed>, gen, runDir,
violations, counts)`, call it from a throwaway `*.integration.test.ts`, and run it:

```bash
cd packages/run-types && pnpm exec vitest run test/fuzz/type/<throwaway>.integration.test.ts
```

| Class | Seeds to put in `<seed>` |
| ----- | ------------------------ |
| 1 | 2147590778, 2182446945, 3653558009, 3997574374 |
| 2 | 2182446945, 4266849256 |
| 3 | 2273936998, 2682728202 |
| 4 | 2822485226, 3927834291 |
| 5 | 2617989465 |
| 6 | 816231472 |
| 7 | 1346312334 |
| 8 | 811108967 |

Each one-seed run takes about 15 s. A first step worth taking: give the lane a one-type-seed replay switch so this
needs no copy.

## Direction

- Class 3 may overlap with the typed-inner and wrong-shape JSON todos (they change how `rjs` reaches nested
  values). Check those first: fix class 3 there if it fits, or after they land.

- Replay each seed alone (the lane's `fuzzOneType` over one seed), fix in the Go emitter, add a Go render test
  per class with the smallest type that shows it.
- Raise the CI lane or add the 11 seeds as fixed replay seeds so they stay fixed.
- Done = the 10 minute soak at the same entry seed reports 0 violations.

## Plan: fix every class, pin it (approved 2026-12-12)

Replay on `main` (7dcfa51): classes 1, 3, 4, 6, 7, 8 still fail; classes 2 and 5 no longer reproduce at their seeds
(seed 2617989465 now shows class 4).

- Class 1: a branded primitive member in a typed object literal gets a TS-only `as T_<member>` cast.
- Classes 3, 7, 8: a hoisted helper's params follow the root's own typing: a loose root (`v: any`) gives `any`, never
  `unknown`.
- Class 4: the helper stays typed: a TS-only `!` on the guarded accessor, or the narrowed member type. Never `any`.
- Class 6: oracle fix. The stripped `v[k0 as …]!` keeps blanks inside the brackets; the cast-paren regex in
  `packages/devtools/test/helpers/typedEmit.ts` allows them.
- Lane: `runTypedEmitFuzz({typeSeeds})` + `MION_FUZZ_TYPEDEMIT_TYPE_SEEDS` replay one type seed; the CI lane replays
  the failing seeds as fixed regression seeds, at about the same run time.
- Tests: a Go render test per class, an oracle unit test, a lane test for `typeSeeds`.
- Done = the 10 minute soak at entry seed 0xc299dfe6 reports 0 violations on both targets.
