import {describe, it} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: pattern and name rules', () => {
  for (const testCase of Object.values(KEY_RULES)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
