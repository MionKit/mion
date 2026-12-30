import {describe} from 'vitest';
import {RECORD} from './Record.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: records in a native build', () => {
  testMocksNative(RECORD, MOCK_DIGESTS.RECORD);
});
