import {describe, it} from 'vitest';
import {STRUCTURAL_NODE} from './StructuralNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: counts and closed keys on types of Node.js only', () => {
  for (const testCase of Object.values(STRUCTURAL_NODE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
