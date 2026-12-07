import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createParseFn,
  createRestoreFromJsonFn,
  getRunTypeId,
  SerializationError,
  ValidationError,
} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import type * as TFT from '@mionjs/run-types/formats/temporal';
import {assertParseMatchesOracle, createReferenceParse} from './oracle.ts';

const T = (globalThis as {Temporal: typeof Temporal}).Temporal;

const expectSerializationError = (fn: (v: unknown) => unknown, input: unknown, expected: string) => {
  try {
    fn(input);
    expect.unreachable(`expected SerializationError(${expected}) for ${String(input)}`);
  } catch (err) {
    expect(err).toBeInstanceOf(SerializationError);
    const ser = err as SerializationError;
    expect(ser.path).toEqual([]);
    expect(ser.expected).toBe(expected);
  }
};

describe('parse phase 1: Date & Temporal (paired static and reflection)', () => {
  it('resolves static and reflection Date forms to the same run-type id and compiled fn', () => {
    const sample = new Date('2026-01-01T00:00:00.000Z');
    expect(getRunTypeId<Date>()).toBe(getRunTypeId(sample));
    expect(createParseFn<Date>()).toBe(createParseFn(sample));
  });

  it('Date (static & reflection)', () => {
    const parseStatic = createParseFn<Date>();
    const oracleStatic = createReferenceParse<Date>(createRestoreFromJsonFn<Date>(), createGetValidationErrorsFn<Date>());
    const sample = new Date('2026-01-02T03:04:05.000Z');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01-02T03:04:05.000Z', 'not-a-date', '', 1700000000000, true, null, undefined, {}]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
  });

  it('formatted Date min/max (static & reflection)', () => {
    type BoundedDate = TF.Date<{min: '2020-01-01T00:00:00Z'; max: '2020-12-31T23:59:59Z'}>;
    const parseStatic = createParseFn<BoundedDate>();
    const oracleStatic = createReferenceParse<BoundedDate>(
      createRestoreFromJsonFn<BoundedDate>(),
      createGetValidationErrorsFn<BoundedDate>()
    );
    const sample = new Date('2020-06-15T12:00:00Z') as BoundedDate;
    const parseReflect = createParseFn(sample);
    for (const input of [
      '2020-01-01T00:00:00Z',
      '2020-06-15T12:00:00Z',
      '2020-12-31T23:59:59Z',
      '2019-12-31T23:59:59Z',
      '2021-01-01T00:00:00Z',
      'invalid-date',
      123,
      null,
    ]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
  });

  it('Temporal.Instant (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.Instant>();
    const oracle = createReferenceParse<Temporal.Instant>(
      createRestoreFromJsonFn<Temporal.Instant>(),
      createGetValidationErrorsFn<Temporal.Instant>()
    );
    const sample = T.Instant.from('2026-01-02T03:04:05Z');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01-02T03:04:05Z', 123, null, undefined]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'not-an-instant', 'Temporal.Instant');
    expectSerializationError(parseReflect, 'not-an-instant', 'Temporal.Instant');
  });

  it('Temporal.ZonedDateTime (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.ZonedDateTime>();
    const oracle = createReferenceParse<Temporal.ZonedDateTime>(
      createRestoreFromJsonFn<Temporal.ZonedDateTime>(),
      createGetValidationErrorsFn<Temporal.ZonedDateTime>()
    );
    const sample = T.ZonedDateTime.from('2026-01-02T03:04:05+00:00[UTC]');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01-02T03:04:05+00:00[UTC]', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'bad-zdt', 'Temporal.ZonedDateTime');
    expectSerializationError(parseReflect, 'bad-zdt', 'Temporal.ZonedDateTime');
  });

  it('Temporal.PlainDate (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.PlainDate>();
    const oracle = createReferenceParse<Temporal.PlainDate>(
      createRestoreFromJsonFn<Temporal.PlainDate>(),
      createGetValidationErrorsFn<Temporal.PlainDate>()
    );
    const sample = T.PlainDate.from('2026-01-02');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01-02', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, '2026-99-99', 'Temporal.PlainDate');
    expectSerializationError(parseReflect, '2026-99-99', 'Temporal.PlainDate');
  });

  it('Temporal.PlainTime (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.PlainTime>();
    const oracle = createReferenceParse<Temporal.PlainTime>(
      createRestoreFromJsonFn<Temporal.PlainTime>(),
      createGetValidationErrorsFn<Temporal.PlainTime>()
    );
    const sample = T.PlainTime.from('03:04:05');
    const parseReflect = createParseFn(sample);
    for (const input of ['03:04:05', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, '99:99:99', 'Temporal.PlainTime');
  });

  it('Temporal.PlainDateTime (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.PlainDateTime>();
    const oracle = createReferenceParse<Temporal.PlainDateTime>(
      createRestoreFromJsonFn<Temporal.PlainDateTime>(),
      createGetValidationErrorsFn<Temporal.PlainDateTime>()
    );
    const sample = T.PlainDateTime.from('2026-01-02T03:04:05');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01-02T03:04:05', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'bad-pdt', 'Temporal.PlainDateTime');
  });

  it('Temporal.PlainYearMonth (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.PlainYearMonth>();
    const oracle = createReferenceParse<Temporal.PlainYearMonth>(
      createRestoreFromJsonFn<Temporal.PlainYearMonth>(),
      createGetValidationErrorsFn<Temporal.PlainYearMonth>()
    );
    const sample = T.PlainYearMonth.from('2026-01');
    const parseReflect = createParseFn(sample);
    for (const input of ['2026-01', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'bad-ym', 'Temporal.PlainYearMonth');
  });

  it('Temporal.PlainMonthDay (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.PlainMonthDay>();
    const oracle = createReferenceParse<Temporal.PlainMonthDay>(
      createRestoreFromJsonFn<Temporal.PlainMonthDay>(),
      createGetValidationErrorsFn<Temporal.PlainMonthDay>()
    );
    const sample = T.PlainMonthDay.from('01-02');
    const parseReflect = createParseFn(sample);
    for (const input of ['01-02', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'bad-md', 'Temporal.PlainMonthDay');
  });

  it('Temporal.Duration (static & reflection)', () => {
    const parseStatic = createParseFn<Temporal.Duration>();
    const oracle = createReferenceParse<Temporal.Duration>(
      createRestoreFromJsonFn<Temporal.Duration>(),
      createGetValidationErrorsFn<Temporal.Duration>()
    );
    const sample = T.Duration.from('PT1H30M');
    const parseReflect = createParseFn(sample);
    for (const input of ['PT1H30M', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'bad-dur', 'Temporal.Duration');
  });

  it('formatted Temporal.PlainDate min/max (static & reflection)', () => {
    type BoundedPlainDate = TFT.PlainDate<{min: '2020-01-01'; max: '2020-12-31'}>;
    const parseStatic = createParseFn<BoundedPlainDate>();
    const oracle = createReferenceParse<BoundedPlainDate>(
      createRestoreFromJsonFn<BoundedPlainDate>(),
      createGetValidationErrorsFn<BoundedPlainDate>()
    );
    const sample = T.PlainDate.from('2020-06-15') as BoundedPlainDate;
    const parseReflect = createParseFn(sample);
    for (const input of ['2020-01-01', '2020-06-15', '2020-12-31', '2019-12-31', '2021-01-01', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectSerializationError(parseStatic, 'not-a-date', 'Temporal.PlainDate');
    expect(() => parseStatic('2019-12-31')).toThrow(ValidationError);
  });
});
