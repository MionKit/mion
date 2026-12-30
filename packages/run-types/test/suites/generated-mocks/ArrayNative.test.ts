import {describe} from 'vitest';
import {ARRAY} from './Array.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: arrays without await', () => {
  testGeneratedMocksNative(ARRAY, MOCK_DIGESTS.ARRAY);
});
