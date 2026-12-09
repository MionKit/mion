// Native Date format runtime spec — TF.Date<P> validates actual JS
// `Date` objects (not strings), so it can't ride the string-sample
// FORMAT_VALIDATION_SUITE; it gets its own spec exercising validate +
// getValidationErrors with real Date values. Relative `now±P` bounds run under
// fake timers for determinism (same approach as formatRelativeBounds).
//
// Static form only (createValidateFn<TF.Date<…>>()) — the reflection form
// emits the identical body, and same-form equivalence for the brand-lift
// is covered Go-side (native_date_format_test.go).

import type * as TF from '@mionjs/run-types/formats';
import {describe, expect, it} from 'vitest';
import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import '@mionjs/run-types/formats';

describe('TF.Date — base Date check (no bounds)', () => {
  it('accepts a valid Date, rejects non-Date and Invalid Date', () => {
    const validate = createValidateFn<TF.Date>();
    expect(validate(new Date('2020-01-01T00:00:00Z'))).toBe(true);
    expect(validate(new Date('not a date'))).toBe(false); // Invalid Date (NaN)
    expect(validate('2020-01-01')).toBe(false); // a string is not a Date
    expect(validate(123)).toBe(false);
  });
});

describe('TF.Date — absolute min/max bounds', () => {
  it('min/max inclusive window', () => {
    const validate = createValidateFn<TF.Date<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    expect(validate(new Date(Date.UTC(2020, 0, 1, 0, 0, 0)))).toBe(true);
    expect(validate(new Date(Date.UTC(2020, 5, 15)))).toBe(true);
    expect(validate(new Date(Date.UTC(2019, 11, 31, 23, 59, 59)))).toBe(false);
    expect(validate(new Date(Date.UTC(2021, 0, 1)))).toBe(false);
  });

  it('getValidationErrors reports the failing bound via formatPath', () => {
    const getErrors = createGetValidationErrorsFn<TF.Date<{min: '2020-01-01T00:00:00'}>>();
    expect(getErrors(new Date(Date.UTC(2020, 5, 1)))).toEqual([]);
    const errs = getErrors(new Date(Date.UTC(2019, 0, 1)));
    expect(errs.length).toBe(1);
    const fmt = (errs[0] as {format?: {name?: string; formatPath?: string[]}}).format;
    expect(fmt?.name).toBe('nativeDate');
    expect(fmt?.formatPath?.[fmt.formatPath.length - 1]).toBe('min');
  });
});

describe('TF.Date — mock respects bounds (every generated value is valid)', () => {
  const ITERATIONS = 50;

  it('absolute min/max — mock stays in range', () => {
    const validate = createValidateFn<TF.Date<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    const mock = createMockDataFn<TF.Date<{min: '2020-01-01T00:00:00'; max: '2020-12-31T23:59:59'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(value, `iteration ${i}`).toBeInstanceOf(Date);
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('relative max: now — mock never produces a future Date', () => {
    const validate = createValidateFn<TF.Date<{max: 'now'}>>();
    const mock = createMockDataFn<TF.Date<{max: 'now'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });

  it('relative window now-P1Y .. now — mock stays inside', () => {
    const validate = createValidateFn<TF.Date<{min: 'now-P1Y'; max: 'now'}>>();
    const mock = createMockDataFn<TF.Date<{min: 'now-P1Y'; max: 'now'}>>();
    for (let i = 0; i < ITERATIONS; i++) {
      const value = mock();
      expect(validate(value), `iteration ${i}: ${String(value)}`).toBe(true);
    }
  });
});
