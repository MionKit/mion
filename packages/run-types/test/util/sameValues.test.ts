import {describe, expect, it} from 'vitest';
import {SEEDED_NOW_MS} from '../../src/mocking/constants.mock.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {RecordingRandom, compareSides, staleAllowedDifferences, type MockSide} from './sameValues.ts';

const seeds = [1, 2, 3];

async function firstDifference(walker: MockSide, generated: MockSide): Promise<string | undefined> {
  return (await compareSides(walker, generated, {title: 'pair', seeds})).difference;
}

describe('checkSameValues finds', () => {
  it('two draws swapped', async () => {
    const difference = await firstDifference(
      (random) => ({a: random.int(), b: random.boolean()}),
      (random) => {
        const b = random.boolean();
        return {a: random.int(), b};
      }
    );
    expect(difference).toMatch(/^seed 1, call 1, at \$\.a: walker \d+, generated \d+$/);
  });

  it('an extra draw behind an equal value', async () => {
    const difference = await firstDifference(
      () => 'same',
      (random) => (random.float(), 'same')
    );
    expect(difference).toMatch(/^seed 1, call 1, draw 1: walker none, generated 0\.\d+ \(values equal\)$/);
  });

  it('a value that differs from the third call on', async () => {
    let calls = 0;
    const difference = await firstDifference(
      () => 1,
      () => (++calls > 2 ? 2 : 1)
    );
    expect(difference).toBe('seed 1, call 3, at $: walker 1, generated 2');
  });

  it('keys in another order', async () => {
    const difference = await firstDifference(
      () => ({a: 1, b: 2}),
      () => ({b: 2, a: 1})
    );
    expect(difference).toBe('seed 1, call 1, at $: walker keys ["a", "b"], generated keys ["b", "a"]');
  });

  it('keys whose names read the same together', async () => {
    const joined = await firstDifference(
      () => ({'a, b': 1}),
      () => ({a: 1, b: 1})
    );
    expect(joined).toBe('seed 1, call 1, at $: walker keys ["a, b"], generated keys ["a", "b"]');
    const symbol = await firstDifference(
      () => ({[Symbol('a')]: 1}),
      () => ({'Symbol(a)': 1})
    );
    expect(symbol).toBe('seed 1, call 1, at $: walker keys [Symbol(a)], generated keys ["Symbol(a)"]');
  });

  it('-0 against 0, but not NaN against NaN', async () => {
    const zero = await firstDifference(
      () => -0,
      () => 0
    );
    expect(zero).toBe('seed 1, call 1, at $: walker -0, generated 0');
    const nan = await firstDifference(
      () => NaN,
      () => NaN
    );
    expect(nan).toBeUndefined();
  });

  it('a missing key against an undefined one, and a hole against undefined', async () => {
    const key = await firstDifference(
      () => ({}),
      () => ({a: undefined})
    );
    expect(key).toBe('seed 1, call 1, at $: walker keys [], generated keys ["a"]');
    const hole = await firstDifference(
      () => new Array(1),
      () => [undefined]
    );
    expect(hole).toBe('seed 1, call 1, at $: walker keys ["length"], generated keys ["0", "length"]');
  });

  it('another message, and a throw against a value', async () => {
    const fail = (message: string) => () => {
      throw new Error(message);
    };
    expect(await firstDifference(fail('one'), fail('one'))).toBeUndefined();
    expect(await firstDifference(fail('one'), fail('two'))).toBe(
      'seed 1, call 1, at $: walker throw "one", generated throw "two"'
    );
    expect(await firstDifference(fail('one'), () => 'one')).toBe('seed 1, call 1, at $: walker throw "one", generated "one"');
  });

  it('symbols, dates, collections and classes', async () => {
    class SameValuesPoint {
      x = 1;
    }
    const pairs: [unknown, unknown, string | undefined][] = [
      [Symbol('a'), Symbol('a'), undefined],
      [Symbol('a'), Symbol('b'), 'at $: walker Symbol(a), generated Symbol(b)'],
      [new Date(1), new Date(1), undefined],
      [new Date(1), new Date(2), 'at $: walker Date 1, generated Date 2'],
      [new Map([['a', 1]]), new Map([['a', 2]]), 'at $<entries>.1: walker 1, generated 2'],
      [new Set([1, 2]), new Set([2, 1]), 'at $<entries>.0: walker 1, generated 2'],
      [new SameValuesPoint(), {x: 1}, 'at $: walker SameValuesPoint {x}, generated Object {x}'],
      [1n, 1, 'at $: walker 1n, generated 1'],
    ];
    for (const [walker, generated, want] of pairs) {
      const difference = await firstDifference(
        () => walker,
        () => generated
      );
      expect(difference).toBe(want && `seed 1, call 1, ${want}`);
    }
  });

  it('other shared references, and equal cycles are equal', async () => {
    const shared = {a: 1};
    const difference = await firstDifference(
      () => [shared, shared],
      () => [{a: 1}, {a: 1}]
    );
    expect(difference).toBe('seed 1, call 1, at $.1: walker and generated share references differently');
    const cycle = () => {
      const node: Record<string, unknown> = {};
      node.self = node;
      return node;
    };
    expect(await firstDifference(cycle, cycle)).toBeUndefined();
  });

  it('a value it cannot compare', async () => {
    const regexps = await firstDifference(
      () => /a/,
      () => /a/
    );
    expect(regexps).toBe('seed 1, call 1, at $: cannot compare two [object RegExp]');
    const functions = await firstDifference(
      () => () => 1,
      () => () => 1
    );
    expect(functions).toBe('seed 1, call 1, at $: cannot compare two functions');
  });

  it('two functions that take and answer nothing are the same value', async () => {
    const empty = () => () => undefined;
    expect(await firstDifference(empty, empty)).toBeUndefined();
    const withParameter = await firstDifference(empty, () => (_given: unknown) => undefined);
    expect(withParameter).toBe('seed 1, call 1, at $: cannot compare two functions');
  });
});

describe('checkSameValues reports', () => {
  it('one line, with the draws', async () => {
    const report = await compareSides(
      (random) => random.boolean(),
      (random) => random.boolean(),
      {title: 'flag', seeds, calls: 4}
    );
    expect(report).toEqual({
      title: 'flag',
      generated: true,
      seeds: 3,
      calls: 4,
      draws: 12,
      throws: 0,
      pastLimit: 0,
      line: 'same  flag: 3 seeds x 4 calls, 12 draws',
    });
  });

  it('an allowed difference as the same, and one that matches nothing as stale', async () => {
    const used = {about: 'pair', reason: 'test', matches: (title: string) => title === 'pair'};
    const stale = {about: 'other', reason: 'test', matches: (title: string) => title === 'other'};
    const allowed = [used, stale];
    const report = await compareSides(
      () => 1,
      () => 2,
      {title: 'pair', seeds},
      allowed
    );
    expect(report.difference).toBeUndefined();
    expect(staleAllowedDifferences(allowed)).toEqual([stale]);
  });

  it('draws of a source that stays seeded', () => {
    const recording = new RecordingRandom(7);
    const plain = new MockRandom(7);
    expect(recording.isSeeded).toBe(true);
    expect(recording.now()).toBe(SEEDED_NOW_MS);
    expect([recording.int(), recording.uuidV7(), recording.date()]).toEqual([plain.int(), plain.uuidV7(), plain.date()]);
    expect(recording.log.length).toBeGreaterThan(2);
  });
});
