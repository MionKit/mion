---
type: fix
spec: guidelines
status: ready
created: 2026-12-13
---

# scriptc suites: one batched binary segfaults on a local host, passes in CI

## Intent

`pnpm miondevx core scriptc-suites` fails locally on `main` too (seen at 1cf4148, linux x64, clang 18.1.3):

```
scriptc-suites: binary exited 1 for features/circular, features/cloneDecodeInsideMapSet, features/cloneRestoreShapes,
features/compactWireForm, features/compiledFnDataWire
```

Run by hand, the batch binary dies with a segmentation fault (exit 139) in the first `cloneRestoreShapes` test
(`static form: a pattern index signature keeps a non-matching key`), inside the test harness's `toStrictEqual`:

```
#0 sc_td_16977501583408 ()
#1 scr_dyn_typed_ref_materialize ()
#2 scr_dyn_ref_typeof_is ()
#3 sc_bf__x25_m2546815085_isAsymmetricMatcher ()
#4 sc_bf__x25_m2546815085_matchesAsymmetric.i32 ()
#5 sc_bf__x25_m2546815085_isDeepEqual_nativeNumber ()
```

The same suite passes alone (`--no-batch --suite features/cloneRestoreShapes`: 6 passed, 4 no-run) and passes in
CI, whose shards batch the suites differently. The runner reports exit 1 with an empty stderr, which hides the
segfault.

## Direction

- Find which other suite in the batch changes the outcome (bisect the five-suite `--suite` list).
- Reduce it to a standalone scriptc repro; if it is a scriptc bug, add it to
  `ts-go-runtypes/pkg/target/scriptc_workarounds.json` with a repro under `pkg/target/testdata/scriptc-bugs/`.
- Make `scripts/core/scriptc-suites.mjs` print the signal when a binary is killed by one, not just `exited 1`.

## Done when

- The full local `pnpm miondevx core scriptc-suites` passes on a host like the one above, or the crash has a
  scriptc workaround entry and the runner names the signal.
