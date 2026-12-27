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
    p: Promise<MockPromiseLoop | null>;
    n: number;
  }
  interface MockPromiseEndless {
    p: Promise<MockPromiseEndless>;
  }
  type MockPromiseArm = {p: Promise<MockPromiseArm>} | 'end';

  const levelsOf = async (promiseTimeOut: number, seed: number): Promise<number> => {
    let current: MockPromiseLoop | null = createMockDataFn<MockPromiseLoop>()({
      mock: {seed, maxMockRecursion: 4, promiseTimeOut},
    }) as unknown as MockPromiseLoop;
    let levels = 0;
    while (current && levels < 50) {
      current = await current.p;
      levels++;
    }
    return levels;
  };

  it('stops at maxMockRecursion, delayed or not', async () => {
    const delayed: number[] = [];
    const direct: number[] = [];
    for (let seed = 1; seed <= 40; seed++) {
      delayed.push(await levelsOf(1, seed));
      direct.push(await levelsOf(0, seed));
    }
    expect(Math.max(...delayed)).toBe(4);
    expect(Math.max(...direct)).toBe(4);
  });

  it('a promise no finite value fits throws in the caller, delayed or not', () => {
    const fromType = createMockDataFn<MockPromiseEndless>();
    const fromSchema = createMockDataFn(RT.circular(RT.object({p: RT.promise(RT.self())})));
    for (const promiseTimeOut of [0, 1]) {
      expect(() => fromType({mock: {seed: 1, promiseTimeOut}})).toThrow('maxMockRecursion (10) was reached');
      expect(() => fromSchema({mock: {seed: 1, promiseTimeOut, maxMockRecursion: 1}})).toThrow(
        'maxMockRecursion (1) was reached'
      );
    }
  });

  it('a promise set to reject never draws its value', async () => {
    const mock = createMockDataFn<MockPromiseEndless>();
    for (const promiseTimeOut of [0, 1]) {
      const {p} = mock({mock: {seed: 1, promiseTimeOut, promiseReject: 'no'}}) as unknown as MockPromiseEndless;
      await expect(p).rejects.toBe('no');
    }
  });

  it('a union above the promise takes the arm that ends', async () => {
    const mock = createMockDataFn<MockPromiseArm>();
    for (let seed = 1; seed <= 40; seed++) {
      let current = mock({mock: {seed, maxMockRecursion: 2}}) as unknown as MockPromiseArm;
      while (current !== 'end') current = await current.p;
    }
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
