import {describe} from 'vitest';
import {FORMAT_STRING, FORMAT_NUMBER, FORMAT_BIGINT, FORMAT_NESTED} from './Format.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: value formats without await', () => {
  testGeneratedMocksNative(FORMAT_STRING, FROZEN_MOCKS.FORMAT_STRING);
  testGeneratedMocksNative(FORMAT_NUMBER, FROZEN_MOCKS.FORMAT_NUMBER);
  testGeneratedMocksNative(FORMAT_BIGINT, FROZEN_MOCKS.FORMAT_BIGINT);
  testGeneratedMocksNative(FORMAT_NESTED, FROZEN_MOCKS.FORMAT_NESTED);
});
