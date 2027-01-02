---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Mocks of dates with limits can be outside their limits

## Size

`complex`: four small causes, and one that needs a new way to draw.

## Order

After the breaking release (owner, 2026-12-31).

It also waits for the change that makes date limits compare real moments, which is in that release and edits the same
code.

## Intent

A mock is valid, or it throws. `validate` is right in every case below.

## Context

Reproduced on `main`, 2026-12-30, default options:

| limit                                                                                     | mock today                                            |
| ----------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| 1. finer than the layout: `TF.StringDateTime`, `min: '2020-01-01T10:30:15'`, time `HH:mm` | can give `10:30`, before the limit: 62 of 200 invalid |
| 2. near the first date there is: `TFT.PlainDate<{max: '-271800-01-01'}>`                  | throws, 117 of 200: the open end is before that date  |
| 3. a layout with a gap: `Gap` below                                                       | 182 of 2000 invalid                                   |
| 3. the same layout, `now` to `now+P90D`                                                   | 149 of 500 invalid                                    |
| 4. no year and one limit: `NoYear` below                                                  | `'04-16T22:02'` in June: 51 of 100 invalid            |
| 5. before the year 0: `TF.StringDate<{max: 'now-P3000Y'}>` (run 2027-01-02)               | `'-973-01-02'`, no date text: 200 of 200 invalid      |

```ts
type Gap = TF.StringDateTime<{
  date: {format: 'YYYY-MM'};
  time: {format: 'ISO'};
  gt: '2020-01-01T10:20:30Z';
  lt: '2020-06-10T20:20:30Z';
}>;
type NoYear = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'HH:mm'}; min: 'now+PT2H'}>;
createMockDataFn<Gap>()(); // '2020-01T02:13:40.331Z', before the limit
```

- A layout has a gap when it leaves out a part: a date with no day or no year, a time with no hour.
- Why 3 fails: the mock draws one moment and writes it with the layout. The day is dropped, so `2020-01-20T02:13`
  becomes `2020-01T02:13`, which is read back as the first of January.
- Why 4 fails: the open end is the year 9999, but the text holds no year and is read back in 2000. So a limit past the last
  minute of the year never throws either (`gt: 'now'` on 31 December, 23:59).
- With no gap the drawn moment and the written one are the same, so one draw is enough.

## Direction

- Row 1: round the limit to the layout, a lower one up, an upper one down. Limits that count from now already do so.
- Row 2: stop at the first or last date the type can hold.
- Row 4: with no year, both ends stay in the year 2000, as `date()` in `datetime/mock.go` does. Nothing left: throw.
- Row 5: a text has no year before 0 or after 9999, so those years are out of reach. Nothing left: throw.
- Row 3: draw the date first, among the months (or days) that hold at least one valid value. Then draw the time
  between the limits left for that date: the first and last date have their own limits, all others have the full day.

Rejected for row 3: draw again until the value fits. A narrow range can need any number of draws, and seeded values then
depend on it.

Seeded values may change only for the types in the table. The implementer plans the details.

## Limits

Some ranges hold no value, and stay without a valid mock: `mm` over the hour (`min: 'now-PT20M'; max: 'now+PT50M'`), or
`MM-DD` from December into January. With no hour or no year, the end comes before the start.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Rows 1 and 2 give 200 valid mocks of 200, in UTC, New York and Tokyo. Row 5 throws.
- `Gap`, and one type for each gap (no day, no year, no hour), give 2000 valid mocks of 2000, with fixed limits and with
  limits that count from now.
- Seeded values of every other date type are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
