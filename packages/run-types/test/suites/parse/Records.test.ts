import {describe, expect, it} from 'vitest';
import {
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
  UNSAFE_PROPERTY_NAME_MESSAGE,
} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

type PrefixedRecord = Record<`k_${string}`, number>;

interface HybridRecord {
  id: string;
  [key: `d_${string}`]: Date;
}

type BoundedRecord = TF.FormattedObject<Record<string, number>, {minProperties: 1; maxProperties: 2}>;
type PatternDateRecord = TF.FormattedObject<Record<string, unknown>, {patternProperties: {'^d_': Date}}>;

describe('parse phase 3: records and index signatures (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: Record<string, number> = {a: 1};
    expect(getRunTypeId<Record<string, number>>()).toBe(getRunTypeId(sample));
    expect(createParseFn<Record<string, number>>()).toBe(createParseFn(sample));
  });

  it('Record<string, number> and Record<string, Date> (static)', () => {
    const parseNums = createParseFn<Record<string, number>>();
    const oracleNums = createReferenceParse<Record<string, number>>(
      createRestoreFromJsonFn<Record<string, number>>(),
      createValidateFn<Record<string, number>>()
    );
    for (const input of [{}, {a: 1, b: 2}, {a: 1, b: 'nope'}, {a: Number.NaN}, [], new Date(), new Map(), null]) {
      assertParseMatchesOracle(parseNums, oracleNums, input);
    }
    const src = {a: 1, b: 2};
    const out = parseNums(src);
    expect(out).toEqual(src);
    expect(out).not.toBe(src);
    expectValidationError(parseNums, [], 'object');
    expectValidationError(parseNums, {a: 'nope'}, 'number');
    expectValidationError(parseNums, {a: Number.NaN}, 'number');

    const parseDates = createParseFn<Record<string, Date>>();
    const oracleDates = createReferenceParse<Record<string, Date>>(
      createRestoreFromJsonFn<Record<string, Date>>(),
      createValidateFn<Record<string, Date>>()
    );
    const iso = '2026-08-15T00:00:00.000Z';
    for (const input of [{}, {start: iso}, {start: 'not-a-date'}, {start: 42}]) {
      assertParseMatchesOracle(parseDates, oracleDates, input);
    }
    expectValidationError(parseDates, {start: 'not-a-date'}, 'date');
    expectValidationError(parseDates, {start: 42}, 'string');
  });

  it('Record<string, number> and Record<string, Date> (reflection)', () => {
    const numSample: Record<string, number> = {x: 1};
    const parseNums = createParseFn(numSample);
    const oracleNums = createReferenceParse<Record<string, number>>(
      createRestoreFromJsonFn(numSample),
      createValidateFn(numSample)
    );
    for (const input of [{}, {x: 10}, {x: 'bad'}, null, new Set()]) {
      assertParseMatchesOracle(parseNums, oracleNums, input);
    }

    const dateSample: Record<string, Date> = {d: new Date('2026-01-01T00:00:00.000Z')};
    const parseDates = createParseFn(dateSample);
    const oracleDates = createReferenceParse<Record<string, Date>>(
      createRestoreFromJsonFn(dateSample),
      createValidateFn(dateSample)
    );
    for (const input of [{}, {d: '2026-08-15T00:00:00.000Z'}, {d: 'bad'}]) {
      assertParseMatchesOracle(parseDates, oracleDates, input);
    }
  });

  it('template-literal index signatures and hybrid declared+index interfaces (static and reflection)', () => {
    const parsePrefixed = createParseFn<PrefixedRecord>();
    const oraclePrefixed = createReferenceParse<PrefixedRecord>(
      createRestoreFromJsonFn<PrefixedRecord>(),
      createValidateFn<PrefixedRecord>()
    );
    const samplePrefixed: PrefixedRecord = {k_a: 1};
    const parsePrefixedRefl = createParseFn(samplePrefixed);

    for (const input of [{}, {k_a: 1, k_b: 2}, {k_a: 1, bad: 2}, {k_a: 'nope'}, []]) {
      assertParseMatchesOracle(parsePrefixed, oraclePrefixed, input);
      assertParseMatchesOracle(parsePrefixedRefl, oraclePrefixed, input);
    }
    expectValidationError(parsePrefixed, {k_a: 1, bad: 2}, 'never');
    expectValidationError(parsePrefixed, {k_a: 'nope'}, 'number');

    const parseHybrid = createParseFn<HybridRecord>();
    const oracleHybrid = createReferenceParse<HybridRecord>(
      createRestoreFromJsonFn<HybridRecord>(),
      createValidateFn<HybridRecord>()
    );
    const iso = '2026-09-01T00:00:00.000Z';
    const sampleHybrid: HybridRecord = {id: 'u1', d_at: new Date(iso)};
    const parseHybridRefl = createParseFn(sampleHybrid);

    for (const input of [{id: 'u1'}, {id: 'u1', d_at: iso}, {id: 'u1', d_at: 'bad-date'}, {id: 'u1', rogue: iso}, {d_at: iso}]) {
      assertParseMatchesOracle(parseHybrid, oracleHybrid, input);
      assertParseMatchesOracle(parseHybridRefl, oracleHybrid, input);
    }
    expectValidationError(parseHybrid, {id: 'u1', rogue: iso}, 'never');
    expectValidationError(parseHybrid, {d_at: iso}, 'string');
  });

  it('rejects __proto__ with unsafe property name Error and allows ordinary keys', () => {
    const parse = createParseFn<Record<string, number>>();
    const oracle = createReferenceParse<Record<string, number>>(
      createRestoreFromJsonFn<Record<string, number>>(),
      createValidateFn<Record<string, number>>()
    );
    const protoPayload = JSON.parse('{"__proto__": 1, "a": 2}') as Record<string, unknown>;
    assertParseMatchesOracle(parse, oracle, protoPayload);
    expect(() => parse(protoPayload)).toThrow(`${UNSAFE_PROPERTY_NAME_MESSAGE}__proto__`);
    expect(parse({constructor: 1, prototype: 2})).toEqual({constructor: 1, prototype: 2});
  });

  it('FormattedObject bounds and patternProperties over Records (static and reflection)', () => {
    const parseBounded = createParseFn<BoundedRecord>();
    const oracleBounded = createReferenceParse<BoundedRecord>(
      createRestoreFromJsonFn<BoundedRecord>(),
      createValidateFn<BoundedRecord>()
    );
    const sampleBounded: BoundedRecord = {a: 1};
    const parseBoundedRefl = createParseFn(sampleBounded);

    for (const input of [{}, {a: 1}, {a: 1, b: 2}, {a: 1, b: 2, c: 3}, {a: 'bad'}]) {
      assertParseMatchesOracle(parseBounded, oracleBounded, input);
      assertParseMatchesOracle(parseBoundedRefl, oracleBounded, input);
    }
    expectValidationError(parseBounded, {});
    expectValidationError(parseBounded, {a: 1, b: 2, c: 3});

    const parsePatternDate = createParseFn<PatternDateRecord>();
    const oraclePatternDate = createReferenceParse<PatternDateRecord>(
      createRestoreFromJsonFn<PatternDateRecord>(),
      createValidateFn<PatternDateRecord>()
    );
    const samplePatternDate: PatternDateRecord = {};
    const parsePatternDateRefl = createParseFn(samplePatternDate);

    const iso = '2026-10-01T00:00:00.000Z';
    for (const input of [
      {d_at: iso, note: 'plain'},
      {d_at: 'bad-date', note: 'plain'},
      {d_at: 42, note: 'plain'},
    ]) {
      assertParseMatchesOracle(parsePatternDate, oraclePatternDate, input);
      assertParseMatchesOracle(parsePatternDateRefl, oraclePatternDate, input);
    }
    const parsed = parsePatternDate({d_at: iso, note: 'plain'});
    expect(parsed.d_at).toEqual(new Date(iso));
    expect(parsed.note).toBe('plain');
  });
});
