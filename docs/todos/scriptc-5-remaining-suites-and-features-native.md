---
type: feature
spec: full-plan
status: blocked
created: 2026-12-06
---

# scriptc step 5: the remaining suites and the feature tests run native

## Problem

RunTypes must work when compiled by scriptc (TypeScript to a native binary). Every existing suite runs in node
and as a scriptc binary and passes the same tests.

Blocked until the format suites run in the scriptc lane on main (`pnpm miondevx core scriptc-suites`). The lane
has two skip flags: `no-compile` (left out of the build) and `no-run` (built but skipped at run time).

After validation, JSON and formats, this is what is left in `packages/run-types/test/`. At the end every test
file is either in the lane or on a short list of files that can never run natively, each with its reason.

Rules agreed with the user: one generator for every emit mode, typed parameters and return types are enough, a
case is flagged only when scriptc lacks the feature, never change an expected result.

### What is left

Suites (`test/suites/`, approximate case counts):

| Order | Suite | Size | Notes |
| --- | --- | --- | --- |
| 1 | `cloning/` (16 tables) | 195 cases | `createRemoveUnknownKeysFn`, same order as the other suites |
| 2 | `overrides/` (`overrides.test.ts`) | 12 cases | user functions replacing generated ones |
| 3 | `id-integrity/` (4 test files) | no tables | type ids agree between forms |
| 4 | `value-first-define/` | 1 test file | builders (`RT.*`) as the type source |
| 5 | `mocking/` (9 test files) | no tables | mock data generation |

Feature tests: `test/features/`, 124 test files. They use vitest globals (no import), unlike the suites.

The `runtypes-fixed-tuples` vitest project (`packages/run-types/vitest.fixedTuples.config.ts`, 6 files) runs the
tuple tests on a build with `fixedTuples` on.

### Measured (scriptc 0.5.0, Linux x64, 2026-12-06)

- `Object.create(SomeClass.prototype)` used as the class is refused at run time:
  `expected Account at $, got object`. A class is created with `new`.
- Two instantiations of a generic class are two different native classes.
- `new Function` builds when it goes through an `unknown` local, and throws `EvalError` when it runs.
- `fn.toString()` on a generated factory has no native form.
- `Object.keys` on a class with opaque fields throws; `for in` over a plain record works.
- Reading files, spawning processes and `node:test` work in a binary. vitest and vite do not exist there.

### Feature files that can never run natively (starting list, verify each)

- They rebuild a function from its code string or read the code text: `compiledFnDataWire`,
  `entryTupleLiveFactoryFill`, `serializationNoop`, `generatedCodeAudit`, `getFnHash`, `pureFn`,
  `entryTuplePureFn`, `publicCompiledFnExports`, parts of `rtUtils`, `classSerializer` and `unionUnknownKeys`.
- They run a bundler, the resolver binary, or read repo files: `mockFormatSideEffects`, `unsupported-conversion`,
  `jsonSchemaDialectSpec`, `temporalDtsGuard`, `precompiledLibraryDedupe`.
- They test one JS engine against another, or types only: `countEnumKeys`, `injectTypeFnArgs-arity`.

## Plan

### 1. Lane changes

- Feature files have no `vitest` import. The lane's copy step adds the runner import to a file that uses
  `describe`, `it` or `expect` without importing them.
- Matchers: extend the native runner (`packages/run-types/test/util/nativeRunner.ts`) with whatever the feature
  files use beyond the suites. Run `grep -rhoE "\)\.(not\.)?to[A-Za-z]+" test/features | sort | uniq -c` for the
  list. A matcher with no sensible native form (snapshots, mocks, fake timers) puts the file on the JS-only list.
- JS-only list: one array in `scripts/core/scriptc-suites.mjs`, file name plus a one-line reason. It is for
  files that test JS-only mechanics. A file scriptc merely cannot run yet is built and flagged `no-run` instead.
  The lane fails when a test file under `test/suites` or `test/features` is neither covered nor on that list, so
  a new test file cannot be forgotten.
- A file that mixes native-capable tests with JS-only ones: split it into two files rather than skipping it whole.
- A second lane pass builds with `--fixed-tuples` for the 6 files of the fixed-tuples project (their own tsconfig,
  `packages/run-types/tsconfig.fixedTuples.json`).

### 2. Suites, in the table's order

Same loop as before per suite: add it to the lane list and to the `runtypes-ts` project, run
`pnpm miondevx core scriptc-suites --suite <name> --keep`, then for each failure prefer, in order:

1. Fix the emitter or the runtime for every emit mode, with its own test.
2. Fix test code.
3. Flag the case with a reason and the scriptc version: `no-run` when it builds, `no-compile` only when it does
   not.
4. Stop and report a disagreement with no clear scriptc limit behind it.

Expected work:

- **Cloning.** The emitter is `ts-go-runtypes/pkg/cachegen/typefunctions/remove_unknown_keys.go` with
  `union_strip.go`. Signature `sigSameType` (`typefunctions/tsmark.go:101`): takes and returns the type, body on
  `any`. A clone that builds an object and adds members later needs its local typed, the same fix as the clone
  prepare for JSON.
- **Overrides.** `ts-go-runtypes/pkg/cachegen/typefunctions/override.go` and
  `ts-go-runtypes/pkg/cachegen/purefunctions/override.go`: a user function replaces a generated one. The user's
  function keeps its own annotations; check the typed module imports the types it names.
- **Classes.** Restore goes through `utl.deserializeClass`
  (`ts-go-runtypes/pkg/cachegen/typefunctions/class_serializer.go:127-136`, runtime in
  `packages/run-types/src/runtypes/rtUtils.ts` and `classSerializerRegistry.ts`). Where it builds an instance
  without calling the constructor, scriptc refuses it. Registered serializers supply their own construction and
  should run; the structural default is flagged unless a constructor-free path scriptc accepts is found.
- **Mocking.** `packages/run-types/src/mocking/` is plain runtime code over the reflection data. Random numbers
  and seeded generators are ordinary code. Tests that compare with a fixed seed must give the same values.
- **Builders.** `packages/run-types/src/builders/` already compiles at module level. `value-first-define` runs
  the same case shapes through `RT.*`.

### 3. Feature tests

Work through `test/features` by theme, smallest risk first: unions and unknown keys, tuples, data-only rules,
JSON wire forms, JSON schema, formats, class serializers, mocking, builders and markers, registry internals.
Each file ends up in the lane or on the JS-only list.

### 4. Close out

- Print one summary at the end of a lane run: suites and feature files covered, tests passed, cases `no-run` and
  `no-compile` (grouped by reason), files on the JS-only list.
- Run `--recheck-flags` on the scriptc version current at that time and drop every flag that now passes.

## Tests

- Every fix carries its own test at the layer it changes, written to fail before the fix.
- Lane unit tests: the "neither covered nor listed" check, the import-adding step, the summary counts.
- Strip parity stays green.
- `pnpm test`, `pnpm run lint`, `pnpm run format` green.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: a new section beside "Typed
  Output" on building with scriptc. It is a job a reader looks for by name: the two commands
  (`mion compile --emit-mode ts`, then `scriptc build`), one small example, and the short list of what a native
  build does not support, taken from the flag reasons.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, existing `--emit-mode ts` line (:58): link to it.
- `.agents/docs/testing.md`: the JS-only list rule and the fixed-tuples pass.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Candidate, own time-boxed lane: for a random type, the generated modules build with scriptc and the binary's
validate, encode and decode results equal node's for random values. It is the same oracle the suites use,
applied to types nobody wrote by hand. Each case costs a scriptc build, so the budget is small. Read the
fuzzy-testing skill first.

## Out of scope

- The router, the client, the platform packages and their tests.
- Benchmarks and speed work.
- Publishing a native build of anything.

## Done when

- Every file under `packages/run-types/test/suites` and `test/features` is in the lane or on the JS-only list
  with a reason, and the lane enforces that.
- The lane is green in node and in the binary, in CI, including the fixed-tuples pass.
- Every flagged case names a scriptc limit; no expected result changed.
- The website section on building with scriptc exists and matches what the lane proves.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
