import {describe} from 'vitest';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: date and time formats without await', () => {
  testGeneratedMocksNative(FORMAT_DATE, MOCK_DIGESTS.FORMAT_DATE);
  testGeneratedMocksNative(FORMAT_DATE_NESTED, MOCK_DIGESTS.FORMAT_DATE_NESTED);
});
