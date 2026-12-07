---
type: feature
spec: full-plan
status: ready
created: 2026-12-07
---

# Parse phase 1b: lean fail-fast errors (no path, no error array)

## Problem

Phases 0 and 1 landed with `path` tracking on `SerializationError` and `errors: RTValidationError[]` on `ValidationError`, plus `EmitValidationErrorsCheck` inside `parse`. Maintaining path arrays and error accumulators across nested arrays, objects, unions, and recursive calls adds allocations, `try/catch` overhead, and large generated code.

Also, when the wire type IS valid (e.g. `typeof v === 'string'`) but the transformed value is invalid (`new Date(v)` is `NaN`, `new URL(v)` throws, `Temporal.X.from(v)` throws, or `bigint` string is not digits), that is a value validation failure (`ValidationError`), not a wire serialization failure (`SerializationError`).

Switch `parse` to the lean two-tier model (matching `validate` -> `getValidationErrors`, see `docs/parse.md`):
- Inside `parse`: zero `er` arrays, zero `pth` arrays, zero `EmitValidationErrorsCheck`, zero `try/catch` unwind wrappers.
- Wrong wire shape (or literal/enum mismatch) -> throw `utl.serializationError(expected)` immediately.
- Valid wire shape, invalid transformed value or failed rule -> throw `utl.validationError(expected)` immediately.
- Callers needing full `RTValidationError[]` with paths catch `ValidationError` and run `getValidationErrors(restoreFromJson(raw))` on the cold path.

## Plan

### 1. Simplify error classes & `rtUtils` (`packages/run-types/`)
- `packages/run-types/src/runtypes/parseErrors.ts`:
  - `SerializationError extends Error`: `name = 'SerializationError'`, `readonly expected: string`, constructor `(expected: string, cause?: unknown)`. Remove `path`, `prependPath`, and path formatting helpers.
  - `ValidationError extends Error`: `name = 'ValidationError'`, `readonly expected?: string`, constructor `(expected?: string)`. Remove `errors: RTValidationError[]`.
- `packages/run-types/src/runtypes/rtUtils.ts`:
  - `serializationError(expected: string): SerializationError` -> `new SerializationError(expected)`.
  - `validationError(expected?: string): ValidationError` -> `new ValidationError(expected)`.

### 2. Simplify `ParseEmitter` (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Replace every `utl.serializationError([], '<kind>')` with `utl.serializationError('<kind>')`.
- Replace every `utl.validationError([{path: [], expected: '<kind>'}])` with `utl.validationError('<kind>')`.
- Change valid-wire invalid-transform failures from `SerializationError` to `ValidationError`:
  - `KindBigInt`: `if (typeof v !== 'string') throw utl.serializationError('bigint'); if (!reBigWire.test(v)) throw utl.validationError('bigint'); v = BigInt(v);`
  - `KindLiteral` (`litBigInt`): `if (typeof v !== 'string') throw utl.serializationError('literal'); if (!reBigWire.test(v)) throw utl.validationError('literal'); v = BigInt(v); if (v !== <dec>n) throw utl.serializationError('literal');`
  - `SubKindDate`: `if (typeof v !== 'string') throw utl.serializationError('date'); const d0 = new Date(v); if (Number.isNaN(d0.getTime())) throw utl.validationError('date'); v = d0;`
  - `SubKindUrl`: `if (typeof v !== 'string') throw utl.serializationError('URL'); try { v = new URL(v); } catch { throw utl.validationError('URL'); }`
  - `Temporal.*`: `if (typeof v !== 'string') throw utl.serializationError(info.Builtin); try { v = <info.Builtin>.from(v); } catch { throw utl.validationError(info.Builtin); }`
- Simplify atomic `TypeFormat` check in `ParseEmitter.Emit`:
  - Remove `const er = []`, `const pth = []`, and `emitter.EmitValidationErrorsCheck`.
  - Emit only `if (!(<validateCheck>)) throw utl.validationError('<formatName>');` (using `annotation.Name`, still running `formats.ParamValidator` at build time).

### 3. Update oracle and Phase 0/1 tests
- `packages/run-types/test/suites/parse/oracle.ts`:
  - Update `createReferenceParse(restore, getErrors)` to classify:
    - Decoder throw on invalid `URL` / `Temporal.*` string (when input wire value was a `string`) -> `ValidationError`.
    - Decoder throw on bad union tag / tuple length -> `SerializationError`.
    - `getErrors(restored)`: `Date` `isNaN` (where wire input was a `string`), `bigint` non-digit `string` (where wire input was a `string`), `numberMode`, `templateLiteral`, format / `contains` / `patternProperties` / `propertyNames` / `checkUnknowns` -> `ValidationError`; all other wire / literal / enum errors -> `SerializationError`.
  - Update `assertParseMatchesOracle`: assert outcome kind (`ok`, `serialization`, `validation`), deep-equal value on `ok`, and input immutability under `clone`.
- Update `packages/run-types/test/suites/parse/Plumbing.test.ts`, `Atomic.test.ts`, `DateTime.test.ts`, and `ts-go-runtypes/pkg/cachegen/typefunctions/parse_atomic_test.go` (`TemplateLiteral.test.ts` needed no changes).

## Tests

- Go: `go -C ts-go-runtypes test ./pkg/cachegen/typefunctions/... ./pkg/compiler/resolver/...` verifying zero `const er`, zero `const pth`, zero `EmitValidationErrorsCheck` in `parse.go` output, and `ValidationError` vs `SerializationError` on every transformed atomic.
- JS: `packages/run-types/test/suites/parse/` (`Plumbing`, `Atomic`, `DateTime`, `TemplateLiteral`) in both static and reflection call shapes, plus `pnpm run lint` and `pnpm run check-format`.

## Docs

Docs: none, because `parse` is still in progress across remaining type kinds.

## Fuzzing

Not applicable for this error-model refactor; fuzzing lands in Phase 7.

## Out of scope

- Arrays, tuples, `Set`, `Map`, objects, classes, unions, recursive types.
- `mutate` and `compact` strategies.

## Done when

- `SerializationError` and `ValidationError` carry no path or error-list arrays.
- `parse` emits zero array allocations and zero `EmitValidationErrorsCheck` calls.
- Invalid `Date` / `URL` / `Temporal.*` / `bigint` strings throw `ValidationError`, while wrong wire types throw `SerializationError`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
