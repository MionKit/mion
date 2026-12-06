# Generated `parse` Function Family

## Goal

Build a new generated function family, `parse`, that fuses **wire decoding** (`restoreFromJson`) and **validation** (`validate` and `getValidationErrors`) into a single pass.

Why now:
- **Speed**: one walk over the data instead of `restoreFromJson` + `validate` (+ `getValidationErrors` on failure), with zero array allocations on the happy path.
- **`scriptc` alignment**: in `scriptc`, `JSON.parse(s) as WireType` throws on the first shape mismatch. Making `parse` fail fast with a serialization error on wrong wire types keeps Node and `scriptc` behavior aligned.

---

## 1. Core Rules & Error Model

### Rule 1: Check wire shape BEFORE transforming, check runtime value AFTER transforming
- **Before**: validate the JSON wire type (`typeof`, `Array.isArray`, plain object check, bigint regex, union `[idx, val]` envelope) before calling any constructor or reading `.length` / properties.
- **After**: for kinds whose constructor can still produce an invalid value, validate the result right after casting:
  - `Date`: `typeof v === 'string'` -> `const d = new Date(v)` -> check `!Number.isNaN(d.getTime())`.
  - `URL`: `typeof v === 'string'` -> `try { new URL(v) } catch { ... }`.
  - `Temporal.*`: `typeof v === 'string'` -> `try { Temporal.X.from(v) } catch { ... }`.
  - `bigint`: `typeof v === 'string' && BIGINT_RE.test(v)` -> `BigInt(v)` -> check literal / format bounds.
  - Formats (`TypeFormat`, `templateLiteral`, `contains`, `patternProperties`, `propertyNames`): run after the base type and transform succeed.

### Rule 2: Two error categories
1. **Serialization error (wrong wire shape or literal/enum mismatch) -> Fail fast, throw `SerializationError` immediately**
   - Wrong `typeof` (e.g. number where string is expected).
   - Missing required object key.
   - Literal or enum mismatch (e.g. `'a' | 'b'` receiving `'c'`), aligned 1-to-1 with `scriptc`'s `JSON.parse(s) as WireType`.
   - Non-array for array, tuple, `Set`, or `Map` (or non-pair entry in `Map`).
   - Invalid tuple length (standard or `fixedTuples`).
   - Invalid union envelope or out-of-range union index.
   - Unparseable `Date`, `URL`, `Temporal`, or `bigint` string.
   - Throws `SerializationError` on the **first** mismatch with `path` and `expected`.
2. **Validation error (valid wire shape, failed value/format constraint) -> Collect lazily, throw `ValidationError`**
   - Format checks (e.g. `Email`, `UUID`, `minLength`, `max`, regex `pattern`).
   - Template-literal regex mismatch.
   - `numberMode` failure (`NaN` / `Infinity` when `isFinite`).
   - Array `contains` / `uniqueItems`, object `patternProperties` / `propertyNames`, unknown keys (when `checkUnknowns` / `checkUnionUnknowns` is enabled).
   - No error array is allocated while everything passes. On the first rule failure, an error list is lazily created and remaining rule failures are collected, then `ValidationError` (carrying `errors: RTValidationError[]`, the exact `RunTypeError[]` shape `@mionjs/core` and `@mionjs/client` already read) is thrown at the root.

### Rule 3: Zero-allocation happy path
- On valid input, `parse(v)` returns `DataOnly<T>` directly:
  - No `{ok, value}` wrapper object.
  - No `er = []` error array allocated.
  - No `pth = []` path array allocated.
- **Path tracking on error (cold path only)**:
  - Child `parse` calls take only `(v)` on the happy path (with an optional lazy error collector that stays `undefined` when valid).
  - When a nested call throws `SerializationError`, the parent catches it, appends its own key/index onto an internal reverse-path list, and rethrows; the root reverses the list once.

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
- New error classes in `packages/run-types/src/runtypes/parseErrors.ts` (exported from `packages/run-types/src/index.ts`):
  - `SerializationError extends Error` (`path: RTValidationErrorPathSegment[]`, `expected: string`).
  - `ValidationError extends Error` (`errors: RTValidationError[]`, matching `@mionjs/core`'s `RunTypeError[]` / `ValidationErrorData.typeErrors` so router and client map them with zero conversion).
- Separate string entrypoint (later phase): `createJsonParseFn<T>()` taking `string` -> `JSON.parse(s)` (or `JSON.parse(s) as W_<id>` in `scriptc`) -> `parse(raw)`, accepting the same `ParseOptions`.

### Go Resolver & Emitter Touchpoints (`ts-go-runtypes/`)
- `ts-go-runtypes/pkg/cachegen/operations/operations.go`: register `parse` operations covering all `(strategy, unknown-key mode)` combinations with `AxisValidateOptions` and `CircularGuarded: true`.
- `ts-go-runtypes/pkg/constants/constants.go`: add the `parse*` entries in `CacheModules`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/families.go`: register each `parse*` family backed by `ParseEmitter{strategy: ..., unknowns: ...}` (single-switch visitor).
- `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`: `ParseEmitter` implementing `Emitter`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`: add `sigParse` (`(v: unknown) => %T`) to `familySignatures` for every `parse*` tag.
- `ts-go-runtypes/pkg/cachegen/typefunctions/noop_types.go`: `isNoopForParse` (only `any` / `unknown` roots are identity noops).
- `ts-go-runtypes/pkg/compiler/resolver/scan.go`: route `createParseFn` options (`strategy`, `checkUnknowns`, `checkUnionUnknowns`, `numberMode`, `rejectCircularRefs`) to the right operation + fnHash.
- Codegen refresh: `pnpm miondevx core codegen all` to regenerate `fnHashes.generated.ts` and TS constants.

---

## 3. Reference Oracle for Verification

Every implementation phase is verified against a reference oracle built from `createRestoreFromJsonFn` + `createGetValidationErrorsFn`:

1. **Valid input**: `parse(input)` deep-equals `referenceParse(input)`, and `input` is never mutated under `clone`.
2. **Wrong wire type / literal / enum (serialization error)**: both throw `SerializationError`. `parse`'s `path` and `expected` match the **first** serialization error from `referenceParse` (accounting for fail-fast).
3. **Valid wire type, invalid constraint (format/value error)**: both throw `ValidationError` with identical `errors` (`path`, `expected`, and `format` payload).
4. **Both marker call shapes**: every test suite covers both static `createParseFn<T>()` and reflection `createParseFn(val)` as paired tests.

---

## 4. Phased Implementation Order

1. **Phase 0: Plumbing, Error Classes & Reference Oracle**
   - `SerializationError`, `ValidationError`, `ParseOptions`, `createParseFn<T>()` stub, Go operation/family/scanner registration, codegen refresh, and the `referenceParse` test oracle.
2. **Phase 1: Atomic Types (`clone`)**
   - Primitives, literals, enums, template literals, wire-converted atomics (`bigint`, `Date`, `URL`, `Temporal.*`), non-data leaves (`CodeNS`), atomic `TypeFormat` checks.
3. **Phase 2: Arrays, Tuples & Native Iterables (`Set`, `Map`) (`clone`)**
   - `KindArray` (`Array.isArray` guard, `minItems`/`maxItems`/`uniqueItems`/`contains`), `KindTuple` (standard and `fixedTuples`), `Set`, and `Map`.
4. **Phase 3: Interfaces, Object Literals, Classes & Records (`clone`)**
   - Plain objects, classes, required/optional properties, index signatures, `patternProperties`, `propertyNames`, object formats, unknown-key stripping / `checkUnknowns`, custom class serializers.
5. **Phase 4: Unions (`clone`)**
   - Non-enveloped JSON-identity unions and flat-union enveloped unions (`[idx, val]` and `[-1, mergedObj]`), discriminant dispatch, `checkUnionUnknowns`.
6. **Phase 5: Recursive & Circular Types (`clone`)**
   - External dependency calls (`EmitDependencyCall`), cold-path error-path unwinding, lazy error collection across child calls, self/mutually recursive types, `rejectCircularRefs` guard.
7. **Phase 6: `mutate` and `compact` Strategies**
   - Add `strategy: 'mutate'` (in-place with `checkUnknowns` / `checkUnionUnknowns`) and `strategy: 'compact'` (positional object wire) to `ParseEmitter`, verified against the reference oracle on all suites.
8. **Phase 7: `createJsonParseFn<T>()`, Security Oracles, `scriptc` Native Parity & Docs**
   - `createJsonParseFn<T>()` string entrypoint (`JSON.parse(s) as W_<id>` + `clone` in `scriptc`), Go coverage tests (`must_validate_json_test.go`, `nondata_agreement_test.go`, `tsmark_test.go`), JS `GC-GUARD` security oracle, `scriptc` native test lane parity, and website docs. (Router/client adoption stays a separate follow-up.)
