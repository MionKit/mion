import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid, expectSeedsInvalid, seedsWhere} from '../../util/mockSeeds.ts';

describe('a static member is not part of an instance', () => {
  class MockStaticSameName {
    static n = 1;
    n = 'x';
  }
  class MockStaticOther {
    static count = 1;
    a = 'x';
  }

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<MockStaticSameName>(), (value) => typeof (value as {n: unknown}).n === 'string');
    expectSeedsValid(createMockDataFn<MockStaticOther>(), (value) => !('count' in (value as object)));
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.classType(MockStaticSameName);
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema));
  });

  it('invalid mocks are refused', () => {
    expectSeedsInvalid(createMockDataFn<MockStaticSameName>(), createValidateFn<MockStaticSameName>());
  });
});

describe('a declared property wins over an index key', () => {
  type NamedKey = {key0: 'lit'; [k: string]: string};
  type NamedIndex = {0: 'x'; [n: number]: string};
  type OptionalKey = {key0?: 'lit'; [k: string]: string | undefined};
  type ToppedUp = TF.FormattedObject<NamedKey, {minProperties: 3}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<NamedKey>(), createValidateFn<NamedKey>());
    expectSeedsValid(createMockDataFn<NamedIndex>(), createValidateFn<NamedIndex>());
    expectSeedsValid(createMockDataFn<OptionalKey>(), createValidateFn<OptionalKey>());
    expectSeedsValid(createMockDataFn<ToppedUp>(), createValidateFn<ToppedUp>(), {maxRandomItemsLength: 3});
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.intersection(RT.object({key0: RT.literal('lit')}), RT.record(TF.string()));
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema));
  });

  it('invalid mocks are refused', () => {
    expectSeedsInvalid(createMockDataFn<NamedKey>(), createValidateFn<NamedKey>());
  });
});

describe('optionalPropertyProbability counts only its own entries', () => {
  type NamedToString = {toString?: string; n: number};
  const optionalPropertyProbability = {other: 1};

  it('an inherited name falls back to optionalProbability', () => {
    const mock = createMockDataFn<NamedToString>();
    const absent = (value: unknown): boolean => (value as Record<string, unknown>).toString === undefined;
    expectSeedsValid(mock, absent, {optionalPropertyProbability, optionalProbability: 0});
    expectSeedsValid(mock, (value) => !absent(value), {optionalPropertyProbability: {toString: 1} as never});
    const schema = createMockDataFn(RT.object({toString: RT.optional(TF.string()), n: TF.number()}));
    expectSeedsValid(schema, absent, {optionalPropertyProbability, optionalProbability: 0});
  });
});

const mockKeyTag: unique symbol = Symbol('mockKeyTag');
describe('a property named by a symbol is left out', () => {
  type Tagged = {[mockKeyTag]: string; a: number};

  it('static createMockDataFn<T>()', () => {
    const mock = createMockDataFn<Tagged>();
    expectSeedsValid(mock, (value) => JSON.stringify(Reflect.ownKeys(value as object)) === '["a"]');
    expectSeedsInvalid(mock, createValidateFn<Tagged>());
  });

  it('a method named by one is left out under nonDataTypes too', () => {
    type TaggedMethod = {[mockKeyTag](): void; run(): void};
    const mock = createMockDataFn<TaggedMethod>();
    expectSeedsValid(mock, (value) => JSON.stringify(Reflect.ownKeys(value as object)) === '["run"]', {nonDataTypes: true});
  });

  it('keeps its draws, so the next member does not move', () => {
    const tagged = createMockDataFn<Tagged>();
    const plain = createMockDataFn<{tag: string; a: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(tagged({mock: {seed}}).a).toBe(plain({mock: {seed}}).a);
  });
});

describe('a property named __proto__ leaves the prototype alone', () => {
  type ProtoNamed = {['__proto__']: {x: number}; a: number};
  const isPlain = (value: unknown): boolean =>
    Object.getPrototypeOf(value) === Object.prototype && !Object.prototype.hasOwnProperty.call(value, '__proto__');

  it('static createMockDataFn<T>()', () => {
    const mock = createMockDataFn<ProtoNamed>();
    expectSeedsValid(mock, isPlain);
    expectSeedsValid(mock, createValidateFn<ProtoNamed>());
  });

  it('keeps its draws, so the next member does not move', () => {
    const proto = createMockDataFn<ProtoNamed>();
    const plain = createMockDataFn<{p: {x: number}; a: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(proto({mock: {seed}}).a).toBe(plain({mock: {seed}}).a);
  });

  it('invalid mocks leave it alone too', () => {
    const mock = createMockDataFn<ProtoNamed>();
    expectSeedsInvalid(mock, createValidateFn<ProtoNamed>());
    expect(seedsWhere(mock, (value) => typeof value === 'object' && !isPlain(value), {invalid: true})).toEqual([]);
  });
});

describe('an absent non-enumerable member leaves no key', () => {
  class MockOwnError extends Error {}
  interface MockTaggedMember {
    id: string;
    /** @nonEnumerable */
    secret?: string;
  }
  type NamedToString = {n: number; toString?: string};

  it('the stack and cause of an Error', () => {
    const mock = createMockDataFn<MockOwnError>();
    expectSeedsValid(mock, createValidateFn<MockOwnError>());
    expect(Object.keys(mock({mock: {seed: 1, optionalProbability: 0}}))).toEqual(['name', 'message']);
    const schema = createMockDataFn(RT.classType(MockOwnError));
    expect(Object.keys(schema({mock: {seed: 1, optionalProbability: 0}}))).toEqual(['name', 'message']);
  });

  it('a tagged member', () => {
    const keys = (value: unknown): string => Object.keys(value as object).join();
    expectSeedsValid(createMockDataFn<MockTaggedMember>(), (value) => keys(value) === 'id', {optionalProbability: 0});
  });

  it('keeps its draws, so the next member does not move', () => {
    interface MockTaggedFirst {
      /** @nonEnumerable */
      secret?: string;
      z: number;
    }
    const tagged = createMockDataFn<MockTaggedFirst>();
    const plain = createMockDataFn<{secret?: string; z: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(tagged({mock: {seed}}).z).toBe(plain({mock: {seed}}).z);
  });

  it('an absent toString stays valid', () => {
    expectSeedsValid(createMockDataFn<NamedToString>(), createValidateFn<NamedToString>());
  });
});

describe('a renamed key never lands on a declared name', () => {
  type Renamed = TF.FormattedObject<
    {b?: number; [k: string]: string | number | undefined},
    {maxProperties: 1; propertyNames: 'b' | 'c'}
  >;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Renamed>(), createValidateFn<Renamed>());
  });
});

describe('a record reaches its minimum size at any depth', () => {
  type Sized = TF.FormattedObject<Record<string, number>, {minProperties: 5}>;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<Sized[][]>(), createValidateFn<Sized[][]>(), {maxRandomItemsLength: 20});
    expectSeedsValid(createMockDataFn<Sized>(), createValidateFn<Sized>(), {maxRandomItemsLength: 3});
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.record(TF.number(), {minProperties: 5});
    expectSeedsValid(createMockDataFn(schema), createValidateFn(schema), {maxRandomItemsLength: 3});
  });

  // Raised at every level, 5 keys each hold 5 more: such a mock never ended.
  it('a record inside itself keeps the shrunk size', () => {
    type Json = string | TF.FormattedObject<{[key: string]: Json}, {minProperties: 5}>;
    expectSeedsValid(createMockDataFn<Json>(), createValidateFn<Json>());
  });

  it('a slot bag without maxRandomItemsLength still fills a record', () => {
    const mock = createMockDataFn<[Record<string, number>]>();
    expect(Object.keys(mock({mock: {seed: 1, tupleOptions: [{}]} as never})[0]).length).toBeGreaterThan(0);
  });

  it('the values of a topped up record keep the size limit', () => {
    type Nested = TF.FormattedObject<Record<string, string[]>, {minProperties: 5}>;
    const longest = (value: unknown): number =>
      Math.max(...Object.values(value as Record<string, string[]>).map((list) => list.length));
    expectSeedsValid(createMockDataFn<Nested>(), (value) => longest(value) <= 3, {maxRandomItemsLength: 3});
  });
});
