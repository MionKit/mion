---
type: docs
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# Ten small limits the guides do not mention

## Size

`small`: one line or row each.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

Rare behaviour we keep (owner, 2026-12-31: document or drop the very rare cases). A user must be able to read about it.

## Context

Each example was run on `main`, 2026-12-30. Except row 6, whose cause was never looked for.

| page                 | what to say                                                                                                                                                                              |
| -------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. JSON schemas      | `Infinity` in an enum or a number is `null` in the schema, since JSON has no such number                                                                                                 |
| 2. source conversion | `TF.String` with no options becomes `TF.string()`, a plain `string`: its mocks draw other values. Same for `TF.Number`, `TF.BigInt`                                                      |
| 3. mocking           | a pattern with no `mockSamples` gets other samples in each build. Only a literal `mock.seed` at `createMockDataFn` fixes them                                                            |
| 4. custom transforms | an own `overrideFormatTransform` in a list, object or `Map` with a format of its own: a text beside it is rewritten twice, which shows only when a second rewrite changes the text again |
| 5. native scriptc    | an own `overrideValidate` that takes a value of another kind: Node returns the mock, a native program throws                                                                             |
| 6. native scriptc    | the existing row on rules that compare collections: a seeded mock can differ from Node there                                                                                             |
| 7. source conversion | "Shapes That Do Not Convert" has no row for a list with two `contains` rules, which `mion convert` refuses already                                                                       |
| 8. mocking           | Two formats with the same limits are one type, whatever their `mockSamples`: samples written on one are used by mocks of the other. By design, and always valid values                   |
| 9. validation        | `Readonly<Map<string, number>>` and `Readonly<Date>` are build errors that list every method: write `ReadonlyMap<string, number>` or `Date`                                              |
| 10. JSON of a route  | "Compact Payloads" says mion guarantees one type on both ends "by sending the compiled functions to the client". Check it for a client built with its functions inside                   |

## Direction

Check each line against the code before writing it. One sentence and at most a tiny example. A line that would need a
long explanation is better left out.

## Docs

The pages in the table, in their existing sections on limits.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each row is on its page, or its reason to stay out is in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
