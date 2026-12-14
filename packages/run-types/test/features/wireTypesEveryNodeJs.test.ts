// wireTypesEveryNode.test.ts over what the scriptc target refuses: the `any` and `unknown` rows, a serialized class, and mutate.
import {describe, expect, it} from 'vitest';
import {wireRows} from './wireTypesEveryNode.rows.ts';
import {looseWireRows, mutatePairs, symbolsOnlyFactories} from './wireTypesEveryNodeJs.rows.ts';
import {treeRows} from './wireTypesTree.rows.ts';
import {classRows} from './wireTypesClasses.rows.ts';
import {unionRows} from './wireTypesUnions.rows.ts';
import {otherRows} from './wireTypesOthers.rows.ts';

describe('wire types match the wire on every node kind, Node only', () => {
  it.each([...looseWireRows, ...classRows].map((row) => [row.name, row] as const))('%s', (_, row) => {
    // marker: getRunTypeId<T>() and getRunTypeId(sample) give one id.
    expect(row.ids[0]).toBe(row.ids[1]);
    for (const value of [...row.cloneResults(), ...row.compactResults()]) {
      expect(value.jsonCopy).toStrictEqual(value.prepared);
      expect(value.restored).toStrictEqual(value.sample);
    }
  });

  // Mutate leaves a Date (or URL, Temporal) for its own toJSON, so its prepared value is compared as JSON text.
  // Mutate keeps the value's key order while clone writes required keys first, so the texts are compared parsed.
  it.each(
    [...wireRows, ...treeRows, ...classRows, ...unionRows, ...otherRows, ...looseWireRows].map((row) => [row.name, row] as const)
  )('%s: mutate writes the clone JSON text', (_, row) => {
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
