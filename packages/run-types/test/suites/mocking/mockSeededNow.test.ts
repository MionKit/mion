import {describe, expect, it, vi} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as TFT from '@mionjs/run-types/formats/temporal';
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

  it('value-first createMockDataFn(schema)', () => {
    const mock = createMockDataFn(TFT.instant({max: 'now'}));
    const [now, later] = twoYearsApart(() => mock({mock: {seed: 1}}));
    expect(later).toBe(now);
  });

  it('without a seed it follows the live clock, in the zone of the host as the validator does', () => {
    const instant = createMockDataFn<TFT.Instant<{max: 'now'}>>();
    expect(Math.abs(instant().epochMilliseconds - Date.now())).toBeLessThan(60_000);
    const hostZone = process.env.TZ;
    try {
      for (const zone of ['America/Los_Angeles', 'Asia/Tokyo', 'UTC']) {
        process.env.TZ = zone;
        for (let round = 0; round < 20; round++) {
          expect(createValidateFn<TFT.PlainDateTime<{max: 'now'}>>()(createMockDataFn<TFT.PlainDateTime<{max: 'now'}>>()())).toBe(
            true
          );
          expect(createValidateFn<TFT.PlainDate<{max: 'now'}>>()(createMockDataFn<TFT.PlainDate<{max: 'now'}>>()())).toBe(true);
        }
        const start = createMockDataFn<TFT.PlainDateTime<{min: 'now'}>>()();
        const behind = start.until(Temporal.Now.plainDateTimeISO()).total('minutes');
        expect(Math.abs(behind)).toBeLessThan(1);
      }
    } finally {
      if (hostZone === undefined) delete process.env.TZ;
      else process.env.TZ = hostZone;
    }
  });
});

describe('a seeded `any` does not read the live clock', () => {
  // A Date built when the module loads repeats inside one process, so only a second load at another time shows it.
  it('gives the same value in a process started later', async () => {
    const loadedAt = async (time: number) => {
      vi.resetModules();
      vi.useFakeTimers({now: time});
      const {anyValuesList} = await import('../../../src/mocking/constants.mock.ts');
      return anyValuesList.filter((value) => value instanceof Date);
    };
    try {
      const dates = await loadedAt(1);
      expect(dates.length).toBeGreaterThan(0);
      expect(await loadedAt(2)).toEqual(dates);
    } finally {
      vi.useRealTimers();
    }
  });
});
