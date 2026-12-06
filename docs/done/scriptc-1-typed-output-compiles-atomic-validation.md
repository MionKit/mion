---
type: feature
spec: full-plan
status: ready
created: 2026-12-06
---

# scriptc step 1: the typed output compiles, `validation / Atomic` runs native

## Problem

scriptc (Vercel Labs, npm `scriptc`) compiles TypeScript to a native binary. It has no JavaScript engine inside:
types decide the memory layout, and `new Function` throws. RunTypes already has `emitMode: 'ts'`, which writes the
generated functions as typed `.ts` modules for such a compiler. Today that output does not compile with scriptc.

Goal of the whole effort: RunTypes works when compiled by scriptc. Every existing suite runs twice, in node and as
a scriptc binary, and passes the same tests. Speed work comes later. Rules agreed with the user:

- Grow `emitMode: 'ts'`. No new emit mode, no second generator, no second wire format.
- Typed parameters and return types are enough. Function bodies keep working on `any`.
- Validators keep `unknown` input (scriptc runs them on its slower checked path, which is fine for now).
- `new Function` stays in the runtime. It only must not run in a native build.
- Order of work: atomic types, arrays, simple interfaces, circular types, unions.

This step proves the whole chain on ONE suite, `packages/run-types/test/suites/validation/Atomic.ts`: dependency,
typed output shape, runtime source, a lane that builds and runs the binary, and the two skip flags.

### Measured (Linux x64, 2026-12-06)

Before, on scriptc 0.5.0:

`mion compile --emit-mode ts` over a copy of run-types `src` plus the Atomic validation suite, then
`scriptc coverage <out>/test/suites/validation/Atomic.test.ts`: 3749 statements, 95% compile, 187 blockers.

| Where | Blockers | Cause |
| --- | --- | --- |
| generated modules | 53 | the entry array type (`FnTypeTuple` and friends) does not compile |
| run-types `src` | 156 | about half from the marker slot types, the rest listed in Plan 4 |
| suite + assert files | 21 | case table typing, `deserialize*` helpers, the runner |

Re-measured on scriptc 0.5.1 (the pinned version): the same output from `main` stops before the count. scriptc
now type-checks first and refuses 20 errors, every one the several-function `createStandardSchema` slot (`any[]`
passed to a slot typed `string`). After this change, on 0.5.1: 4489 statements, 99% compile, 0 blockers on the
path the suite runs (1 statement fails in code it never reaches).

Facts the plan rests on, each from a small program run in node and scriptc:

- Today's function shape compiles as is: factory taking `utl`, dependencies looked up by key, body on `any`.
- An entry written as an object with an interface type compiles. The mixed array (optional slots, a function slot
  returning more arrays) does not: `values of type 'readonly [string, EntryDepsThunk | undefined, …]' cannot be
  compiled`.
- A function held as `(...args: any[]) => any` and cast to a narrower signature is refused. Held as `unknown` and
  cast, it compiles.
- `string & {brand}` on a value that really is a string compiles and behaves as a string.
- The marker slots are typed `string & {brand}` but the build puts the entry in them, not a string. scriptc checks
  it at run time: `expected string | undefined at $, got object`.
- `new Function(...) as SomeFn` is a build error. `const made: unknown = new Function(...); return made as SomeFn`
  builds, also with `--tier static-only`, and throws `EvalError` only when it runs.
- `node:test` and `node:assert` work inside the binary. vitest does not.
- Node 26 cannot run the suite files by type stripping: they declare `enum`s, and the transform flag is gone.
- Install size is about 680 MB. `clang` is the linker.

## Plan

### 1. Dependency

- Root `package.json` devDependencies (:76-111, exact pin): `scriptc` at the latest release.
- `pnpm-workspace.yaml`:
  - `allowBuilds` (:11-17): `scriptc: true`, with a bullet in the comment block (its install script fetches the
    native compiler for the host).
  - `minimumReleaseAgeExclude` (:73 on): `'scriptc'` and `'@scriptc/*'`, unversioned, with a paragraph in the
    prose block above (:38-72): scriptc is in beta, releases several times a week, and this repo follows the latest
    one. Check the scoped glob is honored in the root file (it is used in the container policy files).
- `clang` becomes a required host tool:
  - `SETUP.md:68-74` table row.
  - `.agents/skills/ts-runtypes-setup/setup.sh` (`check_dep` list near :57-62) and an `install_clang` in each
    `pm/*.sh`.
  - `.claude/hooks/session-start.sh` (one line after :41, same `pass` / `miss` pattern).
- No new env var is needed. If one is added, it goes in `scripts/lib/env.mjs` (`.agents/docs/env-vars.md`).

### 2. Marker slot types say what the build injects

`packages/run-types/src/markers.ts`: `InjectRunTypeId<T>` (:19) and `InjectTypeFnArgs<T, F1…>` (:72-89) are
declared `string & {brand}`. The file's own comment (:13-17) says the injected value is the entry, not a string.

- Declare both as the entry type intersected with the same brand members. Keep the brand property NAMES: the Go
  scanner finds a slot by them (`ts-go-runtypes/pkg/compiler/marker/marker.go:130,135-136`, `DetectAny` :252).
  Checked: with the declared type changed to an object shape, the scanner rewrote the same 48 call sites and wrote
  the same 145 modules.
- A slot naming several functions holds an array of entries, one per name (`entryTupleAt`,
  `src/runtypes/entryTuple.ts:633`). The type must cover that case. Today's typed output does not type-check there:
  `createStandardSchema<T>(undefined, undefined, [__rt_a, __rt_b, __rt_c])` passes `any[]` to a string slot.
- Sites that read the slot as a string today (they fail to type-check once the type changes):
  `src/formats/scalars.ts:41,61,81,101,121`, `src/formats/string/stringFormats.ts:886`,
  `src/runtypes/classSerializerRegistry.ts:104` (a manual call may pass a bare type id: type that as its own
  `string` arm).
- Builder overloads share one parameter between "params object" and "injected entry" and tell them apart with
  `typeof x === 'object'` plus `Array.isArray` (`stringFormats.ts:731-734`, `scalars.ts:40`, `builders/compose.ts`).
  Both are objects once entries are objects: tell them apart by a field only an entry has.
- Other packages use the two types (`packages/core/src/runtypes/mionAdapter.ts`, the three
  `packages/drizzle-orm-*-core/src/{table,drizzle}.ts`). `pnpm run lint` finds every site.
- Markers whose value really is a string (`InjectPureFnId`, `InjectBatchId`, `InjectBuildVersion`, …) do not change.

### 3. Entries are objects in typed mode

- Go side, `ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go`: `renderModule` (:497), `renderBundle`
  (:570), `kindSlot` (:651), `tupleTypes` (:680), `tupleAnnotation` (:690), `tupleCheck` (:698). In typed mode
  each of the six entry kinds is written as an object literal with named members, exported with its interface type.
  The `: any` export annotation goes away (it existed because no array type was assignable to the string marker).
- JS side, `packages/run-types/src/runtypes/entryTuple.ts`: the array types (:239-255), `tupleToRecord` (:304),
  the register functions (:513, :578). The runtime accepts both forms: an array goes through `tupleToRecord` as
  today, an object is used directly. Export the interface types from `src/runtime/index.ts` beside the array ones.
- Unchanged: the code string, the factory, key and dependency names, and the array form in the three JS modes.
- Dependency functions are held as `unknown` in the registry and cast at the point of use.

### 4. Runtime source blockers

All found by `scriptc coverage` on run-types `src`. The array-reading code stays (other modes need it) and must
still compile. A warning about untyped values is not a blocker.

| File:line | scriptc says | Direction |
| --- | --- | --- |
| `runtypes/entryTuple.ts:306` | `readonly (keyof R)[].length` has no lowering | loop over a plain `string[]` |
| `runtypes/entryTuple.ts:526` | object spread over an index-signature shape | copy the fields by name |
| `runtypes/entryTuple.ts:633` | `EntryTuple \| undefined` value | follows from Plan 3 |
| `runtypes/entryTuple.ts:668` | variadic function cast to a narrower signature | hold as `unknown`, then cast |
| `runtypes/rtUtils.ts:63,164` | assignment to a non-variable (`(cache[k] as any) = undefined`) | assign without the cast |
| `runtypes/rtUtils.ts:253,273` | `new Function(...) as Fn` | through an `unknown` local, see Measured |
| `runtypes/rtUtils.ts:282` | `createRTFn.toString()` has no lowering | reach it only when no code string exists |
| `runtypes/classSerializerRegistry.ts:94-104` | marker type | Plan 2 |
| `mocking/mockType.ts:54` | function union conversion | hold as `unknown`, then cast |
| `builders/compose.ts:346` | optional capture that cannot be narrowed | copy to a local first |
| `builders/atomic.ts:27-38`, `builders/compose.ts:62-405`, `formats/scalars.ts:36-121` | marker type | Plan 2 |
| `formats/string/stringFormats.ts:739-900` (30 presets), `formats/string/credit-card-pure-fns.ts:60` | a generic function value returned by a generic factory | see below |

The string presets (`stringPresetBuilder` :719, `presetFormatBuilder` :728) return a callable interface whose
second overload has its own type parameter. scriptc compiles a generic function only as a declaration, a method or
a never-reassigned binding it can pin. A reduced copy of the pattern compiled, so first find the exact trigger.
One shape known to compile is a plain overloaded function declaration per preset over a shared implementation.
The public call shapes and the types they return must not change.

Every suite file imports builders, mocking and formats, so all rows above are needed before the first suite builds.

### 5. Suite files

- `test/suites/validation/Atomic.ts:1131` ends `as const satisfies Record<string, ValidationCase>`, so every case
  keeps its own type. `Object.values(ATOMIC)` passed to the assert helpers (`Atomic.test.ts:25-36`) is then a
  union scriptc cannot convert (12 blockers). Give the loop one case type without losing the `satisfies` check.
- `test/util/deserializeRTFunctions.ts:63,66`: same function-cast fixes as Plan 4.

### 6. The lane

New command `pnpm miondevx core scriptc-suites [--suite <name>] [--keep]`, script `scripts/core/scriptc-suites.mjs`,
modeled on `scripts/core/converted-suites.mjs` (registry row `scripts/lib/devx-registry.mjs:175-183`, dispatch
`scripts/miondevx.mjs:333`). The script holds the list of covered suites. Steps per run:

1. Copy the covered suite files and `test/util` into `packages/run-types/test/scriptc-suites/`, a sibling of
   `suites/` so relative imports still resolve. Gitignored, removed at the end unless `--keep`, excluded from
   `tsconfig.json` and from the `runtypes` vitest project like the `converted-*` trees.
2. Rewrite the copy (TypeScript AST, not text):
   - `from 'vitest'` becomes a local runner module.
   - Cases flagged `no-compile` are removed (below). Cases flagged `no-run` stay.
3. `mion compile --emit-mode ts` with its own tsconfig (`packages/run-types/tsconfig.scriptc.json`, modeled on
   `tsconfig.fixedTuples.json`) and its own `genDir`.
4. `scriptc build <suite>.test.ts -o <binary>` per suite. A build error fails the lane and prints scriptc's report.
5. Run the binary, read the `node:test` result per test name: passed, failed or skipped.
6. Node side: the same suites run in the `runtypes-ts` vitest project (JSON reporter). Add the covered suites to
   its `include` (`packages/run-types/vitest.ts-emit.config.ts:28`).
7. Compare by test name. Pass means all of:
   - every test node passes also passes in the binary, apart from flagged ones;
   - every `no-run` test is in the binary and reported skipped, and nothing else is skipped;
   - no `no-compile` test is in the binary, and the binary has no test node does not have.

   Print per suite: total, passed, skipped at run time, left out of the build.

Runner module (`test/util/nativeRunner.ts`), over `node:test` and `node:assert`:

- `describe` and `it` are functions that CALL the `node:test` ones. Re-exporting the bindings does not compile.
- `expect(value, message?)` with the matchers the suites use: `toBe`, `toEqual`, `toThrow`, `toBeDefined`,
  `toBeUndefined`, `toBeGreaterThan`, `toBeGreaterThanOrEqual`, `toBeLessThan`, `toBeLessThanOrEqual`,
  `toHaveLength`, `toBeInstanceOf`, `toBeTypeOf`, `toMatch`, `toContain`, and `not.` for `toBe`, `toEqual`,
  `toThrow`, `toMatch`.
- It must not sit under `node_modules` (node refuses to strip types there).

Skip flags. scriptc can fail a case in two different ways, and the two are marked and handled differently:

| Flag | Meaning | In the build | At run time | In node |
| --- | --- | --- | --- | --- |
| `no-compile` | scriptc cannot build the case's code | removed from the copy in step 2 | absent | runs |
| `no-run` | it builds, but cannot run or gives another result | compiled like any other | skipped | runs |

- Prefer `no-run`. The code is still built on every run, so the build keeps proving it compiles, and the test can
  be tried again without a rebuild. Use `no-compile` only when the build itself fails: one case that does not
  build would otherwise take the whole suite binary down with it.
- Both are one field on the case in its table: which of the two, a short reason, and the scriptc version it was
  measured on. Add it to the case types (`test/suites/validation/types.ts:49`).
- `no-run` is applied by the native runner: the test is registered as skipped, so it shows as skipped in the
  result, never as passed. The suite's loop needs a way to tell the runner about the case's flag; under vitest
  the flag does nothing. The binary takes a switch that runs the skipped tests anyway, so a flag can be rechecked
  after a scriptc upgrade without a rebuild.
- A form can carry a flag for every case. Today: the `deserialize*` forms are `no-run`. They rebuild a function
  from its code string (`test/util/deserializeRTFunctions.ts:66`), which builds but throws `EvalError` when it
  runs. The list of flagged forms lives in the lane script.
- The lane pins two counts per suite, `no-compile` and `no-run`, the way `converted-suites.mjs` pins its refusal
  count. A new flag, a stale one, or one of the wrong kind fails the lane.

CI: one job in `.github/workflows/ci.yml` (`ubuntu-latest`), its entry in `scripts/ci/lanes.mjs` `LANES`
(default gate, paths: the JS tree plus `ts-go-runtypes/`), and the contract test that pairs the two.

## What shipped (where it differs from the plan)

- scriptc pinned at 0.5.1 exact. `ignoreScripts: true` blocks its install script even with `allowBuilds`, so the
  setup skill and the lane script fetch the compiler with `pnpm rebuild scriptc`. clang ≥ 14 (tested 18.1.3).
- Slot types (Plan 2): `InjectRunTypeId` and `InjectTypeFnArgs` are ONE interface each with every kind's members
  optional (`RunTypeIdEntry`, `TypeFnSlotEntry` in `src/markers.ts`), not a union of the entry kinds: an intersection
  with a union splits per arm, the Go scanner then lost the marker's name and read `T = undefined` as `never`.
  `RunTypeIdEntry` spells its members out: derived from `RunTypeEntry` it cost about 260 extra type
  instantiations at the first builder call of every file. `test/types/markerSlotTypes.test.ts` pins it.
- `PureFunction` and `PureFunctionFactory` also admit `PureFnEntry`: every emit mode replaces the inline function
  with its entry, which the strictest type check of the `ts` output rejected.
- `getRunTypeId` returns `string`.
- String presets (Plan 4): each is an overloaded function declaration over one shared `presetFormat` body; the
  callable preset interfaces are gone. The trigger was the marker inside a callable interface's plain signature.
  Call shapes and return types are unchanged; their type cost went down (budgets lowered).
- Runtime: stored factories return `unknown` and are called through `runFactory` (`rtUtils.ts`); the public
  `registerPureFnFactory` constraint still returns a function, so an untyped inner callback keeps its types; a noop
  `InitializedTypeFn` has no `createRTFn`; a builder's stand-in carries `id: ''`; `pure-fns-utils.ts` imports the
  real error types (a native build copies an array whose element type differs, losing the pushes).
- The temporal builders told params from the injected entry by `typeof x === 'object'`, so a params-less call took
  the entry (an array in every mode) as its params. Fixed with `isParamsBag`, like the other builders.
- Bundle rows and rels are objects in typed mode; a row with no relations renders `undefined`, like the tuple's
  hole.
- Suite (Plan 5): one module-level enum in `Atomic.ts` (the in-function enum did not build in the suite; a
  standalone repro builds, so it is not reported as a scriptc bug), and
  the empty expected-error lists are typed.
- Skip flags gained `forms` (a `no-run` limited to some forms). Pinned for Atomic: 0 `no-compile`, 82 `no-run`
  (79 `deserialize*` tests, the 3 `Never` reflect forms).
- The lane found that a plain mock of a `RegExp` or function root is typed `T` but returns `undefined`.
  `MockTypeFn<T>` now returns `MockValue<T>`, which adds `undefined` for those roots.
- CI lane paths are the JS tree, which already holds every Go input of the binary: the lane contract keeps Go
  tests and generators out of lanes that only run the binary. Same hash as the `js` lane.
- The genDir README never named tuples; unchanged.

## Tests

- Go: typed render of every entry kind as an object (`entrymodules` tests). `typed_emit_test.go:99`
  (`TestTypedEmit_CodeSlotMatchesBoth`): the code string still matches `both` byte for byte; the head comparison
  now reads members instead of array slots.
- `packages/devtools/test/helpers/typedEmit.ts:71` (`stripParityViolation`) and the fuzz rule TE1
  (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`): parity is now per function. The code string equals the
  `both` one, and the factory minus its types equals the `both` factory. Keep the negative controls working
  (`typedEmitFuzz.unit.test.ts:18-55`).
- `packages/devtools/test/compile-cli-ts.test.ts`: add a `createStandardSchema` site and a wrapper with a
  several-function slot; assert no generated module exports `any`; strictest type check still clean.
- Marker change: paired tests for both `getRunTypeId` call shapes (the Marker test coverage rule in
  `ts-go-runtypes/AGENTS.md`), Go and JS plugin.
- The `runtypes-ts` project runs `validation/Atomic` green.
- Lane: unit tests of the compare step with a planted failing test, a planted extra test, a `no-run` test that
  is missing from the binary, a `no-compile` test that is present, and a wrong count of either kind.
- `pnpm test`, `pnpm run lint`, `pnpm run format` green.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output"
  (:101): refresh the sample if the shown output changes, one sentence that the entry is an object there.
- `container/website/content/02.runtypes/02.guide/10.compiler-markers.md`, existing sections on the two markers:
  the slot holds the generated entry.
- `SETUP.md` prerequisites table: `clang`.
- `.agents/docs/testing.md`: the new lane and how to add a suite to it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Candidate, not in this step: a typed-emit fuzz rule "scriptc reports no blocker for the generated modules of a
random type". Each case costs a scriptc run of a second or more, so it needs its own time-boxed lane.

## Out of scope

- Any suite other than `validation/Atomic`.
- Speed: typed `JSON.parse` / `JSON.stringify`, typed function bodies, `--strict`, `--tier static-only`.
- The router, the client and the platform packages.
- WebAssembly and other targets.
- Reporting scriptc bugs upstream. Note them in the PR description.

## Done when

- `pnpm install` installs scriptc on a fresh clone; the setup skill and the env check cover `clang`.
- `mion compile --emit-mode ts` output type-checks under the strictest tsconfig with no `any` export, including a
  several-function slot.
- `scriptc build` succeeds on the compiled Atomic validation suite.
- `pnpm miondevx core scriptc-suites` passes locally and in CI: same test names pass in node and in the binary,
  the `deserialize*` forms are built and skipped at run time, nothing is left out of the build.
- The three JS emit modes ship the same bytes as before (strip parity and the existing suites prove it).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
