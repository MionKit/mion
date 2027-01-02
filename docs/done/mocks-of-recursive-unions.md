---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# Mocks of recursive types with a list minimum are huge

## Size

`complex`: a new rule for how a mock ends a recursive type, known at build time and used at run time.

Final: few lines, no change to the generated code. Still `complex`, as the values of some seeds change.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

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
- The build already counts how soon each arm ends (`MockSteps` in Go), and the mock context already says
  "take the soonest arm from here down" (`ending`).
- Owner, 2026-12-31: **option b** below, count the items and stop.

## Direction

| option                                                                    | for                           | against                                         |
| ------------------------------------------------------------------------- | ----------------------------- | ----------------------------------------------- |
| a. A union prefers the soonest arm more, the deeper it is                 | fixes the size for every type | changes seeded values of every recursive union  |
| b. Count the items made so far and switch to the soonest arm past a limit | changes only huge values      | one more counter passed to every generated mock |
| c. A lower depth limit for types whose lists have a minimum               | small, decided at build time  | such mocks are shallow                          |

Decided: **b**. The implementer picks the limit from the sizes measured, and plans the details.

## Limits

- Seeded values change for the mocks that are huge today, and only for them.

## Docs

The mocking guide page, existing part on recursion and the depth limit: one line on the size.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- `Rows`: 2000 seeds, all valid, none over 100 kB.
- The same values in JavaScript, in typed output and in a scriptc build.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: count the random numbers drawn (approved 2027-01-02)

- `MockRandom` counts the numbers it draws. A text takes one per character, so the count follows the size of the JSON.
  Counting items or visited nodes was tried first: it changed mocks of 3 to 44 kB, and made a `Set` type throw.
- Past 80,000 numbers, about 100 kB, a union that can reach itself takes its soonest arm (`mockUnionStart`), as it
  already does below the depth limit. An explicit `unionIndex` still wins.
- Each call has its own `MockRandom`, so the count starts at 0. The shared one for calls without a seed is gone.
- The limit is soft: what is already open still fills its minimum. No option sets it.
- A list that cannot fill after that throws, and the error says that the size limit was met.
- No change to the generated code, so the disk cache keeps its version.

## What shipped

As planned. Measured on 2000 seeds of each type, all valid, none throws:

| type                                               | largest mock |
| -------------------------------------------------- | ------------ |
| `Rows`, `minItems: 5` (4.6 MB before)  | 85 kB        |
| the same with `minItems: 20`                       | 92 kB        |
| an object with two such lists                      | 92 kB        |
| a `Map`                                            | 82 kB        |
| a `Set`                                            | 85 kB        |
| two types that hold each other                     | 106 kB       |
| `type S = string \| S[]`, no minimum               | 5 kB, as before |

- Known limit: past the size limit a union gives only its soonest arm. Where `contains` takes that arm and refuses more
  of it, the list cannot fill and the mock throws:
  `type R = FormattedArray<(number | string | R)[], {contains: string; minContains: 3; minItems: 9}>`.
