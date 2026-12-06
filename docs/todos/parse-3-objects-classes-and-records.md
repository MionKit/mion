---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# Parse phase 3: interfaces, object literals, classes, and records (`clone`)

## Problem

Blocked until array/tuple/iterable arms land in `ParseEmitter`.

Implement object-like kinds (`KindObjectLiteral`, `KindClass` with `SubKindNone`, `KindProperty` / `KindPropertySignature`, `KindIndexSignature`) in `ParseEmitter` under `clone` mode, including unknown-key stripping, `checkUnknowns`, object formats, and custom class serializers.

## Plan

### 1. Plain objects & classes (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
- Mirror `json_restore_clone.go:86-220`, `validate.go:414,511-525,1009-1180`, and `validate_strict.go:26-80`.
- Wire guard first: check `typeof v === 'object' && v !== null && !Array.isArray(v)` (and `unknownKeysObjectGuard`) -> else throw `SerializationError([], 'object')`.
- Allocate fresh `const r = {}` (typed `T_<id>` in `emitMode: 'ts'` for `scriptc`).
- **Declared properties** (`collectCompactDeclaredSlots`):
  - Required property: check presence (`!(k in v)` or `v[k] === undefined` per existing validate contract) -> throw `SerializationError([k], expected)` immediately. Otherwise parse `v[k]` into `r[k]` with key `k` attached on error.
  - Optional property: guard with `namedPropertyPresenceTest`; skip if absent, parse `v[k]` into `r[k]` if present.
  - Non-data members (methods, functions, symbols): skipped per `DataOnly<T>` (same diagnostics/rules as `json_restore_clone.go` and `validate.go`).
- **Index signatures** (`liveIndexSignatures` at `json_restore_clone.go:148`, `emitIndexSigRebuildLoop` at `:205`):
  - Sweep keys, skip declared sibling keys (`declaredNameSkipCode`), filter by key regex if template-literal / patterned, parse values into `r[k]` with key `k` on error.
- **Unknown keys**:
  - Default (`clone`): undeclared keys are simply not copied into `r`.
  - When `checkUnknowns: true` (`parseCloneStrict`): run strict unknown-key check (`validate_strict.go:47-80`), pushing `{path: [..., k], expected: 'never'}` into the lazy `ValidationError` list.
- **Object constraints**:
  - `patternProperties`, `propertyNames` (`validate.go:178-210`, `validationerrors.go:79-134`), and object formats (`minProperties`, `maxProperties`), pushing into the lazy error list.
- **Custom class serializers**:
  - Apply `wrapRestoreWithClassSerializer` (`class_serializer.go:127`) after structural parse.

## Tests

- Go emitter unit tests in `parse_object_test.go` pinning object guard, required-key fail-fast, optional presence, index signatures, `checkUnknowns`, and `DataOnly` method skipping.
- JS suites under `packages/run-types/test/suites/parse/`: `Object.test.ts`, `Records.test.ts`.
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: nested interfaces, optional props, `Record<K, V>`, template-literal keys, classes with custom serializers, unknown key stripping vs `checkUnknowns: true`, `patternProperties`/`propertyNames`, input immutability.

## Docs

Docs: none, because `parse` is not yet complete across all type kinds.

## Fuzzing

Cheap oracle: `assertParseMatchesOracle` over random nested objects, records, and extra/missing keys.

## Out of scope

- Unions and recursive types.
- `mutate` and `compact` strategies.

## Done when

- Interfaces, object literals, classes, and index-signature records pass all oracle comparison tests in both static and reflection call shapes.
- Undeclared keys are stripped in default `clone` mode and rejected when `checkUnknowns: true`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
