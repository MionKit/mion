---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Date and time formats with bounds give wrong answers

## Size

`complex`: small fixes in one area, but in both Go (the build and `validate`) and TypeScript (the mock generator), and they
change `validate` answers and seeded mocks for the types listed below. One build error is new (row 12, breaking, approved by
the owner). One commit and one test per bug.

Final: `complex`. One commit per row as planned, no row dropped.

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
- Found while building, reported to the owner and not touched:
  - a fixed bound with only the hour, on a `Date` or a date-time whose time layout is not `HH`, `mm` or `ss`:
    `TF.Date<{min: '2020-01-01T10'}>` mocks an `Invalid Date`. `validate` is right;
  - a fixed bound with a lowercase separator, `min: '2020-01-01t10:30'`: it builds and `validate` is right, the mock reads
    it in local time, or not at all on a short layout;
  - a fixed bound of a date-time with no year keeps the year it is written with, and the value is in 2000:
    `{date: {format: 'MM-DD'}; time: {format: 'ISO'}; min: '2020-02-01T00:00:00Z'}` refuses every value,
    `min: '2000-02-01T00:00:00Z'` works;
  - a time half with two parts on any time layout but `mm:ss`: `min: '2020-01-01T30:15'` is 30 min 15 s in `validate` and 30 hours in
    the mock;
  - a fixed bound finer than the layout: `HH:mm` with `min: '2020-01-01T10:30:15'` can mock `10:30`, below it;
  - a layout with no hour and a window that crosses the hour, `{format: 'mm'; min: 'now-PT20M'; max: 'now+PT50M'}`: it can
    hold no value, like `MM-DD` in December;
  - a Temporal type near the first or last date it can hold: `TFT.PlainDate<{max: '-271800-01-01'}>` throws for 117 of 200
    mocks, the missing edge is past the end;
  - a bad bound on `TF.Date` is reported as `FormatStringDateTime`;
  - the build step that empties the pure function bodies takes the `/` in `shown / unit` for a regular expression, because
    the word ends in `n`, and stops with "unbalanced".
- A value that is refused for its format can get one bound error more or less in the report than before: `2020-01-05` on
  `MM-DD-YYYY` is read as year 5, no longer 1905.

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

## Plan: all twelve rows (approved 2026-12-27)

Built as written, with these additions from the approval:

- Row 12 names the bound as the user wrote it, `minimum` too: an empty alias is not renamed. A type with `''` that a cache
  still holds from before is refused.
- Rows 3 and 9: one test runs the mock's copy and the validator's copy of the date functions on the same bounds and
  compares the numbers.
- The bound with only an hour is not built, it waits for the owner. A bound with a year on a layout with no year is a limit.

### Change, in build order (one commit per row, no shared commit)

Files: Go `pkg/cachegen/typefunctions/formats/datetime/*`, `pkg/reflection/temporal.go`,
`pkg/cachegen/runtype/typeid/formats.go`; TS
`formats/datetime/dateTime-pure-fns.ts`, `formats/datetime/temporalFormats.ts`, `mocking/mockDateTimeBounds.ts`,
`mocking/mockTemporal.ts`.

- Row 1: default parameter of the six Temporal types becomes `{}`.
- Row 12: one Go helper `emptyBounds(params, name)`, run first by `validateMinMax` and by the Temporal `ValidateParams`.
  Message: "FormatX: `min` cannot be empty (leave it out for no bound)". The dead "empty = absent" tests go (build
  check, string and Temporal emit).
- Row 6: the PlainYearMonth clock is `Temporal.Now.plainDateISO()`, then the shift, then `.toPlainYearMonth()`. The
  table row splits its expression in two fields. A bare `now` prints the same text as today.
- Row 2: the Go functions that take `layout string` take a small struct `boundLayout{date, time, split}` (today a
  date-time passes only its separator there). The value's date half is read in the declared layout. The bound's date
  half stays ISO.
- Row 3: same struct. The bound's time half is read in the declared layout first, else by today's tolerant list
  (`T10:30` with `HH` still builds). The value's time half: the declared layout only for `mm`, `ss`, `mm:ss`; for all
  others today's ISO reading is already right and prints the same text. The mock reads the time half in the declared
  layout when it is a short one of the same length (`10:30Z` is not `HH:mm`), else as today.
- Row 4: years are built without the JS "0 to 99 means 1900 to 1999" rule, in `dateStrToMs` and in its mock copy. (Its
  range mocks need row 5, so they are tested there.)
- Row 5: the 1901 start is used only when the maximum is not below it, else `min(year 0, maximum)`. The constant keeps
  its value.
- Row 7: `gt` on `YYYY-MM` starts at the first day of the next month.
- Row 8: on `MM-DD` / `DD-MM` with at least one bound, a missing edge is 2000-01-01 or 2000-12-31.
- Row 9: `relativeNowKey(spec, dateLayout, timeLayout)` replaces `(spec, scale)`: shift, then cut to what the layout
  shows (`YYYY-MM` day 1; no year = 2000; time rounded down to the layout's unit; `mm`, `ss`, `mm:ss` keep only their
  own part of the clock; `HH…` may still pass midnight). The mock's own copy gets the same rule.
- Row 10: PlainTime's missing edge is kept inside the day.
- Row 11: month index divided rounding down, not toward zero.
- Then the disk cache line, docs, the spec.

What changes per row. V = `validate` and the error report, M = seeded mock value, D = number of draws.

| Row | build | V | M | D |
| --- | --- | --- | --- | --- |
| 1 | accepts more | no | no (did not build) | no |
| 2 | no | yes | no | no |
| 3 | accepts more | yes, `mm` `ss` `mm:ss` | yes, `HH` `mm` `ss` `mm:ss` | same, 0 when both edges are equal |
| 4 | no | yes, a value or bound in years 0-99 | yes, same bounds | same |
| 5 | no | no | yes | 0 becomes 1 |
| 6 | no | yes, throws today | no | no |
| 7 | no | no | yes | 1, or 0 when one month is left |
| 8 | no | no | yes | 1, or 0 when one day is left |
| 9 | no | yes | yes | 1, or 0 when one value is left |
| 10 | no | no | only when the edge passed midnight | may be fewer |
| 11 | no | no | throws become values, months before year 0 become right | same |
| 12 | refuses `''` | - | - | - |

What stays exactly as today: no bound, ISO layouts, `HH:mm` and the like with fixed bounds, `YYYY-MM` with fixed `min` /
`max` / `lt`, `Date` and Temporal outside rows 4, 5, 6, 10, 11.
Proof: a scratch file compiled and run on main and on the branch. Every layout x bound set not listed, 200 seeds, 3
clocks: mock value, number of draws, `validate` and error report over a pool of good and broken values. The diff must be
empty. The same run over the listed types shows only the table above. Plus `behaviour-compare` locally and in CI. Plus a
few seeded values of unlisted types pinned in a test.

Disk cache: yes, `FormatVersion` 51 to 52 (main + 1 at merge), one line. It is raised in the first commit that changes a
validator's text (row 6).

### Reuse and new

Extended: `validateMinMax`, `comparableLiteral`, `lenientTimeMs`, `valueKeyExpr`, `boundExpr`, `resolveRange`, the
Temporal adapter. New, all private, mainly: the struct `boundLayout` (three layouts cannot travel in one string), `emptyBounds`
(Temporal has no shared bound check to hang it on), one field on `TemporalInfo`, one "cut to the layout" function in the
mock (the package build empties the pure function file, so the mock cannot call it there, the reason a copy already
exists). No new file in src, flag, diagnostic or public API.

### Risks

- Breaking: row 12 only. Checked: no `''` bound in the repo.
- Emitted text: every validator with a `now` bound or a string date with a bound names a new function id. Answers are
  proven by the compare above.
- Speed of a date check: no `Date` object added, year + 400 with a fixed ms correction. For ISO the relative clock does
  no extra work beyond two tests decided once.
- scriptc strict pins: run `features/inlineFactoryCalls` and the DateTime suites before the push. Pins never raised.
- Error report of a broken value: `mm:ss`, `mm`, `ss` and non ISO dates only (listed types). For `HH:mm` and the like
  the text stays, so the report stays.
- Merge order with part 1: whoever is second rebases, only the cache number and the generated ids can clash.

### Tests

Each seen failing first.

- `test/features/dateTimeBoundLayouts.test.ts`, new, in the scriptc list: rows 2, 3, 4, 5, 7, 8 with fixed bounds.
  `validate`, error report, 200 seeded mocks. Plus the pinned unlisted values.
- `test/features/formatRelativeBounds.test.ts` (JS only today, fake clock): row 9, each line of the detail table,
  date-times included.
- `test/features/temporalFormat.test.ts`: rows 1, 6, 10, 11. The file has no scriptc build (no Temporal), its count of
  not compiled tests goes up by the new tests, no pin.
- Go: `bounds_test.go` and the resolver matrix `datetime_bound_validation_test.go`: rows 1, 3 (build), 12: per family
  and per bound name, the JSON Schema names too, as a type and as a value builder.
- Type and value call shapes both, one pair per file.
