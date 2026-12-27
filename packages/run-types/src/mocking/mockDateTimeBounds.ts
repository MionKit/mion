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
import type {MockRandom} from './mockRandom.ts';

// Fill year for yearless date layouts (MM-DD / DD-MM); MUST match Go's defaultFillYear (literals.go) and the JS
// dateStrToMs fill, a leap year so 02-29 is representable.
const FILL_YEAR = 2000;

const MS_PER_DAY = 86400000;
const MS_PER_HOUR = 3600000;
const MS_PER_MIN = 60000;
const MS_PER_SEC = 1000;

// Returns `min` WITHOUT drawing when the range collapses, so a collapsed date bound consumes no PRNG step and the
// draw sequence is preserved; `float()` rather than `int` for the same reason.
function randInt(min: number, max: number, random: MockRandom): number {
  if (max <= min) return min;
  return min + Math.floor(random.float() * (max - min + 1));
}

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

// What a time layout shows of ms: the hour it hides is dropped, then the units below its last one.
function cutTime(ms: number, layout: TimeFmt): number {
  const hidden = layout === 'ss' ? MS_PER_MIN : layout === 'mm' || layout === 'mm:ss' ? MS_PER_HOUR : 0;
  const shownMs = hidden === 0 ? ms : ((ms % hidden) + hidden) % hidden;
  const unit = timeGridMs(layout);
  return Math.floor(shownMs / unit) * unit;
}

function msOfDay(date: Date): number {
  return (
    date.getUTCHours() * MS_PER_HOUR +
    date.getUTCMinutes() * MS_PER_MIN +
    date.getUTCSeconds() * MS_PER_SEC +
    date.getUTCMilliseconds()
  );
}

// An empty layout is an absent half.
function resolveRelative(spec: string, dateLayout: DateFmt | '', timeLayout: TimeFmt | '', random: MockRandom): number {
  // `random.now()` is live `Date.now()` natively, a fixed instant under a seed, so `now±P` bounds stay repeatable.
  const result = new Date(random.now());
  const sign = spec[3] === '-' ? -1 : 1;
  const d = parseDuration(spec.substring(4));
  const timeMs = sign * (d.hours * MS_PER_HOUR + d.minutes * MS_PER_MIN + d.seconds * MS_PER_SEC);
  if (dateLayout === '') return timeLayout === '' ? 0 : cutTime(msOfDay(result) + timeMs, timeLayout);
  if (spec !== 'now') {
    result.setUTCFullYear(result.getUTCFullYear() + sign * d.years);
    result.setUTCMonth(result.getUTCMonth() + sign * d.months);
    result.setUTCDate(result.getUTCDate() + sign * (d.weeks * 7 + d.days));
    result.setTime(result.getTime() + timeMs);
  }
  const time = timeLayout === '' ? 0 : cutTime(msOfDay(result), timeLayout);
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
  // HH:mm:ss, HH:mm:ss[.mmm], ISO: three segments, the seconds one absent when a dateTime bound's time half uses
  // a coarser layout (an 'HH:mm' time joined under a dateTime literal parsed leniently as ISO).
  const secParts = (parts[2] ?? '').split('.');
  return (
    Number(parts[0]) * MS_PER_HOUR +
    Number(parts[1]) * MS_PER_MIN +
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
  // A bound that does not fit the declared layout still builds, read from its hour like Go's lenientTimeMs. With three
  // parts ISO reads every layout, and drops a zone the layout does not have.
  const parts = timeHalf.split(':').length;
  const fitsLayout = parts < 3 && parts === timeLayout.split(':').length;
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

// ───────────────────────────── formatting ─────────────────────────────

function formatDate(ms: number, layout: DateFmt): string {
  const d = new Date(ms);
  const year = String(d.getUTCFullYear()).padStart(4, '0');
  const month = String(d.getUTCMonth() + 1).padStart(2, '0');
  const day = String(d.getUTCDate()).padStart(2, '0');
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
}

function formatTime(msOfDay: number, layout: TimeFmt): string {
  const h = Math.floor(msOfDay / MS_PER_HOUR);
  const m = Math.floor((msOfDay % MS_PER_HOUR) / MS_PER_MIN);
  const s = Math.floor((msOfDay % MS_PER_MIN) / MS_PER_SEC);
  const ms = msOfDay % MS_PER_SEC;
  const hh = String(h).padStart(2, '0');
  const mm = String(m).padStart(2, '0');
  const ss = String(s).padStart(2, '0');
  const mmm = String(ms).padStart(3, '0');
  switch (layout) {
    case 'ISO':
    case 'HH:mm:ss[.mmm]TZ':
      return `${hh}:${mm}:${ss}.${mmm}Z`;
    case 'HH:mm:ss[.mmm]':
      return `${hh}:${mm}:${ss}.${mmm}`;
    case 'HH:mm:ss':
      return `${hh}:${mm}:${ss}`;
    case 'HH:mm':
      return `${hh}:${mm}`;
    case 'mm:ss':
      return `${mm}:${ss}`;
    case 'HH':
      return hh;
    case 'mm':
      return mm;
    case 'ss':
      return ss;
    default:
      return `${hh}:${mm}:${ss}`;
  }
}

// ─────────────────────── default (unbounded) ranges ───────────────────────

// Not year 0: an earlier start would change every seeded date.
const DATE_MIN_MS = Date.UTC(1901, 0, 1, 0, 0, 0, 0);
const DATE_MAX_MS = Date.UTC(9999, 11, 31, 0, 0, 0, 0);

// dateStart is where a range with no lower bound starts, whose upper key is hi. A Date can end before year 0.
function dateStart(hi: number): number {
  return hi < DATE_MIN_MS ? Math.min(utcMidnight(0, 1, 1), hi) : DATE_MIN_MS;
}

function nextMonth(ms: number): number {
  const date = new Date(ms);
  return utcMidnight(date.getUTCFullYear(), date.getUTCMonth() + 2, 1);
}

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

// `resolve` maps a bound string to its key on the scale, startFor(hi)/defaultHi back the absent edges, and grid is
// one representable step for the exclusive nudge. `after` is the first key a gt bound accepts.
function resolveRange(
  bounds: BoundInputs,
  resolve: (bound: string) => number,
  startFor: (hi: number) => number,
  defaultHi: number,
  grid: number,
  after = (key: number) => key + grid
): {lo: number; hi: number} {
  let hi = defaultHi;
  if (bounds.max !== undefined) hi = Math.min(hi, resolve(bounds.max));
  if (bounds.lt !== undefined) hi = Math.min(hi, resolve(bounds.lt) - grid);
  let lo = startFor(hi);
  if (bounds.min !== undefined) lo = Math.max(lo, resolve(bounds.min));
  if (bounds.gt !== undefined) lo = Math.max(lo, after(resolve(bounds.gt)));
  // A contradictory or relative-clock bound set can invert the range; collapse it so randInt stays well-defined.
  if (hi < lo) hi = lo;
  return {lo, hi};
}

// ───────────────────────────── public builders ─────────────────────────────

// mockBoundedDate: each bound is optional, an absolute literal or a relative now±P.
export function mockBoundedDate(layout: DateFmt, bounds: BoundInputs, random: MockRandom): string {
  const resolve = (bound: string): number => resolveDateKey(bound, layout, random);
  const after = layout === 'YYYY-MM' ? nextMonth : undefined;
  // With no bound a yearless date keeps the full range: its seeded values would change.
  const inFillYear = hasBounds(bounds) && (layout === 'MM-DD' || layout === 'DD-MM');
  const start = inFillYear ? () => utcMidnight(FILL_YEAR, 1, 1) : dateStart;
  const end = inFillYear ? utcMidnight(FILL_YEAR, 12, 31) : DATE_MAX_MS;
  const {lo, hi} = resolveRange(bounds, resolve, start, end, MS_PER_DAY, after);
  return formatDate(randInt(lo, hi, random), layout);
}

// mockBoundedTime uses the layout's smallest representable unit as the grid step, so an exclusive bound excludes
// its own grid-aligned value.
export function mockBoundedTime(layout: TimeFmt, bounds: BoundInputs, random: MockRandom): string {
  const grid = timeGridMs(layout);
  const {lo, hi} = resolveRange(
    bounds,
    (b) => resolveTimeKey(b, layout, random),
    () => 0,
    timeMaxMs(layout),
    grid
  );
  return formatTime(randInt(lo, hi, random), layout);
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
  const {lo, hi} = resolveRange(
    bounds,
    (b) => resolveEpochKey(b, dateLayout, timeLayout, splitChar, random),
    dateStart,
    DATE_MAX_MS + timeMaxMs(timeLayout),
    timeGridMs(timeLayout)
  );
  const pick = randInt(lo, hi, random);
  // Truncation to each layout's grid is monotonic with fixed points at the grid-aligned bounds, so the re-parsed
  // key stays within [lo, hi].
  const dayMs = Math.floor(pick / MS_PER_DAY) * MS_PER_DAY;
  const timeOfDay = pick - dayMs;
  return `${formatDate(dayMs, dateLayout)}${splitChar}${formatTime(timeOfDay, timeLayout)}`;
}

// mockBoundedNativeDate works on full UTC epoch ms, with a 1 ms exclusive grid step, a Date's resolution.
export function mockBoundedNativeDate(bounds: BoundInputs, random: MockRandom): Date {
  // `random.now()` for the default upper bound: live `Date.now()` natively, a fixed instant under a seed.
  const {lo, hi} = resolveRange(bounds, (b) => resolveEpochKey(b, 'ISO', 'ISO', 'T', random), dateStart, random.now(), 1);
  return new Date(randInt(lo, hi, random));
}
