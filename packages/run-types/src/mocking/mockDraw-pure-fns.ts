// Random draws and the options a child reads, registered so generated mock functions and the walker run the same body.
// A draw goes only through `random.float()`, the one place that reads the platform source live.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {
  mockAttemptContextId,
  mockBigintId,
  mockBooleanId,
  mockDateId,
  mockDateTextId,
  mockDecayId,
  mockDurationTextId,
  mockEnterId,
  mockEnumIndexId,
  mockInstanceId,
  mockIntId,
  mockIsAbsentId,
  mockItemContextId,
  mockKeyOrderId,
  mockNarrowId,
  mockNeedsTemporalId,
  mockNestedCapId,
  mockNumberId,
  mockPastLimitId,
  mockPropertyProbabilityId,
  mockRecordFitsId,
  mockRecursionLimitId,
  mockFunctionId,
  mockRegExpId,
  mockSamplingErrorId,
  mockSlotContextId,
  mockStringId,
  mockSymbolId,
  mockTryOtherId,
  mockTimeTextId,
  mockUnionArmId,
  mockUnionNextId,
  mockUnionStartId,
} from '../runtypes/pure-fn-ids.generated.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockCall} from './mockTypes.ts';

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
export type DateDraw = (random: MockRandom, minDate?: Date | number, maxDate?: Date | number) => Date;
export type RegExpDraw = (random: MockRandom, list: RegExp[]) => RegExp;
export type TextDraw = (random: MockRandom) => string;
export type NeedsTemporal = (temporal: object | undefined) => void;
export type Instance = (
  entry: Parameters<RTUtils['newClassInstance']>[0],
  data: object,
  methodNames: string[],
  set: (target: object, key: PropertyKey, value: unknown) => boolean
) => object;
export type NestedCap = (cap: number, itemLevel: number) => number;
export type PropertyProbability = (
  name: string,
  probability: number,
  byName: Record<string | number, number> | undefined
) => number;
export type IsAbsent = (options: MockCall['o'], drawn: number, name: string) => boolean;
export type UnionArm = (random: MockRandom, forced: number | undefined, count: number) => number;
// `MockCall['o']`: typed output would copy a named MockOptions into the function, its `unknown` fields included.
export type RecursionLimit = (options: MockCall['o']) => number;
export type Decay = (options: MockCall['o'], level: number) => MockCall['o'];
export type PastLimit = (options: MockCall['o']) => never;
export interface UnionTry {
  call: MockCall;
  arm: number;
  left: number;
  count: number;
  soonest: number;
}
export type UnionStart = (call: MockCall, count: number, soonest: number, named?: number) => UnionTry;
export type UnionNext = (at: UnionTry, error: unknown) => UnionTry;
export type EnumIndex = (random: MockRandom, named: number | undefined, count: number) => number;
export type SamplingError = (message: string) => Error;
export type SlotContext = (call: MockCall, index: number) => MockCall;
export type AttemptContext = (call: MockCall, attempt: number) => MockCall;
export type RecordFits = (options: MockCall['o'], visits: number, declared: number, min: number) => void;

/** Inclusive random integer in [min, max]. **/
export const mockInt = registerPureFnFactory(function () {
  return function _mock_int(random: MockRandom, min: number = 0, max: number = 10000): number {
    return Math.floor(random.float() * (max - min + 1)) + min;
  };
}, mockIntId);

/** The member of an enum to mock: the one `enumIndex` names, or a random one. **/
export const mockEnumIndex = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_enum_index(random: MockRandom, named: number | undefined, count: number): number {
    if (named === undefined) return int(random, 0, count - 1);
    if (named >= count) throw new Error(`enumIndex must be below ${count}, the number of enum members, got ${named}.`);
    return named;
  };
}, mockEnumIndexId);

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
    if (min > max) throw new Error('min cannot be greater than max');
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

/** An omitted `maxDate` defaults to `now()`, which is fixed under a seed. **/
export const mockDate = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_date(random: MockRandom, minDate: Date | number = new Date(0), maxDate?: Date | number): Date {
    const min = typeof minDate === 'number' ? minDate : minDate.getTime();
    const max = maxDate === undefined ? random.now() : typeof maxDate === 'number' ? maxDate : maxDate.getTime();
    if (min > max) throw new Error('minDate cannot be greater than maxDate');
    return new Date(int(random, min, max));
  };
}, mockDateId);

export const mockRegExp = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_reg_exp(random: MockRandom, list: RegExp[]): RegExp {
    return list[int(random, 0, list.length - 1)] as RegExp;
  };
}, mockRegExpId);

/** Days stop at 28, which every month has. **/
export const mockDateText = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const pad = (value: number): string => String(value).padStart(2, '0');
  return function _mock_date_text(random: MockRandom): string {
    return `${int(random, 1970, 2099)}-${pad(int(random, 1, 12))}-${pad(int(random, 1, 28))}`;
  };
}, mockDateTextId);

export const mockTimeText = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const pad = (value: number): string => String(value).padStart(2, '0');
  return function _mock_time_text(random: MockRandom): string {
    return `${pad(int(random, 0, 23))}:${pad(int(random, 0, 59))}:${pad(int(random, 0, 59))}`;
  };
}, mockTimeTextId);

export const mockDurationText = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_duration_text(random: MockRandom): string {
    const date = `P${int(random, 0, 5)}Y${int(random, 0, 11)}M${int(random, 0, 27)}D`;
    return `${date}T${int(random, 0, 23)}H${int(random, 0, 59)}M${int(random, 0, 59)}S`;
  };
}, mockDurationTextId);

export const mockNeedsTemporal = registerPureFnFactory(function () {
  return function _mock_needs_temporal(temporal: object | undefined): void {
    if (temporal) return;
    throw new Error(
      '[mion] Temporal is not available in this runtime. ' +
        'Temporal ships natively in Node 26+ / modern browsers; on older runtimes install a polyfill ' +
        "(e.g. `globalThis.Temporal = require('temporal-polyfill').Temporal`)."
    );
  };
}, mockNeedsTemporalId);

/** Returned by a call, so the property it is written to does not name it. */
export const mockFunction = registerPureFnFactory(function () {
  return function _mock_function(): () => undefined {
    return () => undefined;
  };
}, mockFunctionId);

/** With a `serialize`, `deserialize` reads the wire, which a mock does not have.
 *  `set` is `Reflect.set`, which skips a member that refuses writes; no pure function may name it. **/
export const mockInstance = registerPureFnFactory(function (utl: RTUtils) {
  // oxfmt-ignore
  return function _mock_instance( // scriptc-allow SC6107
    entry: Parameters<RTUtils['newClassInstance']>[0],
    data: object,
    methodNames: string[],
    set: (target: object, key: PropertyKey, value: unknown) => boolean
  ): object {
    const drawn: Record<PropertyKey, unknown> = {...data};
    for (const name of methodNames) delete drawn[name];
    let instance: object;
    try {
      instance = entry.deserialize && !entry.serialize ? (entry.deserialize({...drawn}) as object) : utl.newClassInstance(entry);
    } catch (error) {
      if (!entry.serialize) throw error;
      const cause = (error as {cause?: unknown}).cause;
      const name = entry.cls.name || '<anonymous>';
      throw new Error(
        `[mock-class-constructor-failed] Cannot mock class "${name}": \`new ${name}()\` failed. ` +
          'Supply the value with the `values` option. ' +
          `Original error: ${cause instanceof Error ? cause.message : String(cause)}`,
        {cause}
      );
    }
    for (const key of Object.keys(drawn)) if (drawn[key] !== undefined) set(instance, key, drawn[key]);
    for (const key of Object.getOwnPropertySymbols(drawn)) if (drawn[key] !== undefined) set(instance, key, drawn[key]);
    return instance;
  };
}, mockInstanceId);

/** A flat cap would multiply per level: 60^4 entries at four levels. **/
export const mockNestedCap = registerPureFnFactory(function () {
  // A step of 1 (60, 30, 10, 3) mocked a four-level Record / Set / Map in ~80 ms, 2 (60, 20, 4, 1) in ~10 ms.
  const levelStep = 2;
  return function _mock_nested_cap(cap: number, itemLevel: number): number {
    return Math.round(cap / (1 + levelStep * itemLevel));
  };
}, mockNestedCapId);

export const mockItemContext = registerPureFnFactory(function (utl: RTUtils) {
  const nestedCap = utl.getPureFn(mockNestedCap) as NestedCap;
  return function _mock_item_context(call: MockCall): MockCall {
    const itemLevel = call.itemLevel + 1;
    const maxRandomItemsLength = nestedCap(call.o.maxRandomItemsLength, itemLevel);
    return {...call, itemLevel, o: {...call.o, maxRandomItemsLength}};
  };
}, mockItemContextId);

/** `Object.keys({...first, ...second})` of two objects with no key in common (added-index-key-order). **/
export const mockKeyOrder = registerPureFnFactory(function () {
  // An index is below 2^32 - 1.
  const isIndex = /^(?:0|[1-9]\d{0,9})$/;
  return function _mock_key_order(first: string[], second: string[]): string[] {
    const indexes: string[] = [];
    const names: string[] = [];
    for (const key of first.concat(second)) {
      if (isIndex.test(key) && Number(key) < 4294967295) indexes.push(key);
      else names.push(key);
    }
    indexes.sort((left, right) => Number(left) - Number(right));
    return indexes.concat(names);
  };
}, mockKeyOrderId);

/** scriptc turns a value of another object type into `T` only through `unknown`. **/
export const mockNarrow = registerPureFnFactory(function () {
  // oxfmt-ignore
  return function _mock_narrow<T>( // scriptc-allow SC6107
    value: unknown,
    is: (value: unknown) => value is T
  ): {value: T} | undefined {
    return is(value) ? {value} : undefined;
  };
}, mockNarrowId);

/** Throws the error again unless it says that no value was found: then the caller tries another type. **/
export const mockTryOther = registerPureFnFactory(function () {
  return function _mock_try_other(error: unknown): void {
    if (!(error instanceof Error) || (error.name !== 'MockSamplingError' && error.name !== 'MockRecursionError')) throw error;
  };
}, mockTryOtherId);

/** A slot's bag replaces every option; the random source carries over, or a seeded mock would not repeat there. **/
export const mockSlotContext = registerPureFnFactory(function () {
  return function _mock_slot_context(call: MockCall, index: number): MockCall {
    // `Parameters<typeof fn>` is a tuple too, so its options come under either name.
    const bag = (call.o.tupleOptions ?? call.o.paramsOptions)?.[index];
    if (!bag) return call;
    const random = bag.random ?? call.r;
    return {...call, r: random, o: {...bag, random}};
  };
}, mockSlotContextId);

/** The first visit counts, so 0 or less means 1. Unset gives NaN: no limit. **/
export const mockRecursionLimit = registerPureFnFactory(function () {
  return function _mock_recursion_limit(options: MockCall['o']): number {
    return Math.max(1, Math.floor(options.maxMockRecursion));
  };
}, mockRecursionLimitId);

/** Optional members and lists thin out at each visit of a looping node, and end at the last level. **/
export const mockDecay = registerPureFnFactory(function (utl: RTUtils) {
  const recursionLimit = utl.getPureFn(mockRecursionLimit) as RecursionLimit;
  return function _mock_decay(options: MockCall['o'], level: number): MockCall['o'] {
    const isLast = level >= recursionLimit(options);
    const share = (value: number): number => (isLast ? 0 : value / level);
    const next: MockCall['o'] = {
      ...options,
      optionalProbability: share(options.optionalProbability),
      maxRandomItemsLength: Math.round(share(options.maxRandomItemsLength)),
    };
    if (options.optionalPropertyProbability) {
      const byName = Object.entries(options.optionalPropertyProbability).map(([name, value]): [string, number] => [
        name,
        share(value),
      ]);
      next.optionalPropertyProbability = Object.fromEntries(byName);
    }
    if (options.arrayLength !== undefined) next.arrayLength = Math.round(share(options.arrayLength));
    return next;
  };
}, mockDecayId);

/** With `pastLimit` set, the caller must not mock the node, unless `values` name it. **/
export const mockEnter = registerPureFnFactory(function (utl: RTUtils) {
  const recursionLimit = utl.getPureFn(mockRecursionLimit) as RecursionLimit;
  const decay = utl.getPureFn(mockDecay) as Decay;
  return function _mock_enter(call: MockCall, id: string): MockCall {
    let last = call.visit;
    while (last && last.id !== id) last = last.up;
    const level = last ? last.level + 1 : 1;
    const limit = recursionLimit(call.o);
    // With a limit of 1 the first visit is also the last.
    const decays = level > 1 || limit < 2;
    return {...call, o: decays ? decay(call.o, level) : call.o, visit: {id, level, up: call.visit}, pastLimit: level > limit};
  };
}, mockEnterId);

/** Half the tries draw short or empty lists: they meet count rules that long random ones keep failing. **/
export const mockAttemptContext = registerPureFnFactory(function () {
  return function _mock_attempt_context(call: MockCall, attempt: number): MockCall {
    if (attempt < 16) return call;
    return {...call, o: {...call.o, arrayLength: attempt % 3}};
  };
}, mockAttemptContextId);

/** Own entries only: a plain table inherits `toString`. **/
export const mockPropertyProbability = registerPureFnFactory(function () {
  return function _mock_property_probability(
    name: string,
    probability: number,
    byName: Record<string | number, number> | undefined
  ): number {
    const own = byName && Object.prototype.hasOwnProperty.call(byName, name) ? byName[name] : undefined;
    return own ?? probability;
  };
}, mockPropertyProbabilityId);

/** Whether an optional property that `values` does not name is left out, by a drawn number from 0 to 1. **/
export const mockIsAbsent = registerPureFnFactory(function (utl: RTUtils) {
  const probabilityOf = utl.getPureFn(mockPropertyProbability) as PropertyProbability;
  return function _mock_is_absent(options: MockCall['o'], drawn: number, name: string): boolean {
    return drawn > probabilityOf(name, options.optionalProbability, options.optionalPropertyProbability);
  };
}, mockIsAbsentId);

/** With no forced index, even a single arm costs one draw. **/
export const mockUnionArm = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  return function _mock_union_arm(random: MockRandom, forced: number | undefined, count: number): number {
    if (forced === undefined) return int(random, 0, count - 1);
    if (!Number.isInteger(forced) || forced < 0 || forced >= count)
      throw new Error('unionIndex must be between 0 and the number of types in the union.');
    return forced;
  };
}, mockUnionArmId);

/** No value found for a type that may have one: a union tries its next arm on it, and only on it. **/
export const mockSamplingError = registerPureFnFactory(function () {
  return function _mock_sampling_error(message: string): Error {
    const error = new Error(message);
    error.name = 'MockSamplingError';
    return error;
  };
}, mockSamplingErrorId);

/** Keys count from 0: a record cut below its minimum never fills. Call before any draw, or each level retries the next. **/
export const mockRecordFits = registerPureFnFactory(function (utl: RTUtils) {
  const decay = utl.getPureFn(mockDecay) as Decay;
  const samplingError = utl.getPureFn(mockSamplingError) as SamplingError;
  return function _mock_record_fits(options: MockCall['o'], visits: number, declared: number, min: number): void {
    if (visits < 2) return;
    const drawn = declared + decay(options, visits).maxRandomItemsLength;
    // False for an unset maximum, which leaves the record empty.
    if (drawn < min)
      throw samplingError(
        `Cannot mock a record inside itself: ${min} keys are needed, ${drawn} are left at this depth. ` +
          'Supply its value with the `values` option.'
      );
  };
}, mockRecordFitsId);

export const mockPastLimit = registerPureFnFactory(function (utl: RTUtils) {
  const recursionLimit = utl.getPureFn(mockRecursionLimit) as RecursionLimit;
  return function _mock_past_limit(options: MockCall['o']): never {
    const error = new Error(
      `Cannot mock this type: maxMockRecursion (${recursionLimit(options)}) was reached where a value is required. ` +
        'Make the property optional, or supply its value with the `values` option.'
    );
    error.name = 'MockRecursionError';
    throw error;
  };
}, mockPastLimitId);

// Written out, not `UnionTry`: a native build would then read a second copy of `MockRandom` from the package.
/** `soonest`: the arm with the shortest way to an end, -1 for none. `left`: the arms still to try, this one included.
 *  `named`: the arm `values` hold settings for, the only one to try; -1 for none. **/
export const mockUnionStart = registerPureFnFactory(function (utl: RTUtils) {
  const unionArm = utl.getPureFn(mockUnionArm) as UnionArm;
  return function _mock_union_start(
    call: MockCall,
    count: number,
    soonest: number,
    named: number = -1
  ): {call: MockCall; arm: number; left: number; count: number; soonest: number} {
    if (named >= 0) return {call, arm: named, left: 1, count, soonest: -1};
    const isEnding = call.ending && soonest >= 0 && call.o.unionIndex === undefined;
    return {call, arm: isEnding ? soonest : unionArm(call.r, call.o.unionIndex, count), left: count, count, soonest};
  };
}, mockUnionStartId);

/** Past the depth limit, the soonest arm, once; after a sampling failure, the next one; else throws `error` again. **/
export const mockUnionNext = registerPureFnFactory(function () {
  return function _mock_union_next(
    at: {call: MockCall; arm: number; left: number; count: number; soonest: number},
    error: unknown
  ): {call: MockCall; arm: number; left: number; count: number; soonest: number} {
    const {call, arm, left, count, soonest} = at;
    // An explicit unionIndex is the author's pick.
    if (call.o.unionIndex !== undefined || !(error instanceof Error)) throw error;
    // Trying the arms in turn at every level would double the time per level.
    if (error.name === 'MockRecursionError' && !call.ending && soonest >= 0 && arm !== soonest)
      return {call: {...call, ending: true}, arm: soonest, left: 1, count, soonest};
    if (error.name !== 'MockSamplingError' || left < 2) throw error;
    return {call, arm: (arm + 1) % count, left: left - 1, count, soonest};
  };
}, mockUnionNextId);
