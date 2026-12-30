import {describe, it} from 'vitest';
import {RECURSIVE_NODE} from './RecursiveNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: types that loop, options without a limit', () => {
  for (const testCase of Object.values(RECURSIVE_NODE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
