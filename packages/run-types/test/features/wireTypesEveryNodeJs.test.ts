// wireTypesEveryNode.test.ts over what scriptc refuses: the `any` / `unknown` rows, a serialized class, and mutate.
import {describe, expect, it} from 'vitest';
import {expectRoundTrip} from './wireRow.ts';
import {allWireRows, looseWireRows, mutatePairs, symbolsOnlyFactories} from './wireTypesEveryNodeJs.rows.ts';
import {classRows} from './wireTypesClasses.rows.ts';
import {classObjectRows} from './wireTypesClassObjects.rows.ts';

describe('wire types match the wire on every node kind, Node only', () => {
  it.each([...looseWireRows, ...classRows, ...classObjectRows].map((row) => [row.name, row] as const))('%s', (_, row) => {
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(row.ids[0]).toBe(row.ids[1]);
    expect(row.texts()).toStrictEqual(row.json);
    expectRoundTrip([...row.cloneResults(), ...row.compactResults()]);
  });

  // Mutate leaves a Date (or URL, Temporal) for its own toJSON, so its prepared value is compared as JSON text.
  // Mutate keeps the value's key order while clone writes required keys first, so the texts are compared parsed.
  it.each(allWireRows.map((row) => [row.name, row] as const))('%s: mutate writes the clone JSON text', (_, row) => {
    const [prepare, restore] = mutatePairs[row.name];
    const cloneTexts = row.texts().clone;
    const restored = row.mutateRestored();
    const samples = row.samples();
    expect(samples.length).toBe(cloneTexts.length);
    samples.forEach((sample, index) => {
      expect(JSON.parse(JSON.stringify(prepare(sample)))).toStrictEqual(JSON.parse(cloneTexts[index]));
      expect(restore(JSON.parse(cloneTexts[index]))).toStrictEqual(restored[index]);
    });
  });

  it('a root with no data has no wire: its encoders throw', () => {
    for (const factory of symbolsOnlyFactories) expect(factory).toThrow(/all-members-skipped-root/);
  });
});
