import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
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
  interface MockMapLoop {
    m: Map<string, MockMapLoop>;
  }
  interface MockSetLoop {
    s: Set<MockSetLoop>;
  }
  interface MockSlotLoop {
    t: [number, ...MockSlotLoop[]];
  }
  interface MockRecordLoop {
    r: Record<string, MockRecordLoop>;
  }
  class MockStaticLoop {
    static shared: MockStaticLoop;
    tags: string[] = [];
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

  it('a loop through a Map, a Set, a tuple or a record', () => {
    expectSeedsValid(createMockDataFn<MockMapLoop>(), (value) => (value as MockMapLoop).m.size === 0, {maxMockRecursion: 1});
    expectSeedsValid(createMockDataFn<MockSetLoop>(), (value) => (value as MockSetLoop).s.size === 0, {maxMockRecursion: 1});
    expectSeedsValid(createMockDataFn<MockSlotLoop>(), (value) => (value as MockSlotLoop).t.length === 1, {maxMockRecursion: 1});
    expectSeedsValid(createMockDataFn<MockRecordLoop>(), (value) => JSON.stringify(value) === '{"r":{}}', {maxMockRecursion: 1});
  });

  it('a fraction counts its whole levels', () => {
    const mock = createMockDataFn<MockTree>();
    for (const [part, whole] of [
      [1.5, 1],
      [2.5, 2],
    ]) {
      expectSeedsValid(mock, createValidateFn<MockTree>(), {maxMockRecursion: part});
      expect(mock({mock: {seed: 3, maxMockRecursion: part}})).toEqual(mock({mock: {seed: 3, maxMockRecursion: whole}}));
    }
  });

  it('a type that does not loop keeps its values, a method or a static does not make it loop', () => {
    const list = createMockDataFn<number[]>();
    const withMethod = createMockDataFn<MockLoopFn>();
    const withStatic = createMockDataFn<MockStaticLoop>();
    for (let seed = 1; seed <= 20; seed++) {
      expect(list({mock: {seed, maxMockRecursion: 1}})).toEqual(list({mock: {seed}}));
      expect(withMethod({mock: {seed, maxMockRecursion: 1}})).toEqual(withMethod({mock: {seed}}));
      expect(withStatic({mock: {seed, maxMockRecursion: 1}})).toEqual(withStatic({mock: {seed}}));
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

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.circular(RT.object({a: RT.optional(RT.object({b: RT.self()}))}));
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema), {
      maxMockRecursion: 2,
      optionalPropertyProbability: {a: 1},
    });
  });
});

describe('a type that can end is always valid, at any depth limit', () => {
  interface MockFolder {
    name: string;
    parent?: MockFolder;
    files: string[];
    kids: MockFolder[];
    links: {[key: string]: MockFolder};
  }
  type MockJson = string | MockJson[] | {[key: string]: MockJson};
  const bags: Partial<MockOptions>[] = [
    {maxMockRecursion: 0},
    {maxMockRecursion: 1},
    {maxMockRecursion: 2, maxRandomItemsLength: 3},
    {maxMockRecursion: 3, maxRandomItemsLength: 3, optionalPropertyProbability: {parent: 1}},
    {maxRandomItemsLength: 2},
  ];

  it('static createMockDataFn<T>()', () => {
    for (const bag of bags) {
      expectSeedsValid(createMockDataFn<MockFolder>(), createValidateFn<MockFolder>(), bag);
      expectSeedsValid(createMockDataFn<MockJson>(), createValidateFn<MockJson>(), bag);
    }
  });

  it('value createMockDataFn(value)', () => {
    const folder = {name: 'x', files: [], kids: [], links: {}} as MockFolder;
    const json = 'x' as MockJson;
    for (const bag of bags) {
      expectSeedsValid(createMockDataFn(folder), createValidateFn(folder), bag);
      expectSeedsValid(createMockDataFn(json), createValidateFn(json), bag);
    }
  });
});
