// A promise mock settles on a timer, where an inner throw would escape uncaught. JS only: natively, a mock of
// `never` never returns.

import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';

describe('mock soundness — a delayed promise mock rejects when its inner mock throws', () => {
  it('Promise<never> (static)', async () => {
    const mock = createMockDataFn<Promise<never>>();
    await expect(mock() as Promise<never>).rejects.toThrow('Cannot mock never type.');
  });
  it('Promise<never> (value)', async () => {
    const sample = new Promise<never>(() => {});
    const mock = createMockDataFn(sample);
    await expect(mock() as Promise<never>).rejects.toThrow('Cannot mock never type.');
  });
});
