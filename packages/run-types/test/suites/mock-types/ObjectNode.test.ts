import {describe, it} from 'vitest';
import {OBJECT_NODE} from './ObjectNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: objects a native build refuses', () => {
  for (const testCase of Object.values(OBJECT_NODE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
