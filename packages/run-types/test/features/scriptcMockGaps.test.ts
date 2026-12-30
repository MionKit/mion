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
  patterns?: RegExp[];
  empty?: Set<undefined>;
  later?: Promise<RegExp>;
  counted?: TF.FormattedObject<{a: string; run?(): void}, {maxProperties: 2}>;
  either?: symbol | RegExp;
  n: number;
}
interface GapList {
  patterns: RegExp[];
  n: number;
}
interface GapSlot {
  pair: [number, RegExp];
}
interface GapSlotOptional {
  pair?: [number, RegExp];
  n: number;
}
interface GapCounted {
  inner: TF.FormattedObject<{a: string; run?(): void}, {maxProperties: 2}>;
}
type GapSets = TF.FormattedArray<Set<string | number>[], {contains: Set<string>}>;
type GapSet = TF.FormattedSet<Set<GapHidden>, {maxItems: 2}>;
type GapMap = TF.FormattedMap<Map<string, GapHidden>, {maxItems: 2}>;
type GapArms = [number, RegExp] | [string, RegExp];
type GapUnion = {pair: [number, RegExp]} | {n: number};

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
  if (!runsNatively()) return expect(['object', 'function', 'undefined']).toContain(got);
  expect(got).toBe(`Cannot mock \`${place}\` in a native program, which cannot hold ${reason}. ${wayOut}`);
}
const OPTIONAL = 'Make the place that holds it optional, or run this mock on Node.';
const VALUES = 'Supply its value with a function in the `values` option.';
const NODE = 'Run this mock on Node.';
const BARE = 'a RegExp or function outside an object';

describe('mocks that no native program can hold', () => {
  it('a collection it refuses throws', () => {
    const loop = 'a Map or Set in a type that holds itself';
    expectGap('GapTree.kids', loop, OPTIONAL, () => createMockDataFn<GapTree>()({mock: {seed: 1, maxMockRecursion: 2}}));
    const hidden = 'a Map or Set of a class with a private or protected member';
    expectGap('GapHiddenHolder.byName', hidden, OPTIONAL, () => createMockDataFn<GapHiddenHolder>()({mock: {seed: 1}}));
    const key = 'a Set item or Map key of undefined or RegExp';
    expectGap('Set<undefined>', key, OPTIONAL, () => createMockDataFn<Set<undefined>>()({mock: {seed: 1}}));
    expectGap('Set<regexp>', key, OPTIONAL, () => createMockDataFn<Set<RegExp>>()({mock: {seed: 1}}));
    expectGap('Set<GapHidden>', hidden, OPTIONAL, () => createMockDataFn<GapSet>()({mock: {seed: 1}}));
    expectGap('Map<string, GapHidden>', hidden, OPTIONAL, () => createMockDataFn<GapMap>()({mock: {seed: 1}}));
    const turned = 'a Set or Map that a rule turns into one of another type';
    expectGap('GapSets', turned, NODE, () => createMockDataFn<GapSets>()({mock: {seed: 1}}));
  });

  it('a RegExp or function outside an object throws', () => {
    expectGap('regexp', BARE, OPTIONAL, () => createMockDataFn<RegExp>()({mock: {seed: 1}}));
    expectGap('function', BARE, OPTIONAL, () => createMockDataFn<() => string>()({mock: {seed: 1}}));
    expectGap('tuple', BARE, OPTIONAL, () => createMockDataFn<[number, RegExp]>()({mock: {seed: 1}}));
    expectGap('tuple', BARE, OPTIONAL, () => createMockDataFn<[number, () => any]>()({mock: {seed: 1}}));
  });

  it('a promise of one, and a union where every arm is one, throw', () => {
    expectGap('promise', BARE, OPTIONAL, () => createMockDataFn<Promise<RegExp>>()({mock: {seed: 1}}));
    expectGap('GapArms', 'any arm of the union', OPTIONAL, () => createMockDataFn<GapArms>()({mock: {seed: 1}}));
  });

  it('a member its value type loses throws', () => {
    const lost = 'its member `patterns`, which is no data';
    expectGap('GapList', lost, OPTIONAL, () => createMockDataFn<GapList>()({mock: {seed: 1}}));
    expectGap('GapSlot', 'its member `pair`, which is no data', OPTIONAL, () => createMockDataFn<GapSlot>()({mock: {seed: 1}}));
    const counted = 'key rules beside a method or a member that is no data';
    expectGap('GapCounted.inner', counted, VALUES, () => createMockDataFn<GapCounted>()({mock: {seed: 1}}));
  });

  it('a class with its own serialize throws, and a buffer with nonDataTypes', () => {
    const own = 'a class with its own `serialize`';
    expectGap('GapOwn', own, OPTIONAL, () => createMockDataFn<GapOwn>()({mock: {seed: 1}}));
    expectGap('GapOwnHolder.own', own, OPTIONAL, () => createMockDataFn<GapOwnHolder>()({mock: {seed: 1}}));
    const bytes = createMockDataFn<{bytes: Uint8Array; n: number}>();
    const noData = 'a value that is no data';
    expectGap('Uint8Array', noData, 'Leave `nonDataTypes` off, or run this mock on Node.', () =>
      bytes({mock: {seed: 1, nonDataTypes: true}})
    );
    expect(typeof bytes({mock: {seed: 1}}).n).toBe('number');
  });

  it('`nonDataTypes` picks an arm of non-data on Node only', () => {
    const either = createMockDataFn<{a: symbol} | string>();
    let objects = 0;
    for (let seed = 1; seed <= 20; seed++) if (answer(() => either({mock: {seed, nonDataTypes: true}})) === 'object') objects++;
    if (runsNatively()) expect(objects).toBe(0);
    else expect(objects).toBeGreaterThan(0);
  });

  it('an optional place, a union and a list leave it out', () => {
    const tree = createMockDataFn<GapTreeOptional>();
    const slot = createMockDataFn<GapSlotOptional>();
    const either = createMockDataFn<GapUnion>();
    const noData = createMockDataFn<{a: symbol} | string>();
    const all = createMockDataFn<GapOptionals>();
    for (let seed = 1; seed <= 10; seed++) {
      expect(typeof tree({mock: {seed, maxMockRecursion: 2}}).name).toBe('string');
      expect(typeof slot({mock: {seed}}).n).toBe('number');
      expect(typeof all({mock: {seed, optionalProbability: 1}}).n).toBe('number');
      expect(typeof either({mock: {seed}})).toBe('object');
      if (runsNatively()) expect(typeof noData({mock: {seed}})).toBe('string');
    }
    const patterns = createMockDataFn<RegExp[]>()({mock: {seed: 1, arrayLength: 2}}) as unknown[];
    expect(patterns.length).toBe(runsNatively() ? 0 : 2);
    expect(answer(() => createMockDataFn<GapSlot[]>()({mock: {seed: 1}}))).toBe('object');
  });

  it('a function in `values` answers for counted keys', () => {
    const counted = createMockDataFn<GapCounted>()({mock: {seed: 1}, values: {inner: () => ({a: 'x'})}});
    expect(counted.inner.a).toBe('x');
    const list = createMockDataFn<GapCounted['inner'][]>()({mock: {seed: 1, arrayLength: 2}, values: {items: () => ({a: 'x'})}});
    expect(list.length).toBe(2);
    expect(list[1].a).toBe('x');
  });
});
