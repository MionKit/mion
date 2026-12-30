import {describe} from 'vitest';
import {UNION} from './Union.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: unions without await', () => {
  testMocksNative(UNION, MOCK_DIGESTS.UNION);
});
