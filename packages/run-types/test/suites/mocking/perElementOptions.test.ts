// `paramsOptions` aliases `tupleOptions`: `Parameters<typeof fn>` reflects as a tuple, so one per-slot index covers both.

import {describe, it, expect} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {MockOptions} from '../../../src/mocking/mockTypes.ts';

// A full MockOptions pinning a number to exactly `n` (min === max).
const pin = (n: number): MockOptions => ({...defaultMockOptions, minNumber: n, maxNumber: n});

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
