import {describe} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: contains without await', () => {
  testGeneratedMocksNative(CONTAINS, FROZEN_MOCKS.CONTAINS);
});
