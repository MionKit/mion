---
type: fix
spec: full-plan
status: done
created: 2026-12-10
---

# Eliminate `any`/`unknown` boxing in `scriptc` JSON/parse fast paths and enforce `--strict --tier static-only`

## Problem

Even with typed wire casts (`JSON.parse(s) as W_<id>`), `scriptc` JSON round-trip and parse paths
currently box native structs into dynamic `any`/`unknown` values at every hop:

1. **Immediate boxing after `JSON.parse(s) as W_<id>`** (`ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go:281-285, 298-305`):
   `jdCL` (`jsonDecoder` clone) and `jpCL*` (`jsonParseClone*`) assign the typed wire struct to
   `let w: unknown` before passing `w` to `rjsFn(w)` / `pFn(w)` (or returning `w` when elided).
2. **Untyped inner codec signatures & cache lookups** (`ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go:174-179, 258-260, 307-320`, `json_composite.go:233-240, 275`):
   - `sigEncoder` (`jeCL`), `sigToJsonClone` (`pjs`), and `sigSameType` (`ruk`, `fmt`) emit `innerArgs: ["any"]`.
   - `sigToJsonClone`, `sigSameType`, `sigFromJson`, and `sigDecoder` (`jdCL`, `jpCL*`) set `loose: true` (inner return is `any`).
   - `KeyLookupType` falls through to `(v: any, ...rest: any[]) => ...` for every non-`typedInput` family, erasing both composite-to-primitive (`jeCL` -> `pjs`) and parent-to-child (`pjs_parent` -> `pjs_child`) calls.
   - `jsonEncoder` emits `function <entryKey>(v: any)` so `JSON.stringify(...)` runs `scriptc`'s slow dynamic serializer instead of the typed struct serializer.
3. **Helper/annotator `any` injection** (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go:100-125, 196-221`, `walker.go:872-906`):
   - `tsannotate` injects `?: any` on unannotated callback params (such as `v.map(function(e){...})` in `json_prepare_clone.go:580, 706`) and `: any` / `: any[]` on empty object/array locals (`json_prepare_clone.go:348, 952, 975`).
   - `walker.createFnInContext` only types hoisted helpers when `w.TypedInput()` is true, defaulting other families to `: any`.
4. **Public `JsonEncoderFn` is untyped** (`packages/run-types/src/createRTFunctions.ts:179, 391-399`):
   `export type JsonEncoderFn = (value: unknown) => string | undefined;` erases `T` at every call site.
5. **Benchmark harness and serialization suite erase types** (`container/benchmarks/scriptc/harness.ts:6-8, 251, 284, 384, 411, 432-440`, `scripts/website/bench-data/scriptc-bench.mjs:339, 673-680, 703`):
   `BenchEncodeFn` takes `unknown`, `BenchDecodeFn` returns `unknown`, `benchDecodeOps` stores `let last: unknown`, `runParseCase` erases inputs/outputs to `unknown`, and `buildScriptcParse` widens `group` to `Record<string, SharedParseCase>`.
6. **No compile-time guard against dynamic regressions in `scriptc`**:
   `scriptc build` currently runs without `--strict --tier static-only`, so dynamic-tier demotions (`SC6107`), untyped hot-path hints (`SC6101`), and copying conversions (`SC6001`, `SC6007`) slip in silently.

## Plan

### 1. Keep `T_<id>` and `W_<id>` statically typed in Go emitters

- **`ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`:**
  - Update `sigEncoder` (`jeCL` / `jeMU` / `jeCO`): `innerArgs: []string{"%T"}` (except when `isVoid`, where `v: unknown` or `v: void` is handled safely).
  - Update `sigToJsonClone` (`pjs`): `innerArgs: []string{"%T"}`, drop `loose: true` where the emitted body returns `W_<id>` directly (preserving `StripWireTypeRef` fallback when `hasWire == false`).
  - Update `sigSameType` (`ruk`, `ruks`, `rukr`, `fmt`): `innerArgs: []string{"%T"}`, drop `loose: true` where body returns `T_<id>` directly.
  - Update `sigDecoder` (`jdCL`, `jpCL`, `jpCLS`, `jpCLU`): drop `loose: true` so the inner decoder returns `%T` directly instead of `any`.
  - Update `KeyLookupType` (L307-320): emit typed `(v: %T) => %W` / `(v: %T) => %T` / `(v: %W) => %T` for `pjs`, `ruk*`, `fmt`, and typed-wire `rjs`/`prs` lookups instead of falling through to `(v: any, ...rest: any[]) => ...`.
- **`ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go`:**
  - **L233-240 (`resolve`):** Use typed `KeyLookupType(key)` for `pjsFn`, `rjsTypedFn`, and `pTypedFn`; only degrade to `unknown` when `isVoid` or `!hasWire` truly requires it.
  - **L275 (`jsonEncoder`):** Emit `function <entryKey>(v: T_<id>): string | undefined` for `jeCL` (keeping `v: unknown` only if `isVoid` prevents passing `v` into `[v]` / `pjsFn(v)`).
  - **L281-285 (`jdCL`) and L298-305 (`jpCL*`):** Remove `let w: unknown`.
    - When `rjs` / `pFn` is elided (noop): emit `try{return JSON.parse(s) as W_<id>;}catch(e){if(!(e instanceof TypeError))throw e;return JSON.parse(s);}` so the happy path returns the native struct with zero boxing.
    - When `rjs` / `pFn` is live: resolve a typed-wire variant (`(v: W_<id>) => T_<id>`) for the `try` path and keep the `unknown` variant only in the `catch (e)` fallback:
      ```ts
      try {
        return pTypedFn(JSON.parse(s) as W_<id>);
      } catch (e) {
        if (!(e instanceof TypeError)) throw e;
        return pFn(JSON.parse(s)); // scriptc-allow <code if needed>
      }
      ```
    - Pin `jpCLS` (`checkUnknowns: true`) with a native `scriptc` test to verify whether `JSON.parse(s) as W_<id>` strips undeclared keys before `pTypedFn` sees them; if `scriptc` strips them silently, bypass `as W_<id>` for `jpCLS` (or check key count on the raw JSON path) so strict unknown-key rejection stays exact.
- **Typed-wire `restoreFromJsonClone` & `parseClone` (`json_restore_clone.go`, `parse.go`, `walker.go`):**
  - Because existing `RestoreFromJsonCloneEmitter` (`json_restore_clone.go:201, 226, 259, 279, 396`) and `ParseEmitter` (`parse.go:315, 336, 587`) reassign `v = r0` (changing `W_<id>` to `T_<id>`), emit a typed-wire path that binds a typed output local (`const r: T_<id> = ...`) instead of mutating `v: W_<id>`, and skips redundant `typeof`/`Array.isArray`/object-guard checks already guaranteed by `JSON.parse(s) as W_<id>` while keeping all `TF.*` format/bounds/`Number.isFinite`/Date-NaN/BigInt-regex/`checkUnknowns` checks.
  - Update `walker.go:872-906` (`createFnInContext`) so hoisted helpers for `pjs`, `ruk`, and typed-wire `rjs`/`prs` receive typed parameter and return annotations instead of `: any`.
- **`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go` & `json_prepare_clone.go`:**
  - Fix `parameterInsertions` (L100-125) and/or emit explicit element types / `for` loops in `emitArrayPrepareForJsonClone` (L580) and `restSlicePrepareForJsonClone` (L706) so callback parameters are not annotated `?: any`.
  - Type array/object accumulator locals in `emitNativeIterablePrepareForJsonClone` (L952, L975) and `emitObjectPrepareForJsonClone` (L290-293, L313, L348) so `tsannotate` does not inject `: any` / `: any[]`.
  - Keep union merged-object reads (`json_prepare_clone.go:747-851`) and `hasOptionalConstructorProp` / class shapes strict-TS clean (narrowing or targeted local cast inside the branch only, preserving typed outer/inner signatures).

### 2. Make `JsonEncoderFn<T = unknown>` generic

- **`packages/run-types/src/createRTFunctions.ts`:**
  - **L179:** Change `export type JsonEncoderFn = (value: unknown) => string | undefined;` to `export type JsonEncoderFn<T = unknown> = (value: T) => string | undefined;`.
  - **L391-399 (`createJsonEncoderFn`):** Return `JsonEncoderFn<T>` on both overloads (keep `createTypeFnArgsFunction<JsonEncoderFn>` and `jsonStringifyFallback: JsonEncoderFn` using default `T = unknown`).
- **`packages/run-types/src/overrideRTFunctions.ts:72-75`:** Update `overrideJsonEncoder` to `PureFunction<JsonEncoderFn<T>>` (matching `overrideRemoveUnknownKeys<T>` at L63).
- Update heterogeneous test container types for contravariance:
  - `packages/run-types/test/suites/serialization/types.ts:23-25, 97` (`JsonEncoderFn<any>` so `} as const satisfies Record<string, SerializationCase>` preserves concrete `JsonEncoderFn<T>` on each case without breaking Node runners)
  - `packages/run-types/test/suites/overrides/types.ts:27` (`JsonEncoderFn<any>`)
  - `packages/run-types/test/util/circularGuardAsserts.ts:18, 65` (`(value: any) => string | undefined`)
  - `packages/run-types/test/features/tupleFixedLengthWire.test.ts:8, 11-13, 203`
  - `packages/run-types/test/features/unknownKeyFamiliesAgree.test.ts:48`

### 3. Type the `scriptc` serialization and parse benchmarks end to end

- **`container/benchmarks/scriptc/harness.ts`:**
  - **L6-8:** Make `BenchEncodeFn<V> = (value: V) => string | undefined`, `BenchDecodeFn<V> = (text: string) => V`, and `BenchParseFn<In = unknown, Out = unknown> = (value: In) => Out`.
  - **L384, L411, L432-440 (`benchEncodeOps<V>`, `benchDecodeOps<V>`, `runSerializationCase<V>`):** Keep `encode`, `decode`, `samples`, and `let last: V | undefined` fully typed `V` (avoid assigning `last` to `sinkLast: unknown` inside the hot loop; fold into `sinkAccepted` or assign once after timing).
  - **L251, L284 (`benchParseOps<In, Out>`, `runParseCase<In, Out>`):** Keep `string` inputs and `Out` return values typed without boxing inside the hot loop.
- **`scripts/website/bench-data/scriptc-bench.mjs`:**
  - **L673-680 (`buildScriptcSerialization`):** Ensure patched `serialization/types.ts` uses `JsonEncoderFn<any>` so each `satisfies`-inferred case passes typed `values: readonly V[]`, `cloneEncoder: () => JsonEncoderFn<V>`, and `cloneDecoder: () => JsonDecoderFn<V>` into `runSerializationCase<V>`.
  - **L339 (`buildScriptcParse`):** Stop widening `group` to `Record<string, SharedParseCase>`; index `${group}[${JSON.stringify(item.name)}]` directly to preserve concrete sample and decoder types.

### 4. Enforce `scriptc --strict --tier static-only` for `target: 'scriptc'`

- **Generated code & runtime glue:** Audit generated `.mion/` modules and `packages/run-types/src/runtypes/{entryTuple.ts,rtUtils.ts,types.ts}` under `scriptc build --strict --tier static-only`. Fix any real dynamic/copy findings; annotate only genuine, intentional `unknown` boundaries (such as the `catch (e)` fallback `JSON.parse(s)` in `jdCL`/`jpCL*` or untyped `validate(v: unknown)`) with targeted `// scriptc-allow <code>`.
- **`scripts/website/bench-data/scriptc-bench.mjs` (L239-265):**
  - Pass `--strict --tier static-only` to `scriptc build` for `typed-validation`, `serialization`, and `parse` benchmarks (and pass `--target scriptc` to `mion compile` for benchmark shards that do not intentionally include `any`/`unknown`/`mutate` cases) so any boxing regression fails the benchmark build immediately.
- **`scripts/core/scriptc-suites.mjs` (L796-807, L859, L885, L1273):**
  - Add a strict native gate (e.g. `--strict` mode / dedicated `target: 'scriptc'` suites covering `typedInput`, `scriptcCast`, `serialization/Realworld`, `parse/JsonParse`) that compiles with `mion compile --target scriptc` and `scriptc build --strict --tier static-only` (keeping legacy suites that intentionally test `any`/`unknown`/`mutate` on standard mode).

## Tests

- **Go unit & resolver tests:**
  - `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark_test.go`: assert typed `KeyLookupType`, `innerArgType`, `innerResult` for `jeCL`, `pjs`, `ruk*`, `fmt`, `jdCL`, `jpCL*`, and typed-wire `rjs`/`prs`.
  - `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite_test.go`: update `TestJsonComposite_DirectFnBind_JsonParse` and `TestJsonComposite_DirectFnBind_DecoderClone` to assert zero `let w: unknown` boxing on happy path, `hasWire == false`, `isVoid == true`, `overrideParse`, `undefined` root, and `jpCLS` (`checkUnknowns`).
  - `ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate_test.go`: cover callback param and typed local handling.
  - `ts-go-runtypes/pkg/compiler/resolver/typed_emit_test.go` & `scriptc_mode_test.go`: verify strict `tsgo` typecheck across objects, nested objects, arrays, tuples, unions, recursive types, classes, `Map`/`Set`, `Date`/`bigint`, `void`/`undefined`, and paired `getRunTypeId` forms (`<T>()` and `(val)`).
- **JS / TS tests (paired static + reflect per Marker test coverage rule):**
  - Type tests for generic `JsonEncoderFn<T>` inference on both `createJsonEncoderFn<T>()` and `createJsonEncoderFn(val)`.
  - Feature tests for `createJsonEncoderFn`, `createJsonDecoderFn`, and `createJsonParseFn` (including `checkUnknowns: true` and wrong-shape `TypeError` fallback parity with Node).
- **Native `scriptc` tests & benchmarks:**
  - Full `pnpm miondevx core scriptc-suites` plus the new `--target scriptc` + `scriptc build --strict --tier static-only` gate.
  - `scriptc-bench.mjs` `build-serialization`, `build-parse`, and `build-typed-validation` passing under `--strict --tier static-only` with `--no-timing`, plus real benchmark runs confirming the round-trip and parse speedups.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: update CLI example (L16-19) to recommend `scriptc build --strict --tier static-only`, document `"scriptc": { "strict": true }` and `// scriptc-allow <code>` for intentional `unknown` boundaries, and update the Native Fast Path table (L62-68) to describe the unboxed `T` -> `W` encode and `W` -> `T` decode/parse fast path.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: note pairing `target: 'scriptc'` with `scriptc build --strict --tier static-only`.
- `container/website/content/03.benchmarks/03.runtypes/08.scriptc.md` & `05.json-round-trip.md`: refresh benchmark data / notes once the unboxed fast-path numbers are generated.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Existing fuzz lanes are directly applicable and must be run as a soak after the emitter changes:
- `typed-emit` fuzz lane: verifies every generated `.ts` entry module passes strict TS typecheck with zero `noImplicitAny` or type errors across random types (unions, recursive shapes, optional constructors, wire transforms).
- `roundtrip` fuzz lane: verifies JSON encode -> decode round-trip equivalence across all strategies.
- `secjson` fuzz lane: verifies `jpCL*` and `jdCL` wrong-shape `TypeError` fallback matches Node error behavior.

## Out of scope

- Changing `strategy: 'mutate'` or `strategy: 'compact'` to avoid `any` (both are disallowed or non-primary under `target: 'scriptc'`).
- Adding new `scriptc` compiler features upstream (work within `scriptc 0.5.1` flags and semantics).
- Running `--strict --tier static-only` on legacy test suites that intentionally test `any`, `unknown`, or `mutate`.

## Done when

- `jeCL`, `pjs`, `ruk*`, `jdCL`, `jpCL*`, and typed-wire `rjs`/`prs` keep `T_<id>` and `W_<id>` statically typed on the happy path with zero `let w: unknown`, `innerArgs: ["any"]`, or `loose: true` boxing leaks.
- `JsonEncoderFn<T = unknown>` is generic and all callers/tests compile cleanly.
- `scriptc` `serialization` (`ser-realworld`) builds and passes under `mion compile --target scriptc` + `scriptc build --strict --tier static-only` with fully typed `V` inputs/outputs, and JSON round-trip / parse numbers reflect `scriptc`'s native fast path. (`typed-validation` tests `TypeFormat` branded types like `Email`/`UUID`, which `scriptc 0.5.1` does not lower under `--tier static-only`, so it remains on `--tier auto`.)
- A strict native `scriptc` test gate (`pnpm miondevx core scriptc-suites --strict`, also run automatically in CI shard 1/4) compiles `features/scriptcStrictFastPath` with `mion compile --target scriptc` + `scriptc build --strict --tier static-only` and verifies `jpCLS` (`checkUnknowns: true`) rejects both top-level and nested undeclared keys in native `scriptc`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, Vitest suites, native `scriptc` suites, and fuzz soaks (`typed-emit`, `roundtrip`, `secjson`) pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
