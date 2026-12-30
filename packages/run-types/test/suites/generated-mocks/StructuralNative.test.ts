import {describe} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: counts, unique items and closed keys without await', () => {
  testGeneratedMocksNative(STRUCTURAL, MOCK_DIGESTS.STRUCTURAL);
});
