import {describe} from 'vitest';
import {CLASS} from './Class.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: classes without await', () => {
  testGeneratedMocksNative(CLASS, MOCK_DIGESTS.CLASS);
});
