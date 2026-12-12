---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# scriptc: static checkUnknowns validators

## Intent

Under `mion compile --target scriptc`, a typed-input validator with `checkUnknowns` still compiles to scriptc's
dynamic tier, though every pure function it calls is now fetched typed. The cause is the key-count fast path:
`(v.constructor === Object ? cntEK(v) === N : !(hUKFA(v, k_<id>)))` (`emitStrictKeyCount` / `emitPlainObject`,
`ts-go-runtypes/pkg/cachegen/typefunctions/unknownkeys_shared.go`). scriptc 0.5.1 compares a constructor
dynamically (`dynScalarEq`), whatever the casts; `Object.getPrototypeOf(v) === Object.prototype` is dynamic too
(`dyn.isPlainObject`). In `features/scriptcStrictFastPath` this is the validator `UE7N_kbemFu8` (`PlainUser`), one of
the suite's pinned SC6107 findings (`STRICT_SCRIPTC_SUITES`, `scripts/core/scriptc-suites.mjs`).

## Direction

The implementer plans the details. Evidence so far, from a hand-edited strict-suite output:

- Dropping the fast path under the scriptc target (`ctx.Scriptc()`, which already drops the class-serializer branch
  and is part of the disk fingerprint), so the check is the scan `!(hUKFA(v, k_<id>))` alone: SC6107 29 -> 26 on the
  strict suite (validate, parse and validation-error paths), but SC6101 2 -> 3 (a newly reported `CircularReferenceError`
  property read in a loop, in `JzPz_Gv78AAF`), and the native validator then always runs the for-in scan.
- Measure the native cost of always scanning (`container/benchmarks` scriptc lanes) before picking that route.
- Other routes: a static plain-object test scriptc accepts, or an upstream scriptc report asking for a static
  `x.constructor === Object` compare (both sides are known objects). A minimal repro:
  `function f(v: {a: number}): boolean { return v.constructor === Object; }` lists `dynScalarEq` under
  `scriptc coverage --explain-dynamic`.
- `countFastPathN` gates both `validate_strict.go` and `unknownkeys_errors.go`: change both together.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop or
update the `checkUnknowns` line.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A typed-input `checkUnknowns` validator compiles statically under `target: 'scriptc'`, or the upstream limit is
  reported and recorded.
- The strict suite pins drop accordingly and no other pin rises without a stated reason.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: drop the count fast path under scriptc (approved 2026-12-12)

- Evidence on `features/scriptcStrictFastPath` (hand-edited strict output): scan only, without `cntEK`, takes SC6107
  11 -> 6 with no SC6101. Native, a PlainUser-shaped validator: fast path 1.8 M ops/s, scan only 8.9 M ops/s.
  In Node the fast path stays about 2x faster, so only the scriptc target changes.
- No static plain-object test exists in scriptc 0.5.1 on a typed value: `v.constructor === Object` (dynScalarEq),
  `Object.getPrototypeOf(v)` (dyn.isPlainObject), `Object.keys(v)` (dyn.objKeyStrings). No scriptc fork work.
- `countFastPathN` answers false under `ctx.Scriptc()`, one gate for `validate_strict.go` and `unknownkeys_errors.go`.
- Tests: resolver tests under the scriptc target, both marker shapes, for validate and validation errors.
- Pins: lower every strict pin that drops; any rise stops for the owner.
- Docs: Compiler Limits drops the `checkUnknowns` line, gains the constructor-compare gotcha.
- Shipped as planned. The full strict pass lowered only `scriptcStrictFastPath` (SC6107 11 -> 6), no pin rose.
  Its native run surfaced an unrelated failure (a root `undefined` decoder), filed as its own todo in this PR.
