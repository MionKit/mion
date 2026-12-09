---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# scriptc step 4: the format suites run native

## Problem

RunTypes must work when compiled by scriptc (TypeScript to a native binary). Every existing suite runs in node
and as a scriptc binary and passes the same tests.

Blocked until the JSON serialization suites run in the scriptc lane on main (`pnpm miondevx core scriptc-suites`),
with the typed JSON form (`W_<typeId>` modules) in place. The lane has two skip flags: `no-compile` (left out of
the build) and `no-run` (built but skipped at run time).

This step covers type formats: `TF.String<{maxLength: 3}>`, emails, dates, number and bigint ranges, currency,
structural formats, and the format transforms (`trim`, `lowercase`, …). They add three things the earlier suites
do not exercise much: branded types, regular expressions, and shared helper functions.

Rules agreed with the user: one generator for every emit mode, typed parameters and return types are enough, a
case is flagged only when scriptc lacks the feature, never change an expected result.

### Suites (`packages/run-types/test/suites/`, approximate case counts)

| Order | Suite | Cases |
| --- | --- | --- |
| 1 | `format-validation/NumberFormat.ts`, `BigintFormat.ts` | 12, 8 |
| 2 | `format-validation/StringFormat.ts` | 69 |
| 3 | `format-validation/DateTime.ts` | 32 |
| 4 | `format-validation/StructuralFormat.ts`, `Currency.ts`, `Realworld.ts`, `CircularGuard.ts`, `CollectionBuilders.test.ts` | 14, 3, 2, 2 |
| 5 | `format-transform/NumberFormat.ts`, `BigintFormat.ts`, `StringFormat.ts` | 4, 2, 28 |
| 6 | `format-serialization/` (7 files) | 25 |

A format case is a validation case plus `expectedFormatErrors` (`format-validation/types.ts:21`).

### Measured (scriptc 0.5.0, Linux x64, 2026-12-06), small programs run in node and scriptc

- A branded string whose value is a string behaves as a string: `type Email = string & {readonly __format?:
  'email'}` in parameters, object members, typed `JSON.parse` and string methods. Same output, 100% compiled. Also
  with an object, a generic or a function as the brand's member type.
- Two branded forms are refused: an OPTIONAL parameter whose brand member type is `RegExp` when a string method is
  called on it, and a parameter typed "params object or branded string" told apart with `typeof`.
- A unicode regex (`/…/u`) test gives the same result. The `d` flag is refused at build time.
- `Temporal` is not defined in a scriptc binary. `Intl` needs an ICU data file beside the executable and lacks
  `formatToParts`, `formatRange`, `resolvedOptions` and `supportedLocalesOf`.
- A generic function is compiled only as a declaration, a method, or a binding scriptc can pin. A generic function
  VALUE returned from a generic factory is refused.

### Where the code is

- Format emitters: `ts-go-runtypes/pkg/cachegen/typefunctions/formats/` (`emit.go`, `transform.go`, `params.go`,
  `registry.go`, `errorkeys.go`, and the `string/`, `numeric/`, `datetime/`, `structural/` folders), plus
  `typefunctions/formattransform.go`. Read `typefunctions/AGENTS.md` and the add-diagnostic skill first.
- Shared helper functions: source in `packages/run-types/src/formats/string/string-formats-pure-fns.ts`,
  `credit-card-pure-fns.ts`, `formats/datetime/dateTime-pure-fns.ts`. They ship as `<genDir>/types/pf/…` modules,
  typed by `ts-go-runtypes/pkg/cachegen/purefunctions/typedcode.go` (`createPureFnTS`), which gives every
  parameter and local `any` through `tsannotate`.
- Patterns: `packages/run-types/src/formats/string/string-patterns.ts`.
- Format type declarations and builders: `packages/run-types/src/formats/` (`scalars.ts`, `numberFormats.ts`,
  `bigintFormats.ts`, `structural.ts`, `string/stringFormats.ts`, `datetime/*.ts`). Their module top level already
  compiles, because every suite imports them.
- Value type modules print a format as its brand type through the format imports
  (`ts-go-runtypes/pkg/compiler/resolver/typemodules.go:36-52`, `entry.FormatImports`).

## Plan

Per suite, in the table's order, one commit per suite:

1. Add the suite to the lane list (`scripts/core/scriptc-suites.mjs`) and to the `runtypes-ts` vitest project.
2. Run `pnpm miondevx core scriptc-suites --suite <name> --keep`.
3. For each build error or failing test, in this order of preference:
   - A form scriptc refuses in generated code, a helper function or the runtime, while the feature is supported:
     fix it for every emit mode, with its own test.
   - Such a form in test code: fix the test code.
   - scriptc lacks the feature: flag the case with a reason and the scriptc version (`no-run` when it builds,
     `no-compile` only when it does not), raise the pinned count of that kind.
   - Node and the binary disagree with no clear limit behind it: stop and report.

Expected work, from the measurements:

- **Helper functions.** A helper with every parameter `any` compiles. Where scriptc refuses one (an `any` local
  that gains members, a function passed with a looser signature), give it real parameter and return types. The
  source functions are already typed TypeScript: prefer shipping the author's own annotations over `any`
  (`typedcode.go` says why it does not today: the annotations may name user types that need imports). Run-types'
  own helpers name no user types.
- **Regular expressions.** A pattern is checked at build time on a JS runtime
  (`ts-go-runtypes/pkg/cli/cli.go`, `--js-runtime`). scriptc uses its own regex engine: a pattern that builds in
  node may be refused or match differently. The format-validation samples are the check. A pattern scriptc
  refuses at build time is `no-compile`; one that builds but matches differently is `no-run` and reported.
- **Brands.** If a generated signature or type module hits one of the two refused forms, restate that one
  signature. Do not rewrite brand types in general: they compile.
- **Dates.** Native `Date` formats run. Every `Temporal` case is flagged with the reason "no Temporal in scriptc":
  `no-run` if the reference builds, else `no-compile`.
- **Format errors.** `expectedFormatErrors` compares error payloads (`errorType`, `formatPath`, `val`). They are
  plain data and must match exactly.
- **Transforms.** `createFormatTransformFn` returns the same type it takes (`sigSameType`,
  `typefunctions/tsmark.go:101`). String methods on a branded string compile.

## Tests

- Every fix carries its own test at the layer it changes, written to fail before the fix.
- Strip parity stays green for the function modules and for the helper function modules
  (`packages/devtools/test/compile-cli-ts.test.ts` checks the pure-function artifact stays plain JS).
- The lane's pinned counts, per kind, record the scriptc limits.
- `pnpm test`, `pnpm run lint`, `pnpm run format` green.

## Docs

`container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output": add
formats to the short list of what a scriptc build does not support yet (Temporal, any refused pattern), if any
case ends up flagged.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Not in this step. The format pattern checks already run at build time in node.

## Out of scope

- Mocking of formats (it runs with the mocking suites).
- New formats or changed format behavior.
- Making `Temporal` work natively.

## Done when

- Every suite in the table is in the lane and green in node and in the binary.
- Every flagged case names the scriptc limit; a pattern that matches differently in scriptc is reported upstream
  and noted in the PR description, not hidden behind a flag without a reason.
- No expected result changed.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Shipped

Ran against `scriptc` 0.5.1 across all 19 suites (`format-validation`, `format-transform`, `format-serialization`):

- **Runtime & emitter fixes (all emit modes):**
  - `packages/run-types/src/mocking/mockBigIntFormat.ts`: stopped casting wire string params to `BigIntParams` (`Record<string, unknown>`).
  - `packages/run-types/src/standard/createStandardSchema.ts`: switched to a non-generic implementation cast to its generic overloads (matching `createValidateFn`) and explicit `RTStandardSchemaV1['~standard']` fields.
  - `packages/run-types/src/formats/scalars.ts` & `packages/run-types/src/builders/compose.ts`: used `unknown` on implementation signatures of `string`, `number`, `currency`, `bigInt`, `date`, `map`, `set` while preserving public overloads.
  - `packages/run-types/src/mocking/mockRandom.ts`: used direct `typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'` instead of `(globalThis as ...).crypto`.
  - `packages/run-types/src/formats/datetime/dateTime-pure-fns.ts`: replaced dynamic `out[key] = ...` with explicit property checks in `relativeNowKey.parseDuration` and regenerated built-in pure-fn ids.
  - `packages/run-types/src/runtypes/types.ts`: fixed `RunType.extends` from `RunType` to `RunType[]` to match Go `reflection.RunType.Extends`.
  - `ts-go-runtypes/pkg/cachegen/typefunctions/validationerrors.go`: replaced scratch `[]` IIFE closures in `patternProperties`, `propertyNames`, and `contains` with `er.length` mark/truncate (with Go unit test `TestValidationErrors_StructuralProbesMarkAndTruncate`).
- **Test fixes:** typed empty `expectedFormatErrors: () => []` in `format-validation/NumberFormat.ts`; prevented union control-flow narrowing in `format-validation/StructuralFormat.ts` (`any_of.mockTypeReflect`).
- **scriptc 0.5.1 limits pinned:**
  - `Temporal` cases (`no-compile`): 26 in `format-validation/DateTime` (312 tests), 6 in `format-serialization/DateTime` (36 tests).
  - Branded `Set` / `Map` (`no-compile`, SC2009): 7 in `format-validation/StructuralFormat` (84 tests).
  - Branded primitive on class parameter property / registered class (`no-compile`, SC2008): 1 in `format-serialization/Realworld` (6 tests).
  - Per-binary lowering limit (`>= 4` distinct branded `Date` or tuple-param string formats in return positions, SC2009): worked around in `scripts/core/scriptc-suites.mjs` via `shardBounds` so all 69 `StringFormat` cases and all 6 native `DateTime` cases compile and run natively.
  - Zero regex mismatches between Node and scriptc.
