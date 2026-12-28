// The values one type gives again, and the ones each mock makes anew. Parity cannot tell: it compares by content.

import {expect, it} from 'vitest';
import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {runTypeOf} from '../util/generatedMockCase.ts';

const mark: unique symbol = Symbol('mark');

/** Two mocks of one type. */
type Pair = (options?: Partial<MockOptions>) => [unknown, unknown];
const calls =
  (mock: (options: {mock: Partial<MockOptions>}) => unknown): Pair =>
  (options = {}) => [mock({mock: options}), mock({mock: options})];
const walks =
  (id: string): Pair =>
  (options = {}) =>
    [0, 1].map(() => mockRunType(runTypeOf(id), {mock: {...defaultMockOptions, ...options}}, [])) as [unknown, unknown];

it('an object is the one in the pool', () => {
  const pooled = {a: 1};
  for (const pair of [calls(createMockDataFn<object>()), walks(getRunTypeId<object>())]) {
    for (const drawn of pair({objectList: [pooled]})) expect(drawn).toBe(pooled);
  }
});

it('a function is a new one each time', () => {
  for (const pair of [calls(createMockDataFn<() => void>()), walks(getRunTypeId<() => void>())]) {
    const [first, second] = pair({nonDataTypes: true});
    expect(typeof first).toBe('function');
    expect(first).not.toBe(second);
  }
});

it('a unique symbol of a generated mock is one symbol', () => {
  const [first, second] = calls(createMockDataFn<typeof mark>())();
  expect((first as symbol).description).toBe('mark');
  expect(first).toBe(second);
});
