import {describe} from 'vitest';
import {ARRAY} from './Array.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: arrays in a native build', () => {
  testMocksNative(ARRAY, MOCK_DIGESTS.ARRAY);
});
