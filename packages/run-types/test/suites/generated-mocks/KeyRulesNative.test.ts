import {describe} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: pattern and name rules without await', () => {
  testGeneratedMocksNative(KEY_RULES, MOCK_DIGESTS.KEY_RULES);
});
