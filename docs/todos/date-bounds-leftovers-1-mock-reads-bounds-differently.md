---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# The mock reads some date bounds differently from the validator

## Size

`medium`: the mock side of the date formats only, two small causes.

## Intent

The bounds of a date format (`min`, `max`, `gt`, `lt`) are read twice: by the build, for `validate`, and by the mock. For
two rare cases the two readings differ, and the mock gives values that `validate` refuses, or throws. `validate` is right in
both.

## Context

Reproduced on `main`, 2026-12-27, 200 mocks each:

| bound                                                                                  | mock today                                                            |
| -------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| finer than the layout: `TF.StringDateTime`, `min: '2020-01-01T10:30:15'`, time `HH:mm` | can give `10:30`, before the bound: 93 of 200 with a two minute range |
| near the first date there is: `TFT.PlainDate<{max: '-271800-01-01'}>`                  | throws for 115: the open end is before the first date                 |

Reported when the date formats were fixed, left out of that change by the owner's rule that a fix stays small.

## Direction

- Row 1: round the bound to the layout, a lower one up, an upper one down. Bounds that count from now already work so.
- Row 2: stop at the first or last date the type can hold.
- While the old interpreter exists beside the generated mocks, both must give the same value. Wait until one is left.

Seeded values may change only for the types in the table. The implementer plans the details.

## Limits

A range that holds no value stays without a valid mock.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Both rows give 200 valid mocks of 200, in UTC, New York and Tokyo.
- Seeded values of every other date type are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
