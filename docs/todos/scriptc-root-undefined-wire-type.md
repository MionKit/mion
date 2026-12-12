---
type: fix
spec: guidelines
status: ready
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
