// What mocks call for a date, a time or a Temporal value. The limits come from the build.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockDateLayoutId,
  mockDateTimeLayoutId,
  mockEpochMsId,
  mockLimitedMsId,
  mockNextMonthId,
  mockTemporalKeyId,
  mockTimeLayoutId,
} from '../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import type {MockRandom} from './mockRandom.ts';
import {mockSamplingError} from './mockRandomDraws-pure-fns.ts';
import type {SamplingError} from './mockRandomDraws-pure-fns.ts';

export type LayoutText = (ms: number, layout: string) => string;

/** Never before 1901, unless `last` is: then from year 0, or `last` itself when earlier. No draw for one value. **/
export const mockEpochMs = registerPureFnFactory(function () {
  return function _mock_epoch_ms(random: MockRandom, last: number, first?: number): number {
    const start = last < -2177452800000 ? Math.min(-62167219200000, last) : -2177452800000;
    const from = first === undefined ? start : Math.max(start, first);
    return last <= from ? from : from + Math.floor(random.float() * (last - from + 1));
  };
}, mockEpochMsId);

/** `mockEpochMs` between two limits, which throws when no value fits. `cap` gives way to a later `first`. **/
export const mockLimitedMs = registerPureFnFactory(function (utl: RTUtils) {
  const epochMs = utl.getPureFn(mockEpochMs) as (random: MockRandom, last: number, first?: number) => number;
  const samplingError = utl.getPureFn(mockSamplingError) as SamplingError;
  return function _mock_limited_ms(random: MockRandom, last: number, first: number, cap?: number): number {
    if (last < first) throw samplingError('Cannot mock this date or time: right now no value is within its limits.');
    return epochMs(random, cap === undefined ? last : Math.min(last, cap), first);
  };
}, mockLimitedMsId);

export const mockNextMonth = registerPureFnFactory(function () {
  return function _mock_next_month(ms: number): number {
    const date = new Date(ms);
    // Not Date.UTC: it reads the years 0 to 99 as 1900 to 1999.
    date.setUTCMonth(date.getUTCMonth() + 1, 1);
    return date.getTime();
  };
}, mockNextMonthId);

export const mockDateLayout = registerPureFnFactory(function () {
  return function _mock_date_layout(ms: number, layout: string): string {
    const date = new Date(ms);
    const year = String(date.getUTCFullYear()).padStart(4, '0');
    const month = String(date.getUTCMonth() + 1).padStart(2, '0');
    const day = String(date.getUTCDate()).padStart(2, '0');
    switch (layout) {
      case 'DD-MM-YYYY':
        return `${day}-${month}-${year}`;
      case 'MM-DD-YYYY':
        return `${month}-${day}-${year}`;
      case 'YYYY-MM':
        return `${year}-${month}`;
      case 'MM-DD':
        return `${month}-${day}`;
      case 'DD-MM':
        return `${day}-${month}`;
      default:
        return `${year}-${month}-${day}`;
    }
  };
}, mockDateLayoutId);

/** `ms` counts from midnight, and may pass 24 hours. **/
export const mockTimeLayout = registerPureFnFactory(function () {
  return function _mock_time_layout(ms: number, layout: string): string {
    const hours = String(Math.floor(ms / 3600000)).padStart(2, '0');
    const minutes = String(Math.floor((ms % 3600000) / 60000)).padStart(2, '0');
    const seconds = String(Math.floor((ms % 60000) / 1000)).padStart(2, '0');
    const millis = String(ms % 1000).padStart(3, '0');
    switch (layout) {
      case 'ISO':
      case 'HH:mm:ss[.mmm]TZ':
        return `${hours}:${minutes}:${seconds}.${millis}Z`;
      case 'HH:mm:ss[.mmm]':
        return `${hours}:${minutes}:${seconds}.${millis}`;
      case 'HH:mm':
        return `${hours}:${minutes}`;
      case 'mm:ss':
        return `${minutes}:${seconds}`;
      case 'HH':
        return hours;
      case 'mm':
        return minutes;
      case 'ss':
        return seconds;
      default:
        return `${hours}:${minutes}:${seconds}`;
    }
  };
}, mockTimeLayoutId);

export const mockDateTimeLayout = registerPureFnFactory(function (utl: RTUtils) {
  const dateText = utl.getPureFn(mockDateLayout) as LayoutText;
  const timeText = utl.getPureFn(mockTimeLayout) as LayoutText;
  return function _mock_date_time_layout(ms: number, dateLayout: string, separator: string, timeLayout: string): string {
    const day = Math.floor(ms / 86400000) * 86400000;
    return dateText(day, dateLayout) + separator + timeText(ms - day, timeLayout);
  };
}, mockDateTimeLayoutId);

/** A Temporal type's key. A missing edge is 18250 steps from the other, kept within `start` and `end`. **/
export const mockTemporalKey = registerPureFnFactory(function (utl: RTUtils) {
  const samplingError = utl.getPureFn(mockSamplingError) as SamplingError;
  return function _mock_temporal_key(
    random: MockRandom,
    step: bigint,
    first: bigint | undefined,
    last: bigint | undefined,
    start?: bigint,
    end?: bigint
  ): bigint {
    let from = first ?? (last ?? 0n) - step * 18250n;
    if (first === undefined && start !== undefined && from < start) from = start;
    let to = last ?? from + step * 18250n;
    if (last === undefined && end !== undefined && to > end) to = end;
    if (to < from) throw samplingError('Cannot mock this date or time: right now no value is within its limits.');
    if (to === from) return from;
    const count = to - from + 1n;
    const bits = count.toString(2).length;
    const mask = (1n << BigInt(bits)) - 1n;
    let drawn = count;
    // 30 bits of each float are enough: a mock needs spread, not cryptographic quality.
    while (drawn >= count) {
      drawn = 0n;
      for (let bit = 0; bit < bits; bit += 30) drawn = (drawn << 30n) | BigInt(Math.floor(random.float() * (1 << 30)));
      drawn &= mask;
    }
    return from + drawn;
  };
}, mockTemporalKeyId);
