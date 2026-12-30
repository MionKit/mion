import {describe} from 'vitest';
import {PROMISE} from './Promise.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: promises without await', () => {
  testMocksNative(PROMISE, MOCK_DIGESTS.PROMISE);
});
