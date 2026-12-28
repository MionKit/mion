import {afterEach, describe, expect, it, vi} from 'vitest';
import '@mionjs/run-types/formats';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {dateStrToMs, relativeNowKey, timeStrToMs} from '../../../src/formats/datetime/dateTime-pure-fns.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {resolveDateKey, resolveEpochKey, resolveTimeKey} from '../../../src/mocking/mockDateTimeBounds.ts';
import type {DateFmt, TimeFmt} from '../../../src/formats/datetime/stringDateTimeFormats.ts';

const DATES: Record<DateFmt, string[]> = {
  ISO: ['0000-01-01', '0099-12-31', '0100-01-01', '1850-06-15', '2020-02-29', '9999-12-31'],
  'YYYY-MM-DD': ['0000-02-29', '0055-01-01', '2020-02-29'],
  'DD-MM-YYYY': ['29-02-0004', '31-12-0099', '10-06-2020'],
  'MM-DD-YYYY': ['02-29-0004', '12-31-0099', '06-10-2020'],
  'YYYY-MM': ['0000-01', '0099-12', '2020-06'],
  'MM-DD': ['01-01', '02-29', '12-31'],
  'DD-MM': ['01-01', '29-02', '31-12'],
};
const TIMES: Record<TimeFmt, string[]> = {
  ISO: ['00:00:00Z', '08:30:10.123Z', '08:30:10+01:30', '23:59:59.999z'],
  'HH:mm:ss[.mmm]TZ': ['08:30:10.123-05:00'],
  'HH:mm:ss[.mmm]': ['08:30:10', '08:30:10.123'],
  'HH:mm:ss': ['08:30:10'],
  'HH:mm': ['08:30', '23:59'],
  'mm:ss': ['08:30', '59:59'],
  HH: ['00', '23'],
  mm: ['00', '59'],
  ss: ['00', '59'],
};
const DATE_SPECS = ['now', 'now-P1M', 'now+P1Y2M10D', 'now-P1W', 'now-P2400Y', 'now-P1950Y'];
const TIME_SPECS = ['now', 'now-PT3H', 'now+PT2H', 'now+PT12H30M5S', 'now-PT10M'];
const CLOCKS = [
  Date.UTC(2023, 10, 14, 22, 13, 20),
  Date.UTC(2024, 0, 5, 0, 5, 7, 9),
  Date.UTC(2024, 1, 29, 23, 59, 59, 999),
  Date.UTC(2024, 2, 31, 12),
];

const dateKey = getRTUtils().getPureFn(dateStrToMs) as (value: string, layout: string) => number;
const timeKey = getRTUtils().getPureFn(timeStrToMs) as (value: string, layout: string) => number;
const nowKey = getRTUtils().getPureFn(relativeNowKey) as (
  spec: string,
  dateLayout: string,
  timeLayout: string
) => (at?: number) => number;

describe('the mock and the validator turn a bound into the same number', () => {
  const random = new MockRandom();
  const dateLayouts = Object.keys(DATES) as DateFmt[];
  const timeLayouts = Object.keys(TIMES) as TimeFmt[];

  afterEach(() => {
    vi.useRealTimers();
  });

  it('fixed bounds', () => {
    for (const layout of dateLayouts) {
      for (const text of DATES[layout]) expect(resolveDateKey(text, layout, random), text).toBe(dateKey(text, layout));
    }
    for (const layout of timeLayouts) {
      for (const text of TIMES[layout]) {
        const ms = timeKey(text, layout);
        expect(resolveTimeKey(text, layout, random), text).toBe(ms);
        const bound = `2020-01-02T${text}`;
        expect(resolveEpochKey(bound, 'ISO', layout, 'T', random), bound).toBe(Date.UTC(2020, 0, 2) + ms);
      }
    }
  });

  it('a date-time bound whose time is not in the declared layout', () => {
    const cases: [string, TimeFmt, number][] = [
      ['10:30:15Z', 'HH:mm:ss', 37815000],
      ['10:30:15.123Z', 'HH:mm:ss[.mmm]', 37815123],
      ['10:30Z', 'HH:mm', 37800000],
      ['10:30', 'HH', 37800000],
      ['10', 'ISO', 36000000],
      ['10', 'HH:mm', 36000000],
      ['10', 'mm:ss', 36000000],
      ['10:30', 'mm', 37800000],
    ];
    for (const [text, layout, ms] of cases) {
      expect(resolveEpochKey(`2020-01-02T${text}`, 'ISO', layout, 'T', random), text).toBe(Date.UTC(2020, 0, 2) + ms);
    }
  });

  it('a clock of its own reads the same as the live one', () => {
    vi.useFakeTimers();
    const specs: [string, DateFmt | '', TimeFmt | ''][] = [];
    for (const spec of [...DATE_SPECS, ...TIME_SPECS, 'now-P1DT2H']) {
      for (const dateLayout of ['', ...dateLayouts] as const) {
        for (const timeLayout of ['', ...timeLayouts] as const) specs.push([spec, dateLayout, timeLayout]);
      }
    }
    for (const clock of CLOCKS) {
      const live = specs.map((spec) => {
        vi.setSystemTime(clock);
        return nowKey(...spec)();
      });
      vi.setSystemTime(0);
      expect(specs.map((spec) => nowKey(...spec)(clock))).toEqual(live);
    }
    expect(nowKey('now', 'ISO', 'ISO')(0)).toBe(0);
  });

  it('now bounds', () => {
    vi.useFakeTimers();
    for (const clock of CLOCKS) {
      vi.setSystemTime(clock);
      for (const layout of dateLayouts) {
        for (const spec of DATE_SPECS) {
          expect(resolveDateKey(spec, layout, random), `${spec} ${layout}`).toBe(nowKey(spec, layout, '')());
        }
      }
      for (const layout of timeLayouts) {
        for (const spec of TIME_SPECS) {
          expect(resolveTimeKey(spec, layout, random), `${spec} ${layout}`).toBe(nowKey(spec, '', layout)());
        }
        for (const dateLayout of dateLayouts) {
          for (const spec of [...DATE_SPECS, ...TIME_SPECS, 'now-P1DT2H']) {
            expect(resolveEpochKey(spec, dateLayout, layout, 'T', random), `${spec} ${dateLayout} ${layout}`).toBe(
              nowKey(spec, dateLayout, layout)()
            );
          }
        }
      }
    }
  });
});
