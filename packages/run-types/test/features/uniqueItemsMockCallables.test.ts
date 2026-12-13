import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

describe('mock: uniqueItems over non-data compares by reference', () => {
  type UniqueCallbacks = TF.FormattedArray<(() => void)[], {uniqueItems: true; minItems: 3}>;
  const callbacks: UniqueCallbacks = [() => {}, () => {}, () => {}];

  it('fresh functions with the same source are distinct entries (static and reflection)', () => {
    for (const mock of [
      createMockDataFn<UniqueCallbacks>(undefined, {mock: {nonDataTypes: true}}),
      createMockDataFn(callbacks, {mock: {nonDataTypes: true}}),
    ]) {
      const drawn = mock() as unknown[];
      expect(drawn.length).toBeGreaterThanOrEqual(3);
      expect(new Set(drawn).size).toBe(drawn.length);
    }
  });
});
