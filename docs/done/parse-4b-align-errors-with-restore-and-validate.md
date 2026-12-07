---
type: feature
spec: full-plan
status: done
created: 2026-12-07
---

# Parse phase 4b: align errors 1-to-1 with `restoreFromJson` + `validate`

## Problem

`parse` currently introduces a second error class beside `ValidationError` and maps wire mismatches to it while mapping some `restoreFromJson` throws (`URL`, `Temporal.*`) to `ValidationError`. That creates a divergence from `restoreFromJson` + `validate` and adds an extra public error class.

Align `parse` to match `restoreFromJson` + `validate` 1-to-1 (only failing fast on the first error, see `docs/parse.md`):
- Remove the extra decode error class completely (no trace left anywhere per `AGENTS.md`).
- Keep only `ValidationError` for everything `validate(restored) === false` rejects (including wrong wire `typeof`, missing required keys, wrong literal/enum, non-array/non-object, invalid `Date`, non-digit `bigint`, formats, `contains`, `patternProperties`, `propertyNames`, `checkUnknowns`, `checkUnionUnknowns`).
- For deserialization throws, emit the **exact same** throws as `restoreFromJson`:
  - Invalid union envelope / index: `flatUnionDecodeErrorVar` / `unionDecodeThrow` (`Error('[mion] Can not json decode union: invalid union index ' + idx)`).
  - `fixedTuples` wrong length or non-array rest slot: `tupleWireErrorVar` (`Error('[mion] Can not json decode tuple: ...')`).
  - Unsafe object key: `unsafeKeyThrow` (`Error('[mion] Unsafe property name: ' + key)`).
  - Invalid `URL` string: let `new URL(v)` throw its native `TypeError` directly (no `try/catch`).
  - Invalid `Temporal.*` string: let `Temporal.X.from(v)` throw its native `RangeError` / `TypeError` directly (no `try/catch`).
  - Custom class serializer `deserialize`: propagate whatever error it throws.
- Simplify `oracle.ts` to literally `restoreFromJson` + `validate` (zero error-classification heuristics).

## Plan

### 1. Remove extra decode error class (`packages/run-types/`)
- `packages/run-types/src/runtypes/parseErrors.ts`: delete the extra decode error class, keeping only `ValidationError`.
- `packages/run-types/src/index.ts`: remove its export (keep `ValidationError`).
- `packages/run-types/src/runtypes/rtUtils.ts`: remove its factory helper (keep `validationError(expected?: string)`).
- Sweep the entire repo (excluding `docs/done/` and `CHANGELOG.md`) to ensure zero remaining references.

### 2. Align `ParseEmitter` and `restoreFromJson` (`ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`, `parse_union.go`, `json_restore.go`, `union_flat.go`)
- Replace all wire-type / literal / enum / missing-key / non-array / non-object / tuple-length (non-fixedTuples) / Map-entry throws with `utl.validationError('<kind>')`.
- For the 5 `restoreFromJson` throws, emit the exact same code as `json_restore.go` / `union_flat.go` / `unsafe_keys.go`:
  - Enveloped union bad envelope or invalid index -> `throw new Error(fuDecErr + <idx>)` (using `flatUnionDecodeErrorVar(ctx)` / `unionDecodeThrow`).
  - `fixedTuples` reshaped tuple wrong length or non-array rest slot -> `throw new Error(tuErr)` (using `tupleWireErrorVar(ctx)`).
  - Unsafe property key -> `unsafeKeyThrow(keyVar)` directly (no catch/rethrow wrapper).
  - `SubKindUrl` -> `if (typeof v !== 'string') throw utl.validationError('URL'); v = new URL(v);` (let native `TypeError` propagate).
  - `Temporal.*` -> `if (typeof v !== 'string') throw utl.validationError(info.Builtin); v = <info.Builtin>.from(v);` (let native `RangeError`/`TypeError` propagate).
  - `KindUndefined` / `KindVoid` -> emit `v = undefined;`, matching `restoreFromJson` + `validate`.
- Align `restoreFromJson` wire-shape guards so `restoreFromJson` leaves malformed wire shapes untouched for `validate` (matching `parse`):
  - `json_restore.go` (`emitNativeIterableRestoreFromJson`): guard Map entry shape (`!Array.isArray(v[i]) || v[i].length !== 2`) before converting to `new Map(v)`.
  - `union_flat.go` (`emitEnvelopedUnionRestore`): guard keyed merged-object restore with `unknownKeysObjectGuard` so non-object payloads stay untouched for `validate`.

### 3. Simplify `oracle.ts` and update Phase 0-4 tests
- `packages/run-types/test/suites/parse/oracle.ts`:
  - `createReferenceParse(restore, validate)`:
    ```ts
    export function createReferenceParse<T>(restore: RestoreFromJsonFn<T>, validate: ValidateFn<T>): ParseFn<T> {
      return (input: unknown) => {
        const restored = restore(deepCloneForRoundTrip(input));
        if (!validate(restored)) throw new ValidationError();
        return restored;
      };
    }
    ```
  - `assertParseMatchesOracle(parseFn, oracleFn, input)`:
    - On success: deep-equal values + input immutability under `clone`.
    - On `ValidationError`: both throw `ValidationError`.
    - On any other thrown error (decode throw): both throw an error of the same class/constructor and message (e.g. `Error` with `[mion] ...`, `TypeError` for `URL`, `RangeError` for `Temporal.*`).
- Update all Go tests (`parse_atomic_test.go`, `parse_array_test.go`, `parse_object_test.go`, `parse_union_test.go`, `union_flat_compact_test.go`) and JS tests (`Plumbing.test.ts`, `Atomic.test.ts`, `DateTime.test.ts`, `TemplateLiteral.test.ts`, `Array.test.ts`, `Tuple.test.ts`, `Iterables.test.ts`, `Object.test.ts`, `Records.test.ts`, `Union.test.ts`) to use the simplified `createReferenceParse(restore, validate)` oracle.

## Tests

- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` and `go vet`.
- JS: rebuild `mion-bin/mion`, run `packages/run-types/test/suites/parse/` (standard + `fixedTuples`), `pnpm run lint`, `pnpm run check-format`.
- Refreshed `container/website/site-layers/shared/app/data/client-size.json` (`64562 -> 64352` minified, `21434 -> 21384` gzipped; PR carries `pre-publish-e2e` and `website` labels).

## Docs

Docs: none, because `parse` is not yet publicly documented on the website.

## Fuzzing

Deferred to Phase 7.

## Out of scope

- Recursive / circular types (Phase 5), `mutate` / `compact` (Phase 6), `createJsonParseFn` / `scriptc` / website docs (Phase 7).
- Reviewing `@mionjs/core`'s dependency on `@mionjs/run-types` (separate follow-up after Phase 7).

## Done when

- The extra decode error class is completely removed with zero remaining references outside `docs/done/` and `CHANGELOG.md`.
- `parse` throws the exact same decode errors as `restoreFromJson` and throws `ValidationError` for everything `validate` rejects.
- `oracle.ts` uses `restoreFromJson` + `validate` directly with zero heuristics, and all Phase 0-4 suites pass against it.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests (including `fixedTuples`) are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
