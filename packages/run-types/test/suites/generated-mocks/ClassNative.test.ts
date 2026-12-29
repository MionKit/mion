import {describe} from 'vitest';
import {CLASS} from './Class.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: classes without await', () => {
  testGeneratedMocksNative(CLASS, FROZEN_MOCKS.CLASS);
});
