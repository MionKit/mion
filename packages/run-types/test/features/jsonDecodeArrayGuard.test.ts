// Pins the JSON decoders' array guard: a wire `{"length": 1e9}` at an array position would drive the restore loop
// a billion times. Every in-place array walk checks `Array.isArray` first: the clone decoder refuses a non-array as
// a parse error, the others leave it for validate. Seed-free repro of the secjson fuzz lane (`array.length-object`).

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createValidateFn} from '@mionjs/run-types';
import {fixedTuples} from '../support/fixedTuples.ts';

/** The rest items spread after `first`, or as one last array with fixedTuples. */
const restWire = (first: string, items: number[]): unknown[] => (fixedTuples ? [first, items] : [first, ...items]);

interface WithArrays {
  nums: number[];
  dates: Date[];
  rest: [string, ...number[]];
  lookup: Map<string, Date>;
  bag: Set<bigint>;
}

const BOMB = '{"length":1000000000}';

function bombAt(field: keyof WithArrays): string {
  const wire: Record<string, unknown> = {
    nums: [1],
    dates: ['2024-01-01T00:00:00.000Z'],
    rest: restWire('a', [1]),
    lookup: [['k', '2024-01-01T00:00:00.000Z']],
    bag: ['1'],
  };
  return JSON.stringify(wire).replace(JSON.stringify(wire[field]), BOMB);
}

describe('JSON decoders never loop over a non-array length', () => {
  const clone: (s: string) => unknown = createJsonDecoderFn<WithArrays>(undefined, {strategy: 'clone'});
  const mutate: (s: string) => unknown = createJsonDecoderFn<WithArrays>(undefined, {strategy: 'mutate'});
  const compact: (s: string) => unknown = createJsonDecoderFn<WithArrays>(undefined, {strategy: 'compact'});
  const validate = createValidateFn<WithArrays>();

  // Clone refuses a non-array it must restore; without fixedTuples the spread `rest` tuple makes it read untyped.
  // A native binary checks the whole value, so there any decoder may refuse any field.
  const cloneRefuses = (field: keyof WithArrays): boolean => fixedTuples && ['dates', 'lookup', 'bag'].includes(field);

  // A restore loop over the bomb would hang or fill the heap.
  for (const field of ['nums', 'dates', 'rest', 'lookup', 'bag'] as const) {
    it(`{"length": 1e9} at '${field}' is left as it is or refused, and never validates`, () => {
      const text = bombAt(field);
      for (const decode of [clone, mutate]) {
        let value: Record<string, unknown>;
        try {
          value = decode(text) as Record<string, unknown>;
        } catch (err) {
          expect((err as Error).message).toMatch(
            new RegExp(`^rt-parse-validation-error: expected \\w+ at \\$\\.${field}, got object$`)
          );
          continue;
        }
        expect(decode === clone && cloneRefuses(field), `the clone decoder must refuse '${field}'`).toBe(false);
        expect(value[field]).toStrictEqual({length: 1e9});
        expect(validate(value)).toBe(false);
      }
    });
  }

  it('the compact decoder is guarded too', () => {
    // The compact wire is positional; the bomb lands where the array slot is.
    const value = compact(`[[],[],[],${BOMB},${JSON.stringify(restWire('a', []))}]`) as Record<string, unknown>;
    expect(value.nums).toStrictEqual({length: 1e9});
    expect(validate(value)).toBe(false);
  });

  it('real arrays still decode', () => {
    const wire = JSON.stringify({
      nums: [1, 2],
      dates: ['2024-01-01T00:00:00.000Z'],
      rest: restWire('a', [1, 2]),
      lookup: [['k', '2024-01-01T00:00:00.000Z']],
      bag: ['5'],
    });
    const value = mutate(wire) as {
      nums: number[];
      dates: Date[];
      rest: unknown;
      lookup: Map<string, Date>;
      bag: Set<bigint>;
    };
    expect(value.nums).toEqual([1, 2]);
    expect(value.dates[0]).toBeInstanceOf(Date);
    expect(value.rest).toEqual(['a', 1, 2]);
    expect(value.lookup.get('k')).toBeInstanceOf(Date);
    expect(value.bag.has(5n)).toBe(true);
    expect(validate(value)).toBe(true);
  });
});

describe('JSON decoders read the keys of an object alone', () => {
  interface Nested {
    days: Record<string, Date>;
  }
  const roots: ((text: string) => unknown)[] = [
    createJsonDecoderFn<Record<string, Date>>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<Record<string, Date>>(undefined, {strategy: 'mutate'}),
    createJsonDecoderFn<Record<string, Date>>(undefined, {strategy: 'compact'}),
  ];
  const nested: ((text: string) => unknown)[] = [
    createJsonDecoderFn<Nested>(undefined, {strategy: 'clone'}),
    createJsonDecoderFn<Nested>(undefined, {strategy: 'mutate'}),
  ];

  // An `as T` decoder of a native binary may refuse the whole value instead.
  const refusedOr = (decode: (text: string) => unknown, text: string): unknown => {
    try {
      return decode(text);
    } catch (err) {
      expect((err as Error).message).toMatch(/^rt-parse-validation-error: expected object at /);
      return undefined;
    }
  };

  it('a text in place of a record is left as it is or refused', () => {
    for (const decode of roots) expect([undefined, 'ab']).toContainEqual(refusedOr(decode, '"ab"'));
    for (const decode of nested) expect([undefined, {days: 'ab'}]).toContainEqual(refusedOr(decode, '{"days":"ab"}'));
  });

  it('a record still has its values restored', () => {
    const day = '2024-01-01T00:00:00.000Z';
    for (const decode of roots) expect(decode(`{"a":"${day}"}`)).toEqual({a: new Date(day)});
    for (const decode of nested) expect(decode(`{"days":{"a":"${day}"}}`)).toEqual({days: {a: new Date(day)}});
  });
});
