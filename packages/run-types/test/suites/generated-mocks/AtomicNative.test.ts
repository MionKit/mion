import {describe, expect, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative, mockedText} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: atomic types without await', () => {
  testGeneratedMocksNative(ATOMIC, FROZEN_MOCKS.ATOMIC);

  it('an enum index past the end throws', () => {
    const text = mockedText(() => ATOMIC.string_enum.static().mock({mock: {enumIndex: 9}}));
    expect(text).toBe('throws enumIndex must be below 2, the number of enum members, got 9.');
  });
});
