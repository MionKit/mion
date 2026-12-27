// Mock builders for the 8 builtin Temporal types, dispatched from mockType.ts's KindClass arm: each produces a
// random VALID instance so the walker's output re-passes validate.
// A FormatTemporalX<{min,max,gt,lt}> brand must also be satisfied, so the orderable types carry a `BoundAdapter`
// mapping an instance to and from one comparable key (epoch nanoseconds, a month index for PlainYearMonth): the
// bound set collapses to one [lo, hi] key range, a key is drawn in range and the instance rebuilt.
// `gt` / `lt` are the exclusive twins of `min` / `max`, nudged inward by one grid step (1 ns, one day for the
// date-only PlainDate, one month for PlainYearMonth), so the value is strictly past the bound.
// PlainMonthDay and Duration have no ordering (no FormatTemporalX), so they ignore bounds.
// `Temporal` is read off globalThis at call time and never imported, so production bundles don't pull a polyfill.
// v1 keeps mocks in the ISO calendar + UTC time zone; calendar / time-zone variety is out of scope.

import {RunTypeSubKind} from '../go-generated/runTypeKind.generated.ts';
import type {MockRandom} from './mockRandom.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';

// Minimal structural views of the global Temporal namespace, avoiding a hard dependency on the Temporal lib types,
// which the repo's tsconfig lib predates.

// A Temporal instance that can be offset by a Duration, used to evaluate relative `now±P` bounds.
interface Shiftable {
  add(duration: unknown): unknown;
  subtract(duration: unknown): unknown;
}

interface TemporalLike {
  PlainDate: {from(s: string): unknown};
  PlainTime: {from(s: string): unknown};
  PlainDateTime: {from(s: string): unknown};
  PlainYearMonth: {from(s: string | {year: number; month: number}): unknown};
  PlainMonthDay: {from(s: string): unknown};
  ZonedDateTime: {from(s: string): unknown};
  Instant: {fromEpochMilliseconds(ms: number): unknown; fromEpochNanoseconds(ns: bigint): unknown; from(s: string): unknown};
  Duration: {from(s: string): unknown};
  Now: {zonedDateTimeISO(): ZonedLike};
}

interface ZonedLike {
  toInstant(): unknown;
  toPlainDate(): unknown;
  toPlainTime(): unknown;
  toPlainDateTime(): unknown;
}

function temporal(): TemporalLike {
  const t = (globalThis as unknown as {Temporal?: TemporalLike}).Temporal;
  if (!t) {
    throw new Error(
      '[mion] Temporal is not available in this runtime. ' +
        'Temporal ships natively in Node 26+ / modern browsers; on older runtimes install a polyfill ' +
        "(e.g. `globalThis.Temporal = require('temporal-polyfill').Temporal`)."
    );
  }
  return t;
}

const pad = (n: number, width = 2): string => String(n).padStart(width, '0');

// Day ≤ 28 avoids month-length edge cases: every month has 28 days.
function randomDateParts(random: MockRandom): {year: number; month: number; day: number} {
  return {year: random.int(1970, 2099), month: random.int(1, 12), day: random.int(1, 28)};
}
function randomTimeParts(random: MockRandom): {hour: number; minute: number; second: number} {
  return {hour: random.int(0, 23), minute: random.int(0, 59), second: random.int(0, 59)};
}

function mockPlainDate(random: MockRandom): unknown {
  const d = randomDateParts(random);
  return temporal().PlainDate.from(`${pad(d.year, 4)}-${pad(d.month)}-${pad(d.day)}`);
}
function mockPlainTime(random: MockRandom): unknown {
  const tm = randomTimeParts(random);
  return temporal().PlainTime.from(`${pad(tm.hour)}:${pad(tm.minute)}:${pad(tm.second)}`);
}
function mockPlainDateTime(random: MockRandom): unknown {
  const d = randomDateParts(random);
  const tm = randomTimeParts(random);
  return temporal().PlainDateTime.from(
    `${pad(d.year, 4)}-${pad(d.month)}-${pad(d.day)}T${pad(tm.hour)}:${pad(tm.minute)}:${pad(tm.second)}`
  );
}
function mockPlainYearMonth(random: MockRandom): unknown {
  const d = randomDateParts(random);
  return temporal().PlainYearMonth.from(`${pad(d.year, 4)}-${pad(d.month)}`);
}
function mockPlainMonthDay(random: MockRandom): unknown {
  const d = randomDateParts(random);
  return temporal().PlainMonthDay.from(`${pad(d.month)}-${pad(d.day)}`);
}
function mockInstant(random: MockRandom): unknown {
  // Random epoch ms within a few decades around the epoch.
  return temporal().Instant.fromEpochMilliseconds(random.int(0, 4102444800000));
}
function mockZonedDateTime(random: MockRandom): unknown {
  const d = randomDateParts(random);
  const tm = randomTimeParts(random);
  return temporal().ZonedDateTime.from(
    `${pad(d.year, 4)}-${pad(d.month)}-${pad(d.day)}T${pad(tm.hour)}:${pad(tm.minute)}:${pad(tm.second)}[UTC]`
  );
}
function mockDuration(random: MockRandom): unknown {
  // A simple, always-valid positive duration.
  return temporal().Duration.from(
    `P${random.int(0, 5)}Y${random.int(0, 11)}M${random.int(0, 27)}DT${random.int(0, 23)}H${random.int(0, 59)}M${random.int(0, 59)}S`
  );
}

// ───────────────────────────── bounded mocking ─────────────────────────────

/** The bound set carried by a FormatTemporalX brand. Each is an absolute
 *  Temporal string literal or a relative `now±P…` spec. **/
export interface TemporalBounds {
  min?: string;
  max?: string;
  gt?: string;
  lt?: string;
}

// Nanoseconds per day, the PlainDate grid: a date-only type steps by whole days, so `gt`/`lt` excludes the bound date.
const NS_PER_DAY = 86_400_000_000_000n;

// A BoundAdapter maps an orderable Temporal type to one comparable bigint key and back, plus the grid step for
// exclusive-bound nudging and the `now` / `from(literal)` constructors resolving relative + absolute bounds.
// Instant-like keys are epoch nanoseconds via the UTC zone; PlainYearMonth uses a month index.
// first / last are the keys of a type that has an end, PlainTime: its missing edge stays inside the day.
interface BoundAdapter {
  grid: bigint;
  first?: bigint;
  last?: bigint;
  now(): unknown;
  fromLiteral(literal: string): unknown;
  key(instance: unknown): bigint;
  fromKey(key: bigint): unknown;
  fallback(): unknown;
}

const REF_DATE = '1970-01-01'; // anchor for PlainTime ↔ epoch-ns

// instantFromNs / nsOf bridge any instant-like instance through a UTC ZonedDateTime, so one ns scale serves
// Instant / ZonedDateTime / PlainDate / PlainTime / PlainDateTime.
function instantFromNs(ns: bigint): {toZonedDateTimeISO(tz: string): ZonedLike} {
  return temporal().Instant.fromEpochNanoseconds(ns) as {toZonedDateTimeISO(tz: string): ZonedLike};
}

function boundAdapter(subKind: number, random: MockRandom): BoundAdapter | undefined {
  const T = temporal();
  // The validator reads the live clock in the host's zone. A seeded value may depend on neither, so it is read in UTC.
  const zonedNow = (): ZonedLike =>
    random.isSeeded ? instantFromNs(BigInt(random.now()) * 1_000_000n).toZonedDateTimeISO('UTC') : T.Now.zonedDateTimeISO();
  switch (subKind) {
    case RunTypeSubKind.temporalInstant:
      return {
        grid: 1n,
        now: () => zonedNow().toInstant(),
        fromLiteral: (s) => T.Instant.from(s),
        key: (i) => (i as {epochNanoseconds: bigint}).epochNanoseconds,
        fromKey: (k) => T.Instant.fromEpochNanoseconds(k),
        fallback: () => mockInstant(random),
      };
    case RunTypeSubKind.temporalZonedDateTime:
      return {
        grid: 1n,
        now: zonedNow,
        fromLiteral: (s) => T.ZonedDateTime.from(s),
        key: (i) => (i as {epochNanoseconds: bigint}).epochNanoseconds,
        fromKey: (k) => instantFromNs(k).toZonedDateTimeISO('UTC'),
        fallback: () => mockZonedDateTime(random),
      };
    case RunTypeSubKind.temporalPlainDate:
      return {
        grid: NS_PER_DAY,
        now: () => zonedNow().toPlainDate(),
        fromLiteral: (s) => T.PlainDate.from(s),
        key: (i) => (i as {toZonedDateTime(tz: string): {epochNanoseconds: bigint}}).toZonedDateTime('UTC').epochNanoseconds,
        fromKey: (k) => instantFromNs(k).toZonedDateTimeISO('UTC').toPlainDate(),
        fallback: () => mockPlainDate(random),
      };
    case RunTypeSubKind.temporalPlainTime:
      return {
        grid: 1n,
        first: 0n,
        last: NS_PER_DAY - 1n,
        now: () => zonedNow().toPlainTime(),
        fromLiteral: (s) => T.PlainTime.from(s),
        key: (i) =>
          (T.PlainDate.from(REF_DATE) as {toPlainDateTime(t: unknown): {toZonedDateTime(tz: string): {epochNanoseconds: bigint}}})
            .toPlainDateTime(i)
            .toZonedDateTime('UTC').epochNanoseconds,
        fromKey: (k) => instantFromNs(k).toZonedDateTimeISO('UTC').toPlainTime(),
        fallback: () => mockPlainTime(random),
      };
    case RunTypeSubKind.temporalPlainDateTime:
      return {
        grid: 1n,
        now: () => zonedNow().toPlainDateTime(),
        fromLiteral: (s) => T.PlainDateTime.from(s),
        key: (i) => (i as {toZonedDateTime(tz: string): {epochNanoseconds: bigint}}).toZonedDateTime('UTC').epochNanoseconds,
        fromKey: (k) => instantFromNs(k).toZonedDateTimeISO('UTC').toPlainDateTime(),
        fallback: () => mockPlainDateTime(random),
      };
    case RunTypeSubKind.temporalPlainYearMonth:
      return {
        grid: 1n, // one month
        now: () => zonedNow().toPlainDate(),
        fromLiteral: (s) => T.PlainYearMonth.from(s),
        key: (i) => {
          const ym = i as {year: number; month: number};
          return BigInt(ym.year) * 12n + BigInt(ym.month - 1);
        },
        fromKey: (k) => {
          // `%` is negative for a month before year 0.
          const month = ((k % 12n) + 12n) % 12n;
          return T.PlainYearMonth.from({year: Number((k - month) / 12n), month: Number(month) + 1});
        },
        fallback: () => mockPlainYearMonth(random),
      };
    default:
      return undefined;
  }
}

// shift offsets an instance by a relative `now±P…` duration tail (e.g. '-P1Y'), mirroring the emitter's add/subtract.
function shift(instance: unknown, sign: number, durationStr: string): unknown {
  const duration = temporal().Duration.from(durationStr);
  const shiftable = instance as Shiftable;
  return sign < 0 ? shiftable.subtract(duration) : shiftable.add(duration);
}

// boundKey resolves one bound string (absolute literal or relative now±P) to the adapter's comparable key.
function boundKey(adapter: BoundAdapter, bound: string): bigint {
  if (bound.startsWith('now')) {
    const rest = bound.slice(3);
    let instance = adapter.now();
    if (rest) instance = shift(instance, rest[0] === '-' ? -1 : 1, rest.slice(1));
    return adapter.key(instance);
  }
  return adapter.key(adapter.fromLiteral(bound));
}

// randomBigIntBelow draws 30 bits at a time for a bigint in [0, n): mocking needs spread, not cryptographic quality.
function randomBigIntBelow(n: bigint, random: MockRandom): bigint {
  if (n <= 1n) return 0n;
  const bits = n.toString(2).length;
  const mask = (1n << BigInt(bits)) - 1n;
  let result: bigint;
  do {
    result = 0n;
    for (let b = 0; b < bits; b += 30) {
      result = (result << 30n) | BigInt(Math.floor(random.float() * (1 << 30)));
    }
    result &= mask;
  } while (result >= n);
  return result;
}

function randBigInt(lo: bigint, hi: bigint, random: MockRandom): bigint {
  if (hi <= lo) return lo;
  return lo + randomBigIntBelow(hi - lo + 1n, random);
}

// mockBoundedTemporal satisfies the bound set, or returns the adapter's unbounded fallback when no bound is set.
function mockBoundedTemporal(adapter: BoundAdapter, bounds: TemporalBounds, random: MockRandom): unknown {
  let lo: bigint | undefined;
  let hi: bigint | undefined;
  const raise = (candidate: bigint): void => {
    if (lo === undefined || candidate > lo) lo = candidate;
  };
  const lower = (candidate: bigint): void => {
    if (hi === undefined || candidate < hi) hi = candidate;
  };
  if (bounds.min !== undefined) raise(boundKey(adapter, bounds.min));
  if (bounds.gt !== undefined) raise(boundKey(adapter, bounds.gt) + adapter.grid);
  if (bounds.max !== undefined) lower(boundKey(adapter, bounds.max));
  if (bounds.lt !== undefined) lower(boundKey(adapter, bounds.lt) - adapter.grid);
  if (lo === undefined && hi === undefined) return adapter.fallback();
  // Back the absent edge off the present one by ~50 years so an open-ended bound still yields varied values.
  const spread = adapter.grid * 18_250n;
  if (lo === undefined) {
    lo = (hi as bigint) - spread;
    if (adapter.first !== undefined && lo < adapter.first) lo = adapter.first;
  }
  if (hi === undefined) {
    hi = lo + spread;
    if (adapter.last !== undefined && hi > adapter.last) hi = adapter.last;
  }
  if (hi < lo) hi = lo; // contradictory bounds — collapse to the lower edge
  return adapter.fromKey(randBigInt(lo, hi, random));
}

// mockTemporal honors FormatTemporalX bounds when present, and returns undefined for a non-Temporal subKind so
// the caller falls through.
export function mockTemporal(subKind: number, bounds: TemporalBounds | undefined, random: MockRandom): unknown {
  if (bounds) {
    const adapter = boundAdapter(subKind, random);
    if (adapter) return mockBoundedTemporal(adapter, bounds, random);
  }
  switch (subKind) {
    case RunTypeSubKind.temporalInstant:
      return mockInstant(random);
    case RunTypeSubKind.temporalZonedDateTime:
      return mockZonedDateTime(random);
    case RunTypeSubKind.temporalPlainDate:
      return mockPlainDate(random);
    case RunTypeSubKind.temporalPlainTime:
      return mockPlainTime(random);
    case RunTypeSubKind.temporalPlainDateTime:
      return mockPlainDateTime(random);
    case RunTypeSubKind.temporalPlainYearMonth:
      return mockPlainYearMonth(random);
    case RunTypeSubKind.temporalPlainMonthDay:
      return mockPlainMonthDay(random);
    case RunTypeSubKind.temporalDuration:
      return mockDuration(random);
    default:
      return undefined;
  }
}

// temporalBoundsFromAnnotation returns undefined when no bound is set, or the annotation isn't a Temporal format.
export function temporalBoundsFromAnnotation(annotation: FormatAnnotation | undefined): TemporalBounds | undefined {
  if (!annotation || !annotation.name || !annotation.name.startsWith('temporal')) return undefined;
  const params = annotation.params ?? {};
  const pick = (key: string): string | undefined => (typeof params[key] === 'string' ? (params[key] as string) : undefined);
  const min = pick('min');
  const max = pick('max');
  const gt = pick('gt');
  const lt = pick('lt');
  if (min === undefined && max === undefined && gt === undefined && lt === undefined) return undefined;
  return {min, max, gt, lt};
}

// isTemporalSubKind reports whether a numeric subKind is a Temporal type.
export function isTemporalSubKind(subKind: number | undefined): boolean {
  return subKind !== undefined && subKind >= RunTypeSubKind.temporalInstant && subKind <= RunTypeSubKind.temporalDuration;
}
