// Every node kind's prepared value is already what JSON holds: JSON.stringify then JSON.parse gives it back unchanged,
// and its restore gives back the sample. The rows live in wireTypesEveryNode.rows.ts.
import {describe, expect, it} from 'vitest';
import {wireRows, type WireValue} from './wireTypesEveryNode.rows.ts';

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
