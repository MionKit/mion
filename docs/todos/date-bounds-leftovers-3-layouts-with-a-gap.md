---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Mocks of a bounded date-time whose layout has a gap can be invalid

## Size

`complex`: the draw needs a new design, one draw cannot fit such a layout.

## Intent

A date-time layout can leave out a part: a date with no day, a date with no year, a time with no hour. With bounds, the
mock of such a type can still be outside them.

## Context

Reproduced on `main`, 2026-12-27:

```ts
type Gap = TF.StringDateTime<{
  date: {format: 'YYYY-MM'};
  time: {format: 'ISO'};
  gt: '2020-01-01T10:20:30Z';
  lt: '2020-06-10T20:20:30Z';
}>;
createMockDataFn<Gap>()(); // '2020-01T02:13:40.331Z', before the bound. About 1 in 15 are invalid
```

With a bound that counts from now, up to all of them are invalid. `validate` is right.

- Why: the mock draws one moment between the bounds and writes it with the layout. Here the day is dropped, so
  `2020-01-20T02:13` becomes `2020-01T02:13`, which is read back as the first of January at `02:13`: before the bound.
- For a layout with no gap the drawn moment and the written one are the same, so one draw is enough.
- Reported when the date formats were fixed. Left out there because it needs a new design.

## Direction

Draw the date half first, among the months (or days) that hold at least one valid value. Then draw the time half between
the bounds that are left for that date: the first and last date have their own limits, all others have the full day.

Rejected: draw again until the value fits. It is simple, but a narrow range can need any number of draws, and seeded
values then depend on it.

Seeded values may change only for bounded date-times with a gap. The implementer plans the details.

## Limits

Some ranges hold no value, and stay without a valid mock: `mm` over the hour (`min: 'now-PT20M'; max: 'now+PT50M'`), or
`MM-DD` from December into January. With no hour or no year, the end comes before the start.

## Docs

Docs: none, because no documented behaviour changes.

## Done when

- The example, and one type for each gap (no day, no year, no hour), give 2000 valid mocks of 2000, with fixed bounds and
  with bounds that count from now.
- Seeded values of every layout without a gap are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
