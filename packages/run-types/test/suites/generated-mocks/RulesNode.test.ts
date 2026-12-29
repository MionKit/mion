import {describe, it} from 'vitest';
import {RULES_NODE} from './RulesNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: rules on types scriptc refuses in a test file', () => {
  for (const testCase of Object.values(RULES_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
