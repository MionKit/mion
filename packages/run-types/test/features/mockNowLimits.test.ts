/// <reference lib="esnext.temporal" />

// A mock without a seed reads the clock: near midnight a `now` limit can leave no value.
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import type * as TFT from '@mionjs/run-types/formats/temporal';

const NO_VALUE = 'Cannot mock this date or time: right now no value is within its limits.';
const MOCKS = 20;

beforeEach(() => vi.useFakeTimers({toFake: ['Date']}));
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const range = (size: number): string[] => Array.from({length: size}, (_, value) => String(value).padStart(2, '0'));
const HOURS = range(24);
const SIXTY = range(60);
const PAIRS = SIXTY.flatMap((minute) => SIXTY.map((second) => `${minute}:${second}`));
const MINUTES = HOURS.flatMap((hour) => SIXTY.map((minute) => `${hour}:${minute}`));
const SECONDS = MINUTES.flatMap((minute) => ['00', '01', '30', '59'].map((second) => `${minute}:${second}`));

/** Every mock is valid, or the call throws and none of `all` is valid. Returns the clocks that threw. **/
function clocksWithNoValue(mock: () => unknown, validate: (value: unknown) => boolean, all: readonly string[]): string[] {
  const found: string[] = [];
  for (const clock of ['00:00:00', '01:10:05', '12:00:00', '22:58:59', '23:30:30', '23:59:59']) {
    vi.setSystemTime(`2026-06-15T${clock}Z`);
    if (all.some(validate)) {
      for (let i = 0; i < MOCKS; i++) expect(validate(mock()), clock).toBe(true);
    } else {
      expect(mock, clock).toThrow(NO_VALUE);
      found.push(clock);
    }
  }
  return found;
}

describe('a time mock fits its now limit, or the call throws', () => {
  it('HH:mm', () => {
    type Later = TF.StringTime<{format: 'HH:mm'; min: 'now+PT2H'}>;
    expect(clocksWithNoValue(createMockDataFn<Later>(), createValidateFn<Later>(), MINUTES)).toEqual([
      '22:58:59',
      '23:30:30',
      '23:59:59',
    ]);
    type Earlier = TF.StringTime<{format: 'HH:mm'; max: 'now-PT2H'}>;
    expect(clocksWithNoValue(createMockDataFn<Earlier>(), createValidateFn<Earlier>(), MINUTES)).toEqual([
      '00:00:00',
      '01:10:05',
    ]);
    type After = TF.StringTime<{format: 'HH:mm'; gt: 'now'}>;
    expect(clocksWithNoValue(createMockDataFn<After>(), createValidateFn<After>(), MINUTES)).toEqual(['23:59:59']);
    type Before = TF.StringTime<{format: 'HH:mm'; lt: 'now'}>;
    expect(clocksWithNoValue(createMockDataFn<Before>(), createValidateFn<Before>(), MINUTES)).toEqual(['00:00:00']);
  });

  it('HH:mm, value', () => {
    const later = '23:00' as TF.StringTime<{format: 'HH:mm'; min: 'now+PT2H'}>;
    expect(clocksWithNoValue(createMockDataFn(later), createValidateFn(later), MINUTES)).toHaveLength(3);
  });

  it('HH:mm:ss', () => {
    type Later = TF.StringTime<{format: 'HH:mm:ss'; gt: 'now'; max: 'now+PT1H'}>;
    expect(clocksWithNoValue(createMockDataFn<Later>(), createValidateFn<Later>(), SECONDS).length).toBeGreaterThan(0);
    type Earlier = TF.StringTime<{format: 'HH:mm:ss'; lt: 'now'}>;
    expect(clocksWithNoValue(createMockDataFn<Earlier>(), createValidateFn<Earlier>(), SECONDS)).toEqual(['00:00:00']);
  });

  it('HH, mm and mm:ss', () => {
    type Hour = TF.StringTime<{format: 'HH'; min: 'now+PT2H'}>;
    expect(clocksWithNoValue(createMockDataFn<Hour>(), createValidateFn<Hour>(), HOURS).length).toBeGreaterThan(0);
    type Minute = TF.StringTime<{format: 'mm'; gt: 'now'}>;
    expect(clocksWithNoValue(createMockDataFn<Minute>(), createValidateFn<Minute>(), SIXTY)).toContain('23:59:59');
    type Pair = TF.StringTime<{format: 'mm:ss'; lt: 'now'}>;
    expect(clocksWithNoValue(createMockDataFn<Pair>(), createValidateFn<Pair>(), PAIRS)).toEqual(['00:00:00', '12:00:00']);
  });

  it('a time with a zone', () => {
    type Later = TF.StringTime<{min: 'now+PT2H'}>;
    const validate = createValidateFn<Later>();
    const mock = createMockDataFn<Later>();
    vi.setSystemTime('2026-06-15T23:30:00Z');
    expect(() => mock()).toThrow(NO_VALUE);
    vi.setSystemTime('2026-06-15T21:30:00Z');
    for (let i = 0; i < MOCKS; i++) expect(validate(mock())).toBe(true);
  });
});

describe('the same for dates and Temporal types', () => {
  it('a day that is not here yet', () => {
    type Since = TF.StringDate<{min: '2026-12-31'; max: 'now'}>;
    const mock = createMockDataFn<Since>();
    vi.setSystemTime('2026-06-15T12:00:00Z');
    expect(() => mock()).toThrow(NO_VALUE);
    vi.setSystemTime('2026-12-31T12:00:00Z');
    expect(mock()).toBe('2026-12-31');
  });

  it('a native Date past its maximum, and before its minimum', () => {
    const until = createMockDataFn<TF.Date<{min: 'now'; max: '2026-12-31T00:00:00Z'}>>();
    vi.setSystemTime('2027-01-01T00:00:00Z');
    expect(() => until()).toThrow(NO_VALUE);
    vi.setSystemTime('2026-06-15T12:00:00Z');
    expect(until()).toEqual(new Date('2026-06-15T12:00:00Z'));
    const later = createMockDataFn<TF.Date<{min: 'now+P1D'}>>();
    expect(later()).toEqual(new Date('2026-06-16T12:00:00Z'));
    const window = createMockDataFn<TF.Date<{min: 'now+P1D'; max: 'now+P2D'}>>();
    expect(window()).toEqual(new Date('2026-06-16T12:00:00Z'));
  });

  it('a native Date, value', () => {
    vi.setSystemTime('2027-01-01T00:00:00Z');
    const until = new Date() as TF.Date<{min: 'now'; max: '2026-12-31T00:00:00Z'}>;
    expect(() => createMockDataFn(until)()).toThrow(NO_VALUE);
  });

  it('a date-time and an Instant that are not here yet', () => {
    const text = createMockDataFn<TF.StringDateTime<{min: '2026-12-31T00:00:00Z'; max: 'now'}>>();
    const instant = createMockDataFn<TFT.Instant<{min: '2026-12-31T00:00:00Z'; max: 'now'}>>();
    vi.setSystemTime('2026-06-15T12:00:00Z');
    vi.spyOn(Temporal.Now, 'zonedDateTimeISO').mockReturnValue(Temporal.ZonedDateTime.from('2026-06-15T12:00:00[UTC]'));
    for (const mock of [text, instant]) expect(() => mock()).toThrow(NO_VALUE);
  });

  it('MM-DD past the last day of the year', () => {
    const mock = createMockDataFn<TF.StringDate<{format: 'MM-DD'; gt: 'now'}>>();
    vi.setSystemTime('2026-12-31T12:00:00Z');
    expect(() => mock()).toThrow(NO_VALUE);
    vi.setSystemTime('2026-12-30T12:00:00Z');
    expect(mock()).toBe('12-31');
  });

  it('a PlainTime window that crosses midnight', () => {
    type Soon = TFT.PlainTime<{min: 'now'; max: 'now+PT2H'}>;
    const mock = createMockDataFn<Soon>();
    const clock = vi.spyOn(Temporal.Now, 'zonedDateTimeISO');
    clock.mockReturnValue(Temporal.ZonedDateTime.from('2026-06-15T23:30:00[UTC]'));
    expect(() => mock()).toThrow(NO_VALUE);
    clock.mockReturnValue(Temporal.ZonedDateTime.from('2026-06-15T12:30:00[UTC]'));
    expect(String(mock())).toMatch(/^1[234]:/);
  });

  it('a union goes on with its next member', () => {
    const mock = createMockDataFn<TF.StringTime<{format: 'HH:mm'; min: 'now+PT2H'}> | number>();
    vi.setSystemTime('2026-06-15T23:30:00Z');
    for (let i = 0; i < MOCKS; i++) expect(mock()).toBeTypeOf('number');
  });
});
