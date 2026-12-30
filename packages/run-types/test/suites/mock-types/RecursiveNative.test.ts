import {describe} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: types that loop, in a native build', () => {
  testMocksNative(RECURSIVE, MOCK_DIGESTS.RECURSIVE);
});
