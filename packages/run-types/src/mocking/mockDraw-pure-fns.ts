// The random draws of the mock generator, registered so generated mock functions and `MockRandom` run the same body.
// Beside them, what an item or a tuple slot makes of its parent's options.
// Each draws only through `random.float()`, the one place that reads the platform source live.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockAbsentId,
  mockBigintId,
  mockBooleanId,
  mockIntId,
  mockItemContextId,
  mockNestedCapId,
  mockNumberId,
  mockSlotContextId,
  mockSlotOptionsId,
  mockStringId,
  mockSymbolId,
} from '../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockCall, MockOptions} from './mockTypes.ts';

export type NumberDraw = (random: MockRandom, min?: number, max?: number) => number;
export type BigintDraw = (random: MockRandom, min?: number, max?: number) => bigint;
export type BooleanDraw = (random: MockRandom) => boolean;
export type StringDraw = (
  random: MockRandom,
  length: number | undefined,
  allowedChars: string,
  disallowedChars?: string
) => string;
export type SymbolDraw = (random: MockRandom, name: string | undefined, length: number | undefined, charSet: string) => symbol;
export type AbsentDraw = (random: MockRandom, probability: number) => boolean;
export type NestedCap = (cap: number, itemLevel: number) => number;
export type SlotOptions = (bag: MockOptions, random: MockRandom | undefined) => MockOptions;

/** Inclusive random integer in [min, max]. **/
export const mockInt = registerPureFnFactory(function () {
  return function _mock_int(random: MockRandom, min: number = 0, max: number = 10000): number {
    return Math.floor(random.float() * (max - min + 1)) + min;
  };
}, mockIntId);

export const mockNumber = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_number(random: MockRandom, min: number = 0, max: number = 10000): number {
    if (min > max) throw new Error('min cannot be greater than max');
    return int(random, min, max);
  };
}, mockNumberId);

export const mockBigint = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_bigint(random: MockRandom, min: number = 0, max: number = 10000): bigint {
    return BigInt(int(random, min, max));
  };
}, mockBigintId);

export const mockBoolean = registerPureFnFactory(function () {
  return function _mock_boolean(random: MockRandom): boolean {
    return random.float() < 0.5;
  };
}, mockBooleanId);

export const mockString = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_string(
    random: MockRandom,
    length: number | undefined,
    allowedChars: string,
    disallowedChars: string = ''
  ): string {
    const len = length ?? int(random, 0, 30);
    if (allowedChars.length === 0) throw new Error('Can not generate random string as allowedChars cannot be empty');
    const allowedCharSet = allowedChars
      .split('')
      .filter((char) => !disallowedChars.includes(char))
      .join('');
    if (allowedCharSet.length === 0)
      throw new Error('Can not generate random string as allowedChars and disallowedChars are mutually exclusive');
    return Array.from({length: len}, () => allowedCharSet[int(random, 0, allowedCharSet.length - 1)]).join('');
  };
}, mockStringId);

export const mockSymbol = registerPureFnFactory(function (utl: RTUtils) {
  const string = utl.getPureFn(mockString) as StringDraw;
  return function _mock_symbol(
    random: MockRandom,
    name: string | undefined,
    length: number | undefined,
    charSet: string
  ): symbol {
    return Symbol(name ?? string(random, length, charSet));
  };
}, mockSymbolId);

/** Whether an optional value is left out. **/
export const mockAbsent = registerPureFnFactory(function () {
  return function _mock_absent(random: MockRandom, probability: number): boolean {
    return random.float() > probability;
  };
}, mockAbsentId);

/** The item cap inside the `itemLevel`th nested collection: a flat cap multiplies per level (60^4 entries at four levels). **/
export const mockNestedCap = registerPureFnFactory(function () {
  // A step of 1 (60, 30, 10, 3) mocked a four-level Record / Set / Map in ~80 ms, 2 (60, 20, 4, 1) in ~10 ms.
  const levelStep = 2;
  return function _mock_nested_cap(cap: number, itemLevel: number): number {
    return Math.round(cap / (1 + levelStep * itemLevel));
  };
}, mockNestedCapId);

/** A slot's own bag replaces every option; only the random source carries over. **/
export const mockSlotOptions = registerPureFnFactory(function () {
  return function _mock_slot_options(bag: MockOptions, random: MockRandom | undefined): MockOptions {
    return {...bag, random: bag.random ?? random};
  };
}, mockSlotOptionsId);

/** The context of a collection's items. **/
export const mockItemContext = registerPureFnFactory(function (utl: RTUtils) {
  const nestedCap = utl.getPureFn(mockNestedCap) as NestedCap;
  return function _mock_item_context(call: MockCall): MockCall {
    const itemLevel = call.itemLevel + 1;
    const maxRandomItemsLength = nestedCap(call.o.maxRandomItemsLength, itemLevel);
    return {...call, itemLevel, o: {...call.o, maxRandomItemsLength}};
  };
}, mockItemContextId);

/** The context of a tuple slot: the tuple's own, unless the slot has an options bag. **/
export const mockSlotContext = registerPureFnFactory(function (utl: RTUtils) {
  const slotOptions = utl.getPureFn(mockSlotOptions) as SlotOptions;
  return function _mock_slot_context(call: MockCall, index: number): MockCall {
    // `Parameters<typeof fn>` is a tuple too, so its options come under either name.
    const bag = (call.o.tupleOptions ?? call.o.paramsOptions)?.[index];
    if (!bag) return call;
    const o = slotOptions(bag, call.r);
    return {...call, r: o.random ?? call.r, o};
  };
}, mockSlotContextId);
