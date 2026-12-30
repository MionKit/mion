import {describe} from 'vitest';
import {PROMISE} from './Promise.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: promises without await', () => {
  testGeneratedMocksNative(PROMISE, MOCK_DIGESTS.PROMISE);
});
