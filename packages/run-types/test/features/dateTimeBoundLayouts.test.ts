import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../util/mockSeeds.ts';

const distinct = (values: unknown[]): Set<string> => new Set(values.map(String));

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
    expectSeedsValid(createMockDataFn<Dmy>(), validate);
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
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
  });

  it('MM-DD-YYYY', () => {
    type Mdy = TF.StringDateTime<{date: {format: 'MM-DD-YYYY'}; time: {format: 'HH:mm'}; gt: '2020-01-01T10:00'}>;
    const validate = createValidateFn<Mdy>();
    expect(validate('01-01-2020T10:00')).toBe(false);
    expect(validate('01-01-2020T10:01')).toBe(true);
    expect(validate('12-31-2019T10:01')).toBe(false);
    expectSeedsValid(createMockDataFn<Mdy>(), validate);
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

describe('a bounded date-time reads the time half of bound, value and mock in its own layout', () => {
  it('mm:ss', () => {
    type Window = TF.StringDateTime<{
      date: {format: 'ISO'};
      time: {format: 'mm:ss'};
      min: '2020-01-01T10:30';
      max: '2020-01-01T45:00';
    }>;
    const validate = createValidateFn<Window>();
    expect(validate('2020-01-01T10:30')).toBe(true);
    expect(validate('2020-01-01T10:29')).toBe(false);
    expect(validate('2020-01-01T45:00')).toBe(true);
    expect(validate('2020-01-01T45:01')).toBe(false);
    const errors = createGetValidationErrorsFn<Window>();
    expect(errors('2020-01-01T10:30')).toEqual([]);
    expect(errors('2020-01-01T10:29').map((error) => error.format?.formatPath)).toEqual([['min']]);
    expectSeedsValid(createMockDataFn<Window>(), validate);
  });

  it('mm', () => {
    type Window = TF.StringDateTime<{
      date: {format: 'ISO'};
      time: {format: 'mm'};
      min: '2020-01-01T30';
      max: '2020-01-01T50';
    }>;
    const validate = createValidateFn<Window>();
    const errors = createGetValidationErrorsFn<Window>();
    expect(errors('2020-01-01T29').map((error) => error.format?.formatPath)).toEqual([['min']]);
    expect(validate('2020-01-01T29')).toBe(false);
    expect(validate('2020-01-01T30')).toBe(true);
    expect(validate('2020-01-01T51')).toBe(false);
    expect(distinct(expectSeedsValid(createMockDataFn<Window>(), validate)).size).toBeGreaterThan(15);
  });

  it('ss', () => {
    type Window = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'ss'}; gt: '2020-01-01T30'; lt: '2020-01-01T50'}>;
    const validate = createValidateFn<Window>();
    const errors = createGetValidationErrorsFn<Window>();
    expect(errors('2020-01-01T30').map((error) => error.format?.formatPath)).toEqual([['gt']]);
    expect(validate('2020-01-01T30')).toBe(false);
    expect(validate('2020-01-01T31')).toBe(true);
    expect(validate('2020-01-01T50')).toBe(false);
    expect(distinct(expectSeedsValid(createMockDataFn<Window>(), validate)).size).toBeGreaterThan(15);
  });

  it('HH', () => {
    type Window = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH'}; min: '2020-01-01T10'; max: '2020-01-02T20'}>;
    const validate = createValidateFn<Window>();
    expect(validate('2020-01-01T09')).toBe(false);
    expect(validate('2020-01-01T10')).toBe(true);
    expect(validate('2020-01-02T21')).toBe(false);
    expect(distinct(expectSeedsValid(createMockDataFn<Window>(), validate)).size).toBeGreaterThan(25);
  });

  it('a zone on a layout that has none', () => {
    type Window = TF.StringDateTime<{
      date: {format: 'ISO'};
      time: {format: 'HH:mm:ss'};
      min: '2020-01-01T10:30:15Z';
      max: '2020-01-03T10:30:15Z';
    }>;
    expectSeedsValid(createMockDataFn<Window>(), createValidateFn<Window>());
  });

  it('another separator, value builder', () => {
    const window = TF.stringDateTime({
      date: {format: 'DD-MM-YYYY'},
      time: {format: 'mm:ss'},
      splitChar: ' ',
      min: '2020-01-01 10:30',
      max: '2020-01-01 45:00',
    });
    const validate = createValidateFn(window);
    expect(validate('01-01-2020 10:30')).toBe(true);
    expect(validate('01-01-2020 10:29')).toBe(false);
    expect(validate('01-01-2020 45:01')).toBe(false);
    const errors = createGetValidationErrorsFn(window);
    expect(errors('01-01-2020 45:01').map((error) => error.format?.formatPath)).toEqual([['max']]);
    expectSeedsValid(createMockDataFn(window), validate);
  });

  it('a bound that is not in the declared layout is read as hours and minutes', () => {
    type Window = TF.StringDateTime<{
      date: {format: 'ISO'};
      time: {format: 'HH'};
      min: '2020-01-01T10:00';
      max: '2020-01-01T12:30';
    }>;
    const validate = createValidateFn<Window>();
    expect(validate('2020-01-01T09')).toBe(false);
    expect(validate('2020-01-01T10')).toBe(true);
    expect(validate('2020-01-01T12')).toBe(true);
    expect(validate('2020-01-01T13')).toBe(false);
    const errors = createGetValidationErrorsFn<Window>();
    expect(errors('2020-01-01T12')).toEqual([]);
    expect(errors('2020-01-01T13').map((error) => error.format?.formatPath)).toEqual([['max']]);
    expect([...distinct(expectSeedsValid(createMockDataFn<Window>(), validate))].sort()).toEqual([
      '2020-01-01T10',
      '2020-01-01T11',
      '2020-01-01T12',
    ]);
  });
});

describe('a bound with only an hour is mocked inside the bounds', () => {
  it('Date, as a type', () => {
    type Both = TF.Date<{min: '2020-01-01T10'; max: '2020-01-02T20'}>;
    expect(createValidateFn<Both>()(new Date('2020-01-01T09:59:59.999Z'))).toBe(false);
    expect(createValidateFn<Both>()(new Date('2020-01-01T10:00:00Z'))).toBe(true);
    expectSeedsValid(createMockDataFn<Both>(), createValidateFn<Both>());
    type Exclusive = TF.Date<{gt: '2020-01-01T10'; lt: '2020-01-01T11'}>;
    expectSeedsValid(createMockDataFn<Exclusive>(), createValidateFn<Exclusive>());
    type Min = TF.Date<{min: '2020-01-01T10'}>;
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
    type Max = TF.Date<{max: '2020-01-01T10'}>;
    expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>());
    type Gt = TF.Date<{gt: '2020-01-01T10'}>;
    expectSeedsValid(createMockDataFn<Gt>(), createValidateFn<Gt>());
    type Lt = TF.Date<{lt: '2020-01-01T10'}>;
    expectSeedsValid(createMockDataFn<Lt>(), createValidateFn<Lt>());
  });

  it('Date, as a builder', () => {
    const both = TF.date({min: '2020-01-01T10', max: '2020-01-02T20'});
    expectSeedsValid(createMockDataFn(both), createValidateFn(both));
    const exclusive = TF.date({gt: '2020-01-01T10', lt: '2020-01-01T11'});
    expectSeedsValid(createMockDataFn(exclusive), createValidateFn(exclusive));
  });

  it('date-time, as a type', () => {
    type Iso = TF.StringDateTime<{min: '2020-01-01T10'; max: '2020-01-02T20'}>;
    expectSeedsValid(createMockDataFn<Iso>(), createValidateFn<Iso>());
    type Minutes = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'HH:mm'}; gt: '2020-01-01T10'; lt: '2020-01-01T11'}>;
    expectSeedsValid(createMockDataFn<Minutes>(), createValidateFn<Minutes>());
    type NoHour = TF.StringDateTime<{date: {format: 'ISO'}; time: {format: 'mm:ss'}; min: '2020-01-01T10'}>;
    expectSeedsValid(createMockDataFn<NoHour>(), createValidateFn<NoHour>());
  });

  it('date-time, as a builder', () => {
    const iso = TF.stringDateTime({min: '2020-01-01T10', max: '2020-01-02T20'});
    expectSeedsValid(createMockDataFn(iso), createValidateFn(iso));
  });
});

describe('a maximum before 1901 is mocked inside the bounds', () => {
  it('date, date-time and Date', () => {
    type Day = TF.StringDate<{max: '1850-01-01'}>;
    expect(distinct(expectSeedsValid(createMockDataFn<Day>(), createValidateFn<Day>())).size).toBeGreaterThan(100);
    type Moment = TF.StringDateTime<{max: '1850-01-01T00:00:00Z'}>;
    expect(distinct(expectSeedsValid(createMockDataFn<Moment>(), createValidateFn<Moment>())).size).toBeGreaterThan(100);
    type Native = TF.Date<{max: '1850-01-01T00:00:00Z'}>;
    expect(distinct(expectSeedsValid(createMockDataFn<Native>(), createValidateFn<Native>())).size).toBeGreaterThan(100);
    type Range = TF.StringDate<{min: '1800-01-01'; max: '1850-01-01'}>;
    expectSeedsValid(createMockDataFn<Range>(), createValidateFn<Range>());
    type BeforeYearZero = TF.Date<{max: 'now-P3000Y'}>;
    expectSeedsValid(createMockDataFn<BeforeYearZero>(), createValidateFn<BeforeYearZero>());
  });
});

describe('years 0000 to 0099 are read as written', () => {
  it('date', () => {
    type Day = TF.StringDate<{min: '0050-01-01'; max: '0060-01-01'}>;
    const validate = createValidateFn<Day>();
    expect(validate('0055-01-01')).toBe(true);
    expect(validate('0049-12-31')).toBe(false);
    expect(validate('1955-01-01')).toBe(false);
    expectSeedsValid(createMockDataFn<Day>(), validate);
  });

  it('a single bound', () => {
    type Max = TF.StringDate<{max: '0060-01-01'}>;
    expect(createValidateFn<Max>()('0045-01-01')).toBe(true);
    expect(createValidateFn<Max>()('0000-02-29')).toBe(true);
    expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>());
    type Min = TF.StringDate<{min: '0050-01-01'}>;
    expect(createValidateFn<Min>()('0049-12-31')).toBe(false);
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
  });

  it('date-time and Date', () => {
    type Moment = TF.StringDateTime<{min: '0050-01-01T00:00:00Z'; max: '0060-01-01T00:00:00Z'}>;
    expect(createValidateFn<Moment>()('0055-01-01T00:00:00Z')).toBe(true);
    expectSeedsValid(createMockDataFn<Moment>(), createValidateFn<Moment>());
    type Native = TF.Date<{min: '0050-01-01T00:00:00Z'; max: '0060-01-01T00:00:00Z'}>;
    expectSeedsValid(createMockDataFn<Native>(), createValidateFn<Native>());
  });
});

describe('mocks of a layout with no day or no year', () => {
  it('gt on YYYY-MM starts at the next month', () => {
    type Month = TF.StringDate<{format: 'YYYY-MM'; gt: '2020-01'; max: '2020-06'}>;
    const months = [...distinct(expectSeedsValid(createMockDataFn<Month>(), createValidateFn<Month>()))].sort();
    expect(months.slice(0, 4)).toEqual(['2020-02', '2020-03', '2020-04', '2020-05']);
    type OneLeft = TF.StringDate<{format: 'YYYY-MM'; gt: '2019-12'; max: '2020-01'}>;
    expect([...distinct(expectSeedsValid(createMockDataFn<OneLeft>(), createValidateFn<OneLeft>()))]).toEqual(['2020-01']);
  });

  it('one bound on MM-DD or DD-MM ends at the edge of the year', () => {
    type Max = TF.StringDate<{format: 'MM-DD'; max: '02-29'}>;
    expectSeedsValid(createMockDataFn<Max>(), createValidateFn<Max>());
    type Min = TF.StringDate<{format: 'MM-DD'; min: '02-01'}>;
    expectSeedsValid(createMockDataFn<Min>(), createValidateFn<Min>());
    type Gt = TF.StringDate<{format: 'DD-MM'; gt: '30-12'}>;
    expect([...distinct(expectSeedsValid(createMockDataFn<Gt>(), createValidateFn<Gt>()))]).toEqual(['31-12']);
    type Lt = TF.StringDate<{format: 'DD-MM'; lt: '02-01'}>;
    expect([...distinct(expectSeedsValid(createMockDataFn<Lt>(), createValidateFn<Lt>()))]).toEqual(['01-01']);
  });
});

describe('seeded mocks of these types never move', () => {
  const seeded = (mock: (options: {mock: {seed: number}}) => string): string =>
    [1, 2].map((seed) => mock({mock: {seed}})).join(' ');

  it('no bound, ISO bounds and full layouts', () => {
    expect(seeded(createMockDataFn<TF.StringDate>())).toBe('3530-03-24 8114-04-25');
    expect(seeded(createMockDataFn<TF.StringDate<{format: 'MM-DD'}>>())).toBe('03-24 04-25');
    expect(seeded(createMockDataFn<TF.StringDate<{min: '2020-02-01'}>>())).toBe('3625-05-10 8142-01-15');
    expect(seeded(createMockDataFn<TF.StringDate<{format: 'YYYY-MM'; min: '2020-02'; max: '2024-06'}>>())).toBe(
      '2020-12 2023-05'
    );
    expect(seeded(createMockDataFn<TF.StringTime<{format: 'HH:mm'; gt: '08:00'; lt: '17:00'}>>())).toBe('09:49 14:53');
    expect(seeded(createMockDataFn<TF.StringDateTime<{max: '2020-06-10T17:45:50Z'}>>())).toBe(
      '1925-01-10T22:15:54.322Z 1992-08-19T09:21:13.582Z'
    );
    const native = createMockDataFn<TF.Date<{min: '2020-02-01T08:30:10'}>>();
    expect([1, 2].map((seed) => native({mock: {seed}}).getTime())).toEqual([1604575690810, 1672187564896]);
  });
});
