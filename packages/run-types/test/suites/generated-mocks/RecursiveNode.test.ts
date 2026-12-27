import {describe, it} from 'vitest';
import {RECURSIVE_NODE} from './RecursiveNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: types that loop, options without a limit', () => {
  for (const testCase of Object.values(RECURSIVE_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
