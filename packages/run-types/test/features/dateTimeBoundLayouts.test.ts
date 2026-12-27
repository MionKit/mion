import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

const SEEDS = 200;

// Every seeded mock passes the generated validator. Returns the distinct values.
function validMocks<T>(validate: (value: unknown) => boolean, mock: (options: {mock: {seed: number}}) => T): Set<string> {
  const seen = new Set<string>();
  for (let seed = 1; seed <= SEEDS; seed++) {
    const value = mock({mock: {seed}});
    const text = value instanceof Date ? value.toISOString() : String(value);
    expect(validate(value), `seed ${seed}: ${text}`).toBe(true);
    seen.add(text);
  }
  return seen;
}

describe('a bounded date-time reads the date half of the value in its own layout', () => {
  type Dmy = TF.StringDateTime<{
    date: {format: 'DD-MM-YYYY'};
    time: {format: 'ISO'};
    min: '2019-01-01T00:00:00Z';
    max: '2020-01-01T00:00:00Z';
  }>;

  it('DD-MM-YYYY, static', () => {
    const validate = createValidateFn<Dmy>();
    expect(validate('14-03-2025T10:11:47.411Z')).toBe(false);
    expect(validate('14-03-2019T10:11:47.411Z')).toBe(true);
    expect(validate('01-01-2020T00:00:00.000Z')).toBe(true);
    expect(validate('01-01-2020T00:00:00.001Z')).toBe(false);
    validMocks(validate, createMockDataFn<Dmy>());
  });

  it('DD-MM-YYYY, reflection', () => {
    const day: Dmy = '14-03-2019T10:11:47.411Z';
    const validate = createValidateFn(day);
    expect(validate(day)).toBe(true);
    expect(validate('14-03-2025T10:11:47.411Z')).toBe(false);
  });

  it('DD-MM-YYYY, one bound and the error report', () => {
    type Max = TF.StringDateTime<{date: {format: 'DD-MM-YYYY'}; time: {format: 'ISO'}; max: '2020-01-01T00:00:00Z'}>;
    expect(createValidateFn<Max>()('14-03-2025T10:11:47.411Z')).toBe(false);
    expect(createValidateFn<Max>()('14-03-2019T10:11:47.411Z')).toBe(true);
    const errors = createGetValidationErrorsFn<Max>();
    expect(errors('14-03-2019T10:11:47.411Z')).toEqual([]);
    expect(errors('14-03-2025T10:11:47.411Z').map((error) => error.format?.formatPath)).toEqual([['max']]);
    type Min = TF.StringDateTime<{date: {format: 'DD-MM-YYYY'}; time: {format: 'ISO'}; min: '2020-01-01T00:00:00Z'}>;
    validMocks(createValidateFn<Min>(), createMockDataFn<Min>());
  });

  it('MM-DD-YYYY', () => {
    type Mdy = TF.StringDateTime<{date: {format: 'MM-DD-YYYY'}; time: {format: 'HH:mm'}; gt: '2020-01-01T10:00'}>;
    const validate = createValidateFn<Mdy>();
    expect(validate('01-01-2020T10:00')).toBe(false);
    expect(validate('01-01-2020T10:01')).toBe(true);
    expect(validate('12-31-2019T10:01')).toBe(false);
    validMocks(validate, createMockDataFn<Mdy>());
  });

  it('YYYY-MM is the first day, MM-DD and DD-MM are in 2000', () => {
    const yearMonth = createValidateFn<
      TF.StringDateTime<{
        date: {format: 'YYYY-MM'};
        time: {format: 'ISO'};
        min: '2020-02-01T00:00:00Z';
        max: '2020-06-01T10:00:00Z';
      }>
    >();
    expect(yearMonth('2020-01T23:00:00Z')).toBe(false);
    expect(yearMonth('2020-02T00:00:00Z')).toBe(true);
    expect(yearMonth('2020-06T10:00:00Z')).toBe(true);
    expect(yearMonth('2020-06T10:00:01Z')).toBe(false);

    const monthDay =
      createValidateFn<TF.StringDateTime<{date: {format: 'MM-DD'}; time: {format: 'ISO'}; min: '2000-02-29T00:00:00Z'}>>();
    expect(monthDay('02-28T10:00:00Z')).toBe(false);
    expect(monthDay('02-29T10:00:00Z')).toBe(true);

    const dayMonth =
      createValidateFn<TF.StringDateTime<{date: {format: 'DD-MM'}; time: {format: 'ISO'}; max: '2000-02-29T00:00:00Z'}>>();
    expect(dayMonth('28-02T10:00:00Z')).toBe(true);
    expect(dayMonth('01-03T10:00:00Z')).toBe(false);
  });
});
