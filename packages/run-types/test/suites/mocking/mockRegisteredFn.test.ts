import {describe, expect, it} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';

describe('a registered mocking function that returns undefined', () => {
  it('leaves the value to the built-in mock of the format', () => {
    const uuid = createMockDataFn<TF.UUIDv4>();
    const range = createMockDataFn<TF.Number<{min: 5; max: 6}>>();
    const big = createMockDataFn<TF.BigInt<{min: 5n; max: 6n}>>();
    const before = [uuid({mock: {seed: 1}}), range({mock: {seed: 1}}), big({mock: {seed: 1}})];
    registerMockingFunction(RunTypeKind.string, () => undefined);
    registerMockingFunction(RunTypeKind.number, () => undefined);
    registerMockingFunction(RunTypeKind.bigint, () => undefined);
    expect([uuid({mock: {seed: 1}}), range({mock: {seed: 1}}), big({mock: {seed: 1}})]).toEqual(before);
  });

  it('a value it returns still wins', () => {
    registerMockingFunction(RunTypeKind.string, (annotation) => (annotation.name === 'uuid' ? 'mine' : undefined));
    expect(createMockDataFn<TF.UUIDv4>()({mock: {seed: 1}})).toBe('mine');
    registerMockingFunction(RunTypeKind.string, () => undefined);
  });
});
