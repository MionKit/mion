import {describe} from 'vitest';
import {TRANSFORM} from './Transform.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: own rewrites without await', () => {
  testGeneratedMocksNative(TRANSFORM, FROZEN_MOCKS.TRANSFORM);
});
