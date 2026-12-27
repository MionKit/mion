import {describe, expect, it, vi} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TFT from '@mionjs/run-types/formats/temporal';
import {createMockDataFn} from '@mionjs/run-types/mocking';

describe('a seeded Temporal bound on now does not read the live clock', () => {
  const YEAR_MS = 365 * 24 * 3600 * 1000;
  const twoYearsApart = (mock: () => unknown): [string, string] => {
    const start = Date.now();
    vi.useFakeTimers();
    try {
      vi.setSystemTime(start);
      const first = String(mock());
      vi.setSystemTime(start + 2 * YEAR_MS);
      return [first, String(mock())];
    } finally {
      vi.useRealTimers();
    }
  };

  it('static createMockDataFn<T>()', async () => {
    const seeded = {mock: {seed: 1}};
    const instant = createMockDataFn<TFT.Instant<{max: 'now'}>>();
    const zoned = createMockDataFn<TFT.ZonedDateTime<{max: 'now-P1D'}>>();
    const date = createMockDataFn<TFT.PlainDate<{min: 'now'}>>();
    const time = createMockDataFn<TFT.PlainTime<{min: 'now'}>>();
    const dateTime = createMockDataFn<TFT.PlainDateTime<{min: 'now'}>>();
    const month = createMockDataFn<TFT.PlainYearMonth<{max: 'now'}>>();
    for (const mock of [instant, zoned, date, time, dateTime, month]) {
      const first = String((mock as (options: unknown) => unknown)(seeded));
      await new Promise((resolve) => setTimeout(resolve, 5));
      const [later, muchLater] = twoYearsApart(() => (mock as (options: unknown) => unknown)(seeded));
      expect([later, muchLater]).toEqual([first, first]);
    }
  });

  it('without a seed it still follows the live clock', () => {
    const mock = createMockDataFn<TFT.Instant<{max: 'now'}>>();
    const isValid = createValidateFn<TFT.Instant<{max: 'now'}>>();
    for (let round = 0; round < 50; round++) expect(isValid(mock())).toBe(true);
  });
});
