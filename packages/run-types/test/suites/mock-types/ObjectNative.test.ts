import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {OBJECT} from './Object.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

type OddlyNamed = {'': string; 'þ@a': number};

describe('mocks: objects in a native build', () => {
  testMocksNative(OBJECT, MOCK_DIGESTS.OBJECT);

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
