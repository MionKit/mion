import {describe, expect, it} from 'vitest';
import {SEEDED_NOW_MS} from '../../src/mocking/constants.mock.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import type {MockSide} from './exactText.ts';
import {RecordingRandom, compareSides, staleAllowedDifferences} from './sameValues.ts';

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

  it('Temporal values, URLs, RegExps, errors and bytes', async () => {
    const pairs: [unknown, unknown, string | undefined][] = [
      [Temporal.PlainDate.from('2020-01-02'), Temporal.PlainDate.from('2020-01-02'), undefined],
      [
        Temporal.PlainDate.from('2020-01-02'),
        Temporal.PlainDate.from('2020-01-03'),
        'at $: walker PlainDate 2020-01-02, generated PlainDate 2020-01-03',
      ],
      [
        Temporal.PlainYearMonth.from('2020-01'),
        Temporal.PlainMonthDay.from('01-02'),
        'at $: walker PlainYearMonth 2020-01, generated PlainMonthDay 01-02',
      ],
      [new URL('https://a.b/c'), new URL('https://a.b/c'), undefined],
      [new URL('https://a.b/c'), new URL('https://a.b/d'), 'at $: walker URL https://a.b/c, generated URL https://a.b/d'],
      [/a/g, /a/g, undefined],
      [/a/g, /a/i, 'at $: walker RegExp /a/g, generated RegExp /a/i'],
      [new Error('a'), new Error('a'), undefined],
      [new Error('a'), new Error('b'), 'at $: walker Error a, generated Error b'],
      [new Uint8Array([1, 2]), new Uint8Array([1, 2]), undefined],
      [new Uint8Array([1, 2]), new Uint8Array([1, 3]), 'at $: walker Uint8Array 1, 2, generated Uint8Array 1, 3'],
      [new Uint8Array(1), new Int8Array(1), 'at $: walker Uint8Array 0, generated Int8Array 0'],
      [new DataView(new ArrayBuffer(1)), new DataView(new ArrayBuffer(2)), 'at $: walker DataView 0, generated DataView 0, 0'],
      [new ArrayBuffer(1), new ArrayBuffer(1), undefined],
      [new ArrayBuffer(1), new SharedArrayBuffer(1), 'at $: walker ArrayBuffer 0, generated SharedArrayBuffer 0'],
      [new SharedArrayBuffer(1), new SharedArrayBuffer(2), 'at $: walker SharedArrayBuffer 0, generated SharedArrayBuffer 0, 0'],
    ];
    for (const [walker, generated, want] of pairs) {
      const difference = await firstDifference(
        () => walker,
        () => generated
      );
      expect(difference).toBe(want && `seed 1, call 1, ${want}`);
    }
  });

  it('what a promise ends with, and which one ends first', async () => {
    const resolves = (value: unknown) => () => Promise.resolve(value);
    expect(await firstDifference(resolves(1), resolves(1))).toBeUndefined();
    expect(await firstDifference(resolves(1), resolves(2))).toBe('seed 1, call 1, at $<settled>: walker 1, generated 2');
    expect(await firstDifference(resolves(1), () => Promise.reject(1))).toBe(
      'seed 1, call 1, at $: walker resolves to 1, generated rejects with 1'
    );
    const nested = (value: unknown) => () => ({a: Promise.resolve([Promise.reject(new Error(String(value)))])});
    expect(await firstDifference(nested(1), nested(1))).toBeUndefined();
    expect(await firstDifference(nested(1), nested(2))).toBe(
      'seed 1, call 1, at $.a<settled>.0<settled>: walker Error 1, generated Error 2'
    );
    const after = (delay: number) => new Promise<number>((resolve) => setTimeout(() => resolve(1), delay));
    const order = await firstDifference(
      () => [after(1), after(8)],
      () => [after(8), after(1)]
    );
    expect(order).toBe('seed 1, call 1, at $.0: walker settles as number 1, generated as number 2');
  });

  it('no late draw of a promise beside one that rejected', async () => {
    const mock = (random: MockRandom) => {
      setTimeout(() => random.float(), 1);
      return Promise.reject(new Error('no'));
    };
    const report = await compareSides(mock, mock, {title: 'orphan', seeds, calls: 3});
    expect(report).toMatchObject({rejects: 9, draws: 9, line: expect.stringMatching(/^same/)});
  });

  it('a draw made after the call, in a timer', async () => {
    const late = (extra: number) => (random: MockRandom) =>
      new Promise((resolve) => setTimeout(() => (Array.from({length: extra}, () => random.float()), resolve(1)), 1));
    expect(await firstDifference(late(1), late(1))).toBeUndefined();
    expect(await firstDifference(late(1), late(2))).toMatch(/^seed 1, call 1, draw 2: walker none, generated 0\.\d+/);
  });

  it('instances that differ only behind a getter', async () => {
    class SameValuesHidden {
      #kept: number;
      constructor(kept: number) {
        this.#kept = kept;
      }
      get kept(): number {
        return this.#kept;
      }
    }
    const make = (kept: number) => () => new SameValuesHidden(kept);
    expect(await firstDifference(make(1), make(1))).toBeUndefined();
    expect(await firstDifference(make(1), make(2))).toBe('seed 1, call 1, at $.kept: walker 1, generated 2');
  });

  it('a value it cannot compare', async () => {
    const maps = await firstDifference(
      () => new WeakMap(),
      () => new WeakMap()
    );
    expect(maps).toBe('seed 1, call 1, at $: cannot compare two [object WeakMap]');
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
    const named = await firstDifference(empty, () => ({go: () => undefined}).go);
    expect(named).toBe('seed 1, call 1, at $: walker function "", generated "go"');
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
      rejects: 0,
      pastLimit: 0,
      line: 'same  flag: 3 seeds x 4 calls, 12 draws',
    });
  });

  it('a promise of a value that has no text form', async () => {
    const symbol = Symbol('same');
    const side: MockSide = () => Promise.resolve([symbol]);
    const report = await compareSides(side, side, {title: 'list of symbols', seeds});
    expect(report).toMatchObject({line: 'same  list of symbols: 3 seeds x 5 calls, 0 draws', pastLimit: 0});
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
