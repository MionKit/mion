import {afterEach, describe, expect, it, vi} from 'vitest';
import {getRunType, type RunType, type TypeFormat} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import type * as TFT from '@mionjs/run-types/formats/temporal';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import type {MockShape} from '../../util/generatedMockCase.ts';
import {checkSameValues} from '../../util/sameValues.ts';

type Backwards = [TF.StringDate<{min: '2021-01-01'; max: '2020-01-01'}>, TFT.PlainDate<{min: '2021-01-01'; max: '2020-01-01'}>];

const compare = async (title: string, {runType}: MockShape) =>
  checkSameValues(runType as RunType, {title, seeds: [1, 2, 3], calls: 3});

describe('generated mocks: limits of dates and times no random type has', () => {
  afterEach(() => {
    registerMockingFunction(RunTypeKind.class, () => undefined);
    vi.unstubAllGlobals();
  });

  // Each one is a format-invalid-params error, downgraded.
  it('limits no value fits give the lower edge, as the walker does', async () => {
    const shapes: Record<string, [MockShape, unknown]> = {
      date: [
        {
          // @mion-downgrade-error format-invalid-params
          mock: createMockDataFn<TF.StringDate<{min: '2021-01-01'; max: '2020-01-01'}>>(),
          runType: getRunType<TF.StringDate<{min: '2021-01-01'; max: '2020-01-01'}>>(),
        },
        '2021-01-01',
      ],
      'two minimums': [
        {
          // @mion-downgrade-error format-invalid-params
          mock: createMockDataFn<TF.StringTime<{format: 'HH:mm'; min: '08:00'; gt: '09:00'; max: '09:01'}>>(),
          runType: getRunType<TF.StringTime<{format: 'HH:mm'; min: '08:00'; gt: '09:00'; max: '09:01'}>>(),
        },
        '09:01',
      ],
      'two maximums': [
        {
          // @mion-downgrade-error format-invalid-params
          mock: createMockDataFn<TF.StringTime<{format: 'HH'; min: '08'; max: '10'; lt: '09'}>>(),
          runType: getRunType<TF.StringTime<{format: 'HH'; min: '08'; max: '10'; lt: '09'}>>(),
        },
        '08',
      ],
      Date: [
        {
          // @mion-downgrade-error format-invalid-params
          mock: createMockDataFn<TF.Date<{gt: 'now-P1D'; min: '2023-11-14T00:00'; max: '2020-01-01T00:00'}>>(),
          runType: getRunType<TF.Date<{gt: 'now-P1D'; min: '2023-11-14T00:00'; max: '2020-01-01T00:00'}>>(),
        },
        new Date('2023-11-14T00:00Z'),
      ],
      PlainDate: [
        {
          // @mion-downgrade-error format-invalid-params
          mock: createMockDataFn<Backwards>(),
          runType: getRunType<Backwards>(),
        },
        '2021-01-01,2021-01-01',
      ],
    };
    for (const [title, [shape, value]] of Object.entries(shapes)) {
      const report = await compare(title, shape);
      expect(report.generated, title).toBe(true);
      expect(report.difference, title).toBeUndefined();
      expect(String(shape.mock({mock: {seed: 1}})), title).toBe(String(value));
    }
  });

  it('a limit only the runtime can read stays on the walker', async () => {
    const shapes: Record<string, MockShape> = {
      'one digit': {
        mock: createMockDataFn<TF.StringTime<{format: 'HH:mm'; min: '1:05'}>>(),
        runType: getRunType<TF.StringTime<{format: 'HH:mm'; min: '1:05'}>>(),
      },
      'minutes, not hours': {
        mock: createMockDataFn<TF.StringDateTime<{min: '2020-01-01T45:30'}>>(),
        runType: getRunType<TF.StringDateTime<{min: '2020-01-01T45:30'}>>(),
      },
      'a small t': {
        mock: createMockDataFn<TF.Date<{min: '2020-01-01t10:30:00Z'}>>(),
        runType: getRunType<TF.Date<{min: '2020-01-01t10:30:00Z'}>>(),
      },
      'another calendar': {
        mock: createMockDataFn<TFT.PlainYearMonth<{min: '2020-01-01[u-ca=iso8601]'}>>(),
        runType: getRunType<TFT.PlainYearMonth<{min: '2020-01-01[u-ca=iso8601]'}>>(),
      },
    };
    for (const [title, shape] of Object.entries(shapes)) {
      expect((await compare(title, shape)).generated, title).toBe(false);
      expect(shape.mock({mock: {seed: 1}}), title).toEqual(shape.mock({mock: {seed: 1}}));
    }
  });

  it('params of a wrong type stay on the walker', async () => {
    const shapes: Record<string, RunType> = {
      limit: getRunType<TypeFormat<string, 'dateTime', {min: 5}>>() as RunType,
      separator: getRunType<TypeFormat<string, 'dateTime', {splitChar: 5}>>() as RunType,
      half: getRunType<TypeFormat<string, 'dateTime', {date: 'ISO'}>>() as RunType,
      Date: getRunType<TypeFormat<Date, 'nativeDate', {max: 5}>>() as RunType,
    };
    for (const [title, runType] of Object.entries(shapes)) {
      expect((await compare(title, {runType} as MockShape)).generated, title).toBe(false);
    }
  });

  it('a Temporal limit fails at the call, not when the mock is made, and a registered function answers first', () => {
    type Odd = TFT.PlainDate<{min: '2020-01-01[u-ca=nope]'}>;
    const mock = createMockDataFn<Odd>();
    expect(() => mock()).toThrow(RangeError);
    const later = createMockDataFn<TFT.PlainDate<{min: '2020-01-01'}>>();
    vi.stubGlobal('Temporal', undefined);
    expect(() => later()).toThrow('polyfill');
    const own = new Date(5);
    registerMockingFunction(RunTypeKind.class, () => own);
    expect([mock(), later()]).toEqual([own, own]);
  });

  it('a now limit of a Temporal type is read in UTC with a seed, in the zone of the machine without', () => {
    type Today = TFT.PlainDate<{min: 'now'; max: 'now'}>;
    const today = Temporal.PlainDate.from('2020-01-01') as Today;
    const hostZone = process.env.TZ;
    try {
      for (const zone of ['UTC', 'Asia/Tokyo', 'Pacific/Kiritimati', 'Pacific/Pago_Pago']) {
        process.env.TZ = zone;
        for (const mock of [createMockDataFn<Today>(), createMockDataFn(today)]) {
          expect(String(mock({mock: {seed: 1}})), zone).toBe('2023-11-14');
          // Midnight may come between two reads.
          const [before, value, after] = [Temporal.Now.plainDateISO(), mock(), Temporal.Now.plainDateISO()].map(String);
          expect([before, after], zone).toContain(value);
        }
      }
    } finally {
      if (hostZone === undefined) delete process.env.TZ;
      else process.env.TZ = hostZone;
    }
  });
});
