import {describe} from 'vitest';
import {RECORD} from './Record.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: records without await', () => {
  testGeneratedMocksNative(RECORD, MOCK_DIGESTS.RECORD);
});
