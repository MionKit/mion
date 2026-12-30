// The values one type gives again, and the ones each mock makes anew.

import {expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

const mark: unique symbol = Symbol('mark');

it('an object is the one in the pool', () => {
  const pooled = {a: 1};
  const mock = createMockDataFn<object>();
  for (let i = 0; i < 2; i++) expect(mock({mock: {objectList: [pooled]}})).toBe(pooled);
});

it('a function is a new one each time', () => {
  const mock = createMockDataFn<() => void>();
  const [first, second] = [0, 1].map(() => mock({mock: {nonDataTypes: true}}));
  expect(typeof first).toBe('function');
  expect(first).not.toBe(second);
});

it('a unique symbol is one symbol', () => {
  const mock = createMockDataFn<typeof mark>();
  const first: symbol = mock();
  expect(first.description).toBe('mark');
  expect(mock()).toBe(first);
});
