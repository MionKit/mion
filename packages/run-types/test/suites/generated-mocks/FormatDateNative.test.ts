import {describe} from 'vitest';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: date and time formats without await', () => {
  testGeneratedMocksNative(FORMAT_DATE, FROZEN_MOCKS.FORMAT_DATE);
  testGeneratedMocksNative(FORMAT_DATE_NESTED, FROZEN_MOCKS.FORMAT_DATE_NESTED);
});
