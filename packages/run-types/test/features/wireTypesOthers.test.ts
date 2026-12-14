// The round trip of wireTypesEveryNode.test.ts over wireTypesOthers.rows.ts.
import {describe, expect, it} from 'vitest';
import {expectRoundTrip} from './wireRow.ts';
import {otherRows} from './wireTypesOthers.rows.ts';

describe('wire types match the wire on tuples, records, Map / Set, Date and intersections', () => {
  it.each(otherRows.map((row) => [row.name, row] as const))('%s', (_, row) => {
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(row.ids[0]).toBe(row.ids[1]);
    expect(row.texts()).toStrictEqual(row.json);
    expectRoundTrip(row.cloneResults());
    expectRoundTrip(row.compactResults());
  });
});
