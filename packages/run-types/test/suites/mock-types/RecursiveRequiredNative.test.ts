import {describe} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: types that must loop, in a native build', () => {
  testMocksNative(RECURSIVE_REQUIRED, MOCK_DIGESTS.RECURSIVE_REQUIRED);
});
