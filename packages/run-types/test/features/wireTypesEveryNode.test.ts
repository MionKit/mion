// Every node kind's prepared value is already what JSON holds: JSON.stringify then JSON.parse gives it back unchanged,
// and its restore gives back the sample. The rows live in wireTypesEveryNode.rows.ts.
import {describe, expect, it} from 'vitest';
import {wireRowResults, wireRows} from './wireTypesEveryNode.rows.ts';

describe('wire types match the wire on every node kind', () => {
  it.each(wireRows.map((row) => [row.name, row] as const))('%s', (_, row) => {
    const results = wireRowResults(row);
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(results.ids[0]).toBe(results.ids[1]);
    for (const value of results.values) {
      expect(value.jsonCopy).toStrictEqual(value.prepared);
      expect(value.restored).toStrictEqual(value.sample);
    }
  });
});
