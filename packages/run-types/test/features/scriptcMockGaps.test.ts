// JavaScript mocks all of these. A native program cannot hold them: it leaves one out where it can, or throws naming the
// place and a way out that works.
import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {runsNatively} from '../util/runsNatively.ts';

interface GapTree {
  name: string;
  kids: Set<GapTree>;
}
interface GapTreeOptional {
  name: string;
  kids?: Set<GapTreeOptional>;
}
class GapHidden {
  id = 0;
  private secret = 'x';
  read(): string {
    return this.secret;
  }
}
interface GapHiddenHolder {
  byName: Map<string, GapHidden>;
}
export class GapOwn {
  x: number;
  constructor(x: number) {
    this.x = x;
  }
}
registerClassSerializer<GapOwn, string>(GapOwn, {
  serialize: (own) => String(own.x),
  deserialize: (text) => new GapOwn(Number(text)),
});
interface GapOwnHolder {
  own: GapOwn;
}
interface GapOptionals {
  byName?: Map<string, GapHidden>;
  own?: GapOwn;
  empty?: Set<undefined>;
  n: number;
}
type GapSets = TF.FormattedArray<Set<string | number>[], {contains: Set<string>}>;
type GapSet = TF.FormattedSet<Set<GapHidden>, {maxItems: 2}>;
type GapMap = TF.FormattedMap<Map<string, GapHidden>, {maxItems: 2}>;
type GapUnion = {empty: Set<undefined>} | {n: number};

/** What the mock is, or the text it throws. */
function answer(make: () => unknown): string {
  try {
    const value: unknown = make();
    return typeof value;
  } catch (error) {
    return error instanceof Error ? error.message : 'threw no Error';
  }
}

/** JavaScript gives the mock; the binary's text names the place, the reason and the way out. */
function expectGap(place: string, reason: string, wayOut: string, make: () => unknown): void {
  const got = answer(make);
  if (!runsNatively()) return expect(got).toBe('object');
  expect(got).toBe(`Cannot mock \`${place}\` in a native program, which cannot hold ${reason}. ${wayOut}`);
}
const OPTIONAL = 'Make the place that holds it optional, or run this mock on Node.';
const NODE = 'Run this mock on Node.';

describe('mocks that no native program can hold', () => {
  it('a collection it refuses throws', () => {
    const loop = 'a Map or Set in a type that holds itself';
    expectGap('GapTree.kids', loop, OPTIONAL, () => createMockDataFn<GapTree>()({mock: {seed: 1, maxMockRecursion: 2}}));
    const hidden = 'a Map or Set of a class with a private or protected member';
    expectGap('GapHiddenHolder.byName', hidden, OPTIONAL, () => createMockDataFn<GapHiddenHolder>()({mock: {seed: 1}}));
    const key = 'a Set item or Map key of undefined';
    expectGap('Set<undefined>', key, OPTIONAL, () => createMockDataFn<Set<undefined>>()({mock: {seed: 1}}));
    expectGap('Set<GapHidden>', hidden, OPTIONAL, () => createMockDataFn<GapSet>()({mock: {seed: 1}}));
    expectGap('Map<string, GapHidden>', hidden, OPTIONAL, () => createMockDataFn<GapMap>()({mock: {seed: 1}}));
    const turned = 'a Set or Map that a rule turns into one of another type';
    expectGap('GapSets', turned, NODE, () => createMockDataFn<GapSets>()({mock: {seed: 1}}));
  });

  it('a class with its own serialize throws', () => {
    const own = 'a class with its own `serialize`';
    expectGap('GapOwn', own, OPTIONAL, () => createMockDataFn<GapOwn>()({mock: {seed: 1}}));
    expectGap('GapOwnHolder.own', own, OPTIONAL, () => createMockDataFn<GapOwnHolder>()({mock: {seed: 1}}));
  });

  it('an optional place and a union leave it out', () => {
    const tree = createMockDataFn<GapTreeOptional>();
    const either = createMockDataFn<GapUnion>();
    const all = createMockDataFn<GapOptionals>();
    for (let seed = 1; seed <= 10; seed++) {
      expect(typeof tree({mock: {seed, maxMockRecursion: 2}}).name).toBe('string');
      expect(typeof all({mock: {seed, optionalProbability: 1}}).n).toBe('number');
      expect(typeof either({mock: {seed}})).toBe('object');
    }
  });
});
