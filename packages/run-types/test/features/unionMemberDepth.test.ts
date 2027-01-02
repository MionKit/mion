// The test for a key a member would drop runs at every level, so it must not read the levels below it over and over.
import {afterEach, describe, expect, it, vi} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';

type SharedObject = {c?: {k?: SharedObject; a?: string}} | {c?: {k?: SharedObject; b?: string}};
type SharedList = {k?: SharedList; a?: string}[] | {k?: SharedList; b?: string}[];

const nested =
  (wrap: (level: object) => unknown) =>
  (depth: number, bottom: unknown): unknown => {
    let value = bottom;
    for (let i = 0; i < depth; i++) value = wrap(i % 2 ? {k: value, a: 'a'} : {k: value, b: 'b'});
    return value;
  };

let reads = 0;
// counted is value with every key read from it, at any depth, added to reads.
function counted(value: any): any {
  if (typeof value !== 'object' || value === null) return value;
  return new Proxy(value, {
    get(target, key) {
      reads++;
      return counted(Reflect.get(target, key));
    },
  });
}

// countJsonReads makes JSON.parse hand out counted values, as the decoders and parsers call it themselves.
function countJsonReads() {
  const parseJson = JSON.parse;
  vi.spyOn(JSON, 'parse').mockImplementation((text: string) => counted(parseJson(text)));
}

// Only a wrong value may be refused.
function readsOf(run: () => unknown, mayThrow: boolean): number {
  reads = 0;
  try {
    run();
  } catch (error) {
    if (!mayThrow) throw error;
  }
  return reads;
}

// Each of these reads a level a fixed number of times. The others also validate the value below at every level.
const readsALevelOnce = ['encode mutate', 'decode compact', 'parse clone', 'parse compact'];

// Twice the depth costs twice as much, or four times with a validator per level: a cost that doubles per level, 1000 times.
function expectSlowGrowth(name: string, readsAt: (depth: number) => number) {
  const half = readsAt(10);
  const atMost = half * (readsALevelOnce.includes(name) ? 2.1 : 4.2);
  expect(readsAt(20), `${name}: ${half} reads at depth 10`).toBeLessThanOrEqual(atMost);
}

afterEach(() => vi.restoreAllMocks());

describe.each([
  {
    name: 'a shared object',
    at: nested((level) => ({c: level})),
    bottoms: {fits: {c: {b: 'b'}}, 'an unknown key': {c: {b: 'b', zz: 1}}, 'a wrong value': {c: {b: 1}}},
    encoders: {
      clone: createJsonEncoderFn<SharedObject>(),
      mutate: createJsonEncoderFn<SharedObject>(undefined, {strategy: 'mutate'}),
      compact: createJsonEncoderFn<SharedObject>(undefined, {strategy: 'compact'}),
    },
    decoders: {
      clone: createJsonDecoderFn<SharedObject>(),
      mutate: createJsonDecoderFn<SharedObject>(undefined, {strategy: 'mutate'}),
      compact: createJsonDecoderFn<SharedObject>(undefined, {strategy: 'compact'}),
    },
    parsers: {
      clone: createJsonParseFn<SharedObject>(),
      mutate: createJsonParseFn<SharedObject>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<SharedObject>(undefined, {strategy: 'compact'}),
    },
  },
  {
    name: 'a list',
    at: nested((level) => [level]),
    bottoms: {fits: [{b: 'b'}], 'an unknown key': [{b: 'b', zz: 1}], 'a wrong value': [{b: 1}]},
    encoders: {
      clone: createJsonEncoderFn<SharedList>(),
      mutate: createJsonEncoderFn<SharedList>(undefined, {strategy: 'mutate'}),
      compact: createJsonEncoderFn<SharedList>(undefined, {strategy: 'compact'}),
    },
    decoders: {
      clone: createJsonDecoderFn<SharedList>(),
      mutate: createJsonDecoderFn<SharedList>(undefined, {strategy: 'mutate'}),
      compact: createJsonDecoderFn<SharedList>(undefined, {strategy: 'compact'}),
    },
    parsers: {
      clone: createJsonParseFn<SharedList>(),
      mutate: createJsonParseFn<SharedList>(undefined, {strategy: 'mutate'}),
      compact: createJsonParseFn<SharedList>(undefined, {strategy: 'compact'}),
    },
  },
])('$name', ({at, bottoms, encoders, decoders, parsers}) => {
  for (const [what, bottom] of Object.entries(bottoms)) {
    it(what, () => {
      const mayThrow = what === 'a wrong value';
      for (const strategy of ['clone', 'mutate', 'compact'] as const) {
        const encode = encoders[strategy] as (value: unknown) => string;
        // mutate writes the value as it is, through the proxy and into it.
        const wireAt = (depth: number) => {
          try {
            return encode(structuredClone(at(depth, bottom)));
          } catch (error) {
            if (!mayThrow) throw error;
            return JSON.stringify(at(depth, bottom));
          }
        };
        expectSlowGrowth(`encode ${strategy}`, (depth) => readsOf(() => encode(counted(at(depth, bottom))), mayThrow));
        const wires = new Map([10, 20].map((depth) => [depth, wireAt(depth)]));
        countJsonReads();
        expectSlowGrowth(`decode ${strategy}`, (depth) => readsOf(() => decoders[strategy](wires.get(depth)!), mayThrow));
        expectSlowGrowth(`parse ${strategy}`, (depth) => readsOf(() => parsers[strategy](wires.get(depth)!), mayThrow));
        vi.restoreAllMocks();
      }
    });
  }
});
