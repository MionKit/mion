import {describe} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: pattern and name rules without await', () => {
  testGeneratedMocksNative(KEY_RULES, FROZEN_MOCKS.KEY_RULES);
});
