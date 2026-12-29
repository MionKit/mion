import {describe, it} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: pattern and name rules without await', () => {
  for (const testCase of Object.values(KEY_RULES)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
