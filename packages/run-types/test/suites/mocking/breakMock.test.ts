// `breakMock` alone; mockInvalid.test.ts covers the `invalid` option itself.
import {afterEach, describe, expect, it} from 'vitest';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {breakMock, MAX_BREAK_TRIES, pickPlace, wrongKind} from '../../../src/mocking/breakMock.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {clearClassSerializers} from '../../../src/runtypes/classSerializerRegistry.ts';

const SEEDS = 200;
const NO_INVALID = 'Cannot make an invalid mock: every value tried is valid for this type';
/** The lists and objects of one value, tried as the whole value. **/
const LAST_TRIES = 7;

/** The first value tried comes back. **/
const refusesAll = (): boolean => false;
const acceptsAll = (): boolean => true;

function broken(mock: unknown, leafProbability: number, accepts: (value: unknown) => boolean = refusesAll): unknown[] {
  const results: unknown[] = [];
  for (let seed = 1; seed <= SEEDS; seed++) results.push(breakMock(mock, accepts, leafProbability, new MockRandom(seed)));
  return results;
}

const kinds = (values: unknown[]): string[] => [...new Set(values.map((value) => JSON.stringify(value)))].sort();

describe('where a mock breaks', () => {
  // Uneven on purpose: 1, 3 and 9 places by depth.
  const paths: string[][] = [[]];
  const leaves: boolean[] = [false];
  for (const outer of ['a', 'b', 'c']) {
    paths.push([outer]);
    leaves.push(false);
    for (const inner of ['x', 'y', 'z']) {
      paths.push([outer, inner]);
      leaves.push(true);
    }
  }

  function depthShares(leafProbability: number): number[] {
    const random = new MockRandom(11);
    const counts = [0, 0, 0];
    const draws = 20000;
    for (let i = 0; i < draws; i++) counts[paths[pickPlace(paths, leaves, leafProbability, random)].length]++;
    return counts.map((count) => count / draws);
  }

  it('each depth has its weight, however many places it holds', () => {
    for (const probability of [0.1, 0.5, 0.85]) {
      const weights = [1 - probability, 0.5, probability];
      const total = 1.5;
      const shares = depthShares(probability);
      for (let depth = 0; depth < 3; depth++) expect(shares[depth]).toBeCloseTo(weights[depth] / total, 1);
    }
  });

  it('places of one depth are as likely', () => {
    const random = new MockRandom(5);
    const counts = paths.map(() => 0);
    for (let i = 0; i < 20000; i++) counts[pickPlace(paths, leaves, 1, random)]++;
    for (let i = 0; i < paths.length; i++) {
      if (leaves[i]) expect(counts[i] / 20000).toBeCloseTo(1 / 9, 1);
      else expect(counts[i]).toBe(0);
    }
  });

  it('0 replaces the whole value, 1 a leaf', () => {
    const mock = {name: 'Ada', home: {city: 'Rome'}, tags: ['x']};
    expect(kinds(broken(mock, 0))).toEqual(['"not-an-object"']);
    expect(kinds(broken(mock, 1))).toEqual(
      kinds([
        {...mock, name: 123},
        {...mock, home: {city: 123}},
        {...mock, tags: [123]},
      ])
    );
  });

  it('an empty list or object is no leaf', () => {
    expect(kinds(broken({list: [], n: 1}, 1))).toEqual(['{"list":[],"n":"not-a-number"}']);
  });

  it('never changes the mock', () => {
    const mock = {home: {city: 'Rome', tags: ['x', 'y']}, list: [{n: 1}]};
    const before = JSON.stringify(mock);
    for (const probability of [0, 0.5, 1]) for (const result of broken(mock, probability)) expect(result).not.toBe(mock);
    expect(JSON.stringify(mock)).toBe(before);
  });

  it('the rest of the mock stays the same value', () => {
    const mock = {when: new Date(0), nested: {n: 1}};
    const wrong = {when: mock.when, nested: {n: 'not-a-number'}};
    // Loose types: a native program refuses to read a wrong value as its own type.
    const results = (broken(mock, 1) as {when: unknown; nested: unknown}[]).filter(({when}) => when === mock.when);
    expect(results.length).toBeGreaterThan(0);
    for (const result of results) expect(result).toEqual(wrong);
  });
});

describe('what is replaced whole', () => {
  class BreakMockMoney {
    amount = 1;
  }
  afterEach(() => clearClassSerializers());

  it('native values', () => {
    const values: unknown[] = [new Date(0), new Map([['a', 1]]), new Set([1]), new Uint8Array(2), new ArrayBuffer(2), /a/];
    for (const value of [...values, Promise.resolve(1)]) {
      expect(kinds(broken({value}, 1))).toEqual(['{"value":"not-an-object"}']);
    }
  });

  it('an instance of a registered class', () => {
    registerClassSerializer(BreakMockMoney);
    expect(kinds(broken({price: new BreakMockMoney()}, 1))).toEqual(['{"price":"not-an-object"}']);
  });

  it('an object that holds itself is not opened again', () => {
    interface Loop {
      name: string;
      self?: Loop;
    }
    const loop: Loop = {name: 'a'};
    loop.self = loop;
    for (const {name, self} of broken(loop, 1) as {name: unknown; self: unknown}[]) {
      if (name === 'a') expect(self).toBe('not-an-object');
      else expect(self).toBe(loop);
    }
  });
});

describe('which wrong value', () => {
  it('one of another kind first', () => {
    const wrong = ['a', 1, 2n, true, null, undefined, [], {}, Symbol('s')].map(wrongKind);
    expect(wrong).toEqual([
      123,
      ...Array(2).fill('not-a-number'),
      'not-a-boolean',
      'not-null',
      123,
      'not-an-array',
      'not-an-object',
      123,
    ]);
  });

  it('the first one the validator refuses', () => {
    const takesText = (value: unknown): boolean => typeof value !== 'boolean';
    expect(kinds(broken('a', 1, takesText))).toEqual(['true']);
  });

  it('a card number changes its last digit half of the time', () => {
    const results = broken('4111 1111 1111 1111', 1);
    expect(kinds(results)).toEqual(['"4111 1111 1111 1112"', '123']);
    expect(results.filter((value) => value === 123).length / SEEDS).toBeCloseTo(0.5, 1);
    expect(kinds(broken('5555555555554449', 1))).toEqual(['"5555555555554440"', '123']);
  });

  it('a text that is no card number is only replaced', () => {
    for (const text of ['411', '4111-1111-x111-1111', '------------', '']) expect(kinds(broken(text, 1))).toEqual(['123']);
  });
});

describe('when the validator accepts what is tried', () => {
  it('another place is tried', () => {
    const mock = {free: 'x', n: 1};
    const numberOnly = (value: unknown): boolean =>
      typeof value === 'object' && value !== null && typeof (value as typeof mock).n === 'number';
    for (const probability of [0.5, 1]) {
      for (const result of broken(mock, probability, numberOnly)) expect(numberOnly(result)).toBe(false);
    }
  });

  it('it throws when nothing is refused', () => {
    const mock = {free: 'x', list: [1, 2]};
    for (const probability of [0, 0.5, 1]) expect(() => broken(mock, probability, acceptsAll)).toThrow(NO_INVALID);
  });

  it('last come a list and an object that hold one value', () => {
    const noTextIn = (value: unknown): boolean => !JSON.stringify(value).includes('"x"');
    for (const mock of ['a', 1, null, []]) {
      for (const probability of [0, 0.5, 1]) expect(kinds(broken(mock, probability, noTextIn))).toEqual(['["x"]']);
    }
    const noKey = (value: unknown): boolean => typeof value !== 'object' || value === null || !('key' in value);
    expect(kinds(broken(1, 1, noKey))).toEqual(['{"key":0}']);
  });

  it('a validator that throws refuses', () => {
    const throws = (value: unknown): boolean => (value as {n: number}).n.toFixed() === '1';
    expect(kinds(broken({n: 1}, 1, throws))).toEqual(['{"n":"not-a-number"}']);
    expect(kinds(broken({n: 1}, 0, throws))).toEqual(['"not-an-object"']);
  });

  it('a place inside is tried when the whole value accepts everything', () => {
    const listOfText = (value: unknown): boolean => !Array.isArray(value) || value.every((item) => typeof item === 'string');
    for (const probability of [0, 0.5, 1]) {
      for (const result of broken(['x', 'y'], probability, listOfText)) expect(listOfText(result)).toBe(false);
    }
  });

  it('a long list that accepts everything does not hide the one place that does not', () => {
    const mock = {id: 1, tags: Array.from({length: 60}, () => 'x')};
    const isTagged = (value: unknown): boolean =>
      typeof value === 'object' && value !== null && typeof (value as typeof mock).id === 'number';
    const wrong = {...mock, id: 'not-a-number'};
    for (const result of broken(mock, 1, isTagged)) expect(result).toEqual(wrong);
  });

  it('past the limit of tries the whole value is tried a last time', () => {
    const mock = Array.from({length: 1000}, (_, index) => index);
    // Seven wrong values for each number.
    const triesInside = Math.ceil(MAX_BREAK_TRIES / 7) * 7;
    let calls = 0;
    const listsOnly = (value: unknown): boolean => (calls++, Array.isArray(value));
    expect(breakMock(mock, listsOnly, 1, new MockRandom(1))).toBe('not-an-array');
    expect(calls).toBe(triesInside + 1);
    calls = 0;
    expect(() => breakMock(mock, () => (calls++, true), 1, new MockRandom(1))).toThrow(NO_INVALID);
    expect(calls).toBe(triesInside + 7 + LAST_TRIES);
    // Tried first, the whole value is not tried again.
    calls = 0;
    expect(() => breakMock(mock, () => (calls++, true), 0, new MockRandom(1))).toThrow(NO_INVALID);
    expect(calls).toBe(triesInside + LAST_TRIES);
  });
});
