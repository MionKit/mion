import {describe} from 'vitest';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: date and time formats in a native build', () => {
  testMocksNative(FORMAT_DATE, MOCK_DIGESTS.FORMAT_DATE);
  testMocksNative(FORMAT_DATE_NESTED, MOCK_DIGESTS.FORMAT_DATE_NESTED);
});
