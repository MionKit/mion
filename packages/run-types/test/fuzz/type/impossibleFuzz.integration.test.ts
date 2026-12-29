import {describe, expect, it} from 'vitest';
import {createValidateFn, type ValidateFn} from '@mionjs/run-types';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {openClient} from './typeFuzzHarness.ts';
import {checkImpossible, runImpossibleFuzz} from './impossibleFuzz.ts';

describe('fuzz / a type marked impossible has no value', () => {
  runIfBinary(it)(
    '`validate` accepts none',
    async () => {
      const client = openClient();
      try {
        const report = await runImpossibleFuzz(client, {seed: entrySeed('impossible'), types: 1000});
        expect(report.violations.slice(0, 20)).toEqual([]);
        // Anti-vacuity: enough of them are marked.
        expect(report.marked).toBeGreaterThan(report.types / 20);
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
