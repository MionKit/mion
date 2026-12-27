import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid, expectSeedsInvalid} from '../../util/mockSeeds.ts';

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

  it('keeps its draws, so the next member does not move', () => {
    const tagged = createMockDataFn<Tagged>();
    const plain = createMockDataFn<{tag: string; a: number}>();
    for (let seed = 1; seed <= 20; seed++) expect(tagged({mock: {seed}}).a).toBe(plain({mock: {seed}}).a);
  });
});
