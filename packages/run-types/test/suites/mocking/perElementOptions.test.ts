// `paramsOptions` aliases `tupleOptions`: `Parameters<typeof fn>` reflects as a tuple, so one per-slot index covers both.
// The first block drives the walker over a hand-built tuple runtype, the last one the generated mocks.

import {describe, it, expect} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {mockRunType} from '../../../src/mocking/mockType.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {MockOptions, ResolvedMockOptions} from '../../../src/mocking/mockTypes.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';

const K = RunTypeKind;

// A tuple [number, number] — two slots we can pin independently.
const numberTuple = {
  id: 'tup',
  kind: K.tuple,
  children: [
    {id: 'm0', kind: K.tupleMember, child: {id: 'c0', kind: K.number}},
    {id: 'm1', kind: K.tupleMember, child: {id: 'c1', kind: K.number}},
  ],
} as unknown as RunType;

// A full MockOptions pinning a number to exactly `n` (min === max).
const pin = (n: number): MockOptions => ({...defaultMockOptions, minNumber: n, maxNumber: n});

function mockTuple(perElem: {tupleOptions?: MockOptions[]; paramsOptions?: MockOptions[]}): unknown {
  const options: ResolvedMockOptions = {mock: {...defaultMockOptions, ...perElem}};
  return mockRunType(numberTuple, options, []);
}

describe('per-element mock options — tupleOptions and its paramsOptions alias', () => {
  it('tupleOptions pins each tuple slot', () => {
    expect(mockTuple({tupleOptions: [pin(5), pin(9)]})).toEqual([5, 9]);
  });

  it('paramsOptions is an alias — steers each slot identically', () => {
    expect(mockTuple({paramsOptions: [pin(5), pin(9)]})).toEqual([5, 9]);
  });

  it('tupleOptions and paramsOptions give the same result for the same per-element options', () => {
    expect(mockTuple({paramsOptions: [pin(3), pin(7)]})).toEqual(mockTuple({tupleOptions: [pin(3), pin(7)]}));
  });

  it('tupleOptions wins when both are set (explicit tuple options take precedence)', () => {
    expect(mockTuple({tupleOptions: [pin(1), pin(2)], paramsOptions: [pin(8), pin(8)]})).toEqual([1, 2]);
  });

  // The seed fix in mergeChildOptions: per-element options replace the mock bag,
  // so the seeded RNG must be carried over or the overridden slots go random.
  it('a seeded mock with per-element options stays deterministic', () => {
    const build = (): ResolvedMockOptions => ({
      mock: {
        ...defaultMockOptions,
        seed: 42,
        random: new MockRandom(42),
        // Full-range numbers per slot (not pinned), so only the seed makes them repeatable.
        paramsOptions: [{...defaultMockOptions}, {...defaultMockOptions}],
      },
    });
    expect(mockRunType(numberTuple, build(), [])).toEqual(mockRunType(numberTuple, build(), []));
  });
});

describe('per-element mock options through createMockDataFn', () => {
  const pair: [number, number] = [1, 2];
  const makers = {
    static: createMockDataFn<[number, number]>(),
    value: createMockDataFn(pair),
  };
  const absent: MockOptions = {...defaultMockOptions, optionalProbability: 0};
  const present: MockOptions = {...pin(4), optionalProbability: 1};

  for (const [title, mock] of Object.entries(makers)) {
    it(`pins each slot, by either name (${title})`, () => {
      expect(mock({mock: {tupleOptions: [pin(5), pin(9)]}})).toEqual([5, 9]);
      expect(mock({mock: {paramsOptions: [pin(5), pin(9)]}})).toEqual([5, 9]);
      expect(mock({mock: {tupleOptions: [pin(1), pin(2)], paramsOptions: [pin(8), pin(8)]}})).toEqual([1, 2]);
    });

    it(`a slot past the list keeps the parent options (${title})`, () => {
      expect(mock({mock: {minNumber: 3, maxNumber: 3, tupleOptions: [pin(5)]}})).toEqual([5, 3]);
    });

    it(`a slot bag keeps the seed (${title})`, () => {
      const options = {mock: {seed: 42, paramsOptions: [{...defaultMockOptions}, {...defaultMockOptions}]}};
      expect(mock(options)).toEqual(mock(options));
    });
  }

  it('a slot bag decides whether its own optional slot is there', () => {
    const optional: [number, number?] = [1];
    for (const mock of [createMockDataFn<[number, number?]>(), createMockDataFn(optional)]) {
      const left = mock({mock: {optionalProbability: 1, tupleOptions: [pin(5), absent]}});
      expect(left).toEqual([5, undefined]);
      expect(left).toHaveLength(2);
      expect(mock({mock: {optionalProbability: 0, tupleOptions: [pin(5), present]}})).toEqual([5, 4]);
    }
  });
});
