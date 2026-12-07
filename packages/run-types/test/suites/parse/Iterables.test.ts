import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectSerializationError, expectValidationError} from './oracle.ts';

type BoundedSet = TF.FormattedSet<Set<string>, {minItems: 1; maxItems: 2}>;
type ContainsNumSet = TF.FormattedSet<Set<unknown>, {contains: number; minContains: 1}>;
type BoundedMap = TF.FormattedMap<Map<string, number>, {minItems: 1; maxItems: 2}>;
type AdminMap = TF.FormattedMap<Map<string, number>, {contains: ['admin', unknown]}>;

describe('parse phase 2: Set and Map (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const setSample: Set<string> = new Set(['a']);
    expect(getRunTypeId<Set<string>>()).toBe(getRunTypeId(setSample));
    expect(createParseFn<Set<string>>()).toBe(createParseFn(setSample));

    const mapSample: Map<string, number> = new Map([['a', 1]]);
    expect(getRunTypeId<Map<string, number>>()).toBe(getRunTypeId(mapSample));
    expect(createParseFn<Map<string, number>>()).toBe(createParseFn(mapSample));
  });

  it('Set<Date> (static & reflection)', () => {
    const isoA = '2026-01-01T00:00:00.000Z';
    const isoB = '2026-02-02T00:00:00.000Z';
    const parseStatic = createParseFn<Set<Date>>();
    const oracleStatic = createReferenceParse<Set<Date>>(
      createRestoreFromJsonFn<Set<Date>>(),
      createGetValidationErrorsFn<Set<Date>>()
    );
    for (const input of [[], [isoA, isoB], ['not-a-date'], [42], null, undefined, {length: 1e9}]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectSerializationError(parseStatic, new Set(), 'set');
    expectSerializationError(parseStatic, {length: 1e9}, 'set');
    expectSerializationError(parseStatic, null, 'set');
    expectValidationError(parseStatic, ['not-a-date'], 'date');
    expectSerializationError(parseStatic, [42], 'date');

    const sample: Set<Date> = new Set([new Date(isoA)]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Set<Date>>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [[isoA], ['not-a-date'], [42], null]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('Set formats and contains throw ValidationError (static & reflection)', () => {
    const parseBounded = createParseFn<BoundedSet>();
    const oracleBounded = createReferenceParse<BoundedSet>(
      createRestoreFromJsonFn<BoundedSet>(),
      createGetValidationErrorsFn<BoundedSet>()
    );
    for (const input of [['a'], ['a', 'b'], [], ['a', 'b', 'c'], [1], null]) {
      assertParseMatchesOracle(parseBounded, oracleBounded, input);
    }
    expectValidationError(parseBounded, []);
    expectValidationError(parseBounded, ['a', 'b', 'c']);

    const boundedSample = new Set(['a']) as BoundedSet;
    const parseBoundedRefl = createParseFn(boundedSample);
    const oracleBoundedRefl = createReferenceParse<BoundedSet>(
      createRestoreFromJsonFn(boundedSample),
      createGetValidationErrorsFn(boundedSample)
    );
    for (const input of [['a'], [], ['a', 'b', 'c']]) {
      assertParseMatchesOracle(parseBoundedRefl, oracleBoundedRefl, input);
    }

    const parseContains = createParseFn<ContainsNumSet>();
    const oracleContains = createReferenceParse<ContainsNumSet>(
      createRestoreFromJsonFn<ContainsNumSet>(),
      createGetValidationErrorsFn<ContainsNumSet>()
    );
    for (const input of [[1, 'a'], ['a', 'b'], []]) {
      assertParseMatchesOracle(parseContains, oracleContains, input);
    }
    expectValidationError(parseContains, ['a', 'b'], 'set');
  });

  it('Map<bigint, Date> (static & reflection)', () => {
    const iso = '2026-04-05T00:00:00.000Z';
    const parseStatic = createParseFn<Map<bigint, Date>>();
    const oracleStatic = createReferenceParse<Map<bigint, Date>>(
      createRestoreFromJsonFn<Map<bigint, Date>>(),
      createGetValidationErrorsFn<Map<bigint, Date>>()
    );
    for (const input of [
      [],
      [
        ['1', iso],
        ['-99', iso],
      ],
      [['bad-big', iso]],
      [[1, iso]],
      [['1', 'bad-date']],
      [['1', 123]],
      ['not-entry'],
      [['1']],
      null,
      {length: 1e9},
    ]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectSerializationError(parseStatic, new Map(), 'map');
    expectSerializationError(parseStatic, {length: 1e9}, 'map');
    expectSerializationError(parseStatic, ['not-entry'], 'tuple');
    expectSerializationError(parseStatic, [['1']], 'tuple');
    expectSerializationError(parseStatic, [['1', iso, 'extra']], 'tuple');
    expectValidationError(parseStatic, [['bad-big', iso]], 'bigint');
    expectValidationError(parseStatic, [['1', 'bad-date']], 'date');

    const sample: Map<bigint, Date> = new Map([[1n, new Date(iso)]]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Map<bigint, Date>>(
      createRestoreFromJsonFn(sample),
      createGetValidationErrorsFn(sample)
    );
    for (const input of [[['42', iso]], [['bad-big', iso]], [['1', 'bad-date']], ['not-entry']]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('Map formats and contains throw ValidationError (static & reflection)', () => {
    const parseBounded = createParseFn<BoundedMap>();
    const oracleBounded = createReferenceParse<BoundedMap>(
      createRestoreFromJsonFn<BoundedMap>(),
      createGetValidationErrorsFn<BoundedMap>()
    );
    for (const input of [
      [['a', 1]],
      [
        ['a', 1],
        ['b', 2],
      ],
      [],
      [
        ['a', 1],
        ['b', 2],
        ['c', 3],
      ],
      [['a', 'bad']],
    ]) {
      assertParseMatchesOracle(parseBounded, oracleBounded, input);
    }
    expectValidationError(parseBounded, []);
    expectValidationError(parseBounded, [
      ['a', 1],
      ['b', 2],
      ['c', 3],
    ]);

    const boundedSample = new Map([['a', 1]]) as BoundedMap;
    const parseBoundedRefl = createParseFn(boundedSample);
    const oracleBoundedRefl = createReferenceParse<BoundedMap>(
      createRestoreFromJsonFn(boundedSample),
      createGetValidationErrorsFn(boundedSample)
    );
    for (const input of [
      [['a', 1]],
      [],
      [
        ['a', 1],
        ['b', 2],
        ['c', 3],
      ],
    ]) {
      assertParseMatchesOracle(parseBoundedRefl, oracleBoundedRefl, input);
    }

    const parseAdmin = createParseFn<AdminMap>();
    const oracleAdmin = createReferenceParse<AdminMap>(
      createRestoreFromJsonFn<AdminMap>(),
      createGetValidationErrorsFn<AdminMap>()
    );
    for (const input of [
      [['admin', 1]],
      [
        ['guest', 1],
        ['admin', 2],
      ],
      [['guest', 1]],
      [],
    ]) {
      assertParseMatchesOracle(parseAdmin, oracleAdmin, input);
    }
    expectValidationError(parseAdmin, [['guest', 1]], 'map');
  });

  it('Map<string, unknown> (static & reflection)', () => {
    const parseStatic = createParseFn<Map<string, unknown>>();
    const oracleStatic = createReferenceParse<Map<string, unknown>>(
      createRestoreFromJsonFn<Map<string, unknown>>(),
      createGetValidationErrorsFn<Map<string, unknown>>()
    );
    for (const input of [
      [],
      [
        ['k', 1],
        ['k2', null],
      ],
      [[123, 'v']],
      ['bad-entry'],
    ]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectSerializationError(parseStatic, [['k']], 'tuple');

    const sample: Map<string, unknown> = new Map([['seed', 1]]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Map<string, unknown>>(
      createRestoreFromJsonFn(sample),
      createGetValidationErrorsFn(sample)
    );
    for (const input of [[['k', 'v']], [[123, 'v']], ['bad-entry']]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('never mutates wire input arrays for Set and Map in clone mode', () => {
    const iso = '2026-07-08T00:00:00.000Z';
    const setWire = [iso];
    const parsedSet = createParseFn<Set<Date>>()(setWire);
    expect(parsedSet).toBeInstanceOf(Set);
    expect(setWire[0]).toBe(iso);

    const entry: unknown[] = ['10', iso];
    const mapWire = [entry];
    const parsedMap = createParseFn<Map<bigint, Date>>()(mapWire);
    expect(parsedMap).toBeInstanceOf(Map);
    expect(entry[0]).toBe('10');
    expect(entry[1]).toBe(iso);
  });
});
