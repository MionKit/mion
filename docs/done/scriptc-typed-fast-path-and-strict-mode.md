---
type: fix
spec: full-plan
status: done
created: 2026-12-10
---

# Eliminate `any`/`unknown` boxing in `scriptc` JSON/parse fast paths and enforce `--strict --tier static-only`

## Problem

Even with typed wire casts (`JSON.parse(s) as W_<id>`), `scriptc` JSON round-trip and parse paths
boxed native structs into dynamic `any`/`unknown` values at every hop:

1. **Immediate boxing after `JSON.parse(s) as W_<id>`** (`json_composite.go`):
   `jdCL` (`jsonDecoder` clone) and `jpCL*` (`jsonParseClone*`) assigned the typed wire struct to
   `let w: unknown` before passing `w` to `rjsFn(w)` / `pFn(w)` (or returning `w` when elided).
2. **Untyped inner codec signatures & cache lookups** (`tsmark.go`, `json_composite.go`):
   - `sigEncoder` (`jeCL`), `sigToJsonClone` (`pjs`), and `sigSameType` (`ruk*`) emitted `innerArgs: ["any"]`.
   - `sigToJsonClone`, `sigSameType`, `sigFromJson`, and `sigDecoder` (`jdCL`, `jpCL*`) set `loose: true`.
   - `KeyLookupType` fell through to `(v: any, ...rest: any[]) => ...` for every non-`typedInput` family.
   - `jsonEncoder` emitted `function <entryKey>(v: any)` so `JSON.stringify(...)` ran `scriptc`'s dynamic serializer.
3. **Helper/annotator `any` injection** (`tsannotate.go`, `walker.go`):
   - Shipped JS pure-function helpers lacked `// scriptc-allow` pragmas when `tsannotate` injected `: any`.
   - `walker.createFnInContext` only typed hoisted helpers when `w.TypedInput()` was true.
4. **Public `JsonEncoderFn` was untyped** (`packages/run-types/src/createRTFunctions.ts`):
   `export type JsonEncoderFn = (value: unknown) => string | undefined;` erased `T` at every call site.
5. **Benchmark harness and serialization suite erased types** (`container/benchmarks/scriptc/harness.ts`, `scripts/website/bench-data/scriptc-bench.mjs`).
6. **No compile-time guard against dynamic regressions in `scriptc`**:
   `scriptc build` ran without `--strict --tier static-only`, so `SC6107`/`SC6101`/`SC6001` regressions slipped in silently.

## What Shipped

### 1. Keep `T_<id>` and `W_<id>` statically typed in Go emitters

- **`ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`:**
  - Updated `sigEncoder` (`jeCL` / `jeMU` / `jeCO`), `sigToJsonClone` (`pjs`), `sigSameType` (`ruk`, `ruks`, `rukr`), and `sigDecoder` (`jdCL`, `jpCL`, `jpCLS`, `jpCLU`) to keep `%T`/`%W` typed on the happy path.
  - Kept `fmt` on its own `sigFormat` (`innerArgs: ["any"]`, `loose: true`) because format transforms mutate/coerce dynamic inputs.
  - Updated `KeyLookupType` to emit typed `(v: %T) => %W` / `(v: %T) => %T` / `(v: %W) => %T` for `pjs`, `ruk*`, and typed-wire `rjs`/`prs`/`prst`/`pruk` lookups.
- **`ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go`:**
  - `resolve` / `resolveWith` use typed `KeyLookupType(key)` for `pjsFn`, `rjsTypedFn`, and `pTypedFn`, degrading only when `!hasWire` or `isVoid` requires it.
  - `jsonEncoder` emits `function <entryKey>(v: T_<id>): string | undefined`.
  - `jdCL` and `jpCL*` share `typedParseBody`, removing `let w: unknown` and routing the happy path through `JSON.parse(s) as W_<id>` with a `TypeError` catch fallback to the plain `unknown` path.
  - Verified in native `scriptc 0.5.1` (`features/scriptcStrictFastPath`) that `JSON.parse(s) as W_<id>` does NOT strip undeclared keys, so `jpCLS` keeps `as W_<id>` and rejects both top-level and nested undeclared keys accurately.
- **Typed-wire `restoreFromJsonClone` & `parseClone` (`typed_wire.go`, `json_restore_clone.go`, `parse.go`, `walker.go`, `operations/`):**
  - Added `typed_wire.go` emitting non-mutating `W_<id> -> T_<id>` restore and parse bodies (objects, arrays, fixed tuples, scalar/literal unions, `Date`, `BigInt`, bigint literals, `URL`, `Temporal`, `Map`, `Set`, `TF.*` formats, `checkUnknowns: true`).
  - Added `Walker.useLooseInner()` (using `reflection.WalkGraph`) to fall back cleanly to loose `: any` + `// scriptc-allow SC6101 SC6107` only on shapes TS/scriptc cannot type statically (unions, index signatures, and non-data members in `ruk*`).
  - Updated `walker.go` (`createFnInContext`) to type hoisted helpers for `pjs`, `ruk*`, and typed-wire `rjs`/`prs`.
- **`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go` & `purefunctions/typedcode.go`:**
  - Added `tsannotate.FunctionAllowDynamic` so shipped JS pure-function helpers (`_countEnumKeys`, `_hasUnknownKeysFromArray`) receive `// scriptc-allow SC6101 SC6107` inside their function blocks.

### 2. Make `JsonEncoderFn<T = unknown>` generic

- **`packages/run-types/src/createRTFunctions.ts`:** Changed `JsonEncoderFn<T = unknown> = (value: T) => string | undefined` and returned `JsonEncoderFn<T>` from both `createJsonEncoderFn` overloads.
- **`packages/run-types/src/overrideRTFunctions.ts`:** Updated `overrideJsonEncoder` to `PureFunction<JsonEncoderFn<T>>`.
- Updated contravariant heterogeneous test containers (`serialization/types.ts`, `serialization/Atomic.ts`, `overrides/types.ts`, `circularGuardAsserts.ts`, `tupleFixedLengthWire.test.ts`, `unknownKeyFamiliesAgree.test.ts`, `jsonShapeWire.test.ts`, `prototypeKeys.test.ts`, `tupleRestNotLastShortWire.test.ts`, `tupleWireModes.test.ts`, `unionDecodeAgree.test.ts`, `elisionRunner.ts`, `typedEmitFuzz.ts`, `fuzzOracle.ts`, `parse/oracle.ts`, `packages/core/test/error-class-serializers.spec.ts`).

### 3. Type the `scriptc` serialization and parse benchmarks end to end

- **`container/benchmarks/scriptc/harness.ts`:** Made `BenchEncodeFn<V>`, `BenchDecodeFn<V>`, `BenchParseFn<In, Out>`, `benchEncodeOps<V>`, `benchDecodeOps<V>`, `runSerializationCase<Enc, Dec>`, `benchParseOps<In, Out>`, and `runParseCase<In, Out>` generic and unboxed hot-loop counters.
- **`scripts/website/bench-data/scriptc-bench.mjs`:** Preserved concrete types in `buildScriptcSerialization` and `buildScriptcParse`; enabled `mion compile --target scriptc` + `scriptc build --strict --tier static-only` on `ser-realworld` (`REALWORLD` serialization shard). (`typed-validation` and `parse` test `TF.*` branded `TypeFormat` types which `scriptc 0.5.1` rejects with `SC2009` under `--tier static-only`, so they remain on `--tier auto`.)

### 4. Enforce `scriptc --strict --tier static-only` for `target: 'scriptc'`

- Audited generated `.mion/` modules and `packages/run-types/src/` runtime glue under `scriptc build --strict --tier static-only`, fixing real `SC2009`/`SC6001`/`SC6104` issues and placing targeted `// scriptc-allow` pragmas only on genuine dynamic setup/plumbing boundaries.
- Added `STRICT_SCRIPTC_SUITES` (`features/scriptcStrictFastPath`) and `--strict` CLI flag to `scripts/core/scriptc-suites.mjs` and `scripts/lib/devx-registry.mjs` (runs automatically in CI shard 1/4).

## Tests

- **Go unit & resolver tests:**
  - `ts-go-runtypes/pkg/cachegen/typefunctions/typed_wire_test.go`: `ReflectionKind` coverage for `emitTypedWireRestore` and `emitTypedWireParseKind`, `KindUndefined` restore, fallback `TypedInputOption` clearing for rest tuples / non-scalar unions / user classes, `utl.invalid` label parity, and `Walker.useLooseInner()`.
  - `ts-go-runtypes/pkg/cachegen/typefunctions/must_validate_json_test.go`: extended to cover `typedInput` (`W -> T`) variants of `restoreFromJsonClone`, `parseClone`, `parseCloneStrict`, and `parseCloneUnionKeys`.
  - `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark_test.go`, `json_composite_test.go`, `tsannotate_test.go`, `operations/fnhash_test.go`, `purefunctions/typedcode_test.go`, `compiler/resolver/typed_emit_test.go`.
- **JS / TS & native `scriptc` tests:**
  - `packages/run-types/test/features/scriptcStrictFastPath.test.ts` (paired static `<T>()` + reflection `(val)` tests for `createJsonEncoderFn`, `createJsonDecoderFn`, `createJsonParseFn`, `checkUnknowns: true`, wrong-shape fallback, `typedInput: true`, `removeUnknownKeys`, `scriptcCast`, `undefined` slots, rest tuples, non-scalar unions, bigint literals, and `URL`).
  - `pnpm miondevx core scriptc-suites --strict` and `scriptc-bench.mjs` `build-serialization` / `build-parse` / `build-typed-validation`.
  - Fuzz soaks: `typedemit`, `roundtrip`, `secjson`.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: updated CLI example to recommend `scriptc build --strict --tier static-only`, documented `"scriptc": { "strict": true }` and `// scriptc-allow <code>`, and updated the Native Fast Path table.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: noted pairing `target: 'scriptc'` with `scriptc build --strict --tier static-only`.

## Out of scope

- Changing `strategy: 'mutate'` or `strategy: 'compact'` to avoid `any`.
- Adding new `scriptc` compiler features upstream (including `TypeFormat` branded types under `--tier static-only`, which `scriptc 0.5.1` rejects with `SC2009`).
- Running `--strict --tier static-only` on legacy suites or `TypeFormat`-heavy benchmark shards (`typed-validation`, `parse`).
- Refreshing published website benchmark charts (`08.scriptc.md`, `05.json-round-trip.md`), which is handled by the `bench-report` CI pipeline.

## Done when

- `jeCL`, `pjs`, `ruk*`, `jdCL`, `jpCL*`, and typed-wire `rjs`/`prs` keep `T_<id>` and `W_<id>` statically typed on the happy path with zero `let w: unknown` boxing leaks (using `useLooseInner()` only for unions, index signatures, and non-data members).
- `JsonEncoderFn<T = unknown>` is generic and all callers/tests compile cleanly.
- `scriptc` `serialization` (`ser-realworld`) builds and passes under `mion compile --target scriptc` + `scriptc build --strict --tier static-only` with fully typed `V` inputs/outputs.
- `pnpm miondevx core scriptc-suites --strict` compiles `features/scriptcStrictFastPath` with `mion compile --target scriptc` + `scriptc build --strict --tier static-only` and verifies `jpCLS` (`checkUnknowns: true`) rejects top-level and nested undeclared keys in native `scriptc`.
- `pnpm run lint`, `pnpm run check-format`, Go tests, Vitest suites, native `scriptc` strict suite, and fuzz soaks (`typedemit`, `roundtrip`, `secjson`) pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
