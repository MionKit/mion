---
type: feature
spec: guidelines
status: done
created: 2026-12-10
---

# Add `typedInput` option to `validate` / `getValidationErrors` and dedicated typed-input `scriptc` benchmark

## Intent

In `scriptc`, passing a typed struct `T` into `createValidateFn<T>()` (`(v: unknown) => v is DataOnly<T>`) or
`createGetValidationErrorsFn<T>()` (`(v: unknown) => RTValidationError[]`) triggers a `dynFrom`
(`liveRef: true`) wrapper at the call boundary plus dynamic key lookups inside the validator.
Measured on `scriptc`, that makes `validateUnknown(u)` ~50x slower than `validateTyped(u)`
(`632 ns/op` vs `12.7 ns/op` on a `User` struct).

Many callers already hold a statically typed `T` and only need to check RunTypes metadata
(`TF.*` formats, numeric bounds, `isFinite`, array length, etc.). Adding a `typedInput?: boolean`
option gives them a properly typed `(value: T) => boolean` / `(value: T) => RTValidationError[]`
function that stays on `scriptc`'s fast flat-struct path without losing untyped `unknown`
validation as the default.

At the same time, remove `scriptc` from the normal `unknown`-input `validate` and
`getValidationErrors` benchmark lanes and replace it with a dedicated typed-input validation
benchmark page that directly compares `typedInput: true` vs `unknown` on both `scriptc` and Node.

## Direction

The implementer will investigate the exact Go emitter, marker scanner, `fnHash`, and benchmark
pipeline details during planning. Key direction and constraints:

- **Public TypeScript API (`packages/run-types/src/createRTFunctions.ts`):**
  - Add `typedInput?: boolean` to `ValidateOptions` (keep it off `ParseOptions`, since `parse`
    decodes wire data).
  - Properly type the returned functions via overloads (matching `RemoveUnknownKeysFn<T>`'s plain
    `T` input):
    - `createValidateFn<T>({ typedInput: true, ... })` returns `(value: T) => boolean`
      (not a type guard, since the input is already `T`).
    - `createGetValidationErrorsFn<T>({ typedInput: true, ... })` returns
      `(value: T) => RTValidationError[]`.
    - Default (`typedInput` omitted or `false`) keeps `(value: unknown) => value is DataOnly<T>`
      and `(value: unknown) => RTValidationError[]`.
  - Document clearly in JSDoc that `typedInput: true` is intended to validate **RunTypes metadata
    only** (`TF.*` formats and runtime invariants) on values already typed as `T`, not untyped
    external input.
- **Go compiler / emitter (`ts-go-runtypes/`):**
  - Thread `typedInput` through the marker scanner, compile-time option hashing (`fnHash`), and
    TS/JS emitter so the generated function signature takes `(v: T)` (typed input) and keeps `v`
    typed inside the body (no `unknown` param or `any` cast that would force `dynFrom` in `scriptc`).
  - Cover both `getRunTypeId` call shapes (paired marker tests) and native `scriptc` runtime tests
    verifying valid `T` passes, metadata-invalid `T` returns `false` / expected errors, and
    compile-time type safety rejects wrong JS types.
- **Benchmarks (`container/benchmarks/`, `scripts/website/bench-data/`):**
  - **Remove `scriptc` from the normal `unknown`-input `validate` and `getValidationErrors`
    benchmarks** cleanly (no dead code, stale data keys, or leftover references).
  - **Add a new dedicated typed-input validation benchmark** with cases carrying RunTypes `TF.*`
    metadata where both `valid: T[]` and `invalid: T[]` are valid TypeScript `T` (invalid samples
    fail metadata/invariant checks only, not JS types).
  - Benchmark **both `validate` (`isValid`) and `getValidationErrors` (`getErrors`)** across all
    4 combinations so the page shows the ~50x `scriptc` gap and proves there is no runtime
    difference in Node:
    1. `mion (scriptc, typedInput)`
    2. `mion (scriptc, unknown)`
    3. `mion (node, typedInput)`
    4. `mion (node, unknown)`

## Docs

- `packages/run-types/src/createRTFunctions.ts`: JSDoc on `typedInput` and the typed overloads
  stating it is intended for validating RunTypes metadata only on already-typed values.
- `container/website/content/02.runtypes/02.guide/03.validation.md`: existing options section
  documenting `typedInput: true` (metadata-only validation on already-typed `T`, return types,
  and when to use it).
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: existing validation /
  fast-path section explaining `typedInput: true`, why `unknown` triggers `dynFrom` boxing in
  `scriptc`, and when to pair `typedInput: true` with `JSON.parse(s) as WireType` /
  `createScriptcCastFn`.
- `container/website/content/03.benchmarks/03.runtypes/08.scriptc.md` (and/or a new dedicated
  typed-validation benchmark page under `container/website/content/03.benchmarks/03.runtypes/`):
  remove the old `unknown`-input `scriptc` `validate` / `getValidationErrors` benchmark section,
  add the new dedicated typed-input validation benchmark page with both `validate` and
  `getValidationErrors` for `scriptc` (`typedInput` vs `unknown`) and Node (`typedInput` vs
  `unknown`), explaining why `typedInput` matters mainly for `scriptc`, the typed-vs-untyped
  (`dynFrom`) mechanism, and why Node shows no difference.
- Any agent/LLM docs (such as generated DLA / `llms.txt` or package docs if applicable) that list
  `ValidateOptions` or `scriptc` validation guidance should note that `typedInput: true` is for
  validating RunTypes metadata only.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `createValidateFn<T>({ typedInput: true })` and `createGetValidationErrorsFn<T>({ typedInput: true })`
  are implemented end to end with accurate TS return types (`(value: T) => boolean` and
  `(value: T) => RTValidationError[]`), Go emitter support, paired marker tests, and native
  `scriptc` tests.
- `scriptc` is cleanly removed from the normal `unknown`-input `validate` / `getValidationErrors`
  benchmarks with no leftover references.
- The new dedicated typed-input validation benchmark runs both `validate` and
  `getValidationErrors` for `scriptc` (`typedInput` vs `unknown`) and Node (`typedInput` vs
  `unknown`), and the new website page explains the `scriptc` `dynFrom` difference and Node parity.
- Docs, JSDoc, and DLA/LLM docs clearly state `typedInput: true` is intended for validating
  RunTypes metadata only.
- `pnpm run lint`, `pnpm run check-format`, and all relevant JS, Go, and `scriptc` tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched
  source file, each committed on its own.

## Plan: End-to-end `typedInput` option and dedicated typed-input benchmark (approved 2026-12-10)

1. **Go compiler & emitter (`ts-go-runtypes/`)**:
   - Add `TypedInputOption = "typedInput"` (`Letter: "I"`) to `constants.ValidateOptions`.
   - Gate `typedInput` in `operations.AllFnVariants()` and `resolver/scan.go` to validator operations only (`validate`, `validateStrict`, `validateUnionKeys`, `validationErrors`, `validationErrorsStrict`, `validationErrorsUnionKeys`), keeping `parse*` / `jsonParse*` free of it.
   - Update `typefunctions/tsmark.go`, `walker.go`, `emitter.go`, `module.go`, `validate.go`, and `validationerrors.go` so `typedInput: true` emits `(v: T_<id>) => boolean` / `(v: T_<id>, ...) => RTValidationError[]` for both outer and inner functions, types `ctxFn` parameters, and propagates `typedInput` to same-family child dependencies (and `KeyLookupType`) so `scriptc` stays on the flat-struct path with zero `dynFrom` boxing while keeping `JsText` strip-parity identical.
   - Regenerate `fnHashes.generated.ts` and `jitFnIds` via `pnpm miondevx core codegen fnhashes`.
2. **Public TypeScript API (`packages/run-types/`)**:
   - Add `typedInput?: boolean` to `ValidateOptions` (excluded from `ParseOptions` and `createStandardSchema` via `Omit<ValidateOptions, 'typedInput'>`).
   - Add `TypedValidateFn<T>` and `TypedGetValidationErrorsFn<T, Format>` and typed overloads on `createValidateFn` and `createGetValidationErrorsFn`.
   - Thread `typedInput` into `packages/run-types/src/fnHash.ts`.
3. **Tests**:
   - Add Go unit + paired marker tests (`pkg/compiler/resolver/typed_input_test.go`, `tsmark_test.go`, `constants_test.go`).
   - Add JS + `scriptc` feature tests (`packages/run-types/test/features/typedInput.test.ts` registered in `scriptc-suites.mjs`), `getFnHash` / `validateOptionsDispatch` tests, and `compile-cli-ts.test.ts` strict TS + strip-parity checks.
4. **Benchmarks**:
   - Remove `mion-scriptc` from the normal `unknown`-input `validate` and `getValidationErrors` benchmarks (`columns.mjs`, `scriptc-bench.mjs`, `bench.mjs`, `gen-docs.mjs`, CI workflows, `lanes.mjs`, contract tests).
   - Add a dedicated typed-input validation benchmark (`container/benchmarks/scriptc/typed-validation-cases/` + scriptc & node runners + `gen-docs.mjs` dataset `scriptc-typed-validation`) measuring both `validate` and `getValidationErrors` across all 4 competitors: `mion (scriptc, typedInput)`, `mion (scriptc, unknown)`, `mion (node, typedInput)`, `mion (node, unknown)`.
5. **Docs, simplification & shipping**:
   - Update JSDoc, `03.validation.md`, `06.native-scriptc.md`, `08.scriptc.md`, new `09.typed-validation.md`, private examples, and DLA/LLM docs.
   - Run full tests, lint, format, move spec to `docs/done/`, run `review-pr`, `docs-simplifier`, and `comments-simplifier`, open PR with CI labels, and drive CI to green.

