import {describe, it} from 'vitest';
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
