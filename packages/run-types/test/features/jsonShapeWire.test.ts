// JSONShape-typed expectations detect drift between declared wire types and encoders; see test/types/jsonShape.test.ts.
// AGENTS.md requires both encoder forms with equal results.

import {describe, test, expect} from 'vitest';
import {createJsonEncoderFn} from '@mionjs/run-types';
import type {JSONShape} from '@mionjs/run-types';
import {fixedTuples} from '../support/fixedTuples.ts';

interface Order {
  id: string;
  total: bigint;
  placed: Date;
  note?: string;
}

// The encoder returns `string | undefined` (a root-level undefined has no JSON
// document form); every fixture here has a real document, so guard-and-parse.
function parseWire(wire: string | undefined): unknown {
  if (wire === undefined) throw new Error('unexpected undefined wire document');
  return JSON.parse(wire);
}

describe('JSONShape<T> — wire conformance against the real encoder', () => {
  const placed = new Date('2026-02-03T04:05:06.789Z');

  test('static form: JS-only leaves encode to their JSONShape spellings', () => {
    const encode = createJsonEncoderFn<Order>();
    const order: Order = {id: 'o1', total: 42n, placed};
    const wire = parseWire(encode(order)) as unknown;
    const expected: JSONShape<Order> = {
      id: 'o1',
      total: '42',
      placed: '2026-02-03T04:05:06.789Z',
    };
    expect(wire).toEqual(expected);
  });

  test('reflection form encodes byte-identically to the static form', () => {
    const order: Order = {id: 'o2', total: 7n, placed, note: 'hi'};
    const staticWire = createJsonEncoderFn<Order>()(order);
    const valueWire = createJsonEncoderFn(order)({...order});
    expect(valueWire).toBe(staticWire);
  });

  test('Map and Set encode as their entries / element arrays', () => {
    interface Box {
      lookup: Map<string, Date>;
      tags: Set<string>;
    }
    const encode = createJsonEncoderFn<Box>();
    const box: Box = {lookup: new Map([['a', placed]]), tags: new Set(['x', 'y'])};
    const wire = parseWire(encode(box)) as unknown;
    const expected: JSONShape<Box> = {
      lookup: [['a', '2026-02-03T04:05:06.789Z']],
      tags: ['x', 'y'],
    };
    expect(wire).toEqual(expected);
  });

  test('a JSON-natural union stays raw on the wire', () => {
    interface Toggle {
      state: 'on' | 'off';
      level: number | null;
    }
    const encode = createJsonEncoderFn<Toggle>();
    const wire = parseWire(encode({state: 'on', level: null})) as unknown;
    const expected: JSONShape<Toggle> = {state: 'on', level: null};
    expect(wire).toEqual(expected);
  });

  test('a union with a JS-only member rides the [index, value] envelope', () => {
    interface Stamp {
      at: Date | string;
    }
    const encode = createJsonEncoderFn<Stamp>();
    const parsed = parseWire(encode({at: placed})) as {at: [number, string]};
    expect(Array.isArray(parsed.at)).toBe(true);
    expect(typeof parsed.at[0]).toBe('number');
    // The typed literal pins the envelope shape; the index is read from the
    // wire (TS cannot pin the runtime member ordering).
    const expected: JSONShape<Stamp> = {at: [parsed.at[0], '2026-02-03T04:05:06.789Z']};
    expect(parsed).toEqual(expected);
  });

  test('an object-member union rides the envelope with the merged-object arm', () => {
    type ShapeUnion = {kind: 'circle'; r: Date} | {kind: 'square'; n: bigint};
    interface Holder {
      shape: ShapeUnion;
    }
    const encode = createJsonEncoderFn<Holder>();
    const parsed = parseWire(encode({shape: {kind: 'circle', r: placed}})) as unknown;
    const expected: JSONShape<Holder> = {shape: [-1, {kind: 'circle', r: '2026-02-03T04:05:06.789Z'}]};
    expect(parsed).toEqual(expected);
  });

  test('an undefined member wraps the union, its arm writing null', () => {
    interface Maybe {
      a: string | undefined;
      list: (string | undefined)[];
    }
    const encode = createJsonEncoderFn<Maybe>();
    const parsed = parseWire(encode({a: undefined, list: ['x', undefined]})) as {a: [number, null]; list: [number, unknown][]};
    const expected: JSONShape<Maybe> = {
      a: [parsed.a[0], null],
      list: [
        [parsed.list[0][0], 'x'],
        [parsed.list[1][0], null],
      ],
    };
    expect(parsed).toEqual(expected);
  });

  test('an optional property drops undefined first and stays raw', () => {
    interface Next {
      value: string;
      next?: {value: string};
    }
    const encode = createJsonEncoderFn<Next>();
    const expected: JSONShape<Next> = {value: 'a', next: {value: 'b'}};
    expect(parseWire(encode({value: 'a', next: {value: 'b'}}))).toEqual(expected);
  });

  test('a key only holding undefined drops, an unknown one may be missing', () => {
    interface Loose {
      gone: undefined;
      any: unknown;
      kept: string;
    }
    const encode = createJsonEncoderFn<Loose>();
    const expected: JSONShape<Loose> = {kept: 'k'};
    expect(parseWire(encode({gone: undefined, any: undefined, kept: 'k'}))).toEqual(expected);
  });

  test('a nested union holding an object makes its parent wrap in a union', () => {
    type Parent = {a: {b: string} | null} | number;
    const encode = createJsonEncoderFn<Parent>();
    const expected: JSONShape<Parent> = [-1, {a: {b: 'x'}}];
    expect(parseWire(encode({a: {b: 'x'}}))).toEqual(expected);
  });

  test('a merged key with a non-natural declared type wraps each value', () => {
    type Merged = {k: 'd'; a: Date} | {k: 'n'; a: number};
    const encode = createJsonEncoderFn<Merged>();
    const parsed = parseWire(encode({k: 'n', a: 3})) as [-1, {k: 'n'; a: [number, number]}];
    const expected: JSONShape<Merged> = [-1, {k: 'n', a: [parsed[1].a[0], 3]}];
    expect(parsed).toEqual(expected);
  });

  test('a string index joins every declared field wire', () => {
    interface Dated {
      id: Date;
      [key: string]: Date | number;
    }
    const encode = createJsonEncoderFn<Dated>();
    const parsed = parseWire(encode({id: placed, n: 1})) as {id: string; n: [number, number]};
    const expected: JSONShape<Dated> = {id: '2026-02-03T04:05:06.789Z', n: [parsed.n[0], 1]};
    expect(parsed).toEqual(expected);
  });

  interface Pair {
    slots: [string, string?];
    counts: [number, number?];
    tail: [string, ...Date[]];
  }

  // short by default (undefined slot as null, rest spread); fixedTuples: full length, absent marker, rest one array
  test('tuple slots follow the build tuple wire', () => {
    const encode = createJsonEncoderFn<Pair>();
    const missing = parseWire(encode({slots: ['x'], counts: [1], tail: ['t']})) as unknown;
    const missingExpected: JSONShape<Pair> = fixedTuples
      ? {slots: ['x', 0], counts: [1, null], tail: ['t', [] as string[]]}
      : {slots: ['x'], counts: [1], tail: ['t']};
    expect(missing).toStrictEqual(missingExpected);
    const filled = parseWire(encode({slots: ['x', undefined], counts: [1, 2], tail: ['t', placed]})) as unknown;
    const filledExpected: JSONShape<Pair> = fixedTuples
      ? {slots: ['x', 0], counts: [1, 2], tail: ['t', ['2026-02-03T04:05:06.789Z']]}
      : {slots: ['x', null], counts: [1, 2], tail: ['t', '2026-02-03T04:05:06.789Z']};
    expect(filled).toStrictEqual(filledExpected);
  });

  test('an absent optional property stays absent on the wire', () => {
    const encode = createJsonEncoderFn<Order>();
    const wire = parseWire(encode({id: 'o3', total: 1n, placed, pattern: /a/} as unknown as Order)) as Record<string, unknown>;
    expect('note' in wire).toBe(false);
  });
});
