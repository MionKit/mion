import {describe, it} from 'vitest';
import {UNION_NODE} from './UnionNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: unions no value fits', () => {
  for (const testCase of Object.values(UNION_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
