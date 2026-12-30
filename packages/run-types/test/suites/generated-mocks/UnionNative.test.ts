import {describe} from 'vitest';
import {UNION} from './Union.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: unions without await', () => {
  testGeneratedMocksNative(UNION, MOCK_DIGESTS.UNION);
});
