// How children read their parent's options, by the helpers the compiled mocks call.

import {describe, expect, it} from 'vitest';
import {MockRandom, type MockCall, type MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {userMocks} from '../../src/mocking/mockRegistry.ts';
import {
  mockAttemptContext,
  mockDecay,
  mockEnter,
  mockItemContext,
  mockNestedCap,
  mockPropertyProbability,
  mockRecordFits,
  mockRecursionLimit,
  mockSlotContext,
  mockUnionNext,
  mockUnionStart,
} from '../../src/mocking/mockDraw-pure-fns.ts';
import type {
  Decay,
  NestedCap,
  PropertyProbability,
  RecursionLimit,
  UnionNext,
  UnionStart,
} from '../../src/mocking/mockDraw-pure-fns.ts';
import {mockIsNew} from '../../src/runtypes/pure-fns-utils.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

const nestedCap = getRTUtils().getPureFn(mockNestedCap) as NestedCap;
const itemContext = getRTUtils().getPureFn(mockItemContext) as (call: MockCall) => MockCall;
const propertyProbability = getRTUtils().getPureFn(mockPropertyProbability) as PropertyProbability;
const slotContext = getRTUtils().getPureFn(mockSlotContext) as (call: MockCall, index: number) => MockCall;
const recursionLimit = getRTUtils().getPureFn(mockRecursionLimit) as RecursionLimit;
const decay = getRTUtils().getPureFn(mockDecay) as Decay;
const enter = getRTUtils().getPureFn(mockEnter) as (call: MockCall, id: string) => MockCall;

function callWith(options: Partial<MockOptions>, itemLevel = 0): MockCall {
  return {r: new MockRandom(1), o: {...defaultMockOptions, ...options}, d: defaultMockOptions, f: userMocks, itemLevel};
}

/** The length caps of five nested collections. **/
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

  it('the bag replaces every option, and nothing else', () => {
    const call = callWith({tupleOptions: [bag], maxNumber: 7}, 3);
    const slot = slotContext(call, 0);
    expect(slot).toEqual({...call, o: bag});
    expect(slot.o.tupleOptions).toBeUndefined();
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

describe('the arms of a union', () => {
  const start = getRTUtils().getPureFn(mockUnionStart) as UnionStart;
  const next = getRTUtils().getPureFn(mockUnionNext) as UnionNext;
  const named = (name: string) => Object.assign(new Error(name), {name});
  const metLimit = named('MockRecursionError');
  const noSample = named('MockSamplingError');

  it('draws the first arm, and takes the soonest one without a draw when it must end', () => {
    const call = callWith({});
    const drawn = [1, 2, 3, 4, 5, 6, 7, 8].map(() => start(call, 3, 2).arm);
    expect(new Set(drawn).size).toBe(3);
    const ending = {...call, r: new MockRandom(1), ending: true};
    expect([1, 2, 3, 4].map(() => start(ending, 3, 2).arm)).toEqual([2, 2, 2, 2]);
    expect(ending.r.float()).toBe(new MockRandom(1).float());
    expect(start({...callWith({unionIndex: 1}), ending: true}, 3, 2).arm).toBe(1);
    expect(start(ending, 3, -1).left).toBe(3);
  });

  it('past the size limit draws an arm that reaches no loop, else takes the soonest one', () => {
    const call = callWith({});
    for (let count = 0; count < 80_000; count++) call.r.float();
    expect(call.r.isPastSize()).toBe(false);
    call.r.float();
    expect(start(call, 3, -1).soonest).toBe(-1);
    expect(call.r.wasCut).toBe(false);
    expect([1, 2, 3, 4].map(() => start(call, 3, 2).arm)).toEqual([2, 2, 2, 2]);
    expect(call.r.wasCut).toBe(true);
    const free = [1, 2, 3, 4, 5, 6, 7, 8].map(() => start(call, 4, 2, -1, [0, 2]).arm);
    expect(new Set(free)).toEqual(new Set([0, 2]));
    expect(start({...call, ending: true}, 4, 2, -1, [0, 3]).arm).toBe(2);
    expect(start(call, 4, 2, 1, [0, 3]).arm).toBe(1);
    expect(start({...call, o: callWith({unionIndex: 1}).o}, 3, 2).arm).toBe(1);
    expect(new Set([1, 2, 3, 4, 5, 6, 7, 8].map(() => start(call, 3, -1).arm)).size).toBe(3);
  });

  it('past the depth limit takes the soonest arm once, and nothing after it', () => {
    const call = callWith({});
    const last = next({call, arm: 0, left: 3, count: 3, soonest: 1}, metLimit);
    expect(last).toEqual({call: {...call, ending: true}, arm: 1, left: 1, count: 3, soonest: 1});
    expect(call.ending).toBeUndefined();
    expect(() => next(last, metLimit)).toThrow(metLimit);
    expect(() => next(last, noSample)).toThrow(noSample);
    const at = {call, arm: 1, left: 3, count: 3, soonest: 1};
    expect(() => next(at, metLimit)).toThrow(metLimit);
    expect(() => next({...at, arm: 0, soonest: -1}, metLimit)).toThrow(metLimit);
    expect(() => next({...at, arm: 0, call: {...call, ending: true}}, metLimit)).toThrow(metLimit);
    expect(() => next({...at, arm: 0, call: callWith({unionIndex: 0})}, metLimit)).toThrow(metLimit);
  });

  it('after a sampling failure takes the next arm without a draw, each arm once', () => {
    const call = callWith({});
    let at = {call, arm: 1, left: 3, count: 3, soonest: -1};
    at = next(at, noSample);
    expect([at.arm, at.left]).toEqual([2, 2]);
    at = next(at, noSample);
    expect([at.arm, at.left]).toEqual([0, 1]);
    expect(() => next(at, noSample)).toThrow(noSample);
    expect(call.r.float()).toBe(new MockRandom(1).float());
  });

  it('goes round from the soonest arm too when an outer union told it to end', () => {
    const at = start({...callWith({}), ending: true}, 3, 2);
    expect(next(at, noSample)).toMatchObject({arm: 0, left: 2});
  });

  it('may run the soonest arm again when that arm failed to find a value before', () => {
    const call = callWith({});
    const second = next({call, arm: 0, left: 2, count: 2, soonest: 0}, noSample);
    expect(next(second, metLimit)).toMatchObject({arm: 0, left: 1, call: {ending: true}});
  });

  it('gives back any other error, and any error of an arm the caller picked', () => {
    const at = {call: callWith({}), arm: 0, left: 2, count: 2, soonest: 1};
    const other = new Error('other');
    expect(() => next(at, other)).toThrow(other);
    expect(() => next(at, 'text')).toThrow('text');
    expect(() => next({...at, call: callWith({unionIndex: 0})}, noSample)).toThrow(noSample);
  });
});

describe('a mock under counts and unique items', () => {
  it('the second half of the tries draws 0, 1 or 2 items', () => {
    const attemptContext = getRTUtils().getPureFn(mockAttemptContext) as (call: MockCall, attempt: number) => MockCall;
    const call = callWith({arrayLength: 9});
    for (const attempt of [0, 15]) expect(attemptContext(call, attempt)).toBe(call);
    expect([16, 17, 18, 31].map((attempt) => attemptContext(call, attempt).o.arrayLength)).toEqual([1, 2, 0, 1]);
    expect(call.o.arrayLength).toBe(9);
  });

  it('a value is new once, by its content and not by the order of its keys', () => {
    const start = getRTUtils().getPureFn(mockIsNew) as () => (value: unknown) => boolean;
    const isNew = start();
    const values = [1, '1', 1, {a: 1, b: 2}, {b: 2, a: 1}, [1], [1], null, undefined];
    expect(values.map((value) => isNew(value))).toEqual([true, true, false, true, false, true, false, true, true]);
    expect(start()(1)).toBe(true);
  });

  type RecordFits = (options: MockCall['o'], visits: number, declared: number, min: number) => void;
  const fits = getRTUtils().getPureFn(mockRecordFits) as RecordFits;
  const options = {...defaultMockOptions, maxMockRecursion: 4, maxRandomItemsLength: 6};

  it('a record inside itself throws when too few keys are left, never on the first visit', () => {
    expect(() => fits(options, 1, 0, 100)).not.toThrow();
    expect(() => fits(options, 2, 1, 4)).not.toThrow();
    expect(() => fits(options, 2, 1, 5)).toThrow('5 keys are needed, 4 are left at this depth');
  });

  it('a record inside itself never throws with an unset maximum', () => {
    expect(() => fits({...options, maxRandomItemsLength: undefined as unknown as number}, 2, 0, 1)).not.toThrow();
  });
});
