import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, MockRandom} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {getRTUtils} from '@mionjs/run-types/runtime';
import type {MockFn} from '../../../src/mocking/mockTypes.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {userMocks} from '../../../src/mocking/mockRegistry.ts';
import {expectSeedsValid} from '../../util/mockSeeds.ts';
import {runsNatively} from '../../util/runsNatively.ts';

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
  const sizeOrError = (size: () => number): string => {
    try {
      return `size ${size()}`;
    } catch (error) {
      return `throws ${(error as Error).message}`;
    }
  };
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

  it('a loop through a Map or a Set, which a native program cannot hold', () => {
    const maps = createMockDataFn<MockMapLoop>();
    const sets = createMockDataFn<MockSetLoop>();
    for (let seed = 1; seed <= 50; seed++) {
      const mock = {seed, maxMockRecursion: 1};
      expect(sizeOrError(() => maps({mock}).m.size)).toMatch(runsNatively() ? /^throws expected map<.*, got Map$/ : /^size 0$/);
      expect(sizeOrError(() => sets({mock}).s.size)).toMatch(runsNatively() ? /^throws expected set<.*, got Set$/ : /^size 0$/);
    }
  });

  it('ends with null where another member is as short but cannot be mocked', () => {
    type NoMail = TF.EmailParts<{maxLength: 8; localPart: {minLength: 1; maxLength: 5}}>;
    interface MockMailLoop {
      next: MockMailLoop | NoMail | null;
    }
    expectSeedsValid(createMockDataFn<MockMailLoop>(), (value) => (value as MockMailLoop).next === null, {maxMockRecursion: 1});
  });

  it('a loop through a tuple or a record', () => {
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

describe('a union takes an arm that ends once the limit is met', () => {
  type MockExpr = {k: 'lit'; v: number} | {k: 'add'; l: MockExpr; r: MockExpr};
  type MockTrio = string | number | {items: [MockTrio, MockTrio, MockTrio]};
  interface MockLinked {
    next: MockLinked | null;
  }
  interface MockEndless {
    next: MockEndless;
  }
  /** Trying every arm at every level took minutes on these four. */
  type MockEast = {w: MockWest} | {s: MockSouth} | {n: MockNorth};
  type MockWest = {e: MockEast} | {s: MockSouth} | {n: MockNorth};
  type MockSouth = {e: MockEast} | {w: MockWest} | {n: MockNorth};
  type MockNorth = {n: MockNorth} | {e: MockEast} | {w: MockWest} | {s: MockSouth} | 'end';
  type MockPing = {q: MockPong} | {r: MockPing};
  type MockPong = {p: MockPing} | {q: MockPong};
  interface MockEndlessList {
    list: [MockEndless];
  }
  type MockPingOrEnd = {p: MockPing} | 'end';
  type MockTerm = {t: 'id'; n: string} | {t: 'call'; f: MockTerm; a: MockTerm[]} | {t: 'fn'; b: MockStep};
  type MockStep = {t: 'ret'; e: MockTerm} | {t: 'if'; c: MockTerm; a: MockStep; b?: MockStep} | {t: 'seq'; s: MockStep[]};

  class CappedRandom extends MockRandom {
    left = 50_000;
    override float(): number {
      if (this.left-- <= 0) throw new Error('the mock runs away');
      return super.float();
    }
  }
  /** The generated function called directly: the public one makes its own random source. */
  const drawn = (id: string, seed: number): unknown => {
    const fn: unknown = getRTUtils().findRTForType('mk', id)?.fn;
    return (fn as MockFn)({
      r: new CappedRandom(seed),
      o: defaultMockOptions,
      d: defaultMockOptions,
      f: userMocks,
      itemLevel: 0,
    });
  };

  it('every mock is valid at the default limit, and ends', () => {
    createMockDataFn<MockExpr>();
    createMockDataFn<MockTrio>();
    createMockDataFn<MockLinked>();
    createMockDataFn<MockEast>();
    createMockDataFn<MockTerm>();
    for (let seed = 1; seed <= 200; seed++) {
      expect(createValidateFn<MockExpr>()(drawn(getRunTypeId<MockExpr>(), seed))).toBe(true);
      expect(createValidateFn<MockTrio>()(drawn(getRunTypeId<MockTrio>(), seed))).toBe(true);
      expect(createValidateFn<MockLinked>()(drawn(getRunTypeId<MockLinked>(), seed))).toBe(true);
      expect(createValidateFn<MockEast>()(drawn(getRunTypeId<MockEast>(), seed))).toBe(true);
      expect(createValidateFn<MockTerm>()(drawn(getRunTypeId<MockTerm>(), seed))).toBe(true);
    }
  });

  it('value createMockDataFn(value)', () => {
    const expr = {k: 'lit', v: 1} as MockExpr;
    const linked = {next: null} as MockLinked;
    for (const maxMockRecursion of [1, 2, 10]) {
      expectSeedsValid(createMockDataFn(expr), createValidateFn(expr), {maxMockRecursion});
      expectSeedsValid(createMockDataFn(linked), createValidateFn(linked), {maxMockRecursion});
    }
  });

  it('a type no finite value fits throws, soon', () => {
    createMockDataFn<MockEndless>();
    createMockDataFn<MockEndlessList>();
    createMockDataFn<MockPing>();
    createMockDataFn<MockPingOrEnd>();
    const limit = 'Cannot mock this type: maxMockRecursion (10) was reached where a value is required.';
    expect(() => drawn(getRunTypeId<MockEndless>(), 1)).toThrow(limit);
    expect(() => drawn(getRunTypeId<MockEndlessList>(), 1)).toThrow(limit);
    for (let seed = 1; seed <= 20; seed++) {
      expect(() => drawn(getRunTypeId<MockPing>(), seed)).toThrow(limit);
      expect(drawn(getRunTypeId<MockPingOrEnd>(), seed)).toBe('end');
    }
  });

  it('a forced arm is never swapped', () => {
    const mock = createMockDataFn<MockExpr>();
    expect(() => mock({mock: {seed: 1, unionIndex: 0, maxMockRecursion: 2}})).toThrow('maxMockRecursion (2) was reached');
  });
});
