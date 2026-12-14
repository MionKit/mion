// The round trip of wireTypesEveryNode.test.ts over wireTypesUnions.rows.ts.
import {describe, expect, it} from 'vitest';
import type {WireValue} from './wireRow.ts';
import {maybeColorValueIds, unionRows} from './wireTypesUnions.rows.ts';

function expectRoundTrip(values: WireValue[]): void {
  for (const value of values) {
    expect(value.jsonCopy).toStrictEqual(value.prepared);
    expect(value.restored).toStrictEqual(value.sample);
  }
}

describe('wire types match the wire on every union', () => {
  it.each(unionRows.map((row) => [row.name, row] as const))('%s', (_, row) => {
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(row.ids[0]).toBe(row.ids[1]);
    expectRoundTrip(row.cloneResults());
    expectRoundTrip(row.compactResults());
  });
});

// Every marker takes `value?: T`, and TypeScript drops `undefined` when it infers T through an optional param.
describe('the value form of a root holding undefined', () => {
  it('names the type without undefined', () => {
    expect(maybeColorValueIds[0]).toBe(maybeColorValueIds[1]);
  });
});
