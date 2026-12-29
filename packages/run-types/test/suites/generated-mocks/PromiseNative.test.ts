import {describe} from 'vitest';
import {PROMISE} from './Promise.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: promises without await', () => {
  testGeneratedMocksNative(PROMISE, FROZEN_MOCKS.PROMISE);
});
