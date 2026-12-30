import {describe} from 'vitest';
import {CLASS} from './Class.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: classes without await', () => {
  testMocksNative(CLASS, MOCK_DIGESTS.CLASS);
});
