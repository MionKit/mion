---
type: fix
spec: full-plan
size: trivial
final-size: trivial
status: done
created: 2026-12-27
---

# A date bound with only an hour mocks an invalid date

## Size

`trivial`: one expression in the mock generator, plus tests.

Final: `trivial`, as planned.

## Intent

`TF.Date<{min: '2020-01-01T10'; max: '2020-01-02T20'}>` builds and `validate` reads the bound as 10:00, but the mock is
an `Invalid Date` for every seed. A date-time whose time layout is not `HH`, `mm` or `ss` has the same fault: it mocks
`0NaN-NaN-NaNTNaN:NaN`. The mock must be a value `validate` accepts.

## Change

`timeLiteralToMs` in `packages/run-types/src/mocking/mockDateTimeBounds.ts`: absent minutes are 0, as in the validator's
reader. Nothing else.

## Tests

- `TF.Date`: `min` with `max`, `gt` with `lt`, and each of the four alone. The two pairs also as a builder.
- Date-times: `min` with `max` (also as a builder), `gt` with `lt` on `HH:mm`, `min` alone on `mm:ss`.
- The mock and the validator turn the bound into the same number.

## Limits

- A time layout with no hour (`mm:ss`) and a range of a few days can still mock an invalid value: a mock on the first day
  cannot show that it is past 10:00. Known, for every bound with an hour there.
- Values that move: only those that are invalid today, and the seeded values after one whose two bounds are equal (it
  now takes no draw, like a full bound).
- Found, not built: a time half with one digit where the layout writes two, `min: '2020-01-01T5'` on `mm`, is 5 minutes in
  `validate` and 5 hours in the mock. The same for `T5:30` on `mm:ss`.
