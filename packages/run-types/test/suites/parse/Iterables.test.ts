import {describe, expect, it} from 'vitest';
import {createJsonParseFn, createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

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
    const oracleStatic = createReferenceParse<Set<Date>>(createRestoreFromJsonFn<Set<Date>>(), createValidateFn<Set<Date>>());
    for (const input of [[], [isoA, isoB], ['not-a-date'], [42], null, undefined, {length: 1e9}]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, new Set(), 'array');
    expectValidationError(parseStatic, {length: 1e9}, 'array');
    expectValidationError(parseStatic, null, 'array');
    expectValidationError(parseStatic, ['not-a-date'], 'date');
    expectValidationError(parseStatic, [42], 'string');

    const sample: Set<Date> = new Set([new Date(isoA)]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Set<Date>>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [[isoA], ['not-a-date'], [42], null]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('Set formats and contains throw parse validation error (static & reflection)', () => {
    const parseBounded = createParseFn<BoundedSet>();
    const oracleBounded = createReferenceParse<BoundedSet>(createRestoreFromJsonFn<BoundedSet>(), createValidateFn<BoundedSet>());
    for (const input of [['a'], ['a', 'b'], [], ['a', 'b', 'c'], [1], null]) {
      assertParseMatchesOracle(parseBounded, oracleBounded, input);
    }
    expectValidationError(parseBounded, []);
    expectValidationError(parseBounded, ['a', 'b', 'c']);

    const boundedSample = new Set(['a']) as BoundedSet;
    const parseBoundedRefl = createParseFn(boundedSample);
    const oracleBoundedRefl = createReferenceParse<BoundedSet>(
      createRestoreFromJsonFn(boundedSample),
      createValidateFn(boundedSample)
    );
    for (const input of [['a'], [], ['a', 'b', 'c']]) {
      assertParseMatchesOracle(parseBoundedRefl, oracleBoundedRefl, input);
    }

    const parseContains = createParseFn<ContainsNumSet>();
    const oracleContains = createReferenceParse<ContainsNumSet>(
      createRestoreFromJsonFn<ContainsNumSet>(),
      createValidateFn<ContainsNumSet>()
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
      createValidateFn<Map<bigint, Date>>()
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
      [['1', iso, 'extra']],
      null,
      {length: 1e9},
    ]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, new Map(), 'array');
    expectValidationError(parseStatic, {length: 1e9}, 'array');
    expectValidationError(parseStatic, ['not-entry'], 'array');
    expectValidationError(parseStatic, [['1']], 'tuple');
    expectValidationError(parseStatic, [['1', iso, 'extra']], 'tuple');
    expectValidationError(parseStatic, [['bad-big', iso]], 'bigint');
    expectValidationError(parseStatic, [['1', 'bad-date']], 'date');

    const sample: Map<bigint, Date> = new Map([[1n, new Date(iso)]]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Map<bigint, Date>>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [[['42', iso]], [['bad-big', iso]], [['1', 'bad-date']], ['not-entry']]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('Map formats and contains throw parse validation error (static & reflection)', () => {
    const parseBounded = createParseFn<BoundedMap>();
    const oracleBounded = createReferenceParse<BoundedMap>(createRestoreFromJsonFn<BoundedMap>(), createValidateFn<BoundedMap>());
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
      createValidateFn(boundedSample)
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
    const oracleAdmin = createReferenceParse<AdminMap>(createRestoreFromJsonFn<AdminMap>(), createValidateFn<AdminMap>());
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
      createValidateFn<Map<string, unknown>>()
    );
    const staticInputs: unknown[] = [
      [],
      [
        ['k', 1],
        ['k2', null],
      ],
      [[123, 'v']],
      ['bad-entry'],
      [['k']],
      [['k', 1, 'extra']],
    ];
    for (const input of staticInputs) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, [['k']], 'tuple');

    const sample: Map<string, unknown> = new Map([['seed', 1]]);
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<Map<string, unknown>>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const reflInputs: unknown[] = [[['k', 'v']], [[123, 'v']], ['bad-entry']];
    for (const input of reflInputs) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('ReadonlyMap<string, Date> (static & reflection)', () => {
    const iso = '2026-04-05T00:00:00.000Z';
    const parseStatic = createParseFn<ReadonlyMap<string, Date>>();
    const oracleStatic = createReferenceParse<ReadonlyMap<string, Date>>(
      createRestoreFromJsonFn<ReadonlyMap<string, Date>>(),
      createValidateFn<ReadonlyMap<string, Date>>()
    );
    for (const input of [[], [['k', iso]], [['k', 'bad-date']], [[1, iso]], ['not-entry'], null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expect(parseStatic([['k', iso]])).toEqual(new Map([['k', new Date(iso)]]));
    expectValidationError(parseStatic, new Map(), 'array');
    expectValidationError(parseStatic, [['k', 'bad-date']], 'date');

    const sample: ReadonlyMap<string, Date> = new Map([['k', new Date(iso)]]);
    expect(createParseFn(sample)).toBe(parseStatic);
  });

  it('ReadonlySet in a property, a list and a union, Map | ReadonlyMap (static & reflection)', () => {
    type Bag = {
      own: ReadonlySet<Date>;
      list: ReadonlySet<bigint>[];
      either: ReadonlySet<string> | number;
      twins: Map<string, Date> | ReadonlyMap<string, Date>;
    };
    const iso = '2026-04-05T00:00:00.000Z';
    const parseStatic = createParseFn<Bag>();
    const parsed = parseStatic({own: [iso], list: [['1']], either: ['a'], twins: [0, [['k', iso]]]});
    expect(parsed).toEqual({
      own: new Set([new Date(iso)]),
      list: [new Set([1n])],
      either: new Set(['a']),
      twins: new Map([['k', new Date(iso)]]),
    });
    expect(createJsonParseFn<ReadonlySet<Date>>()(JSON.stringify([iso]))).toEqual(new Set([new Date(iso)]));
    expectValidationError(parseStatic, {own: 5, list: [], either: 1, twins: [0, []]}, 'array');
    expectValidationError(parseStatic, {own: [], list: [['x']], either: 1, twins: [0, []]}, 'bigint');

    const sample: Bag = {own: new Set(), list: [], either: 1 as Bag['either'], twins: new Map()};
    expect(createParseFn(sample)).toBe(parseStatic);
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
