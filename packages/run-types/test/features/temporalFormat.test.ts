/// <reference lib="esnext.temporal" />

// Temporal format family runtime spec — TFT.X<{min,max}> bound
// constraints. Validates that the emitted `Temporal.X.compare(v, bound)`
// checks accept in-range values and reject out-of-range ones, for both
// absolute Temporal-string bounds and relative `now±P` bounds.
//
// Relative bounds use wide margins (now±P1000Y / now±PT1000000H) so the
// boolean assertions hold regardless of the wall clock — no fake timers.
//
// Temporal is the polyfill global (test/support/setup.ts); types resolve via the
// ambient test/support/temporal-ambient.d.ts + the
// @mionjs/run-types/formats/temporal subpath.

import type * as TFT from '@mionjs/run-types/formats/temporal';
import {describe, expect, it} from 'vitest';
import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../util/mockSeeds.ts';

const T = (globalThis as {Temporal: typeof Temporal}).Temporal;

describe('TFT.PlainDate — absolute min/max', () => {
  it('accepts in-range, rejects out-of-range, rejects non-PlainDate', () => {
    const validate = createValidateFn<TFT.PlainDate<{min: '2020-01-01'; max: '2020-12-31'}>>();
    expect(validate(T.PlainDate.from('2020-01-01'))).toBe(true);
    expect(validate(T.PlainDate.from('2020-06-15'))).toBe(true);
    expect(validate(T.PlainDate.from('2020-12-31'))).toBe(true);
    expect(validate(T.PlainDate.from('2019-12-31'))).toBe(false);
    expect(validate(T.PlainDate.from('2021-01-01'))).toBe(false);
    // base instanceof rejects a non-PlainDate WITHOUT throwing on compare
    expect(validate(T.Instant.from('2020-06-15T00:00:00Z'))).toBe(false);
    expect(validate('2020-06-15')).toBe(false);
  });

  it('getValidationErrors reports the failing bound via formatPath', () => {
    const getErrors = createGetValidationErrorsFn<TFT.PlainDate<{min: '2020-01-01'}>>();
    expect(getErrors(T.PlainDate.from('2020-06-15'))).toEqual([]);
    const errs = getErrors(T.PlainDate.from('2019-01-01'));
    expect(errs.length).toBe(1);
    const fmt = (errs[0] as {format?: {name?: string; formatPath?: string[]}}).format;
    expect(fmt?.name).toBe('temporalPlainDate');
    expect(fmt?.formatPath?.[fmt.formatPath.length - 1]).toBe('min');
  });
});

describe('TFT.Instant — absolute bounds', () => {
  it('accepts in-range instants', () => {
    const validate = createValidateFn<TFT.Instant<{min: '2020-01-01T00:00:00Z'; max: '2020-12-31T23:59:59Z'}>>();
    expect(validate(T.Instant.from('2020-06-15T12:00:00Z'))).toBe(true);
    expect(validate(T.Instant.from('2019-06-15T12:00:00Z'))).toBe(false);
    expect(validate(T.Instant.from('2021-06-15T12:00:00Z'))).toBe(false);
  });
});

describe('TFT.PlainTime — absolute bounds', () => {
  it('business hours window', () => {
    const validate = createValidateFn<TFT.PlainTime<{min: '09:00:00'; max: '17:00:00'}>>();
    expect(validate(T.PlainTime.from('12:30:00'))).toBe(true);
    expect(validate(T.PlainTime.from('08:59:59'))).toBe(false);
    expect(validate(T.PlainTime.from('17:00:01'))).toBe(false);
  });
});

describe('TFT.PlainDateTime — absolute bounds', () => {
  it('accepts in-range datetimes', () => {
    const validate = createValidateFn<TFT.PlainDateTime<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    expect(validate(T.PlainDateTime.from('2020-06-15T12:00:00'))).toBe(true);
    expect(validate(T.PlainDateTime.from('2019-06-15T12:00:00'))).toBe(false);
  });
});

describe('Temporal relative now±P bounds (wide margins, clock-independent)', () => {
  it('PlainDate min:now-P1000Y accepts a recent date, rejects an ancient one', () => {
    const validate = createValidateFn<TFT.PlainDate<{min: 'now-P1000Y'}>>();
    expect(validate(T.PlainDate.from('2020-06-15'))).toBe(true);
    expect(validate(T.PlainDate.from('0500-01-01'))).toBe(false);
  });

  it('PlainDate max:now-P1000Y rejects any recent date', () => {
    const validate = createValidateFn<TFT.PlainDate<{max: 'now-P1000Y'}>>();
    expect(validate(T.PlainDate.from('2020-06-15'))).toBe(false);
  });

  it('Instant min:now-PT1000000H accepts recent instants (time-only relative)', () => {
    const validate = createValidateFn<TFT.Instant<{min: 'now-PT1000000H'}>>();
    expect(validate(T.Instant.from('2020-06-15T12:00:00Z'))).toBe(true);
  });

  it('bare now as max rejects the far future', () => {
    const validate = createValidateFn<TFT.PlainDate<{max: 'now'}>>();
    expect(validate(T.PlainDate.from('2999-01-01'))).toBe(false);
  });
});

// Real-clock tests: the parsed bounds are built once with the validator, `now` must still be read per call.
describe('Temporal bounds — parsed once, clock read per call', () => {
  it('one validator follows the clock: lt:now-PT0S flips once time passes', async () => {
    const validate = createValidateFn<TFT.Instant<{lt: 'now-PT0S'}>>();
    const soon = T.Now.instant().add({milliseconds: 1000});
    expect(validate(soon)).toBe(false);
    await new Promise((resolve) => setTimeout(resolve, 1200));
    expect(validate(soon)).toBe(true);
  });

  // Lint fails on an expect-error comment that matches no error, so it pins the build error.
  it('a malformed absolute bound is a build error, and throws when the validator is created', () => {
    // @mion-expect-error format-invalid-params
    expect(() => createValidateFn<{a?: TFT.PlainDate<{min: 'tomorrow'}>}>()).toThrow(RangeError);
  });
});

// Bound-aware mocking — every generated value must re-pass validate for the
// same bounded type, across all orderable Temporal types and both inclusive
// (min/max) and exclusive (gt/lt) bounds.
describe('TFT.X mock — every generated value satisfies its bounds', () => {
  const ITERATIONS = 40;

  it('PlainDate min/max — mock stays in range', () => {
    const validate = createValidateFn<TFT.PlainDate<{min: '2020-01-01'; max: '2020-12-31'}>>();
    const mock = createMockDataFn<TFT.PlainDate<{min: '2020-01-01'; max: '2020-12-31'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('PlainDate gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<TFT.PlainDate<{gt: '2020-01-01'; lt: '2020-01-10'}>>();
    const mock = createMockDataFn<TFT.PlainDate<{gt: '2020-01-01'; lt: '2020-01-10'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('Instant min/max — mock stays in range', () => {
    const validate = createValidateFn<TFT.Instant<{min: '2020-01-01T00:00:00Z'; max: '2020-12-31T23:59:59Z'}>>();
    const mock = createMockDataFn<TFT.Instant<{min: '2020-01-01T00:00:00Z'; max: '2020-12-31T23:59:59Z'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('PlainTime gt/lt — mock stays strictly inside', () => {
    const validate = createValidateFn<TFT.PlainTime<{gt: '09:00:00'; lt: '17:00:00'}>>();
    const mock = createMockDataFn<TFT.PlainTime<{gt: '09:00:00'; lt: '17:00:00'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('PlainDateTime min/max — mock stays in range', () => {
    const validate = createValidateFn<TFT.PlainDateTime<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    const mock = createMockDataFn<TFT.PlainDateTime<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('PlainYearMonth min/max — mock stays in range', () => {
    const validate = createValidateFn<TFT.PlainYearMonth<{min: '2020-01'; max: '2020-12'}>>();
    const mock = createMockDataFn<TFT.PlainYearMonth<{min: '2020-01'; max: '2020-12'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('ZonedDateTime min/max — mock stays in range', () => {
    const validate = createValidateFn<TFT.ZonedDateTime<{min: '2020-01-01T00:00:00[UTC]'; max: '2020-12-31T23:59:59[UTC]'}>>();
    const mock = createMockDataFn<TFT.ZonedDateTime<{min: '2020-01-01T00:00:00[UTC]'; max: '2020-12-31T23:59:59[UTC]'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });

  it('PlainDate relative min:now-P1Y max:now+P1Y — mock stays in range', () => {
    const validate = createValidateFn<TFT.PlainDate<{min: 'now-P1Y'; max: 'now+P1Y'}>>();
    const mock = createMockDataFn<TFT.PlainDate<{min: 'now-P1Y'; max: 'now+P1Y'}>>();
    for (let i = 0; i < ITERATIONS; i++) expect(validate(mock()), `iter ${i}`).toBe(true);
  });
});

describe('a Temporal format with no parameter has no bounds', () => {
  it('static: accepts any value of the type, and mocks like the plain type', () => {
    expect(expectSeedsValid(createMockDataFn<TFT.Instant>(), createValidateFn<TFT.Instant>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.Instant>(), createValidateFn<Temporal.Instant>()).map(String)
    );
    expect(expectSeedsValid(createMockDataFn<TFT.ZonedDateTime>(), createValidateFn<TFT.ZonedDateTime>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.ZonedDateTime>(), createValidateFn<Temporal.ZonedDateTime>()).map(String)
    );
    expect(expectSeedsValid(createMockDataFn<TFT.PlainDate>(), createValidateFn<TFT.PlainDate>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.PlainDate>(), createValidateFn<Temporal.PlainDate>()).map(String)
    );
    expect(expectSeedsValid(createMockDataFn<TFT.PlainTime>(), createValidateFn<TFT.PlainTime>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.PlainTime>(), createValidateFn<Temporal.PlainTime>()).map(String)
    );
    expect(expectSeedsValid(createMockDataFn<TFT.PlainDateTime>(), createValidateFn<TFT.PlainDateTime>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.PlainDateTime>(), createValidateFn<Temporal.PlainDateTime>()).map(String)
    );
    expect(expectSeedsValid(createMockDataFn<TFT.PlainYearMonth>(), createValidateFn<TFT.PlainYearMonth>()).map(String)).toEqual(
      expectSeedsValid(createMockDataFn<Temporal.PlainYearMonth>(), createValidateFn<Temporal.PlainYearMonth>()).map(String)
    );
  });

  it('reflection', () => {
    const day: TFT.PlainDate = T.PlainDate.from('2020-06-15');
    const validate = createValidateFn(day);
    expect(validate(day)).toBe(true);
    expect(validate('2020-06-15')).toBe(false);
  });
});

describe('TFT.PlainYearMonth relative to now in weeks and days', () => {
  it('shifts today, then takes the month', () => {
    const plainDateISO = T.Now.plainDateISO;
    T.Now.plainDateISO = () => T.PlainDate.from('2023-11-14');
    try {
      type Days = TFT.PlainYearMonth<{min: 'now-P30D'}>;
      const days = createValidateFn<Days>();
      expect(days(T.PlainYearMonth.from('2023-09'))).toBe(false);
      expect(days(T.PlainYearMonth.from('2023-10'))).toBe(true);
      expect(createGetValidationErrorsFn<Days>()(T.PlainYearMonth.from('2023-10'))).toEqual([]);
      expectSeedsValid(createMockDataFn<Days>(), days);
      const weeks = createValidateFn<TFT.PlainYearMonth<{max: 'now+P2W'}>>();
      expect(weeks(T.PlainYearMonth.from('2023-11'))).toBe(true);
      expect(weeks(T.PlainYearMonth.from('2023-12'))).toBe(false);
      const months = createValidateFn<TFT.PlainYearMonth<{max: 'now+P1Y1M'}>>();
      expect(months(T.PlainYearMonth.from('2024-12'))).toBe(true);
      expect(months(T.PlainYearMonth.from('2025-01'))).toBe(false);
      const current = createValidateFn<TFT.PlainYearMonth<{max: 'now'}>>();
      expect(current(T.PlainYearMonth.from('2023-11'))).toBe(true);
      expect(current(T.PlainYearMonth.from('2023-12'))).toBe(false);
    } finally {
      T.Now.plainDateISO = plainDateISO;
    }
  });
});

describe('TFT.PlainTime with one bound near midnight', () => {
  it('the mock stays inside the day', () => {
    type Max = TFT.PlainTime<{max: '00:00'}>;
    expect(new Set(expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>()).map(String))).toEqual(
      new Set(['00:00:00'])
    );
    type Min = TFT.PlainTime<{min: '23:59:59.999995'}>;
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
    type Lt = TFT.PlainTime<{lt: '00:00:00.000005'}>;
    expectSeedsValid(createMockDataFn<Lt>(), createValidateFn<Lt>());
  });
});

describe('TFT.PlainYearMonth before year 0', () => {
  it('is mocked with the right month', () => {
    type Max = TFT.PlainYearMonth<{max: '1000-01'}>;
    expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>());
    type Range = TFT.PlainYearMonth<{min: '-000001-11'; max: '-000001-12'}>;
    expect(new Set(expectSeedsValid(createMockDataFn<Range>(), createValidateFn<Range>()).map(String))).toEqual(
      new Set(['-000001-11', '-000001-12'])
    );
  });
});
