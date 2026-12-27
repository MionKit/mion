import {describe, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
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
