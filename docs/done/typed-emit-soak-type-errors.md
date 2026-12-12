---
type: fix
spec: guidelines
status: done
created: 2026-12-11
updated: 2026-12-12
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

Every seed comes from the same soak run. Whole run (about 22 min, both targets):

```bash
MION_FUZZ_SEED=0xc299dfe6 MION_FUZZ_TYPEDEMIT_SOAK_MS=600000 pnpm miondevx core fuzz typedemit
```

One or more type seeds alone (about 15 s each):

```bash
MION_FUZZ_TYPEDEMIT_TYPE_SEEDS=2147590778,816231472 pnpm miondevx core fuzz typedemit
```

| Class | Type seeds |
| ----- | ---------- |
| 1 | 2147590778, 2182446945, 3653558009, 3997574374 |
| 2 | 2182446945, 4266849256 |
| 3 | 2273936998, 2682728202 |
| 4 | 2822485226, 3927834291 |
| 5 | 2617989465 |
| 6 | 816231472 |
| 7 | 1346312334 |
| 8 | 811108967 |

## Direction

- Class 3 may overlap with the typed-inner and wrong-shape JSON todos (they change how `rjs` reaches nested
  values). Check those first: fix class 3 there if it fits, or after they land.

- Replay each seed alone (the lane's `fuzzOneType` over one seed), fix in the Go emitter, add a Go render test
  per class with the smallest type that shows it.
- Raise the CI lane or add the 11 seeds as fixed replay seeds so they stay fixed.
- Done = the 10 minute soak at the same entry seed reports 0 violations.

## What shipped

Replay on `main` (7dcfa51): classes 1, 3, 4, 6, 7, 8 still failed; classes 2 and 5 no longer reproduced at their
seeds (seed 2617989465 showed class 4).

- Class 1: a branded primitive member in a typed object literal gets a TS-only `as T_<member>` cast.
- Classes 3, 7, 8: `StripWireTypeRef` missed anonymous hoisted helpers (`const ctxFn0 = function(...)`) and every
  wire param after the first, so they became `unknown`. They now follow the loose root: `any`.
- Class 4: the helper stays typed. The optional member's accessor gets a TS-only `!`.
- Class 6: oracle fix. The stripped `v[k0 as …]!` leaves blanks inside the brackets; the TE1 cast-paren regex allows
  them.
- Lane: `MION_FUZZ_TYPEDEMIT_TYPE_SEEDS` (`runTypedEmitFuzz({typeSeeds})`) replays chosen type seeds. Each target's
  test runs one pinned seed per class first, inside its time box; random types keep at least a quarter of it. The
  quick lane went from 15.8 s to 20.7 s of tests.

The 10 minute soak then found more, all fixed here:

- Clone wire type: `Record<string, Uint8Array>` printed as `{}`, so scriptc refused `v[k0]` (TS7053). Only symbol
  keys and function values drop an index signature now.
- `ruk` copy: a tuple with a `never` member or a rest spread is cast to its `T_<id>` (TS2322).
- TE5 error paths: parse and JSON decode errors skipped the `[1]` of every in-place unwrap (`const sub0 = p0[0];
  p0 = p0[1];`, `obj.f0 = sw0[1]`), on a local, the root argument, an element or a deep member, nested ones
  included, and printed a key holding `\n` as `n`. Plain JS changes only in those path strings.
- TE5 oracle: an error path holding a line break now parses.

Done: the 10 minute soak at entry seed 0xc299dfe6 reported 0 violations on both targets (plain 276 and scriptc 39
before).

Still loose on purpose: `rjs` / `prs` roots whose wire type cannot print (e.g. `Set<SharedArrayBuffer>`) keep
`v: any`, and their helpers follow with `any`.
