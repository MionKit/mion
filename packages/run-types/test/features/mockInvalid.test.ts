// JavaScript only: a native program throws instead of holding most wrong values.
import {afterEach, describe, expect, it} from 'vitest';
import {createValidateFn, overrideValidate} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockTypeFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {clearClassSerializers} from '../../src/runtypes/classSerializerRegistry.ts';
import {expectNoInvalid, expectSeedsInvalid, NO_INVALID, seedsWhere} from '../util/mockSeeds.ts';

interface Address {
  city: string;
  zip?: number;
}
interface User {
  name: string;
  age: number;
  home: Address;
  tags: string[];
}
type Tagged = {k: 'a'; v: string} | {k: 'b'; v: number};
type Loose = {v: string} | {v: number};
type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
interface Judged {
  code: string;
  score: number;
}
overrideValidate<Judged>((value): value is Judged => typeof (value as Judged).score.toFixed() === 'string');

class MockedMoney {
  amount = 0;
  currency = '';
  text(): string {
    return this.currency + this.amount;
  }
}
type Cell = string | number | boolean | null;
type Flat = Cell | Cell[] | Record<string, Cell>;
type Anything = string | number | boolean | null | string[] | Record<string, unknown>;
interface Bill {
  price: MockedMoney;
  paid: boolean;
}

const user: User = {name: 'Ada', age: 36, home: {city: 'London'}, tags: []};
const tagged = {k: 'a', v: 'x'} as Tagged;
const card = '4111111111111111' as TF.CreditCard;

afterEach(() => clearClassSerializers());

describe('an invalid mock fails its validator', () => {
  it('static: createMockDataFn<T>()', () => {
    expectSeedsInvalid(createMockDataFn<User>(), createValidateFn<User>());
    expectSeedsInvalid(createMockDataFn<Tagged>(), createValidateFn<Tagged>());
    expectSeedsInvalid(createMockDataFn<TF.CreditCard>(), createValidateFn<TF.CreditCard>());
  });

  it('value: createMockDataFn(value)', () => {
    expectSeedsInvalid(createMockDataFn(user), createValidateFn(user));
    expectSeedsInvalid(createMockDataFn(tagged), createValidateFn(tagged));
    expectSeedsInvalid(createMockDataFn(card), createValidateFn(card));
  });

  it('where a wrong value for one member is right for another', () => {
    expectSeedsInvalid(createMockDataFn<Loose>(), createValidateFn<Loose>());
    expectSeedsInvalid(createMockDataFn<{a: string; j: Json}>(), createValidateFn<{a: string; j: Json}>());
    expectSeedsInvalid(createMockDataFn<{id: number; tags: any[]}>(), createValidateFn<{id: number; tags: any[]}>());
    type Wide = string | number | boolean | object;
    expectSeedsInvalid(createMockDataFn<Wide>(), createValidateFn<Wide>());
  });

  it('with `values`', () => {
    const mock = createMockDataFn<User>(undefined, {values: {name: () => 'Ada'}});
    expectSeedsInvalid(mock, createValidateFn<User>());
  });

  it('with the validator the user wrote, also when it throws', () => {
    const isJudged = createValidateFn<Judged>();
    const mock = createMockDataFn<Judged>();
    for (let seed = 1; seed <= 200; seed++) {
      const value: unknown = mock({mock: {seed, invalid: true}});
      // Its `code` is never checked, so a wrong one is no invalid mock.
      expect(() => (isJudged(value) ? 'accepted' : 'refused')).toThrow(TypeError);
    }
  });
});

describe('what an invalid mock holds', () => {
  const wrongAt = <T>(mock: MockTypeFn<T>, invalidLeafProbability: number): unknown => {
    const value: unknown = mock({mock: {seed: 5, invalid: true, invalidLeafProbability}});
    return value;
  };

  it('1 breaks a leaf, also beside a long list that accepts everything', () => {
    const mock = createMockDataFn<{id: number; tags: any[]}>();
    for (let seed = 1; seed <= 50; seed++) {
      const value: unknown = mock({mock: {seed, arrayLength: 60, invalid: true, invalidLeafProbability: 1}});
      expect(value).toMatchObject({id: 'not-a-number'});
    }
  });

  it('a union that accepts every kind still breaks inside a list', () => {
    const isAnything = createValidateFn<Anything>();
    const mock = createMockDataFn<Anything>();
    for (const invalidLeafProbability of [0, 0.85, 1]) {
      for (let seed = 1; seed <= 100; seed++) {
        const value: unknown = mock({mock: {seed, arrayLength: 2}});
        if (!Array.isArray(value)) continue;
        const wrong: unknown = mock({mock: {seed, arrayLength: 2, invalid: true, invalidLeafProbability}});
        expect(isAnything(wrong), String(seed)).toBe(false);
      }
    }
  });

  it('the same seed gives the same one', () => {
    const mock = createMockDataFn<User>();
    for (const probability of [0, 0.5, 1]) expect(wrongAt(mock, probability)).toEqual(wrongAt(mock, probability));
  });

  it('a registered class is replaced whole', () => {
    registerClassSerializer(MockedMoney);
    const mock = createMockDataFn<Bill>();
    const opened = (value: unknown): boolean => {
      if (typeof value !== 'object') return false;
      const {price} = value as Bill;
      return !(price instanceof MockedMoney) && typeof price !== 'string';
    };
    expect(seedsWhere(mock, opened, {invalid: true})).toEqual([]);
    expect(seedsWhere(mock, (value) => (value as Bill).price instanceof MockedMoney, {invalid: true}).length).toBeGreaterThan(0);
  });

  it('a URL is replaced whole', () => {
    const mock = createMockDataFn<{home: URL}>();
    for (const seed of [1, 2, 3]) {
      const value: unknown = mock({mock: {seed, invalid: true, invalidLeafProbability: 1}});
      expect(value).toEqual({home: 'not-an-object'});
    }
  });

  it('a template or a literal joined to a format breaks one of both', () => {
    type ShortId = `id-${string}` & TF.String<{maxLength: 6}>;
    type Fixed = 'abc' & TF.String<{maxLength: 6}>;
    expectSeedsInvalid(createMockDataFn<ShortId>(), createValidateFn<ShortId>());
    expectSeedsInvalid(createMockDataFn<Fixed>(), createValidateFn<Fixed>());
  });

  it('a union of every kind of JSON is refused for what its list or object holds', () => {
    expectSeedsInvalid(createMockDataFn<Anything>(), createValidateFn<Anything>());
    expectSeedsInvalid(createMockDataFn<Flat>(), createValidateFn<Flat>());
    const value = 'x' as Anything;
    expectSeedsInvalid(createMockDataFn(value), createValidateFn(value));
  });
});

describe('a type that accepts everything has no invalid mock', () => {
  it('a type for any JSON, static: createMockDataFn<T>()', () => {
    expectNoInvalid(createMockDataFn<Json>());
  });

  it('a type for any JSON, value: createMockDataFn(value)', () => {
    const json = 'x' as Json;
    expectNoInvalid(createMockDataFn(json));
  });

  it('however the option is written', () => {
    // @mion-downgrade-error mock-invalid-accepts-all
    expect(createMockDataFn<any>(undefined, {mock: {invalid: true}})).toThrow(NO_INVALID);
    const invalid: boolean = Date.now() > 0;
    expect(createMockDataFn<unknown>(undefined, {mock: {invalid}})).toThrow(NO_INVALID);
    const free: unknown = 1;
    expect(createMockDataFn(free, {mock: {invalid: true}})).toThrow(NO_INVALID);
  });

  it('a list or a record of anything still has one', () => {
    expectSeedsInvalid(createMockDataFn<any[]>(), createValidateFn<any[]>(), {arrayLength: 0});
    expectSeedsInvalid(createMockDataFn<Record<string, unknown>>(), createValidateFn<Record<string, unknown>>());
    expectSeedsInvalid(createMockDataFn<{a?: any}>(), createValidateFn<{a?: any}>());
  });
});
