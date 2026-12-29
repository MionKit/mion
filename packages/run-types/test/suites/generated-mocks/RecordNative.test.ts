import {describe} from 'vitest';
import {RECORD} from './Record.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: records without await', () => {
  testGeneratedMocksNative(RECORD, FROZEN_MOCKS.RECORD);
});
