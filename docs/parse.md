# Generated `parse` Function Family

## Goal

Build a new generated function family, `parse`, that fuses **wire decoding** (`restoreFromJson`) and **validation** (`validate`) into a single pass.

Why now:
- **Speed**: one walk over the data with **zero error arrays, zero path arrays, and zero `try/catch` unwind overhead**. Callers needing full per-field error lists with paths catch `ValidationError` and run `getValidationErrors(restoreFromJson(raw))` on the cold path (same two-tier pattern as `validate` -> `getValidationErrors`).
- **`scriptc` alignment**: in `scriptc`, `JSON.parse(s) as WireType` throws on the first shape mismatch. Making `parse` fail fast with `SerializationError` on wrong wire types keeps Node and `scriptc` behavior aligned.

---

## 1. Core Rules & Error Model

### Rule 1: Check wire shape BEFORE transforming, check runtime value AFTER transforming
- **Before**: validate the JSON wire type (`typeof`, `Array.isArray`, plain object check, union `[idx, val]` envelope) before calling any constructor or reading `.length` / properties. Wrong wire shape -> throw `SerializationError` immediately.
- **After**: when the wire shape is valid (e.g. `typeof v === 'string'`), transform and validate the resulting runtime value. If the transformed value is invalid or fails a rule -> throw `ValidationError` immediately:
  - `Date`: `typeof v !== 'string'` -> `SerializationError`; `new Date(v)` with `Number.isNaN(d.getTime())` -> `ValidationError`.
  - `URL`: `typeof v !== 'string'` -> `SerializationError`; `new URL(v)` throws -> `ValidationError`.
  - `Temporal.*`: `typeof v !== 'string'` -> `SerializationError`; `Temporal.X.from(v)` throws -> `ValidationError`.
  - `bigint`: `typeof v !== 'string'` -> `SerializationError`; `!BIGINT_RE.test(v)` -> `ValidationError`; else `BigInt(v)`.
  - Formats (`TypeFormat`, `templateLiteral`, `contains`, `patternProperties`, `propertyNames`, `numberMode`, `checkUnknowns`): run after the base type and transform succeed; any failure throws `ValidationError`.

### Rule 2: Two lightweight, fail-fast error classes (no path, no error list)
1. **`SerializationError` (wrong wire shape or literal/enum mismatch) -> fail fast**
   - Wrong `typeof` (e.g. number where string is expected).
   - Missing required object key.
   - Literal or enum mismatch (e.g. `'a' | 'b'` receiving `'c'`), aligned 1-to-1 with `scriptc`'s `JSON.parse(s) as WireType`.
   - Non-array for array, tuple, `Set`, or `Map` (or non-pair entry in `Map`).
   - Invalid tuple length (standard or `fixedTuples`).
   - Invalid union envelope or out-of-range union index.
   - Throws `utl.serializationError(expected)` immediately (no path array).
2. **`ValidationError` (valid wire shape, invalid value or failed rule) -> fail fast**
   - Invalid transformed value from a valid wire type (`Date` `isNaN`, bad `URL` / `Temporal.*` / `bigint` string).
   - Format checks (e.g. `Email`, `UUID`, `minLength`, `max`, regex `pattern`).
   - Template-literal regex mismatch.
   - `numberMode` failure (`NaN` / `Infinity` when `isFinite`).
   - Array `contains` / `uniqueItems`, object `patternProperties` / `propertyNames`, unknown keys (when `checkUnknowns` / `checkUnionUnknowns` is enabled).
   - Throws `utl.validationError(expected)` immediately (no path array, no `errors[]` array).
   - Callers needing detailed `RTValidationError[]` with paths catch `ValidationError` and run `getValidationErrors(restoreFromJson(raw))` on the cold failure path.

### Rule 3: Zero-allocation happy path & tiny generated code
- On valid input, `parse(v)` returns `DataOnly<T>` directly:
  - No `{ok, value}` wrapper object.
  - No `er = []` error array allocated anywhere in `parse`.
  - No `pth = []` path array allocated anywhere in `parse`.
  - No `try/catch` unwind wrappers around child calls: `r.child = prs_child(v.child)`.

### Rule 4: All options from `restoreFromJson`, `validate`, and `getValidationErrors`
- `ParseOptions` combines `RestoreFromJsonOptions` + `ValidateOptions`:
  - `strategy?: 'clone' | 'mutate' | 'compact'` (default `'clone'`).
  - `checkUnknowns?: boolean` (default `false`).
  - `checkUnionUnknowns?: boolean` (default `false`).
  - `numberMode?: 'isFinite' | 'typeof' | 'notNaN'` (default `'isFinite'`).
  - `rejectCircularRefs?: boolean` (default `false`).
- **`clone`** is the default and built first (Phases 1 to 5): rebuilds objects/arrays into fresh values (dropping unknown keys) and never mutates input.
  - Measured on `scriptc 0.5.1` (200k runs, `{ id: number; name: string; when: Date }`):
    - `JSON.parse(s) as Wire` + `clone`: **268 ns/op** in `scriptc` (0 warnings), **1037 ns/op** in Node.
    - `JSON.parse(s) as WireUnion` (`string | Date`) + mutate: **682 ns/op** in `scriptc` (`SC6001` warning: still copies to a new struct on return), **1018 ns/op** in Node.
    - Untyped `JSON.parse(s)` + mutate: **1099 ns/op** in `scriptc`, **1021 ns/op** in Node.
    - `JSON.parse(s) as Wire` + mutate: build error (`SC1090`).
- **`mutate`** (in-place, keeps unknown keys unless `checkUnknowns` / `checkUnionUnknowns` is enabled) and **`compact`** (positional object wire) follow in Phase 6.

---

## 2. Public API & Architecture Touchpoints

### Public JS API (`@mionjs/run-types`)
- New factory in `packages/run-types/src/createRTFunctions.ts`:
  ```ts
  export type ParseFn<T = unknown> = (value: unknown) => DataOnly<T>;
  export interface ParseOptions extends ValidateOptions, RestoreFromJsonOptions {}
  export const createParseFn = ... // supports createParseFn<T>(), createParseFn(val), and createParseFn(runType)
  ```
- Lightweight error classes in `packages/run-types/src/runtypes/parseErrors.ts` (exported from `packages/run-types/src/index.ts`):
  - `SerializationError extends Error` (`expected: string`).
  - `ValidationError extends Error` (`expected?: string`).
- Separate string entrypoint (later phase): `createJsonParseFn<T>()` taking `string` -> `JSON.parse(s)` (or `JSON.parse(s) as W_<id>` in `scriptc`) -> `parse(raw)`, accepting the same `ParseOptions`.

### Go Resolver & Emitter Touchpoints (`ts-go-runtypes/`)
- `ts-go-runtypes/pkg/cachegen/operations/operations.go`: register `parse` operations covering all `(strategy, unknown-key mode)` combinations with `AxisValidateOptions` and `CircularGuarded: true`.
- `ts-go-runtypes/pkg/constants/constants.go`: add the `parse*` entries in `CacheModules`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/families.go`: register each `parse*` family backed by `ParseEmitter{strategy: ..., unknowns: ...}` (single-switch visitor).
- `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`: `ParseEmitter` implementing `Emitter`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`: map every `parse*` tag to `sigFromJson` (`(v: unknown) => %T`).
- `ts-go-runtypes/pkg/cachegen/typefunctions/noop_types.go`: `isNoopForParse` (only `any` / `unknown` roots are identity noops).
- `ts-go-runtypes/pkg/compiler/resolver/scan.go`: route `createParseFn` options (`strategy`, `checkUnknowns`, `checkUnionUnknowns`, `numberMode`, `rejectCircularRefs`) to the right operation + fnHash.
- Codegen refresh: `pnpm miondevx core codegen all` to regenerate `fnHashes.generated.ts` and TS constants.

---

## 3. Reference Oracle for Verification

Every implementation phase is verified against a reference oracle built from `createRestoreFromJsonFn` + `createValidateFn` + `createGetValidationErrorsFn`:

1. **Valid input**: `parse(input)` deep-equals `restoreFromJson(input)`, `validate(restored) === true`, and `input` is never mutated under `clone`.
2. **Wrong wire type / literal / enum (serialization error)**: both `parse` and the oracle throw `SerializationError`.
3. **Valid wire type, invalid transformed value or failed rule (validation error)**: both `parse` and the oracle throw `ValidationError`, and `validate(restored) === false` (or `restore` threw on an invalid wire string like bad `URL`/`Temporal`).
4. **Both marker call shapes**: every test suite covers both static `createParseFn<T>()` and reflection `createParseFn(val)` as paired tests.

---

## 4. Phased Implementation Order

1. **Phase 0: Plumbing, Error Classes & Reference Oracle** (done)
2. **Phase 1: Atomic Types (`clone`)** (done)
3. **Phase 1b: Lean Fail-Fast Errors (No Path / No Error Array)**
   - Strip `path` and `errors[]` from `SerializationError` / `ValidationError` and `parse.go`; make invalid transformed values (`Date` `isNaN`, bad `URL` / `Temporal.*` / `bigint` strings) throw `ValidationError`; update `oracle.ts` and Phase 0/1 tests.
4. **Phase 2: Arrays, Tuples & Native Iterables (`Set`, `Map`) (`clone`)**
   - `KindArray` (`Array.isArray` guard, `minItems`/`maxItems`/`uniqueItems`/`contains`), `KindTuple` (standard and `fixedTuples`), `Set`, and `Map`.
5. **Phase 3: Interfaces, Object Literals, Classes & Records (`clone`)**
   - Plain objects, classes, required/optional properties, index signatures, `patternProperties`, `propertyNames`, object formats, unknown-key stripping / `checkUnknowns`, custom class serializers.
6. **Phase 4: Unions (`clone`)**
   - Non-enveloped JSON-identity unions and flat-union enveloped unions (`[idx, val]` and `[-1, mergedObj]`), discriminant dispatch, `checkUnionUnknowns`.
7. **Phase 5: Recursive & Circular Types (`clone`)**
   - Direct child `parse` calls (`EmitDependencyCall`, no `try/catch` or path tracking), self/mutually recursive types, `rejectCircularRefs` guard.
8. **Phase 6: `mutate` and `compact` Strategies**
   - Add `strategy: 'mutate'` (in-place with `checkUnknowns` / `checkUnionUnknowns`) and `strategy: 'compact'` (positional object wire) to `ParseEmitter`, verified against the reference oracle on all suites.
9. **Phase 7: `createJsonParseFn<T>()`, Security Oracles, `scriptc` Native Parity & Docs**
   - `createJsonParseFn<T>()` string entrypoint (`JSON.parse(s) as W_<id>` + `clone` in `scriptc`), Go coverage tests (`must_validate_json_test.go`, `nondata_agreement_test.go`, `tsmark_test.go`), JS `GC-GUARD` security oracle, `scriptc` native test lane parity, and website docs. (Router/client adoption stays a separate follow-up.)
