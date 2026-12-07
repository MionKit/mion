---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 7: `createJsonParseFn`, security oracles, `scriptc` parity, and docs

## Problem

Blocked until all `parse` type phases and strategies are on main.

Complete the `parse` feature for production release: add the string entrypoint `createJsonParseFn<T>()` (using `JSON.parse(s) as W_<id>` + `clone` in `scriptc`), wire `parse` into every Go and JS security/coverage invariant, verify Node vs `scriptc` native parity, and publish the website docs.

## Plan

### 1. String entrypoint `createJsonParseFn<T>()`
- In `packages/run-types/src/createRTFunctions.ts`: add `JsonParseFn<T = unknown> = (json: string) => DataOnly<T>` and `createJsonParseFn<T>(valOrSchema?, options?)` accepting `ParseOptions`.
- In `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go` (and `operations.go`, `constants.go`, `tsmark.go`, `scan.go`): emit composite `jsonParse` entries per strategy:
  - In `emitMode: 'ts'` (when `W_<id>` exists for `clone`): `try { raw = JSON.parse(s) as W_<id> } catch (e) { if (e instanceof TypeError) raw = JSON.parse(s); else throw e; }` -> `return parse(raw)` (so `parse` throws the exact same error as Node).
  - Note: when `W_<id>` equals `T_<id>` (no wire-converted fields and no extra-key stripping needed), `scriptc` skips the clone altogether.
  - In JS / fallback: `return parse(JSON.parse(s))` (broken JSON still throws `SyntaxError`).
- Export `createJsonParseFn` and `JsonParseFn` from `packages/run-types/src/index.ts`.

### 2. Go & JS coverage and security oracles
- `ts-go-runtypes/pkg/cachegen/typefunctions/must_validate_json_test.go` (`:134,148,159,180,188`): include `parse*` emitters in every `MustValidateJson` wire-guard check.
- `ts-go-runtypes/pkg/cachegen/typefunctions/nondata_agreement_test.go` (`:107,118`): assert `parse*` agrees on every non-data kind.
- `packages/run-types/test/fuzz/security/generatedCodeOracle.ts` (`:152-161,207-220`): add `parse*` family tags to `JSON_DECODER_FAMILIES` so `GC-GUARD` enforces wire guards on every generated `parse` body.

### 3. `scriptc` native lane parity
- Add the `packages/run-types/test/suites/parse/` suites to the `scriptc` native suite runner (`pnpm miondevx core scriptc-suites`).
- Verify identical pass/fail behavior between Node and compiled `scriptc` binaries across all suites.

### 4. Website documentation
- Add a new guide page `container/website/content/02.runtypes/02.guide/NN.parse.md` (following `container/website/AGENTS.md:51-58,78-80`) covering `createParseFn`, `createJsonParseFn`, `isParseValidationError` (`rt-parse-validation-error`), and `ParseOptions`, with compilable examples in `packages/private-examples/`.
- Verify `container/website/content/02.runtypes/02.guide/11.all-compiled-functions.md` (`::function-catalog` at `:33-34`) renders the new `parse` operations cleanly from `operations.go`.

## Tests

- Go security/coverage tests: `must_validate_json_test.go`, `nondata_agreement_test.go`, `families_test.go`, `tsmark_test.go`.
- JS tests: `packages/run-types/test/suites/parse/JsonParse.test.ts` (paired static + reflection forms, valid JSON, broken JSON `SyntaxError`, decode throws, and `rt-parse-validation-error` throws), `GC-GUARD` oracle suite, and `pnpm miondevx core scriptc-suites` native run.

## Docs

- New page: `container/website/content/02.runtypes/02.guide/NN.parse.md` + compilable examples in `packages/private-examples/`.
- Updated auto-catalog: `container/website/content/02.runtypes/02.guide/11.all-compiled-functions.md`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Add `parse` + `jsonParse` to the `secgen` fuzz lane (`GC-GUARD`) and add a property fuzz test asserting `parse(raw)` matches `referenceParse(raw)` across generated types and random inputs.

## Out of scope

- Adopting `parse` inside `@mionjs/router` and `@mionjs/client` (separate follow-up once `parse` is proven in `@mionjs/run-types`).

## Done when

- `createJsonParseFn<T>()` works in Node and `scriptc` (with typed `JSON.parse(s) as W_<id>` + `clone` fast path).
- `must_validate_json_test.go`, `nondata_agreement_test.go`, and `GC-GUARD` all cover `parse*`.
- `pnpm miondevx core scriptc-suites` passes on all parse suites.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
