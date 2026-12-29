import {describe} from 'vitest';
import {ARRAY} from './Array.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: arrays without await', () => {
  testGeneratedMocksNative(ARRAY, FROZEN_MOCKS.ARRAY);
});
