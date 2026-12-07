---
type: feature
spec: full-plan
status: ready
created: 2026-12-06
---

# Parse phase 1: atomic types (`clone`)

## Problem

Implement all atomic and leaf type arms in `ParseEmitter` so scalar values, literals, enums, template literals, wire-converted leaves (`bigint`, `Date`, `URL`, `Temporal.*`), and atomic formats parse and validate in one pass.

## Plan

### 1. Primitive & leaf arms (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Plain primitives:
  - `KindString`: check `typeof v !== 'string'` -> throw `SerializationError([], 'string')`.
  - `KindBoolean`: check `typeof v !== 'boolean'` -> throw `SerializationError([], 'boolean')`.
  - `KindNull`: check `v !== null` -> throw `SerializationError([], 'null')`.
  - `KindUndefined` / `KindVoid`: accept `undefined` or `null` wire form per `json_restore.go:61-66`, return `undefined`; reject wrong wire types with `SerializationError([], 'undefined' | 'void')`.
  - `KindNumber`: check `typeof v !== 'number'` -> throw `SerializationError([], 'number')`. Then apply `numberMode` (`validate.go:17` `numberBaseCheck`): if `isFinite` / `notNaN` fails on a `number` (`NaN` / `Infinity`), throw `ValidationError([{path: [], expected: 'number'}])`.
  - `KindNever`: `CodeNS` (always-throw factory, matching `json_restore.go:57-59`).
  - Non-data leaves (`KindSymbol`, `KindRegexp`, `KindFunction`, `KindMethod`, `KindMethodSignature`, `KindCallSignature`, `KindPromise`, `SubKindNonSerializable`): `CodeNS`.

### 2. Wire-converted atomics (`MustValidateJson` leaves)
Mirror the wire guards in `json_restore.go` and `bigint_wire.go:30-39`, checking wire type BEFORE casting and runtime validity AFTER casting:
- `KindBigInt`: check `typeof v === 'string' && BIGINT_RE.test(v)` -> else throw `SerializationError([], 'bigint')`; cast `v = BigInt(v)`.
- `SubKindDate` (`json_restore.go:85-86`, `validationerrors.go:348`): check `typeof v === 'string'` -> else throw `SerializationError([], 'date')`; `const d = new Date(v)`; if `Number.isNaN(d.getTime())` throw `SerializationError([], 'date')`.
- `SubKindUrl` (`json_restore.go:87-88,401`): check `typeof v === 'string'` -> else throw `SerializationError([], 'URL')`; `try { v = new URL(v) } catch { throw SerializationError([], 'URL') }`.
- `Temporal.*` (`json_restore.go:81-83`, `validationerrors.go:358`): check `typeof v === 'string'` -> else throw `SerializationError([], info.Builtin)`; `try { v = Temporal.X.from(v) } catch { throw SerializationError([], info.Builtin) }`.

### 3. Literals, Enums & Template Literals
- `KindLiteral` (`validate.go:469,1223`, `json_restore.go:148-158`):
  - Check wire base type first (`string` / `number` / `boolean` / bigint wire string + `BigInt(v)`), then compare exact value (`v !== <lit>`). Both wrong wire type and wrong literal value throw `SerializationError([], 'literal')` (1-to-1 with `scriptc`'s `JSON.parse(s) as W`).
  - `litSymbol` -> `CodeNS`.
- `KindEnum` (`validate.go:454`): check wire base type and enum membership -> mismatch throws `SerializationError([], 'enum')` (1-to-1 with `scriptc`).
- `KindTemplateLiteral` (`validate.go:540,892-910`): check `typeof v === 'string'` -> `SerializationError([], 'templateLiteral')`, then regex test -> `ValidationError([{path: [], expected: 'templateLiteral'}])`.

### 4. Atomic `TypeFormat` checks (lazy error collection)
- Reuse `formats.LookupForRunType` (`validationerrors.go:63-76`, `formats/emit.go:9-15`) and run `formats.ParamValidator` build-time checks (`diagnostics.CodeFMTInvalidParams`).
- Run format checks AFTER base wire check and transform succeed.
- Gate error-array allocation behind `EmitValidateCheck` so the happy path allocates zero arrays; only on failure allocate `er = []` / `pth = []`, collect errors via `EmitValidationErrorsCheck`, and throw `ValidationError(er)`.

## Tests

- Go emitter unit tests in `ts-go-runtypes/pkg/cachegen/typefunctions/parse_atomic_test.go` pinning generated code for every atomic kind, `numberMode` variant, and `MustValidateJson` wire guard.
- JS suite `packages/run-types/test/suites/parse/Atomic.test.ts` (plus `DateTime.test.ts`, `TemplateLiteral.test.ts`):
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Every case verified against `referenceParse` oracle across valid inputs, wrong wire types / literal / enum mismatches (`SerializationError`), invalid `Date`/`URL`/`Temporal`/`bigint` strings (`SerializationError`), and format / template-literal mismatches (`ValidationError`).

## Docs

Docs: none, because `parse` is not yet complete across all type kinds.

## Fuzzing

Cheap oracle: `assertParseMatchesOracle` over random JSON values and generated valid/invalid atomic inputs. Add atomic types to the parse fuzz harness once Phase 5 completes.

## Out of scope

- Arrays, tuples, `Set`, `Map`, objects, classes, records, unions, recursive types.
- `mutate` and `compact` strategies.

## Done when

- All atomic kinds, literals, enums, template literals, wire-converted leaves, and atomic formats pass `parse` vs `referenceParse` oracle tests in both static and reflection call shapes.
- Happy path allocates zero arrays for all atomic types.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
