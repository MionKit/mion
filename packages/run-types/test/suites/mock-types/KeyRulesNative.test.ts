import {describe} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: pattern and name rules in a native build', () => {
  testMocksNative(KEY_RULES, MOCK_DIGESTS.KEY_RULES);
});
