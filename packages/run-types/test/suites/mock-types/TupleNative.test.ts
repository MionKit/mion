import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {TUPLE} from './Tuple.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

type OptionalAndRest = [number, string?, ...boolean[]];
type RestMiddle = [boolean, ...string[], number];

const optionalAndRest: OptionalAndRest = [3];
const restMiddle: RestMiddle = [true, 1];

describe('mocks: tuples in a native build', () => {
  testMocksNative(TUPLE, MOCK_DIGESTS.TUPLE);
});

// Not cases of validation/Tuple: scriptc 0.6.1 then refuses or breaks other cases of that suite.
describe('mocks: tuples pass their own validator', () => {
  it('an optional slot, then a rest', () => {
    const isStatic = createValidateFn<OptionalAndRest>();
    const isValue = createValidateFn(optionalAndRest);
    for (const seed of [1, 2, 3, 4, 5]) {
      expect(isStatic(createMockDataFn<OptionalAndRest>()({mock: {seed}}))).toBe(true);
      expect(isValue(createMockDataFn(optionalAndRest)({mock: {seed}}))).toBe(true);
    }
    expect(isStatic([3, 'a', 'b'])).toBe(false);
    expect(isValue([3, 4])).toBe(false);
  });

  it('a rest in the middle', () => {
    const isStatic = createValidateFn<RestMiddle>();
    const isValue = createValidateFn(restMiddle);
    for (const seed of [1, 2, 3, 4, 5]) {
      expect(isStatic(createMockDataFn<RestMiddle>()({mock: {seed}}))).toBe(true);
      expect(isValue(createMockDataFn(restMiddle)({mock: {seed}}))).toBe(true);
    }
    expect(isStatic([true, 'a'])).toBe(false);
    expect(isValue([true, 1, 1])).toBe(false);
  });
});
