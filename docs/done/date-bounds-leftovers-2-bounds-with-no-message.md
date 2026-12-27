---
type: fix
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# Date bounds the build accepts but that do nothing, or refuse everything

## Size

`complex`: new build errors, which can break a build that passes today.

## Intent

A bound the user writes must work or be refused with a clear message. Two spellings do neither, one message names the
wrong format, and one line of the docs misleads.

## Built, not merged

Paused by the owner on 2026-12-27, to finish the generated mocks first. The code, tests and docs page are on the branch
`fix/validate-date-and-time-limits`, reviewed, with no PR. Left to do there:

1. Rebase, then the full test runs, lint, the native suites and the docs examples: none ran on the final code.
2. Its spec (already in `docs/done/`): wide types, and any text that does not start like a date, keep building.
3. Its limits gain three types that still build: `YYYY-MM` with `{min: 'now+P1M'; max: 'now'}`, `ZonedDateTime` limits with
   a zone name less than two days apart, a limit from now past the year 9999.
4. The simplify-comments pass, then the PR with the list of refusals and their messages.

## Context

Checked on `main`, 2026-12-27:

```ts
// 1. A bound inside the date half of a date-time is ignored.
type Since = TF.StringDateTime<{date: {format: 'ISO'; min: '2020-01-01'}; time: {format: 'ISO'}}>;
createValidateFn<Since>()('1999-01-01T00:00:00Z'); // true, no message

// The same bound on a date alone works.
createValidateFn<TF.StringDate<{format: 'ISO'; min: '2020-01-01'}>>()('1999-01-01'); // false

// 2. A layout with no year, and a bound with a year.
type Yearly = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'ISO'}; min: '2020-02-01T00:00:00Z'}>;
createValidateFn<Yearly>()('12-31T00:00:00Z'); // false, and so is every other value

// 3. A bad bound on TF.Date.
TF.Date<{min: '2020-13-01'}>; // error: FormatStringDateTime: `min` "2020-13-01" is not a valid dateTime value
```

- Case 2: a value with no year is read as a day of the year 2000, the bound keeps 2020, so every value is too early.
  `min: '2000-02-01T00:00:00Z'` works. A `MM-DD` date alone takes a bound with no year, `min: '02-01'`, and works.
- Case 3: the message is right about the problem, but the user wrote `TF.Date`.
- The docs say a bound is "written in the type's own ISO form". That is wrong for a layout with no year, where the bound
  is `'02-29'`.
- Reported when the date formats were fixed. The owner's rule there: a fix stays small, everything else is a decision.

## What was built

Owner, 2026-12-27: option a for the three cases above, and every date, time and Temporal limit that no value fits.

`formats/datetime/limits.go`, one check for text dates, `TF.Date` and Temporal: take the first value at or after the lower
limit; the type is refused when it lies past the upper one. A value set says which values a layout can write and how a
limit reads. `temporalLimits.go` reads the usual spelling of a Temporal limit.

| refused                                                    | example                                                        |
| ---------------------------------------------------------- | -------------------------------------------------------------- |
| crossed limits, and equal ones when one is exclusive       | `{min: '2020-01-01'; lt: '2020-01-01'}`                        |
| neighbours, by the step of the layout                      | `HH:mm {gt: '10:00'; lt: '10:01'}`                             |
| past the end of the layout                                 | `MM-DD {gt: '12-31'}`, `HH:mm {gt: '23:59'}`                   |
| two limits from now that fit at no moment                  | `{min: 'now+P2D'; max: 'now+P1D'}`                             |
| a limit from now on a time of day, always past its end     | `HH:mm {min: 'now+PT24H'}`: the sum does not wrap at midnight  |
| a Temporal limit that `from()` throws on                   | `PlainDate {min: '2020-13-01'}`                                |
| a limit inside the date or time half of a date-time        | `{date: {format: 'ISO'; min: '2020-01-01'}}`                   |
| a year other than 2000 on a date-time layout with no year  | `MM-DD`, `min: '2020-02-01T00:00:00Z'`                         |

`TF.Date` messages say `FormatDate`, and Temporal ones their own name.

## Limits

What is not certain still builds:

- An ISO time after `23:59:59.999`: it can have more digits, and a leap second.
- `PlainYearMonth` `{gt: '2020-01'; lt: '2020-02'}`: a month of another calendar can lie between.
- Limits from now on a layout that wraps (`MM-DD`, `mm:ss`), unless both are the same: around new year they can fit.
- A month against days, `now+P1M` and `now+P30D`, and a fixed date against one from now.
- A Temporal limit in a rare spelling, such as `'20200101'`.
- A Temporal limit typed as plain `string`: validators throw at run time, the JSON Schema function works.

## Docs

The date and time formats page, existing part on bounds: say what a bound looks like for a layout that is not a full
date.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each case gives the message above, with a test, and the diagnostics page lists any new code.
- The same bounds written in a place that works still build and give the same answers.
- The release notes name the new errors.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
