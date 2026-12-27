import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface MockTree {
  kids: MockTree[];
}

describe('maxMockRecursion: 0 means 1', () => {
  it('at the root', () => {
    const text = createMockDataFn<string>();
    const list = createMockDataFn<number[]>();
    expect(text({mock: {seed: 1, maxMockRecursion: 0}})).toBe(text({mock: {seed: 1}}));
    expect(list({mock: {seed: 1, maxMockRecursion: 0}})).toEqual(list({mock: {seed: 1, maxMockRecursion: 1}}));
    expect(createMockDataFn(TF.number())({mock: {seed: 1, maxMockRecursion: -3}})).toBe(
      createMockDataFn(TF.number())({mock: {seed: 1}})
    );
  });

  it('in a tuple slot', () => {
    const slot = {maxRandomStringLength: 5, stringCharSet: 'ab', optionalProbability: 0.5, maxRandomItemsLength: 3};
    const mock = createMockDataFn<[string, number]>();
    const zero = mock({mock: {seed: 1, tupleOptions: [{...slot, maxMockRecursion: 0}]} as never});
    expect(zero).toEqual(mock({mock: {seed: 1, tupleOptions: [{...slot, maxMockRecursion: 1}]} as never}));
    expect(typeof zero[0]).toBe('string');
  });
});
