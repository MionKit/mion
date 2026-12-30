import {describe, expect, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative, mockedText} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: atomic types in a native build', () => {
  testMocksNative(ATOMIC, MOCK_DIGESTS.ATOMIC);

  it('an enum index past the end throws', () => {
    const text = mockedText(() => ATOMIC.string_enum.static().mock({mock: {enumIndex: 9}}));
    expect(text).toBe('throws enumIndex must be below 2, the number of enum members, got 9.');
  });
});
