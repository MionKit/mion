---
type: fix
spec: guidelines
status: done
created: 2026-12-12
---

# scriptc: typed wire type of a root undefined

## Intent

Under `mion compile --target scriptc`, `createJsonDecoderFn<undefined>()` and `createJsonDecoderFn(undefined)` type
the parsed wire as `undefined` (`W_RKq6VvI = T_RKq6VvI = undefined`), while the wire is `[null]`. scriptc checks the
decoder's `v as W_RKq6VvI` natively, throws a `TypeError`, and the decoder reports
`rt-parse-validation-error: expected null at $, got array`. Node never checks the cast, so Vitest passes.

## Where things stand

- Failing case: `undefined and no-data union properties decode on static <T>() and reflection (val) forms` in
  `packages/run-types/test/features/scriptcStrictFastPath.test.ts`. Built without `--strict` from the
  `--target scriptc` output and run natively: 23 of 24 pass, this one fails, on `main` too.
- It came from the typed-inner PR (#753), which folded `features/wireRoundTrip` into `scriptcStrictFastPath`.
  The old file ran in the main native lane; the case now never runs natively under `--target scriptc`:
  strict suites only build (`STRICT_SCRIPTC_SUITES` in `scripts/core/scriptc-suites.mjs`), and a strict build that
  fails within its pin skips the run. Coverage was lost there.
- The typed wire types live in `ts-go-runtypes/pkg/cachegen/typefunctions/json_wire_type.go` and `typed_wire.go`.

## Direction

- Give a root `undefined` / `void` the `[null]` wire type, or skip the conversion when the restore ignores its input.
- Run the strict suites' binaries: the smallest version is a non-strict native run of the same `--target scriptc`
  output in `scripts/core/scriptc-suites.mjs`. It must agree with the todo that makes strict the default; if that one
  landed first, use its lane instead.

## Done when

- The case passes in a native binary built from `--target scriptc` output.
- Strict suites' binaries run in CI, so a native failure there no longer hides behind the strict pin.

## Plan: root undefined restore + strict-lane runs (approved 2026-12-12)

- Cause: under scriptc the plain restore entry of a root `undefined` / `void` delegates to its typed sibling with
  `w = v as W_<id>`; the decoder passes it the `[null]` envelope, so the checked cast throws. Fix in
  `typed_delegate.go` `typedDelegateOptions`: no typed delegate for a root `undefined` / `void` restore (`rjs`), which
  ignores its input. Plain JS output unchanged. Parse ops keep the delegate: they validate their input.
- Lane: `scripts/core/scriptc-suites.mjs`, a strict build that fails within its pin is rebuilt with plain
  `scriptc build` and run, instead of skipping the run. `NO_RUN_TESTS` for `scriptcStrictClassSerializer` applies to the
  plain pass only.
- New `features/scriptcTargetWire` test: full `toEqual({y: 5})` round trip of the Buffered no-data union and the
  root `void` decode, both call shapes (root `undefined` stays in `scriptcStrictFastPath`, now run natively); in
  `SUITES` and in the strict lane with `plainBuild: true` (`--target scriptc`, built without `--strict`, no pin).
- Tests: Go unit test (undefined + void roots skip the delegate, parse keeps it; the object root is pinned by
  `TestRenderPlainWireReader_DelegatesToTypedSibling`); the scriptc suites lane.
- Docs: none for the generator bug, the guide's limits never listed it.

## Shipped

- As planned, plus: scriptc refuses to read a `void` call's result (`SC1090`), so `scriptcTargetWire` only calls the
  `void` decoder, and the guide's Compiler Limits (JSON and parse row) says so.
- Known mismatch left in place: the `[null]` wrap lives in the JSON composite, outside `W_<id>`, so the restore's real
  input is the wrapped wire, not `W_<id>`. The skip in `typedDelegateOptions` is a narrow patch; the wire-shape model
  todo should own the envelope and drop it.
- Measured with the new lane: all 7 strict-lane suites build plain from `--target scriptc` output and pass natively
  (43 tests); strict pins unchanged.
