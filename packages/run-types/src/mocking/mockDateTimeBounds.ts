// Bound-aware mock helpers for the date / time / dateTime string formats and the native Date format: a mock must
// re-pass validate, so it must satisfy the format's min/max bounds.
// The validator compares a value's key against the bound's key on a per-kind scale (see
// pkg/cachegen/typefunctions/formats/datetime/{literals,boundcodegen}.go and the dateStrToMs / timeStrToMs /
// relativeNowKey fns in ./../formats/datetime/dateTime-pure-fns.ts):
//   - date  → UTC epoch ms floored to midnight
//   - time  → milliseconds-of-day
//   - dateTime / native Date → UTC epoch ms
// Mocking is the inverse: resolve [minKey, maxKey] on that scale, pick a random key in range, then FORMAT it back
// into the layout. Formatting truncates to the layout's grid, and because the bounds are themselves valid,
// grid-aligned literals (the Go validator rejects anything else with format-invalid-params), that truncation is monotonic with a
// fixed point at each bound, so the re-parsed key stays within [minKey, maxKey].
// This module MUST therefore mirror the validator's scale math exactly: keep it in sync with literals.go /
// dateTime-pure-fns.ts.

import type {DateFmt, TimeFmt, DateTimeParams} from '../formats/datetime/stringDateTimeFormats.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockDateLayout, mockDateTimeLayout, mockEpochMs, mockNextMonth, mockTimeLayout} from './mockDateDraws-pure-fns.ts';
import type {DateTimeLayoutText, EpochMsDraw, LayoutText, NextMonth} from './mockDateDraws-pure-fns.ts';
import type {MockRandom} from './mockRandom.ts';

// Fill year for yearless date layouts (MM-DD / DD-MM); MUST match Go's defaultFillYear (literals.go) and the JS
// dateStrToMs fill, a leap year so 02-29 is representable.
const FILL_YEAR = 2000;

const MS_PER_DAY = 86400000;
const MS_PER_HOUR = 3600000;
const MS_PER_MIN = 60000;
const MS_PER_SEC = 1000;

// ─────────────────────── relative now±P resolution ───────────────────────
// Mirror of relativeNowKey in dateTime-pure-fns.ts.

function isRelative(bound: string): boolean {
  return bound.startsWith('now');
}

function parseDuration(tail: string): {
  years: number;
  months: number;
  weeks: number;
  days: number;
  hours: number;
  minutes: number;
  seconds: number;
} {
  const out = {years: 0, months: 0, weeks: 0, days: 0, hours: 0, minutes: 0, seconds: 0};
  const body = tail.substring(1); // drop leading 'P'
  const tIdx = body.indexOf('T');
  const datePart = tIdx === -1 ? body : body.substring(0, tIdx);
  const timePart = tIdx === -1 ? '' : body.substring(tIdx + 1);
  const eat = (segment: string, map: Record<string, keyof typeof out>): void => {
    const re = /(\d+)([A-Z])/g;
    let m: RegExpExecArray | null;
    while ((m = re.exec(segment)) !== null) {
      const key = map[m[2]];
      if (key) out[key] = Number(m[1]);
    }
  };
  eat(datePart, {Y: 'years', M: 'months', W: 'weeks', D: 'days'});
  eat(timePart, {H: 'hours', M: 'minutes', S: 'seconds'});
  return out;
}

// Keeps only the units the layout writes: mm:ss drops the hour, HH the minutes.
function cutTime(ms: number, layout: TimeFmt | ''): number {
  if (layout === '') return 0;
  const hidden = layout === 'ss' ? MS_PER_MIN : layout === 'mm' || layout === 'mm:ss' ? MS_PER_HOUR : 0;
  const shownMs = hidden === 0 ? ms : ((ms % hidden) + hidden) % hidden;
  const unit = timeGridMs(layout);
  return Math.floor(shownMs / unit) * unit;
}

function msOfDay(date: Date): number {
  return date.getTime() - Math.floor(date.getTime() / MS_PER_DAY) * MS_PER_DAY;
}

// An empty layout is an absent half.
function resolveRelative(spec: string, dateLayout: DateFmt | '', timeLayout: TimeFmt | '', random: MockRandom): number {
  // `random.now()` is live `Date.now()` natively, a fixed instant under a seed, so `now±P` bounds stay repeatable.
  const result = new Date(random.now());
  const sign = spec[3] === '-' ? -1 : 1;
  const duration = parseDuration(spec.substring(4));
  const timeMs = sign * (duration.hours * MS_PER_HOUR + duration.minutes * MS_PER_MIN + duration.seconds * MS_PER_SEC);
  if (dateLayout === '') return cutTime(msOfDay(result) + timeMs, timeLayout);
  result.setUTCFullYear(result.getUTCFullYear() + sign * duration.years);
  result.setUTCMonth(result.getUTCMonth() + sign * duration.months);
  result.setUTCDate(result.getUTCDate() + sign * (duration.weeks * 7 + duration.days));
  result.setTime(result.getTime() + timeMs);
  const time = cutTime(msOfDay(result), timeLayout);
  if (dateLayout === 'MM-DD' || dateLayout === 'DD-MM') result.setUTCFullYear(FILL_YEAR);
  else if (dateLayout === 'YYYY-MM') result.setUTCDate(1);
  result.setUTCHours(0, 0, 0, 0);
  return result.getTime() + time;
}

// ───────────────────────── absolute literal parsing ─────────────────────────
// Mirrors of dateStrToMs / timeStrToMs / dateTimeEpochMs.

// `Date.UTC` reads the years 0 to 99 as 1900 to 1999. 400 years are always the same number of days.
function utcMidnight(year: number, month: number, day: number): number {
  return Date.UTC(year + 400, month - 1, day) - 146097 * MS_PER_DAY;
}

function dateLiteralToMs(value: string, layout: DateFmt): number {
  const parts = value.split('-');
  let year = FILL_YEAR;
  let month = 1;
  let day = 1;
  switch (layout) {
    case 'DD-MM-YYYY':
      day = Number(parts[0]);
      month = Number(parts[1]);
      year = Number(parts[2]);
      break;
    case 'MM-DD-YYYY':
      month = Number(parts[0]);
      day = Number(parts[1]);
      year = Number(parts[2]);
      break;
    case 'YYYY-MM':
      year = Number(parts[0]);
      month = Number(parts[1]);
      break;
    case 'MM-DD':
      month = Number(parts[0]);
      day = Number(parts[1]);
      break;
    case 'DD-MM':
      day = Number(parts[0]);
      month = Number(parts[1]);
      break;
    default: // ISO / YYYY-MM-DD
      year = Number(parts[0]);
      month = Number(parts[1]);
      day = Number(parts[2]);
  }
  return utcMidnight(year, month, day);
}

function timeLiteralToMs(value: string, layout: TimeFmt): number {
  let body = value;
  if (layout === 'ISO' || layout === 'HH:mm:ss[.mmm]TZ') {
    if (body.endsWith('Z') || body.endsWith('z')) body = body.substring(0, body.length - 1);
    else {
      const plus = body.indexOf('+');
      const minus = body.lastIndexOf('-');
      const cut = plus !== -1 ? plus : minus;
      if (cut > 0) body = body.substring(0, cut);
    }
  }
  if (layout === 'HH') return Number(body) * MS_PER_HOUR;
  if (layout === 'mm') return Number(body) * MS_PER_MIN;
  if (layout === 'ss') return Number(body) * MS_PER_SEC;
  const parts = body.split(':');
  if (layout === 'HH:mm') return Number(parts[0]) * MS_PER_HOUR + Number(parts[1]) * MS_PER_MIN;
  if (layout === 'mm:ss') return Number(parts[0]) * MS_PER_MIN + Number(parts[1]) * MS_PER_SEC;
  // Minutes and seconds can be absent: a dateTime bound's coarser time half ('10:30' or '10') is read as ISO.
  const secParts = (parts[2] ?? '').split('.');
  return (
    Number(parts[0]) * MS_PER_HOUR +
    Number(parts[1] ?? 0) * MS_PER_MIN +
    (secParts[0] ? Number(secParts[0]) : 0) * MS_PER_SEC +
    (secParts[1] ? Number(secParts[1]) : 0)
  );
}

function dateTimeLiteralToMs(value: string, timeLayout: TimeFmt, splitChar: string): number {
  const sep = splitChar || 'T';
  const idx = value.indexOf(sep);
  if (idx < 0) return Date.parse(value);
  const dateMs = dateLiteralToMs(value.substring(0, idx), 'YYYY-MM-DD');
  const timeHalf = value.substring(idx + sep.length);
  // A bound in another layout still builds, read from its hour like Go's lenientTimeMs.
  // ISO reads every layout over 5 characters, and drops a zone.
  const fitsLayout = timeHalf.length <= 5 && timeHalf.length === timeLayout.length;
  const timeMs = timeLiteralToMs(timeHalf, fitsLayout ? timeLayout : 'ISO');
  return dateMs + timeMs;
}

// ───────────────────────────── key resolution ─────────────────────────────

// resolveDateKey returns the epoch-ms (UTC midnight) bound for a date format.
export function resolveDateKey(bound: string, layout: DateFmt, random: MockRandom): number {
  return isRelative(bound) ? resolveRelative(bound, layout, '', random) : dateLiteralToMs(bound, layout);
}

export function resolveTimeKey(bound: string, layout: TimeFmt, random: MockRandom): number {
  return isRelative(bound) ? resolveRelative(bound, '', layout, random) : timeLiteralToMs(bound, layout);
}

export function resolveEpochKey(
  bound: string,
  dateLayout: DateFmt,
  timeLayout: TimeFmt,
  splitChar: string,
  random: MockRandom
): number {
  if (isRelative(bound)) return resolveRelative(bound, dateLayout, timeLayout, random);
  return dateTimeLiteralToMs(bound, timeLayout, splitChar);
}

// ─────────────────────── default (unbounded) ranges ───────────────────────

const DATE_MAX_MS = Date.UTC(9999, 11, 31, 0, 0, 0, 0);

// Max ms-of-day per time layout (the layout's grid ceiling).
function timeMaxMs(layout: TimeFmt): number {
  switch (layout) {
    case 'HH':
      return 23 * MS_PER_HOUR;
    case 'mm':
      return 59 * MS_PER_MIN;
    case 'ss':
      return 59 * MS_PER_SEC;
    case 'HH:mm':
      return 23 * MS_PER_HOUR + 59 * MS_PER_MIN;
    case 'mm:ss':
      return 59 * MS_PER_MIN + 59 * MS_PER_SEC;
    case 'HH:mm:ss':
      return 23 * MS_PER_HOUR + 59 * MS_PER_MIN + 59 * MS_PER_SEC;
    default: // ISO / HH:mm:ss[.mmm](TZ)
      return 23 * MS_PER_HOUR + 59 * MS_PER_MIN + 59 * MS_PER_SEC + 999;
  }
}

// timeGridMs is the exclusive-bound nudge, so a `gt`/`lt` bound excludes its own grid-aligned value
// (e.g. `gt: '08:00'` on `HH:mm` starts at 08:01).
function timeGridMs(layout: TimeFmt): number {
  switch (layout) {
    case 'HH':
      return MS_PER_HOUR;
    case 'mm':
    case 'HH:mm':
      return MS_PER_MIN;
    case 'ss':
    case 'mm:ss':
    case 'HH:mm:ss':
      return MS_PER_SEC;
    default: // ISO / HH:mm:ss[.mmm](TZ) — millisecond resolution
      return 1;
  }
}

// ─────────────────────── bound set → inclusive range ───────────────────────
// The four bounds (min/max inclusive, gt/lt exclusive) collapse to one inclusive [lo, hi] key range: the
// exclusive twins are nudged inward by one `grid` step so they exclude their own key, and the tightest edge wins.

// MinMax-shaped bound inputs, already string|undefined.
interface BoundInputs {
  min?: string;
  max?: string;
  gt?: string;
  lt?: string;
}

function hasBounds(bounds: BoundInputs): boolean {
  return bounds.min !== undefined || bounds.max !== undefined || bounds.gt !== undefined || bounds.lt !== undefined;
}

/** One key of the range, `after` being the first one a `gt` accepts. A contradictory set gives its lower edge. **/
function drawKey(
  bounds: BoundInputs,
  resolve: (bound: string) => number,
  range: {first?: number; last: number},
  grid: number,
  random: MockRandom,
  after = (key: number) => key + grid
): number {
  let {first, last} = range;
  if (bounds.max !== undefined) last = Math.min(last, resolve(bounds.max));
  if (bounds.lt !== undefined) last = Math.min(last, resolve(bounds.lt) - grid);
  const raise = (key: number): void => void (first = first === undefined ? key : Math.max(first, key));
  if (bounds.min !== undefined) raise(resolve(bounds.min));
  if (bounds.gt !== undefined) raise(after(resolve(bounds.gt)));
  return (getRTUtils().getPureFn(mockEpochMs) as EpochMsDraw)(random, last, first);
}

// ───────────────────────────── public builders ─────────────────────────────

// mockBoundedDate: each bound is optional, an absolute literal or a relative now±P.
export function mockBoundedDate(layout: DateFmt, bounds: BoundInputs, random: MockRandom): string {
  const resolve = (bound: string): number => resolveDateKey(bound, layout, random);
  const after = layout === 'YYYY-MM' ? (getRTUtils().getPureFn(mockNextMonth) as NextMonth) : undefined;
  // An unbounded yearless date keeps the full range, or its seeded values would change.
  const inFillYear = hasBounds(bounds) && (layout === 'MM-DD' || layout === 'DD-MM');
  const range = inFillYear ? {first: utcMidnight(FILL_YEAR, 1, 1), last: utcMidnight(FILL_YEAR, 12, 31)} : {last: DATE_MAX_MS};
  const key = drawKey(bounds, resolve, range, MS_PER_DAY, random, after);
  return (getRTUtils().getPureFn(mockDateLayout) as LayoutText)(key, layout);
}

// mockBoundedTime uses the layout's smallest representable unit as the grid step, so an exclusive bound excludes
// its own grid-aligned value.
export function mockBoundedTime(layout: TimeFmt, bounds: BoundInputs, random: MockRandom): string {
  const resolve = (bound: string): number => resolveTimeKey(bound, layout, random);
  const key = drawKey(bounds, resolve, {first: 0, last: timeMaxMs(layout)}, timeGridMs(layout), random);
  return (getRTUtils().getPureFn(mockTimeLayout) as LayoutText)(key, layout);
}

// mockBoundedDateTime honors the nested layouts, splitChar, and top-level min/max/gt/lt bounds.
export function mockBoundedDateTime(params: Partial<DateTimeParams>, random: MockRandom): string {
  const dateLayout = (params.date?.format ?? 'ISO') as DateFmt;
  const timeLayout = (params.time?.format ?? 'ISO') as TimeFmt;
  const splitChar = params.splitChar ?? 'T';
  const bounds: BoundInputs = {min: params.min, max: params.max, gt: params.gt, lt: params.lt};
  if (!hasBounds(bounds)) {
    return `${mockBoundedDate(dateLayout, {}, random)}${splitChar}${mockBoundedTime(timeLayout, {}, random)}`;
  }
  const resolve = (bound: string): number => resolveEpochKey(bound, dateLayout, timeLayout, splitChar, random);
  const key = drawKey(bounds, resolve, {last: DATE_MAX_MS + timeMaxMs(timeLayout)}, timeGridMs(timeLayout), random);
  return (getRTUtils().getPureFn(mockDateTimeLayout) as DateTimeLayoutText)(key, dateLayout, splitChar, timeLayout);
}

// mockBoundedNativeDate works on full UTC epoch ms, with a 1 ms exclusive grid step, a Date's resolution.
export function mockBoundedNativeDate(bounds: BoundInputs, random: MockRandom): Date {
  const resolve = (bound: string): number => resolveEpochKey(bound, 'ISO', 'ISO', 'T', random);
  // Read before the bounds: a live clock may move between two reads.
  return new Date(drawKey(bounds, resolve, {last: random.now()}, 1, random));
}
