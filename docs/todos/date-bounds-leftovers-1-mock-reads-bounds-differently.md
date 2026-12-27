---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# The mock reads some date bounds differently from the validator

## Size

`medium`: the mock side of the date formats only, five small causes.

## Intent

The bounds of a date format (`min`, `max`, `gt`, `lt`) are read twice: by the build, for `validate`, and by the mock. For
five rare cases the two readings differ, and the mock gives values that `validate` refuses. `validate` is right in
all five.

## Context

Reproduced on `main`, 2026-12-27, 200 mocks each. All are `TF.StringDateTime` with an ISO date unless named:

| bound                                                                           | mock today                                                                               |
| ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| a small `t`: `min: '2020-01-01t10:30'`, `max: '2020-01-01t11:30'`, time `HH:mm` | read in the machine's time zone. In UTC all valid, in New York and Tokyo all 200 invalid |
| finer than the layout: `min: '2020-01-01T10:30:15'`, time `HH:mm`               | can give `10:30`, before the bound: 93 of 200 with a two minute range                    |
| two parts, first past 23: `min: '2020-01-01T30:15'`, ISO time                   | 30 hours. `validate` reads 30 min 15 s: 200 invalid                                      |
| near the first date there is: `TFT.PlainDate<{max: '-271800-01-01'}>`           | throws for 115: the open end is before the first date                                    |
| one digit, layout with no hour: `min: '2020-01-01T5'`, `max: '2020-01-01T30'`, time `mm` | 5 hours. `validate` reads 5 minutes: 200 invalid. `T5:30` on `mm:ss` is 5 hours 30 too, and always gives `30:00` |

The first row is the worst: it passes on one machine and fails on another.

Reported when the date formats were fixed, left out of that change by the owner's rule that a fix stays small.

## Direction

- Rows 1 to 3 and 5: the mock should read a bound with the same rules as the build. One reader for both would be best. If that
  is not possible (one is Go, the other JavaScript), a shared table of spellings with the expected instant, run against
  both, keeps them equal.
- Row 2: round the bound to the layout, a lower one up, an upper one down. Bounds that count from now already work so.
- Row 3: reading `T30:15` as 30 min 15 s is surprising. Refusing it at build time is the clearer answer, but it breaks a
  build that passes today, so ask the owner. Without that, the mock follows the build.
- Row 4: stop at the first or last date the type can hold.
- Row 5: the mock takes the declared layout only for a time of the same length. One or two digits per part must do.
- While the generated mock functions are being built, two mock paths must give the same value. The drawing helpers are
  shared, so fix them there, or wait until one path is left.

Seeded values may change only for the types in the table. The implementer plans the details.

## Limits

A range that holds no value stays without a valid mock.

## Docs

Docs: none, because the documented behaviour is what the fix restores. If the owner refuses `T30:15` at build time, one
line on the date and time formats page.

## Done when

- All five rows give 200 valid mocks of 200, in UTC, New York and Tokyo.
- Seeded values of every other date type are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
