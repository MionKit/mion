import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../util/mockSeeds.ts';

describe('a fraction of a second is read as one', () => {
  type Late = TF.StringTime<{format: 'ISO'; min: '10:00:00.100Z'}>;
  const texts = ['10:00:00.5Z', '10:00:00.500Z', '10:00:00.05Z', '10:00:00.1Z', '10:00:00.099999Z', '10:00:00.123456789Z'];
  const answers = [true, true, false, true, false, true];

  it('in a time, static', () => {
    const validate = createValidateFn<Late>();
    expect(texts.map((text) => validate(text))).toEqual(answers);
  });

  it('in a time, reflection', () => {
    const late: Late = '10:00:00.5Z';
    const validate = createValidateFn(late);
    expect(texts.map((text) => validate(text))).toEqual(answers);
  });

  it('in a maximum and in the error report', () => {
    type Early = TF.StringDateTime<{max: '2020-01-01T10:00:00.5Z'}>;
    const validate = createValidateFn<Early>();
    expect(validate('2020-01-01T10:00:00.123456789Z')).toBe(true);
    expect(validate('2020-01-01T10:00:00.500999Z')).toBe(true);
    expect(validate('2020-01-01T10:00:00.51Z')).toBe(false);
    const errors = createGetValidationErrorsFn<Early>();
    expect(errors('2020-01-01T10:00:00.123456789Z')).toEqual([]);
    expect(errors('2020-01-01T10:00:00.51Z').map((error) => error.format?.formatPath)).toEqual([['max']]);
  });

  it('in the limit of a Date', () => {
    const validate = createValidateFn<TF.Date<{gt: '2020-01-01T10:00:00.5'; max: '2020-01-01T10:00:00.750000Z'}>>();
    const at = (ms: number): Date => new Date(Date.UTC(2020, 0, 1, 10, 0, 0, ms));
    expect([500, 501, 750, 751].map((ms) => validate(at(ms)))).toEqual([false, true, true, false]);
  });
});

describe('a limit compares moments: an offset counts', () => {
  type Since = TF.Date<{min: '2020-01-01T10:00:00+05:00'}>;
  const dates = ['2020-01-01T04:59:59.999Z', '2020-01-01T05:00:00Z', '2020-01-01T06:00:00Z'].map((text) => new Date(text));

  it('in the limit of a Date, static', () => {
    const validate = createValidateFn<Since>();
    expect(dates.map((date) => validate(date))).toEqual([false, true, true]);
  });

  it('in the limit of a Date, reflection', () => {
    const since = new Date('2020-01-01T06:00:00Z') as Since;
    const validate = createValidateFn(since);
    expect(dates.map((date) => validate(date))).toEqual([false, true, true]);
  });

  it('a time alone compares by its time of day in UTC', () => {
    const fromTen = createValidateFn<TF.StringTime<{format: 'ISO'; min: '10:00:00Z'}>>();
    expect(fromTen('01:00:00+05:00')).toBe(true); // 20:00:00Z
    expect(fromTen('10:00:00+05:00')).toBe(false); // 05:00:00Z
    expect(fromTen('05:00:00-05:00')).toBe(true);
    expect(fromTen('22:00:00-05:00')).toBe(false); // 03:00:00Z
    const wraps = createValidateFn<TF.StringTime<{format: 'ISO'; min: '22:00:00-05:00'; lt: '02:00:00-05:00'}>>();
    expect(['02:59:59Z', '03:00:00Z', '23:00:00-05:00', '07:00:00Z'].map((text) => wraps(text))).toEqual([
      false,
      true,
      true,
      false,
    ]);
  });

  it('a limit that differs only in its offset gives another answer', () => {
    expect(createValidateFn<TF.StringTime<{format: 'ISO'; min: '10:00:00Z'}>>()('07:00:00Z')).toBe(false);
    expect(createValidateFn<TF.StringTime<{format: 'ISO'; min: '10:00:00+05:00'}>>()('07:00:00Z')).toBe(true);
    expect(createValidateFn<TF.StringTime<{format: 'ISO'; min: '10:00:00-05:00'}>>()('12:00:00Z')).toBe(false);
  });

  it('a leap second comes last, whatever its offset', () => {
    const late = createValidateFn<TF.StringTime<{format: 'ISO'; gt: '23:59:59Z'}>>();
    expect(['23:59:59Z', '23:59:60Z', '01:29:60+01:30'].map((text) => late(text))).toEqual([false, true, true]);
  });

  it('a date-time moves to another day, and the error report agrees', () => {
    type Year = TF.StringDateTime<{min: '2020-01-01T00:00:00Z'; lt: '2021-01-01T00:00:00Z'}>;
    const validate = createValidateFn<Year>();
    const errors = createGetValidationErrorsFn<Year>();
    const paths = (text: string): unknown => errors(text).map((error) => error.format?.formatPath);
    expect(validate('2020-01-01T01:00:00+05:00')).toBe(false);
    expect(paths('2020-01-01T01:00:00+05:00')).toEqual([['min']]);
    expect(validate('2019-12-31T22:00:00-05:00')).toBe(true);
    expect(paths('2019-12-31T22:00:00-05:00')).toEqual([]);
    expect(paths('2020-12-31T22:00:00-05:00')).toEqual([['lt']]);
  });

  it('a limit with no offset is UTC, beside a value with one and the other way round', () => {
    const plain = createValidateFn<TF.StringDateTime<{min: '2020-01-01T10:00:00'}>>();
    expect(plain('2020-01-01T10:00:00Z')).toBe(true);
    expect(plain('2020-01-01T10:00:00+05:00')).toBe(false);
    expect(plain('2020-01-01T05:00:00-05:00')).toBe(true);
    type Minutes = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; min: '2020-01-01T10:00:00+05:00'}>;
    expect(['2020-01-01T04:59', '2020-01-01T05:00'].map((text) => createValidateFn<Minutes>()(text))).toEqual([false, true]);
  });

  it('a layout with no year is read in the year 2000', () => {
    type Yearless = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'ISO'}; min: '2000-01-01T00:00:00Z'}>;
    const validate = createValidateFn<Yearless>();
    expect(validate('01-01T05:00:00+05:00')).toBe(true);
    expect(validate('01-01T00:30:00+05:00')).toBe(false); // the evening of 31 December 1999 in UTC
    type Before = TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'ISO'}; lt: '2000-01-01T00:00:00Z'}>;
    expect(['01-01T00:30:00+05:00', '01-01T00:00:00Z'].map((text) => createValidateFn<Before>()(text))).toEqual([true, false]);
  });

  it('beside a `now` limit', () => {
    const validate = createValidateFn<TF.StringDateTime<{min: 'now-PT1H'; max: 'now+PT1H'}>>();
    const inZone = (hours: number): string => new Date(Date.now() + hours * 3_600_000).toISOString().slice(0, 19);
    expect(validate(inZone(5) + '+05:00')).toBe(true);
    expect(validate(inZone(-5) + '-05:00')).toBe(true);
    expect(validate(inZone(0) + '+05:00')).toBe(false);
  });

  it('a broken text gets the same errors as without an offset', () => {
    const errors = createGetValidationErrorsFn<TF.StringTime<{format: 'ISO'; min: '09:00:00Z'; max: '11:00:00Z'}>>();
    const paths = (text: string): unknown => errors(text).map((error) => error.format?.formatPath);
    for (const text of ['10:00:00', '10:00+xx', '10:00:00+99:99', '10:00:00+xx']) expect(paths(text)).toEqual([['format']]);
    expect(paths('x')).toEqual([['format'], ['min'], ['max']]);
  });
});

describe('mocks stay inside limits with fractions and offsets', () => {
  it('times', () => {
    type Wrapped = TF.StringTime<{format: 'ISO'; min: '22:00:00-05:00'; max: '02:00:00-05:00'}>;
    expectSeedsValid(createMockDataFn<Wrapped>(), createValidateFn<Wrapped>());
    type Short = TF.StringTime<{format: 'ISO'; gt: '10:00:00.5+05:00'; lt: '10:00:00.52+05:00'}>;
    expectSeedsValid(createMockDataFn<Short>(), createValidateFn<Short>());
  });

  it('date-times', () => {
    type Wide = TF.StringDateTime<{min: '2020-01-01T01:00:00+05:00'; lt: '2020-01-01T02:00:00.25+05:00'}>;
    expectSeedsValid(createMockDataFn<Wide>(), createValidateFn<Wide>());
    type Minutes = TF.StringDateTime<{
      date: {format: 'DD-MM-YYYY'};
      time: {format: 'HH:mm'};
      min: '2020-01-01T22:00:00-05:00';
      max: '2020-01-02T10:00:00+05:00';
    }>;
    expectSeedsValid(createMockDataFn<Minutes>(), createValidateFn<Minutes>());
  });

  it('a layout with no year, limited across New Year', () => {
    type Early = TF.StringDateTime<{
      date: {format: 'MM-DD'};
      time: {format: 'ISO'};
      min: '2000-01-01T03:00:00+05:00';
      max: '2000-01-01T06:00:00Z';
    }>;
    expectSeedsValid(createMockDataFn<Early>(), createValidateFn<Early>());
    type Late = TF.StringDateTime<{
      date: {format: 'DD-MM'};
      time: {format: 'ISO'};
      min: '2000-12-31T20:00:00Z';
      max: '2000-12-31T23:00:00-05:00';
    }>;
    expectSeedsValid(createMockDataFn<Late>(), createValidateFn<Late>());
  });

  it('throws when only a leap second or an offset fits', () => {
    type Leap = TF.StringTime<{format: 'ISO'; gt: '23:59:59.999Z'}>;
    expect(createValidateFn<Leap>()('23:59:60Z')).toBe(true);
    expect(() => createMockDataFn<Leap>()()).toThrow();
    type Last = TF.StringDateTime<{min: '9999-12-31T23:00:00-05:00'}>;
    expect(createValidateFn<Last>()('9999-12-31T23:00:00-05:00')).toBe(true);
    expect(() => createMockDataFn<Last>()()).toThrow();
    type First = TF.StringDateTime<{max: '0000-01-01T03:00:00+05:00'}>;
    expect(createValidateFn<First>()('0000-01-01T03:00:00+05:00')).toBe(true);
    expect(() => createMockDataFn<First>()()).toThrow();
  });

  it('a Date', () => {
    type Short = TF.Date<{min: '2020-01-01T10:00:00.5+05:00'; max: '2020-01-01T00:00:01-05:00'}>;
    expectSeedsValid(createMockDataFn<Short>(), createValidateFn<Short>());
  });
});

// Each call is a format-invalid-params error, downgraded; lint fails on an unused downgrade.
describe('limits mion cannot honour are build errors', () => {
  it('finer than a millisecond, or in the wrong order in UTC', () => {
    // @mion-downgrade-error format-invalid-params
    createValidateFn<TF.StringTime<{format: 'ISO'; min: '10:00:00.1239Z'}>>();
    // @mion-downgrade-error format-invalid-params
    createValidateFn(TF.date({min: '2020-01-01T10:00:00.1239Z'}));
    // @mion-downgrade-error format-invalid-params
    const never = createValidateFn<TF.StringTime<{format: 'ISO'; min: '03:00:00+05:00'; max: '12:00:00+05:00'}>>();
    expect(never('10:00:00+05:00')).toBe(false);
  });
});
