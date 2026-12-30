import {describe} from 'vitest';
import {UNION} from './Union.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: unions in a native build', () => {
  testMocksNative(UNION, MOCK_DIGESTS.UNION);
});
