import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {OBJECT} from './Object.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

type OddlyNamed = {'': string; 'þ@a': number};

describe('generated mocks: objects without await', () => {
  testGeneratedMocksNative(OBJECT, FROZEN_MOCKS.OBJECT);

  it('an empty name and one that starts with `þ@`', () => {
    const odd: OddlyNamed = {'': 'x', 'þ@a': 1};
    const validate = createValidateFn<OddlyNamed>();
    for (const mock of [createMockDataFn<OddlyNamed>(), createMockDataFn(odd)]) {
      const value = mock({mock: {seed: 1}});
      expect(validate(value)).toBe(true);
      expect(Object.keys(value)).toEqual(['', 'þ@a']);
    }
  });
});
