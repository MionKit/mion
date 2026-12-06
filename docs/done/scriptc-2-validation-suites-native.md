---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# scriptc step 2: every validation suite runs native

## Problem

RunTypes must work when compiled by scriptc (TypeScript to a native binary). The agreed way to prove it: every
existing suite runs in node and as a scriptc binary and passes the same tests.

Blocked until the scriptc lane exists on main: `pnpm miondevx core scriptc-suites` builds and runs
`test/suites/validation/Atomic` natively, with the two skip flags on cases (`no-compile`: left out of the build,
`no-run`: built but skipped at run time) and the pinned counts of each per suite.

This step takes the rest of the validation suites through that lane. Rules agreed with the user:

- One generator. A fix in the Go emitter applies to every emit mode; typed mode only adds types.
- Typed parameters and return types are enough. Bodies keep working on `any`. Validators keep `unknown` input.
- A case is flagged only when scriptc itself does not support the feature. Flags come off as scriptc grows.
- Order: arrays, simple interfaces, circular types, unions. Types build on each other.

### Suites (`packages/run-types/test/suites/`, approximate case counts)

| Order | Suite file | Cases |
| --- | --- | --- |
| 1 | `validation/Array.ts` | 18 |
| 2 | `validation/Object.ts` | 33 |
| 3 | `validation/Tuple.ts` | 12 |
| 4 | `validation/Circular.ts` | 7 |
| 5 | `validation/Union.ts` | 21 |
| 6 | `validation/Utility.ts`, `TypeMappings.ts`, `TemplateLiteral.ts` | 20, 3, 7 |
| 7 | `validation/DateTime.ts`, `Native.ts`, `Realworld.ts` | 9, 5, 11 |
| 8 | `strict-validation/Strict.ts` | 14 |
| 9 | `validation/CircularGuard.ts`, `CircularGuardModes.test.ts` | 15 |

Each case runs up to 12 forms (`validate` and `getValidationErrors` in static, reflect, schema and data-only
forms, Standard Schema, mock). The `deserialize*` forms are already off for the native run.

### Measured (scriptc 0.5.0, Linux x64, 2026-12-06), small programs run in node and scriptc

Same result in both:

- `typeof`, `Number.isFinite`, `null` / `undefined` checks, `bigint`, `instanceof Date`, `Map`, `Set`, regex tests.
- Arrays, objects with optional members, index signatures with `for in`, a union told apart by a literal tag.
- A recursive type across two modules that import each other.
- Tuples as plain arrays in an `unknown` value, including an optional and a rest item.
- `try` / `catch` with `instanceof SyntaxError`.

Different or refused:

- `Object.create(SomeClass.prototype)` then use as the class: `expected Account at $, got object`.
- Earlier scriptc versions refused a tuple TYPE with an optional or rest item as a value. 0.5.0 took the two
  shapes tried. Measure again per case.
- `Temporal` is not defined in a scriptc binary.
- `Symbol` works only as a stable module-level binding used as a field key.
- A regex with the `d` flag is refused.

## Plan

Per suite, in the table's order. One commit per suite keeps a regression easy to find.

1. Add the suite to the lane list (`scripts/core/scriptc-suites.mjs`) and to the `runtypes-ts` vitest project
   (`packages/run-types/vitest.ts-emit.config.ts:28`).
2. Give the suite's test loop one case type (the Atomic test file shows the pattern), so the table converts.
3. Run `pnpm miondevx core scriptc-suites --suite <name> --keep`.
4. For each build error or failing test, in this order of preference:
   - The generated code or the runtime uses a form scriptc refuses but the feature itself is supported: fix the
     emitter or the runtime, for every emit mode, with its own Go or JS test.
   - The test file or an assert helper uses such a form: fix the test code. Never change an expected result.
   - scriptc does not support the feature: flag the case with a one-line reason and the scriptc version.
     `no-run` when it builds but cannot run or gives another result, `no-compile` only when the build fails.
     Raise that suite's pinned count for that kind in the lane script.
   - Node and the binary disagree on a result with no clear scriptc limit behind it: stop and report it. It is
     either a bug in the generated code or a scriptc bug worth reporting.
5. Suite green in node (`runtypes`, `runtypes-ts`) and in the binary, then the next one.

Where fixes are likely to land:

- Validation emitters, `ts-go-runtypes/pkg/cachegen/typefunctions/`: `validate.go`, `validate_strict.go`,
  `validate_union_keys.go`, `validationerrors.go`, `unknownkeys_errors.go`, `unknownkeys_shared.go`,
  `union_flat.go`, `circular_skeleton.go`. Read `.agents/docs/architecture.md` and
  `ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md` first, and the add-diagnostic skill before touching an arm.
- Signatures: `typefunctions/tsmark.go:98-125` (`sigValidate`, `sigErrors`). They stay as they are unless a suite
  proves one wrong.
- Body annotations: `ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go` (`variableNeedsAny` :179). An object
  literal typed `any` that gains a member later is a scriptc build error when its first members are typed.
- Shared helper functions (`<genDir>/types/pf/`): their parameters are `any` today. Type one only when scriptc
  refuses it.
- Runtime: `packages/run-types/src/runtypes/` and `src/createRTFunctions.ts`.
- Type modules: `ts-go-runtypes/pkg/convert/printdecl.go:513` (`NewTypeModulePrinter`). A type the printer cannot
  spell becomes `unknown` (`ts-go-runtypes/pkg/compiler/resolver/typemodules.go:41-44`), which is valid for scriptc.

Flag upkeep, added to the lane in this step:

- `pnpm miondevx core scriptc-suites --recheck-flags` lists the flags a scriptc upgrade made stale. Not part of
  CI.
  - `no-run`: run the suite binary with its run-skipped-tests switch and list the ones that pass. No rebuild.
  - `no-compile`: build each such case alone. One that builds is then run: it passes (drop the flag) or it
    becomes `no-run`.

## Tests

- Every fix in an emitter or the runtime carries its own test at the layer it changes
  (`.agents/docs/testing.md`), written to fail before the fix.
- The strip parity checks stay green: the three JS modes ship what typed mode ships minus types.
- The lane's pinned counts, per kind, are the record of what scriptc cannot do. A count changes only with a flag.
- `pnpm test`, `pnpm run lint`, `pnpm run format` green.

## Docs

`container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output": a
short list of what a scriptc build does not support yet, taken from the flag reasons (grouped, not per case).
Skip it if no case ends up flagged.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Not in this step. The typed-emit fuzz lane already compares typed validators with the `both` ones in node.

## Out of scope

- Serialization, formats, cloning, mocking suites and `test/features`.
- Speed. A validator on `unknown` runs on scriptc's slower checked path, and that is accepted for now.
- Changing what a validator accepts or which errors it reports.

## Done when

- Every suite in the table is in the lane and green in node and in the binary.
- Every flagged case has the right kind and a reason naming the scriptc limit, and the pinned counts match.
- No case is `no-compile` when it builds.
- No expected result in any suite changed.
- `--recheck-flags` works and is described in `.agents/docs/testing.md`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## What shipped

- All 15 suites run in the lane, green in node and in the binary (`SUITES` in `scripts/core/scriptc-suites.mjs`).
- Temporal cases are `no-compile`, not `no-run`: a Temporal value does not build. Same for the CircularGuard case
  using `Object.defineProperty`.
- Fixes in the library, found by the native run: the builder stand-in nests its carrier, `func()` reads params as
  `unknown`, Temporal builders are overloaded functions, a materializing cache entry holds a placeholder fn, and
  `findCycle` keeps its path in a typed local. Typed output annotates an empty array `any[]`.
- Test changes keep each test's meaning: `ValidationSamples` typing, casts scriptc needs, value-first mock thunks
  written `const v = x as U` (the narrowed-type mismatch has its own todo).
- The native runner and the compare support `it.skipIf` / `it.runIf`.
