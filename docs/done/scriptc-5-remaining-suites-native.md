---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# scriptc step 5: the remaining suites run native

## Problem

RunTypes must work when compiled by scriptc (TypeScript to a native binary). Every suite under
`packages/run-types/test/suites/` must run in node and as a scriptc binary and pass the same tests.

After validation, JSON, and formats, 5 suite directories remained (31 test files):
`cloning/` (16), `overrides/` (1), `id-integrity/` (4), `value-first-define/` (1), and `mocking/` (9).

Note: `packages/run-types/test/features/` (128 files) and the `--fixed-tuples` pass were split out into a separate
follow-up task so this change lands all 98 `test/suites/` files cleanly first.

## What shipped

### 1. Lane infrastructure (`scripts/core/scriptc-suites.mjs`, `scripts/lib/scriptc-compare.mjs`, `packages/run-types/test/util/nativeRunner.ts`)

- Extended `nativeRunner.ts` with lifecycle hooks (`beforeAll`, `afterAll`, `beforeEach`, `afterEach`), `test` alias,
  `it.skip`, `it.each`, asymmetric matchers (`objectContaining`, `arrayContaining`, `stringContaining`, `any`),
  additional matchers (`toStrictEqual`, `toMatchObject`, `toBeTruthy`, `toBeFalsy`, `toHaveProperty`,
  `toContainEqual`, `toBeCloseTo`, negated twins), `lengthOf` without array-to-object cast, `FIXED_TUPLES` inject
  hook, and comma-separated `--suite` filtering.
- Added global Vitest import injection in `rewriteSuiteSource`, `cloning/` case flag prefix extraction, `JS_ONLY_FILES`
  enforcement (`findCoverageProblems`, covering 100% of `test/suites/`), and consolidated end-of-run summary output
  grouped by skip reason (`summarizeRun`, `formatRunSummary`).
- Added unit tests in `packages/devtools/test/scriptc-compare.test.ts` and
  `packages/devtools/test/scriptc-suites-rewrite.test.ts`.

### 2. Emitter fixes

- `ts-go-runtypes/pkg/cachegen/typefunctions/json_prepare_clone.go` + `remove_unknown_keys.go`:
  - Typed `_r` accumulator locals with `T_<id>` for `ruk`/`ruks`/`rukr` families (`cloneTypeAnn`), eliminating SC1090
    on optional property writes.
  - Emitted `for (const ... of ...)` loops instead of `Array.from(v, mapper)` for transformed `Map`/`Set` clones,
    eliminating SC2020.
  - Added unit tests in `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark_test.go`.
- `ts-go-runtypes/pkg/compiler/resolver/overrides.go`:
  - Hollowed override callbacks to `(() => {}) as any` (instead of `null as any`) in typed emit mode so scriptc's
    runtime type check sees a function for `PureFunction<...>` parameters.
  - Added unit test `TestOverride_TypedEmitHollowsToEmptyArrow` in `overrides_test.go`.

### 3. Remaining suites (all 98 `test/suites/` files covered)

- **cloning/** (16 suites): 168 passed natively, 5 `no-run` (`Object.create(proto)` class clones), 12 `no-compile`
  (8 Temporal, 2 URL, 1 optional tuple, 1 `Set<void>`).
- **overrides/** (`overrides/overrides`): 34 passed natively, 2 `no-run` (mutate-mode JSON prepare on `Date` field).
- **value-first-define/** (`value-first-define/valueFirst`): split validate forms into per-form `it()` tests; 54 passed
  natively, 38 `no-run` (deserialize `new Function`), 5 `no-compile` (Temporal).
- **mocking/** (9 suites): 86 passed natively, 1 `no-run` (`Object.isFrozen`), 2 `no-compile` (1 Temporal, 1 module
  namespace dynamic key read on `GEN`).
- **id-integrity/** (4 suites): `distinctness` runs standalone (7/7 passed); `dataonly`, `validators`, and
  `serializers` piggyback onto the existing validation/serialization binaries during full runs (zero extra LLVM builds)
  and fall back to table batches when run standalone.

### 4. Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: added "Building with scriptc" section
  and updated "Native Build Limits".
- `container/website/content/01.rpc/07.devtools/03.cli.md`: linked `--emit-mode ts` row to the new section.
- `.agents/docs/testing.md`: documented coverage enforcement, `id-integrity` piggybacking, and summary output.
