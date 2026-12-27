// What an item, a tuple slot or an optional property makes of its parent's options: the walker and the generated mocks share these helpers.

import {describe, expect, it} from 'vitest';
import {MockRandom, type MockCall, type MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {mockItemContext, mockNestedCap, mockPropertyProbability, mockSlotContext} from '../../src/mocking/mockDraw-pure-fns.ts';
import type {NestedCap, PropertyProbability} from '../../src/mocking/mockDraw-pure-fns.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

const nestedCap = getRTUtils().getPureFn(mockNestedCap) as NestedCap;
const itemContext = getRTUtils().getPureFn(mockItemContext) as (call: MockCall) => MockCall;
const propertyProbability = getRTUtils().getPureFn(mockPropertyProbability) as PropertyProbability;
const slotContext = getRTUtils().getPureFn(mockSlotContext) as (call: MockCall, index: number) => MockCall;

function callWith(options: Partial<MockOptions>, itemLevel = 0): MockCall {
  const random = new MockRandom(1);
  return {r: random, o: {...defaultMockOptions, random, ...options}, d: defaultMockOptions, itemLevel};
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

  it('no entry, or an unset one: the general probability', () => {
    expect(propertyProbability('nick', 0.3, {other: 1})).toBe(0.3);
    const unset = {nick: undefined} as unknown as Record<string, number>;
    expect(propertyProbability('nick', 0.3, unset)).toBe(0.3);
  });

  it('an inherited name is no entry', () => {
    expect(propertyProbability('toString', 0.3, {other: 1})).toBe(0.3);
    expect(propertyProbability('constructor', 0, {})).toBe(0);
  });
});
