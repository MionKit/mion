import {describe} from 'vitest';
import {RECORD} from './Record.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: records without await', () => {
  testMocksNative(RECORD, MOCK_DIGESTS.RECORD);
});
