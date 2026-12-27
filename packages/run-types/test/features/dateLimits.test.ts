import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';

describe('limits at the edge of what a layout can write', () => {
  it('build while one value fits', () => {
    const isLastMinute = createValidateFn<TF.StringTime<{format: 'HH:mm'; gt: '23:58'}>>();
    expect(['23:58', '23:59'].map((value) => isLastMinute(value))).toEqual([false, true]);
    const isNextDay = createValidateFn(TF.stringDate({format: 'ISO', gt: '2020-02-28', lt: '2020-03-01'}));
    expect(['2020-02-28', '2020-02-29', '2020-03-01'].map((value) => isNextDay(value))).toEqual([false, true, false]);
    const isFebruary =
      createValidateFn<TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'HH'}; min: '2000-02-01T00'}>>();
    expect(['01-31T23', '02-01T00'].map((value) => isFebruary(value))).toEqual([false, true]);
  });
});

describe('date limits no value fits', () => {
  // Each call is a format-invalid-params error, downgraded; lint fails on an unused downgrade.
  it('are build errors in a type', () => {
    // @mion-downgrade-error format-invalid-params
    const isTime = createValidateFn<TF.StringTime<{format: 'HH:mm'; gt: '23:59'}>>();
    expect(['00:00', '23:59'].some((value) => isTime(value))).toBe(false);
    // @mion-downgrade-error format-invalid-params
    const isTomorrow = createValidateFn<TF.StringDate<{gt: 'now'; lt: 'now+P1D'}>>();
    const today = Math.floor(Date.now() / 86_400_000);
    const nearby = [-1, 0, 1, 2].map((days) => new Date((today + days) * 86_400_000).toISOString().slice(0, 10));
    expect(nearby.some((value) => isTomorrow(value))).toBe(false);
  });

  it('are build errors in a builder', () => {
    // @mion-downgrade-error format-invalid-params
    const isTime = createValidateFn(TF.stringTime({format: 'HH:mm', gt: '23:59'}));
    expect(['00:00', '23:59'].some((value) => isTime(value))).toBe(false);
    // @mion-downgrade-error format-invalid-params
    const isDay = createValidateFn(TF.stringDate({gt: '2020-01-01', lt: '2020-01-02'}));
    expect(['2020-01-01', '2020-01-02'].some((value) => isDay(value))).toBe(false);
  });
});
