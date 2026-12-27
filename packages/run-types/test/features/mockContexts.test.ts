// What an item or a tuple slot makes of its parent's options: the walker and the generated mocks share these helpers.

import {describe, expect, it} from 'vitest';
import {MockRandom, type MockCall, type MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {mockAbsent, mockItemContext, mockNestedCap, mockSlotContext} from '../../src/mocking/mockDraw-pure-fns.ts';
import type {AbsentDraw, NestedCap} from '../../src/mocking/mockDraw-pure-fns.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

const nestedCap = getRTUtils().getPureFn(mockNestedCap) as NestedCap;
const absent = getRTUtils().getPureFn(mockAbsent) as AbsentDraw;
const itemContext = getRTUtils().getPureFn(mockItemContext) as (call: MockCall) => MockCall;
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
    const call = {...callWith({arrayLength: 2}), later: 'kept'};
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
    const call = {...callWith({tupleOptions: [bag], maxNumber: 7}, 3), later: 'kept'};
    const slot = slotContext(call, 0);
    expect(slot.o).toEqual({...bag, random: call.r});
    expect(slot.o.tupleOptions).toBeUndefined();
    expect(slot).toEqual({...call, o: slot.o});
    expect(bag.random).toBeUndefined();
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

describe('an optional value is left out', () => {
  it('when one float is above the probability', () => {
    for (const probability of [0, 0.5, 1, undefined as unknown as number]) {
      const drawn = new MockRandom(4);
      const floats = new MockRandom(4);
      for (let i = 0; i < 20; i++) expect(absent(drawn, probability)).toBe(floats.float() > probability);
    }
  });
});
