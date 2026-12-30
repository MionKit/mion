import {afterEach, expect, it, vi} from 'vitest';
import '@mionjs/run-types/formats';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {relativeNowKey} from '../../../src/formats/datetime/dateTime-pure-fns.ts';
import type {DateFmt, TimeFmt} from '../../../src/formats/datetime/stringDateTimeFormats.ts';

const DATE_LAYOUTS: DateFmt[] = ['ISO', 'YYYY-MM-DD', 'DD-MM-YYYY', 'MM-DD-YYYY', 'YYYY-MM', 'MM-DD', 'DD-MM'];
const TIME_LAYOUTS: TimeFmt[] = ['ISO', 'HH:mm:ss[.mmm]TZ', 'HH:mm:ss[.mmm]', 'HH:mm:ss', 'HH:mm', 'mm:ss', 'HH', 'mm', 'ss'];
const DATE_SPECS = ['now', 'now-P1M', 'now+P1Y2M10D', 'now-P1W', 'now-P2400Y', 'now-P1950Y'];
const TIME_SPECS = ['now', 'now-PT3H', 'now+PT2H', 'now+PT12H30M5S', 'now-PT10M'];
const CLOCKS = [
  Date.UTC(2023, 10, 14, 22, 13, 20),
  Date.UTC(2024, 0, 5, 0, 5, 7, 9),
  Date.UTC(2024, 1, 29, 23, 59, 59, 999),
  Date.UTC(2024, 2, 31, 12),
];

const nowKey = getRTUtils().getPureFn(relativeNowKey) as (
  spec: string,
  dateLayout: string,
  timeLayout: string
) => (at?: number) => number;

afterEach(() => void vi.useRealTimers());

it('a `now` limit read with a clock of its own reads the same as the live one', () => {
  vi.useFakeTimers();
  const specs: [string, DateFmt | '', TimeFmt | ''][] = [];
  for (const spec of [...DATE_SPECS, ...TIME_SPECS, 'now-P1DT2H']) {
    for (const dateLayout of ['', ...DATE_LAYOUTS] as const) {
      for (const timeLayout of ['', ...TIME_LAYOUTS] as const) specs.push([spec, dateLayout, timeLayout]);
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
