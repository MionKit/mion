/// <reference lib="esnext.temporal" />

import {afterEach, describe, expect, it, vi} from 'vitest';
import {createValidateFn, getRunType, type TypeFormat} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import type * as TFT from '@mionjs/run-types/formats/temporal';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';

describe('mocks: limits of dates and times no random type has', () => {
  afterEach(() => {
    registerMockingFunction(RunTypeKind.class, () => undefined);
    vi.unstubAllGlobals();
  });

  it('limits no value fits give the lower edge', () => {
    const shapes: Record<string, [(options: {mock: {seed: number}}) => unknown, unknown]> = {
      // @mion-downgrade-error format-invalid-params
      date: [createMockDataFn<TF.StringDate<{min: '2021-01-01'; max: '2020-01-01'}>>(), '2021-01-01'],
      // @mion-downgrade-error format-invalid-params
      'two minimums': [createMockDataFn<TF.StringTime<{format: 'HH:mm'; min: '08:00'; gt: '09:00'; max: '09:01'}>>(), '09:01'],
      // @mion-downgrade-error format-invalid-params
      'two maximums': [createMockDataFn<TF.StringTime<{format: 'HH'; min: '08'; max: '10'; lt: '09'}>>(), '08'],
      Date: [
        // @mion-downgrade-error format-invalid-params
        createMockDataFn<TF.Date<{gt: 'now-P1D'; min: '2023-11-14T00:00'; max: '2020-01-01T00:00'}>>(),
        new Date('2023-11-14T00:00Z'),
      ],
      // @mion-downgrade-error format-invalid-params
      PlainDate: [createMockDataFn<TFT.PlainDate<{min: '2021-01-01'; max: '2020-01-01'}>>(), '2021-01-01'],
    };
    for (const [title, [mock, value]] of Object.entries(shapes))
      expect(String(mock({mock: {seed: 1}})), title).toBe(String(value));
  });

  it('a time limit is read as `validate` reads it', () => {
    type OneDigit = TF.StringTime<{format: 'HH:mm'; min: '23:5'}>;
    type Minutes = TF.StringDateTime<{min: '2020-01-01T45:30'; max: '2020-01-01T46:30'}>;
    type SmallT = TF.Date<{min: '2020-01-01t10:30:00Z'; max: '2020-01-01t10:30:01Z'}>;
    type OneDigitMinutes = TF.StringDateTime<{
      date: {format: 'ISO'};
      time: {format: 'mm'};
      min: '2020-01-01T5';
      max: '2020-01-01T30';
    }>;
    const minute = '2020-01-01T00:46:00' as Minutes;
    const instant = new Date('2020-01-01T10:30:00Z') as SmallT;
    type Row = [(value: unknown) => boolean, ((options: {mock: {seed: number}}) => unknown)[]];
    const rows: Row[] = [
      [createValidateFn<OneDigit>(), [createMockDataFn<OneDigit>(), createMockDataFn('23:05' as OneDigit)]],
      [createValidateFn<Minutes>(), [createMockDataFn<Minutes>(), createMockDataFn(minute)]],
      [
        createValidateFn<OneDigitMinutes>(),
        [createMockDataFn<OneDigitMinutes>(), createMockDataFn('2020-01-01T07' as OneDigitMinutes)],
      ],
      [createValidateFn<SmallT>(), [createMockDataFn<SmallT>(), createMockDataFn(instant)]],
    ];
    for (const [validate, mocks] of rows)
      for (const mock of mocks) for (let seed = 1; seed <= 20; seed++) expect(validate(mock({mock: {seed}}))).toBe(true);
  });

  it('params of a wrong type throw, with their build error turned off', () => {
    const mocks = {
      // @mion-downgrade-error format-invalid-params
      limit: createMockDataFn<TypeFormat<string, 'dateTime', {min: 5}>>(),
      // @mion-downgrade-error format-invalid-params
      separator: createMockDataFn<TypeFormat<string, 'dateTime', {splitChar: 5}>>(),
      // @mion-downgrade-error format-invalid-params
      half: createMockDataFn<TypeFormat<string, 'dateTime', {date: 'ISO'}>>(),
      // @mion-downgrade-error format-invalid-params
      Date: createMockDataFn<TypeFormat<Date, 'nativeDate', {max: 5}>>(),
    };
    for (const [title, mock] of Object.entries(mocks)) expect(() => mock(), title).toThrow('its rules cannot be read');
  });

  it('a Temporal limit fails at the call, not when the mock is made, and a registered function answers first', () => {
    type Odd = TFT.ZonedDateTime<{min: '2020-01-01[Nope/Nope]'}>;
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
