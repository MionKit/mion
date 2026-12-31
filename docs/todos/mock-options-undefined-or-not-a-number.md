---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# Mock options that are `undefined` or not a number give wrong mocks

## Size

`small`: two rules where the mock options are merged and checked.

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
