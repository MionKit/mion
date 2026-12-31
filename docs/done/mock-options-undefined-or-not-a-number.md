---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-31
---

# Mock options that are `undefined` or not a number give wrong mocks

## Size

`small`: two rules where the mock options are merged and checked.

Final: `small`. As planned, plus one line in the Go printer for `${bigint}` in a template.

## Order

First: before the update to scriptc 0.6.1 and before the breaking release (owner, 2026-12-31).

## Intent

`undefined` means "not given", and a limit that is no number throws.

## Context

Each example was run on `main`, 2026-12-30.

| options under `mock`                   | today                            | right                     |
| -------------------------------------- | -------------------------------- | ------------------------- |
| `maxRandomItemsLength: undefined`      | lists of up to 9940 items        | the default, 60 at most   |
| `optionalProbability: undefined`       | every optional member is there   | the default               |
| `objectList: undefined`, for `object`  | throws `Cannot read properties…` | the default               |
| `minNumber: NaN`                       | the number `NaN`                 | throws, naming the option |
| `minDate: new Date(NaN)`               | an invalid `Date`                | throws, naming the option |
| `maxNumber: Infinity`                  | passes the check                 | throws, naming the option |
| a bigint limit that is no whole number | a raw `RangeError`               | throws, naming the option |

- Cause of the first three: the merge spreads `undefined` over the default.
- Owner rules: "when mocking params are incorrect we throw", and a mock is valid or it throws, the same in Node and
  native.

## Direction

1. The merge skips every key that is `undefined`, once, for the call's and the factory's options.
2. The options check refuses a number or date that is not finite, with the text style of the other option errors.

Seeded values change only for calls that pass such options. The implementer plans the details.

## Docs

The mocking guide, existing part on options: one line, `undefined` is the same as leaving the option out.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each row gives its right result, in JavaScript and in a scriptc build.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: as built (approved 2026-12-31)

- **Merge** (`createMockData.ts`): after the spread, a key that is `undefined` takes the value it is merged over. At the
  call that is the factory's value, else the default. A call can no longer lift a factory's limit with `undefined`.
- **`optionalPropertyProbability: {a: undefined}`** in a type that holds itself: `a` was always there, now it follows the
  general probability at every level.
- **Check** of the options, and of every bag in `tupleOptions` / `paramsOptions`:
  - `minNumber`, `maxNumber`, `maxMockRecursion`, `seed`: a finite number. `maxMockRecursion: Infinity` throws too
    (approved with the plan: one rule for all numbers).
  - `minDate`, `maxDate`: a date or timestamp that a `Date` can hold, so `1e300` throws.
  - `unionIndex` that is not finite throws the text of the draw, also with no union in the type.
- **Bigint**: a limit such as 1.5 is fine for a number, so it throws only where a bigint is drawn, naming the option. A
  template with `${bigint}` now draws through the same function. The disk cache version goes to 62, else an old cached
  template mock keeps the raw error.
- **Slot bags stay as they are**: a bag replaces every option, so `undefined` there is unset, like a key left out.
- Seeded mocks of calls that pass no such option are the same: no pinned value was edited.
- Native: the merge loop sits inside `mergeMockOptions`, as a function of its own raised a strict limit by one. A slot bag
  with a required number left out runs in JavaScript only: a binary cannot hold it.
- Not a fuzz candidate: a short fixed list of options, a table covers it.

Three more finds went to the todo on rare mocks: a fractional maximum that a number passes, limits too far apart, and a
slot bag with no maximum.
