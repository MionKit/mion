// Relative-bound runtime spec — the `now±P…` half of the date/time
// min/max feature. The Go matrix (pkg/compiler/resolver/
// datetime_bound_validation_test.go) proves the build-time validation;
// this spec proves the EMITTED check evaluates the relative bound
// against the runtime clock correctly. `Date.now()` / `new Date()` are
// pinned with fake timers so the comparison is deterministic.
//
// Each scenario is created with createValidateFn<TF.StringDate<{... min/max}>>()
// — a static form; the relative semantics are identical under the
// reflection form (same emitted body), and the same-form-equivalence is
// covered by the Go resolver fixtures, so we keep one form here.

import type * as TF from '@mionjs/run-types/formats';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import '@mionjs/run-types/formats';

// Pin "now" to 2026-06-15T12:00:00Z for every test.
const NOW = Date.UTC(2026, 5, 15, 12, 0, 0);

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date(NOW));
});
afterEach(() => {
  vi.useRealTimers();
});

describe('relative date bounds (now±P, date components only)', () => {
  it('min: now-P1Y — rejects dates more than a year ago, accepts within', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: 'now-P1Y'}>>();
    expect(validate('2025-06-15')).toBe(true); // exactly one year ago — inclusive
    expect(validate('2026-01-01')).toBe(true);
    expect(validate('2025-06-14')).toBe(false); // one day before the bound
    expect(validate('2020-01-01')).toBe(false);
  });

  it('max: now+P1M — accepts up to one calendar month ahead', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; max: 'now+P1M'}>>();
    expect(validate('2026-07-15')).toBe(true); // exactly one month ahead
    expect(validate('2026-06-15')).toBe(true); // today
    expect(validate('2026-07-16')).toBe(false); // past the bound
  });

  it('min+max window: now-P7D .. now+P7D', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: 'now-P7D'; max: 'now+P7D'}>>();
    expect(validate('2026-06-15')).toBe(true);
    expect(validate('2026-06-08')).toBe(true);
    expect(validate('2026-06-22')).toBe(true);
    expect(validate('2026-06-07')).toBe(false);
    expect(validate('2026-06-23')).toBe(false);
  });

  // The spec is parsed once with the validator; `now` must still be read on every call.
  it('one validator follows the clock: max now+P1D flips when the clock moves', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; max: 'now+P1D'}>>();
    expect(validate('2026-06-20')).toBe(false);
    vi.setSystemTime(new Date(Date.UTC(2026, 5, 19, 12, 0, 0)));
    expect(validate('2026-06-20')).toBe(true);
  });

  it('one validator follows the clock: native Date min now-PT1H', () => {
    const validate = createValidateFn<TF.Date<{min: 'now-PT1H'}>>();
    const value = new Date(NOW - 30 * 60000);
    expect(validate(value)).toBe(true);
    vi.setSystemTime(new Date(NOW + 60 * 60000));
    expect(validate(value)).toBe(false);
  });

  it('bare now as max — rejects any future date', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; max: 'now'}>>();
    expect(validate('2026-06-15')).toBe(true); // today still passes (inclusive, same day 00:00 <= now)
    expect(validate('2026-06-16')).toBe(false);
  });

  it('bare now on a native Date reads the clock on every check', () => {
    const validate = createValidateFn<TF.Date<{max: 'now'}>>();
    const value = new Date(NOW + 1000);
    expect(validate(value)).toBe(false);
    vi.setSystemTime(new Date(NOW + 1000));
    expect(validate(value)).toBe(true);
  });

  it('bare now on a date string floors to the UTC day as the clock moves', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; max: 'now'}>>();
    expect(validate('2026-06-16')).toBe(false);
    vi.setSystemTime(new Date(Date.UTC(2026, 5, 16, 0, 0, 1)));
    expect(validate('2026-06-16')).toBe(true);
  });
});

describe('relative time bounds (now±P, time components only)', () => {
  // NOW is 12:00:00 UTC → ms-of-day = 43_200_000.
  it('min: now-PT1H — rejects times more than an hour before noon', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; min: 'now-PT1H'}>>();
    expect(validate('11:00')).toBe(true); // exactly one hour before — inclusive
    expect(validate('12:00')).toBe(true);
    expect(validate('10:59')).toBe(false);
  });

  it('max: now+PT2H — accepts up to two hours after noon', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; max: 'now+PT2H'}>>();
    expect(validate('14:00')).toBe(true);
    expect(validate('14:01')).toBe(false);
  });

  it('one validator follows the clock: max now+PT1H', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; max: 'now+PT1H'}>>();
    expect(validate('14:00')).toBe(false);
    vi.setSystemTime(new Date(NOW + 60 * 60000));
    expect(validate('14:00')).toBe(true);
  });
});

describe('relative bounds — mock respects them (every generated value is valid)', () => {
  const ITERATIONS = 50;

  it('TF.StringDate min:now-P1Y max:now+P1M — mock stays in range', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: 'now-P1Y'; max: 'now+P1M'}>>();
    const mock = createMockDataFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: 'now-P1Y'; max: 'now+P1M'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('TF.StringTime min:now-PT1H max:now+PT2H — mock stays in range', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; min: 'now-PT1H'; max: 'now+PT2H'}>>();
    const mock = createMockDataFn<TF.StringTime<{format: 'HH:mm'; min: 'now-PT1H'; max: 'now+PT2H'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('TF.StringDate absolute bounds — mock stays in range', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: '2020-01-01'; max: '2020-12-31'}>>();
    const mock = createMockDataFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: '2020-01-01'; max: '2020-12-31'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });
});

// Exclusive bounds (gt/lt) — the strict twins of min/max. gt/lt EXCLUDE the
// bound value itself (`>`/`<`), where min/max include it (`>=`/`<=`). A
// lower edge is min OR gt and an upper edge is max OR lt (the same edge
// can't be both — rejected build-time), but the two DISTINCT edges combine
// freely, e.g. inclusive-lower `min` + exclusive-upper `lt`.
describe('exclusive date/time bounds (gt/lt)', () => {
  it('TF.StringDate gt — excludes the bound day, accepts the next', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; gt: '2020-01-01'}>>();
    expect(validate('2020-01-01')).toBe(false); // equal to gt — excluded
    expect(validate('2020-01-02')).toBe(true);
    expect(validate('2019-12-31')).toBe(false);
  });

  it('TF.StringDate lt — excludes the bound day, accepts the prior', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; lt: '2020-12-31'}>>();
    expect(validate('2020-12-31')).toBe(false); // equal to lt — excluded
    expect(validate('2020-12-30')).toBe(true);
  });

  it('TF.StringTime gt/lt window — strict on both edges', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; gt: '08:00'; lt: '17:00'}>>();
    expect(validate('08:00')).toBe(false);
    expect(validate('17:00')).toBe(false);
    expect(validate('08:01')).toBe(true);
    expect(validate('16:59')).toBe(true);
  });

  it('TF.StringDate min + lt combine (inclusive lower, exclusive upper)', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; min: '2020-01-01'; lt: '2020-01-03'}>>();
    expect(validate('2020-01-01')).toBe(true); // min inclusive
    expect(validate('2020-01-02')).toBe(true);
    expect(validate('2020-01-03')).toBe(false); // lt exclusive
    expect(validate('2019-12-31')).toBe(false);
  });

  it('TF.Date (native) gt/lt — strict on both epoch edges', () => {
    const validate = createValidateFn<TF.Date<{gt: '2020-01-01T00:00:00'; lt: '2020-01-01T00:00:02'}>>();
    expect(validate(new Date('2020-01-01T00:00:00Z'))).toBe(false);
    expect(validate(new Date('2020-01-01T00:00:02Z'))).toBe(false);
    expect(validate(new Date('2020-01-01T00:00:01Z'))).toBe(true);
  });
});

describe('exclusive bounds — mock respects them (every generated value is valid)', () => {
  const ITERATIONS = 50;

  it('TF.StringDate gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<TF.StringDate<{format: 'YYYY-MM-DD'; gt: '2020-01-01'; lt: '2020-12-31'}>>();
    const mock = createMockDataFn<TF.StringDate<{format: 'YYYY-MM-DD'; gt: '2020-01-01'; lt: '2020-12-31'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('TF.StringTime gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; gt: '08:00'; lt: '17:00'}>>();
    const mock = createMockDataFn<TF.StringTime<{format: 'HH:mm'; gt: '08:00'; lt: '17:00'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('TF.StringDateTime gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<
      TF.StringDateTime<{
        date: {format: 'YYYY-MM-DD'};
        time: {format: 'HH:mm:ss'};
        gt: '2020-01-01T08:00:00';
        lt: '2020-12-31T17:00:00';
      }>
    >();
    const mock = createMockDataFn<
      TF.StringDateTime<{
        date: {format: 'YYYY-MM-DD'};
        time: {format: 'HH:mm:ss'};
        gt: '2020-01-01T08:00:00';
        lt: '2020-12-31T17:00:00';
      }>
    >();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  // Coarse time layout (HH:mm — no seconds): the bound's time half is parsed
  // as ISO, so the value carries fewer ':' segments than ISO; timeStrToMs
  // must tolerate the missing segment (regression guard for that fix).
  it('TF.StringDateTime gt/lt with HH:mm time — mock stays strictly inside', () => {
    const validate = createValidateFn<
      TF.StringDateTime<{
        date: {format: 'YYYY-MM-DD'};
        time: {format: 'HH:mm'};
        gt: '2020-01-01T08:00';
        lt: '2020-12-31T17:00';
      }>
    >();
    const mock = createMockDataFn<
      TF.StringDateTime<{
        date: {format: 'YYYY-MM-DD'};
        time: {format: 'HH:mm'};
        gt: '2020-01-01T08:00';
        lt: '2020-12-31T17:00';
      }>
    >();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('TF.Date (native) gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<TF.Date<{gt: '2020-01-01T00:00:00'; lt: '2021-01-01T00:00:00'}>>();
    const mock = createMockDataFn<TF.Date<{gt: '2020-01-01T00:00:00'; lt: '2021-01-01T00:00:00'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });
});

describe('a now bound is written in the layout, then read like a value', () => {
  // The instant every seeded mock reads as now: 2023-11-14T22:13:20.000Z.
  const SEEDED_NOW = Date.UTC(2023, 10, 14, 22, 13, 20);

  beforeEach(() => {
    vi.setSystemTime(SEEDED_NOW);
  });

  function expectValidMocks(validate: (value: unknown) => boolean, mock: (options: {mock: {seed: number}}) => unknown): void {
    for (let seed = 1; seed <= 200; seed++) {
      const value = mock({mock: {seed}});
      expect(validate(value), `seed ${seed}: ${String(value)}`).toBe(true);
    }
  }

  it('YYYY-MM accepts the current month', () => {
    type Months = TF.StringDate<{format: 'YYYY-MM'; min: 'now'; max: 'now+P2M'}>;
    const validate = createValidateFn<Months>();
    expect(validate('2023-10')).toBe(false);
    expect(validate('2023-11')).toBe(true);
    expect(validate('2024-01')).toBe(true);
    expect(validate('2024-02')).toBe(false);
    const errors = createGetValidationErrorsFn<Months>();
    expect(errors('2023-11')).toEqual([]);
    expect(errors('2023-10').map((error) => error.format?.formatPath)).toEqual([['min']]);
    expectValidMocks(validate, createMockDataFn<Months>());
  });

  it('YYYY-MM accepts the current month, reflection', () => {
    const month: TF.StringDate<{format: 'YYYY-MM'; min: 'now'}> = '2023-11';
    expect(createValidateFn(month)(month)).toBe(true);
  });

  it('YYYY-MM lt and gt refuse the current month', () => {
    type Before = TF.StringDate<{format: 'YYYY-MM'; lt: 'now'}>;
    expect(createValidateFn<Before>()('2023-11')).toBe(false);
    expect(createValidateFn<Before>()('2023-10')).toBe(true);
    expectValidMocks(createValidateFn<Before>(), createMockDataFn<Before>());
    type After = TF.StringDate<{format: 'YYYY-MM'; gt: 'now'}>;
    expect(createValidateFn<After>()('2023-11')).toBe(false);
    expect(createValidateFn<After>()('2023-12')).toBe(true);
    expectValidMocks(createValidateFn<After>(), createMockDataFn<After>());
  });

  it('MM-DD and DD-MM compare inside one year', () => {
    type Min = TF.StringDate<{format: 'MM-DD'; min: 'now-P1M'}>;
    const min = createValidateFn<Min>();
    expect(min('10-13')).toBe(false);
    expect(min('10-14')).toBe(true);
    expect(min('12-31')).toBe(true);
    expectValidMocks(min, createMockDataFn<Min>());
    type Max = TF.StringDate<{format: 'MM-DD'; max: 'now'}>;
    const max = createValidateFn<Max>();
    expect(max('11-14')).toBe(true);
    expect(max('11-15')).toBe(false);
    expect(max('12-25')).toBe(false);
    expectValidMocks(max, createMockDataFn<Max>());
    type DayMonth = TF.StringDate<{format: 'DD-MM'; min: 'now-P1M'; max: 'now'}>;
    const dayMonth = createValidateFn<DayMonth>();
    expect(dayMonth('14-10')).toBe(true);
    expect(dayMonth('14-11')).toBe(true);
    expect(dayMonth('15-11')).toBe(false);
    expectValidMocks(dayMonth, createMockDataFn<DayMonth>());
  });

  it('MM-DD: the shift comes first, across a year and onto 02-29', () => {
    const lastMonth = createValidateFn<TF.StringDate<{format: 'MM-DD'; min: 'now-P1M'}>>();
    vi.setSystemTime(Date.UTC(2024, 0, 20, 5, 0, 0));
    expect(lastMonth('12-19')).toBe(false);
    expect(lastMonth('12-20')).toBe(true);
    expect(lastMonth('01-20')).toBe(false);
    vi.setSystemTime(Date.UTC(2024, 2, 29, 5, 0, 0));
    expect(lastMonth('02-28')).toBe(false);
    expect(lastMonth('02-29')).toBe(true);
    vi.setSystemTime(Date.UTC(2023, 2, 1, 5, 0, 0));
    const yesterday = createValidateFn<TF.StringDate<{format: 'MM-DD'; max: 'now-P1D'}>>();
    expect(yesterday('02-28')).toBe(true);
    expect(yesterday('02-29')).toBe(false);
  });

  it('HH:mm accepts the current minute', () => {
    type Hour = TF.StringTime<{format: 'HH:mm'; min: 'now'; max: 'now+PT1H'}>;
    const validate = createValidateFn<Hour>();
    expect(validate('22:12')).toBe(false);
    expect(validate('22:13')).toBe(true);
    expect(validate('23:13')).toBe(true);
    expect(validate('23:14')).toBe(false);
    expectValidMocks(validate, createMockDataFn<Hour>());
  });

  it('HH and HH:mm:ss are cut to their own unit', () => {
    type Hours = TF.StringTime<{format: 'HH'; min: 'now'}>;
    expect(createValidateFn<Hours>()('21')).toBe(false);
    expect(createValidateFn<Hours>()('22')).toBe(true);
    expectValidMocks(createValidateFn<Hours>(), createMockDataFn<Hours>());
    vi.setSystemTime(SEEDED_NOW + 999);
    const seconds = createValidateFn<TF.StringTime<{format: 'HH:mm:ss'; min: 'now'}>>();
    expect(seconds('22:13:19')).toBe(false);
    expect(seconds('22:13:20')).toBe(true);
  });

  it('mm, ss and mm:ss take their own part of the clock', () => {
    type Minutes = TF.StringTime<{format: 'mm'; min: 'now'}>;
    expect(createValidateFn<Minutes>()('12')).toBe(false);
    expect(createValidateFn<Minutes>()('13')).toBe(true);
    expect(createValidateFn<Minutes>()('59')).toBe(true);
    expectValidMocks(createValidateFn<Minutes>(), createMockDataFn<Minutes>());
    type Seconds = TF.StringTime<{format: 'ss'; max: 'now'}>;
    expect(createValidateFn<Seconds>()('20')).toBe(true);
    expect(createValidateFn<Seconds>()('21')).toBe(false);
    expectValidMocks(createValidateFn<Seconds>(), createMockDataFn<Seconds>());
    type Both = TF.StringTime<{format: 'mm:ss'; gt: 'now-PT10S'; lt: 'now+PT10S'}>;
    expect(createValidateFn<Both>()('13:10')).toBe(false);
    expect(createValidateFn<Both>()('13:11')).toBe(true);
    expect(createValidateFn<Both>()('13:30')).toBe(false);
    expectValidMocks(createValidateFn<Both>(), createMockDataFn<Both>());
    vi.setSystemTime(Date.UTC(2023, 10, 14, 0, 5, 0));
    const wrapped = createValidateFn<TF.StringTime<{format: 'mm'; min: 'now-PT10M'}>>();
    expect(wrapped('54')).toBe(false);
    expect(wrapped('55')).toBe(true);
  });

  it('a layout with the hour still passes midnight', () => {
    vi.setSystemTime(Date.UTC(2023, 10, 14, 23, 0, 30));
    const validate = createValidateFn<TF.StringTime<{format: 'HH:mm'; min: 'now'; max: 'now+PT2H'}>>();
    expect(validate('22:59')).toBe(false);
    expect(validate('23:00')).toBe(true);
    expect(validate('23:59')).toBe(true);
  });

  it('date-times cut both halves', () => {
    type TenMinutes = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; min: 'now'; max: 'now+PT10M'}>;
    const validate = createValidateFn<TenMinutes>();
    expect(validate('2023-11-14T22:12')).toBe(false);
    expect(validate('2023-11-14T22:13')).toBe(true);
    expect(validate('2023-11-14T22:23')).toBe(true);
    expect(validate('2023-11-14T22:24')).toBe(false);
    expectValidMocks(validate, createMockDataFn<TenMinutes>());
    const partial =
      createValidateFn<TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'mm'}; min: 'now'; max: 'now'}>>();
    expect(partial('11-14T12')).toBe(false);
    expect(partial('11-14T13')).toBe(true);
    expect(partial('11-14T14')).toBe(false);
    const month = createValidateFn<TF.StringDateTime<{date: {format: 'YYYY-MM'}; time: {format: 'HH'}; gt: 'now'}>>();
    expect(month('2023-11T22')).toBe(false);
    expect(month('2023-11T23')).toBe(true);
  });

  it('a bound that shows everything stays exact', () => {
    vi.setSystemTime(SEEDED_NOW + 5);
    const native = createValidateFn<TF.Date<{min: 'now'}>>();
    expect(native(new Date(SEEDED_NOW + 4))).toBe(false);
    expect(native(new Date(SEEDED_NOW + 5))).toBe(true);
    const moment = createValidateFn<TF.StringDateTime<{min: 'now'}>>();
    expect(moment('2023-11-14T22:13:20.004Z')).toBe(false);
    expect(moment('2023-11-14T22:13:20.005Z')).toBe(true);
    const time = createValidateFn<TF.StringTime<{format: 'HH:mm:ss[.mmm]'; min: 'now'}>>();
    expect(time('22:13:20.004')).toBe(false);
    expect(time('22:13:20.005')).toBe(true);
    const day = createValidateFn<TF.StringDate<{min: 'now'}>>();
    expect(day('2023-11-13')).toBe(false);
    expect(day('2023-11-14')).toBe(true);
  });
});
