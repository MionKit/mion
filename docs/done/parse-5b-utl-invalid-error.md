---
type: chore
spec: full-plan
status: ready
created: 2026-12-07
---

# Parse phase 5b: replace `ValidationError` class with `utl.invalid(name)`

## Problem

`parse` currently exports a `ValidationError` class from `@mionjs/run-types` and emits `utl.validationError('<kind>')` at every check. Because callers catching a parse validation failure run `getValidationErrors` (or wrap into `RpcError`/`TypedError` in `@mionjs/core`), a dedicated `ValidationError` class adds unnecessary API surface and clashes with `@mionjs/core`'s `ValidationError` type, and `utl.validationError(...)` adds 8 extra bytes at every check site.

Replace it cleanly:
- Delete the `ValidationError` class (`packages/run-types/src/runtypes/parseErrors.ts`) and its export from `@mionjs/run-types` (no trace left anywhere outside `docs/done/` and `CHANGELOG.md`, per `AGENTS.md`).
- Rename `utl.validationError(name)` -> `utl.invalid(name)`, returning a plain `Error` with message `'rt-parse-validation-error: ' + name` (or `'rt-parse-validation-error'` when omitted).
- Add `utl.isInvalid(err)` (checking `err instanceof Error && err.message.startsWith('rt-parse-validation-error')`) for union `try/catch` arms in `parse_union.go`, and export `PARSE_VALIDATION_ERROR_PREFIX = 'rt-parse-validation-error'` and `isParseValidationError(err)` from `@mionjs/run-types` so callers can identify parse validation failures cleanly without a new Error subclass.

## Plan

### 1. Remove `ValidationError` class & rename `rtUtils` helper (`packages/run-types/`)
- Delete `packages/run-types/src/runtypes/parseErrors.ts`.
- In `packages/run-types/src/runtypes/rtUtils.ts`:
  - Export `PARSE_VALIDATION_ERROR_PREFIX = 'rt-parse-validation-error'` and `isParseValidationError(err: unknown): err is Error`.
  - Replace `validationError(expected?: string)` with `invalid(expected?: string): Error` returning `new Error(expected ? 'rt-parse-validation-error: ' + expected : 'rt-parse-validation-error')`.
  - Add `isInvalid(err: unknown): err is Error` delegating to `isParseValidationError`.
- In `packages/run-types/src/index.ts`:
  - Remove `ValidationError` export.
  - Export `PARSE_VALIDATION_ERROR_PREFIX` and `isParseValidationError`.
- Sweep the repo (excluding `docs/done/`, `CHANGELOG.md`, `packages/core/`'s own `ValidationError` type) to ensure zero references to `parseErrors.ts`, `utl.validationError`, or `@mionjs/run-types`'s `ValidationError` remain (including `packages/run-types/src/createRTFunctions.ts` and `docs/parse.md`).

### 2. Update `ParseEmitter` (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`, `parse_union.go`)
- Replace every `utl.validationError(...)` emission with `utl.invalid(...)`.
- In `parse_union.go`, update try-based union `catch` guards from `ValidationError` name check to `utl.isInvalid(e)` (rethrowing non-validation decode errors immediately).

### 3. Update Go & JS tests (`oracle.ts`, `packages/run-types/test/suites/parse/`, `parse_*_test.go`)
- `packages/run-types/test/suites/parse/oracle.ts`:
  - `createReferenceParse(restore, validate)` throws `new Error(PARSE_VALIDATION_ERROR_PREFIX)` when `!validate(restored)`.
  - `assertParseMatchesOracle` classifies any error matching `isParseValidationError(err)` as a validation failure and compares decode throws by constructor + message.
  - Update `expectValidationError` to assert `err instanceof Error` and `isParseValidationError(err)` (and expected suffix when specified).
- Update Go tests (`parse_atomic_test.go`, `parse_array_test.go`, `parse_object_test.go`, `parse_union_test.go`) and JS parse suites (`Plumbing`, `Atomic`, `DateTime`, `TemplateLiteral`, `Array`, `Iterables`, `Union`; remaining suites route through `oracle.ts`).

## Tests

- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` and `go vet`.
- JS: rebuild `mion-bin/mion`, run `packages/run-types/test/suites/parse/` (both `runtypes` and `runtypes-fixed-tuples`), `pnpm run lint`, `pnpm run check-format`.
- Rebuilt `@mionjs/core` + `@mionjs/client` to check `container/website/site-layers/shared/app/data/client-size.json`: unchanged (so only `pre-publish-e2e` label is needed).

## Docs

Docs: none, because `parse` is not yet publicly documented on the website.

## Fuzzing

Not applicable for this rename/cleanup; fuzzing lands in Phase 7.

## Out of scope

- `mutate` / `compact` strategies (Phase 6), `createJsonParseFn` / `scriptc` / website docs (Phase 7).

## Done when

- `packages/run-types/src/runtypes/parseErrors.ts` is deleted and `@mionjs/run-types` exports no `ValidationError` class.
- `parse.go` and `parse_union.go` emit `utl.invalid(...)` and `utl.isInvalid(...)` with message prefix `'rt-parse-validation-error'`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests (including `fixedTuples`) are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
