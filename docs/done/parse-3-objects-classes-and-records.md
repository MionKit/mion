---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 3: interfaces, object literals, classes, and records (`clone`)

## Problem

Implement object-like kinds (`KindObjectLiteral`, `KindClass` with `SubKindNone`, `KindProperty` / `KindPropertySignature`, `KindIndexSignature`) in `ParseEmitter` under `clone` mode, including unknown-key stripping, `checkUnknowns` (`ParseStrictEmitter` in `families.go`), object formats, `patternProperties`, `propertyNames`, `DataOnly` drop diagnostics (`DiagCodeFor` in `diag_codes.go`), and custom class serializers, with zero error/path array allocations.

## Plan

### 1. Plain objects & classes (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Mirror `json_restore_clone.go:86-220`, `validate.go:414,511-525,1009-1180`, and `validate_strict.go:26-80`.
- Wire guard first: check `typeof v === 'object' && v !== null && !Array.isArray(v)` (plus brand guard for all-optional/empty/index-signature objects) -> else `throw utl.serializationError('object')`.
- Allocate fresh `const r = {}` (typed `: any` in `emitMode: 'ts'` for `scriptc`).
- **Declared properties** (`collectCompactDeclaredSlots`):
  - Required property: check presence (`!(k in v)` or `v[k] === undefined` per existing validate contract) -> `throw utl.serializationError(expected)` immediately. Otherwise parse `v[k]` into `r[k]`.
  - Optional property: guard with `namedPropertyPresenceTest`; skip if absent, parse `v[k]` into `r[k]` if present.
  - Non-data members (methods, functions, symbols): skipped per `DataOnly<T>` (same diagnostics/rules as `json_restore_clone.go` and `validate.go`).
- **Index signatures** (`liveIndexSignatures` at `json_restore_clone.go:148`, `emitIndexSigRebuildLoop` at `:205`):
  - Sweep keys, skip declared sibling keys (`declaredNameSkipCode`), filter by key regex if template-literal / patterned, parse values into `r[k]`.
- **Unknown keys**:
  - Default (`clone`): undeclared keys are not copied into `r`.
  - When `checkUnknowns: true` (`parseCloneStrict`): run strict unknown-key check (`validate_strict.go:47-80`) on `v`; if any undeclared key is present, `throw utl.validationError('never')`.
- **Object constraints**:
  - `patternProperties` and `propertyNames` (`validate.go:178-210`): boolean check; if false, `throw utl.validationError('object')`. Object formats (`minProperties`, `maxProperties`): `throw utl.validationError('formattedObject')`.
- **Custom class serializers**:
  - Apply `wrapParseWithClassSerializer` after structural parse, validating the deserialized instance on the custom `serialize` + `deserialize` branch.

## Tests

- Go emitter unit tests in `parse_object_test.go` pinning object guard, required-key fail-fast, optional presence, index signatures, `checkUnknowns`, `DataOnly` method skipping, and zero error/path array allocations.
- JS suites under `packages/run-types/test/suites/parse/`: `Object.test.ts`, `Records.test.ts`.
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: nested interfaces, optional props, `Record<K, V>`, template-literal keys, classes with custom serializers, unknown key stripping vs `checkUnknowns: true`, `patternProperties`/`propertyNames`, input immutability.

## Docs

Docs: none, because `parse` is not yet complete across all type kinds.

## Fuzzing

Deferred to Phase 7 once all type kinds and strategies are implemented.

## Out of scope

- Unions and recursive types.
- `mutate` and `compact` strategies.

## Done when

- Interfaces, object literals, classes, and index-signature records pass all oracle comparison tests in both static and reflection call shapes.
- Undeclared keys are stripped in default `clone` mode and rejected with `ValidationError` when `checkUnknowns: true`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
