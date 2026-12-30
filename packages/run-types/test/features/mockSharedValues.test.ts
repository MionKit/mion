// The values a mock takes from a pool as they are.

import {expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

it('an object is the one in the pool', () => {
  const pooled = {a: 1};
  const mock = createMockDataFn<object>();
  for (let i = 0; i < 2; i++) expect(mock({mock: {objectList: [pooled]}})).toBe(pooled);
});
