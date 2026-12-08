---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 7: `createJsonParseFn`, security oracles, `scriptc` parity, and docs

## Problem

Complete the `parse` feature for production release: add the string entrypoint `createJsonParseFn<T>()`, wire `parse` into every Go and JS security/coverage invariant, verify Node vs `scriptc` native parity, and publish the website docs.

## Plan (as shipped)

### 1. String entrypoint `createJsonParseFn<T>()`
- In `packages/run-types/src/createRTFunctions.ts`: added `JsonParseFn<T = unknown> = (json: string) => DataOnly<T>`, `createJsonParseFn<T>(valOrSchema?, options?)` accepting `ParseOptions`, and the 8 `jsonParse*` keys in `RTFunctionByKey`.
- In `packages/run-types/src/runtypes/entryTuple.ts`: registered `familyMeta` rows for the 8 `jp*` composite tags (`jpCL`, `jpCLS`, `jpCLU`, `jpMU`, `jpMUS`, `jpMUU`, `jpCO`, `jpCOU`) using `noopParse`.
- In `ts-go-runtypes/pkg/cachegen/operations/operations.go`, `demand.go`, `constants/constants.go`, `typefunctions/json_composite.go`, `typefunctions/tsmark.go`, and `compiler/resolver/scan.go`: emitted composite `jsonParse*` entries wrapping the matching `parse*` primitive with `JSON.parse(s)` (preserving `numberMode` variants and eliding noop `parse*` to native `JSON.parse`).
- Deviation recorded: `W_<id>` wire-type modules are not on `main` yet, so `jsonParse*` emits `return pFn(JSON.parse(s))` in both JS and `emitMode: 'ts'`. The typed `JSON.parse(s) as W_<id>` fast path will wire in once `W_<id>` modules land.
- Exported `createJsonParseFn` and `JsonParseFn` from `packages/run-types/src/index.ts`.

### 2. Go & JS coverage and security oracles
- `ts-go-runtypes/pkg/cachegen/typefunctions/must_validate_json_test.go`: included all 8 `parse*` emitters in `jsonDecodeFamilies` and recognized `typeof x !==` guards in `guardedBefore`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/nondata_agreement_test.go` + `diag_codes.go` + `parse.go`: implemented `DiagCodeForLeaf` on `ParseEmitter` and fixed missing `KindObject` and `KindIntersection` arms caught by `nondata_agreement_test.go`.
- `packages/run-types/test/fuzz/security/generatedCodeOracle.ts` + `generatedCodeOracle.unit.test.ts` + `securityHarness.ts`: added all `parse*` and `jp*` family tags to `JSON_DECODER_FAMILIES`, recognized `typeof x !==` guards, and added `createParseFn` + `createJsonParseFn` calls to `secgen`.

### 3. `scriptc` native lane parity
- Added all 14 `packages/run-types/test/suites/parse/` suites to `packages/run-types/vitest.ts-emit.config.ts` (`runtypes-ts`).
- Added `parse/JsonParse` to `scripts/core/scriptc-suites.mjs` (`12/12` native tests pass, `0` skipped, `0` left out of build).
- Fixed three `scriptc` / `emitMode: 'ts'` blockers uncovered while running native parse suites:
  - `packages/run-types/src/runtypes/rtUtils.ts` + `types.ts`: removed `as Mutable<CompiledTypeFn>` cast copies in `materializeRTFn` and returned the materialized entry so `utl.getRT<Fn>()` inside composites sees `.fn`.
  - `ts-go-runtypes/pkg/compiler/resolver/overrides.go`: emit `null as any` for elided override args under `emitMode: 'ts'`.
  - `ts-go-runtypes/pkg/cachegen/typefunctions/override.go`: wrap `utl.usePureFn(...)` in a fixed-arity forwarding function under `emitMode: 'ts'` to avoid `scriptc` variadic cast errors.
- Deviation recorded: the other 13 parse suites call `createRestoreFromJsonFn<T>()` on invalid inputs via `createReferenceParse`, which throws `TypeError` on the typed return value in `scriptc` until JSON-serialization native support lands; they remain covered in Node (`runtypes` and `runtypes-ts`), while `parse/JsonParse` runs natively in `scriptc-suites`.

### 4. Website documentation
- Added `container/website/content/02.runtypes/02.guide/05.parse.md` covering `createParseFn`, `createJsonParseFn`, `isParseValidationError` (`rt-parse-validation-error`), and `ParseOptions`, with compilable examples in `packages/private-examples/src/guide/parse-*.ts` and updated `all-factories.ts`.
- Verified `functions-catalog.json` (`11.all-compiled-functions.md` `::function-catalog`) renders all `parse*` and `jsonParse*` entries from `operations.go`.

## Tests

- Go tests: `must_validate_json_test.go`, `nondata_agreement_test.go`, `families_test.go`, `tsmark_test.go`, `json_composite_test.go`, `fnhash_test.go`, `parse_options_test.go`.
- JS tests: `packages/run-types/test/suites/parse/JsonParse.test.ts` (paired static + reflection forms, valid JSON, broken JSON `SyntaxError`, decode throws, `rt-parse-validation-error`, strategies, unknown-key options, overrides), `generatedCodeOracle.unit.test.ts`, `generatedCodeFuzz.integration.test.ts`, `parseFuzz.integration.test.ts`, `runtypes-ts`, and `pnpm miondevx core scriptc-suites --suite parse/JsonParse`.

## Fuzzing

- Wired `createParseFn` + `createJsonParseFn` into `secgen` (`GC-GUARD` + all `GC-*` oracles).
- Added `packages/run-types/test/fuzz/roundtrip/parseFuzz.integration.test.ts` asserting `parse(raw)` and `jsonParse(JSON.stringify(raw))` match `referenceParse(raw)` across generated types and valid + hostile inputs, with negative controls.

## Out of scope

- Adopting `parse` inside `@mionjs/router` and `@mionjs/client`.

## Done when

- `createJsonParseFn<T>()` works in Node and `scriptc`.
- `must_validate_json_test.go`, `nondata_agreement_test.go`, and `GC-GUARD` all cover `parse*`.
- `pnpm miondevx core scriptc-suites` passes on `parse/JsonParse` and `runtypes-ts` passes on all parse suites.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
