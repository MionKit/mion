import {describe} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: contains in a native build', () => {
  testMocksNative(CONTAINS, MOCK_DIGESTS.CONTAINS);
});
