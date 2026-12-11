# Generated `parse` Function Family

## Goal

Build a new generated function family, `parse`, that fuses **wire decoding** (`restoreFromJson`) and **validation** (`validate`) into a single pass.

Why now:
- **Speed**: one walk over the data with **zero error arrays and zero path arrays**; a throw site's path is a string literal, built only when it throws. Callers needing full per-field error lists with paths check `isParseValidationError(err)` and run `getValidationErrors(restoreFromJson(raw))` on the cold path (same two-tier pattern as `validate` -> `getValidationErrors`).
- **Exact parity**: `parse` matches `restoreFromJson` + `validate` 1-to-1, only failing fast on the first mismatch.

---

## 1. Core Rules & Error Model

### Rule 1: Check wire shape BEFORE transforming, check runtime value AFTER transforming
- **Before**: validate the JSON wire type (`typeof`, `Array.isArray`, plain object check, union `[idx, val]` envelope, bigint regex) before calling any constructor or reading `.length` / properties.
- **After**: validate the restored value and any rules (`Date` `isNaN`, `numberMode`, literals, enums, `TypeFormat`, `templateLiteral`, `contains`, `patternProperties`, `propertyNames`, `checkUnknowns`, `checkUnionUnknowns`).

### Rule 2: Exact parity with `restoreFromJson` + `validate` (fail fast, no error array)
1. **Deserialization throws (identical to `restoreFromJson`)**:
   - Invalid union envelope or out-of-range union index: throws the parse error `expected union` at the envelope (or its `[0]` index slot).
   - `fixedTuples` wrong length or non-array rest slot: throws the parse error `expected tuple`.
   - Unsafe object key (`__proto__`, `constructor`, `prototype`): throws `Error('[mion] Unsafe property name: ' + key)`.
   - Invalid `URL` string: throws native `TypeError` from `new URL(v)`.
   - Invalid `Temporal.*` string: throws native `RangeError` / `TypeError` from `Temporal.X.from(v)`.
   - Custom class serializer `deserialize` throw: propagates the same error.
2. **Validation failure (everything `validate(restored) === false` rejects) -> fail fast**:
   - Wrong wire `typeof` (e.g. number where string, boolean, `Date`, `URL`, `Temporal`, or `bigint` wire string is expected).
   - Wrong literal or enum value.
   - Non-array for array, tuple, `Set`, or `Map` (or non-2-element entry in `Map`).
   - Non-object / `null` / array where an object or class is expected, or missing required key.
   - Invalid `Date` (`Number.isNaN(d.getTime())`) or non-digit `bigint` string.
   - `numberMode` failure (`NaN` / `Infinity` when `isFinite`), template-literal regex mismatch.
   - Any `TypeFormat`, `contains`, `patternProperties`, `propertyNames`, or unknown-key check (`checkUnknowns` / `checkUnionUnknowns`).
   - Throws `utl.invalid(expected, path, got)` immediately: a plain `Error` whose message starts with `'rt-parse-validation-error'`, e.g. `expected number at $.id, got string` (no `errors[]` array).
   - The path uses scriptc's spelling (`$`, `.key`, `[i]`). A nested dep call prefixes its child's path: `try{...}catch(e){throw utl.atPath(e,'$.child');}`.
   - Under scriptc the typed `JSON.parse(s) as W` throws a `TypeError` with the same three parts; `utl.invalidShape` turns it into the same error.
   - Callers needing detailed `RTValidationError[]` with paths check `isParseValidationError(err)` (or `'rt-parse-validation-error'` prefix) and run `getValidationErrors(restoreFromJson(raw))` on the cold failure path.

### Rule 3: Zero-allocation happy path & tiny generated code
- On valid input, `parse(v)` returns `DataOnly<T>` directly:
  - No `{ok, value}` wrapper object.
  - No `er = []` error array allocated anywhere in `parse`.
  - No `pth = []` path array allocated anywhere in `parse`.
  - A child call sits in a `try/catch` that only prefixes the path on a throw: no cost on valid input.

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
- No new Error subclass: validation failures throw a plain `Error` prefixed with `PARSE_VALIDATION_ERROR_PREFIX = 'rt-parse-validation-error'` (checked via `isParseValidationError(err)` / `utl.isInvalid(err)`).
- Separate string entrypoint (Phase 7): `createJsonParseFn<T>()` taking `string` -> `JSON.parse(s)` -> `parse(raw)`, accepting the same `ParseOptions`.

### Go Resolver & Emitter Touchpoints (`ts-go-runtypes/`)
- `ts-go-runtypes/pkg/cachegen/operations/operations.go`: register `parse` operations covering all `(strategy, unknown-key mode)` combinations with `AxisValidateOptions` and `CircularGuarded: true`.
- `ts-go-runtypes/pkg/constants/constants.go`: add the `parse*` entries in `CacheModules`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/families.go`: register each `parse*` family backed by `ParseEmitter` / `ParseStrictEmitter` / `ParseUnionKeysEmitter`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go` + `parse_union.go`: `ParseEmitter` implementing `Emitter`.
- `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`: map every `parse*` tag to `sigFromJson` (`(v: unknown) => %T`).
- `ts-go-runtypes/pkg/cachegen/typefunctions/noop_types.go`: `isNoopForParse` (only `any` / `unknown` roots are identity noops).
- `ts-go-runtypes/pkg/compiler/resolver/scan.go`: route `createParseFn` options (`strategy`, `checkUnknowns`, `checkUnionUnknowns`, `numberMode`, `rejectCircularRefs`) to the right operation + fnHash.

---

## 3. Reference Oracle for Verification

Every implementation phase is verified against a 5-line reference oracle built directly from `createRestoreFromJsonFn` + `createValidateFn`:

```ts
function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, validate: ValidateFn<T>): ParseFn<T> {
  return (input: unknown) => {
    const restored = restore(deepCloneForRoundTrip(input));
    if (!validate(restored)) throw new Error('rt-parse-validation-error');
    return restored;
  };
}
```

1. **Valid input**: `parse(input)` deep-equals `restoreFromJson(input)`, `validate(restored) === true`, and `input` is never mutated under `clone`.
2. **Decode throw**: `parse(input)` throws the exact same error type/message as `restoreFromJson(input)` (union envelope/index, `fixedTuples`, unsafe property key, `URL`, `Temporal.*`, custom class `deserialize`).
3. **Validation failure**: when `restoreFromJson` succeeds and `validate(restored) === false`, `parse(input)` throws a plain `Error` starting with `'rt-parse-validation-error'`.
4. **Both marker call shapes**: every test suite covers both static `createParseFn<T>()` and reflection `createParseFn(val)` as paired tests.

---

## 4. Phased Implementation Order

1. **Phase 0: Plumbing & Reference Oracle** (done)
2. **Phase 1: Atomic Types (`clone`)** (done)
3. **Phase 1b: Lean Fail-Fast Errors** (done)
4. **Phase 2: Arrays, Tuples & Native Iterables (`Set`, `Map`) (`clone`)** (done)
5. **Phase 3: Interfaces, Object Literals, Classes & Records (`clone`)** (done)
6. **Phase 4: Unions (`clone`)** (done)
7. **Phase 4b: Exact Error Parity with `restoreFromJson` + `validate`** (done)
8. **Phase 5: Recursive & Circular Types (`clone`)** (done)
9. **Phase 5b: Replace custom validation error class with `utl.invalid(name)`**
   - Drop custom validation error class; emit `utl.invalid(name)` (`Error('rt-parse-validation-error: ' + name)`) and `utl.isInvalid(err)`.
10. **Phase 6: `mutate` and `compact` Strategies**
    - Add `strategy: 'mutate'` (in-place with `checkUnknowns` / `checkUnionUnknowns`) and `strategy: 'compact'` (positional object wire) to `ParseEmitter`, verified against the reference oracle on all suites.
11. **Phase 7: `createJsonParseFn<T>()`, Security Oracles, `scriptc` Native Parity & Docs**
    - `createJsonParseFn<T>()` string entrypoint, Go coverage tests (`must_validate_json_test.go`, `nondata_agreement_test.go`, `tsmark_test.go`), JS `GC-GUARD` security oracle, `scriptc` native test lane parity, and website docs. (Router/client adoption and `@mionjs/core` dependency-graph review stay separate follow-ups.)
