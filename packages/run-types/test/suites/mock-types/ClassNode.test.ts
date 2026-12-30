import {describe, it} from 'vitest';
import {CLASS_NODE} from './ClassNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: classes and non-data scriptc refuses', () => {
  for (const testCase of Object.values(CLASS_NODE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
