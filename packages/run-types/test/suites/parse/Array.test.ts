import {describe, expect, it} from 'vitest';
import {createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

type BoundedUniqueNums = TF.FormattedArray<number[], {minItems: 1; maxItems: 3; uniqueItems: true}>;
type ContainsBigInt = TF.FormattedArray<unknown[], {contains: bigint; minContains: 1; maxContains: 2}>;
type ContainsGtTen = TF.FormattedArray<number[], {contains: TF.Number<{gt: 10}>; minContains: 1}>;
type ShortKeysObj = TF.FormattedObject<object, {propertyNames: TF.String<{maxLength: 1}>}>;
type ContainsShortKeys = TF.FormattedArray<unknown[], {contains: ShortKeysObj; minContains: 2}>;

describe('parse phase 2: arrays (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: string[] = ['a'];
    expect(getRunTypeId<string[]>()).toBe(getRunTypeId(sample));
    expect(createParseFn<string[]>()).toBe(createParseFn(sample));
  });

  it('string[] (static)', () => {
    const parse = createParseFn<string[]>();
    const oracle = createReferenceParse<string[]>(createRestoreFromJsonFn<string[]>(), createValidateFn<string[]>());
    for (const input of [[], ['a', 'b'], ['ok', 42], 'not-array', null, undefined, {length: 1e9}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, {length: 1e9}, 'array');
    expectValidationError(parse, ['ok', 42], 'string');
  });

  it('string[] (reflection)', () => {
    const sample: string[] = ['seed'];
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<string[]>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [[], ['x', 'y'], [1], {length: 1e9}, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('nested Date[][] and bigint[] (static)', () => {
    const parseDates = createParseFn<Date[][]>();
    const oracleDates = createReferenceParse<Date[][]>(createRestoreFromJsonFn<Date[][]>(), createValidateFn<Date[][]>());
    const isoA = '2026-01-01T00:00:00.000Z';
    const isoB = '2026-06-15T12:30:00.000Z';
    for (const input of [[], [[]], [[isoA], [isoB]], [[isoA, 'not-a-date']], [[123]], ['not-inner-array'], {length: 1e9}]) {
      assertParseMatchesOracle(parseDates, oracleDates, input);
    }
    expectValidationError(parseDates, [['not-a-date']], 'date');
    expectValidationError(parseDates, [[123]], 'string');
    expectValidationError(parseDates, ['not-inner-array'], 'array');

    const parseBigs = createParseFn<bigint[]>();
    const oracleBigs = createReferenceParse<bigint[]>(createRestoreFromJsonFn<bigint[]>(), createValidateFn<bigint[]>());
    for (const input of [[], ['0', '-42', '9007199254740993'], ['12.3'], [10], {length: 1e9}]) {
      assertParseMatchesOracle(parseBigs, oracleBigs, input);
    }
    expectValidationError(parseBigs, ['12.3'], 'bigint');
    expectValidationError(parseBigs, [10], 'string');
  });

  it('nested Date[][] and bigint[] (reflection)', () => {
    const dateSample: Date[][] = [[new Date('2026-01-01T00:00:00.000Z')]];
    const parseDates = createParseFn(dateSample);
    const oracleDates = createReferenceParse<Date[][]>(createRestoreFromJsonFn(dateSample), createValidateFn(dateSample));
    for (const input of [[['2026-02-02T00:00:00.000Z']], [['bad-date']], [42]]) {
      assertParseMatchesOracle(parseDates, oracleDates, input);
    }

    const bigSample: bigint[] = [1n];
    const parseBigs = createParseFn(bigSample);
    const oracleBigs = createReferenceParse<bigint[]>(createRestoreFromJsonFn(bigSample), createValidateFn(bigSample));
    for (const input of [['99', '-1'], ['bad'], [1]]) {
      assertParseMatchesOracle(parseBigs, oracleBigs, input);
    }
  });

  it('never mutates input arrays in clone mode', () => {
    const parseDates = createParseFn<Date[][]>();
    const inner = ['2026-01-01T00:00:00.000Z'];
    const outer = [inner];
    const parsed = parseDates(outer);

    expect(parsed).not.toBe(outer);
    expect(parsed[0]).not.toBe(inner);
    expect(parsed[0]?.[0]).toBeInstanceOf(Date);
    expect(inner[0]).toBe('2026-01-01T00:00:00.000Z');

    const parseAny = createParseFn<unknown[]>();
    const raw = [1, 'two'];
    const cloned = parseAny(raw);
    expect(cloned).not.toBe(raw);
    expect(cloned).toEqual(raw);
  });

  it('minItems, maxItems, uniqueItems throw parse validation error (static & reflection)', () => {
    const parseStatic = createParseFn<BoundedUniqueNums>();
    const oracleStatic = createReferenceParse<BoundedUniqueNums>(
      createRestoreFromJsonFn<BoundedUniqueNums>(),
      createValidateFn<BoundedUniqueNums>()
    );
    for (const input of [[1], [1, 2, 3], [], [1, 2, 3, 4], [1, 1], ['x'], null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, []);
    expectValidationError(parseStatic, [1, 2, 3, 4]);
    expectValidationError(parseStatic, [1, 1]);
    expectValidationError(parseStatic, ['x'], 'number');

    const sample = [1, 2] as BoundedUniqueNums;
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<BoundedUniqueNums>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [[1], [], [2, 2], [1, 2, 3, 4]]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('contains throws parse validation error on restored values (static & reflection)', () => {
    const parseGt = createParseFn<ContainsGtTen>();
    const oracleGt = createReferenceParse<ContainsGtTen>(
      createRestoreFromJsonFn<ContainsGtTen>(),
      createValidateFn<ContainsGtTen>()
    );
    for (const input of [[1, 11], [20], [1, 2, 10], [], ['x']]) {
      assertParseMatchesOracle(parseGt, oracleGt, input);
    }
    expectValidationError(parseGt, [1, 2, 10], 'array');
    expectValidationError(parseGt, [], 'array');

    const gtSample = [12] as ContainsGtTen;
    const parseGtRefl = createParseFn(gtSample);
    const oracleGtRefl = createReferenceParse<ContainsGtTen>(createRestoreFromJsonFn(gtSample), createValidateFn(gtSample));
    for (const input of [
      [5, 15],
      [5, 10],
    ]) {
      assertParseMatchesOracle(parseGtRefl, oracleGtRefl, input);
    }

    const parseBig = createParseFn<ContainsBigInt>();
    expect(parseBig([1n, 'a'])).toEqual([1n, 'a']);
    expectValidationError(parseBig, ['a', 'b'], 'array');
    expectValidationError(parseBig, [1n, 2n, 3n], 'array');
  });

  it('contains counts only items passing the key checks (static and reflection)', () => {
    const inputs = [
      [{a: 1}, {b: 2}],
      [{a: 1}, {bb: 2}],
      [{aa: 1}, {bb: 2}, 3],
    ];
    const parse = createParseFn<ContainsShortKeys>();
    const oracle = createReferenceParse<ContainsShortKeys>(
      createRestoreFromJsonFn<ContainsShortKeys>(),
      createValidateFn<ContainsShortKeys>()
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expect(parse([{a: 1}, {b: 2}])).toEqual([{a: 1}, {b: 2}]);
    expectValidationError(parse, [{a: 1}, {bb: 2}], 'array');

    const sample = [{a: 1}, {b: 2}] as ContainsShortKeys;
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<ContainsShortKeys>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
    expectValidationError(parseRefl, [{aa: 1}, {bb: 2}, 3], 'array');
  });
});
