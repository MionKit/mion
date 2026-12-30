import {describe} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: counts, unique items and closed keys without await', () => {
  testMocksNative(STRUCTURAL, MOCK_DIGESTS.STRUCTURAL);
});
