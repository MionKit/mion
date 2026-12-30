import {describe} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that must loop, without await', () => {
  testGeneratedMocksNative(RECURSIVE_REQUIRED, MOCK_DIGESTS.RECURSIVE_REQUIRED);
});
