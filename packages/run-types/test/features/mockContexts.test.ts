// How children read their parent's options: the walker and the generated mocks share these helpers.

import {describe, expect, it} from 'vitest';
import {MockRandom, type MockCall, type MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {userMocks} from '../../src/mocking/mockRegistry.ts';
import {
  mockDecay,
  mockEnter,
  mockItemContext,
  mockLoopArm,
  mockLoopRetry,
  mockNestedCap,
  mockPropertyProbability,
  mockRecursionLimit,
  mockSlotContext,
} from '../../src/mocking/mockDraw-pure-fns.ts';
import type {
  Decay,
  LoopArm,
  LoopRetry,
  NestedCap,
  PropertyProbability,
  RecursionLimit,
} from '../../src/mocking/mockDraw-pure-fns.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

const nestedCap = getRTUtils().getPureFn(mockNestedCap) as NestedCap;
const itemContext = getRTUtils().getPureFn(mockItemContext) as (call: MockCall) => MockCall;
const propertyProbability = getRTUtils().getPureFn(mockPropertyProbability) as PropertyProbability;
const slotContext = getRTUtils().getPureFn(mockSlotContext) as (call: MockCall, index: number) => MockCall;
const recursionLimit = getRTUtils().getPureFn(mockRecursionLimit) as RecursionLimit;
const decay = getRTUtils().getPureFn(mockDecay) as Decay;
const enter = getRTUtils().getPureFn(mockEnter) as (call: MockCall, id: string) => MockCall;

function callWith(options: Partial<MockOptions>, itemLevel = 0): MockCall {
  const random = new MockRandom(1);
  return {r: random, o: {...defaultMockOptions, random, ...options}, d: defaultMockOptions, f: userMocks, itemLevel};
}

/** The length caps of five nested collections, recorded from the walker before it shared the helper. **/
const CAPS: Record<number, number[]> = {60: [60, 20, 4, 1, 0], 7: [7, 2, 0, 0, 0], 1: [1, 0, 0, 0, 0], 0: [0, 0, 0, 0, 0]};

describe('nested collections shrink the item cap', () => {
  for (const [name, caps] of Object.entries(CAPS)) {
    it(`from ${name}`, () => {
      const start = Number(name);
      const shared = [start];
      let call = callWith({maxRandomItemsLength: start});
      const contexts = [call.o.maxRandomItemsLength];
      for (let level = 1; level < caps.length; level++) {
        shared.push(nestedCap(shared[level - 1], level));
        call = itemContext(call);
        contexts.push(call.o.maxRandomItemsLength);
        expect(call.itemLevel).toBe(level);
      }
      expect(shared).toEqual(caps);
      expect(contexts).toEqual(caps);
    });
  }

  it('the item context keeps every other field and leaves its parent alone', () => {
    const call = callWith({arrayLength: 2});
    const before = {...call, o: {...call.o}};
    const item = itemContext(call);
    expect(item).toEqual({...before, itemLevel: 1, o: {...before.o, maxRandomItemsLength: 20}});
    expect(call).toEqual(before);
  });
});

describe('a tuple slot with an options bag', () => {
  const bag = {...defaultMockOptions, minNumber: 5};
  const other = {...defaultMockOptions, minNumber: 9};

  it('no table, or no bag at the index: the tuple context itself', () => {
    const bare = callWith({});
    expect(slotContext(bare, 0)).toBe(bare);
    const call = callWith({tupleOptions: [bag]});
    expect(slotContext(call, 1)).toBe(call);
  });

  it('the bag replaces every option, and only the random source carries over', () => {
    const call = callWith({tupleOptions: [bag], maxNumber: 7}, 3);
    const slot = slotContext(call, 0);
    expect(slot.o).toEqual({...bag, random: call.r});
    expect(slot.o.tupleOptions).toBeUndefined();
    expect(slot).toEqual({...call, o: slot.o});
    expect(bag.random).toBeUndefined();
  });

  it('a context field these helpers do not know is kept', () => {
    const call = {...callWith({tupleOptions: [bag]}), later: 'kept'};
    expect(itemContext(call)).toHaveProperty('later', 'kept');
    expect(slotContext(call, 0)).toHaveProperty('later', 'kept');
    expect(enter(call, 'a')).toHaveProperty('later', 'kept');
  });

  it('tupleOptions win over paramsOptions', () => {
    expect(slotContext(callWith({tupleOptions: [bag], paramsOptions: [other]}), 0).o.minNumber).toBe(5);
    expect(slotContext(callWith({paramsOptions: [other]}), 0).o.minNumber).toBe(9);
  });

  it('a random source of its own is the one drawn from', () => {
    const own = new MockRandom(2);
    const slot = slotContext(callWith({tupleOptions: [{...bag, random: own}]}), 0);
    expect(slot.r).toBe(own);
    expect(slot.o.random).toBe(own);
  });
});

describe('how likely an optional property is present', () => {
  it('no table: the general probability', () => {
    expect(propertyProbability('nick', 0.3, undefined)).toBe(0.3);
  });

  it('the entry of the property wins, 0 included', () => {
    expect(propertyProbability('nick', 0.3, {nick: 1})).toBe(1);
    expect(propertyProbability('nick', 0.3, {nick: 0})).toBe(0);
    expect(propertyProbability('1', 0.3, {1: 0.7})).toBe(0.7);
  });

  it('no entry: the general probability', () => {
    expect(propertyProbability('nick', 0.3, {other: 1})).toBe(0.3);
  });

  it('an inherited name is no entry', () => {
    expect(propertyProbability('toString', 0.3, {other: 1})).toBe(0.3);
    expect(propertyProbability('constructor', 0, {})).toBe(0);
  });
});

// Written by hand: the walker and the generated mocks share these helpers, so comparing them finds no mistake here.
describe('options thin out at each visit of a type that holds itself', () => {
  it('the limit: at least 1, a fraction counts its whole levels', () => {
    const limits = [-1, 0, 1, 1.5, 2, 3, 10].map((maxMockRecursion) => recursionLimit({...defaultMockOptions, maxMockRecursion}));
    expect(limits).toEqual([1, 1, 1, 1, 2, 3, 10]);
  });

  /** From a cap of 12 and a probability of 0.6, at visits 1 to 12. */
  const LENGTHS = [12, 6, 4, 3, 2, 2, 2, 2, 1, 1, 1, 1];
  const LAST: [number, number][] = [
    [0, 1],
    [1, 1],
    [2, 2],
    [3, 3],
    [10, 10],
  ];
  for (const [maxMockRecursion, last] of LAST) {
    it(`a limit of ${maxMockRecursion}`, () => {
      const options = {
        ...defaultMockOptions,
        maxMockRecursion,
        optionalProbability: 0.6,
        maxRandomItemsLength: 12,
        optionalPropertyProbability: {next: 0.6, never: 0},
        arrayLength: 12,
      };
      const before = {...options, optionalPropertyProbability: {...options.optionalPropertyProbability}};
      for (let level = 1; level <= 12; level++) {
        const share = level < last ? 0.6 / level : 0;
        const length = level < last ? LENGTHS[level - 1] : 0;
        expect(decay(options, level), `visit ${level}`).toEqual({
          ...before,
          optionalProbability: share,
          maxRandomItemsLength: length,
          optionalPropertyProbability: {next: share, never: 0},
          arrayLength: length,
        });
      }
      expect(options).toEqual(before);
    });
  }

  it('an unset limit never ends', () => {
    const {maxMockRecursion: _limit, ...options} = defaultMockOptions;
    for (const level of [1, 2, 1000]) {
      const next = decay(options as MockOptions, level);
      expect(next.optionalProbability).toBe(defaultMockOptions.optionalProbability / level);
    }
    expect(enter(callWith({maxMockRecursion: undefined}), 'a').pastLimit).toBe(false);
  });

  it('an unset length or table stays unset', () => {
    const next = decay({...defaultMockOptions}, 2);
    expect('arrayLength' in next).toBe('arrayLength' in defaultMockOptions);
    expect(next.arrayLength).toBeUndefined();
    expect(next.optionalPropertyProbability).toBe(defaultMockOptions.optionalPropertyProbability);
  });
});

describe('the visits of a type that holds itself', () => {
  it('each type counts its own, and a parent never sees the visits below it', () => {
    const root = callWith({maxMockRecursion: 3, optionalProbability: 0.6});
    const a1 = enter(root, 'a');
    const b1 = enter(a1, 'b');
    const a2 = enter(b1, 'a');
    const a3 = enter(a2, 'a');
    const a4 = enter(a3, 'a');
    const levels = [a1, b1, a2, a3, a4].map(({visit, pastLimit}) => [visit?.id, visit?.level, pastLimit]);
    expect(levels).toEqual([
      ['a', 1, false],
      ['b', 1, false],
      ['a', 2, false],
      ['a', 3, false],
      ['a', 4, true],
    ]);
    expect([a1, b1, a2, a3].map(({o}) => o.optionalProbability)).toEqual([0.6, 0.6, 0.3, 0]);
    expect(root.visit).toBeUndefined();
    expect(enter(b1, 'a')).toEqual(a2);
  });

  it('with a limit of 1 the first visit is the last', () => {
    const only = enter(callWith({maxMockRecursion: 1}), 'a');
    expect([only.o.optionalProbability, only.o.maxRandomItemsLength, only.pastLimit]).toEqual([0, 0, false]);
    expect(enter(only, 'a').pastLimit).toBe(true);
  });

  it('keeps the random source, the defaults and the list level', () => {
    const call = callWith({}, 2);
    const entered = enter(call, 'a');
    expect([entered.r, entered.d, entered.itemLevel]).toEqual([call.r, call.d, 2]);
    expect(itemContext(entered).visit).toBe(entered.visit);
    const bag = {...defaultMockOptions, maxMockRecursion: 1};
    const slot = slotContext(enter(callWith({tupleOptions: [bag]}), 'a'), 0);
    expect(slot.visit).toEqual({id: 'a', level: 1, up: undefined});
    expect(enter(slot, 'a').pastLimit).toBe(true);
  });
});

describe('a union that can reach a loop', () => {
  const loopArm = getRTUtils().getPureFn(mockLoopArm) as LoopArm;
  const loopRetry = getRTUtils().getPureFn(mockLoopRetry) as LoopRetry;
  const metLimit = new Error('limit');
  metLimit.name = 'MockRecursionError';

  it('draws its arm, and takes the soonest one without a draw once it ends', () => {
    const call = callWith({});
    const drawn = [1, 2, 3, 4, 5, 6, 7, 8].map(() => loopArm(call, 3, 2));
    expect(new Set(drawn).size).toBe(3);
    const ending = {...call, r: new MockRandom(1), ending: true};
    expect([1, 2, 3, 4].map(() => loopArm(ending, 3, 2))).toEqual([2, 2, 2, 2]);
    expect(ending.r.float()).toBe(new MockRandom(1).float());
    expect(loopArm({...callWith({unionIndex: 1}), ending: true}, 3, 2)).toBe(1);
  });

  it('is mocked again once, after the limit and only when another arm ends', () => {
    const call = callWith({});
    expect(loopRetry(call, metLimit, 0, 1)).toEqual({...call, ending: true});
    expect(call.ending).toBeUndefined();
    expect(() => loopRetry(call, metLimit, 1, 1)).toThrow(metLimit);
    expect(() => loopRetry(call, metLimit, 0, -1)).toThrow(metLimit);
    expect(() => loopRetry({...call, ending: true}, metLimit, 0, 1)).toThrow(metLimit);
    expect(() => loopRetry(callWith({unionIndex: 0}), metLimit, 0, 1)).toThrow(metLimit);
    expect(() => loopRetry(call, new Error('other'), 0, 1)).toThrow('other');
  });
});
