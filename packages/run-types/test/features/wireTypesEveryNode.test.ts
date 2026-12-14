// Every node kind's prepared value is already what JSON holds: JSON.stringify then JSON.parse gives it back unchanged,
// and its restore gives back the sample. The rows live in wireTypesEveryNode.rows.ts.
import {describe, expect, it} from 'vitest';
import {createParseFn, createPrepareForJsonFn} from '@mionjs/run-types';
import type {WireValue} from './wireRow.ts';
import {wireRows} from './wireTypesEveryNode.rows.ts';

function expectRoundTrip(values: WireValue[]): void {
  for (const value of values) {
    expect(value.jsonCopy).toStrictEqual(value.prepared);
    expect(value.restored).toStrictEqual(value.sample);
  }
}

describe('wire types match the wire on every node kind', () => {
  it.each(wireRows.map((row) => [row.name, row] as const))('%s', (_, row) => {
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(row.ids[0]).toBe(row.ids[1]);
    expectRoundTrip(row.cloneResults());
    expectRoundTrip(row.compactResults());
  });
});

// A wire type spells the wire of a valid value, so W_ of number stays `number`: NaN and Infinity can not round trip.
// The encoder has no numberMode, JSON writes them `null`, and every parse mode refuses `null`.
describe('a number that is not finite', () => {
  it('encodes to null and every parse mode refuses it', () => {
    const sample = 1;
    for (const prepare of [createPrepareForJsonFn<number>(), createPrepareForJsonFn(sample)]) {
      expect(JSON.stringify(prepare(Number.NaN))).toBe('null');
      expect(JSON.stringify(prepare(Number.POSITIVE_INFINITY))).toBe('null');
    }
    const parses = [
      createParseFn<number>(),
      createParseFn<number>(undefined, {numberMode: 'typeof'}),
      createParseFn<number>(undefined, {numberMode: 'notNaN'}),
      createParseFn(sample, {numberMode: 'typeof'}),
    ];
    for (const parse of parses) expect(() => parse(JSON.parse('null'))).toThrow();
  });
});
