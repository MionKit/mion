---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-15
---

# scriptc: type the entry walker and the native runner so no class method is dynamic

## Intent

In a scriptc strict build of a real program, every class method call is still dynamic, `MockRandom` included.
The computed writes that caused it are gone (class rebuild, entry relations, mock walkers): the kept strict build
of `features/scriptcStrictClassSerializer` plus one `MockRandom` call went from 262 to 261 dynamic
functions, but `MockRandom` stays dynamic. What is left is untyped code that reads the cache entries, and the test
harness.

## Evidence (bisect, scriptc 0.5.1, `scriptc coverage --explain-dynamic`)

- `MockRandom` alone: 2 dynamic functions, its methods static.
- Plus the native runner's `describe` / `it` / `expect` (`packages/run-types/test/util/nativeRunner.ts`): every
  `MockRandom` method dynamic (115).
- Plus one `registerPureFnFactory` call (`src/runtypes/pureFn.ts:93`), which reaches `initFromTuple`
  (`src/runtypes/entryTuple.ts:573`): dynamic (104).
- In `initFromTuple`, dropping `collectClosure` (`entryTuple.ts:578`, body at `:634`) and `wireBundleRelations`
  (`:581`, body at `:590`) together makes it clean (59, `MockRandom` 1). Either alone is not enough.
- Inside `wireBundleRelations`, the read `const relRow = rels[i];` (`:601`) over `bundleRels(bundle)` keeps it
  dynamic: with `collectClosure` dropped, removing that loop gives 64, `MockRandom` 1.
- Small probes of the same read shapes alone are clean, so the trigger is not yet isolated.
- The `tupleToRecord` write (`entryTuple.ts:357`) carries a `scriptc-allow SC6107` mark that names no scriptc bug:
  scriptc reports its shared untyped-object helpers (`dyn.class.bagSet`, `bagGet`, `keys`) at the first write that
  uses them. Without the mark, `features/scriptcStrictClassSerializer` counts 7 dynamic functions against its pin of
  6; `Object.fromEntries` in its place gives 19.

## Direction

- Type the entry walker: `initFromTuple`, `collectClosure`, `wireBundleRelations` and the helpers they call read
  `unknown` entries (`bundleRows`, `bundleRels`, `relAt`, `recordOf`, `tupleToRecord`). Give them typed tuple shapes.
  This overlaps the open work that gives generated functions and pure functions one entry layout: typing the entry
  shapes is easier once both kinds share it, so do this after it or together with it.
- Type the native runner's `describe` / `it` / `expect` (`test/util/nativeRunner.ts`), test only.
- Keep shrinking the bisect toward a minimal repro. If it is a scriptc bug, add a registry entry and a repro in
  `ts-go-runtypes/pkg/target/scriptc_workarounds.json` + `testdata/scriptc-bugs/`, and file it upstream.
- Drop each `scriptc-allow SC6107` mark the typing makes unneeded (the `tupleToRecord` line mark holds scriptc's
  shared untyped-object helpers); lower the strict pins to match.

## Done when

- The kept strict build of a suite that calls a run-types factory and a `MockRandom` method lists no `MockRandom`
  function as dynamic; no strict pin rises.
- The `tupleToRecord` mark in `entryTuple.ts` and the `dyn.class` bag helpers are gone.
- Node behaviour unchanged (existing suites green).
