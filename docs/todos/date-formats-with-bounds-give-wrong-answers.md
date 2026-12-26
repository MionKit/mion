---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# Date and time formats with bounds give wrong answers

## Size

`complex`: small fixes in one area, but in both Go (the build and `validate`) and TypeScript (the mock generator), and they
change `validate` answers and seeded mocks for the types listed below. One build error is new (row 12, breaking, approved by
the owner). One commit and one test per bug.

## Intent

A date, time or Temporal format with a `min`, `max`, `gt` or `lt` must build, `validate` must respect the bound, and
`createMockDataFn<T>()` must return a value that `validate<T>` accepts. For the types below one of the three fails. The
worst one: a maximum that `validate` ignores.

```ts
type Day = TF.StringDateTime<{date: {format: 'DD-MM-YYYY'}; time: {format: 'ISO'}; max: '2020-01-01T00:00:00Z'}>;
createValidateFn<Day>()('14-03-2025T10:11:47.411Z'); // true today, must be false
```

Fix each with the smallest fix for that bug. The owner approved one PR for them, 2026-12-26.

**Order.** It lands after the PR that fixes the other wrong values of the mock generator (that one also makes a Temporal
`now` bound use the seeded clock), and before generated mock functions reach the date formats: those are checked value
by value against today's generator, so it must be right first.

## Context

### How it works today

- A bound and a value are both turned into a number and compared: ms since 1970 for dates, date-times and `Date`, ms of
  the day for times. Go turns a fixed bound into its number at build time. A pure function turns the value into its
  number at each check, and another one does it for `now±P`. The mock generator has its own copy of all three.
- A layout with no year is read as the year 2000, one with no day as day 1.
- A mock draws one number between the two bounds and writes it in the layout. A missing bound is replaced by a default:
  1901-01-01 (meant to be year 1, see row 4) and 9999-12-31.
- The bounds of a date-time are written with an ISO date, whatever its `date` layout. `'01-01-2020T00:00:00Z'` is a build
  error today and stays one.

### The bugs

All reproduced end to end on 2026-12-26 with the built compiler: 200 seeds each, every mock given to the generated
validator, clock set to the seeded instant (2023-11-14T22:13:20Z). Row 6: `validate` run on real values.

| #  | Type | Today | Should be | Changes |
| -- | --- | --- | --- | --- |
| 1  | A Temporal format with no parameter: `TFT.Instant`, `ZonedDateTime`, `PlainDate`, `PlainTime`, `PlainDateTime`, `PlainYearMonth` | build error `format-invalid-params`: "cannot specify both `min` and `gt`" (and `max` / `lt`), all six | builds, and means "no bounds", like `TF.Date` | build |
| 2  | Bounded date-time whose date layout is not year first: `date: {format: 'DD-MM-YYYY'}`, also `MM-DD-YYYY`, `YYYY-MM`, `MM-DD`, `DD-MM` | `DD-MM-YYYY`: the value is read as year first. A `min` refuses every value (200 of 200), a `max` accepts every value (`14-03-2025` with a maximum in 2020). The others: 200 of 200 refused with both bounds | the value's date is read in its own layout | validate |
| 3  | Bounded date-time whose time layout has no minutes or no hours: `time: {format: 'HH'}`, `mm`, `ss`, `mm:ss` | `mm:ss`: `T30:15` is read as 30 hours, so `min: '…T30:15'; max: '…T45:00'` refuses its own minimum, and `min: '…T10:15'; max: '…T45:00'` is a build error ("`min` cannot be greater than `max`"). `mm`: `T50` is a build error ("not a valid dateTime value"). Mocks: `HH`, `mm` and `ss` give `0NaN-NaN-NaNTNaN`, `mm:ss` 200 of 200 invalid | the time half of bound, value and mock is read in the declared time layout | build, validate, mocks |
| 4  | Years 0000 to 0099: `TF.StringDate<{min: '0050-01-01'; max: '0060-01-01'}>`, also date-times and `TF.Date` | read as 1900 to 1999. The strings refuse `'0055-01-01'`, a `max` alone refuses `'0045-01-01'`. Mocks 200 of 200 invalid, for `TF.Date` too (its `validate` is right) | the year as written | validate, mocks |
| 5  | A maximum before 1901: `TF.StringDate<{max: '1850-01-01'}>`, also date-times and `TF.Date` | the mock is always 1901-01-01, 200 of 200 invalid | a value inside the bounds | mocks |
| 6  | `TFT.PlainYearMonth<{min: 'now-P30D'}>`, any `W` or `D` | builds, then `validate` throws at every check: "Can only add years or months to PlainYearMonth" | works: 30 days before today, then its month | validate |
| 7  | `gt` on a layout with no day: `TF.StringDate<{format: 'YYYY-MM'; gt: '2020-01'; max: '2020-06'}>` | the mock gives `2020-01`, 30 of 200 invalid | starts at the next month | mocks |
| 8  | One bound on a layout with no year: `{format: 'MM-DD'; max: '02-29'}`, `{format: 'MM-DD'; min: '02-01'}`, also `DD-MM` | 175 of 200 and 11 of 200 invalid: the missing bound is 1901 or 9999, so any month comes out | the missing bound is the first or last day of the year | mocks |
| 9  | A `now` bound on a layout that does not show everything: `YYYY-MM`, `MM-DD`, `DD-MM`, `HH`, `mm`, `ss`, `HH:mm`, `mm:ss`, `HH:mm:ss`, alone or in a date-time | see below | the bound is `now±P` **written in the layout**, then read like a value | validate, mocks |
| 10 | `TFT.PlainTime` with one bound a few microseconds from midnight: `{max: '00:00'}`, `{min: '23:59:59.999995'}` | the mock goes past midnight: `23:59:59.99…`, 200 of 200 invalid, and 153 of 200 | the missing bound stops at the start or end of the day | mocks |
| 11 | `TFT.PlainYearMonth` with only a maximum before about 1521: `{max: '1000-01'}` | the mock throws "Expected positive integer" for 57 of 200 | a month before year 0 is written correctly, same draws | mocks |
| 12 | An empty bound, `min: ''`, also `max`, `gt`, `lt` and their JSON Schema names, on every date, time, date-time, `Date` and Temporal format | builds. `validate` reads it as "no bound". The mock is `0NaN-NaN-NaN` or `Invalid Date`, and throws for Temporal | build error `format-invalid-params`: "`min` cannot be empty (leave it out for no bound)" | build |

Row 9 in detail, on 2023-11-14 at 22:13:20:

| Type | Today | Should be |
| --- | --- | --- |
| `{format: 'YYYY-MM'; min: 'now'; max: 'now+P2M'}` | refuses `2023-11`, this month. Mocks 43 of 200 invalid | accepts `2023-11` to `2024-01` |
| `{format: 'YYYY-MM'; lt: 'now'}` | accepts `2023-11` | refuses it, as `lt: '2023-11'` does |
| `{format: 'MM-DD'; min: 'now-P1M'}` | refuses every value: they are in 2000, now is not. Mocks 200 of 200 invalid | accepts `10-14` and later |
| `{format: 'MM-DD'; max: 'now'}` | accepts every value, `12-25` too | refuses `11-15` and later |
| `{format: 'HH:mm'; min: 'now'; max: 'now+PT1H'}` | refuses `22:13`. Mocks 3 of 200 invalid, 7 of 200 in a date-time with a ten minute window | accepts `22:13` to `23:13` |
| `{format: 'mm'; min: 'now'}` | refuses every value. Mocks 200 of 200 invalid | accepts `13` to `59` |

### Decisions, with reasons

- 9: the ISO date layout already works this way: `now` loses its time of day before the compare, so that a value of today
  passes `min: 'now'`. The fix applies the same rule to every layout. Rejected: change only the mocks. `min: 'now'` would
  still refuse the current month, and `MM-DD` could never have a valid mock.
  Approved by the owner, 2026-12-26. Order: shift first (`now-P1M`), then cut to the layout. Elsewhere: Jakarta Validation
  defines "present" per type ("on a Year, present would mean the whole current year"), Hibernate Validator compares
  `YearMonth.now()`, a Rails gem and Pydantic do the same for days. Joi, Yup and Laravel compare exact moments.
- 12: the owner chose the build error, 2026-12-26, over "no bound" in mocks too. One message for all the formats, with the
  usual format name in front, because Temporal bounds have no build check of their own to refuse it. Searched the repo:
  **no `''` bound anywhere**, in source, default parameters, tests, fixtures, fuzz generators, examples, docs or the drizzle
  packages. The value builders (`TF.stringDate({min: ''})`, `TFT.plainDate({min: ''})`) build today as the types do, and
  go through the same check. The code that reads an empty bound as absent, in the build check and in the string and Temporal
  validators, is then dead and goes. The empty check runs first, so `{min: '', gt: '…'}` gives this message only. Any
  other Temporal bound that does not parse still builds, as today.
- 6: rejected: a build error. The docs list `Y` `M` `W` `D` for this type, the mock generator already accepts days, and a
  string `YYYY-MM` accepts `now-P30D`. Adding the duration to today's date first, then taking the month, gives the same
  answer as today for years and months (12,000 cases over four years of days, no difference).
- 3: a bound whose time half is not in the declared layout (`T10:30` with `HH`) still builds, as today.
- 4 and 5 meet: once year 50 is read as year 50, a range that ends before 1901 is the normal case for row 4.

## Direction

- One commit per bug, each with a test that fails before it. Where the bug is an invalid mock: 200 seeds, each value checked
  with the generated validator, clock set to the seeded instant when the bound uses `now`.
- 2, 3 and 9 share one cause: the date and time layouts do not reach the place that reads the bound or the value. Pass them
  there. The build check, `validate`, the error report and the mocks must all use the same reading.
- 1: the default parameter of the six types becomes `{}`, like `TF.Date`. Tried on a copy of the package: they build, and
  200 of 200 seeds mock the same value as the plain Temporal type.
- 5: use the lower default only when the maximum is not below it. **Do not move the default itself to year 1**: every
  seeded `TF.StringDate` mock would change. With no `min`, start at year 0.
- 9, times: a bound that passes midnight stays past midnight, as today (`max: 'now+PT2H'` at 23:00 accepts every later time).
  Only a layout that does not show the hour takes its own part of the clock.
- **What may move**: `validate` for rows 2, 3, 4, 6 and 9; the build for rows 1 and 3, which accept more, and row 12, **the only one that
  accepts less**; seeded mocks for rows 3, 4, 5, 7, 8, 9, 10 and 11. Some valid mocks of those types change too: `min: '0050-01-01'` alone, one
  bound on `MM-DD`, a `now` bound on a short layout. **Nothing else may move**: no bound, ISO layouts, `HH:mm` and the like
  with fixed bounds, `YYYY-MM` with `min` / `max` / `lt`, `Date`, and Temporal keep every draw and value.
- *Tried:* the mock rows 3 to 5 and 7 to 9 in a copy of the generator, compared with today's over 345 combinations of
  layout and bounds, three clocks, 200 seeds each. Only the types above changed, and their mocks are valid except the ones in
  Limits.
- Prove it again on the real change: compare seeded output before and after over the types not listed, and use the job that
  compares behaviour with the base (it needs its label when values change on purpose).
- **Disk cache.** The text of validators changes under the same type id: the numbers of a bound, and the ids of the
  shared date functions, which are hashes of their code. Raise the cache version to main + 1.
- The strict scriptc suites stay at their pinned counts.
- Anything else found: describe it to the owner with a tiny example, do not build it.
- The implementer plans the details.

## Limits

- **Mocks of a bounded date-time with a gap in its layout can still be invalid**: a date with no day or no year, or a time
  with no hour. `{date: {format: 'YYYY-MM'}; time: {format: 'ISO'}; gt: '2020-01-01T10:20:30Z'; lt: '2020-06-10T20:20:30Z'}`:
  16 of 200. With a `now` bound up to all of them. One draw cannot fit such a layout, the two halves need their own
  draws, which is a new design. `validate` is right for them.
- A range that holds no value stays that way: an invalid mock, and `validate` refuses everything. `gt: '12-31'` on `MM-DD`,
  or `MM-DD` from `now` to `now+P1M` in December: without a year, January comes before December.
- `now-P1M` on the 31st of a month with a shorter one before it lands in the current month for strings and `Date` (March 31
  gives March 3), as today. Temporal lands in the month before.
- Not decided by the owner, so not touched, reported only:
  - a bound inside the `date` or `time` part of a date-time is ignored with no message:
    `TF.StringDateTime<{date: {format: 'ISO'; min: '2020-01-01'}; time: {format: 'ISO'}}>` accepts 1999;
  - `TF.DateFuture` always mocks the current instant. The value is valid;
  - a time bound that passes midnight can mock `24:13`: `{format: 'HH:mm'; min: 'now+PT2H'}` with a seed;
  - one-sided Temporal bounds stay close to the bound, microseconds for an `Instant`.

## Docs

`container/website/content/02.runtypes/03.type-formats/05.date-time.md`, existing section "Relative Date Bounds": one line
saying a relative bound is read in the field's own layout (`YYYY-MM` with `min: 'now'` accepts this month). Same page,
"Date Representations": a date-time's bounds use an ISO date whatever its layout, if the page does not say it. The units
table is right once row 6 is fixed. Row 12 needs one short line where the bounds are introduced: leave a bound out, never
empty. The PR description names row 12 as a breaking change.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Row 12: one test per format family and per bound name, as a type and as a value builder, all with the same message.
- Every row gives the "should be" value, each with its own test and commit, or is reported as not reproducible.
- `validate`, the error report, the build check and the mocks agree on every listed type, outside Limits.
- Nothing else moved: no other `validate` answer, no other seeded mock, with the proof in the PR.
- The disk cache version is raised, with its history line.
- Every validation, mocking, format and fuzz test passes. No scriptc pin was raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
