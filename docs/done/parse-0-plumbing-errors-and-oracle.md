---
type: feature
spec: full-plan
status: ready
created: 2026-12-06
---

# Parse phase 0: plumbing, error classes, and reference oracle

## Problem

Mion currently parses untrusted JSON in two or three passes (`restoreFromJson` + `validate` + `getValidationErrors`), allocating error/path arrays on every error check and diverging from `scriptc`'s fail-fast `JSON.parse(s) as WireType`. Design context is in `docs/parse.md`.

This first phase wires the `parse` family plumbing end to end (Go resolver + emitter registry + JS runtime/markers + error classes) and builds the `referenceParse` test oracle so later phases can add one type group at a time against a verified baseline.

## Plan

### 1. Error classes and runtime helpers (`packages/run-types/`)
- Add `packages/run-types/src/runtypes/parseErrors.ts`:
  - `SerializationError extends Error`: `name = 'SerializationError'`, `path: RTValidationErrorPathSegment[]`, `expected: string`, internal helper to prepend path segments during unwind and reverse once at root.
  - `ValidationError extends Error`: `name = 'ValidationError'`, `errors: RTValidationError[]` (the exact `RunTypeError[]` shape `@mionjs/core` and `@mionjs/client` already read in `ValidationErrorData.typeErrors`).
- Export `SerializationError` and `ValidationError` from `packages/run-types/src/index.ts` (next to `CircularReferenceError` at `:180`).
- Add factory helpers on `rtUtils` (`packages/run-types/src/runtypes/rtUtils.ts`, next to `circularError` at `:199-201`): `serializationError(path, expected)` and `validationError(errors)`.

### 2. Public JS API and marker wiring (`packages/run-types/`)
- In `packages/run-types/src/createRTFunctions.ts`:
  - Define `ParseFn<T = unknown> = (value: unknown) => DataOnly<T>`.
  - Define `ParseOptions extends ValidateOptions { strategy?: Extract<JsonValueStrategy, 'clone'> }` (narrowed to `'clone'` in Phase 0 until `'mutate'` / `'compact'` emitters land).
  - Export `createParseFn` with all 3 overloads (`runType: RunType<T>`, `val?: T`, static `<T>()`) using `InjectTypeFnArgs<T, 'parseClone'>` (mirroring `createValidateFn` at `:230-240` and `createRestoreFromJsonFn` at `:299-311`).
  - Add the `parse*` keys to `RTFunctionByKey` (`:385-413`).
- In `packages/run-types/src/overrideRTFunctions.ts` (`:51-79`): add `overrideParse` matching the public override pattern.
- In `packages/run-types/src/runtypes/entryTuple.ts:487`: register `familyMeta` rows for the new `parse*` family tags.
- Export `createParseFn`, `overrideParse`, `ParseFn`, and `ParseOptions` from `packages/run-types/src/index.ts` (`:92-136`).

### 3. Go operation, family, and scanner registration (`ts-go-runtypes/`)
- `ts-go-runtypes/pkg/cachegen/operations/operations.go` (`:59-111`): register `parseClone` (`prs`), `parseCloneStrict` (`prst`), `parseCloneUnionKeys` (`pruk`) with `AxisValidateOptions`, `Public: true`, `CircularGuarded: true`, `Factory: "createParseFn"`.
- `ts-go-runtypes/pkg/constants/constants.go` (`:21-128`): add `CacheModules` rows for the registered `parse*` families.
- `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`: add `ParseEmitter` stub struct with `Args()`, `Supports()`, `IsRTInlined()`, `IsNoopType()`, `ReturnName()`, `Finalize()`, `EmitDependencyCall()`, `Emit()` (returning `CodeNS` for all kinds except `KindAny` / `KindUnknown` which return noop `CodeS`).
- `ts-go-runtypes/pkg/cachegen/typefunctions/families.go` (`:25-61`): register the `parse*` rows BEFORE `validate` (`:60`, which must stay last).
- `ts-go-runtypes/pkg/cachegen/typefunctions/override.go`: map `parseCloneStrict` and `parseCloneUnionKeys` to `parseClone` in `overrideBaseOperation` so `overrideParse<T>()` covers all three variants.
- `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go` (`:94-121`): reuse `sigFromJson` (`(v: unknown) => %T`) and map every `parse*` tag in `familySignatures`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/noop_types.go` (`:554-710`): add `isNoopForParse` (delegating to `isNoopForValidate`) and cover `ParseEmitter` in `NoopPredicateAgreement` (`noop_types_test.go`).
- `ts-go-runtypes/pkg/compiler/resolver/scan.go` (`:993-1041`, `:1297-1326`): route `createParseFn` compile-time options (`checkUnknowns`, `checkUnionUnknowns`, `numberMode`, `rejectCircularRefs`) to the matching operation and fnHash (`strategy` stays on the default `'clone'` in Phase 0).
- Run `pnpm miondevx core codegen all` to regenerate `packages/run-types/src/go-generated/fnHashes.generated.ts` and TS constants.

### 4. Reference oracle test helper (`packages/run-types/test/suites/parse/oracle.ts`)
- Build `createReferenceParse(restore, getErrors)` combining `createRestoreFromJsonFn` + `createGetValidationErrorsFn`:
  - Clones input via `deepCloneForRoundTrip` before `restore` so the oracle never mutates shared test fixtures.
  - Catches decoder throws as `SerializationError`.
  - Classifies `getErrors` output: if any error is a wire, literal, or enum error (i.e. not a format / `numberMode` / `contains` / `patternProperties` / `propertyNames` / `templateLiteral` / `checkUnknowns` rule error), throws `SerializationError(err.path, err.expected)` for the first such error; otherwise throws `ValidationError(errors)`.
- Build `assertParseMatchesOracle(parseFn, oracleFn, input)` checking:
  - Valid case: deep equality of returned values and input immutability under `clone`.
  - Serialization error case: both throw `SerializationError` with matching `path` and `expected`.
  - Validation error case: both throw `ValidationError` with matching `errors` (`path`, `expected`, `format`).

## Tests

- Go unit tests: `TestFamilies_RegistryRoundTrip` (`families_test.go:6`), `TestTsSignature_EveryFamilyHasARow` (`tsmark_test.go:12`), `NoopPredicateAgreement` (`noop_types_test.go`), scanner option-routing and `overrideParse` tests in `pkg/compiler/resolver/parse_options_test.go`.
- JS smoke test `packages/run-types/test/suites/parse/Plumbing.test.ts`: paired static `createParseFn<any>()` / `createParseFn<unknown>()` and reflection `createParseFn(val)` tests, `overrideParse` tests, plus unit tests for `SerializationError`, `ValidationError`, and `assertParseMatchesOracle`.

## Docs

Docs: none, because `parse` is only stubbed in this phase and not ready for public documentation yet.

## Fuzzing

Not yet applicable in Phase 0 (only `any`/`unknown` pass through); fuzzing against the `referenceParse` oracle starts once real type arms land.

## Out of scope

- Any concrete type kind emission beyond `any` / `unknown` (Atomic, Array, Object, Union, Recursive).
- `mutate` and `compact` emitters.
- `createJsonParseFn<T>()` string wrapper.
- Router or client integration.

## Done when

- `createParseFn<T>()` compiles and runs for `any` and `unknown` (both static and reflection forms) and throws on unsupported kinds.
- `ParseOptions` accepts all `ValidateOptions` flags plus `strategy?: 'clone'` and routes cleanly in `scan.go`.
- `referenceParse` oracle helper is implemented and tested.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
