import {describe} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: counts, unique items and closed keys in a native build', () => {
  testMocksNative(STRUCTURAL, MOCK_DIGESTS.STRUCTURAL);
});
