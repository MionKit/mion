---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Mocks of dates with limits can be outside their limits

## Size

`complex`: two small causes, and one that needs a new way to draw.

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
| 4. past the last time of the day: `TF.StringTime<{format: 'ISO'; gt: '23:59:59.999Z'}>`   | `24:00:00.000Z`, 300 of 300 invalid                   |
| 5. past year 9999 in UTC: `TF.StringDateTime<{min: '9999-12-31T23:00:00-05:00'}>`         | a mock in the year 10000                              |

```ts
type Gap = TF.StringDateTime<{
  date: {format: 'YYYY-MM'};
  time: {format: 'ISO'};
  gt: '2020-01-01T10:20:30Z';
  lt: '2020-06-10T20:20:30Z';
}>;
createMockDataFn<Gap>()(); // '2020-01T02:13:40.331Z', before the limit
```

- A layout has a gap when it leaves out a part: a date with no day or no year, a time with no hour.
- Why 3 fails: the mock draws one moment and writes it with the layout. The day is dropped, so `2020-01-20T02:13`
  becomes `2020-01T02:13`, which is read back as the first of January.
- With no gap the drawn moment and the written one are the same, so one draw is enough.
- Rows 4 and 5: a value fits, but only one the mock never writes: a leap second, or an offset other than `Z`. At the other
  end, `max: '0000-01-01T03:00:00+05:00'` is a "no value fits" build error, though that same text fits.

## Direction

- Row 1: round the limit to the layout, a lower one up, an upper one down. Limits that count from now already do so.
- Row 2: stop at the first or last date the type can hold.
- Row 3: draw the date first, among the months (or days) that hold at least one valid value. Then draw the time
  between the limits left for that date: the first and last date have their own limits, all others have the full day.
- Rows 4 and 5: throw, as no mock can be written in `Z`.

Rejected for row 3: draw again until the value fits. A narrow range can need any number of draws, and seeded values then
depend on it.

Seeded values may change only for the types in the table. The implementer plans the details.

## Limits

Some ranges hold no value, and stay without a valid mock: `mm` over the hour (`min: 'now-PT20M'; max: 'now+PT50M'`), or
`MM-DD` from December into January. With no hour or no year, the end comes before the start.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Rows 4 and 5 throw.
- Rows 1 and 2 give 200 valid mocks of 200, in UTC, New York and Tokyo.
- `Gap`, and one type for each gap (no day, no year, no hour), give 2000 valid mocks of 2000, with fixed limits and with
  limits that count from now.
- Seeded values of every other date type are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
