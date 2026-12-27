---
type: fix
spec: guidelines
size: complex
status: ready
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

## Direction

| case | option a (recommended)                             | option b                                               |
| ---- | -------------------------------------------------- | ------------------------------------------------------ |
| 1    | build error: put the bound on the date-time itself | check it, so each half has its own bounds: new feature |
| 2    | build error for a year the layout has no place for | read the bound in the year 2000, dropping the year     |
| 3    | name the format the user wrote                     | none                                                   |

Option a of cases 1 and 2 breaks builds that pass today, on purpose: those bounds do not work. The owner confirms it
first. The implementer plans the details.

## Limits

`gt: '12-31'` on `MM-DD` is a valid spelling of an empty range. It stays allowed.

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
