import {describe} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: counts, unique items and closed keys without await', () => {
  testGeneratedMocksNative(STRUCTURAL, FROZEN_MOCKS.STRUCTURAL);
});
