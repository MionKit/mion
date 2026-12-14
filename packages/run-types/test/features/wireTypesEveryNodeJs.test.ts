// wireTypesEveryNode.test.ts over what the scriptc target refuses: the `any` and `unknown` rows, and mutate.
import {describe, expect, it} from 'vitest';
import {wireRowResults, wireRows} from './wireTypesEveryNode.rows.ts';
import {looseWireRows, mutatePairs} from './wireTypesEveryNodeJs.rows.ts';

describe('wire types match the wire on every node kind, Node only', () => {
  it.each(looseWireRows.map((row) => [row.name, row] as const))('%s', (_, row) => {
    const results = wireRowResults(row);
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(results.ids[0]).toBe(results.ids[1]);
    for (const value of results.values) {
      expect(value.jsonCopy).toStrictEqual(value.prepared);
      expect(value.restored).toStrictEqual(value.sample);
    }
  });

  // Mutate leaves a Date (or URL, Temporal) for its own toJSON, so its prepared value is compared as JSON text.
  // Mutate keeps the value's key order while clone writes required keys first, so the texts are compared parsed.
  it.each([...wireRows, ...looseWireRows].map((row) => [row.name, row] as const))(
    '%s: mutate writes the clone JSON text',
    (_, row) => {
      const results = wireRowResults(row, mutatePairs[row.name]);
      expect(results.mutate.length).toBe(row.samples().length);
      for (const value of results.mutate) {
        expect(JSON.parse(value.mutateText)).toStrictEqual(JSON.parse(value.cloneText));
        expect(value.restored).toStrictEqual(value.sample);
      }
    }
  );
});
