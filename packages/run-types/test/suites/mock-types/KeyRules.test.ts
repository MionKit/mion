import {describe, it} from 'vitest';
import {KEY_RULES} from './KeyRules.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: pattern and name rules', () => {
  for (const testCase of Object.values(KEY_RULES)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
