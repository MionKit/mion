import {describe, it} from 'vitest';
import {UNION_NODE} from './UnionNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: unions no value fits', () => {
  for (const testCase of Object.values(UNION_NODE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
