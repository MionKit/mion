import {describe} from 'vitest';
import {UNION} from './Union.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: unions without await', () => {
  testGeneratedMocksNative(UNION, FROZEN_MOCKS.UNION);
});
