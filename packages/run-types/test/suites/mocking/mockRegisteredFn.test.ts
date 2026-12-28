import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn, MockRandom, registerMockingFunction} from '@mionjs/run-types/mocking';
import type {MockCall} from '../../../src/mocking/mockTypes.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {userMocks} from '../../../src/mocking/mockRegistry.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';

describe('a registered mocking function that returns undefined', () => {
  it('leaves the value to the built-in mock of the format', () => {
    const uuid = createMockDataFn<TF.UUIDv4>();
    const range = createMockDataFn<TF.Number<{min: 5; max: 6}>>();
    const big = createMockDataFn<TF.BigInt<{min: 5n; max: 6n}>>();
    const schema = createMockDataFn(TF.number({min: 5, max: 6}));
    const mocked = (): unknown[] =>
      [uuid, range, big, schema].map((mock) => (mock as (options: unknown) => unknown)({mock: {seed: 1}}));
    const before = mocked();
    registerMockingFunction(RunTypeKind.string, () => undefined);
    registerMockingFunction(RunTypeKind.number, () => undefined);
    registerMockingFunction(RunTypeKind.bigint, () => undefined);
    expect(mocked()).toEqual(before);
  });

  it('a value it returns still wins', () => {
    registerMockingFunction(RunTypeKind.string, (annotation) => (annotation.name === 'uuid' ? 'mine' : undefined));
    expect(createMockDataFn<TF.UUIDv4>()({mock: {seed: 1}})).toBe('mine');
    registerMockingFunction(RunTypeKind.string, () => undefined);
  });

  // A generated mock makes the built-in draw itself, so an answer from the built-in here would draw twice.
  it('is not answered by the built-in one when a generated mock asks', () => {
    registerMockingFunction(RunTypeKind.string, () => undefined);
    createMockDataFn<TF.UUIDv4>();
    const random = new MockRandom(1);
    const call: MockCall = {r: random, o: {...defaultMockOptions, random}, d: defaultMockOptions, f: userMocks, itemLevel: 0};
    expect(userMocks.format!<string>(call, getRunTypeId<TF.UUIDv4>()!)).toBeUndefined();
    expect(random.float()).toBe(new MockRandom(1).float());
  });
});
