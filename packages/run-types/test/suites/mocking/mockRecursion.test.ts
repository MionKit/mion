import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../../util/mockSeeds.ts';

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

describe('maxMockRecursion: 1 ends a looping type at its first level', () => {
  interface MockLoopFn {
    clone(): MockLoopFn;
    tags: string[];
  }
  interface MockOptionalLoop {
    n: number;
    next?: MockOptionalLoop;
  }

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<MockTree>(), (value) => JSON.stringify(value) === '{"kids":[]}', {maxMockRecursion: 1});
    expectSeedsValid(createMockDataFn<MockTree>(), createValidateFn<MockTree>(), {maxMockRecursion: 0});
    expectSeedsValid(createMockDataFn<MockOptionalLoop>(), createValidateFn<MockOptionalLoop>(), {maxMockRecursion: 1});
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.circular(RT.object({kids: RT.array(RT.self())}));
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema), {maxMockRecursion: 1});
  });

  it('a type that does not loop keeps its values, a method does not make it loop', () => {
    const list = createMockDataFn<number[]>();
    const withMethod = createMockDataFn<MockLoopFn>();
    for (let seed = 1; seed <= 20; seed++) {
      expect(list({mock: {seed, maxMockRecursion: 1}})).toEqual(list({mock: {seed}}));
      expect(withMethod({mock: {seed, maxMockRecursion: 1}})).toEqual(withMethod({mock: {seed}}));
    }
  });
});

describe('optionalPropertyProbability is 0 at the last level', () => {
  interface MockTableLoop {
    a?: {b: MockTableLoop};
  }

  it('static createMockDataFn<T>()', () => {
    const options = {maxMockRecursion: 2, optionalPropertyProbability: {a: 1}};
    expectSeedsValid(createMockDataFn<MockTableLoop>(), createValidateFn<MockTableLoop>(), options);
    expectSeedsValid(createMockDataFn<MockTableLoop>(), createValidateFn<MockTableLoop>(), {...options, maxMockRecursion: 1});
  });
});
