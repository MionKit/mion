// A type that no value can satisfy: the mock throws before it draws or asks a function of `values`.

import {describe, expect, it} from 'vitest';
import {overrideValidate} from '@mionjs/run-types';
import {createMockDataFn, type MockTypeFn} from '@mionjs/run-types/mocking';
// Type-only bindings erase the named import, so this one registers the format pure fns.
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';

const NO_VALUE = 'Cannot mock this type: no value can satisfy it.';

type RuledKey = TF.FormattedObject<{a: string}, {patternProperties: {'^a$': number}}>;
type RuledSlot = TF.FormattedObject<[string], {patternProperties: {'^0$': number}}>;
type LongNames = TF.FormattedObject<{a: string}, {propertyNames: TF.String<{minLength: 2}>}>;
type NeverMember = {a: never; b: string};
type TextWithNumber = TF.FormattedArray<string[], {contains: number}>;
type SetWithNumber = TF.FormattedSet<Set<string>, {contains: number}>;
type MapWithNumber = TF.FormattedMap<Map<string, number>, {contains: [number, unknown]}>;
type SlotWithNumber = TF.FormattedArray<[boolean], {contains: number}>;
type SameTwice = TF.FormattedArray<string[], {contains: 'k'; minContains: 2; uniqueItems: true}>;
type ThreeOfTwo = TF.FormattedArray<(1 | 2)[], {minItems: 3; uniqueItems: true}>;
type HoldsThreeOfTwo = {id: number; list: ThreeOfTwo};
interface MockEndless {
  next: MockEndless;
  id: number;
}

type OwnRule = {a: string; own: TextWithNumber};
type HoldsOwnRule = {own: OwnRule; id: number};
// @mion-downgrade-error format-invalid-params
overrideValidate<OwnRule>((value): value is OwnRule => typeof value === 'object');
type NeverRecord = TF.FormattedObject<Record<string, never>, {minProperties: 1; patternProperties: {'^a$': number}}>;
type MaybeSlot = TF.FormattedArray<[string?], {contains: undefined}>;
type Deep = {deep: {rows: RuledKey}};
type OrText = RuledKey | string;
type MaybeRows = {id: number; rows?: ThreeOfTwo};

const ruledKey = {a: 'x'} as RuledKey;
const ruledSlot = ['x'] as RuledSlot;
const longNames = {a: 'x'} as LongNames;
const textWithNumber = ['x'] as TextWithNumber;
const setWithNumber = new Set(['x']) as SetWithNumber;
const mapWithNumber = new Map([['x', 1]]) as MapWithNumber;
const slotWithNumber = [true] as SlotWithNumber;
const sameTwice = ['k', 'k'] as SameTwice;
const holdsThreeOfTwo = {id: 1, list: [1, 2, 1]} as HoldsThreeOfTwo;

function expectRefused(mock: MockTypeFn): void {
  let asked = 0;
  const answer = () => {
    asked++;
    return 'mine';
  };
  expect(() => mock()).toThrow(NO_VALUE);
  expect(() => mock({mock: {seed: 1, invalid: true}})).toThrow(NO_VALUE);
  expect(() => mock({values: answer})).toThrow(NO_VALUE);
  expect(asked).toBe(0);
}

describe('a type that no value can satisfy', () => {
  it('throws, a whole answer included (static)', () => {
    expectRefused(createMockDataFn<RuledKey>() as MockTypeFn);
    expectRefused(createMockDataFn<RuledSlot>() as MockTypeFn);
    expectRefused(createMockDataFn<LongNames>() as MockTypeFn);
    expectRefused(createMockDataFn<NeverMember>() as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn<TextWithNumber>() as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn<SetWithNumber>() as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn<MapWithNumber>() as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn<SlotWithNumber>() as MockTypeFn);
    expectRefused(createMockDataFn<SameTwice>() as MockTypeFn);
    expectRefused(createMockDataFn<HoldsThreeOfTwo>() as MockTypeFn);
  });

  it('throws, a whole answer included (value)', () => {
    expectRefused(createMockDataFn(ruledKey) as MockTypeFn);
    expectRefused(createMockDataFn(ruledSlot) as MockTypeFn);
    expectRefused(createMockDataFn(longNames) as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn(textWithNumber) as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn(setWithNumber) as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn(mapWithNumber) as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn(slotWithNumber) as MockTypeFn);
    expectRefused(createMockDataFn(sameTwice) as MockTypeFn);
    expectRefused(createMockDataFn(holdsThreeOfTwo) as MockTypeFn);
  });

  it('a required `never` throws (value)', () => {
    const neverMember = {b: 'x'} as unknown as NeverMember;
    expectRefused(createMockDataFn(neverMember) as MockTypeFn);
  });

  it('marks what needs it: a member, a slot, every union arm', () => {
    expectRefused(createMockDataFn<{deep: {rows: RuledKey}}>() as MockTypeFn);
    expectRefused(createMockDataFn<[string, RuledKey]>() as MockTypeFn);
    // @mion-downgrade-error format-invalid-params
    expectRefused(createMockDataFn<RuledKey | TextWithNumber>() as MockTypeFn);
    expectRefused(createMockDataFn<TF.FormattedArray<RuledKey[], {minItems: 1}>>() as MockTypeFn);
  });

  it('marks what needs it (value)', () => {
    const deep = {deep: {rows: ruledKey}} as Deep;
    expectRefused(createMockDataFn(deep) as MockTypeFn);
  });

  it('marks nothing that can do without it, and keeps its seeded values', () => {
    const maybeRows = {id: 1} as MaybeRows;
    const orText = 'x' as OrText;
    const absent = {mock: {seed: 3, optionalProbability: 0}};
    for (const withOptional of [createMockDataFn<MaybeRows>(), createMockDataFn(maybeRows)]) {
      expect(withOptional(absent).rows).toBe(undefined);
      expect(withOptional(absent).id).toBe(createMockDataFn<{id: number}>()({mock: {seed: 3}}).id);
    }
    expect(createMockDataFn<RuledKey[]>()({mock: {seed: 1, arrayLength: 0}})).toEqual([]);
    for (const other of [createMockDataFn<OrText>(), createMockDataFn(orText)]) {
      for (let seed = 1; seed < 20; seed++) expect(typeof other({mock: {seed}})).toBe('string');
    }
  });

  it('a name inside it cannot be answered either', () => {
    const maybeRows = {id: 1} as MaybeRows;
    const answer = () => [1, 2, 1] as unknown as ThreeOfTwo;
    for (const mock of [createMockDataFn<MaybeRows>(), createMockDataFn(maybeRows)]) {
      expect(() => mock({values: {rows: answer}})).toThrow(NO_VALUE);
      expect(mock({values: {id: () => 7}, mock: {optionalProbability: 0}}).id).toBe(7);
    }
  });

  it('a type that another rule still allows takes a whole answer', () => {
    const record = {a: 1} as unknown as NeverRecord;
    const slot = [undefined] as unknown as MaybeSlot;
    for (const mock of [createMockDataFn<NeverRecord>(), createMockDataFn(record)]) {
      expect(Object.keys(mock({values: () => record}))).toEqual(['a']);
    }
    for (const mock of [createMockDataFn<MaybeSlot>(), createMockDataFn(slot)]) {
      expect(mock({values: () => slot}).length).toBe(1);
    }
  });

  it("a validator of the user's own decides for the types that hold its type too", () => {
    const holder = {own: {a: 'x', own: textWithNumber}, id: 4} as HoldsOwnRule;
    // @mion-downgrade-error format-invalid-params
    for (const mock of [createMockDataFn<HoldsOwnRule>(), createMockDataFn(holder)]) {
      expect(mock({values: () => holder}).own.a).toBe('x');
      expect(mock({values: {own: () => holder.own}}).own.a).toBe('x');
    }
  });

  it('a type held only by its own loop takes a whole answer: an object may hold itself', () => {
    class Loop implements MockEndless {
      next: MockEndless = this;
      id = 5;
    }
    const endless: MockEndless = new Loop();
    expect(createMockDataFn<MockEndless>()({values: () => endless}).id).toBe(5);
  });
});
