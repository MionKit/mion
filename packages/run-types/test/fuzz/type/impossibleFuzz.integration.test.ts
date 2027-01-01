import {describe, expect, it} from 'vitest';
import {createValidateFn, type ValidateFn} from '@mionjs/run-types';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {openClient} from './typeFuzzHarness.ts';
import {checkImpossible, runImpossibleFuzz} from './impossibleFuzz.ts';

describe('fuzz / a type marked impossible has no value', () => {
  runIfBinary(it)(
    '`validate` and `parse` accept none',
    async () => {
      const client = openClient();
      try {
        const report = await runImpossibleFuzz(client, {seed: entrySeed('impossible'), types: 1000});
        expect(report.violations.slice(0, 20)).toEqual([]);
        // Anti-vacuity: enough of them are marked.
        expect(report.marked).toBeGreaterThan(report.types / 20);
        // The shapes a wrong mark hides in are drawn, and most of them do have a value.
        expect(Object.keys(report.shapes)).toHaveLength(4);
        for (const [shape, {types, withValue}] of Object.entries(report.shapes)) {
          expect(types, shape).toBeGreaterThan(report.types / 50);
          expect(withValue, shape).toBeGreaterThan(types / 4);
        }
      } finally {
        client.close();
      }
    },
    120_000
  );

  it('a mark on a type that has a value is caught', () => {
    const validate = createValidateFn<string[]>() as ValidateFn;
    expect(checkImpossible(true, validate, [1, ['a']])).toEqual({hasValue: true, accepted: ['a']});
    expect(checkImpossible(false, validate, [1, ['a']])).toEqual({hasValue: true});
    expect(checkImpossible(true, validate, [1])).toEqual({hasValue: false});
  });
});
