---
type: fix
spec: guidelines
size: complex
status: blocked
created: 2026-12-27
---

# Mocks of recursive types with a list minimum are huge

## Size

`complex`: a new rule for how a mock ends a recursive type, known at build time and used at run time.

## Status

Blocked: decided after the generated mock functions are all in (owner, 2026-12-26). Until then two mock paths must give
the same value for the same seed, and this change would have to be made in both. The owner has not picked an option.

## Intent

A mock must be of a sane size.

## Context

Measured on default options, 60 seeds:

```ts
type Rows = string | TF.FormattedArray<Rows[], {minItems: 5}>;
createMockDataFn<Rows>(); // 28 of 60 are over 100 kB as JSON, up to 5.8 MB
```

- Every mock is valid: a union that meets the depth limit takes its arm that ends soonest.
- Why huge: `minItems: 5` wins over the "empty list at the limit" rule. Five items a level over ten levels grow very fast.
  `type S = string | S[]` with no minimum is fine: 4 kB at most.
- The build already counts how soon each arm ends (`MockSteps` in Go, `mockSteps` in the walker), and the mock context
  already says "take the soonest arm from here down" (`ending`).

## Direction

One more rule, open for the owner:

| option                                                                    | for                           | against                                         |
| ------------------------------------------------------------------------- | ----------------------------- | ----------------------------------------------- |
| a. A union prefers the soonest arm more, the deeper it is                 | fixes the size for every type | changes seeded values of every recursive union  |
| b. Count the items made so far and switch to the soonest arm past a limit | changes only huge values      | one more counter passed to every generated mock |
| c. A lower depth limit for types whose lists have a minimum               | small, decided at build time  | such mocks are shallow                          |

The implementer plans the details.

## Limits

- Seeded values change for the mocks that are huge today, and with option a for all recursive unions.

## Docs

The mocking guide page, existing part on recursion and the depth limit: one line on the size.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- `Rows`: 2000 seeds, all valid, none over 100 kB.
- The same values in JavaScript, in typed output and in a scriptc build.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
