import {describe} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that must loop, without await', () => {
  testGeneratedMocksNative(RECURSIVE_REQUIRED, FROZEN_MOCKS.RECURSIVE_REQUIRED);
});
