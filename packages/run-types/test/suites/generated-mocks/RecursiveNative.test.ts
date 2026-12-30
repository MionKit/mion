import {describe} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that loop, without await', () => {
  testGeneratedMocksNative(RECURSIVE, MOCK_DIGESTS.RECURSIVE);
});
