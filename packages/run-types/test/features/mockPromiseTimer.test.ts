// A promise mock settles on a timer, where an inner throw would escape uncaught. JS only: natively, a mock of
// `never` never returns, and a mock holds no `Promise` member.

import {describe, expect, it} from 'vitest';
import * as RT from '@mionjs/run-types/builders';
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

describe('a promise of its own type ends', () => {
  interface MockPromiseLoop {
    p: Promise<MockPromiseLoop>;
    n: number;
  }

  const levelsOf = async (promiseTimeOut: number): Promise<number> => {
    const mock = createMockDataFn<MockPromiseLoop>();
    let current: MockPromiseLoop | undefined = mock({mock: {seed: 1, maxMockRecursion: 4, promiseTimeOut}}) as unknown as
      | MockPromiseLoop
      | undefined;
    let levels = 0;
    while (current && levels < 50) {
      current = await current.p;
      levels++;
    }
    return levels;
  };

  it('stops at maxMockRecursion, delayed or not', async () => {
    expect(await levelsOf(1)).toBe(4);
    expect(await levelsOf(0)).toBe(4);
  });

  it('value-first createMockDataFn(schema)', async () => {
    const schema = RT.circular(RT.object({p: RT.promise(RT.self())}));
    const first = createMockDataFn(schema)({mock: {seed: 1, maxMockRecursion: 1}}) as unknown as {p: Promise<unknown>};
    expect(await first.p).toBeUndefined();
  });

  // Fixed values: the depth of the lists around a promise must not reach the lists it resolves to.
  it('keeps the values of a promise that does not loop', async () => {
    const lists = createMockDataFn<Promise<number[][]>[]>()({
      mock: {seed: 11, promiseTimeOut: 1, maxRandomItemsLength: 30},
    }) as unknown as Promise<number[][]>[];
    const sizes: number[][] = [];
    for (const list of lists) sizes.push((await list).map((inner) => inner.length));
    expect(sizes).toEqual([
      [3, 3, 1],
      [0, 0, 3, 2, 0, 0, 3, 2, 2, 0],
    ]);
  });
});
