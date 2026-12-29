import {describe} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that loop, without await', () => {
  testGeneratedMocksNative(RECURSIVE, FROZEN_MOCKS.RECURSIVE);
});
