import {describe, it} from 'vitest';
import {CLASS_NODE} from './ClassNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: classes and non-data scriptc refuses', () => {
  for (const testCase of Object.values(CLASS_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
