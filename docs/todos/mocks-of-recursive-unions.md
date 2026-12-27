---
type: fix
spec: guidelines
size: complex
status: blocked
created: 2026-12-27
---

# Mocks of recursive unions: invalid values and huge values

## Size

`complex`: a new rule for how a mock ends a recursive type, known at build time and used at run time.

## Status

Blocked: decided after the generated mock functions are all in (owner, 2026-12-26). Until then two mock paths must give
the same value for the same seed, and this change would have to be made in both.

## Intent

A mock must be valid and of a sane size. A type that recurses through a required member of a union breaks one or both.

## Context

Measured on `main`, 2026-12-27, default options:

```ts
type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr};
createMockDataFn<Expr>(); // 290 of 2000 invalid: an `l` or `r` is undefined

type Rows = string | TF.FormattedArray<Rows[], {minItems: 5}>;
createMockDataFn<Rows>(); // 25 of 60 invalid, and those 25 are over 100 kB as JSON, up to 5.7 MB
```

- Why invalid: mocks stop recursing at a depth limit. At the limit an optional member is left out and a list is empty, so
  most types end well. A union still picks any arm. When the arm needs another `Expr`, there is none, so it writes
  `undefined`.
- Why huge: `minItems: 5` wins over the "empty list at the limit" rule. Five items a level over ten levels grow very fast.
  `type S = string | S[]` with no minimum is fine: 4 kB at most.
- In a scriptc build the generated function throws instead of giving the invalid value.
- A type with no finite value, `interface N {next: N}`, has no valid mock and never will.

## Direction

**Recommended: near the limit, a union picks only among the arms that end soonest** (`lit`, `string`, an empty list).
The build can know them: for each type, count the steps to a finished value when optional members are left out and lists
hold their minimum. A trial of this idea took `Expr` from 263 invalid of 2000 to 0, and changed only those 263 values.

The size needs one more rule, open for the owner:

| option                                                                    | for                           | against                                         |
| ------------------------------------------------------------------------- | ----------------------------- | ----------------------------------------------- |
| a. A union prefers the soonest arm more, the deeper it is                 | fixes the size for every type | changes seeded values of every recursive union  |
| b. Count the items made so far and switch to the soonest arm past a limit | changes only huge values      | one more counter passed to every generated mock |
| c. A lower depth limit for types whose lists have a minimum               | small, decided at build time  | such mocks are shallow                          |

The implementer plans the details.

## Limits

- Seeded values change for the mocks that are invalid or huge today, and with option a for all recursive unions.
- A type with no finite value stays without a valid mock.

## Docs

The mocking guide page, existing part on recursion and the depth limit: one line on what a union does near the limit.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both examples: 2000 seeds, all valid, none over 100 kB.
- The random type fuzz test finds no invalid mock for a type that has a finite value.
- The same values in JavaScript, in typed output and in a scriptc build.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
