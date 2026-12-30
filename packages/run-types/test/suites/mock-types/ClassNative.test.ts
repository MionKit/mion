import {describe} from 'vitest';
import {CLASS} from './Class.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: classes in a native build', () => {
  testMocksNative(CLASS, MOCK_DIGESTS.CLASS);
});
