import {describe, expect, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative, mockedText} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: atomic types without await', () => {
  testGeneratedMocksNative(ATOMIC, FROZEN_MOCKS.ATOMIC);

  it('an enum index past the end does not end the program', () => {
    // JS reads undefined there; a native build throws.
    expect(mockedText(() => ATOMIC.string_enum.static().mock({mock: {enumIndex: 9}}))).toMatch(/^(undefined undefined|throws )/);
  });
});
