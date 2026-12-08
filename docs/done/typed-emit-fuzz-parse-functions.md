---
type: chore
spec: guidelines
status: done
created: 2026-12-08
---

# Wire `parse` and `jsonParse` into `typedEmitFuzz` and remove `TE2`

## Intent

Every function emitted in `emitMode: 'ts'` must pass the strictest `tsc` check and strip cleanly to its `emitMode: 'both'` twin. `typedEmitFuzz` already enforces this (`TE1` strip parity + `TE3` strictest `tsc`) for `validate`, `getValidationErrors`, `jsonEncode`, `jsonDecode`, `removeUnknownKeys`, and `formatTransform`, but `createParseFn` and `createJsonParseFn` are not wired into the harness yet.

At the same time, `TE2` (re-running the stripped `validate` entry on sample values) is redundant once `TE1` proves strip parity against `emitMode: 'both'` and `TE3` proves strict TypeScript compilation. Removing `TE2` simplifies the lane so every emitted family is checked uniformly by strip parity and strict `tsc`.

## Direction

The implementer plans the exact wiring and fixes any strip-parity or strict-`tsc` issues surfaced across generated types:

- Extend `packages/run-types/test/fuzz/type/typeFuzzHarness.ts` to emit `createParseFn<T>()` and `createJsonParseFn<T>()` across all option/strategy variants (`clone`, `mutate`, `compact`, `checkUnknowns`, `checkUnionUnknowns`, and `numberMode` if applicable) so `typedEmitFuzz` (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`) checks every emitted `parse*` and `jsonParse*` module under strip parity and strictest `tsc`.
- Remove `TE2` (and `verdictViolation`, `verdictRuns`, and any `TE2`-only helpers, unit tests, and README/comment references) cleanly with no leftover trace, keeping the remaining strip-parity and strict-`tsc` checks intact.
- Check whether any other fuzz harness over `typeFuzzHarness.ts` needs a corresponding `fnCacheKeys` / `wired` entry or stays unaffected.
- Fix any TypeScript annotation or strip-parity bug discovered in `ts-go-runtypes/pkg/cachegen/typefunctions/` (such as `tsmark.go`, `parse.go`, or `json_composite.go`), with targeted Go regression tests.

## Docs

None, because this updates internal fuzz tests and `packages/run-types/test/fuzz/README.md` with no user-facing website or API change.

## Done when

- `typeFuzzHarness.ts` emits all `parse*` and `jsonParse*` variants and `typedEmitFuzz.integration.test.ts` checks them with strip parity and strictest `tsc` with zero violations.
- `TE2` is completely removed (code, tests, comments, and fuzz README).
- Any Go emit bug found during fuzzing is fixed with unit tests.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and the `typedEmitFuzz` suite are green.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: Wire parse/jsonParse and remove TE2 (approved 2026-12-08)

- Wire all 16 `createParseFn` (`prs`, `prst`, `pruk`, `prm`, `prmt`, `prmk`, `prc`, `prck`) and `createJsonParseFn` (`jpCL`, `jpCLS`, `jpCLU`, `jpMU`, `jpMUS`, `jpMUU`, `jpCO`, `jpCOU`) family-tag variants into `packages/run-types/test/fuzz/type/typeFuzzHarness.ts` (`renderFixture`, `WiredFns`, `WIRED_BY_TAG`).
- Add the 16 `parse*` / `jsonParse*` keys to `DECODE_KEYS` in `packages/run-types/test/fuzz/type/typeFuzzRunner.ts` so `checkDiagnosticTruth` treats raw-value decode throws the same as `jsonDecode` / `compactDecode` / `mutateDecode`.
- Remove `TE2` completely (`verdictViolation`, `verdictRuns`, `TE2` oracle arm, unit test, integration assertion, comments, `scripts/miondevx.mjs`, and `packages/run-types/test/fuzz/README.md`).
- Run multi-seed `typedEmitFuzz` soaks and fix any strict-`tsc` or strip-parity bug surfaced in `ts-go-runtypes/pkg/cachegen/typefunctions/` with Go regression tests.

